package mountdav

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// newTestPendingCreateStore builds a pendingCreateStore whose background
// ticker is deliberately too slow to ever fire during a test (an hour), so
// only the test's own direct reapDue calls -- driven by an injected,
// test-controlled clock -- exercise the reap logic. This keeps the tests
// fast and deterministic instead of waiting on real timers.
func newTestPendingCreateStore(t *testing.T, grace time.Duration, now func() time.Time) *pendingCreateStore {
	t.Helper()
	store := newPendingCreateStore(grace, time.Hour, now)
	t.Cleanup(store.Close)
	return store
}

func newWritableTestHandlerWithPendingCreates(t *testing.T, writer WriteCoordinator, pendingCreates *pendingCreateStore) http.Handler {
	t.Helper()
	locks := newBoundedLockSystem(defaultMaxActiveLocks)
	application := &readApplication{
		capabilityPath: testCapability,
		fs:             testFS(t, nil),
		lockSystem:     locks,
		writer:         writer,
		authority:      "127.0.0.1:7331",
		resume:         newTestResumeStore(t),
		pendingCreates: pendingCreates,
	}
	return newProtectedHandler(protectionConfig{
		capabilityPath:     testCapability,
		authority:          "127.0.0.1:7331",
		maxConcurrent:      8,
		maxConcurrentWrite: 2,
		writable:           true,
	}, application)
}

func putEmpty(t *testing.T, handler http.Handler, target string) int {
	t.Helper()
	request := trustedRequest(http.MethodPut, testCapability+target, nil)
	request.ContentLength = 0
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Code
}

// TestServePUTDefersEmptyCreateOfNewPath is the core behavior: an empty PUT
// creating a brand-new path is accepted (matching what the client expects --
// macOS routinely does exactly this before writing real content) but not yet
// committed to the coordinator.
func TestServePUTDefersEmptyCreateOfNewPath(t *testing.T) {
	writer := &recordingWriteCoordinator{putResult: MutationResult{Created: true}}
	pendingCreates := newTestPendingCreateStore(t, time.Minute, time.Now)
	handler := newWritableTestHandlerWithPendingCreates(t, writer, pendingCreates)

	if code := putEmpty(t, handler, "/Docs/photo.png"); code != http.StatusCreated {
		t.Fatalf("empty PUT status = %d, want 201", code)
	}
	if writer.putRequest.Path != "" {
		t.Fatalf("coordinator was invoked immediately for a deferred empty create: %q", writer.putRequest.Path)
	}
}

// TestServePUTRealContentSupersedesDeferredEmptyCreate proves the actual
// fix: when real content follows the empty placeholder before the grace
// period elapses -- the normal, working case this session already
// reproduced against a real macOS mount -- only the real content is ever
// committed. The empty placeholder never becomes visible at all.
func TestServePUTRealContentSupersedesDeferredEmptyCreate(t *testing.T) {
	writer := &recordingWriteCoordinator{putResult: MutationResult{Created: true}}
	pendingCreates := newTestPendingCreateStore(t, time.Minute, time.Now)
	handler := newWritableTestHandlerWithPendingCreates(t, writer, pendingCreates)

	if code := putEmpty(t, handler, "/Docs/photo.png"); code != http.StatusCreated {
		t.Fatalf("empty PUT status = %d, want 201", code)
	}

	request := trustedRequest(http.MethodPut, testCapability+"/Docs/photo.png", strings.NewReader("real content"))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("real PUT status = %d, want 201", recorder.Code)
	}
	if string(writer.putBody) != "real content" {
		t.Fatalf("coordinator received %q, want the real content", writer.putBody)
	}

	// Even if the grace period elapses later, the superseded empty create
	// must never separately commit and stomp the real content.
	pendingCreates.reapDue(context.Background())
	if string(writer.putBody) != "real content" {
		t.Fatalf("coordinator body after reap = %q, want the real content to still stand unchanged", writer.putBody)
	}
	if writer.putRequest.ContentLength != int64(len("real content")) {
		t.Fatalf("coordinator putRequest.ContentLength = %d, want %d: the empty create must not have re-committed after being superseded", writer.putRequest.ContentLength, len("real content"))
	}
}

// TestServePUTCommitsDeferredEmptyCreateWhenNothingFollows preserves a
// deliberate empty-file creation (e.g. touch(1) through the mount, or a
// genuinely abandoned macOS placeholder): once the grace period elapses
// with nothing superseding it, the empty file commits for real.
func TestServePUTCommitsDeferredEmptyCreateWhenNothingFollows(t *testing.T) {
	writer := &recordingWriteCoordinator{putResult: MutationResult{Created: true}}
	now := time.Now()
	clock := func() time.Time { return now }
	pendingCreates := newTestPendingCreateStore(t, 3*time.Second, clock)
	handler := newWritableTestHandlerWithPendingCreates(t, writer, pendingCreates)

	if code := putEmpty(t, handler, "/Docs/photo.png"); code != http.StatusCreated {
		t.Fatalf("empty PUT status = %d, want 201", code)
	}
	if writer.putRequest.Path != "" {
		t.Fatalf("coordinator invoked before grace elapsed: %q", writer.putRequest.Path)
	}

	pendingCreates.reapDue(context.Background()) // before grace: still nothing
	if writer.putRequest.Path != "" {
		t.Fatalf("coordinator invoked before grace elapsed on early reap: %q", writer.putRequest.Path)
	}

	now = now.Add(3 * time.Second)
	pendingCreates.reapDue(context.Background())
	if writer.putRequest.Path != "/Docs/photo.png" || writer.putRequest.ContentLength != 0 {
		t.Fatalf("after grace elapsed, coordinator putRequest = %+v, want the empty create committed", writer.putRequest)
	}
	// The commit must be create-only, so a write racing the re-check cannot be
	// overwritten with empty content.
	if ifNoneMatch := writer.putRequest.Conditions.IfNoneMatch; !ifNoneMatch.Present || !ifNoneMatch.Any {
		t.Fatalf("deferred empty create conditions = %+v, want If-None-Match: *", writer.putRequest.Conditions)
	}
}

// TestServePUTDoesNotDeferEmptyOverwriteOfExistingFile ensures the deferral
// is scoped to brand-new paths only: an empty PUT to a path that already
// exists is an ordinary truncating overwrite and must proceed immediately,
// exactly as it always has.
func TestServePUTDoesNotDeferEmptyOverwriteOfExistingFile(t *testing.T) {
	writer := &recordingWriteCoordinator{putResult: MutationResult{Created: false}}
	pendingCreates := newTestPendingCreateStore(t, time.Minute, time.Now)
	fs := testFSWithSeeds(t, []byte("original"), "existing.txt")
	locks := newBoundedLockSystem(defaultMaxActiveLocks)
	application := &readApplication{
		capabilityPath: testCapability,
		fs:             fs,
		lockSystem:     locks,
		writer:         writer,
		authority:      "127.0.0.1:7331",
		resume:         newTestResumeStore(t),
		pendingCreates: pendingCreates,
	}
	handler := newProtectedHandler(protectionConfig{
		capabilityPath:     testCapability,
		authority:          "127.0.0.1:7331",
		maxConcurrent:      8,
		maxConcurrentWrite: 2,
		writable:           true,
	}, application)

	if code := putEmpty(t, handler, "/Docs/existing.txt"); code != http.StatusNoContent {
		t.Fatalf("empty overwrite status = %d, want 204", code)
	}
	if writer.putRequest.Path != "/Docs/existing.txt" {
		t.Fatalf("coordinator was not invoked immediately for an existing-file overwrite: %+v", writer.putRequest)
	}
}

// TestServePUTDeferredEmptyCreateSkipsIfSupersededByOutOfBandCreate covers
// the residual safety net: if the path somehow already exists by the time
// the deferred commit actually runs (a concurrent, unlocked write this store
// had no direct signal about), the deferred commit must re-check and skip
// rather than stomp whatever is there with empty content.
func TestServePUTDeferredEmptyCreateSkipsIfSupersededByOutOfBandCreate(t *testing.T) {
	writer := &recordingWriteCoordinator{putResult: MutationResult{Created: true}}
	now := time.Now()
	clock := func() time.Time { return now }
	pendingCreates := newTestPendingCreateStore(t, 3*time.Second, clock)
	fs := testFS(t, nil)
	locks := newBoundedLockSystem(defaultMaxActiveLocks)
	application := &readApplication{
		capabilityPath: testCapability,
		fs:             fs,
		lockSystem:     locks,
		writer:         writer,
		authority:      "127.0.0.1:7331",
		resume:         newTestResumeStore(t),
		pendingCreates: pendingCreates,
	}
	handler := newProtectedHandler(protectionConfig{
		capabilityPath:     testCapability,
		authority:          "127.0.0.1:7331",
		maxConcurrent:      8,
		maxConcurrentWrite: 2,
		writable:           true,
	}, application)

	if code := putEmpty(t, handler, "/Docs/photo.png"); code != http.StatusCreated {
		t.Fatalf("empty PUT status = %d, want 201", code)
	}

	// Swap in a filesystem that now reports the path as existing, simulating
	// an out-of-band create this store was never told about superseding it.
	application.fs = testFSWithSeeds(t, []byte("real"), "photo.png")

	now = now.Add(3 * time.Second)
	pendingCreates.reapDue(context.Background())
	if writer.putRequest.Path != "" {
		t.Fatalf("coordinator was invoked despite the path already existing: %+v", writer.putRequest)
	}
}

// TestServePUTDeleteSupersedesDeferredEmptyCreate ensures a DELETE of the
// same path cancels a still-pending empty create so it cannot resurrect the
// file the client just explicitly removed.
func TestServePUTDeleteSupersedesDeferredEmptyCreate(t *testing.T) {
	writer := &recordingWriteCoordinator{}
	pendingCreates := newTestPendingCreateStore(t, time.Minute, time.Now)
	handler := newWritableTestHandlerWithPendingCreates(t, writer, pendingCreates)

	if code := putEmpty(t, handler, "/Docs/photo.png"); code != http.StatusCreated {
		t.Fatalf("empty PUT status = %d, want 201", code)
	}

	request := trustedRequest(http.MethodDelete, testCapability+"/Docs/photo.png", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("DELETE status = %d, want 204 (the fake coordinator's default success)", recorder.Code)
	}

	pendingCreates.reapDue(context.Background())
	if writer.putRequest.Path != "" {
		t.Fatalf("deferred empty create resurrected after DELETE superseded it: %+v", writer.putRequest)
	}
}

type orderRecordingWriteCoordinator struct {
	*recordingWriteCoordinator
	orderMu sync.Mutex
	order   []string
}

func (writer *orderRecordingWriteCoordinator) Put(ctx context.Context, request PutRequest, body io.Reader) (MutationResult, error) {
	writer.orderMu.Lock()
	writer.order = append(writer.order, "PUT "+request.Path)
	writer.orderMu.Unlock()
	return writer.recordingWriteCoordinator.Put(ctx, request, body)
}

func (writer *orderRecordingWriteCoordinator) Move(ctx context.Context, request MoveRequest) (MutationResult, error) {
	writer.orderMu.Lock()
	writer.order = append(writer.order, "MOVE "+request.SourcePath+" "+request.DestinationPath)
	writer.orderMu.Unlock()
	return writer.recordingWriteCoordinator.Move(ctx, request)
}

func (writer *orderRecordingWriteCoordinator) operations() []string {
	writer.orderMu.Lock()
	defer writer.orderMu.Unlock()
	return append([]string(nil), writer.order...)
}

// TestServeMOVECommitsPendingEmptyCreateBeforeMoving covers renaming a file
// right after its empty create was deferred: the empty file must exist
// remotely before the move runs, and nothing may be committed later at the
// old path.
func TestServeMOVECommitsPendingEmptyCreateBeforeMoving(t *testing.T) {
	writer := &orderRecordingWriteCoordinator{recordingWriteCoordinator: &recordingWriteCoordinator{}}
	now := time.Now()
	clock := func() time.Time { return now }
	pendingCreates := newTestPendingCreateStore(t, 3*time.Second, clock)
	handler := newWritableTestHandlerWithPendingCreates(t, writer, pendingCreates)

	if code := putEmpty(t, handler, "/Docs/untitled.txt"); code != http.StatusCreated {
		t.Fatalf("empty PUT status = %d, want 201", code)
	}

	move := trustedRequest("MOVE", testCapability+"/Docs/untitled.txt", nil)
	move.Header.Set("Destination", "http://127.0.0.1:7331"+testCapability+"/Docs/renamed.txt")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, move)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("MOVE status = %d, want 204", recorder.Code)
	}
	want := []string{"PUT /Docs/untitled.txt", "MOVE /Docs/untitled.txt /Docs/renamed.txt"}
	if got := writer.operations(); !slices.Equal(got, want) {
		t.Fatalf("coordinator operations = %q, want %q", got, want)
	}
	if ifNoneMatch := writer.putRequest.Conditions.IfNoneMatch; !ifNoneMatch.Present || !ifNoneMatch.Any {
		t.Fatalf("flushed empty create conditions = %+v, want If-None-Match: *", writer.putRequest.Conditions)
	}

	now = now.Add(time.Minute)
	pendingCreates.reapDue(context.Background())
	if got := writer.operations(); !slices.Equal(got, want) {
		t.Fatalf("coordinator operations after reap = %q, want no later commit at the old path", got)
	}
}

// TestServePROPPATCHAcceptsPendingEmptyCreate ensures client metadata for a
// just-created file is accepted without forcing the deferred commit early.
func TestServePROPPATCHAcceptsPendingEmptyCreate(t *testing.T) {
	writer := &recordingWriteCoordinator{putResult: MutationResult{Created: true}}
	pendingCreates := newTestPendingCreateStore(t, time.Minute, time.Now)
	handler := newWritableTestHandlerWithPendingCreates(t, writer, pendingCreates)

	if code := putEmpty(t, handler, "/Docs/photo.png"); code != http.StatusCreated {
		t.Fatalf("empty PUT status = %d, want 201", code)
	}
	body := `<D:propertyupdate xmlns:D="DAV:"><D:set><D:prop><D:displayname>ignored</D:displayname></D:prop></D:set></D:propertyupdate>`
	request := trustedRequest("PROPPATCH", testCapability+"/Docs/photo.png", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/xml")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusMultiStatus {
		t.Fatalf("PROPPATCH status = %d, want 207; body=%q", recorder.Code, recorder.Body.String())
	}
	if writer.putRequest.Path != "" {
		t.Fatalf("PROPPATCH committed the deferred empty create early: %+v", writer.putRequest)
	}
}

// TestServeReadsSeePendingEmptyCreate ensures PROPFIND and GET report a
// deferred empty create as the empty file the client was told it created.
func TestServeReadsSeePendingEmptyCreate(t *testing.T) {
	writer := &recordingWriteCoordinator{putResult: MutationResult{Created: true}}
	pendingCreates := newTestPendingCreateStore(t, time.Minute, time.Now)
	handler := newWritableTestHandlerWithPendingCreates(t, writer, pendingCreates)

	if code := putEmpty(t, handler, "/Docs/photo.png"); code != http.StatusCreated {
		t.Fatalf("empty PUT status = %d, want 201", code)
	}

	propfind := trustedRequest("PROPFIND", testCapability+"/Docs/photo.png", nil)
	propfind.Header.Set("Depth", "0")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, propfind)
	if recorder.Code != http.StatusMultiStatus {
		t.Fatalf("PROPFIND status = %d, want 207; body=%q", recorder.Code, recorder.Body.String())
	}

	listing := trustedRequest("PROPFIND", testCapability+"/Docs/", nil)
	listing.Header.Set("Depth", "1")
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, listing)
	if recorder.Code != http.StatusMultiStatus {
		t.Fatalf("PROPFIND Depth 1 status = %d, want 207; body=%q", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "/Docs/photo.png") {
		t.Fatalf("PROPFIND Depth 1 listing omits the pending file: %q", recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, trustedRequest(http.MethodGet, testCapability+"/Docs/photo.png", nil))
	if recorder.Code != http.StatusOK || recorder.Body.Len() != 0 {
		t.Fatalf("GET status = %d, body length = %d, want 200 with an empty body", recorder.Code, recorder.Body.Len())
	}
	if writer.putRequest.Path != "" {
		t.Fatalf("reads committed the deferred empty create early: %+v", writer.putRequest)
	}
}

package mountdav

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"TDrive/backend/datadir"
)

// blockingReader signals started once Read is first called, then blocks
// until release is closed, letting a test pin a goroutine's io.Copy exactly
// mid-chunk so a second, conflicting claim can race it deterministically.
type blockingReader struct {
	data     []byte
	started  chan struct{}
	release  chan struct{}
	signaled bool
}

func (r *blockingReader) Read(buffer []byte) (int, error) {
	if !r.signaled {
		r.signaled = true
		close(r.started)
		<-r.release
	}
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(buffer, r.data)
	r.data = r.data[n:]
	return n, nil
}

type sliceReader struct{ data []byte }

func (r *sliceReader) Read(buffer []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(buffer, r.data)
	r.data = r.data[n:]
	return n, nil
}

func noSeedOpenCurrent() (io.ReadCloser, int64, error) { return nil, 0, nil }

// TestResumeStoreConflictingTotalCannotCorruptARacingReplacementEntry proves
// the fix for a logic race in claim/discardLocked: an entry can be discarded
// by a conflicting-total claim for the same path while its own chunk body is
// still being copied outside the store lock (by design, so slow network I/O
// never blocks unrelated paths). When that discarded entry's copy later
// fails and it tries to clean itself up, it must not blindly delete whatever
// now occupies its path's map slot -- a fresh, unrelated, live entry a
// different request legitimately created in the meantime -- or corrupt the
// aggregate quota counter by double-subtracting.
func TestResumeStoreConflictingTotalCannotCorruptARacingReplacementEntry(t *testing.T) {
	store := newTestResumeStore(t)
	path := "/Docs/photo.png"
	tokens := []string{"opaquelocktoken:test"}

	// G1 claims path for a 1000-byte sequence and starts copying its first
	// chunk (100 of 1000 bytes), then blocks mid-Read so the store lock is
	// free and the entry is left busy=true while "in flight."
	g1Reader := &blockingReader{data: make([]byte, 100), started: make(chan struct{}), release: make(chan struct{})}
	type g1Result struct {
		complete bool
		err      error
	}
	resultCh := make(chan g1Result, 1)
	go func() {
		_, complete, err := store.appendResumeChunk(
			path,
			contentRange{start: 0, end: 99, total: 1000},
			tokens,
			noSeedOpenCurrent,
			g1Reader,
		)
		resultCh <- g1Result{complete: complete, err: err}
	}()
	<-g1Reader.started

	// While G1 is still blocked mid-copy, G2 sends a conflicting sequence for
	// the SAME path with a DIFFERENT total (50, not 1000) and completes it
	// in one shot (a single, final, 50-byte chunk of a 50-byte total). This
	// must discard G1's stale entry and install its own live one.
	g2File, g2Complete, g2Err := store.appendResumeChunk(
		path,
		contentRange{start: 0, end: 49, total: 50},
		tokens,
		noSeedOpenCurrent,
		&sliceReader{data: make([]byte, 50)},
	)
	if g2Err != nil {
		t.Fatalf("G2 appendResumeChunk error = %v", g2Err)
	}
	if !g2Complete {
		t.Fatalf("G2 should complete in one shot (its single chunk is the whole 50-byte total)")
	}
	store.closeAndRemoveResumeFile(g2File)

	// Release G1: its Read now delivers the remaining bytes, io.Copy writes
	// them to entry.file -- but G2's claim already closed and removed that
	// file, so the write must fail and G1 must observe an error.
	close(g1Reader.release)
	g1 := <-resultCh
	if g1.err == nil {
		t.Fatalf("G1 should fail once its file was closed out from under it by G2's conflicting claim, got complete=%v err=nil", g1.complete)
	}

	// The bug this test guards against: G1's cleanup of its own (now-stale)
	// entry must not have touched the store's bookkeeping at all, since by
	// the time G1 got back to the lock, path no longer belonged to it.
	store.mu.Lock()
	_, stillTracked := store.entries[path]
	usedBytes := store.scratch.UsedBytes()
	store.mu.Unlock()
	if stillTracked {
		t.Fatalf("store still tracks %q after G2's sequence completed and was removed on completion; G1's stale cleanup must not have resurrected or left a dangling entry", path)
	}
	if usedBytes != 0 {
		t.Fatalf("usedBytes = %d, want 0: G1's stale discard must not double-subtract quota that G2's own (already-completed-and-removed) entry already accounted for", usedBytes)
	}
}

// TestResumeStoreConflictingTotalDuringFinalChunkFailsCleanly covers the
// same race at the other call site: the entry being finalized (its last
// chunk just finished copying) was itself superseded by a conflicting-total
// claim while that copy was in flight. Completion must fail rather than
// silently deleting whatever now occupies the map slot.
func TestResumeStoreConflictingTotalDuringFinalChunkFailsCleanly(t *testing.T) {
	store := newTestResumeStore(t)
	path := "/Docs/photo.png"
	tokens := []string{"opaquelocktoken:test"}

	g1Reader := &blockingReader{data: make([]byte, 100), started: make(chan struct{}), release: make(chan struct{})}
	type g1Result struct {
		complete bool
		err      error
	}
	resultCh := make(chan g1Result, 1)
	go func() {
		// G1's only chunk is also its final one (end+1 == total == 100).
		_, complete, err := store.appendResumeChunk(
			path,
			contentRange{start: 0, end: 99, total: 100},
			tokens,
			noSeedOpenCurrent,
			g1Reader,
		)
		resultCh <- g1Result{complete: complete, err: err}
	}()
	<-g1Reader.started

	g2File, g2Complete, g2Err := store.appendResumeChunk(
		path,
		contentRange{start: 0, end: 9, total: 500},
		tokens,
		noSeedOpenCurrent,
		&sliceReader{data: make([]byte, 10)},
	)
	if g2Err != nil {
		t.Fatalf("G2 appendResumeChunk error = %v", g2Err)
	}
	if g2Complete {
		t.Fatalf("G2's own sequence (500 total, 10 bytes sent) should not be complete yet")
	}
	if g2File != nil {
		t.Fatalf("an incomplete sequence must not return an assembled file")
	}

	close(g1Reader.release)
	g1 := <-resultCh
	if g1.err == nil {
		t.Fatalf("G1 should fail: its file was closed out from under it by G2's conflicting claim")
	}

	store.mu.Lock()
	live, exists := store.entries[path]
	usedBytes := store.scratch.UsedBytes()
	store.mu.Unlock()
	if !exists {
		t.Fatalf("G2's live, in-progress entry for %q must survive G1's stale cleanup", path)
	}
	if live.total != 500 || live.accumulated != 10 {
		t.Fatalf("live entry = {total:%d accumulated:%d}, want {500 10}: G1's stale cleanup must not have mutated G2's entry", live.total, live.accumulated)
	}
	if usedBytes != 500 {
		t.Fatalf("usedBytes = %d, want 500 (only G2's reservation): G1's stale discard must not double-subtract", usedBytes)
	}

	store.mu.Lock()
	store.discardLocked(path, live)
	store.mu.Unlock()
}

func TestResumeStoreMapsAggregateQuotaAndReleasesCompletedReservation(t *testing.T) {
	store, err := newResumeStore(t.TempDir(), time.Minute, 100, 10)
	if err != nil {
		t.Fatalf("new resume store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	assembled, complete, err := store.appendResumeChunk(
		"/first.bin",
		contentRange{start: 0, end: 0, total: 8},
		nil,
		noSeedOpenCurrent,
		&sliceReader{data: []byte("a")},
	)
	if err != nil || complete || assembled != nil {
		t.Fatalf("first chunk = file %v, complete %v, error %v", assembled, complete, err)
	}
	if got := store.scratch.UsedBytes(); got != 8 {
		t.Fatalf("used bytes = %d, want 8", got)
	}

	_, _, err = store.appendResumeChunk(
		"/second.bin",
		contentRange{start: 0, end: 0, total: 3},
		nil,
		noSeedOpenCurrent,
		&sliceReader{data: []byte("b")},
	)
	if !errors.Is(err, ErrResumeTooLarge) {
		t.Fatalf("second sequence error = %v, want ErrResumeTooLarge", err)
	}
	if got := store.scratch.UsedBytes(); got != 8 {
		t.Fatalf("failed reservation changed used bytes to %d, want 8", got)
	}

	assembled, complete, err = store.appendResumeChunk(
		"/first.bin",
		contentRange{start: 1, end: 7, total: 8},
		nil,
		noSeedOpenCurrent,
		&sliceReader{data: []byte("bcdefgh")},
	)
	if err != nil || !complete || assembled == nil {
		t.Fatalf("final chunk = file %v, complete %v, error %v", assembled, complete, err)
	}
	store.closeAndRemoveResumeFile(assembled)
	if got := store.scratch.UsedBytes(); got != 0 {
		t.Fatalf("completed sequence retained %d bytes", got)
	}
}

func TestResumeStoreRollsBackQuotaWhenExclusiveCreateFails(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "1.resume"), []byte("collision"), 0o600); err != nil {
		t.Fatalf("seed colliding file: %v", err)
	}
	store, err := newResumeStore(root, time.Minute, 100, 10)
	if err != nil {
		t.Fatalf("new resume store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	_, _, err = store.appendResumeChunk(
		"/file.bin",
		contentRange{start: 0, end: 0, total: 8},
		nil,
		noSeedOpenCurrent,
		&sliceReader{data: []byte("a")},
	)
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("create collision error = %v, want os.ErrExist", err)
	}
	if got := store.scratch.UsedBytes(); got != 0 {
		t.Fatalf("create failure retained %d reserved bytes", got)
	}
}

func TestResumeStoreInCacheUsesSelectedCacheRootAndCleansOnClose(t *testing.T) {
	cacheBase := t.TempDir()
	datadir.SetCache(cacheBase)
	datadir.Set("")
	t.Cleanup(func() {
		datadir.SetCache("")
		datadir.Set("")
	})

	cacheDir, err := datadir.CacheDir()
	if err != nil {
		t.Fatalf("resolve selected cache directory: %v", err)
	}
	store, err := newResumeStoreInCache()
	if err != nil {
		t.Fatalf("create cache-backed resume store: %v", err)
	}
	root := store.scratch.Root()
	if filepath.Clean(filepath.Dir(root)) != filepath.Clean(cacheDir) {
		t.Fatalf("resume root = %q, want direct child of selected cache %q", root, cacheDir)
	}
	info, err := os.Stat(root)
	if err != nil {
		t.Fatalf("stat resume root: %v", err)
	}
	if runtime.GOOS != "windows" {
		if got := info.Mode().Perm(); got != 0o700 {
			t.Fatalf("resume root mode = %04o, want 0700", got)
		}
	}
	file, err := store.scratch.CreateExclusive("probe.resume", os.O_RDWR)
	if err != nil {
		t.Fatalf("create resume scratch file: %v", err)
	}
	if _, err := file.Write([]byte("resume")); err != nil {
		t.Fatalf("write resume scratch file: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close resume scratch file: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close cache-backed resume store: %v", err)
	}
	if _, err := os.Lstat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("resume cache workspace remains after close: %v", err)
	}
}

func TestResumeStoreInCacheRejectsUnavailableSelectedVolume(t *testing.T) {
	cacheBase := t.TempDir()
	tempBase := t.TempDir()
	t.Setenv("TMPDIR", tempBase)
	t.Setenv("TEMP", tempBase)
	t.Setenv("TMP", tempBase)

	const markerToken = "selected-volume-token"
	markerPath := filepath.Join(cacheBase, datadir.CacheVolumeMarkerName)
	if err := os.WriteFile(markerPath, []byte(markerToken), 0o600); err != nil {
		t.Fatal(err)
	}
	datadir.SetCustomCache(cacheBase, markerToken)
	datadir.Set("")
	t.Cleanup(func() {
		datadir.SetCache("")
		datadir.Set("")
	})
	if err := os.WriteFile(markerPath, []byte("replacement-volume-token"), 0o600); err != nil {
		t.Fatal(err)
	}

	store, err := newResumeStoreInCache()
	if err == nil {
		_ = store.Close()
		t.Fatal("resume store was created after selected cache volume identity changed")
	}
	entries, err := os.ReadDir(tempBase)
	if err != nil {
		t.Fatalf("read OS temp sentinel directory: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("resume store fell back to OS temp after cache became unavailable: %v", entries)
	}
}

func TestResumeStoreInCacheClosePreservesReplacementDirectory(t *testing.T) {
	cacheBase := t.TempDir()
	datadir.SetCache(cacheBase)
	datadir.Set("")
	t.Cleanup(func() {
		datadir.SetCache("")
		datadir.Set("")
	})

	store, err := newResumeStoreInCache()
	if err != nil {
		t.Fatalf("create cache-backed resume store: %v", err)
	}
	root := store.scratch.Root()
	detached := root + "-detached"
	if err := os.Rename(root, detached); err != nil {
		t.Fatalf("detach original resume workspace: %v", err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(detached)
		_ = os.RemoveAll(root)
	})
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatalf("create replacement resume workspace: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "keep.txt"), []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := store.scratch.CreateExclusive("pinned.resume", os.O_RDWR)
	if err != nil {
		t.Fatalf("create file through pinned resume root: %v", err)
	}
	if _, err := file.Write([]byte("pinned")); err != nil {
		t.Fatalf("write through pinned resume root: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close file through pinned resume root: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close replaced resume workspace: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, "pinned.resume")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("resume write followed replacement pathname instead of pinned root: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(detached, "pinned.resume")); err != nil || string(got) != "pinned" {
		t.Fatalf("pinned resume file missing from original workspace: content=%q err=%v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "keep.txt")); err != nil || string(got) != "replacement" {
		t.Fatalf("replacement workspace was removed or changed: content=%q err=%v", got, err)
	}
}

func TestResumeStoreInCacheCloseLeavesWorkspaceWhenVolumeDisappears(t *testing.T) {
	cacheBase := t.TempDir()
	const markerToken = "selected-volume-token"
	markerPath := filepath.Join(cacheBase, datadir.CacheVolumeMarkerName)
	if err := os.WriteFile(markerPath, []byte(markerToken), 0o600); err != nil {
		t.Fatal(err)
	}
	datadir.SetCustomCache(cacheBase, markerToken)
	datadir.Set("")
	t.Cleanup(func() {
		datadir.SetCache("")
		datadir.Set("")
	})

	store, err := newResumeStoreInCache()
	if err != nil {
		t.Fatalf("create cache-backed resume store: %v", err)
	}
	root := store.scratch.Root()
	if err := os.WriteFile(markerPath, []byte("replacement-volume-token"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err == nil {
		t.Fatal("closing resume store succeeded after selected cache volume identity changed")
	}
	if info, err := os.Lstat(root); err != nil || !info.IsDir() {
		t.Fatalf("workspace on unavailable volume was removed: info=%v err=%v", info, err)
	}
}

func TestResumeStoreInCacheIntermediateFileRemovalUsesPinnedRoot(t *testing.T) {
	cacheBase := t.TempDir()
	datadir.SetCache(cacheBase)
	datadir.Set("")
	t.Cleanup(func() {
		datadir.SetCache("")
		datadir.Set("")
	})

	store, err := newResumeStoreInCache()
	if err != nil {
		t.Fatalf("create cache-backed resume store: %v", err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = store.Close()
		}
	})
	root := store.scratch.Root()
	file, err := store.scratch.CreateExclusive("chunk.resume", os.O_RDWR)
	if err != nil {
		t.Fatalf("create intermediate resume file: %v", err)
	}
	if _, err := file.Write([]byte("original")); err != nil {
		t.Fatalf("write intermediate resume file: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close intermediate resume file: %v", err)
	}

	detached := root + "-detached"
	if err := os.Rename(root, detached); err != nil {
		t.Fatalf("detach original resume workspace: %v", err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(detached)
		_ = os.RemoveAll(root)
	})
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatalf("create replacement resume workspace: %v", err)
	}
	replacementPath := filepath.Join(root, "chunk.resume")
	if err := os.WriteFile(replacementPath, []byte("replacement"), 0o600); err != nil {
		t.Fatalf("write replacement chunk: %v", err)
	}

	if err := store.removeResumeScratchFile(filepath.Join(root, "chunk.resume")); err != nil {
		t.Fatalf("remove intermediate file through pinned root: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(detached, "chunk.resume")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("intermediate cleanup did not remove file from pinned workspace: %v", err)
	}
	if got, err := os.ReadFile(replacementPath); err != nil || string(got) != "replacement" {
		t.Fatalf("intermediate cleanup followed replacement path: content=%q err=%v", got, err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store after workspace replacement: %v", err)
	}
	closed = true
	if got, err := os.ReadFile(replacementPath); err != nil || string(got) != "replacement" {
		t.Fatalf("store close removed or changed replacement workspace: content=%q err=%v", got, err)
	}
}

func TestResumeStoreInCacheFinalFileRemovalUsesPinnedRoot(t *testing.T) {
	cacheBase := t.TempDir()
	datadir.SetCache(cacheBase)
	datadir.Set("")
	t.Cleanup(func() {
		datadir.SetCache("")
		datadir.Set("")
	})

	store, err := newResumeStoreInCache()
	if err != nil {
		t.Fatalf("create cache-backed resume store: %v", err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = store.Close()
		}
	})
	root := store.scratch.Root()
	file, err := store.scratch.CreateExclusive("assembled.resume", os.O_RDWR)
	if err != nil {
		t.Fatalf("create assembled resume file: %v", err)
	}
	if _, err := file.Write([]byte("original")); err != nil {
		t.Fatalf("write assembled resume file: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close assembled resume file: %v", err)
	}

	detached := root + "-detached"
	if err := os.Rename(root, detached); err != nil {
		t.Fatalf("detach original resume workspace: %v", err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(detached)
		_ = os.RemoveAll(root)
	})
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatalf("create replacement resume workspace: %v", err)
	}
	replacementPath := filepath.Join(root, "assembled.resume")
	if err := os.WriteFile(replacementPath, []byte("replacement"), 0o600); err != nil {
		t.Fatalf("write replacement assembled file: %v", err)
	}
	assembled, err := os.OpenFile(filepath.Join(detached, "assembled.resume"), os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("reopen assembled file from pinned workspace: %v", err)
	}

	store.closeAndRemoveResumeFile(assembled)
	if _, err := os.Lstat(filepath.Join(detached, "assembled.resume")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("final cleanup did not remove file from pinned workspace: %v", err)
	}
	if got, err := os.ReadFile(replacementPath); err != nil || string(got) != "replacement" {
		t.Fatalf("final cleanup followed replacement path: content=%q err=%v", got, err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store after workspace replacement: %v", err)
	}
	closed = true
	if got, err := os.ReadFile(replacementPath); err != nil || string(got) != "replacement" {
		t.Fatalf("store close removed or changed replacement workspace: content=%q err=%v", got, err)
	}
}


func TestResumeStoreSeedCopyDoesNotHoldTheStoreLock(t *testing.T) {
	store := newTestResumeStore(t)

	// Path A restarts on top of 10 committed bytes whose read blocks, pinning
	// the seed copy of a fresh sequence.
	seed := &blockingReader{data: make([]byte, 10), started: make(chan struct{}), release: make(chan struct{})}
	seededDone := make(chan error, 1)
	go func() {
		file, _, err := store.appendResumeChunk(
			"/Docs/seeded.bin",
			contentRange{start: 10, end: 19, total: 20},
			nil,
			func() (io.ReadCloser, int64, error) { return io.NopCloser(seed), 10, nil },
			&sliceReader{data: make([]byte, 10)},
		)
		if file != nil {
			store.closeAndRemoveResumeFile(file)
		}
		seededDone <- err
	}()
	<-seed.started

	otherDone := make(chan error, 1)
	go func() {
		file, _, err := store.appendResumeChunk(
			"/Docs/other.bin",
			contentRange{start: 0, end: 4, total: 5},
			nil,
			noSeedOpenCurrent,
			&sliceReader{data: make([]byte, 5)},
		)
		if file != nil {
			store.closeAndRemoveResumeFile(file)
		}
		otherDone <- err
	}()
	select {
	case err := <-otherDone:
		if err != nil {
			t.Errorf("unrelated path chunk error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("an unrelated path waited for another path's seed copy")
	}

	close(seed.release)
	if err := <-seededDone; err != nil {
		t.Fatalf("seeded sequence error = %v", err)
	}
	if t.Failed() {
		<-otherDone
		return
	}
	if got := store.scratch.UsedBytes(); got != 0 {
		t.Fatalf("usedBytes = %d after both sequences completed, want 0", got)
	}
}

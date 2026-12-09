package app

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestBrowserFileImportStoreStagesOrderedChunksAndCleans(t *testing.T) {
	root := t.TempDir()
	finished := 0
	var store browserFileImportStore
	token, err := store.begin(root, "../photo.png", 6, false, "batch", 12, context.Background(), func() { finished++ })
	if err != nil {
		t.Fatal(err)
	}
	defer store.abort(token)
	stage, ok := store.lookup(token)
	if !ok {
		t.Fatal("stage was not registered")
	}
	if filepath.Base(stage.path) == "photo.png" || !strings.HasPrefix(filepath.Base(stage.path), "payload-") {
		t.Fatalf("staging path %q should be generated and opaque", stage.path)
	}
	info, err := os.Stat(stage.dir)
	if err != nil {
		t.Fatal(err)
	}
	// Windows uses inherited per-user ACLs; os.FileMode does not expose
	// POSIX directory permission bits there. Match datadir's platform contract.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Fatalf("staging directory mode = %o, want 700", info.Mode().Perm())
	}
	var charged int64
	charge := func(n int64) error { charged += n; return nil }
	space := func(uint64) error { return nil }
	if _, err := store.write(token, 1, base64.StdEncoding.EncodeToString([]byte("x")), charge, space); !errors.Is(err, errBrowserFileImportOffset) {
		t.Fatalf("out-of-order write error = %v", err)
	}
	if got, err := store.write(token, 0, base64.StdEncoding.EncodeToString([]byte("abc")), charge, space); err != nil || got != 3 {
		t.Fatalf("first write = %d, %v", got, err)
	}
	if got, err := store.write(token, 3, base64.StdEncoding.EncodeToString([]byte("def")), charge, space); err != nil || got != 6 {
		t.Fatalf("second write = %d, %v", got, err)
	}
	if charged != 6 {
		t.Fatalf("charged bytes = %d, want 6", charged)
	}
	complete, err := store.takeComplete(token)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(complete.path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "abcdef" {
		t.Fatalf("staged data = %q, want abcdef", got)
	}
	complete.cleanup(true)
	if _, err := os.Stat(complete.dir); !os.IsNotExist(err) {
		t.Fatalf("staging directory remains: %v", err)
	}
	if finished != 1 {
		t.Fatalf("finish callbacks = %d, want 1", finished)
	}
}

func TestBrowserFileImportStoreRejectsBadChunksAndCleansOnAbort(t *testing.T) {
	var store browserFileImportStore
	root := t.TempDir()
	finished := 0
	token, err := store.begin(root, "clip.mp4", 4, false, "batch", 12, context.Background(), func() { finished++ })
	if err != nil {
		t.Fatal(err)
	}
	oversized := base64.StdEncoding.EncodeToString(make([]byte, browserFileImportChunkMaxBytes+1))
	if _, err := store.write(token, 0, oversized, nil, nil); !errors.Is(err, errBrowserFileImportChunk) {
		t.Fatalf("oversized chunk error = %v, want chunk error", err)
	}
	if _, err := store.write(token, 0, "%%%=", nil, nil); !errors.Is(err, errBrowserFileImportChunk) {
		t.Fatalf("invalid base64 error = %v, want chunk error", err)
	}
	stage, ok := store.lookup(token)
	if !ok {
		t.Fatal("stage disappeared after rejected chunks")
	}
	stage.ctx = canceledContextForBrowserFileTest()
	if _, err := store.write(token, 0, base64.StdEncoding.EncodeToString([]byte("data")), nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled chunk error = %v, want context canceled", err)
	}
	dir := stage.dir
	store.abort(token)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("aborted staging directory remains: %v", err)
	}
	if finished != 1 {
		t.Fatalf("finish callbacks = %d, want 1", finished)
	}
}

func TestBrowserFileImportStoreRejectsIncompleteFile(t *testing.T) {
	var store browserFileImportStore
	token, err := store.begin(t.TempDir(), "partial.png", 5, false, "batch", 12, context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.write(token, 0, base64.StdEncoding.EncodeToString([]byte("abc")), nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := store.takeComplete(token); err == nil {
		t.Fatal("incomplete stage unexpectedly completed")
	}
}

func canceledContextForBrowserFileTest() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestBrowserFileImportStoreEnforcesDataURLSizeCap(t *testing.T) {
	var store browserFileImportStore
	_, err := store.begin(t.TempDir(), "drop.png", browserDataImportMaxBytes+1, true, "batch", 12, context.Background(), nil)
	if !errors.Is(err, errBrowserFileImportDataCap) {
		t.Fatalf("oversized data URL begin error = %v, want data cap", err)
	}
}


func TestBrowserFileImportStageCleansWhenTransferContextIsCanceled(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan struct{}, 1)
	var store browserFileImportStore
	token, err := store.begin(root, "photo.png", 8, false, "batch", 12, ctx, func() { finished <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	stage, ok := store.lookup(token)
	if !ok {
		t.Fatal("stage was not registered")
	}
	if got, err := store.write(token, 0, base64.StdEncoding.EncodeToString([]byte("part")), nil, nil); err != nil || got != 4 {
		t.Fatalf("partial staging write = %d, %v; want 4 bytes", got, err)
	}
	dir := stage.dir
	partialBytes, err := os.ReadFile(stage.path)
	if err != nil || string(partialBytes) != "part" {
		t.Fatalf("partial stage bytes = %q, %v; want part", partialBytes, err)
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("canceling the transfer did not release its staging owner")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("canceled staging directory remains: %v", err)
	}
	if _, ok := store.lookup(token); ok {
		t.Fatal("canceled stage remains registered")
	}
}



func TestBrowserFileImportStageSanitizesBrowserAndDataURINames(t *testing.T) {
	for _, tc := range []struct {
		name    string
		dataURI bool
		want    string
	}{
		{name: "invoice\u202Egpj.exe", dataURI: false, want: "invoicegpj.exe"},
		{name: "a\u0085b.mp4", dataURI: true, want: "ab.mp4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var store browserFileImportStore
			token, err := store.begin(t.TempDir(), tc.name, 4, tc.dataURI, "batch", 12, context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			stage, ok := store.lookup(token)
			if !ok {
				t.Fatal("browser import stage was not registered")
			}
			if stage.name != tc.want {
				t.Fatalf("staged display name = %q, want %q", stage.name, tc.want)
			}
			store.abort(token)
		})
	}
}

func TestEndURLImportBatchAbortsOnlyItsBrowserFileStages(t *testing.T) {
	app := &App{}
	batchID, previousID, err := app.urlImportBatchBudget.replace(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if previousID != "" {
		t.Fatalf("initial batch replacement returned previous ID %q, want empty", previousID)
	}
	root := t.TempDir()
	finishedTarget := 0
	finishedOther := 0
	targetToken, err := app.browserFileImports.begin(root, "target.png", 1, false, batchID, 12, context.Background(), func() {
		finishedTarget++
	})
	if err != nil {
		t.Fatal(err)
	}
	otherToken, err := app.browserFileImports.begin(root, "other.png", 1, false, "other-batch", 12, context.Background(), func() {
		finishedOther++
	})
	if err != nil {
		t.Fatal(err)
	}
	targetStage, ok := app.browserFileImports.lookup(targetToken)
	if !ok {
		t.Fatal("target stage was not registered")
	}
	otherStage, ok := app.browserFileImports.lookup(otherToken)
	if !ok {
		t.Fatal("other stage was not registered")
	}

	app.EndURLImportBatch(batchID)

	if _, ok := app.browserFileImports.lookup(targetToken); ok {
		t.Fatal("ending the batch left its incomplete browser stage registered")
	}
	if _, ok := app.browserFileImports.lookup(otherToken); !ok {
		t.Fatal("ending one batch removed a different batch's stage")
	}
	if _, err := os.Stat(targetStage.dir); !os.IsNotExist(err) {
		t.Fatalf("target staging directory remains after ending its batch: %v", err)
	}
	if _, err := os.Stat(otherStage.dir); err != nil {
		t.Fatalf("other batch staging directory was removed: %v", err)
	}
	if finishedTarget != 1 || finishedOther != 0 {
		t.Fatalf("stage finish callbacks = target %d, other %d; want 1, 0", finishedTarget, finishedOther)
	}
	if _, _, _, err := app.urlImportBatchBudget.acquire(batchID); !errors.Is(err, errURLImportBatchUnavailable) {
		t.Fatalf("ended batch acquire error = %v, want unavailable", err)
	}

	app.browserFileImports.abort(otherToken)
	if _, err := os.Stat(otherStage.dir); !os.IsNotExist(err) {
		t.Fatalf("other staging directory remains after explicit abort: %v", err)
	}
	if finishedOther != 1 {
		t.Fatalf("other stage finish callbacks = %d, want 1", finishedOther)
	}
}


func TestBrowserFileImportStoreCleansWhenSpaceCheckFailsDuringChunking(t *testing.T) {
	root := t.TempDir()
	finished := 0
	var store browserFileImportStore
	token, err := store.begin(root, "clip.mp4", 8, false, "batch", 12, context.Background(), func() { finished++ })
	if err != nil {
		t.Fatal(err)
	}
	stage, ok := store.lookup(token)
	if !ok {
		t.Fatal("stage was not registered")
	}
	if got, err := store.write(token, 0, base64.StdEncoding.EncodeToString([]byte("part")), nil, nil); err != nil || got != 4 {
		t.Fatalf("first chunk = %d, %v; want 4 bytes", got, err)
	}

	diskFull := errors.New("disk full")
	got, err := store.write(token, 4, base64.StdEncoding.EncodeToString([]byte("more")), nil, func(uint64) error {
		return diskFull
	})
	if !errors.Is(err, diskFull) || got != 4 {
		t.Fatalf("second chunk after disk-full check = %d, %v; want 4 bytes and disk-full error", got, err)
	}
	partial, err := os.ReadFile(stage.path)
	if err != nil || string(partial) != "part" {
		t.Fatalf("stage bytes after disk-full rejection = %q, %v; want only first chunk", partial, err)
	}

	store.abort(token)
	if _, err := os.Stat(stage.dir); !os.IsNotExist(err) {
		t.Fatalf("partial stage remains after caller abort: %v", err)
	}
	if finished != 1 {
		t.Fatalf("finish callbacks = %d, want 1", finished)
	}
}


func TestTransferDrainWaitsForBrowserStageCleanup(t *testing.T) {
	root := t.TempDir()
	var transfers transferState
	ctx, finish := transfers.begin(context.Background(), uploadTransfer)
	finished := make(chan struct{}, 1)
	var store browserFileImportStore
	token, err := store.begin(root, "shutdown.png", 8, false, "batch", 12, ctx, func() {
		finish()
		finished <- struct{}{}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		store.abort(token)
		finish()
	})
	stage, ok := store.lookup(token)
	if !ok {
		t.Fatal("stage was not registered")
	}
	if got, err := store.write(token, 0, base64.StdEncoding.EncodeToString([]byte("part")), nil, nil); err != nil || got != 4 {
		t.Fatalf("partial staging write = %d, %v; want 4 bytes", got, err)
	}

	drainCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	resume, err := transfers.stopAndWait(drainCtx)
	cancel()
	if err != nil {
		t.Fatalf("transfer drain returned before browser stage cleanup: %v", err)
	}
	if resume == nil {
		t.Fatal("successful transfer drain did not return its resume function")
	}
	if _, err := os.Stat(stage.dir); !os.IsNotExist(err) {
		t.Fatalf("browser staging directory remains after transfer drain: %v", err)
	}
	if _, ok := store.lookup(token); ok {
		t.Fatal("browser stage remains registered after transfer drain")
	}
	select {
	case <-finished:
	default:
		t.Fatal("transfer drain returned before the stage finish callback")
	}

	resume()
	transfers.mu.Lock()
	stopping := transfers.stopping
	active := transfers.active[uploadTransfer]
	remaining := len(transfers.runs)
	transfers.mu.Unlock()
	if stopping || active != nil || remaining != 0 {
		t.Fatalf("transfer state after resume = stopping %t, active %v, runs %d; want false, nil, 0", stopping, active, remaining)
	}
}

func TestBeginURLImportBatchReplacesAbandonedRendererBatchAndAbortsItsBrowserStages(t *testing.T) {
	app := &App{}
	first, err := app.BeginURLImportBatch()
	if err != nil {
		t.Fatal(err)
	}
	defer app.EndURLImportBatch(first)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := 0
	token, err := app.browserFileImports.begin(
		t.TempDir(), "abandoned.png", 1, false, first, 12, ctx,
		func() { finished++ },
	)
	if err != nil {
		t.Fatal(err)
	}
	stage, ok := app.browserFileImports.lookup(token)
	if !ok {
		t.Fatal("browser stage was not registered for the abandoned renderer")
	}

	second, err := app.BeginURLImportBatch()
	if err != nil {
		t.Fatalf("a new renderer could not begin after losing the previous batch ID: %v", err)
	}
	defer app.EndURLImportBatch(second)
	if second == first {
		t.Fatal("new renderer reused the abandoned batch token")
	}
	if _, ok := app.browserFileImports.lookup(token); ok {
		t.Fatal("new renderer left the old batch's browser stage registered")
	}
	if _, err := os.Stat(stage.dir); !os.IsNotExist(err) {
		t.Fatalf("old renderer's browser staging directory remains: %v", err)
	}
	if finished != 1 {
		t.Fatalf("old stage finish callbacks = %d, want 1", finished)
	}
}

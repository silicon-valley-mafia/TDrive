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
	dir := stage.dir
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

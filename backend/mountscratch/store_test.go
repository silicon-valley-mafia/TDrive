package mountscratch

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestNewStoreSecuresRootAndAccountsExistingFiles(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "scratch")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("create root: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "existing.tmp"), []byte("data"), 0o600); err != nil {
		t.Fatalf("write existing file: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "ignored"), 0o700); err != nil {
		t.Fatalf("create nested directory: %v", err)
	}

	store, err := NewStore(Config{Root: root, MaxBytes: 10, AccountExisting: true})
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	if store.Root() != root {
		t.Fatalf("root = %q, want %q", store.Root(), root)
	}
	if store.UsedBytes() != 4 {
		t.Fatalf("used bytes = %d, want 4", store.UsedBytes())
	}
	if runtime.GOOS != "windows" {
		info, statErr := os.Stat(root)
		if statErr != nil {
			t.Fatalf("stat root: %v", statErr)
		}
		if got := info.Mode().Perm(); got != 0o700 {
			t.Fatalf("root mode = %#o, want %#o", got, os.FileMode(0o700))
		}
	}
}

func TestStoreCreatesPrivateExclusiveFiles(t *testing.T) {
	t.Parallel()

	store, err := NewStore(Config{Root: filepath.Join(t.TempDir(), "scratch"), MaxBytes: 10})
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	file, err := store.CreateExclusive("upload.tmp", os.O_RDWR)
	if err != nil {
		t.Fatalf("create file: %v", err)
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		t.Fatalf("close file: %v", err)
	}
	if path != filepath.Join(store.Root(), "upload.tmp") {
		t.Fatalf("file path = %q", path)
	}
	if runtime.GOOS != "windows" {
		info, statErr := os.Stat(path)
		if statErr != nil {
			t.Fatalf("stat file: %v", statErr)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("file mode = %#o, want %#o", got, os.FileMode(0o600))
		}
	}
	if _, err := store.CreateExclusive("upload.tmp", os.O_RDWR); !errors.Is(err, os.ErrExist) {
		t.Fatalf("duplicate create error = %v, want os.ErrExist", err)
	}
	for _, name := range []string{"", "../escape.tmp", "nested/file.tmp", `nested\file.tmp`} {
		if _, err := store.CreateExclusive(name, os.O_RDWR); !errors.Is(err, ErrInvalidName) {
			t.Fatalf("create %q error = %v, want ErrInvalidName", name, err)
		}
	}
}

func TestStoreTracksAggregateReservationsConcurrently(t *testing.T) {
	t.Parallel()

	store, err := NewStore(Config{Root: filepath.Join(t.TempDir(), "scratch"), MaxBytes: 10})
	if err != nil {
		t.Fatalf("new store: %v", err)
	}

	var accepted atomic.Int64
	var workers sync.WaitGroup
	for range 32 {
		workers.Go(func() {
			if reserveErr := store.Reserve(1); reserveErr == nil {
				accepted.Add(1)
			} else if !errors.Is(reserveErr, ErrQuotaExceeded) {
				t.Errorf("reserve error = %v", reserveErr)
			}
		})
	}
	workers.Wait()

	if got := accepted.Load(); got != 10 {
		t.Fatalf("accepted reservations = %d, want 10", got)
	}
	if got := store.UsedBytes(); got != 10 {
		t.Fatalf("used bytes = %d, want 10", got)
	}
	store.Track("first.tmp", 4)
	store.ReleaseTracked("first.tmp", 1)
	if got := store.UsedBytes(); got != 6 {
		t.Fatalf("used bytes after tracked release = %d, want 6", got)
	}
	store.Release(20)
	if got := store.UsedBytes(); got != 0 {
		t.Fatalf("used bytes after clamped release = %d, want 0", got)
	}
	if err := store.Reserve(-1); !errors.Is(err, ErrInvalidSize) {
		t.Fatalf("negative reservation error = %v, want ErrInvalidSize", err)
	}
}

func TestNewStoreValidatesConfiguration(t *testing.T) {
	t.Parallel()

	for _, config := range []Config{
		{},
		{Root: t.TempDir()},
		{Root: t.TempDir(), MaxBytes: -1},
	} {
		if _, err := NewStore(config); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("config %#v error = %v, want ErrInvalidConfig", config, err)
		}
	}
}

func TestStoreKeepsOperationsOnOpenedRootAfterPathReplacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an opened directory is not supported on Windows")
	}
	base := t.TempDir()
	parent, err := os.OpenRoot(base)
	if err != nil {
		t.Fatalf("open parent root: %v", err)
	}
	store, err := NewStore(Config{
		Root:         filepath.Join(base, "scratch"),
		ParentRoot:   parent,
		RootRelative: "scratch",
		MaxBytes:     32,
	})
	if err != nil {
		_ = parent.Close()
		t.Fatalf("new pinned store: %v", err)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("close borrowed parent: %v", err)
	}
	defer store.Close()

	moved := base + "-opened"
	if err := os.Rename(base, moved); err != nil {
		t.Fatalf("move opened parent: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(moved) })
	if err := os.MkdirAll(filepath.Join(base, "scratch"), 0o700); err != nil {
		t.Fatalf("replace parent path: %v", err)
	}

	file, err := store.CreateExclusive("pinned.tmp", os.O_RDWR)
	if err != nil {
		t.Fatalf("create after path replacement: %v", err)
	}
	if _, err := file.WriteString("pinned"); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	pinnedPath := filepath.Join(moved, "scratch", "pinned.tmp")
	if data, err := os.ReadFile(pinnedPath); err != nil || string(data) != "pinned" {
		t.Fatalf("pinned file = %q, %v", data, err)
	}
	replacementPath := filepath.Join(base, "scratch", "pinned.tmp")
	if _, err := os.Lstat(replacementPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("created through replaced path %q: %v", replacementPath, err)
	}

	opened, err := store.Open("pinned.tmp")
	if err != nil {
		t.Fatalf("open pinned file: %v", err)
	}
	data, readErr := io.ReadAll(opened)
	closeErr := opened.Close()
	if readErr != nil || closeErr != nil || string(data) != "pinned" {
		t.Fatalf("read pinned file = %q read=%v close=%v", data, readErr, closeErr)
	}
	if info, err := store.Lstat("pinned.tmp"); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("lstat pinned file = %v, %v", info, err)
	}
	if err := store.Remove("pinned.tmp"); err != nil {
		t.Fatalf("remove pinned file: %v", err)
	}
	if _, err := os.Lstat(pinnedPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pinned file remains: %v", err)
	}

	if err := store.Close(); err != nil {
		t.Fatalf("close pinned store: %v", err)
	}
	if _, err := store.CreateExclusive("after-close.tmp", os.O_RDWR); !errors.Is(err, ErrClosed) {
		t.Fatalf("create after close error = %v, want ErrClosed", err)
	}
}

func TestNewStoreRejectsSymlinkedRootComponent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating directory symlinks may require elevated privileges on Windows")
	}
	base := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(base, "linked")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	parent, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	if _, err := NewStore(Config{
		Root:         filepath.Join(base, "linked", "scratch"),
		ParentRoot:   parent,
		RootRelative: filepath.Join("linked", "scratch"),
		MaxBytes:     10,
	}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("new store through symlink = %v, want ErrInvalidConfig", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "scratch")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("symlink target was modified: %v", err)
	}
}

func TestNewStoreRejectsDisplayPathReplacedDuringConstruction(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an opened directory is not supported on Windows")
	}
	base := t.TempDir()
	parent, err := os.OpenRoot(base)
	if err != nil {
		t.Fatalf("open parent root: %v", err)
	}
	moved := base + "-opened"
	if err := os.Rename(base, moved); err != nil {
		_ = parent.Close()
		t.Fatalf("move opened parent: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(moved) })
	if err := os.MkdirAll(filepath.Join(base, "scratch"), 0o700); err != nil {
		_ = parent.Close()
		t.Fatalf("replace display path: %v", err)
	}
	defer parent.Close()

	if _, err := NewStore(Config{
		Root:         filepath.Join(base, "scratch"),
		ParentRoot:   parent,
		RootRelative: "scratch",
		MaxBytes:     10,
	}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("new store with replaced display path = %v, want ErrInvalidConfig", err)
	}
}

func TestPinnedStoreSupportsUnicodeLongPathsAndConcurrentOperations(t *testing.T) {
	base := t.TempDir()
	relative := filepath.Join("缓存-数据", strings.Repeat("long-segment-", 4), "drive-42")
	rootPath := filepath.Join(base, relative)
	if err := os.MkdirAll(rootPath, 0o700); err != nil {
		t.Fatalf("create Unicode staging root: %v", err)
	}
	if err := os.WriteFile(filepath.Join(rootPath, "existing.stage"), []byte("saved"), 0o600); err != nil {
		t.Fatalf("seed existing file: %v", err)
	}
	parent, err := os.OpenRoot(base)
	if err != nil {
		t.Fatalf("open parent root: %v", err)
	}
	store, err := NewStore(Config{
		Root:            rootPath,
		ParentRoot:      parent,
		RootRelative:    relative,
		MaxBytes:        128,
		AccountExisting: true,
	})
	if err != nil {
		_ = parent.Close()
		t.Fatalf("new pinned store: %v", err)
	}
	defer store.Close()
	defer parent.Close()
	if got := store.UsedBytes(); got != int64(len("saved")) {
		t.Fatalf("startup usage = %d, want %d", got, len("saved"))
	}

	const workers = 24
	var wait sync.WaitGroup
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			name := "并发-" + strconv.Itoa(index) + ".stage"
			file, err := store.CreateExclusive(name, os.O_WRONLY)
			if err != nil {
				errCh <- err
				return
			}
			_, writeErr := file.Write([]byte("data"))
			closeErr := file.Close()
			if writeErr != nil || closeErr != nil {
				errCh <- errors.Join(writeErr, closeErr)
			}
		}(i)
	}
	wait.Wait()
	close(errCh)
	for err := range errCh {
		t.Errorf("concurrent create: %v", err)
	}
	entries, err := os.ReadDir(rootPath)
	if err != nil {
		t.Fatalf("read Unicode staging root: %v", err)
	}
	if got, want := len(entries), workers+1; got != want {
		t.Fatalf("entry count = %d, want %d", got, want)
	}
}

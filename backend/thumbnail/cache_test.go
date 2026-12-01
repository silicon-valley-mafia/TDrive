package thumbnail

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCacheRejectsEntriesThatCannotFit(t *testing.T) {
	cache := NewCache(t.TempDir(), 4)
	if err := cache.Put("large", []byte("12345")); !errors.Is(err, ErrCacheEntryTooLarge) {
		t.Fatalf("Put oversized error = %v, want ErrCacheEntryTooLarge", err)
	}
	if _, ok := cache.Get("large"); ok {
		t.Fatal("oversized entry was stored")
	}

	disabled := NewCache(t.TempDir(), 0)
	if err := disabled.Put("entry", []byte("1")); !errors.Is(err, ErrCacheDisabled) {
		t.Fatalf("Put with zero budget error = %v, want ErrCacheDisabled", err)
	}
}

func TestCacheConcurrentWritesNeverExceedBudgetIncludingTemps(t *testing.T) {
	cache := NewCache(t.TempDir(), 64)
	const writers = 16
	start := make(chan struct{})
	var wait sync.WaitGroup
	for i := range writers {
		wait.Go(func() {
			<-start
			err := cache.Put(string(rune('a'+i)), bytes.Repeat([]byte{byte(i)}, 32))
			if err != nil && !errors.Is(err, ErrCacheFull) {
				t.Errorf("Put: %v", err)
			}
		})
	}
	close(start)
	wait.Wait()

	var total int64
	err := filepath.WalkDir(cache.dir, func(path string, de os.DirEntry, walkErr error) error {
		if walkErr != nil || de.IsDir() {
			return walkErr
		}
		info, err := de.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if total > 64 {
		t.Fatalf("cache files use %d bytes, want <= 64", total)
	}
}

func TestCacheEvictsAnotherEntryWhenOldestDeleteFails(t *testing.T) {
	cache := NewCache(t.TempDir(), 10)
	if err := cache.Put("old", []byte("12345")); err != nil {
		t.Fatal(err)
	}
	if err := cache.Put("new", []byte("67890")); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(cache.dir, cacheRelativeName("old"))
	cache.removeFile = func(path string) error {
		if path == oldPath {
			return errors.New("in use")
		}
		return os.Remove(path)
	}
	if err := cache.Put("third", []byte("abcde")); err != nil {
		t.Fatalf("Put should evict a removable entry: %v", err)
	}
	cache.mu.Lock()
	used := cache.used
	cache.mu.Unlock()
	if used > 10 {
		t.Fatalf("used = %d, want <= 10", used)
	}
	if _, ok := cache.Get("new"); ok {
		t.Fatal("removable entry was not evicted")
	}
}

func TestCacheEvictionPinsRootAgainstPathReplacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an opened cache directory is not supported on Windows")
	}
	parent := filepath.Join(t.TempDir(), "cache-parent")
	if err := os.Mkdir(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "thumbnails")
	cache := NewCache(dir, 1<<20)
	if err := cache.Put("entry", []byte("old cache")); err != nil {
		t.Fatal(err)
	}
	name := cacheRelativeName("entry")
	oldDir := dir + "-opened"
	underlyingPath := filepath.Join(dir, name)
	const underlyingContents = "underlying replacement"
	calls := 0
	cache.validateDir = func() error {
		calls++
		if calls == 5 {
			if err := os.Rename(dir, oldDir); err != nil {
				return err
			}
			if err := os.Mkdir(dir, 0o700); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(underlyingPath), 0o700); err != nil {
				return err
			}
			if err := os.WriteFile(underlyingPath, []byte(underlyingContents), 0o600); err != nil {
				return err
			}
		}
		return nil
	}

	cache.mu.Lock()
	removed := cache.removeLocked(name)
	cache.mu.Unlock()
	if !removed {
		t.Fatal("expected the cached entry to be removed from the opened cache root")
	}
	got, err := os.ReadFile(underlyingPath)
	if err != nil || string(got) != underlyingContents {
		t.Fatalf("underlying replacement changed: contents=%q err=%v", got, err)
	}
}
func TestCacheOpenRootPinsDirectoryAgainstPathReplacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an opened cache directory is not supported on Windows")
	}
	parent := t.TempDir()
	dir := filepath.Join(parent, "thumbnails")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	cache := NewCache(dir, 1<<20)
	root, err := cache.openCacheRoot(false)
	if err != nil {
		t.Fatalf("open cache root: %v", err)
	}
	defer root.Close()
	openedDir := dir + "-opened"
	if err := os.Rename(dir, openedDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := root.OpenFile("probe.tmp", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("selected cache root"); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "probe.tmp")); !os.IsNotExist(err) {
		t.Fatalf("replacement cache directory received a file: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(openedDir, "probe.tmp")); err != nil || string(got) != "selected cache root" {
		t.Fatalf("opened cache root file = %q err=%v", got, err)
	}
}

func TestCachePutRejectsReplacedParentBeforeWriting(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an opened thumbnail cache parent is not supported on Windows")
	}
	parent := filepath.Join(t.TempDir(), "TDrive")
	if err := os.Mkdir(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "thumbnails")
	openedParent := parent + "-opened"
	calls := 0
	cache := NewCacheWithValidator(dir, 1<<20, func() error {
		calls++
		if calls == 4 {
			if err := os.Rename(parent, openedParent); err != nil {
				return err
			}
			if err := os.Mkdir(parent, 0o700); err != nil {
				return err
			}
		}
		return nil
	})
	cache.inited = true

	if err := cache.Put("entry", []byte("must stay on opened cache root")); err == nil {
		t.Fatal("expected Put to reject the replaced cache parent")
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("replacement cache path received a thumbnail root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(openedParent, "thumbnails")); err != nil {
		t.Fatalf("opened cache parent did not receive the cache root: %v", err)
	}
}
func TestCacheUsageAndClear(t *testing.T) {
	cache := NewCache(t.TempDir(), 100)
	if err := cache.Put("entry", []byte("value")); err != nil {
		t.Fatal(err)
	}
	if used, budget, entries := cache.Usage(); used != 5 || budget != 100 || entries != 1 {
		t.Fatalf("Usage = (%d, %d, %d), want (5, 100, 1)", used, budget, entries)
	}
	if err := cache.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if used, _, entries := cache.Usage(); used != 0 || entries != 0 {
		t.Fatalf("Usage after Clear = (%d, %d), want (0, 0)", used, entries)
	}
	if _, ok := cache.Get("entry"); ok {
		t.Fatal("cleared entry was returned")
	}
}

func TestCacheStartupBoundsUndeletableOverflowMetadata(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.bin", "b.bin", "c.bin", "d.bin", "e.bin"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), cacheFileMode); err != nil {
			t.Fatal(err)
		}
	}
	cache := NewCache(dir, 100)
	cache.maxEntries = 2
	cache.removeFile = func(string) error { return errors.New("read-only") }
	cache.mu.Lock()
	cache.ensureInitLocked()
	indexed := len(cache.entries)
	overflow := cache.overflowEntries
	cache.mu.Unlock()
	if indexed > 2 {
		t.Fatalf("indexed entries = %d, want <= 2", indexed)
	}
	if overflow != 3 {
		t.Fatalf("overflow entries = %d, want 3", overflow)
	}
	if used, _, entries := cache.Usage(); used != 5 || entries != 5 {
		t.Fatalf("Usage = (%d bytes, %d entries), want (5, 5)", used, entries)
	}
	if err := cache.Put("new", []byte("x")); !errors.Is(err, ErrCacheFull) {
		t.Fatalf("Put with undeletable overflow = %v, want ErrCacheFull", err)
	}
	if err := cache.Clear(); err != nil {
		t.Fatal(err)
	}
	if used, _, entries := cache.Usage(); used != 0 || entries != 0 {
		t.Fatalf("Usage after Clear = (%d bytes, %d entries), want (0, 0)", used, entries)
	}
}

func TestCachePutGetRoundTrip(t *testing.T) {
	c := NewCache(t.TempDir(), 1<<20)
	want := []byte("thumbnail-bytes")
	if err := c.Put("100-200", want); err != nil {
		t.Fatalf("put: %v", err)
	}
	got, ok := c.Get("100-200")
	if !ok {
		t.Fatalf("get miss after put")
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestCacheGetAndHasRejectEntrySymlink(t *testing.T) {
	dir := t.TempDir()
	cache := NewCache(dir, 1<<20)
	key := "entry-symlink"
	if err := cache.Put(key, []byte("cached")); err != nil {
		t.Fatal(err)
	}
	entryPath := filepath.Join(dir, cacheRelativeName(key))
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("private external file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(entryPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, entryPath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if _, ok := cache.Get(key); ok {
		t.Fatal("Get followed a symlinked cache entry")
	}
	if cache.Has(key) {
		t.Fatal("Has accepted a symlinked cache entry")
	}
	contents, err := os.ReadFile(outside)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != "private external file" {
		t.Fatalf("external file was modified: %q", contents)
	}
}

func TestCacheValidatorStopsDiskAccessAfterVolumeDisappears(t *testing.T) {
	dir := t.TempDir()
	mounted := true
	cache := NewCacheWithValidator(dir, 1<<20, func() error {
		if !mounted {
			return errors.New("selected cache volume is no longer mounted")
		}
		return nil
	})

	if err := cache.Put("before-unmount", []byte("cached")); err != nil {
		t.Fatal(err)
	}
	beforePath := filepath.Join(dir, cacheRelativeName("before-unmount"))
	if _, err := os.Stat(beforePath); err != nil {
		t.Fatalf("expected initial cache entry: %v", err)
	}

	mounted = false
	if _, ok := cache.Get("before-unmount"); ok {
		t.Fatal("cache read succeeded after the selected volume became unavailable")
	}
	if cache.Has("before-unmount") {
		t.Fatal("cache Has succeeded after the selected volume became unavailable")
	}
	if err := cache.Put("after-unmount", []byte("must-not-write")); err == nil {
		t.Fatal("cache write succeeded after the selected volume became unavailable")
	}
	if err := cache.Clear(); err == nil {
		t.Fatal("cache clear succeeded after the selected volume became unavailable")
	}
	if _, err := os.Stat(beforePath); err != nil {
		t.Fatalf("unavailable cache was modified while unmounted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, cacheRelativeName("after-unmount"))); !os.IsNotExist(err) {
		t.Fatalf("cache entry was written after unmount: %v", err)
	}
}

func TestCacheRemoveIfAvailablePinsRootAgainstPathReplacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an opened cache directory is not supported on Windows")
	}
	parent := filepath.Join(t.TempDir(), "cache-parent")
	if err := os.Mkdir(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "thumbnails")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "orphan.tmp")
	if err := os.WriteFile(path, []byte("old cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	cache := NewCacheWithValidator(dir, 1<<20, nil)
	oldParent := parent + "-opened"
	calls := 0
	cache.validateDir = func() error {
		calls++
		if calls == 3 {
			if err := os.Rename(dir, oldParent); err != nil {
				return err
			}
			if err := os.Mkdir(dir, 0o700); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, "orphan.tmp"), []byte("underlying file"), 0o600); err != nil {
				return err
			}
		}
		return nil
	}

	cache.removeIfAvailable(path)
	got, err := os.ReadFile(filepath.Join(dir, "orphan.tmp"))
	if err != nil || string(got) != "underlying file" {
		t.Fatalf("underlying replacement changed: contents=%q err=%v", got, err)
	}
}

func TestCacheClearPinsParentAgainstPathReplacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an opened cache parent is not supported on Windows")
	}
	parent := filepath.Join(t.TempDir(), "cache-parent")
	if err := os.Mkdir(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "thumbnails")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "old.bin"), []byte("mounted cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	cache := NewCacheWithValidator(dir, 1<<20, nil)
	openedParent := parent + "-opened"
	underlyingFile := filepath.Join(dir, "keep.bin")
	calls := 0
	cache.validateDir = func() error {
		calls++
		if calls == 5 {
			if err := os.Rename(parent, openedParent); err != nil {
				return err
			}
			if err := os.Mkdir(parent, 0o700); err != nil {
				return err
			}
			if err := os.Mkdir(dir, 0o700); err != nil {
				return err
			}
			if err := os.WriteFile(underlyingFile, []byte("underlying file"), 0o600); err != nil {
				return err
			}
		}
		return nil
	}

	if err := cache.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	got, err := os.ReadFile(underlyingFile)
	if err != nil || string(got) != "underlying file" {
		t.Fatalf("underlying replacement changed: contents=%q err=%v", got, err)
	}
}
func TestCacheRemovalRejectsSymlinkedShardParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating directory symlinks may require elevated privileges on Windows")
	}
	dir := t.TempDir()
	cache := NewCache(dir, 1<<20)
	outside := t.TempDir()
	name := filepath.Join("ab", "cd", "victim.bin")
	if err := os.MkdirAll(filepath.Join(outside, "cd"), 0o700); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outside, "cd", "victim.bin")
	if err := os.WriteFile(outsideFile, []byte("keep outside cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "ab")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if err := cache.removeRelativeFile(name, filepath.Join(dir, name)); err == nil {
		t.Fatal("expected removal through a symlinked shard parent to fail")
	}
	if got, err := os.ReadFile(outsideFile); err != nil || string(got) != "keep outside cache" {
		t.Fatalf("outside cache file changed: contents=%q err=%v", got, err)
	}
}

func TestCachePutRejectsSymlinkedShardDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cache")
	outside := t.TempDir()
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	key := "symlinked-shard"
	relative := cacheRelativeName(key)
	firstShard := filepath.Join(root, strings.Split(relative, string(filepath.Separator))[0])
	if err := os.Symlink(outside, firstShard); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	cache := NewCache(root, 1<<20)
	if err := cache.Put(key, []byte("must stay in cache root")); err == nil {
		t.Fatal("Put accepted a cache shard that redirects through a symlink")
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("outside symlink target was modified: %v", entries)
	}
}

func TestCacheConcurrentSameKeyWritesKeepAccurateAccounting(t *testing.T) {
	cache := NewCache(t.TempDir(), 1<<20)
	const writers = 64
	start := make(chan struct{})
	var wait sync.WaitGroup
	for i := 1; i <= writers; i++ {
		data := bytes.Repeat([]byte{byte(i)}, i*17)
		wait.Go(func() {
			<-start
			if err := cache.Put("shared", data); err != nil {
				t.Errorf("Put: %v", err)
			}
		})
	}
	close(start)
	wait.Wait()

	stored, ok := cache.Get("shared")
	if !ok {
		t.Fatal("shared cache entry missing")
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	elem := cache.entries[cacheRelativeName("shared")]
	if elem == nil {
		t.Fatal("shared cache index entry missing")
	}
	indexed := elem.Value.(entry).size
	if indexed != int64(len(stored)) || cache.used != indexed {
		t.Fatalf("disk=%d indexed=%d used=%d", len(stored), indexed, cache.used)
	}
}

func TestCacheMissReturnsFalse(t *testing.T) {
	c := NewCache(t.TempDir(), 1<<20)
	if _, ok := c.Get("nope"); ok {
		t.Fatalf("expected miss")
	}
}

func TestNilCacheIsDisabled(t *testing.T) {
	var c *Cache
	if err := c.Put("k", []byte("v")); err != nil {
		t.Fatalf("nil put: %v", err)
	}
	if _, ok := c.Get("k"); ok {
		t.Fatalf("nil cache should always miss")
	}
}

func TestCacheEvictsToStayWithinBudget(t *testing.T) {
	dir := t.TempDir()
	c := NewCache(dir, 250)
	val := bytes.Repeat([]byte{1}, 100)

	if err := c.Put("a", val); err != nil {
		t.Fatalf("put a: %v", err)
	}
	if err := c.Put("b", val); err != nil {
		t.Fatalf("put b: %v", err)
	}
	if err := c.Put("c", val); err != nil { // 300 bytes total > 250 budget
		t.Fatalf("put c: %v", err)
	}

	c.mu.Lock()
	used, count := c.used, len(c.entries)
	c.mu.Unlock()
	if used > 250 {
		t.Fatalf("used = %d, want <= 250", used)
	}
	if count != 2 {
		t.Fatalf("entries = %d, want 2", count)
	}

	// The on-disk file count must match the in-memory index.
	bins := 0
	err := filepath.WalkDir(dir, func(_ string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && filepath.Ext(entry.Name()) == cacheFileSuffix {
			bins++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk cache: %v", err)
	}
	if bins != 2 {
		t.Fatalf("on-disk thumbnails = %d, want 2", bins)
	}
}

func TestCacheEvictsLeastRecentlyUsed(t *testing.T) {
	c := NewCache(t.TempDir(), 250)
	val := bytes.Repeat([]byte{2}, 100)

	mustPut := func(k string) {
		if err := c.Put(k, val); err != nil {
			t.Fatalf("put %s: %v", k, err)
		}
		time.Sleep(2 * time.Millisecond) // separate recency timestamps
	}

	mustPut("a")
	mustPut("b")
	if _, ok := c.Get("a"); !ok { // touch a so b becomes the oldest
		t.Fatalf("get a miss")
	}
	time.Sleep(2 * time.Millisecond)
	mustPut("c") // 300 > 250 -> evict the LRU, which is b

	if _, ok := c.Get("b"); ok {
		t.Fatalf("b should have been evicted as least-recently-used")
	}
	if _, ok := c.Get("a"); !ok {
		t.Fatalf("a should survive (recently used)")
	}
	if _, ok := c.Get("c"); !ok {
		t.Fatalf("c should survive (just written)")
	}
}

func TestCacheReloadsIndexFromDisk(t *testing.T) {
	dir := t.TempDir()
	first := NewCache(dir, 1<<20)
	if err := first.Put("persist", []byte("survives-restart")); err != nil {
		t.Fatalf("put: %v", err)
	}

	// A fresh cache over the same dir must rebuild its index by scanning.
	second := NewCache(dir, 1<<20)
	got, ok := second.Get("persist")
	if !ok {
		t.Fatalf("reloaded cache missed a persisted entry")
	}
	if string(got) != "survives-restart" {
		t.Fatalf("got %q, want survives-restart", got)
	}
}

func TestCacheCleansStrayTempFiles(t *testing.T) {
	dir := t.TempDir()
	stray := filepath.Join(dir, cacheTempPrefix+"leftover")
	if err := os.WriteFile(stray, []byte("interrupted"), 0o600); err != nil {
		t.Fatalf("write stray: %v", err)
	}

	c := NewCache(dir, 1<<20)
	// Force an index build (and thus temp cleanup).
	c.mu.Lock()
	c.ensureInitLocked()
	c.mu.Unlock()

	if _, err := os.Stat(stray); !os.IsNotExist(err) {
		t.Fatalf("stray temp file not cleaned: %v", err)
	}
}

type cacheReadErrorReader struct{ err error }

func (r cacheReadErrorReader) Read([]byte) (int, error) { return 0, r.err }

func TestReadCacheEntryLimitedRequiresCompleteContents(t *testing.T) {
	got, err := readCacheEntryLimited(strings.NewReader("complete"), int64(len("complete")), 32)
	if err != nil || string(got) != "complete" {
		t.Fatalf("complete read = %q, %v", got, err)
	}

	if got, err := readCacheEntryLimited(strings.NewReader("short"), int64(len("expected")), 32); err == nil || got != nil {
		t.Fatalf("short read = %q, %v; want a size-change error", got, err)
	}

	readErr := errors.New("temporary storage read failure")
	if got, err := readCacheEntryLimited(cacheReadErrorReader{err: readErr}, 8, 32); !errors.Is(err, readErr) || got != nil {
		t.Fatalf("failed read = %q, %v; want preserved read error", got, err)
	}

	if got, err := readCacheEntryLimited(strings.NewReader("too large"), 9, 4); err == nil || got != nil {
		t.Fatalf("oversized read = %q, %v; want limit error", got, err)
	}
}

func TestCacheGetLimitedRejectsOversizedEntry(t *testing.T) {
	cache := NewCache(t.TempDir(), 1<<20)
	if err := cache.Put("large", []byte("12345")); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.GetLimited("large", 4); ok {
		t.Fatal("oversized entry returned")
	}
	if raw, ok := cache.GetLimited("large", 5); !ok || string(raw) != "12345" {
		t.Fatalf("bounded entry=%q,%v", raw, ok)
	}
}

func TestCacheUsesCollisionResistantShardedPaths(t *testing.T) {
	dir := t.TempDir()
	cache := NewCache(dir, 1<<20)
	for key, value := range map[string]string{"a/b": "slash", "a?b": "question"} {
		if err := cache.Put(key, []byte(value)); err != nil {
			t.Fatal(err)
		}
	}
	for key, want := range map[string]string{"a/b": "slash", "a?b": "question"} {
		got, ok := cache.Get(key)
		if !ok || string(got) != want {
			t.Fatalf("get %q=%q,%v want %q", key, got, ok, want)
		}
		rel := cacheRelativeName(key)
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) != 3 || len(parts[0]) != 2 || len(parts[1]) != 2 {
			t.Fatalf("relative cache path %q is not two-level sharded", rel)
		}
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Fatalf("stat sharded entry: %v", err)
		}
	}
}

func TestCacheBoundsIndexedEntriesAndReloadsShards(t *testing.T) {
	dir := t.TempDir()
	cache := NewCache(dir, 1<<20)
	cache.maxEntries = 2
	for _, key := range []string{"one", "two", "three"} {
		if err := cache.Put(key, []byte(key)); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	if cache.Has("one") {
		t.Fatal("oldest entry survived the entry-count bound")
	}

	reloaded := NewCache(dir, 1<<20)
	reloaded.maxEntries = 2
	for _, key := range []string{"two", "three"} {
		got, ok := reloaded.Get(key)
		if !ok || string(got) != key {
			t.Fatalf("reloaded %q=%q,%v", key, got, ok)
		}
	}
}

func TestCacheShardsAndFilesKeepPrivatePermissions(t *testing.T) {
	dir := t.TempDir()
	cache := NewCache(dir, 1<<20)
	if err := cache.Put("private", []byte("thumbnail")); err != nil {
		t.Fatal(err)
	}
	rel := cacheRelativeName("private")
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for _, path := range []string{dir, filepath.Join(dir, parts[0]), filepath.Join(dir, parts[0], parts[1])} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != cacheDirMode {
			t.Fatalf("directory %s mode=%o, want %o", path, info.Mode().Perm(), cacheDirMode)
		}
	}
	info, err := os.Stat(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != cacheFileMode {
		t.Fatalf("file mode=%o, want %o", info.Mode().Perm(), cacheFileMode)
	}
}

func TestCacheReadsLegacyFlatEntryAndMigratesOnPut(t *testing.T) {
	dir := t.TempDir()
	key := "legacy/key"
	legacyPath := filepath.Join(dir, legacyFileName(key))
	if err := os.WriteFile(legacyPath, []byte("legacy"), cacheFileMode); err != nil {
		t.Fatal(err)
	}
	cache := NewCache(dir, 1<<20)
	if got, ok := cache.Get(key); !ok || string(got) != "legacy" {
		t.Fatalf("legacy get=%q,%v", got, ok)
	}
	if err := cache.Put(key, []byte("sharded")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("legacy cache file remains after migration: %v", err)
	}
	if got, ok := cache.Get(key); !ok || string(got) != "sharded" {
		t.Fatalf("sharded get=%q,%v", got, ok)
	}
}

func TestCacheHasPreservesIndexWhenVolumeValidationFailsAfterPathCheck(t *testing.T) {
	dir := t.TempDir()
	checks := 0
	failAt := 0
	cache := NewCacheWithValidator(dir, 1<<20, func() error {
		checks++
		if failAt != 0 && checks == failAt {
			return errors.New("selected cache volume is temporarily unavailable")
		}
		return nil
	})
	if err := cache.Put("preserve-index", []byte("cached bytes")); err != nil {
		t.Fatal(err)
	}
	entryPath := filepath.Join(dir, cacheRelativeName("preserve-index"))
	if _, err := os.Stat(entryPath); err != nil {
		t.Fatalf("expected initial cache entry: %v", err)
	}

	// With the index already initialized, Has validates once on entry,
	// then validates the opened cache root at its final identity check. Fail at
	// that point and ensure the existing index entry survives the interruption.
	checks = 0
	failAt = 4
	if cache.Has("preserve-index") {
		t.Fatal("Has succeeded after the cache volume became unavailable")
	}

	failAt = 0
	checks = 0
	if !cache.Has("preserve-index") {
		t.Fatal("Has did not recover the still-existing entry after the volume returned")
	}
	got, ok := cache.Get("preserve-index")
	if !ok || string(got) != "cached bytes" {
		t.Fatalf("Get after temporary validation failure = %q,%v; want cached bytes", got, ok)
	}
}

func TestCachePreservesIndexWhenVolumeDisappearsDuringPathLookup(t *testing.T) {
	for _, operation := range []string{"Has", "GetLimited"} {
		t.Run(operation, func(t *testing.T) {
			dir := t.TempDir()
			relocated := dir + "-selected-volume"
			checks := 0
			failAt := 0
			replaceAt := 0
			var replaceErr error
			cache := NewCacheWithValidator(dir, 1<<20, func() error {
				checks++
				if replaceAt != 0 && checks == replaceAt {
					if err := os.Rename(dir, relocated); err != nil {
						replaceErr = err
						return err
					}
					if err := os.Mkdir(dir, 0o700); err != nil {
						replaceErr = err
						return err
					}
				}
				if failAt != 0 && checks == failAt {
					return errors.New("selected cache volume is temporarily unavailable")
				}
				return nil
			})
			if err := cache.Put("preserve-index-during-lookup", []byte("cached bytes")); err != nil {
				t.Fatal(err)
			}

			// The second validation runs immediately before the path lookup. Move
			// the selected directory away and expose an empty replacement so the
			// lookup itself fails with ENOENT. The following validation reports
			// that the selected volume disappeared.
			checks = 0
			replaceAt = 2
			failAt = 3
			switch operation {
			case "Has":
				if cache.Has("preserve-index-during-lookup") {
					t.Fatal("Has succeeded after the selected cache path was replaced")
				}
			case "GetLimited":
				if _, ok := cache.GetLimited("preserve-index-during-lookup", 1024); ok {
					t.Fatal("GetLimited succeeded after the selected cache path was replaced")
				}
			}
			if replaceErr != nil {
				t.Fatalf("simulate selected-volume replacement: %v", replaceErr)
			}

			if err := os.Remove(dir); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(relocated, dir); err != nil {
				t.Fatal(err)
			}
			checks = 0
			replaceAt = 0
			failAt = 0
			got, ok := cache.Get("preserve-index-during-lookup")
			if !ok || string(got) != "cached bytes" {
				t.Fatalf("%s did not recover the indexed entry after remount: %q,%v", operation, got, ok)
			}
		})
	}
}

func TestCacheDoesNotForgetConcurrentReplacementAfterLookupFailure(t *testing.T) {
	for _, operation := range []string{"Has", "GetLimited"} {
		t.Run(operation, func(t *testing.T) {
			dir := t.TempDir()
			key := "concurrent-replacement"
			var checks atomic.Int32
			var pause atomic.Bool
			// GetLimited opens and validates a pinned root (three volume
			// checks) before observing ENOENT, then forgetIfAvailable performs
			// the sixth check immediately before taking the index lock. Has
			// reaches its corresponding post-lookup cleanup check at five.
			pauseAt := int32(6)
			if operation == "Has" {
				pauseAt = 5
			}
			entered := make(chan struct{})
			release := make(chan struct{})
			var releaseOnce sync.Once
			defer releaseOnce.Do(func() { close(release) })

			cache := NewCacheWithValidator(dir, 1<<20, func() error {
				if pause.Load() && checks.Add(1) == pauseAt {
					close(entered)
					<-release
				}
				return nil
			})
			if err := cache.Put(key, []byte("old bytes")); err != nil {
				t.Fatal(err)
			}
			entryPath := filepath.Join(dir, cacheRelativeName(key))
			if err := os.Remove(entryPath); err != nil {
				t.Fatal(err)
			}

			pause.Store(true)
			lookupDone := make(chan bool, 1)
			go func() {
				if operation == "Has" {
					lookupDone <- cache.Has(key)
					return
				}
				_, ok := cache.GetLimited(key, 1024)
				lookupDone <- ok
			}()

			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("lookup did not reach the stale-entry cleanup check")
			}

			// Publish a replacement while cleanup is paused after its own
			// volume validation but before it takes the index lock.
			if err := cache.Put(key, []byte("replacement bytes")); err != nil {
				t.Fatalf("publish replacement entry: %v", err)
			}
			releaseOnce.Do(func() { close(release) })
			select {
			case result := <-lookupDone:
				if result {
					t.Fatal("lookup unexpectedly succeeded after the original file was removed")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("lookup did not finish after stale-entry cleanup resumed")
			}

			got, ok := cache.Get(key)
			if !ok || string(got) != "replacement bytes" {
				t.Fatalf("replacement entry was lost after %s cleanup: %q,%v", operation, got, ok)
			}
		})
	}
}

func TestCacheReindexesWhenTempCleanupFailsDuringVolumeLoss(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not permit renaming an open directory handle")
	}
	dir := t.TempDir()
	relocated := dir + "-selected-volume"
	watchTemp := false
	triggered := false
	unavailable := false
	var replaceErr error
	cache := NewCacheWithValidator(dir, 1<<20, func() error {
		if unavailable {
			return errors.New("selected cache volume is temporarily unavailable")
		}
		if watchTemp && !triggered {
			foundTemp := false
			if err := filepath.WalkDir(dir, func(_ string, entry os.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if !entry.IsDir() && strings.HasPrefix(entry.Name(), cacheTempPrefix) {
					foundTemp = true
				}
				return nil
			}); err != nil {
				return err
			}
			if foundTemp {
				triggered = true
				if err := os.Rename(dir, relocated); err != nil {
					replaceErr = err
					return err
				}
				if err := os.Mkdir(dir, 0o700); err != nil {
					replaceErr = err
					return err
				}
				unavailable = true
				return errors.New("selected cache volume disappeared while cleaning a temp file")
			}
		}
		return nil
	})

	if err := cache.Put("known", []byte("known bytes")); err != nil {
		t.Fatal(err)
	}
	watchTemp = true
	if err := cache.Put("interrupted", []byte("interrupted bytes")); err == nil {
		t.Fatal("expected Put to report the selected volume loss during temp cleanup")
	}
	if !triggered {
		t.Fatal("test did not replace the selected volume while a temp file existed")
	}
	if replaceErr != nil {
		t.Fatalf("simulate selected-volume replacement: %v", replaceErr)
	}

	cache.mu.Lock()
	dirtyAfterFailure := cache.indexDirty
	cache.mu.Unlock()
	if !dirtyAfterFailure {
		t.Fatal("index was not marked dirty after temporary-file cleanup failed")
	}
	tempCount := 0
	if err := filepath.WalkDir(relocated, func(_ string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), cacheTempPrefix) {
			tempCount++
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if tempCount != 1 {
		t.Fatalf("temporary files remaining on the selected volume = %d, want 1", tempCount)
	}

	// Restore the exact selected volume. The next access must rebuild the
	// index, remove the abandoned temp, and only then allow normal cache use.
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(relocated, dir); err != nil {
		t.Fatal(err)
	}
	unavailable = false

	if got, ok := cache.Get("known"); !ok || string(got) != "known bytes" {
		t.Fatalf("known entry after cache-index recovery = %q,%v", got, ok)
	}
	if got, ok := cache.Get("interrupted"); ok {
		t.Fatalf("interrupted entry was unexpectedly indexed: %q", got)
	}
	if err := filepath.WalkDir(dir, func(_ string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), cacheTempPrefix) {
			t.Errorf("orphan thumbnail temp remains after index rebuild: %s", entry.Name())
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	used, _, entries := cache.Usage()
	if used != int64(len("known bytes")) || entries != 1 {
		t.Fatalf("cache usage after recovery = %d bytes, %d entries; want %d bytes, 1 entry", used, entries, len("known bytes"))
	}
}

func TestCacheReindexesEntryPublishedBeforeVolumeDisappears(t *testing.T) {
	dir := t.TempDir()
	key := "published-before-volume-loss"
	entryPath := filepath.Join(dir, cacheRelativeName(key))
	unavailable := false
	triggered := false
	cache := NewCacheWithValidator(dir, 1<<20, func() error {
		if unavailable {
			return errors.New("selected cache volume is temporarily unavailable")
		}
		if !triggered {
			if _, err := os.Lstat(entryPath); err == nil {
				triggered = true
				unavailable = true
				return errors.New("selected cache volume disappeared after publishing")
			}
		}
		return nil
	})

	if err := cache.Put(key, []byte("published bytes")); err == nil {
		t.Fatal("expected Put to report the selected-volume loss after publishing")
	}
	if !triggered {
		t.Fatal("test did not trigger volume loss after the cache entry was published")
	}
	if _, err := os.Stat(entryPath); err != nil {
		t.Fatalf("published cache entry was unexpectedly removed: %v", err)
	}

	unavailable = false
	if !cache.Has(key) {
		t.Fatal("cache did not rebuild its index after the selected volume returned")
	}
	got, ok := cache.Get(key)
	if !ok || string(got) != "published bytes" {
		t.Fatalf("Get after index rebuild = %q,%v; want published bytes", got, ok)
	}
}

func TestCacheHasRejectsVolumeLossWhilePinningRoot(t *testing.T) {
	dir := t.TempDir()
	relocated := dir + "-selected-volume"
	key := "has-pinned-root"
	checks := 0
	armed := false
	unavailable := false
	var replaceErr error
	cache := NewCacheWithValidator(dir, 1<<20, func() error {
		checks++
		if unavailable {
			return errors.New("selected cache volume is temporarily unavailable")
		}
		// Has first validates its call, then openPinnedRoot checks before
		// opening, after pinning the parent, and after pinning the cache root.
		// Replace the selected root at that final check: a path-based Has could
		// incorrectly return a hit based on the ordinary mount-point directory.
		if armed && checks == 4 {
			if err := os.Rename(dir, relocated); err != nil {
				replaceErr = err
				return err
			}
			if err := os.Mkdir(dir, 0o700); err != nil {
				replaceErr = err
				return err
			}
			unavailable = true
			return errors.New("selected cache volume disappeared while pinning root")
		}
		return nil
	})
	if err := cache.Put(key, []byte("selected-volume bytes")); err != nil {
		t.Fatal(err)
	}

	checks = 0
	armed = true
	if cache.Has(key) {
		t.Fatal("Has reported a hit after the selected cache root disappeared")
	}
	armed = false
	if replaceErr != nil {
		t.Fatalf("simulate selected-volume replacement: %v", replaceErr)
	}

	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(relocated, dir); err != nil {
		t.Fatal(err)
	}
	unavailable = false
	checks = 0
	got, ok := cache.Get(key)
	if !ok || string(got) != "selected-volume bytes" {
		t.Fatalf("cache entry did not recover after remount: %q,%v", got, ok)
	}
}

func TestCacheRemoveLockedPreservesIndexWhenVolumeDisappearsDuringLookup(t *testing.T) {
	dir := t.TempDir()
	relocated := dir + "-selected-volume"
	key := "eviction-volume-loss"
	checks := 0
	armed := false
	unavailable := false
	var replaceErr error
	cache := NewCacheWithValidator(dir, 1<<20, func() error {
		checks++
		if unavailable {
			return errors.New("selected cache volume is temporarily unavailable")
		}
		if armed && checks == 1 {
			if err := os.Rename(dir, relocated); err != nil {
				replaceErr = err
				return err
			}
			if err := os.Mkdir(dir, 0o700); err != nil {
				replaceErr = err
				return err
			}
			unavailable = true
		}
		return nil
	})
	if err := cache.Put(key, []byte("cached bytes")); err != nil {
		t.Fatal(err)
	}

	checks = 0
	armed = true
	cache.mu.Lock()
	removed := cache.removeLocked(cacheRelativeName(key))
	_, indexed := cache.entries[cacheRelativeName(key)]
	cache.mu.Unlock()
	armed = false
	if replaceErr != nil {
		t.Fatalf("simulate selected-volume replacement: %v", replaceErr)
	}
	if removed {
		t.Fatal("eviction succeeded after the selected volume disappeared")
	}
	if !indexed {
		t.Fatal("eviction forgot an entry from the temporarily unavailable selected volume")
	}

	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(relocated, dir); err != nil {
		t.Fatal(err)
	}
	unavailable = false
	checks = 0
	got, ok := cache.Get(key)
	if !ok || string(got) != "cached bytes" {
		t.Fatalf("cache entry did not recover after remount: %q,%v", got, ok)
	}
}

func TestCacheEvictionCannotRemoveConcurrentUnindexedReplacement(t *testing.T) {
	dir := t.TempDir()
	entryPath := filepath.Join(dir, cacheRelativeName("shared"))
	var pauseFirst atomic.Bool
	var pauseClaimed atomic.Bool
	var resumeExpected atomic.Bool
	firstTempReady := make(chan struct{})
	firstResumed := make(chan struct{})
	releaseFirst := make(chan struct{})
	var releaseFirstOnce sync.Once
	defer releaseFirstOnce.Do(func() { close(releaseFirst) })
	var evictionOnce sync.Once
	evictionStarted := make(chan struct{})
	releaseEviction := make(chan struct{})
	var releaseEvictionOnce sync.Once
	defer releaseEvictionOnce.Do(func() { close(releaseEviction) })
	publishedReplacement := make(chan struct{})
	var publishedOnce sync.Once

	cache := NewCacheWithValidator(dir, 10, func() error {
		if data, err := os.ReadFile(entryPath); err == nil && string(data) == "new!!" {
			publishedOnce.Do(func() { close(publishedReplacement) })
		}
		if pauseFirst.Load() && !pauseClaimed.Load() {
			foundTemp := false
			if err := filepath.WalkDir(dir, func(_ string, entry os.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if !entry.IsDir() && strings.HasPrefix(entry.Name(), cacheTempPrefix) {
					foundTemp = true
				}
				return nil
			}); err != nil {
				return err
			}
			if foundTemp && pauseClaimed.CompareAndSwap(false, true) {
				close(firstTempReady)
				<-releaseFirst
				if resumeExpected.CompareAndSwap(true, false) {
					close(firstResumed)
				}
			}
		}
		return nil
	})
	if err := cache.Put("shared", []byte("old!!")); err != nil {
		t.Fatal(err)
	}
	cache.removeFile = func(path string) error {
		evictionOnce.Do(func() {
			close(evictionStarted)
			<-releaseEviction
		})
		return os.Remove(path)
	}

	pauseFirst.Store(true)
	firstResult := make(chan error, 1)
	go func() { firstResult <- cache.Put("shared", []byte("new!!")) }()
	select {
	case <-firstTempReady:
	case <-time.After(5 * time.Second):
		t.Fatal("replacement Put did not pause with its temp file ready")
	}

	secondResult := make(chan error, 1)
	go func() { secondResult <- cache.Put("other", []byte("third")) }()
	select {
	case <-evictionStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("competing Put did not begin evicting the old indexed generation")
	}

	// Resume the replacement writer while eviction is paused after checking the
	// old file identity but before unlinking it. It must not publish until that
	// eviction has released the cache mutex.
	resumeExpected.Store(true)
	releaseFirstOnce.Do(func() { close(releaseFirst) })
	select {
	case <-firstResumed:
	case <-time.After(5 * time.Second):
		t.Fatal("replacement writer did not resume its pre-publication check")
	}
	select {
	case <-publishedReplacement:
		t.Fatal("replacement was published while eviction held the cache mutex")
	case <-time.After(150 * time.Millisecond):
	}
	current, err := os.ReadFile(entryPath)
	if err != nil || string(current) != "old!!" {
		t.Fatalf("on-disk entry during serialized eviction = %q, %v; want old generation", current, err)
	}

	releaseEvictionOnce.Do(func() { close(releaseEviction) })
	for name, result := range map[string]<-chan error{"replacement Put": firstResult, "competing Put": secondResult} {
		select {
		case err := <-result:
			if err != nil {
				t.Fatalf("%s failed: %v", name, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s did not finish after eviction resumed", name)
		}
	}

	if got, ok := cache.Get("shared"); !ok || string(got) != "new!!" {
		t.Fatalf("shared entry after competing eviction = %q,%v; want new generation", got, ok)
	}
	if got, ok := cache.Get("other"); !ok || string(got) != "third" {
		t.Fatalf("competing entry after replacement = %q,%v; want third", got, ok)
	}
}

func TestCacheBlocksWritesWhenStaleTempCannotBeRemoved(t *testing.T) {
	dir := t.TempDir()
	stalePath := filepath.Join(dir, cacheTempPrefix+"stale")
	staleBytes := bytes.Repeat([]byte("x"), 96)
	if err := os.WriteFile(stalePath, staleBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	cache := NewCache(dir, 128)
	cache.removeFile = func(string) error {
		return errors.New("stale cache temp is still in use")
	}

	if cache.Has("missing") {
		t.Fatal("unexpected cache hit")
	}
	if err := cache.Put("new", bytes.Repeat([]byte("y"), 64)); !errors.Is(err, ErrCacheFull) {
		t.Fatalf("Put with an undeletable stale temp = %v, want ErrCacheFull", err)
	}
	if _, err := os.Stat(stalePath); err != nil {
		t.Fatalf("undeletable stale temp unexpectedly disappeared: %v", err)
	}
	used, maxBytes, entries := cache.Usage()
	if used != int64(len(staleBytes)) || maxBytes != 128 || entries != 1 {
		t.Fatalf("usage after stale-temp cleanup failure = (%d,%d,%d), want (%d,128,1)",
			used, maxBytes, entries, len(staleBytes))
	}
}

func TestCacheDoesNotCommitIndexWhenShardDisappearsDuringWalk(t *testing.T) {
	dir := t.TempDir()
	key := "hidden-after-shard-disappears"
	relative := cacheRelativeName(key)
	shard := filepath.Join(dir, strings.Split(filepath.Clean(relative), string(filepath.Separator))[0])
	relocatedShard := shard + "-selected-volume"
	path := filepath.Join(dir, relative)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("hidden bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	// ensureInitLocked checks the cache root, visits the root directory, pins
	// it for mode repair, then visits the first shard. Remove that shard during
	// its callback so WalkDir receives ENOENT while trying to descend into it.
	checks := 0
	replaced := false
	cache := NewCache(dir, 1<<20)
	cache.validateDir = func() error {
		checks++
		if !replaced && checks == 7 {
			if err := os.Rename(shard, relocatedShard); err != nil {
				return err
			}
			replaced = true
		}
		return nil
	}

	if err := cache.Put("must-not-be-admitted", []byte("new bytes")); !errors.Is(err, ErrCacheFull) {
		t.Fatalf("Put after a shard disappears during index scan = %v, want ErrCacheFull", err)
	}
	if !replaced {
		t.Fatalf("test did not remove the shard during WalkDir; validator calls=%d", checks)
	}

	if err := os.Rename(relocatedShard, shard); err != nil {
		t.Fatalf("restore selected shard: %v", err)
	}
	if got, ok := cache.Get(key); !ok || string(got) != "hidden bytes" {
		t.Fatalf("entry hidden by the interrupted scan = %q,%v; want the surviving on-disk entry", got, ok)
	}
}

func TestCacheDoesNotCommitPartialIndexAfterTraversalError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permission checks differ on Windows")
	}
	dir := t.TempDir()
	cache := NewCache(dir, 1<<20)
	if err := cache.Put("known", []byte("known bytes")); err != nil {
		t.Fatal(err)
	}

	hiddenRelative := cacheRelativeName("hidden")
	firstShard := strings.Split(filepath.Clean(hiddenRelative), string(filepath.Separator))[0]
	blockedDir := filepath.Join(dir, firstShard)
	if err := os.MkdirAll(blockedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	hiddenPath := filepath.Join(dir, hiddenRelative)
	if err := os.MkdirAll(filepath.Dir(hiddenPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hiddenPath, []byte("hidden bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(blockedDir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(blockedDir, 0o700) })
	if _, err := os.ReadDir(blockedDir); err == nil {
		t.Skip("test process can still read mode-000 directories")
	}

	cache.mu.Lock()
	cache.indexDirty = true
	cache.mu.Unlock()
	if err := cache.Put("must-not-be-admitted", []byte("new bytes")); !errors.Is(err, ErrCacheFull) {
		t.Fatalf("Put after incomplete cache scan = %v, want ErrCacheFull", err)
	}

	if err := os.Chmod(blockedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if got, ok := cache.Get("known"); !ok || string(got) != "known bytes" {
		t.Fatalf("known entry after a complete retry = %q,%v", got, ok)
	}
	if got, ok := cache.Get("hidden"); !ok || string(got) != "hidden bytes" {
		t.Fatalf("entry in previously unreadable directory = %q,%v", got, ok)
	}
}


func TestCacheGetRejectsSymlinkedShardParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating directory symlinks may require elevated privileges on Windows")
	}
	dir := t.TempDir()
	cache := NewCache(dir, 1<<20)
	key := "read-through-symlinked-shard"
	if err := cache.Put(key, []byte("selected cache bytes")); err != nil {
		t.Fatal(err)
	}

	parts := strings.Split(filepath.Clean(cacheRelativeName(key)), string(filepath.Separator))
	if len(parts) != 3 {
		t.Fatalf("cache relative path = %q, want three components", cacheRelativeName(key))
	}
	shard := filepath.Join(dir, parts[0])
	relocatedShard := shard + "-selected-volume"
	externalRoot := t.TempDir()
	externalEntryDir := filepath.Join(externalRoot, parts[1])
	if err := os.MkdirAll(externalEntryDir, 0o700); err != nil {
		t.Fatal(err)
	}
	externalEntry := filepath.Join(externalEntryDir, parts[2])
	if err := os.WriteFile(externalEntry, []byte("outside cache root"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Preserve the cache's indexed entry, then replace its shard path with a
	// symlink to an unrelated directory containing a same-named file.
	if err := os.Rename(shard, relocatedShard); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(externalRoot, shard); err != nil {
		t.Skipf("create shard symlink: %v", err)
	}

	if got, ok := cache.Get(key); ok {
		t.Fatalf("Get followed a symlinked shard and returned %q", got)
	}
	if cache.Has(key) {
		t.Fatal("Has followed a symlinked shard and reported an external entry")
	}
	if got, err := os.ReadFile(externalEntry); err != nil || string(got) != "outside cache root" {
		t.Fatalf("external entry changed during cache lookup: %q, %v", got, err)
	}
	originalEntry := filepath.Join(relocatedShard, parts[1], parts[2])
	if got, err := os.ReadFile(originalEntry); err != nil || string(got) != "selected cache bytes" {
		t.Fatalf("selected cache entry was changed: %q, %v", got, err)
	}

	// Restore the original shard at its selected-volume path. A transient
	// symlink replacement must not have evicted the still-existing index entry.
	if err := os.Remove(shard); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(relocatedShard, shard); err != nil {
		t.Fatal(err)
	}
	if got, ok := cache.Get(key); !ok || string(got) != "selected cache bytes" {
		t.Fatalf("original entry was not visible after restoring its shard: %q,%v", got, ok)
	}
}


func TestCacheRejectsReplacementAtIndexedPath(t *testing.T) {
	dir := t.TempDir()
	cache := NewCache(dir, 1<<20)
	original := []byte("verified thumbnail bytes")
	if err := cache.Put("identity-check", original); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, cacheRelativeName("identity-check"))
	backup := path + ".original"
	if err := os.Rename(path, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("unindexed replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.Get("identity-check"); ok {
		t.Fatal("Get accepted a replacement file at the indexed shard path")
	}
	if cache.Has("identity-check") {
		t.Fatal("Has accepted a replacement file at the indexed shard path")
	}
	if used, _, entries := cache.Usage(); used != int64(len(original)) || entries != 1 {
		t.Fatalf("replacement changed indexed usage: used=%d entries=%d", used, entries)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(backup, path); err != nil {
		t.Fatal(err)
	}
	got, ok := cache.Get("identity-check")
	if !ok || !bytes.Equal(got, original) {
		t.Fatalf("restored indexed entry = %q,%v; want %q,true", got, ok, original)
	}
}

func TestCacheDoesNotTouchReplacementGeneration(t *testing.T) {
	cache := NewCache(t.TempDir(), 1<<20)
	if err := cache.Put("same-key", []byte("old")); err != nil {
		t.Fatal(err)
	}
	name := cacheRelativeName("same-key")
	cache.mu.Lock()
	oldElem := cache.entries[name]
	oldInfo := oldElem.Value.(entry).fileInfo
	cache.mu.Unlock()

	if err := cache.Put("same-key", []byte("new")); err != nil {
		t.Fatal(err)
	}
	if err := cache.Put("newest", []byte("newest")); err != nil {
		t.Fatal(err)
	}

	cache.mu.Lock()
	defer cache.mu.Unlock()
	current := cache.entries[name]
	if current == oldElem {
		t.Fatal("Put did not publish a new index generation")
	}
	front := cache.lru.Front()
	if cache.touchIfCurrentLocked(name, oldElem, oldInfo, oldInfo, time.Now()) {
		t.Fatal("stale lookup touched a replacement generation")
	}
	if cache.lru.Front() != front {
		t.Fatal("stale lookup changed LRU order for the replacement generation")
	}
}

func TestCacheDoesNotCommitIndexWhenVolumeDisappearsAfterWalk(t *testing.T) {
	dir := t.TempDir()
	seed := NewCache(dir, 1<<20)
	if err := seed.Put("walk-boundary", []byte("cached")); err != nil {
		t.Fatal(err)
	}

	// First measure the deterministic validator calls for this directory
	// layout. The guarded scan fails on the final call, which is the post-walk
	// validation immediately before the index would otherwise be committed.
	baselineChecks := 0
	probe := NewCacheWithValidator(dir, 1<<20, func() error {
		baselineChecks++
		return nil
	})
	probe.Usage()
	if baselineChecks == 0 {
		t.Fatal("probe scan did not validate the cache volume")
	}

	checks := 0
	cache := NewCacheWithValidator(dir, 1<<20, func() error {
		checks++
		if checks == baselineChecks {
			return errors.New("selected cache volume disappeared after traversal")
		}
		return nil
	})
	cache.Usage()

	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.inited {
		t.Fatal("cache committed its index after the selected volume became unavailable")
	}
	if cache.indexDirty {
		t.Fatal("volume unavailability should discard the partial scan, not mark it as a traversal error")
	}
	if len(cache.entries) != 0 || cache.used != 0 {
		t.Fatalf("partial index was retained: entries=%d used=%d", len(cache.entries), cache.used)
	}
}


package thumbnail

import (
	"container/heap"
	"container/list"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	// ErrCacheDisabled means the configured budget does not permit caching.
	ErrCacheDisabled = errors.New("thumbnail cache is disabled")
	// ErrCacheEntryTooLarge means one value cannot fit within the cache budget.
	ErrCacheEntryTooLarge = errors.New("thumbnail cache entry exceeds budget")
	// ErrCacheFull means existing files could not be evicted to reserve space.
	ErrCacheFull = errors.New("thumbnail cache is full")
)

const (
	cacheFileSuffix = ".bin"
	cacheTempPrefix = ".tmp-"
	cacheDirMode    = 0o700
	cacheFileMode   = 0o600

	// The byte budget normally limits the cache first. The entry cap also
	// bounds metadata for deployments containing millions of tiny files.
	defaultMaxCacheEntries = 64 << 10
)

// Cache is a size-capped, on-disk store of generated thumbnails. Values are
// opaque bytes keyed by an arbitrary string; the caller is responsible for any
// encryption of the value before Put (encrypted drives store ciphertext here).
//
// Eviction is least-recently-used, approximated by an in-memory "last used"
// timestamp that is refreshed on every Get and Put. The index is built once by
// scanning the directory on first use, so the cache survives app restarts.
//
// All methods are safe for concurrent use. A nil *Cache is valid and behaves
// as a disabled cache (Get always misses, Put is a no-op), which lets the
// caller treat caching as optional.
type Cache struct {
	dir          string
	validateDir  func() error
	maxBytes     int64
	maxEntries int

	mu      sync.Mutex
	entries map[string]*list.Element
	lru     *list.List
	used    int64
	pending int64
	// Overflow files could not be deleted during startup trimming. Keep their
	// footprint without retaining an unbounded path index; new writes stay
	// disabled until Clear or a later restart can clean them up.
	overflowBytes   int64
	overflowEntries int
	inited          bool
	indexDirty      bool
	active          int
	cond            *sync.Cond

	// removeFile is a test-only failure injector. Production removals use opened roots.
	removeFile func(string) error
}

type entry struct {
	name     string
	size     int64
	used     time.Time
	fileInfo os.FileInfo // identity of the published file represented by this index entry
}

// NewCache returns a cache rooted at dir, holding at most maxBytes of
// thumbnails. The directory is created lazily on first write.
func NewCache(dir string, maxBytes int64) *Cache {
	return NewCacheWithValidator(dir, maxBytes, nil)
}

// NewCacheWithValidator is NewCache with a check that runs before each disk
// operation. It is useful when the directory is on removable storage whose
// mount point can remain as an ordinary directory after the volume disappears.
func NewCacheWithValidator(dir string, maxBytes int64, validateDir func() error) *Cache {
	c := &Cache{
		dir:         dir,
		validateDir: validateDir,
		maxBytes:    maxBytes,
		maxEntries:  defaultMaxCacheEntries,
		entries:     make(map[string]*list.Element),
		lru:         list.New(),
	}
	c.cond = sync.NewCond(&c.mu)
	return c
}

func (c *Cache) checkDir() error {
	if c == nil || c.validateDir == nil {
		return nil
	}
	return c.validateDir()
}

// openPinnedRoot opens the thumbnail cache directory and verifies that the
// pathname still identifies the opened directory after volume validation.
// Once returned, all destructive operations can stay relative to this root
// even if the selected volume disappears.
func (c *Cache) openPinnedRoot() (*os.Root, error) {
	return c.openCacheRoot(false)
}

// openCacheRoot pins the cache directory through its parent. With create=true,
// the child is created relative to the opened parent rather than by resolving
// the full cache path after a removable volume may have disappeared.
func (c *Cache) openCacheRoot(create bool) (*os.Root, error) {
	if c == nil || c.dir == "" {
		return nil, errors.New("thumbnail cache: cache root is unavailable")
	}
	if err := c.checkDir(); err != nil {
		return nil, err
	}
	parentPath := filepath.Dir(c.dir)
	baseName := filepath.Base(c.dir)
	parent, err := os.OpenRoot(parentPath)
	if err != nil {
		return nil, fmt.Errorf("thumbnail cache: open cache parent: %w", err)
	}
	defer parent.Close()
	parentInfo, err := parent.Stat(".")
	if err != nil {
		return nil, fmt.Errorf("thumbnail cache: inspect cache parent: %w", err)
	}
	pathParentInfo, err := os.Lstat(parentPath)
	if err != nil || !pathParentInfo.IsDir() || !os.SameFile(parentInfo, pathParentInfo) {
		if err == nil {
			err = errors.New("cache parent changed while opening")
		}
		return nil, fmt.Errorf("thumbnail cache: cache parent changed: %w", err)
	}
	if err := c.checkDir(); err != nil {
		return nil, err
	}
	if create {
		if err := parent.Mkdir(baseName, cacheDirMode); err != nil && !os.IsExist(err) {
			return nil, fmt.Errorf("thumbnail cache: create cache root: %w", err)
		}
	}
	childInfo, err := parent.Lstat(baseName)
	if err != nil {
		return nil, fmt.Errorf("thumbnail cache: inspect cache root: %w", err)
	}
	if !childInfo.IsDir() {
		return nil, errors.New("thumbnail cache: cache root is not a real directory")
	}
	root, err := parent.OpenRoot(baseName)
	if err != nil {
		return nil, fmt.Errorf("thumbnail cache: open cache root: %w", err)
	}
	openedInfo, err := root.Stat(".")
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	if !os.SameFile(childInfo, openedInfo) {
		_ = root.Close()
		return nil, errors.New("thumbnail cache: cache root changed while opening")
	}
	pathInfo, err := os.Lstat(c.dir)
	if err != nil || !pathInfo.IsDir() || !os.SameFile(openedInfo, pathInfo) {
		_ = root.Close()
		if err == nil {
			err = errors.New("cache root changed while opening")
		}
		return nil, fmt.Errorf("thumbnail cache: cache root changed: %w", err)
	}
	if err := c.checkDir(); err != nil {
		_ = root.Close()
		return nil, err
	}
	return root, nil
}

func thumbnailRelativePath(rootPath, path string) (string, error) {
	relative, err := filepath.Rel(rootPath, path)
	if err != nil || relative == "." || relative == ".." || filepath.IsAbs(relative) ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("thumbnail cache: path escapes cache root")
	}
	return relative, nil
}

func checkDirectoryOnRoot(root *os.Root, name string) (os.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("thumbnail cache: shard path contains a non-directory or symlink")
	}
	return info, nil
}

func chmodDirectoryOnRoot(root *os.Root, name string) error {
	expected, err := checkDirectoryOnRoot(root, name)
	if err != nil {
		return err
	}
	directory, err := root.Open(name)
	if err != nil {
		return err
	}
	defer directory.Close()
	opened, err := directory.Stat()
	if err != nil {
		return err
	}
	current, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !opened.IsDir() || !os.SameFile(expected, opened) || !os.SameFile(opened, current) {
		return errors.New("thumbnail cache: directory changed while opening for chmod")
	}
	return directory.Chmod(cacheDirMode)
}

func createTempOnRoot(root *os.Root, pattern string) (*os.File, string, error) {
	if strings.ContainsAny(pattern, `/\\`) {
		return nil, "", errors.New("thumbnail cache: temp pattern contains a path separator")
	}
	prefix, suffix := pattern, ""
	if index := strings.LastIndex(pattern, "*"); index >= 0 {
		prefix, suffix = pattern[:index], pattern[index+1:]
	}
	for attempt := 0; attempt < 100; attempt++ {
		var token [16]byte
		if _, err := rand.Read(token[:]); err != nil {
			return nil, "", fmt.Errorf("thumbnail cache: generate temp name: %w", err)
		}
		name := prefix + hex.EncodeToString(token[:]) + suffix
		file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, cacheFileMode)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		return file, name, nil
	}
	return nil, "", errors.New("thumbnail cache: could not allocate a unique temp name")
}

func removeFileIfSameOnRoot(c *Cache, root *os.Root, name string, expected os.FileInfo) error {
	current, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !current.Mode().IsRegular() || !os.SameFile(expected, current) {
		return errors.New("thumbnail cache: file changed before cleanup")
	}
	if err := c.checkDir(); err != nil {
		return err
	}
	latest, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !latest.Mode().IsRegular() || !os.SameFile(expected, latest) {
		return errors.New("thumbnail cache: file changed before cleanup")
	}
	return root.Remove(name)
}

func touchFileOnRoot(c *Cache, root *os.Root, name string, expected os.FileInfo, now time.Time) error {
	clean, err := c.checkEntryParentOnRoot(root, name)
	if err != nil {
		return err
	}
	current, err := root.Lstat(clean)
	if err != nil {
		return err
	}
	if !current.Mode().IsRegular() || !os.SameFile(expected, current) {
		return errors.New("thumbnail cache: file changed before timestamp update")
	}
	if err := c.checkDir(); err != nil {
		return err
	}
	latest, err := root.Lstat(clean)
	if err != nil {
		return err
	}
	if !latest.Mode().IsRegular() || !os.SameFile(expected, latest) {
		return errors.New("thumbnail cache: file changed before timestamp update")
	}
	return root.Chtimes(clean, now, now)
}

func chmodFileOnRoot(root *os.Root, name string, expected os.FileInfo, mode os.FileMode) error {
	current, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !current.Mode().IsRegular() || !os.SameFile(expected, current) {
		return errors.New("thumbnail cache: file changed before chmod")
	}
	file, err := root.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return err
	}
	latest, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(expected, opened) || !os.SameFile(expected, latest) {
		return errors.New("thumbnail cache: file changed while opening for chmod")
	}
	return file.Chmod(mode)
}

func (c *Cache) removeRelativeFile(name, path string) error {
	if c.removeFile != nil {
		return c.removeFile(path)
	}
	root, err := c.openPinnedRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	clean, err := c.checkEntryParentOnRoot(root, name)
	if err != nil {
		return err
	}
	expectedInfo, err := root.Lstat(clean)
	if err != nil {
		return err
	}
	if !expectedInfo.Mode().IsRegular() {
		return errors.New("thumbnail cache: refusing to remove a non-regular entry")
	}
	if err := c.checkDir(); err != nil {
		return err
	}
	currentInfo, err := root.Lstat(clean)
	if err != nil {
		return err
	}
	if !currentInfo.Mode().IsRegular() || !os.SameFile(expectedInfo, currentInfo) {
		return errors.New("thumbnail cache: entry changed before removal")
	}
	if err := c.checkDir(); err != nil {
		return err
	}
	return root.Remove(clean)
}

func (c *Cache) removeEmptyDirectory(name string) {
	if name == "" || name == "." || name == ".." || filepath.IsAbs(name) || strings.HasPrefix(name, ".."+string(filepath.Separator)) {
		return
	}
	root, err := c.openPinnedRoot()
	if err != nil {
		return
	}
	defer root.Close()
	clean, err := c.checkEntryParentOnRoot(root, name)
	if err != nil {
		return
	}
	expectedInfo, err := root.Lstat(clean)
	if err != nil || !expectedInfo.IsDir() {
		return
	}
	if c.checkDir() != nil {
		return
	}
	currentInfo, err := root.Lstat(clean)
	if err != nil || !currentInfo.IsDir() || !os.SameFile(expectedInfo, currentInfo) {
		return
	}
	if c.checkDir() == nil {
		_ = root.Remove(clean)
	}
}

// removeIfAvailable never unlinks a path after the selected volume's identity
// check fails. The same absolute path may now refer to the underlying mount
// point rather than the removable filesystem that owns the cache.
func (c *Cache) removeIfAvailable(path string) error {
	relative, err := filepath.Rel(c.dir, path)
	if err != nil {
		return err
	}
	if relative == "." || relative == ".." || filepath.IsAbs(relative) ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return errors.New("thumbnail cache: cleanup path escapes cache root")
	}
	root, err := c.openPinnedRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	clean, err := c.checkEntryParentOnRoot(root, relative)
	if err != nil {
		return err
	}
	expectedInfo, err := root.Lstat(clean)
	if err != nil {
		return err
	}
	if !expectedInfo.Mode().IsRegular() {
		return errors.New("thumbnail cache: refusing to remove a non-regular cleanup entry")
	}
	if c.removeFile != nil {
		if err := removeFileIdentityCheck(root, clean, expectedInfo); err != nil {
			return err
		}
		if err := c.checkDir(); err != nil {
			return err
		}
		return c.removeFile(filepath.Join(c.dir, clean))
	}
	return removeFileIfSameOnRoot(c, root, clean, expectedInfo)
}

func (c *Cache) chmodDirectory(name string) error {
	root, err := c.openPinnedRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	if name != "." {
		clean, err := c.checkEntryParentOnRoot(root, name)
		if err != nil {
			return err
		}
		name = clean
	}
	return chmodDirectoryOnRoot(root, name)
}

func (c *Cache) checkEntryParentOnRoot(root *os.Root, name string) (string, error) {
	clean := filepath.Clean(name)
	if clean == "." || clean == ".." || filepath.IsAbs(clean) ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errors.New("thumbnail cache: invalid relative entry path")
	}
	current := ""
	for _, component := range strings.Split(filepath.Dir(clean), string(filepath.Separator)) {
		if component == "" || component == "." {
			continue
		}
		if current == "" {
			current = component
		} else {
			current = filepath.Join(current, component)
		}
		if _, err := checkDirectoryOnRoot(root, current); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return "", fmt.Errorf("thumbnail cache: entry parent directory is missing: %w", err)
			}
			return "", errors.New("thumbnail cache: entry path contains a non-directory or symlink")
		}
	}
	return clean, nil
}

func (c *Cache) checkEntryParent(name string) (string, error) {
	clean := filepath.Clean(name)
	if clean == "." || clean == ".." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errors.New("thumbnail cache: invalid relative entry path")
	}
	rootInfo, err := os.Lstat(c.dir)
	if err != nil {
		return "", err
	}
	if !rootInfo.IsDir() {
		return "", errors.New("thumbnail cache: cache root is not a real directory")
	}

	current := c.dir
	for _, component := range strings.Split(filepath.Dir(clean), string(filepath.Separator)) {
		if component == "" || component == "." {
			continue
		}
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", errors.New("thumbnail cache: entry path contains a non-directory or symlink")
		}
	}
	return filepath.Join(c.dir, clean), nil
}

func (c *Cache) checkEntryFile(name string) (string, error) {
	path, err := c.checkEntryParent(name)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("thumbnail cache: entry is not a regular file")
	}
	return path, nil
}

// openEntryFile opens a cache entry relative to a pinned cache root. Resolving
// the full absolute path after checking its parents would let a concurrent shard
// replacement redirect the read through a symlink outside the selected cache.
func (c *Cache) openEntryFile(name string) (*os.File, string, error) {
	root, err := c.openPinnedRoot()
	if err != nil {
		return nil, "", err
	}
	defer root.Close()

	clean, err := c.checkEntryParentOnRoot(root, name)
	if err != nil {
		return nil, "", err
	}
	pathInfo, err := root.Lstat(clean)
	if err != nil {
		return nil, "", err
	}
	if !pathInfo.Mode().IsRegular() {
		return nil, "", errors.New("thumbnail cache: entry is not a regular file")
	}
	file, err := root.Open(clean)
	if err != nil {
		return nil, "", err
	}
	openedInfo, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, "", err
	}
	currentInfo, err := root.Lstat(clean)
	if err != nil {
		_ = file.Close()
		return nil, "", err
	}
	if !openedInfo.Mode().IsRegular() || !currentInfo.Mode().IsRegular() ||
		!os.SameFile(pathInfo, openedInfo) || !os.SameFile(openedInfo, currentInfo) {
		_ = file.Close()
		return nil, "", errors.New("thumbnail cache: entry changed while opening")
	}
	return file, filepath.Join(c.dir, clean), nil
}

func (c *Cache) ensureEntryDirectory(path string) error {
	relative, err := thumbnailRelativePath(c.dir, path)
	if err != nil {
		return err
	}
	root, err := c.openCacheRoot(true)
	if err != nil {
		return err
	}
	defer root.Close()
	parts := strings.Split(relative, string(filepath.Separator))
	var current string
	for _, component := range parts {
		if component == "" || component == "." {
			continue
		}
		if current == "" {
			current = component
		} else {
			current = filepath.Join(current, component)
		}
		if err := c.checkDir(); err != nil {
			return err
		}
		if err := root.Mkdir(current, cacheDirMode); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		if _, err := checkDirectoryOnRoot(root, current); err != nil {
			return err
		}
	}
	if err := c.checkDir(); err != nil {
		return err
	}
	return nil
}

// Get returns the cached bytes for key and refreshes its recency. The boolean
// is false on a miss (including a disabled cache or an entry that vanished
// from disk underneath us).
func (c *Cache) Get(key string) ([]byte, bool) {
	return c.GetLimited(key, 64<<20)
}

// GetLimited bounds disk input before allocation, including files modified after
// the LRU index was built. Corrupt or oversized entries behave as a cache miss.
func (c *Cache) GetLimited(key string, limit int64) ([]byte, bool) {
	if c == nil || c.dir == "" || limit <= 0 || limit > 64<<20 || c.checkDir() != nil {
		return nil, false
	}
	c.mu.Lock()
	c.ensureInitLocked()
	name, known := c.lookupNameLocked(key)
	var expected *list.Element
	var expectedInfo os.FileInfo
	if known {
		expected = c.entries[name]
		expectedInfo = expected.Value.(entry).fileInfo
	}
	c.mu.Unlock()
	if !known || c.checkDir() != nil {
		return nil, false
	}

	file, _, err := c.openEntryFile(name)
	if errors.Is(err, os.ErrNotExist) {
		c.forgetIfAvailable(name, expected)
		return nil, false
	}
	if err != nil {
		return nil, false
	}
	// Register ownership immediately. The volume may disappear during the
	// validation below; every return after a successful open must still close
	// the descriptor (notably on Windows, where it can otherwise pin the file).
	defer file.Close()
	if c.checkDir() != nil {
		return nil, false
	}
	info, err := file.Stat()
	if err != nil || info.Size() <= 0 || info.Size() > limit ||
		expectedInfo == nil || !os.SameFile(expectedInfo, info) {
		return nil, false
	}
	data, err := readCacheEntryLimited(file, info.Size(), limit)
	if err != nil {
		// The file descriptor was successfully opened and identity-checked.
		// A read error or short read does not prove the indexed file vanished;
		// preserve the entry so a transient I/O problem can be retried.
		return nil, false
	}

	now := time.Now()
	c.mu.Lock()
	c.touchIfCurrentLocked(name, expected, expectedInfo, info, now)
	c.mu.Unlock()
	if root, err := c.openPinnedRoot(); err == nil {
		_ = touchFileOnRoot(c, root, name, info, now)
		_ = root.Close()
	}
	return data, true
}

// readCacheEntryLimited returns bytes only when the opened file yields its
// complete stat-reported size. A concurrent truncation can make io.ReadAll
// return a shorter slice with a nil error at EOF; that is not a valid cache hit.
func readCacheEntryLimited(reader io.Reader, expectedSize, limit int64) ([]byte, error) {
	if reader == nil || expectedSize <= 0 || limit <= 0 {
		return nil, errors.New("thumbnail cache: invalid entry read bounds")
	}
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("thumbnail cache: entry exceeds read limit")
	}
	if int64(len(data)) != expectedSize {
		return nil, errors.New("thumbnail cache: entry changed while reading")
	}
	return data, nil
}

// Has reports whether key is present and refreshes recency without reading the
// value. It is used by background schedulers that only need to avoid duplicate
// work; callers that need bytes should still use Get.
func (c *Cache) Has(key string) bool {
	if c == nil || c.dir == "" || c.checkDir() != nil {
		return false
	}
	c.mu.Lock()
	c.ensureInitLocked()
	name, known := c.lookupNameLocked(key)
	if !known {
		c.mu.Unlock()
		return false
	}
	expected := c.entries[name]
	expectedInfo := expected.Value.(entry).fileInfo
	c.mu.Unlock()

	// Pin the selected cache root before reporting a hit. A path-based Lstat
	// can race with an unmount and observe a coincidental file in the ordinary
	// mount-point directory; the pinned root validates volume identity again
	// and keeps the lookup on the selected filesystem.
	root, err := c.openPinnedRoot()
	if err != nil {
		return false
	}
	defer root.Close()
	clean, err := c.checkEntryParentOnRoot(root, name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			c.forgetIfAvailable(name, expected)
		}
		return false
	}
	info, err := root.Lstat(clean)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			c.forgetIfAvailable(name, expected)
		}
		return false
	}
	if !info.Mode().IsRegular() || expectedInfo == nil || !os.SameFile(expectedInfo, info) {
		// A replacement at the same shard path is not the indexed cache entry.
		// Keep the original index record so it can be found again if restored.
		return false
	}

	now := time.Now()
	c.mu.Lock()
	touched := c.touchIfCurrentLocked(name, expected, expectedInfo, info, now)
	c.mu.Unlock()
	if !touched {
		return false
	}
	_ = touchFileOnRoot(c, root, clean, info, now)
	return true
}

// Put stores data under key, replacing any previous value, and evicts the
// least-recently-used entries until the cache is within its size budget.
// Empty data is a no-op. Disabled or oversized caches return a typed error;
// a failed Put leaves the cache consistent.
func (c *Cache) Put(key string, data []byte) error {
	if c == nil || c.dir == "" || len(data) == 0 {
		return nil
	}
	if err := c.checkDir(); err != nil {
		return err
	}
	c.mu.Lock()
	if c.maxBytes <= 0 {
		c.mu.Unlock()
		return ErrCacheDisabled
	}
	if int64(len(data)) > c.maxBytes {
		c.mu.Unlock()
		return ErrCacheEntryTooLarge
	}
	// Build the index before publishing any temporary file. Otherwise the first
	// concurrent Put could classify another writer's live temp file as crash
	// residue and remove it before rename. Reserve the entire temporary file
	// while writing, so concurrent writers cannot exceed the disk budget.
	c.ensureInitLocked()
	if !c.reserveLocked(int64(len(data))) {
		c.mu.Unlock()
		return ErrCacheFull
	}
	c.active++
	c.mu.Unlock()
	reserved := true
	defer func() {
		c.mu.Lock()
		if reserved {
			c.pending -= int64(len(data))
		}
		c.active--
		if c.active == 0 && c.indexDirty {
			c.ensureInitLocked()
		}
		c.cond.Broadcast()
		c.mu.Unlock()
	}()
	if err := c.checkDir(); err != nil {
		return err
	}

	name := cacheRelativeName(key)
	path := filepath.Join(c.dir, name)
	entryDir := filepath.Dir(path)
	if err := c.ensureEntryDirectory(entryDir); err != nil {
		return err
	}
	relativeDir, err := thumbnailRelativePath(c.dir, entryDir)
	if err != nil {
		return err
	}
	root, err := c.openPinnedRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	if err := c.checkDir(); err != nil {
		return err
	}
	relativeDir, err = c.checkEntryParentOnRoot(root, relativeDir)
	if err != nil {
		return err
	}
	entryDirInfo, err := checkDirectoryOnRoot(root, relativeDir)
	if err != nil {
		return err
	}
	entryRoot, err := root.OpenRoot(relativeDir)
	if err != nil {
		return err
	}
	defer entryRoot.Close()
	openedEntryDir, err := entryRoot.Stat(".")
	if err != nil || !os.SameFile(entryDirInfo, openedEntryDir) {
		if err == nil {
			err = errors.New("entry directory changed while opening")
		}
		return fmt.Errorf("thumbnail cache: entry directory changed: %w", err)
	}

	// Repair private directory modes through open handles, not path re-resolution.
	// Keep this best-effort, matching the previous cache behavior on platforms
	// that do not permit changing a directory's mode through an open handle.
	_ = chmodDirectoryOnRoot(root, ".")
	if parentDir := filepath.Dir(relativeDir); parentDir != "." {
		parentDir, err = c.checkEntryParentOnRoot(root, parentDir)
		if err != nil {
			return err
		}
		_ = chmodDirectoryOnRoot(root, parentDir)
	}
	_ = chmodDirectoryOnRoot(root, relativeDir)
	if err := c.checkDir(); err != nil {
		return err
	}

	fileName := filepath.Base(name)
	tmp, tmpName, err := createTempOnRoot(entryRoot, cacheTempPrefix+"*")
	if err != nil {
		return err
	}
	tmpInfo, err := tmp.Stat()
	if err != nil {
		_ = tmp.Close()
		// The file was created but could not be identified for safe removal.
		// Rebuild the index after the active writer exits so the scan can clean
		// the residue or account for it as overflow.
		c.markIndexDirty()
		return err
	}
	discardTemp := func() error {
		_ = tmp.Close()
		removeErr := removeFileIfSameOnRoot(c, entryRoot, tmpName, tmpInfo)
		if removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			// A failed cleanup may leave bytes on disk after a volume loss or
			// path replacement. Do not keep admitting writes against an index
			// that cannot account for that temporary file.
			c.markIndexDirty()
		}
		return removeErr
	}
	if _, err := tmp.Write(data); err != nil {
		return errors.Join(err, discardTemp())
	}
	if err := tmp.Close(); err != nil {
		return errors.Join(err, discardTemp())
	}
	if err := c.checkDir(); err != nil {
		return errors.Join(err, discardTemp())
	}
	if err := removeFileIdentityCheck(entryRoot, tmpName, tmpInfo); err != nil {
		return errors.Join(err, discardTemp())
	}

	// Serialize publication with eviction. The rename and the corresponding
	// index update must be one critical section: otherwise removeLocked can
	// validate the old file, a concurrent Put can replace it, and the pending
	// eviction can unlink the newly published generation by pathname.
	c.mu.Lock()
	if err := c.checkDir(); err != nil {
		c.mu.Unlock()
		return errors.Join(err, discardTemp())
	}
	if err := entryRoot.Rename(tmpName, fileName); err != nil {
		c.mu.Unlock()
		return errors.Join(err, discardTemp())
	}

	// Rename stays within the opened shard root. Confirm that the new name
	// still identifies the file before accounting or touching its timestamps.
	info, err := entryRoot.Lstat(fileName)
	if err != nil || !info.Mode().IsRegular() {
		if err == nil {
			err = errors.New("published thumbnail is not a regular file")
		}
		c.indexDirty = true
		c.forgetLocked(name)
		c.mu.Unlock()
		return fmt.Errorf("thumbnail cache: published entry changed: %w", err)
	}
	if err := c.checkDir(); err != nil {
		c.indexDirty = true
		c.forgetLocked(name)
		_ = removeFileIfSameOnRoot(c, entryRoot, fileName, info)
		c.mu.Unlock()
		return err
	}
	_ = chmodFileOnRoot(entryRoot, fileName, info, cacheFileMode)
	now := time.Now()
	_ = touchFileOnRoot(c, entryRoot, fileName, info, now)
	if err := c.checkDir(); err != nil {
		c.indexDirty = true
		c.forgetLocked(name)
		_ = removeFileIfSameOnRoot(c, entryRoot, fileName, info)
		c.mu.Unlock()
		return err
	}

	currentInfo, statErr := entryRoot.Lstat(fileName)
	if statErr != nil {
		c.indexDirty = true
		c.forgetLocked(name)
		c.mu.Unlock()
		if os.IsNotExist(statErr) {
			return nil
		}
		return statErr
	}
	// Rename consumed the temporary reservation. Count the published file only
	// once before deciding whether any other entries must be evicted.
	c.pending -= int64(len(data))
	reserved = false
	c.forgetLocked(name)
	legacy := legacyFileName(key)
	if legacy != name {
		c.removeLocked(legacy)
	}
	elem := c.lru.PushFront(entry{name: name, size: currentInfo.Size(), used: now, fileInfo: currentInfo})
	c.entries[name] = elem
	c.used += currentInfo.Size()
	c.evictLocked()
	c.mu.Unlock()
	return nil
}

func removeFileIdentityCheck(root *os.Root, name string, expected os.FileInfo) error {
	current, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !current.Mode().IsRegular() || !os.SameFile(expected, current) {
		return errors.New("thumbnail cache: temp file changed before publish")
	}
	return nil
}

// Usage returns the indexed bytes, configured byte budget, and entry count.
// It is safe while reads, writes, and clearing are in progress.
func (c *Cache) Usage() (used, maxBytes int64, entries int) {
	if c == nil || c.checkDir() != nil {
		return 0, 0, 0
	}
	c.mu.Lock()
	c.ensureInitLocked()
	used = c.used + c.overflowBytes
	maxBytes = c.maxBytes
	entries = len(c.entries) + c.overflowEntries
	c.mu.Unlock()
	return used, maxBytes, entries
}

// Clear removes every cached thumbnail. It waits for active writers so files
// created before Clear cannot reappear after it returns.
func (c *Cache) Clear() error {
	if c == nil || c.dir == "" {
		return nil
	}
	if err := c.checkDir(); err != nil {
		return err
	}
	c.mu.Lock()
	for c.active > 0 {
		c.cond.Wait()
	}
	if err := c.checkDir(); err != nil {
		c.mu.Unlock()
		return err
	}
	err := c.removeCacheRoot()
	c.entries = make(map[string]*list.Element)
	c.lru.Init()
	c.used = 0
	c.pending = 0
	c.overflowBytes = 0
	c.overflowEntries = 0
	c.inited = err == nil
	c.indexDirty = false
	c.mu.Unlock()
	return err
}

// removeCacheRoot deletes the thumbnail directory relative to an opened
// parent directory. A removable volume unmounted after the final validation
// cannot redirect this operation to the underlying mount-point path.
func (c *Cache) removeCacheRoot() error {
	if err := c.checkDir(); err != nil {
		return err
	}
	parent := filepath.Dir(c.dir)
	name := filepath.Base(c.dir)
	root, err := os.OpenRoot(parent)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("thumbnail cache: open cache parent: %w", err)
	}
	defer root.Close()
	openedParent, err := root.Stat(".")
	if err != nil {
		return fmt.Errorf("thumbnail cache: inspect cache parent: %w", err)
	}
	parentInfo, err := os.Lstat(parent)
	if err != nil || !parentInfo.IsDir() || !os.SameFile(openedParent, parentInfo) {
		if err == nil {
			err = errors.New("cache parent changed while opening")
		}
		return fmt.Errorf("thumbnail cache: cache parent changed: %w", err)
	}
	if err := c.checkDir(); err != nil {
		return err
	}
	cacheInfo, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !cacheInfo.IsDir() {
		return errors.New("thumbnail cache: cache root is not a real directory")
	}
	pathInfo, err := os.Lstat(c.dir)
	if err != nil || !pathInfo.IsDir() || !os.SameFile(cacheInfo, pathInfo) {
		if err == nil {
			err = errors.New("cache root changed before clear")
		}
		return fmt.Errorf("thumbnail cache: cache root changed: %w", err)
	}
	if err := c.checkDir(); err != nil {
		return err
	}
	return root.RemoveAll(name)
}
// ensureInitLocked walks the sharded cache once to rebuild the bounded
// in-memory index. It also recognizes legacy flat entries so upgrades keep
// their warm cache. Stray temporary and zero-byte files are removed.
func (c *Cache) ensureInitLocked() {
	if c.dir == "" || (c.inited && !c.indexDirty) {
		return
	}
	if c.checkDir() != nil || c.active > 0 {
		return
	}
	if c.indexDirty {
		// A writer may have published a file but lost the selected volume before
		// adding it to the in-memory index. Rebuild only after all concurrent
		// writers finish so the scan cannot mistake their live temp files for
		// abandoned crash residue.
		c.entries = make(map[string]*list.Element)
		c.lru.Init()
		c.used = 0
		c.overflowBytes = 0
		c.overflowEntries = 0
		c.inited = false
		c.indexDirty = false
	}
	c.inited = true

	found := make(entryHeap, 0, min(c.entryLimit(), 1024))
	var foundBytes int64
	volumeUnavailable := false
	err := filepath.WalkDir(c.dir, func(path string, de os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if err := c.checkDir(); err != nil {
				volumeUnavailable = true
				return err
			}
			if errors.Is(walkErr, os.ErrNotExist) && filepath.Clean(path) == filepath.Clean(c.dir) {
				// A missing cache root is an empty cache. A missing descendant
				// means WalkDir skipped a shard and would otherwise commit an
				// incomplete index, hiding entries that still exist on disk.
				return nil
			}
			return walkErr
		}
		if err := c.checkDir(); err != nil {
			volumeUnavailable = true
			return err
		}
		if de.IsDir() {
			relative, err := filepath.Rel(c.dir, path)
			if err == nil {
				if relative == "." {
					_ = c.chmodDirectory(relative)
				} else if relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
					_ = c.chmodDirectory(relative)
				}
			}
			return nil
		}
		if de.Type()&os.ModeSymlink != 0 {
			return nil
		}
		name := de.Name()
		if strings.HasPrefix(name, cacheTempPrefix) {
			info, infoErr := de.Info()
			if infoErr != nil {
				if err := c.checkDir(); err != nil {
					volumeUnavailable = true
					return err
				}
				if errors.Is(infoErr, os.ErrNotExist) {
					return nil
				}
				return infoErr
			}
			if err := c.checkDir(); err != nil {
				volumeUnavailable = true
				return err
			}
			if removeErr := c.removeIfAvailable(path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				if err := c.checkDir(); err != nil {
					volumeUnavailable = true
					return err
				}
				// A crash-residue file that cannot be removed still occupies disk.
				// Track its footprint and block admission instead of silently
				// rebuilding an index that undercounts the selected cache volume.
				c.overflowBytes += max(info.Size(), 0)
				c.overflowEntries++
			}
			return nil
		}
		if !strings.HasSuffix(name, cacheFileSuffix) {
			return nil
		}
		info, err := de.Info()
		if err != nil {
			if checkErr := c.checkDir(); checkErr != nil {
				volumeUnavailable = true
				return checkErr
			}
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if info.Size() <= 0 {
			if err := c.checkDir(); err != nil {
				volumeUnavailable = true
				return err
			}
			if removeErr := c.removeIfAvailable(path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				if err := c.checkDir(); err != nil {
					volumeUnavailable = true
					return err
				}
				c.overflowEntries++
			}
			return nil
		}
		relative, err := filepath.Rel(c.dir, path)
		if err != nil || relative == "." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return nil
		}
		candidate := entry{name: relative, size: info.Size(), used: info.ModTime(), fileInfo: info}
		heap.Push(&found, candidate)
		foundBytes += candidate.size
		for len(found) > 1 && (len(found) > c.entryLimit() || foundBytes > c.maxBytes) {
			oldest := heap.Pop(&found).(entry)
			if err := c.checkDir(); err != nil {
				volumeUnavailable = true
				return err
			}
			path, pathErr := c.checkEntryFile(oldest.name)
			if pathErr == nil {
				pathErr = c.removeRelativeFile(oldest.name, path)
			}
			if pathErr != nil && !os.IsNotExist(pathErr) {
				// An undeletable file still occupies disk. Track its aggregate
				// footprint without retaining every path from a failed cleanup.
				// That keeps startup metadata bounded and blocks admission until
				// Clear (or the next startup) can retry the cleanup.
				foundBytes -= oldest.size
				c.overflowBytes += oldest.size
				c.overflowEntries++
				continue
			}
			foundBytes -= oldest.size
		}
		return nil
	})
	// A removable volume can disappear after the last WalkDir callback has
	// finished but before the scan commits its index. Revalidate at the commit
	// boundary so files visible through the now-empty mount point are never
	// published as the selected cache's index.
	if err == nil && !volumeUnavailable {
		if validateErr := c.checkDir(); validateErr != nil {
			volumeUnavailable = true
		}
	}
	if volumeUnavailable {
		// Discard a partial in-memory index. A later access will retry only
		// after the selected volume identity is available again.
		c.entries = make(map[string]*list.Element)
		c.lru.Init()
		c.used = 0
		c.overflowBytes = 0
		c.overflowEntries = 0
		c.inited = false
		c.indexDirty = false
		return
	}
	if err != nil {
		// Do not admit new writes against an index built from only part of the
		// on-disk cache. The next access retries the scan; reserveLocked keeps
		// the cache fail-closed until a complete index is available.
		c.inited = false
		c.indexDirty = true
		return
	}
	// Most recently used first, so the LRU list is rebuilt newest to oldest.
	slices.SortFunc(found, func(a, b entry) int {
		if order := b.used.Compare(a.used); order != 0 {
			return order
		}
		return strings.Compare(a.name, b.name)
	})
	for _, e := range found {
		elem := c.lru.PushBack(e)
		c.entries[e.name] = elem
		c.used += e.size
	}
	c.evictLocked()
}

// evictLocked removes least-recently-used entries until the cache fits its
// budget. Failed removals remain accounted for and are skipped so eviction
// makes progress where possible. Must hold c.mu.
func (c *Cache) evictLocked() bool {
	if c.overflowEntries > 0 {
		return false
	}
	for c.used+c.pending > c.maxBytes || len(c.entries) > c.entryLimit() {
		removed := false
		for elem := c.lru.Back(); elem != nil; elem = elem.Prev() {
			if c.removeLocked(elem.Value.(entry).name) {
				removed = true
				break
			}
		}
		if !removed {
			return false
		}
	}
	return true
}

func (c *Cache) reserveLocked(size int64) bool {
	if !c.inited || c.indexDirty {
		return false
	}
	c.pending += size
	if c.evictLocked() {
		return true
	}
	c.pending -= size
	return false
}

func (c *Cache) entryLimit() int {
	if c.maxEntries < 1 {
		return 1
	}
	return c.maxEntries
}

func (c *Cache) removeLocked(name string) bool {
	elem, ok := c.entries[name]
	if !ok {
		return true
	}
	indexed := elem.Value.(entry)
	if indexed.fileInfo == nil {
		// Entries created before file identity was recorded should not authorize
		// deletion of a path that may already have been replaced.
		return false
	}
	// Pin the selected cache root before classifying a missing entry. A
	// path-based ENOENT can be caused by an unmount exposing an empty
	// mount-point directory, not by the entry being absent on the selected
	// filesystem.
	root, err := c.openPinnedRoot()
	if err != nil {
		return false
	}
	clean, err := c.checkEntryParentOnRoot(root, name)
	if errors.Is(err, os.ErrNotExist) {
		_ = root.Close()
		c.forgetLocked(name)
		return true
	}
	if err != nil {
		_ = root.Close()
		return false
	}
	info, err := root.Lstat(clean)
	if errors.Is(err, os.ErrNotExist) {
		_ = root.Close()
		c.forgetLocked(name)
		return true
	}
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(indexed.fileInfo, info) {
		// The path may already contain a newer Put's published file while the
		// newer writer is still waiting to update the in-memory index. Do not
		// evict it using metadata belonging to the older indexed generation.
		_ = root.Close()
		return false
	}

	var removeErr error
	if c.removeFile != nil {
		// removeFile is a test seam. Keep its behavior while ensuring the
		// selected volume and opened file identity are still valid first.
		if removeErr = removeFileIdentityCheck(root, clean, info); removeErr == nil {
			removeErr = c.checkDir()
		}
		if removeErr == nil {
			removeErr = c.removeFile(filepath.Join(c.dir, clean))
		}
	} else {
		removeErr = removeFileIfSameOnRoot(c, root, clean, info)
	}
	_ = root.Close()
	if removeErr != nil && !os.IsNotExist(removeErr) {
		return false
	}
	c.forgetLocked(name)
	// Best-effort cleanup prevents empty hash directories from accumulating.
	parent := filepath.Dir(clean)
	if parent != "." {
		c.removeEmptyDirectory(parent)
		grandparent := filepath.Dir(parent)
		if grandparent != "." {
			c.removeEmptyDirectory(grandparent)
		}
	}
	return true
}

func (c *Cache) forgetLocked(name string) {
	if elem, ok := c.entries[name]; ok {
		e := elem.Value.(entry)
		c.used -= e.size
		c.lru.Remove(elem)
		delete(c.entries, name)
	}
}

// markIndexDirty schedules a full index rebuild after a published write
// could not be accounted for. The rebuild waits until active writers finish.
func (c *Cache) markIndexDirty() {
	c.mu.Lock()
	c.indexDirty = true
	c.mu.Unlock()
}

// forgetIfAvailable drops an index entry only after revalidating the cache
// volume. A path lookup can fail because the selected volume disappeared
// between the caller's earlier check and its filesystem operation; that is not
// evidence that the entry is stale on the selected volume.
func (c *Cache) forgetIfAvailable(name string, expected *list.Element) {
	if expected == nil || c.checkDir() != nil {
		return
	}
	c.mu.Lock()
	// The failed lookup may race with a Put that has already published a new
	// entry under the same key. Never discard that replacement based on a
	// failure observed against the older indexed entry.
	if current, ok := c.entries[name]; ok && current == expected {
		c.forgetLocked(name)
	}
	c.mu.Unlock()
}

func (c *Cache) touchLocked(name string, now time.Time) {
	elem, ok := c.entries[name]
	if !ok {
		return
	}
	e := elem.Value.(entry)
	e.used = now
	elem.Value = e
	c.lru.MoveToFront(elem)
}

// touchIfCurrentLocked updates recency only when the disk file and index
// entry still describe the same generation captured by the lookup. A concurrent
// Put may replace the path while a reader holds the old file descriptor; that
// read can return its old bytes, but it must not make the new generation MRU.
func (c *Cache) touchIfCurrentLocked(name string, expected *list.Element, expectedInfo, observedInfo os.FileInfo, now time.Time) bool {
	if expected == nil || expectedInfo == nil || observedInfo == nil || !os.SameFile(expectedInfo, observedInfo) {
		return false
	}
	current, ok := c.entries[name]
	if !ok || current != expected {
		return false
	}
	e := current.Value.(entry)
	if e.fileInfo == nil || !os.SameFile(e.fileInfo, observedInfo) {
		return false
	}
	e.used = now
	current.Value = e
	c.lru.MoveToFront(current)
	return true
}

func (c *Cache) lookupNameLocked(key string) (string, bool) {
	name := cacheRelativeName(key)
	if _, ok := c.entries[name]; ok {
		return name, true
	}
	legacy := legacyFileName(key)
	_, ok := c.entries[legacy]
	return legacy, ok
}

// cacheRelativeName maps arbitrary key bytes to a deterministic, collision-
// resistant two-level path. No caller-controlled path component reaches disk.
func cacheRelativeName(key string) string {
	digest := sha256.Sum256([]byte(key))
	encoded := hex.EncodeToString(digest[:])
	return filepath.Join(encoded[:2], encoded[2:4], encoded+cacheFileSuffix)
}

// legacyFileName supports caches created before hash sharding. New writes never
// use this lossy mapping, and Put removes a matching legacy entry.
func legacyFileName(key string) string {
	var b strings.Builder
	b.Grow(len(key) + len(cacheFileSuffix))
	for _, r := range key {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	b.WriteString(cacheFileSuffix)
	return b.String()
}

type entryHeap []entry

func (h entryHeap) Len() int { return len(h) }
func (h entryHeap) Less(i, j int) bool {
	if h[i].used.Equal(h[j].used) {
		return h[i].name > h[j].name
	}
	return h[i].used.Before(h[j].used)
}
func (h entryHeap) Swap(i, j int)   { h[i], h[j] = h[j], h[i] }
func (h *entryHeap) Push(value any) { *h = append(*h, value.(entry)) }
func (h *entryHeap) Pop() any {
	old := *h
	last := len(old) - 1
	value := old[last]
	*h = old[:last]
	return value
}

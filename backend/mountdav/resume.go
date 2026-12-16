package mountdav

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"TDrive/backend/datadir"
	"TDrive/backend/mountscratch"
)

const (
	defaultResumeIdleTimeout       = 2 * time.Minute
	defaultMaxResumeObjectBytes    = 8 << 30
	defaultMaxResumeAggregateBytes = 16 << 30
)

var (
	ErrResumeRangeInvalid   = errors.New("mountdav: invalid Content-Range")
	ErrResumeOffsetMismatch = errors.New("mountdav: Content-Range does not continue from the current content")
	ErrResumeTooLarge       = errors.New("mountdav: resumed upload exceeds the size limit")
)

// contentRange is a parsed "Content-Range: bytes start-end/total" PUT
// header. This is non-standard for PUT under HTTP/WebDAV, but it is real,
// observed behavior from macOS's built-in WebDAV client (mount_webdav),
// which uses it to resume an interrupted large-file upload: an initial
// plain PUT (no Content-Range) delivers whatever bytes it manages to send,
// then follow-up PUT(s) carry Content-Range to continue from where the
// previous attempt left off.
type contentRange struct {
	start, end, total int64
}

func (r contentRange) length() int64 { return r.end - r.start + 1 }
func (r contentRange) isFinal() bool { return r.end+1 == r.total }

// parseContentRange parses a PUT request's Content-Range header. An empty
// header is not an error: it reports hasRange=false so the caller takes the
// normal, non-resumed PUT path unchanged.
func parseContentRange(header string) (rng contentRange, hasRange bool, err error) {
	if header == "" {
		return contentRange{}, false, nil
	}
	const prefix = "bytes "
	if !strings.HasPrefix(header, prefix) {
		return contentRange{}, true, ErrResumeRangeInvalid
	}
	spec := strings.TrimPrefix(header, prefix)
	dash := strings.IndexByte(spec, '-')
	slash := strings.IndexByte(spec, '/')
	if dash <= 0 || slash <= dash {
		return contentRange{}, true, ErrResumeRangeInvalid
	}
	start, ok1 := parseNonNegativeInt64(spec[:dash])
	end, ok2 := parseNonNegativeInt64(spec[dash+1 : slash])
	total, ok3 := parseNonNegativeInt64(spec[slash+1:])
	if !ok1 || !ok2 || !ok3 || start > end || end >= total {
		return contentRange{}, true, ErrResumeRangeInvalid
	}
	return contentRange{start: start, end: end, total: total}, true, nil
}

func parseNonNegativeInt64(value string) (int64, bool) {
	if value == "" {
		return 0, false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return 0, false
		}
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

// resumeEntry tracks one in-progress Content-Range PUT resume sequence for
// one resource path.
type resumeEntry struct {
	file        *os.File
	diskPath    string
	total       int64
	accumulated int64
	lockTokens  []string
	lastActive  time.Time
	busy        bool
}

// resumeStore accumulates Content-Range PUT chunks on disk, keyed by
// resource path, until a sequence is complete and ready to commit through
// the normal write coordinator. It never talks to the coordinator itself
// and mountwrite/mountadapter have no awareness this chunking happened.
type resumeStore struct {
	mu             sync.Mutex
	scratch        *mountscratch.Store
	entries        map[string]*resumeEntry
	idleTimeout    time.Duration
	maxObjectBytes int64
	serial         uint64
	now            func() time.Time
	ownedRootInfo  os.FileInfo
}

func newResumeStore(root string, idleTimeout time.Duration, maxObjectBytes, maxAggregateBytes int64) (*resumeStore, error) {
	if root == "" || idleTimeout <= 0 || maxObjectBytes <= 0 || maxAggregateBytes <= 0 {
		return nil, fmt.Errorf("mountdav: invalid resume store configuration")
	}
	scratch, err := mountscratch.NewStore(mountscratch.Config{
		Root:     root,
		MaxBytes: maxAggregateBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("mountdav: create resume scratch store: %w", err)
	}
	return &resumeStore{
		scratch:        scratch,
		entries:        make(map[string]*resumeEntry),
		idleTimeout:    idleTimeout,
		maxObjectBytes: maxObjectBytes,
		now:            time.Now,
	}, nil
}

// newResumeStoreInCache creates a private resume workspace directly below the
// selected TDrive cache root. mountscratch opens the child relative to the
// validated parent handle so later writes and deletes cannot follow a replaced
// cache pathname.
func newResumeStoreInCache() (*resumeStore, error) {
	rootPath, rootInfo, err := datadir.CreateCacheDir("tdrive-mountdav-resume-*")
	if err != nil {
		return nil, fmt.Errorf("mountdav: create cache resume workspace: %w", err)
	}
	rootName := filepath.Base(rootPath)
	removeCreatedRoot := func(cause error) (*resumeStore, error) {
		return nil, errors.Join(cause, datadir.RemoveCacheDirIfSame(rootName, rootInfo))
	}
	cacheDir, cacheRoot, err := datadir.OpenCacheDir()
	if err != nil {
		return removeCreatedRoot(fmt.Errorf("mountdav: open selected cache root: %w", err))
	}
	defer cacheRoot.Close()
	if !datadir.SameCacheDirectoryPath(filepath.Dir(rootPath), cacheDir) {
		return removeCreatedRoot(fmt.Errorf("mountdav: resume workspace is not a direct cache-root child"))
	}
	parentInfo, err := cacheRoot.Stat(".")
	if err != nil {
		return removeCreatedRoot(fmt.Errorf("mountdav: inspect opened cache root: %w", err))
	}
	parentPathInfo, err := os.Lstat(cacheDir)
	if err != nil || !parentPathInfo.IsDir() || parentPathInfo.Mode()&os.ModeSymlink != 0 || !os.SameFile(parentInfo, parentPathInfo) {
		if err == nil {
			err = fmt.Errorf("selected cache root path no longer identifies the opened root")
		}
		return removeCreatedRoot(fmt.Errorf("mountdav: selected cache root changed: %w", err))
	}
	openedInfo, err := cacheRoot.Lstat(rootName)
	if err != nil || !openedInfo.IsDir() || openedInfo.Mode()&os.ModeSymlink != 0 || !os.SameFile(rootInfo, openedInfo) {
		if err == nil {
			err = fmt.Errorf("resume workspace identity changed under selected cache root")
		}
		return removeCreatedRoot(fmt.Errorf("mountdav: validate resume workspace: %w", err))
	}
	pathInfo, err := os.Lstat(rootPath)
	if err != nil || !pathInfo.IsDir() || pathInfo.Mode()&os.ModeSymlink != 0 || !os.SameFile(rootInfo, pathInfo) {
		if err == nil {
			err = fmt.Errorf("resume workspace path no longer identifies the created directory")
		}
		return removeCreatedRoot(fmt.Errorf("mountdav: resume workspace path changed: %w", err))
	}
	scratch, err := mountscratch.NewStore(mountscratch.Config{
		Root:         rootPath,
		ParentRoot:   cacheRoot,
		RootRelative: rootName,
		MaxBytes:     defaultMaxResumeAggregateBytes,
	})
	if err != nil {
		return removeCreatedRoot(fmt.Errorf("mountdav: open pinned cache resume store: %w", err))
	}
	removeAfterClose := func(cause error) (*resumeStore, error) {
		closeErr := scratch.Close()
		removeErr := datadir.RemoveCacheDirIfSame(rootName, rootInfo)
		return nil, errors.Join(cause, closeErr, removeErr)
	}
	if err := datadir.ValidateCacheVolume(); err != nil {
		return removeAfterClose(fmt.Errorf("mountdav: selected cache volume became unavailable: %w", err))
	}
	selectedCacheDir, err := datadir.CacheDir()
	if err != nil {
		return removeAfterClose(fmt.Errorf("mountdav: revalidate selected cache root: %w", err))
	}
	if !datadir.SameCacheDirectoryPath(selectedCacheDir, cacheDir) {
		return removeAfterClose(fmt.Errorf("%w: selected cache root changed while opening resume store", datadir.ErrCacheUnavailable))
	}
	currentParentInfo, err := cacheRoot.Stat(".")
	if err != nil {
		return removeAfterClose(fmt.Errorf("mountdav: recheck opened cache root: %w", err))
	}
	currentParentPathInfo, err := os.Lstat(cacheDir)
	if err != nil || !currentParentPathInfo.IsDir() || currentParentPathInfo.Mode()&os.ModeSymlink != 0 || !os.SameFile(currentParentInfo, currentParentPathInfo) {
		if err == nil {
			err = fmt.Errorf("selected cache root path changed while opening resume store")
		}
		return removeAfterClose(fmt.Errorf("mountdav: revalidate selected cache root: %w", err))
	}
	currentRootInfo, err := cacheRoot.Lstat(rootName)
	if err != nil || !currentRootInfo.IsDir() || currentRootInfo.Mode()&os.ModeSymlink != 0 || !os.SameFile(rootInfo, currentRootInfo) {
		if err == nil {
			err = fmt.Errorf("resume workspace identity changed while opening resume store")
		}
		return removeAfterClose(fmt.Errorf("mountdav: revalidate resume workspace: %w", err))
	}
	currentPathInfo, err := os.Lstat(rootPath)
	if err != nil || !currentPathInfo.IsDir() || currentPathInfo.Mode()&os.ModeSymlink != 0 || !os.SameFile(rootInfo, currentPathInfo) {
		if err == nil {
			err = fmt.Errorf("resume workspace path changed while opening resume store")
		}
		return removeAfterClose(fmt.Errorf("mountdav: revalidate resume workspace path: %w", err))
	}
	return &resumeStore{
		scratch:        scratch,
		entries:        make(map[string]*resumeEntry),
		idleTimeout:    defaultResumeIdleTimeout,
		maxObjectBytes: defaultMaxResumeObjectBytes,
		now:            time.Now,
		ownedRootInfo:  rootInfo,
	}, nil
}

func (s *resumeStore) removeResumeScratchFile(path string) error {
	if s == nil || s.scratch == nil || path == "" {
		return nil
	}
	err := s.scratch.Remove(filepath.Base(path))
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	slog.Warn("mountdav: failed to remove resume scratch file", "path", path, "error", err)
	return err
}

func (s *resumeStore) closeAndRemoveResumeFile(file *os.File) {
	if file == nil {
		return
	}
	name := file.Name()
	if err := file.Close(); err != nil {
		slog.Warn("mountdav: failed to close assembled resume file", "path", name, "error", err)
	}
	_ = s.removeResumeScratchFile(name)
}

// Close discards every in-progress sequence, releases its pinned scratch
// handle, and removes only the same owned cache directory. A replaced path or
// unavailable volume is left untouched. Safe to call from Server.Stop.
func (s *resumeStore) Close() error {
	if s == nil || s.scratch == nil {
		return nil
	}
	s.mu.Lock()
	entries := s.entries
	s.entries = nil
	s.mu.Unlock()
	for _, entry := range entries {
		_ = entry.file.Close()
	}

	root := s.scratch.Root()
	closeErr := s.scratch.Close()
	if s.ownedRootInfo != nil {
		removeErr := datadir.RemoveCacheDirIfSame(filepath.Base(root), s.ownedRootInfo)
		return errors.Join(closeErr, removeErr)
	}
	return errors.Join(closeErr, os.RemoveAll(root))
}

// appendResumeChunk validates and applies rng's bytes (read from source) to
// path's in-progress sequence, creating or restarting it as needed.
// openCurrent opens the currently committed content at path so a freshly
// (re)started sequence can be seeded with it; it must return (nil, 0, nil)
// when nothing is committed at path yet, not an error.
//
// It returns the fully assembled, rewound file once the final chunk
// completes the sequence (end+1 == total). The caller then owns that file
// and is responsible for closing and removing it (see s.closeAndRemoveResumeFile)
// exactly once, regardless of what it does with the content.
func (s *resumeStore) appendResumeChunk(
	path string,
	rng contentRange,
	lockTokens []string,
	openCurrent func() (io.ReadCloser, int64, error),
	source io.Reader,
) (assembled *os.File, complete bool, err error) {
	entry, err := s.claim(path, rng, lockTokens, openCurrent)
	if err != nil {
		return nil, false, err
	}

	limited := io.LimitReader(source, rng.length())
	written, copyErr := io.Copy(entry.file, limited)
	if copyErr == nil && written != rng.length() {
		copyErr = ErrResumeOffsetMismatch
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if copyErr != nil {
		slog.Warn("mountdav: resume chunk copy failed, discarding sequence", "path", path, "start", rng.start, "end", rng.end, "error", copyErr)
		s.discardLocked(path, entry)
		return nil, false, copyErr
	}
	entry.accumulated += written
	entry.lastActive = s.now()
	entry.busy = false

	if !rng.isFinal() || entry.accumulated != entry.total {
		slog.Debug("mountdav: resume chunk accepted, sequence still incomplete", "path", path, "accumulated", entry.accumulated, "total", entry.total)
		return nil, false, nil
	}
	if !s.removeIfCurrentLocked(path, entry) {
		// A racing, conflicting-total claim for this path discarded this
		// entry while its final chunk's body was being copied. This
		// goroutine's own file is not the live sequence anymore and there
		// is nothing left to correctly commit.
		slog.Warn("mountdav: resume sequence superseded by a conflicting claim before its final chunk committed", "path", path, "total", entry.total)
		_ = entry.file.Close()
		_ = s.removeResumeScratchFile(entry.diskPath)
		return nil, false, ErrResumeOffsetMismatch
	}
	if _, err := entry.file.Seek(0, io.SeekStart); err != nil {
		slog.Error("mountdav: failed to rewind assembled resume file", "path", path, "total", entry.total, "error", err)
		_ = entry.file.Close()
		_ = s.removeResumeScratchFile(entry.diskPath)
		return nil, false, fmt.Errorf("mountdav: rewind assembled resume file: %w", err)
	}
	slog.Info("mountdav: resume sequence complete, assembled content ready to commit", "path", path, "total", entry.total)
	return entry.file, true, nil
}

// claim resolves path's entry for rng, creating or restarting it if needed,
// and marks it busy so a concurrent chunk for the same path is rejected
// instead of corrupting the accumulator. Everything here runs under the
// store lock except opening/copying the seed (openCurrent reads local disk,
// not the network), matching this session's earlier fix elsewhere in this
// codebase for never mutating shared state without holding its lock.
func (s *resumeStore) claim(
	path string,
	rng contentRange,
	lockTokens []string,
	openCurrent func() (io.ReadCloser, int64, error),
) (*resumeEntry, error) {
	s.mu.Lock()
	s.reapLocked()
	if entry, exists := s.entries[path]; exists {
		if entry.total != rng.total || !slices.Equal(entry.lockTokens, lockTokens) {
			s.discardLocked(path, entry)
		} else if entry.busy {
			s.mu.Unlock()
			return nil, ErrResumeOffsetMismatch
		} else if rng.start != entry.accumulated {
			s.mu.Unlock()
			return nil, ErrResumeOffsetMismatch
		} else if rng.total > s.maxObjectBytes {
			s.mu.Unlock()
			return nil, ErrResumeTooLarge
		} else {
			entry.busy = true
			s.mu.Unlock()
			return entry, nil
		}
	}
	s.mu.Unlock()

	current, size, err := openCurrent()
	if err != nil {
		return nil, err
	}
	defer func() {
		if current != nil {
			_ = current.Close()
		}
	}()
	if rng.start != size {
		return nil, ErrResumeOffsetMismatch
	}
	if rng.total > s.maxObjectBytes {
		return nil, ErrResumeTooLarge
	}

	// The seed is the committed object, up to maxObjectBytes. Copy it into the
	// new buffer before retaking s.mu, so chunks for other paths, reaping and
	// Close are never stalled behind it.
	prepared, err := s.prepareEntry(rng.total, lockTokens, current, size)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.reapLocked()
	if existing, raced := s.entries[path]; raced {
		s.discardPrepared(prepared)
		if existing.busy || existing.total != rng.total || !slices.Equal(existing.lockTokens, lockTokens) || rng.start != existing.accumulated {
			return nil, ErrResumeOffsetMismatch
		}
		existing.busy = true
		return existing, nil
	}
	if s.entries == nil {
		s.discardPrepared(prepared)
		return nil, fmt.Errorf("mountdav: resume store closed")
	}
	prepared.lastActive = s.now()
	prepared.busy = true
	s.entries[path] = prepared
	slog.Debug("mountdav: resume sequence started", "path", path, "total", prepared.total, "seed_size", size)
	return prepared, nil
}

// prepareEntry reserves quota for and seeds a new, not yet registered
// sequence buffer. It runs without s.mu; the caller either registers the
// entry under the lock or hands it to discardPrepared.
func (s *resumeStore) prepareEntry(total int64, lockTokens []string, seed io.Reader, seedSize int64) (*resumeEntry, error) {
	if err := s.scratch.Reserve(total); err != nil {
		if errors.Is(err, mountscratch.ErrQuotaExceeded) || errors.Is(err, mountscratch.ErrInvalidSize) {
			return nil, ErrResumeTooLarge
		}
		return nil, fmt.Errorf("mountdav: reserve resume buffer: %w", err)
	}
	reserved := true
	defer func() {
		if reserved {
			s.scratch.Release(total)
		}
	}()

	s.mu.Lock()
	s.serial++
	serial := s.serial
	s.mu.Unlock()
	file, err := s.scratch.CreateExclusive(strconv.FormatUint(serial, 10)+".resume", os.O_RDWR)
	if err != nil {
		return nil, fmt.Errorf("mountdav: create resume buffer: %w", err)
	}
	diskPath := file.Name()
	if seed != nil && seedSize > 0 {
		if _, err := io.CopyN(file, seed, seedSize); err != nil {
			_ = file.Close()
			_ = s.removeResumeScratchFile(diskPath)
			return nil, fmt.Errorf("mountdav: seed resume buffer: %w", err)
		}
	}
	entry := &resumeEntry{
		file:        file,
		diskPath:    diskPath,
		total:       total,
		accumulated: seedSize,
		lockTokens:  slices.Clone(lockTokens),
	}
	reserved = false
	return entry, nil
}

// discardPrepared releases an entry from prepareEntry that was never
// registered in s.entries.
func (s *resumeStore) discardPrepared(entry *resumeEntry) {
	_ = entry.file.Close()
	_ = s.removeResumeScratchFile(entry.diskPath)
	s.scratch.Release(entry.total)
}

// removeIfCurrentLocked removes entry from the map and releases its quota
// reservation only if it is still the live entry for path. A caller that
// captured entry before unlocking (to run the unlocked io.Copy of a chunk's
// body) may find, once it relocks, that a racing, conflicting-total claim
// for the same path has already discarded and replaced it — in that case the
// live entry (and its own accounting) belongs to that other sequence and
// must not be touched here, so this reports false instead of deleting
// whatever now happens to be at that key.
func (s *resumeStore) removeIfCurrentLocked(path string, entry *resumeEntry) bool {
	if current, exists := s.entries[path]; !exists || current != entry {
		return false
	}
	delete(s.entries, path)
	s.scratch.Release(entry.total)
	return true
}

func (s *resumeStore) discardLocked(path string, entry *resumeEntry) {
	if entry == nil {
		return
	}
	slog.Debug("mountdav: discarding resume sequence", "path", path, "accumulated", entry.accumulated, "total", entry.total)
	s.removeIfCurrentLocked(path, entry)
	_ = entry.file.Close()
	_ = s.removeResumeScratchFile(entry.diskPath)
}

// reapLocked drops sequences that have been idle past idleTimeout so an
// abandoned resume (client vanished mid-sequence, network died, no final
// chunk ever arrives) does not hold its temp file and quota reservation
// forever. Mirrors boundedLockSystem.collectExpired's lazy, no-background-
// goroutine approach: reaping happens as a side effect of the next access,
// backstopped by resumeStore.Close removing the whole root on server Stop.
func (s *resumeStore) reapLocked() {
	now := s.now()
	for path, entry := range s.entries {
		if entry.busy {
			continue
		}
		if now.Sub(entry.lastActive) >= s.idleTimeout {
			s.discardLocked(path, entry)
		}
	}
}

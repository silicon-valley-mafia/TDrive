// Package mountscratch provides secure, quota-bounded scratch storage for
// mount implementations. Callers retain ownership of object-specific limits,
// lifecycle sequencing, and domain error mapping.
package mountscratch

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	privateDirMode  os.FileMode = 0o700
	privateFileMode os.FileMode = 0o600
)

var (
	ErrInvalidConfig = errors.New("mountscratch: invalid configuration")
	ErrInvalidName   = errors.New("mountscratch: invalid file name")
	ErrInvalidSize   = errors.New("mountscratch: invalid reservation size")
	ErrQuotaExceeded = errors.New("mountscratch: aggregate quota exceeded")
	ErrClosed        = errors.New("mountscratch: store is closed")
)

// Config controls a Store's private root and aggregate byte budget.
type Config struct {
	Root            string
	ParentRoot      *os.Root
	RootRelative    string
	MaxBytes        int64
	AccountExisting bool
}

// Store owns a private scratch directory and serializes aggregate quota
// accounting. Quota reservations are independent from file creation so
// callers can preserve their own write and rollback sequencing.
type Store struct {
	root         string
	rootHandle   *os.Root
	pinnedRoot   bool
	rootMu       sync.RWMutex
	maxBytes     int64
	mu           sync.Mutex
	usedBytes    int64
	trackedBytes map[string]int64
}

// NewStore creates or secures the configured scratch directory. When
// AccountExisting is true, regular files already present are included in the
// aggregate reservation and can later be released by name.
func NewStore(config Config) (*Store, error) {
	if config.Root == "" || config.MaxBytes <= 0 {
		return nil, ErrInvalidConfig
	}
	root, err := filepath.Abs(config.Root)
	if err != nil {
		return nil, fmt.Errorf("mountscratch: resolve root: %w", err)
	}

	var rootHandle *os.Root
	var usedBytes int64
	trackedBytes := make(map[string]int64)
	if config.ParentRoot != nil {
		if config.RootRelative == "" {
			return nil, ErrInvalidConfig
		}
		rootHandle, err = openOrCreateRoot(config.ParentRoot, config.RootRelative)
		if err != nil {
			return nil, fmt.Errorf("mountscratch: open root beneath parent: %w", err)
		}
		openedInfo, statErr := rootHandle.Stat(".")
		pathInfo, pathErr := os.Lstat(root)
		if statErr != nil || pathErr != nil || !pathInfo.IsDir() ||
			pathInfo.Mode()&os.ModeSymlink != 0 || !os.SameFile(openedInfo, pathInfo) {
			_ = rootHandle.Close()
			if statErr != nil {
				return nil, fmt.Errorf("mountscratch: inspect opened staging root: %w", statErr)
			}
			if pathErr != nil {
				return nil, fmt.Errorf("mountscratch: inspect staging root path: %w", pathErr)
			}
			return nil, fmt.Errorf("%w: staging root path changed while opening", ErrInvalidConfig)
		}
		if config.AccountExisting {
			usedBytes, trackedBytes, err = scanRegularFilesInRoot(rootHandle)
			if err != nil {
				_ = rootHandle.Close()
				return nil, err
			}
		}
	} else {
		if config.RootRelative != "" {
			return nil, ErrInvalidConfig
		}
		if err := os.MkdirAll(root, privateDirMode); err != nil {
			return nil, fmt.Errorf("mountscratch: create root: %w", err)
		}
		if err := os.Chmod(root, privateDirMode); err != nil {
			return nil, fmt.Errorf("mountscratch: protect root: %w", err)
		}
		if config.AccountExisting {
			usedBytes, trackedBytes, err = scanRegularFiles(root)
			if err != nil {
				return nil, err
			}
		}
	}
	return &Store{
		root:         root,
		rootHandle:   rootHandle,
		pinnedRoot:   config.ParentRoot != nil,
		maxBytes:     config.MaxBytes,
		usedBytes:    usedBytes,
		trackedBytes: trackedBytes,
	}, nil
}

// openOrCreateRoot creates directory components below parent using only
// root-relative operations. It rejects symlink components and verifies that
// each opened descriptor still identifies the directory entry it replaced.
func openOrCreateRoot(parent *os.Root, relative string) (*os.Root, error) {
	if parent == nil || relative == "" || filepath.IsAbs(relative) {
		return nil, ErrInvalidConfig
	}
	clean := filepath.Clean(relative)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return nil, ErrInvalidConfig
	}

	current := parent
	var owned *os.Root
	closeOwned := func() {
		if owned != nil {
			_ = owned.Close()
		}
	}
	for _, component := range strings.Split(clean, string(filepath.Separator)) {
		if component == "" || component == "." || component == ".." {
			closeOwned()
			return nil, ErrInvalidConfig
		}
		info, err := current.Lstat(component)
		if errors.Is(err, os.ErrNotExist) {
			err = current.Mkdir(component, privateDirMode)
			if err != nil && !errors.Is(err, os.ErrExist) {
				closeOwned()
				return nil, fmt.Errorf("create %q: %w", component, err)
			}
			info, err = current.Lstat(component)
		}
		if err != nil {
			closeOwned()
			return nil, fmt.Errorf("inspect %q: %w", component, err)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			closeOwned()
			return nil, fmt.Errorf("%w: %q is not a real directory", ErrInvalidConfig, component)
		}

		next, err := current.OpenRoot(component)
		if err != nil {
			closeOwned()
			return nil, fmt.Errorf("open %q: %w", component, err)
		}
		openedInfo, statErr := next.Stat(".")
		currentInfo, pathErr := current.Lstat(component)
		if statErr != nil || pathErr != nil || !currentInfo.IsDir() ||
			currentInfo.Mode()&os.ModeSymlink != 0 || !os.SameFile(openedInfo, currentInfo) {
			_ = next.Close()
			closeOwned()
			if statErr != nil {
				return nil, fmt.Errorf("inspect opened %q: %w", component, statErr)
			}
			if pathErr != nil {
				return nil, fmt.Errorf("recheck %q: %w", component, pathErr)
			}
			return nil, fmt.Errorf("%w: %q changed while opening", ErrInvalidConfig, component)
		}
		if err := next.Chmod(".", privateDirMode); err != nil {
			_ = next.Close()
			closeOwned()
			return nil, fmt.Errorf("secure %q: %w", component, err)
		}
		closeOwned()
		owned = next
		current = next
	}
	return owned, nil
}

func (s *Store) Root() string {
	return s.root
}

// FilePath returns the display path for a validated direct child name. When
// the root is pinned, callers should use Open, Lstat, and Remove for I/O.
func (s *Store) FilePath(name string) (string, error) {
	return s.pathForName(name)
}

// Close releases the pinned directory descriptor. It is safe to call more
// than once; path-only stores have no descriptor to release.
func (s *Store) Close() error {
	s.rootMu.Lock()
	defer s.rootMu.Unlock()
	if !s.pinnedRoot || s.rootHandle == nil {
		return nil
	}
	err := s.rootHandle.Close()
	s.rootHandle = nil
	return err
}

func (s *Store) UsedBytes() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.usedBytes
}

// CreateExclusive creates name under the private root with mode 0600. The
// supplied flags select the access mode; creation and exclusivity are always
// enforced by the store.
func (s *Store) CreateExclusive(name string, flags int) (*os.File, error) {
	path, err := s.pathForName(name)
	if err != nil {
		return nil, err
	}
	s.rootMu.RLock()
	defer s.rootMu.RUnlock()
	if s.pinnedRoot {
		if s.rootHandle == nil {
			return nil, ErrClosed
		}
		return s.rootHandle.OpenFile(name, flags|os.O_CREATE|os.O_EXCL, privateFileMode)
	}
	return os.OpenFile(path, flags|os.O_CREATE|os.O_EXCL, privateFileMode)
}

// Open opens a direct child through the pinned root when one is available.
func (s *Store) Open(name string) (*os.File, error) {
	path, err := s.pathForName(name)
	if err != nil {
		return nil, err
	}
	s.rootMu.RLock()
	defer s.rootMu.RUnlock()
	if s.pinnedRoot {
		if s.rootHandle == nil {
			return nil, ErrClosed
		}
		return s.rootHandle.Open(name)
	}
	return os.Open(path)
}

// Lstat inspects a direct child without following a symlink at its final name.
func (s *Store) Lstat(name string) (os.FileInfo, error) {
	path, err := s.pathForName(name)
	if err != nil {
		return nil, err
	}
	s.rootMu.RLock()
	defer s.rootMu.RUnlock()
	if s.pinnedRoot {
		if s.rootHandle == nil {
			return nil, ErrClosed
		}
		return s.rootHandle.Lstat(name)
	}
	return os.Lstat(path)
}

// Remove deletes a direct child through the pinned root when one is available.
func (s *Store) Remove(name string) error {
	path, err := s.pathForName(name)
	if err != nil {
		return err
	}
	s.rootMu.RLock()
	defer s.rootMu.RUnlock()
	if s.pinnedRoot {
		if s.rootHandle == nil {
			return ErrClosed
		}
		return s.rootHandle.Remove(name)
	}
	return os.Remove(path)
}

// Reserve atomically adds size to the aggregate scratch usage.
func (s *Store) Reserve(size int64) error {
	if size < 0 {
		return ErrInvalidSize
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if size > s.maxBytes || s.usedBytes > s.maxBytes-size {
		return ErrQuotaExceeded
	}
	s.usedBytes += size
	return nil
}

// Release returns a prior reservation. Releasing more than the current usage
// clamps the counter at zero so cleanup paths remain idempotent.
func (s *Store) Release(size int64) {
	if size <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.releaseLocked(size)
}

// Track associates an existing reservation with a file name. It does not
// alter aggregate usage.
func (s *Store) Track(name string, size int64) {
	if name == "" || size < 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trackedBytes[name] = size
}

// ReleaseTracked removes name's tracked reservation. fallbackSize is used
// for files created before this process when no explicit record exists.
func (s *Store) ReleaseTracked(name string, fallbackSize int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	size, found := s.trackedBytes[name]
	if !found {
		size = fallbackSize
	}
	delete(s.trackedBytes, name)
	s.releaseLocked(size)
}

func (s *Store) releaseLocked(size int64) {
	if size <= 0 {
		return
	}
	s.usedBytes -= size
	if s.usedBytes < 0 {
		s.usedBytes = 0
	}
}

func (s *Store) pathForName(name string) (string, error) {
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
		return "", ErrInvalidName
	}
	path := filepath.Join(s.root, name)
	if filepath.Dir(path) != s.root {
		return "", ErrInvalidName
	}
	return path, nil
}

func scanRegularFiles(root string) (int64, map[string]int64, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, nil, fmt.Errorf("mountscratch: scan root: %w", err)
	}
	total := int64(0)
	tracked := make(map[string]int64)
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return 0, nil, fmt.Errorf("mountscratch: inspect file: %w", err)
		}
		if info.Size() < 0 || total > math.MaxInt64-info.Size() {
			return 0, nil, ErrQuotaExceeded
		}
		total += info.Size()
		tracked[entry.Name()] = info.Size()
	}
	return total, tracked, nil
}

func scanRegularFilesInRoot(root *os.Root) (int64, map[string]int64, error) {
	if root == nil {
		return 0, nil, ErrInvalidConfig
	}
	directory, err := root.Open(".")
	if err != nil {
		return 0, nil, fmt.Errorf("mountscratch: open root for scan: %w", err)
	}
	defer directory.Close()
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return 0, nil, fmt.Errorf("mountscratch: scan root: %w", err)
	}

	total := int64(0)
	tracked := make(map[string]int64)
	for _, entry := range entries {
		info, err := root.Lstat(entry.Name())
		if err != nil {
			return 0, nil, fmt.Errorf("mountscratch: inspect file: %w", err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if info.Size() < 0 || total > math.MaxInt64-info.Size() {
			return 0, nil, ErrQuotaExceeded
		}
		total += info.Size()
		tracked[entry.Name()] = info.Size()
	}
	return total, tracked, nil
}

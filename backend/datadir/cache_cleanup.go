package datadir

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	cacheCleanupFilePrefix = ".tdrive-cache-cleanup-"
	cacheCleanupMaxBytes   = 4 << 10
)

// CacheCleanupTarget records one cache root that may be removed after the
// process that used it has exited. Custom locations carry their volume marker
// so an unmounted mount-point directory can never be mistaken for the old
// cache volume.
type CacheCleanupTarget struct {
	Base           string `json:"base"`
	Directory      string `json:"directory"`
	Marker         string `json:"marker,omitempty"`
	MarkerRequired bool   `json:"marker_required,omitempty"`
}

// CurrentCacheCleanupTarget snapshots the cache root selected by this process
// without creating it. The returned value can be journaled before replacing
// the persisted cache-location preference.
func CurrentCacheCleanupTarget() (CacheCleanupTarget, error) {
	mu.RLock()
	base := cacheOverride
	marker := cacheMarker
	markerRequired := cacheMarkerRequired
	unavailable := cacheUnavailable
	mu.RUnlock()
	if unavailable {
		return CacheCleanupTarget{}, ErrCacheUnavailable
	}
	if markerRequired && (base == "" || marker == "") {
		return CacheCleanupTarget{}, ErrCacheUnavailable
	}
	directory, err := cacheDirectoryPath(base)
	if err != nil {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: resolve cache root for cleanup journal: %w", err)
	}
	cleanupBase := filepath.Dir(directory)
	if markerRequired {
		cleanupBase = base
	}
	return normalizeCacheCleanupTarget(CacheCleanupTarget{
		Base:           cleanupBase,
		Directory:      directory,
		Marker:         marker,
		MarkerRequired: markerRequired,
	})
}

// ScheduleCurrentCacheCleanup journals the cache root this process is using.
// The journal is stored under persistent application data and survives a
// restart; it does not change the active cache selection.
func ScheduleCurrentCacheCleanup() error {
	target, err := CurrentCacheCleanupTarget()
	if err != nil {
		return err
	}
	return ScheduleCacheCleanup(target)
}

// ScheduleCacheCleanup durably records a cache root for cleanup on a later
// startup. Callers should schedule the old target before changing the saved
// cache-location preference.
func ScheduleCacheCleanup(target CacheCleanupTarget) error {
	target, err := normalizeCacheCleanupTarget(target)
	if err != nil {
		return err
	}
	configDir, err := Dir()
	if err != nil {
		return fmt.Errorf("datadir: resolve cache cleanup journal directory: %w", err)
	}
	payload, err := json.Marshal(target)
	if err != nil {
		return fmt.Errorf("datadir: encode cache cleanup journal: %w", err)
	}
	temp, err := os.CreateTemp(configDir, cacheCleanupFilePrefix+"*.tmp")
	if err != nil {
		return fmt.Errorf("datadir: create cache cleanup journal: %w", err)
	}
	tempPath := temp.Name()
	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(tempPath)
	}
	if err := temp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("datadir: secure cache cleanup journal: %w", err)
	}
	if _, err := temp.Write(payload); err != nil {
		cleanup()
		return fmt.Errorf("datadir: write cache cleanup journal: %w", err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("datadir: sync cache cleanup journal: %w", err)
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("datadir: close cache cleanup journal: %w", err)
	}
	finalPath := strings.TrimSuffix(tempPath, ".tmp") + ".json"
	if err := os.Rename(tempPath, finalPath); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("datadir: publish cache cleanup journal: %w", err)
	}
	return nil
}

// CleanupPendingCacheLocations consumes cleanup records before cache-backed
// services start. Entries for the active root are discarded without deletion.
// Unavailable or replaced custom volumes retain their records for a later
// startup, and cleanup errors never imply permission to use another volume.
func CleanupPendingCacheLocations() error {
	configDir, err := Dir()
	if err != nil {
		return fmt.Errorf("datadir: resolve cache cleanup journal directory: %w", err)
	}
	active, err := CurrentCacheCleanupTarget()
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(configDir)
	if err != nil {
		return fmt.Errorf("datadir: read cache cleanup journal directory: %w", err)
	}
	var cleanupErrors []error
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, cacheCleanupFilePrefix) || !strings.HasSuffix(name, ".json") {
			continue
		}
		journalPath := filepath.Join(configDir, name)
		target, readErr := readCacheCleanupTarget(journalPath)
		if readErr != nil {
			cleanupErrors = append(cleanupErrors, readErr)
			continue
		}
		if sameCacheCleanupPath(target.Directory, active.Directory) {
			if err := os.Remove(journalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				cleanupErrors = append(cleanupErrors, fmt.Errorf("datadir: remove active cache cleanup journal %s: %w", name, err))
			}
			continue
		}
		if err := removeScheduledCacheTree(target); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("datadir: defer cleanup of previous cache %s: %w", target.Directory, err))
			continue
		}
		if err := os.Remove(journalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("datadir: remove completed cache cleanup journal %s: %w", name, err))
		}
	}
	return errors.Join(cleanupErrors...)
}

func normalizeCacheCleanupTarget(target CacheCleanupTarget) (CacheCleanupTarget, error) {
	if target.Base == "" || target.Directory == "" {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: cache cleanup target is incomplete")
	}
	base, err := filepath.Abs(target.Base)
	if err != nil {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: resolve cache cleanup base: %w", err)
	}
	directory, err := filepath.Abs(target.Directory)
	if err != nil {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: resolve cache cleanup directory: %w", err)
	}
	base = filepath.Clean(base)
	directory = filepath.Clean(directory)
	if !sameCacheCleanupPath(directory, filepath.Join(base, appDir)) {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: cleanup target must be the direct TDrive cache child")
	}
	if target.MarkerRequired && target.Marker == "" {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: custom cache cleanup target has no volume marker")
	}
	if !target.MarkerRequired {
		target.Marker = ""
	}
	target.Base = base
	target.Directory = directory
	return target, nil
}

func readCacheCleanupTarget(path string) (CacheCleanupTarget, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: inspect cache cleanup journal: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > cacheCleanupMaxBytes {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: cache cleanup journal is not a bounded regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: open cache cleanup journal: %w", err)
	}
	openedInfo, statErr := file.Stat()
	if statErr != nil || !openedInfo.Mode().IsRegular() || !os.SameFile(info, openedInfo) {
		_ = file.Close()
		if statErr != nil {
			return CacheCleanupTarget{}, fmt.Errorf("datadir: inspect opened cache cleanup journal: %w", statErr)
		}
		return CacheCleanupTarget{}, fmt.Errorf("datadir: cache cleanup journal changed while opening")
	}
	payload, readErr := io.ReadAll(io.LimitReader(file, cacheCleanupMaxBytes+1))
	closeErr := file.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: read cache cleanup journal: %w", err)
	}
	currentInfo, err := os.Lstat(path)
	if err != nil || !currentInfo.Mode().IsRegular() || !os.SameFile(openedInfo, currentInfo) {
		if err != nil {
			return CacheCleanupTarget{}, fmt.Errorf("datadir: recheck cache cleanup journal: %w", err)
		}
		return CacheCleanupTarget{}, fmt.Errorf("datadir: cache cleanup journal changed while reading")
	}
	if len(payload) > cacheCleanupMaxBytes {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: cache cleanup journal exceeds %d bytes", cacheCleanupMaxBytes)
	}
	var target CacheCleanupTarget
	if err := json.Unmarshal(payload, &target); err != nil {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: parse cache cleanup journal: %w", err)
	}
	return normalizeCacheCleanupTarget(target)
}

func removeScheduledCacheTree(target CacheCleanupTarget) error {
	target, err := normalizeCacheCleanupTarget(target)
	if err != nil {
		return err
	}
	dataDir, err := dataDirectoryPath()
	if err != nil {
		return fmt.Errorf("resolve persistent data directory before cleanup: %w", err)
	}
	if cacheLocationPathsOverlap(target.Directory, dataDir) {
		return fmt.Errorf("refusing to remove a cache path that overlaps persistent application data")
	}
	root, err := os.OpenRoot(target.Base)
	if err != nil {
		return fmt.Errorf("open previous cache base: %w", err)
	}
	defer root.Close()
	rootInfo, err := root.Stat(".")
	if err != nil {
		return fmt.Errorf("inspect previous cache base: %w", err)
	}
	validate := func() error {
		if err := validateCacheBaseHandle(target.Base, rootInfo); err != nil {
			return err
		}
		if target.MarkerRequired {
			return validateCacheVolumeOnOpenBase(target.Base, root, rootInfo, target.Marker, true)
		}
		return nil
	}
	if err := validate(); err != nil {
		return err
	}
	// root is pinned to the previous base. Remove only its direct TDrive child;
	// removeCacheDirOnRoot rejects symlinked/replaced children and uses
	// os.Root.RemoveAll rather than resolving the path again for deletion.
	return removeCacheDirOnRoot(root, target.Base, appDir, validate)
}

func sameCacheCleanupPath(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

package datadir

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const maxCacheLocationPreferenceBytes int64 = 4 << 10

// CacheLocationConfigName is the persisted desktop cache-location preference.
// The preference itself lives in TDrive's persistent data directory, not cache.
const CacheLocationConfigName = "cache-location.json"

type cacheLocationPreference struct {
	Base   string `json:"base"`
	Marker string `json:"marker"`
}

// LoadCustomCacheLocation loads the user-selected desktop cache root. It is
// shared by the GUI and standalone CLI daemon so either backend owner uses the
// same cache preference. An unavailable or replaced volume remains an explicit
// override and therefore fails closed instead of falling back to the OS cache.
func LoadCustomCacheLocation() error {
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return nil
	}

	configDir, err := Dir()
	if err != nil {
		// Without the persistent preference root we cannot know whether a
		// custom volume was selected. Disable cache operations rather than
		// silently falling back to the OS cache directory.
		SetCacheUnavailable()
		return fmt.Errorf("datadir: resolve cache preference directory: %w", err)
	}
	configPath := filepath.Join(configDir, CacheLocationConfigName)
	preferenceInfo, err := os.Lstat(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		failClosedCacheLocationPreference(configPath)
		return fmt.Errorf("datadir: inspect cache location preference: %w", err)
	}
	if !preferenceInfo.Mode().IsRegular() {
		failClosedCacheLocationPreference(configPath)
		return fmt.Errorf("datadir: cache location preference must be a regular file")
	}
	if preferenceInfo.Size() <= 0 {
		failClosedCacheLocationPreference(configPath)
		return fmt.Errorf("datadir: cache location preference size is invalid")
	}
	if preferenceInfo.Size() > maxCacheLocationPreferenceBytes {
		failClosedCacheLocationPreference(configPath)
		return fmt.Errorf("datadir: cache location preference exceeds %d bytes", maxCacheLocationPreferenceBytes)
	}

	// Pin the preference file between inspection and reading. A symlink or
	// replacement at the config path must not redirect startup to an arbitrary
	// file, and the size limit keeps malformed state from causing unbounded
	// memory allocation.
	preferenceFile, err := os.Open(configPath)
	if err != nil {
		failClosedCacheLocationPreference(configPath)
		return fmt.Errorf("datadir: open cache location preference: %w", err)
	}
	openedInfo, statErr := preferenceFile.Stat()
	if statErr != nil || !openedInfo.Mode().IsRegular() || !os.SameFile(preferenceInfo, openedInfo) {
		_ = preferenceFile.Close()
		failClosedCacheLocationPreference(configPath)
		if statErr != nil {
			return fmt.Errorf("datadir: inspect opened cache location preference: %w", statErr)
		}
		return fmt.Errorf("datadir: cache location preference changed while opening")
	}
	payload, readErr := io.ReadAll(io.LimitReader(preferenceFile, maxCacheLocationPreferenceBytes+1))
	closeErr := preferenceFile.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		failClosedCacheLocationPreference(configPath)
		return fmt.Errorf("datadir: read cache location preference: %w", err)
	}
	currentInfo, err := os.Lstat(configPath)
	if err != nil || !currentInfo.Mode().IsRegular() || !os.SameFile(openedInfo, currentInfo) {
		failClosedCacheLocationPreference(configPath)
		if err != nil {
			return fmt.Errorf("datadir: recheck cache location preference: %w", err)
		}
		return fmt.Errorf("datadir: cache location preference changed while reading")
	}
	if int64(len(payload)) > maxCacheLocationPreferenceBytes {
		failClosedCacheLocationPreference(configPath)
		return fmt.Errorf("datadir: cache location preference exceeds %d bytes", maxCacheLocationPreferenceBytes)
	}
	var saved cacheLocationPreference
	if err := json.Unmarshal(payload, &saved); err != nil {
		failClosedCacheLocationPreference(configPath)
		return fmt.Errorf("datadir: parse cache location preference: %w", err)
	}
	if saved.Base == "" {
		failClosedCacheLocationPreference(configPath)
		return fmt.Errorf("datadir: cache location preference has an empty base path")
	}
	// The UI persists a canonical absolute path. Resolving a relative value
	// against the process working directory could select different volumes in
	// the GUI and CLI daemon, so malformed relative preferences fail closed.
	if !filepath.IsAbs(saved.Base) {
		failClosedCacheLocationPreference(configPath)
		return fmt.Errorf("datadir: cache location preference base path must be absolute")
	}

	base, err := filepath.Abs(saved.Base)
	if err != nil {
		failClosedCacheLocationPreference(configPath)
		return fmt.Errorf("datadir: resolve configured cache location: %w", err)
	}
	// Set the explicit override before touching the selected volume. If it has
	// been unmounted, the existing mount-point path must not become an implicit
	// route back to the default system cache.
	SetCustomCache(base, saved.Marker)
	baseInfo, err := os.Lstat(base)
	if err != nil {
		return fmt.Errorf("datadir: configured cache location is unavailable: %w", err)
	}
	if !baseInfo.IsDir() {
		return fmt.Errorf("datadir: configured cache location is not a real directory")
	}
	canonicalBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		return fmt.Errorf("datadir: canonicalize configured cache location: %w", err)
	}
	canonicalInfo, err := os.Stat(canonicalBase)
	if err != nil || !canonicalInfo.IsDir() || !os.SameFile(baseInfo, canonicalInfo) {
		if err == nil {
			err = fmt.Errorf("configured cache location changed while canonicalizing")
		}
		return fmt.Errorf("datadir: inspect configured cache location: %w", err)
	}

	dataDir, err := Dir()
	if err != nil {
		SetCacheUnavailable()
		return fmt.Errorf("datadir: resolve persistent application data: %w", err)
	}
	resolvedDataDir, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		SetCacheUnavailable()
		return fmt.Errorf("datadir: canonicalize persistent application data: %w", err)
	}
	cacheRoot := filepath.Join(canonicalBase, appDir)
	if cacheLocationPathsOverlap(cacheRoot, dataDir) || cacheLocationPathsOverlap(cacheRoot, resolvedDataDir) {
		SetCacheUnavailable()
		return fmt.Errorf("datadir: cache location cannot overlap TDrive's persistent application data")
	}
	if cacheInfo, statErr := os.Lstat(cacheRoot); statErr == nil {
		if cacheInfo.Mode()&os.ModeSymlink != 0 {
			resolvedCacheRoot, resolveErr := filepath.EvalSymlinks(cacheRoot)
			if resolveErr == nil &&
				(cacheLocationPathsOverlap(resolvedCacheRoot, dataDir) || cacheLocationPathsOverlap(resolvedCacheRoot, resolvedDataDir)) {
				SetCacheUnavailable()
				return fmt.Errorf("datadir: TDrive cache directory symlink resolves into persistent application data")
			}
			return fmt.Errorf("datadir: TDrive cache directory must be a real directory, not a symlink")
		}
		if !cacheInfo.IsDir() {
			return fmt.Errorf("datadir: TDrive cache directory must be a real directory")
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("datadir: inspect existing TDrive cache directory: %w", statErr)
	}

	SetCustomCache(canonicalBase, saved.Marker)
	if err := ValidateCacheVolume(); err != nil {
		return fmt.Errorf("datadir: configured cache volume validation failed: %w", err)
	}
	return nil
}


// failClosedCacheLocationPreference installs an override that cannot be used
// as a cache root. It is used when a preference file exists but cannot be
// trusted or read, preventing startup from silently falling back to the
// operating-system cache. A missing preference file is handled separately.
func failClosedCacheLocationPreference(configPath string) {
	SetCustomCache(configPath, "")
}

func cacheLocationPathsOverlap(a, b string) bool {
	contains := func(parent, child string) bool {
		relative, err := filepath.Rel(parent, child)
		return err == nil && (relative == "." ||
			(relative != ".." && !filepath.IsAbs(relative) &&
				!strings.HasPrefix(relative, ".."+string(filepath.Separator))))
	}
	return contains(a, b) || contains(b, a)
}

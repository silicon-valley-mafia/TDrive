package datadir

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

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
		return fmt.Errorf("datadir: resolve cache preference directory: %w", err)
	}
	configPath := filepath.Join(configDir, CacheLocationConfigName)
	payload, err := os.ReadFile(configPath)
	if errors.Is(err, os.ErrNotExist) {
		// Distinguish an absent preference from a dangling symlink. The latter
		// means a preference exists but cannot be read, so it must not silently
		// re-enable the OS-default cache.
		if _, statErr := os.Lstat(configPath); errors.Is(statErr, os.ErrNotExist) {
			return nil
		}
		failClosedCacheLocationPreference(configPath)
		return fmt.Errorf("datadir: read cache location preference: %w", err)
	}
	if err != nil {
		failClosedCacheLocationPreference(configPath)
		return fmt.Errorf("datadir: read cache location preference: %w", err)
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
		SetCache("")
		return fmt.Errorf("datadir: resolve persistent application data: %w", err)
	}
	resolvedDataDir, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		SetCache("")
		return fmt.Errorf("datadir: canonicalize persistent application data: %w", err)
	}
	cacheRoot := filepath.Join(canonicalBase, appDir)
	if cacheLocationPathsOverlap(cacheRoot, dataDir) || cacheLocationPathsOverlap(cacheRoot, resolvedDataDir) {
		SetCache("")
		return fmt.Errorf("datadir: cache location cannot overlap TDrive's persistent application data")
	}
	if cacheInfo, statErr := os.Lstat(cacheRoot); statErr == nil {
		if cacheInfo.Mode()&os.ModeSymlink != 0 {
			resolvedCacheRoot, resolveErr := filepath.EvalSymlinks(cacheRoot)
			if resolveErr == nil &&
				(cacheLocationPathsOverlap(resolvedCacheRoot, dataDir) || cacheLocationPathsOverlap(resolvedCacheRoot, resolvedDataDir)) {
				SetCache("")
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

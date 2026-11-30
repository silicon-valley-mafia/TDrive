package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"TDrive/backend/datadir"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const cacheLocationConfigName = "cache-location.json"

var errUnsafeCacheLocation = errors.New("cache location overlaps or resolves into persistent application data")

// CacheLocation reports both the user-selected base and TDrive's actual cache
// directory beneath it. Base is empty while the platform default is in use.
type CacheLocation struct {
	Directory string `json:"directory"`
	Base      string `json:"base"`
}

type savedCacheLocation struct {
	Base   string `json:"base"`
	Marker string `json:"marker"`
}

// GetCacheLocation reports the cache directory currently used by this process.
func (a *App) GetCacheLocation() (CacheLocation, error) {
	directory, err := datadir.CacheDir()
	if err != nil {
		return CacheLocation{}, fmt.Errorf("resolve cache directory: %w", err)
	}
	return CacheLocation{Directory: directory, Base: datadir.CacheBase()}, nil
}

// SelectCacheLocation opens the native directory picker and persists a custom
// cache base. The active cache objects capture their path at startup, so the
// new location is applied after restarting TDrive. Existing cache contents are
// left at their old location and are regenerated on demand.
func (a *App) SelectCacheLocation() (CacheLocation, error) {
	if application.System.IsMobile() {
		return CacheLocation{}, fmt.Errorf("custom cache locations are only supported on desktop")
	}
	if a.wails == nil {
		return CacheLocation{}, fmt.Errorf("native folder picker is unavailable")
	}

	selected, err := a.wails.Dialog.OpenFile().
		CanChooseFiles(false).
		CanChooseDirectories(true).
		SetTitle("Choose TDrive cache location").
		PromptForSingleSelection()
	if err != nil {
		return CacheLocation{}, err
	}
	if selected == "" {
		return CacheLocation{}, nil
	}

	base, directory, err := validateCacheBase(selected)
	if err != nil {
		return CacheLocation{}, err
	}
	// Validate the location against persistent app data before writing the
	// volume marker into the selected root.
	marker, err := ensureCacheVolumeMarker(base)
	if err != nil {
		return CacheLocation{}, err
	}
	if err := saveCacheLocation(base, marker); err != nil {
		return CacheLocation{}, err
	}
	return CacheLocation{Directory: directory, Base: base}, nil
}

// loadCacheLocation is called during desktop startup before cache-backed
// services are constructed. An unavailable custom volume remains configured
// so cache operations fail closed instead of using the system cache directory.
func loadCacheLocation() error {
	if application.System.IsMobile() {
		return nil
	}

	configDir, err := datadir.Dir()
	if err != nil {
		return fmt.Errorf("resolve TDrive config directory: %w", err)
	}
	payload, err := os.ReadFile(filepath.Join(configDir, cacheLocationConfigName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read cache location: %w", err)
	}

	var saved savedCacheLocation
	if err := json.Unmarshal(payload, &saved); err != nil {
		return fmt.Errorf("parse cache location: %w", err)
	}
	if saved.Base == "" {
		return nil
	}
	base, err := filepath.Abs(saved.Base)
	if err != nil {
		return fmt.Errorf("resolve configured cache location: %w", err)
	}
	// Keep the explicit override active before probing it. CacheDir checks
	// the marker every time, so an unmounted mount-point directory cannot be
	// mistaken for the selected volume on the underlying filesystem. A legacy
	// setting without a marker also fails closed until the user selects again.
	datadir.SetCustomCache(base, saved.Marker)
	if saved.Marker == "" {
		return fmt.Errorf("configured cache location has no volume identity marker; select the location again")
	}
	info, statErr := os.Stat(base)
	if statErr != nil {
		return fmt.Errorf("configured cache location is unavailable: %w", statErr)
	}
	if !info.IsDir() {
		return fmt.Errorf("configured cache location is not a directory")
	}
	markerContents, markerErr := os.ReadFile(filepath.Join(base, datadir.CacheVolumeMarkerName))
	if markerErr != nil {
		return fmt.Errorf("configured cache volume identity is unavailable: %w", markerErr)
	}
	if strings.TrimSpace(string(markerContents)) != saved.Marker {
		return fmt.Errorf("configured cache volume identity does not match the selected volume")
	}

	// Existing paths must pass overlap and symlink checks before any cache
	// directory is created; unsafe paths are never activated.
	validatedBase, _, err := validateCacheBase(base)
	if err != nil {
		if errors.Is(err, errUnsafeCacheLocation) {
			datadir.SetCache("")
		}
		return fmt.Errorf("configured cache location is invalid: %w", err)
	}
	datadir.SetCustomCache(validatedBase, saved.Marker)
	return nil
}

func validateCacheBase(selected string) (string, string, error) {
	if selected == "" {
		return "", "", fmt.Errorf("cache location cannot be empty")
	}

	absolute, err := filepath.Abs(selected)
	if err != nil {
		return "", "", fmt.Errorf("resolve selected cache directory: %w", err)
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", "", fmt.Errorf("resolve selected cache directory: %w", err)
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return "", "", fmt.Errorf("inspect selected cache directory: %w", err)
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf("selected cache location is not a directory")
	}

	dataDir, err := datadir.Dir()
	if err != nil {
		return "", "", fmt.Errorf("%w: resolve TDrive data directory: %v", errUnsafeCacheLocation, err)
	}
	resolvedDataDir, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		return "", "", fmt.Errorf("%w: resolve TDrive data directory: %v", errUnsafeCacheLocation, err)
	}
	directory := filepath.Join(absolute, "TDrive")
	if pathsOverlap(directory, dataDir) || pathsOverlap(directory, resolvedDataDir) {
		return "", "", fmt.Errorf("%w: cache location cannot overlap TDrive's persistent data directory", errUnsafeCacheLocation)
	}

	// Reject an existing TDrive cache-directory symlink that resolves into
	// persistent data before chmod or any cache subsystem can write through it.
	if _, err := os.Lstat(directory); err == nil {
		resolvedDirectory, err := filepath.EvalSymlinks(directory)
		if err != nil {
			return "", "", fmt.Errorf("%w: resolve existing TDrive cache directory: %v", errUnsafeCacheLocation, err)
		}
		if pathsOverlap(resolvedDirectory, resolvedDataDir) {
			return "", "", fmt.Errorf("%w: cache location cannot overlap TDrive's persistent data directory", errUnsafeCacheLocation)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", "", fmt.Errorf("inspect existing TDrive cache directory: %w", err)
	}

	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", "", fmt.Errorf("create TDrive cache directory: %w", err)
	}
	resolvedDirectory, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return "", "", fmt.Errorf("resolve TDrive cache directory: %w", err)
	}
	if pathsOverlap(resolvedDirectory, resolvedDataDir) {
		return "", "", fmt.Errorf("%w: cache location cannot overlap TDrive's persistent data directory", errUnsafeCacheLocation)
	}
	_ = os.Chmod(directory, 0o700)

	probe, err := os.CreateTemp(directory, ".tdrive-cache-check-*")
	if err != nil {
		return "", "", fmt.Errorf("selected cache directory is not writable: %w", err)
	}
	probePath := probe.Name()
	if err := probe.Close(); err != nil {
		_ = os.Remove(probePath)
		return "", "", fmt.Errorf("close cache location check: %w", err)
	}
	if err := os.Remove(probePath); err != nil {
		return "", "", fmt.Errorf("remove cache location check: %w", err)
	}

	return absolute, directory, nil
}

func ensureCacheVolumeMarker(base string) (string, error) {
	markerPath := filepath.Join(base, datadir.CacheVolumeMarkerName)
	markerInfo, statErr := os.Lstat(markerPath)
	if statErr == nil {
		if !markerInfo.Mode().IsRegular() {
			return "", fmt.Errorf("cache volume marker at %q is not a regular file", markerPath)
		}
		contents, err := os.ReadFile(markerPath)
		if err != nil {
			return "", fmt.Errorf("read cache volume marker: %w", err)
		}
		marker := strings.TrimSpace(string(contents))
		if marker == "" {
			return "", fmt.Errorf("cache volume marker at %q is empty", markerPath)
		}
		if err := os.Chmod(markerPath, 0o600); err != nil {
			return "", fmt.Errorf("secure cache volume marker: %w", err)
		}
		return marker, nil
	}
	if !errors.Is(statErr, os.ErrNotExist) {
		return "", fmt.Errorf("inspect cache volume marker: %w", statErr)
	}

	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return "", fmt.Errorf("generate cache volume identity: %w", err)
	}
	marker := hex.EncodeToString(token)
	temp, err := os.CreateTemp(base, ".tdrive-cache-volume-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create cache volume marker: %w", err)
	}
	tempPath := temp.Name()
	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(tempPath)
	}
	if err := temp.Chmod(0o600); err != nil {
		cleanup()
		return "", fmt.Errorf("secure cache volume marker: %w", err)
	}
	if _, err := temp.WriteString(marker + "\n"); err != nil {
		cleanup()
		return "", fmt.Errorf("write cache volume marker: %w", err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return "", fmt.Errorf("sync cache volume marker: %w", err)
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempPath)
		return "", fmt.Errorf("close cache volume marker: %w", err)
	}
	if err := os.Rename(tempPath, markerPath); err != nil {
		_ = os.Remove(tempPath)
		// Another TDrive process may have created the marker after the read.
		// Reuse it instead of invalidating the other instance's saved config.
		if existing, readErr := os.ReadFile(markerPath); readErr == nil {
			existingMarker := strings.TrimSpace(string(existing))
			if existingMarker != "" {
				return existingMarker, nil
			}
		}
		return "", fmt.Errorf("install cache volume marker: %w", err)
	}
	return marker, nil
}

func saveCacheLocation(base, marker string) error {
	configDir, err := datadir.Dir()
	if err != nil {
		return fmt.Errorf("resolve TDrive config directory: %w", err)
	}
	payload, err := json.MarshalIndent(savedCacheLocation{Base: base, Marker: marker}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode cache location: %w", err)
	}

	configPath := filepath.Join(configDir, cacheLocationConfigName)
	temp, err := os.CreateTemp(configDir, ".cache-location-*.tmp")
	if err != nil {
		return fmt.Errorf("create cache location config: %w", err)
	}
	tempPath := temp.Name()
	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(tempPath)
	}
	if err := temp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("secure cache location config: %w", err)
	}
	if _, err := temp.Write(payload); err != nil {
		cleanup()
		return fmt.Errorf("write cache location config: %w", err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync cache location config: %w", err)
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("close cache location config: %w", err)
	}

	// os.Rename replaces atomically on Unix. Windows requires the destination
	// to be removed first, leaving only this small preference-file update
	// non-atomic; cache payloads and persistent application data are untouched.
	if runtime.GOOS == "windows" {
		if err := os.Remove(configPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			_ = os.Remove(tempPath)
			return fmt.Errorf("replace cache location config: %w", err)
		}
	}
	if err := os.Rename(tempPath, configPath); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("save cache location config: %w", err)
	}
	return nil
}

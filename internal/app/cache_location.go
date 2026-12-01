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

	// Open the selected directory before validating or probing it. The
	// same handle is carried through marker creation so an unmount between
	// these steps cannot turn the underlying mount-point directory into the
	// newly selected cache volume.
	selectedRoot, err := os.Open(selected)
	if err != nil {
		return CacheLocation{}, fmt.Errorf("open selected cache directory: %w", err)
	}
	defer selectedRoot.Close()
	base, directory, err := validateCacheBaseOnOpenDirectory(selected, selectedRoot)
	if err != nil {
		return CacheLocation{}, err
	}
	// Validate the location against persistent app data before writing the
	// volume marker into the selected root.
	marker, err := ensureCacheVolumeMarkerOnOpenDirectory(base, selectedRoot)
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
	if len(saved.Marker) > datadir.CacheVolumeMarkerMaxBytes {
		return fmt.Errorf("configured cache location volume identity exceeds %d bytes", datadir.CacheVolumeMarkerMaxBytes)
	}
	info, statErr := os.Lstat(base)
	if statErr != nil {
		return fmt.Errorf("configured cache location is unavailable: %w", statErr)
	}
	if !info.IsDir() {
		return fmt.Errorf("configured cache location is not a real directory")
	}
	markerPath := filepath.Join(base, datadir.CacheVolumeMarkerName)
	markerInfo, markerErr := os.Lstat(markerPath)
	if markerErr != nil {
		return fmt.Errorf("configured cache volume identity is unavailable: %w", markerErr)
	}
	if !markerInfo.Mode().IsRegular() {
		return fmt.Errorf("configured cache volume marker is not a regular file")
	}
	markerFile, markerErr := os.Open(markerPath)
	if markerErr != nil {
		return fmt.Errorf("configured cache volume identity is unavailable: %w", markerErr)
	}
	openedMarkerInfo, markerErr := markerFile.Stat()
	if markerErr != nil {
		_ = markerFile.Close()
		return fmt.Errorf("inspect configured cache volume identity: %w", markerErr)
	}
	if !openedMarkerInfo.Mode().IsRegular() || !os.SameFile(markerInfo, openedMarkerInfo) {
		_ = markerFile.Close()
		return fmt.Errorf("configured cache volume identity changed while opening")
	}
	markerContents, readErr := datadir.ReadCacheVolumeMarker(markerFile)
	closeErr := markerFile.Close()
	if readErr != nil {
		return fmt.Errorf("configured cache volume identity is invalid: %w", readErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close configured cache volume identity: %w", closeErr)
	}
	currentMarkerInfo, markerErr := os.Lstat(markerPath)
	if markerErr != nil || !os.SameFile(openedMarkerInfo, currentMarkerInfo) {
		return fmt.Errorf("configured cache volume identity changed while reading")
	}
	if markerContents != saved.Marker {
		return fmt.Errorf("configured cache volume identity does not match the selected volume")
	}
	// This validation is read-only: it rejects app-data overlap and symlinked
	// cache roots before the explicit override is retained.
	validatedBase, _, err := validateCacheBase(base)
	if err != nil {
		if errors.Is(err, errUnsafeCacheLocation) {
			datadir.SetCache("")
		}
		return fmt.Errorf("configured cache location is invalid: %w", err)
	}
	datadir.SetCustomCache(validatedBase, saved.Marker)
	if err := datadir.ValidateCacheVolume(); err != nil {
		return fmt.Errorf("configured cache volume validation failed: %w", err)
	}
	return nil
}

func validateCacheBase(selected string) (string, string, error) {
	if selected == "" {
		return "", "", fmt.Errorf("cache location cannot be empty")
	}
	root, err := os.Open(selected)
	if err != nil {
		return "", "", fmt.Errorf("open selected cache directory: %w", err)
	}
	defer root.Close()
	return validateCacheBaseOnOpenDirectory(selected, root)
}

func validateCacheBaseOnOpenDirectory(selected string, root *os.File) (string, string, error) {
	if selected == "" {
		return "", "", fmt.Errorf("cache location cannot be empty")
	}
	rootInfo, err := root.Stat()
	if err != nil {
		return "", "", fmt.Errorf("inspect selected cache directory handle: %w", err)
	}
	if !rootInfo.IsDir() {
		return "", "", fmt.Errorf("selected cache location is not a real directory")
	}

	absolute, err := filepath.Abs(selected)
	if err != nil {
		return "", "", fmt.Errorf("resolve selected cache directory: %w", err)
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", "", fmt.Errorf("resolve selected cache directory: %w", err)
	}
	ensureSameBase := func() error {
		pathInfo, err := os.Stat(absolute)
		if err != nil {
			return fmt.Errorf("selected cache directory became unavailable: %w", err)
		}
		if !pathInfo.IsDir() || !os.SameFile(rootInfo, pathInfo) {
			return fmt.Errorf("selected cache directory changed during validation")
		}
		return nil
	}
	if err := ensureSameBase(); err != nil {
		return "", "", err
	}
	info, err := os.Lstat(absolute)
	if err != nil {
		return "", "", fmt.Errorf("inspect selected cache directory: %w", err)
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf("selected cache location is not a real directory")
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

	// Probe the existing TDrive cache directory when present; otherwise probe
	// the selected base. Keep a handle to the probe directory as well so the
	// temporary write cannot silently land on a replacement mount-point path.
	probeDir := absolute
	probeRootInfo := rootInfo
	if cacheInfo, statErr := os.Lstat(directory); statErr == nil {
		if cacheInfo.Mode()&os.ModeSymlink != 0 {
			resolvedCacheDir, resolveErr := filepath.EvalSymlinks(directory)
			if resolveErr == nil && (pathsOverlap(resolvedCacheDir, dataDir) || pathsOverlap(resolvedCacheDir, resolvedDataDir)) {
				return "", "", fmt.Errorf("%w: TDrive cache directory symlink resolves into persistent application data", errUnsafeCacheLocation)
			}
			return "", "", fmt.Errorf("TDrive cache directory must be a real directory, not a symlink")
		}
		if !cacheInfo.IsDir() {
			return "", "", fmt.Errorf("TDrive cache directory must be a real directory")
		}
		probeHandle, openErr := os.Open(directory)
		if openErr != nil {
			return "", "", fmt.Errorf("open TDrive cache directory for write check: %w", openErr)
		}
		defer probeHandle.Close()
		probeRootInfo, err = probeHandle.Stat()
		if err != nil {
			return "", "", fmt.Errorf("inspect TDrive cache directory handle: %w", err)
		}
		if !probeRootInfo.IsDir() || !os.SameFile(cacheInfo, probeRootInfo) {
			return "", "", fmt.Errorf("TDrive cache directory changed while opening the write-check handle")
		}
		probeDir = directory
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", "", fmt.Errorf("inspect existing TDrive cache directory: %w", statErr)
	}

	ensureSameProbeDir := func() error {
		if err := ensureSameBase(); err != nil {
			return err
		}
		pathInfo, err := os.Stat(probeDir)
		if err != nil {
			return fmt.Errorf("cache write-check directory became unavailable: %w", err)
		}
		if !pathInfo.IsDir() || !os.SameFile(probeRootInfo, pathInfo) {
			return fmt.Errorf("cache write-check directory changed during validation")
		}
		return nil
	}
	if err := ensureSameProbeDir(); err != nil {
		return "", "", err
	}

	probe, err := os.CreateTemp(probeDir, ".tdrive-cache-check-*")
	if err != nil {
		return "", "", fmt.Errorf("selected cache directory is not writable: %w", err)
	}
	probeInfo, statErr := probe.Stat()
	closeErr := probe.Close()
	if err := errors.Join(statErr, closeErr); err != nil {
		return "", "", fmt.Errorf("create cache write-check file: %w", err)
	}
	removeProbeIfSame := func() {
		current, err := os.Lstat(probe.Name())
		if err == nil && current.Mode().IsRegular() && os.SameFile(probeInfo, current) {
			_ = os.Remove(probe.Name())
		}
	}
	if err := ensureSameProbeDir(); err != nil {
		removeProbeIfSame()
		return "", "", err
	}
	currentProbeInfo, err := os.Lstat(probe.Name())
	if err != nil || !currentProbeInfo.Mode().IsRegular() || !os.SameFile(probeInfo, currentProbeInfo) {
		removeProbeIfSame()
		return "", "", fmt.Errorf("cache write-check file changed during validation")
	}
	if err := os.Remove(probe.Name()); err != nil {
		return "", "", fmt.Errorf("remove cache location check: %w", err)
	}
	if err := ensureSameProbeDir(); err != nil {
		return "", "", err
	}

	return absolute, directory, nil
}

func ensureCacheVolumeMarker(base string) (string, error) {
	root, err := os.Open(base)
	if err != nil {
		return "", fmt.Errorf("open selected cache directory: %w", err)
	}
	defer root.Close()
	return ensureCacheVolumeMarkerOnOpenDirectory(base, root)
}

// ensureCacheVolumeMarkerOnOpenDirectory binds marker operations to the
// directory object opened before any marker read or creation. If a removable
// mount disappears and the same pathname starts resolving to its underlying
// directory, SameFile detects the replacement before the preference can be
// saved. The open directory handle also lets us identify and remove only a
// marker file this call created during a detected path swap.
func ensureCacheVolumeMarkerOnOpenDirectory(base string, root *os.File) (string, error) {
	rootInfo, err := root.Stat()
	if err != nil {
		return "", fmt.Errorf("inspect selected cache directory handle: %w", err)
	}
	if !rootInfo.IsDir() {
		return "", fmt.Errorf("selected cache location is not a directory")
	}
	ensureSameRoot := func() error {
		pathInfo, err := os.Stat(base)
		if err != nil {
			return fmt.Errorf("selected cache directory became unavailable: %w", err)
		}
		if !pathInfo.IsDir() || !os.SameFile(rootInfo, pathInfo) {
			return fmt.Errorf("selected cache directory changed while creating its volume identity")
		}
		return nil
	}
	if err := ensureSameRoot(); err != nil {
		return "", err
	}

	markerPath := filepath.Join(base, datadir.CacheVolumeMarkerName)
	markerInfo, statErr := os.Lstat(markerPath)
	if statErr == nil {
		if !markerInfo.Mode().IsRegular() {
			return "", fmt.Errorf("cache volume marker at %q is not a regular file", markerPath)
		}
		markerFile, err := os.Open(markerPath)
		if err != nil {
			return "", fmt.Errorf("read cache volume marker: %w", err)
		}
		openedInfo, err := markerFile.Stat()
		if err != nil {
			_ = markerFile.Close()
			return "", fmt.Errorf("inspect cache volume marker: %w", err)
		}
		if !openedInfo.Mode().IsRegular() || !os.SameFile(markerInfo, openedInfo) {
			_ = markerFile.Close()
			return "", fmt.Errorf("cache volume marker changed while opening")
		}
		marker, readErr := datadir.ReadCacheVolumeMarker(markerFile)
		closeErr := markerFile.Close()
		if err := errors.Join(readErr, closeErr); err != nil {
			return "", fmt.Errorf("read cache volume marker: %w", err)
		}
		currentMarkerInfo, err := os.Lstat(markerPath)
		if err != nil || !os.SameFile(openedInfo, currentMarkerInfo) {
			return "", fmt.Errorf("cache volume marker changed while reading")
		}
		if err := ensureSameRoot(); err != nil {
			return "", err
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
	markerFile, err := os.OpenFile(markerPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		// Another instance may have installed the marker after our initial
		// read. Re-enter the existing-marker path, still bound to this handle.
		return ensureCacheVolumeMarkerOnOpenDirectory(base, root)
	}
	if err != nil {
		return "", fmt.Errorf("create cache volume marker: %w", err)
	}
	createdInfo, err := markerFile.Stat()
	if err != nil {
		_ = markerFile.Close()
		return "", fmt.Errorf("inspect newly created cache volume marker: %w", err)
	}
	removeCreatedMarker := func() {
		current, err := os.Lstat(markerPath)
		if err == nil && current.Mode().IsRegular() && os.SameFile(createdInfo, current) {
			// This only removes the exact inode created above. If the pathname
			// now points to a pre-existing underlying file, it is left untouched.
			_ = os.Remove(markerPath)
		}
	}
	if err := ensureSameRoot(); err != nil {
		_ = markerFile.Close()
		removeCreatedMarker()
		return "", err
	}
	if _, err := markerFile.WriteString(marker + "\n"); err != nil {
		_ = markerFile.Close()
		removeCreatedMarker()
		return "", fmt.Errorf("write cache volume marker: %w", err)
	}
	if err := markerFile.Sync(); err != nil {
		_ = markerFile.Close()
		removeCreatedMarker()
		return "", fmt.Errorf("sync cache volume marker: %w", err)
	}
	if err := markerFile.Close(); err != nil {
		removeCreatedMarker()
		return "", fmt.Errorf("close cache volume marker: %w", err)
	}
	if err := ensureSameRoot(); err != nil {
		removeCreatedMarker()
		return "", err
	}
	currentMarkerInfo, err := os.Lstat(markerPath)
	if err != nil || !currentMarkerInfo.Mode().IsRegular() || !os.SameFile(createdInfo, currentMarkerInfo) {
		return "", fmt.Errorf("cache volume marker changed while being installed")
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

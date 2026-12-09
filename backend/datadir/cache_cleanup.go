package datadir

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	pendingCacheCleanupFileName = "pending-cache-cleanup.json"
	pendingCacheCleanupMaxBytes = 64 << 10
	pendingCacheCleanupMaxTries = 5
)

var (
	errPendingMountStaging         = errors.New("datadir: previous cache has staged mount writes awaiting recovery")
	errUnavailableCacheCleanupBase = errors.New("datadir: previous cache cleanup base is unavailable")
	errInvalidPendingCacheCleanup  = errors.New("datadir: invalid pending cache cleanup journal")

	// The GUI and CLI daemon cannot own this data directory simultaneously.
	// This mutex also serializes concurrent Settings actions within the GUI.
	pendingCacheCleanupMu sync.Mutex
)

// CacheCleanupTarget describes the cache root that should be removed after a
// preference change. Base is the directory containing TDrive; Marker is empty
// for the OS default and is required for a user-selected volume.
type CacheCleanupTarget struct {
	// Base is the directory opened as the cleanup root.
	Base string
	// Directory is the exact TDrive cache child beneath Base. It is normally
	// "TDrive", but Windows profile-isolated defaults use "TDrive-profile-<id>".
	Directory      string
	Marker         string
	MarkerRequired bool
}

type pendingCacheCleanupRecord struct {
	Base      string    `json:"base"`
	Directory string    `json:"directory"`
	Marker    string    `json:"marker"`
	Timestamp time.Time `json:"timestamp"`
	Attempts  int       `json:"attempts"`
}

// CurrentCacheCleanupTarget snapshots the active cache base without creating
// directories or changing cache selection.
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
	if markerRequired {
		if base == "" || marker == "" {
			return CacheCleanupTarget{}, ErrCacheUnavailable
		}
		return normalizeCacheCleanupTarget(CacheCleanupTarget{Base: base, Directory: appDir, Marker: marker, MarkerRequired: true})
	}
	if base != "" {
		return normalizeCacheCleanupTarget(CacheCleanupTarget{Base: base, Directory: appDir})
	}
	if base == "" {
		// Resolve the actual default TDrive cache root rather than assuming
		// os.UserCacheDir()/TDrive. Nonstandard Windows profiles use a
		// profile-specific directory returned by defaultCachePath.
		directory, err := cacheDirectoryPath("")
		if err != nil {
			return CacheCleanupTarget{}, fmt.Errorf("datadir: resolve OS cache directory for cleanup: %w", err)
		}
		base = filepath.Dir(directory)
		return normalizeCacheCleanupTarget(CacheCleanupTarget{Base: base, Directory: filepath.Base(directory)})
	}
	return normalizeCacheCleanupTarget(CacheCleanupTarget{Base: base, Directory: appDir})
}

// ScheduleCurrentCacheCleanup appends the active cache root to the persistent
// cleanup journal. The record is consumed only by a later process startup.
func ScheduleCurrentCacheCleanup() error {
	target, err := CurrentCacheCleanupTarget()
	if err != nil {
		return err
	}
	return ScheduleCacheCleanup(target)
}

// ScheduleCacheCleanup appends a root to pending-cache-cleanup.json. Existing
// records are preserved so multiple preference changes before restart cannot
// orphan earlier cache locations.
func ScheduleCacheCleanup(target CacheCleanupTarget) error {
	pendingCacheCleanupMu.Lock()
	defer pendingCacheCleanupMu.Unlock()

	target, err := normalizeCacheCleanupTarget(target)
	if err != nil {
		return err
	}
	configDir, err := Dir()
	if err != nil {
		return fmt.Errorf("datadir: resolve cache cleanup journal directory: %w", err)
	}
	path := filepath.Join(configDir, pendingCacheCleanupFileName)
	records, err := readPendingCacheCleanup(path)
	if errors.Is(err, os.ErrNotExist) {
		records = nil
	} else if errors.Is(err, errInvalidPendingCacheCleanup) {
		if quarantineErr := quarantineInvalidPendingCacheCleanup(path, err); quarantineErr != nil {
			return errors.Join(err, quarantineErr)
		}
		records = nil
	} else if err != nil {
		return err
	}
	for _, record := range records {
		if sameCacheCleanupDirectory(record.Base, record.Directory, target.Base, target.Directory) && record.Marker == target.Marker {
			// Preserve the original timestamp and retry count. Repeated preference
			// changes must not spend several cleanup attempts in one startup.
			return nil
		}
	}
	records = append(records, pendingCacheCleanupRecord{
		Base:      target.Base,
		Directory: target.Directory,
		Marker:    target.Marker,
		Timestamp: time.Now().UTC(),
	})
	return writePendingCacheCleanup(configDir, records)
}

// PendingCacheStagingRoots returns the staging directories for previous cache
// locations whose cleanup is still pending. Mount-write journal records store
// absolute stage paths, so recovery must be able to open files under an older
// custom cache root before that root can be safely removed.
func PendingCacheStagingRoots(driveID int64) ([]string, error) {
	if driveID <= 0 {
		return nil, fmt.Errorf("datadir: mount staging drive ID must be positive")
	}
	pendingCacheCleanupMu.Lock()
	defer pendingCacheCleanupMu.Unlock()

	configDir, err := Dir()
	if err != nil {
		return nil, fmt.Errorf("datadir: resolve cache cleanup journal directory: %w", err)
	}
	path := filepath.Join(configDir, pendingCacheCleanupFileName)
	records, err := readPendingCacheCleanup(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	active, activeErr := CurrentCacheCleanupTarget()
	if activeErr != nil && !errors.Is(activeErr, ErrCacheUnavailable) {
		return nil, activeErr
	}
	var roots []string
	for _, record := range records {
		target, err := normalizeCacheCleanupTarget(CacheCleanupTarget{
			Base: record.Base, Directory: record.Directory, Marker: record.Marker, MarkerRequired: record.Marker != "",
		})
		if err != nil {
			return nil, fmt.Errorf("datadir: validate previous cache staging target: %w", err)
		}
		if activeErr == nil && sameCacheCleanupDirectory(target.Base, target.Directory, active.Base, active.Directory) {
			continue
		}
		// The cleanup journal is persistent application state. Never let a
		// staged-write path be resolved through a record that points back into
		// that same tree, even if the record itself is otherwise well-formed.
		if PathsOverlap(filepath.Join(target.Base, target.Directory), configDir) {
			continue
		}

		baseRoot, err := os.OpenRoot(target.Base)
		if err != nil {
			continue
		}
		baseInfo, statErr := baseRoot.Stat(".")
		if statErr == nil {
			statErr = validateCacheBaseHandle(target.Base, baseInfo)
		}
		if statErr == nil && target.MarkerRequired {
			statErr = validateCacheVolumeOnOpenBase(target.Base, baseRoot, baseInfo, target.Marker, true)
		}
		if statErr != nil {
			_ = baseRoot.Close()
			continue
		}

		cacheInfo, err := baseRoot.Lstat(target.Directory)
		if err != nil || !cacheInfo.IsDir() {
			_ = baseRoot.Close()
			continue
		}
		cacheRoot, err := baseRoot.OpenRoot(target.Directory)
		if err != nil {
			_ = baseRoot.Close()
			continue
		}
		openedCacheInfo, openStatErr := cacheRoot.Stat(".")
		if openStatErr != nil || !os.SameFile(cacheInfo, openedCacheInfo) {
			_ = cacheRoot.Close()
			_ = baseRoot.Close()
			continue
		}
		stagingInfo, err := cacheRoot.Lstat("mount-staging")
		if err != nil || !stagingInfo.IsDir() {
			_ = cacheRoot.Close()
			_ = baseRoot.Close()
			continue
		}
		stagingRoot, err := cacheRoot.OpenRoot("mount-staging")
		if err != nil {
			_ = cacheRoot.Close()
			_ = baseRoot.Close()
			continue
		}
		openedStagingInfo, stagingStatErr := stagingRoot.Stat(".")
		if stagingStatErr != nil || !os.SameFile(stagingInfo, openedStagingInfo) {
			_ = stagingRoot.Close()
			_ = cacheRoot.Close()
			_ = baseRoot.Close()
			continue
		}
		driveDirectory := strconv.FormatInt(driveID, 10)
		driveInfo, err := stagingRoot.Lstat(driveDirectory)
		if err == nil && driveInfo.IsDir() {
			driveRoot, openErr := stagingRoot.OpenRoot(driveDirectory)
			if openErr == nil {
				openedDriveInfo, driveStatErr := driveRoot.Stat(".")
				if driveStatErr == nil && os.SameFile(driveInfo, openedDriveInfo) {
					roots = append(roots, filepath.Join(target.Base, target.Directory, "mount-staging", driveDirectory))
				}
				_ = driveRoot.Close()
			}
		}
		_ = stagingRoot.Close()
		_ = cacheRoot.Close()
		_ = baseRoot.Close()
	}
	return roots, nil
}

// CleanupPendingCacheLocations consumes pending records at startup. Records
// whose base is the active cache are skipped. Old custom volumes must still
// carry the same marker, and mount-write staging is retained until its durable
// journal has been recovered and its staged files removed. All failures are
// best-effort; the application may continue without deleting an unsafe root.
func CleanupPendingCacheLocations() error {
	return cleanupPendingCacheLocations(true)
}

// CleanupPendingCacheLocationsAfterLogout consumes pending records after full
// logout has removed the persistent mount-write journal. It can therefore
// remove previous staging roots without preserving files that no longer have a
// recovery record.
func CleanupPendingCacheLocationsAfterLogout() error {
	return cleanupPendingCacheLocations(false)
}

func cleanupPendingCacheLocations(preserveMountStaging bool) error {
	pendingCacheCleanupMu.Lock()
	defer pendingCacheCleanupMu.Unlock()

	configDir, err := Dir()
	if err != nil {
		return fmt.Errorf("datadir: resolve cache cleanup journal directory: %w", err)
	}
	path := filepath.Join(configDir, pendingCacheCleanupFileName)
	records, err := readPendingCacheCleanup(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if errors.Is(err, errInvalidPendingCacheCleanup) {
		if quarantineErr := quarantineInvalidPendingCacheCleanup(path, err); quarantineErr != nil {
			slog.Warn("datadir: could not quarantine invalid cache cleanup journal; continuing startup", "path", path, "error", quarantineErr)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return removePendingCacheCleanupFile(path)
	}
	active, err := CurrentCacheCleanupTarget()
	if err != nil {
		return err
	}

	remaining := make([]pendingCacheCleanupRecord, 0, len(records))
	var cleanupErrors []error
	unavailableVolumeLogged := false
	for _, record := range records {
		target, targetErr := normalizeCacheCleanupTarget(CacheCleanupTarget{
			Base: record.Base, Directory: record.Directory, Marker: record.Marker, MarkerRequired: record.Marker != "",
		})
		if targetErr != nil {
			cleanupErrors = append(cleanupErrors, targetErr)
			continue
		}
		if sameCacheCleanupDirectory(target.Base, target.Directory, active.Base, active.Directory) {
			continue
		}
		targetDirectory := filepath.Join(target.Base, target.Directory)
		activeDirectory := filepath.Join(active.Base, active.Directory)
		if PathsOverlap(targetDirectory, activeDirectory) {
			// A previous cache record must never recursively remove a parent or
			// child of the cache currently in use. Retain it so a later cache
			// switch can make the old tree safely collectible.
			slog.Warn("datadir: defer previous cache cleanup because it overlaps the active cache", "previous", targetDirectory, "active", activeDirectory)
			remaining = append(remaining, record)
			continue
		}
		cleanupErr := removePendingCacheTree(target, preserveMountStaging)
		if cleanupErr == nil {
			continue
		}
		if preserveMountStaging && errors.Is(cleanupErr, errPendingMountStaging) {
			// Mount-write recovery needs this journal record to rediscover the
			// old staging root. This is an ordering dependency, not a failed
			// cleanup attempt, so keep the record until recovery consumes it.
			cleanupErrors = append(cleanupErrors, fmt.Errorf("datadir: defer previous cache cleanup for %s until mount-write recovery: %w", target.Base, cleanupErr))
			remaining = append(remaining, record)
			continue
		}
		if errors.Is(cleanupErr, errUnavailableCacheCleanupBase) {
			// A removable cache volume may be absent for many process starts.
			// Preserve its recovery record until the same volume is mounted
			// again; an offline path is not a cleanup failure worth retrying.
			if !unavailableVolumeLogged {
				slog.Warn("datadir: previous cache volume unavailable; retaining cleanup record", "base", target.Base)
				unavailableVolumeLogged = true
			}
			remaining = append(remaining, record)
			continue
		}
		record.Attempts++
		cleanupErrors = append(cleanupErrors, fmt.Errorf("datadir: defer previous cache cleanup for %s (attempt %d/%d): %w",
			target.Base, record.Attempts, pendingCacheCleanupMaxTries, cleanupErr))
		if record.Attempts >= pendingCacheCleanupMaxTries {
			slog.Error("datadir: abandoning previous cache cleanup after retry limit", "base", target.Base, "attempts", record.Attempts, "error", cleanupErr)
			continue
		}
		remaining = append(remaining, record)
	}
	if len(remaining) == 0 {
		if err := removePendingCacheCleanupFile(path); err != nil {
			cleanupErrors = append(cleanupErrors, err)
		}
	} else if err := writePendingCacheCleanup(configDir, remaining); err != nil {
		cleanupErrors = append(cleanupErrors, err)
	}
	return errors.Join(cleanupErrors...)
}

func normalizeCacheCleanupTarget(target CacheCleanupTarget) (CacheCleanupTarget, error) {
	if strings.TrimSpace(target.Base) == "" {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: cache cleanup base is empty")
	}
	if !validCacheCleanupDirectory(target.Directory) {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: cache cleanup directory %q is not a TDrive cache child", target.Directory)
	}
	if !filepath.IsAbs(target.Base) {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: cache cleanup base must be absolute")
	}
	if target.MarkerRequired && target.Marker == "" {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: custom cache cleanup target has no volume marker")
	}
	if !target.MarkerRequired && target.Marker != "" {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: OS-default cache cleanup target must not have a volume marker")
	}
	base, err := filepath.Abs(target.Base)
	if err != nil {
		return CacheCleanupTarget{}, fmt.Errorf("datadir: resolve cache cleanup base: %w", err)
	}
	target.Base = filepath.Clean(base)
	return target, nil
}

func readPendingCacheCleanup(path string) ([]pendingCacheCleanupRecord, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, fmt.Errorf("datadir: inspect pending cache cleanup journal: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > pendingCacheCleanupMaxBytes {
		return nil, fmt.Errorf("%w: journal is not a bounded regular file", errInvalidPendingCacheCleanup)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("datadir: open pending cache cleanup journal: %w", err)
	}
	openedInfo, statErr := file.Stat()
	if statErr != nil || !openedInfo.Mode().IsRegular() || !os.SameFile(info, openedInfo) {
		_ = file.Close()
		if statErr != nil {
			return nil, fmt.Errorf("datadir: inspect opened cache cleanup journal: %w", statErr)
		}
		return nil, fmt.Errorf("datadir: pending cache cleanup journal changed while opening")
	}
	payload, readErr := io.ReadAll(io.LimitReader(file, pendingCacheCleanupMaxBytes+1))
	closeErr := file.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return nil, fmt.Errorf("datadir: read pending cache cleanup journal: %w", err)
	}
	currentInfo, err := os.Lstat(path)
	if err != nil || !currentInfo.Mode().IsRegular() || !os.SameFile(openedInfo, currentInfo) {
		if err != nil {
			return nil, fmt.Errorf("datadir: recheck pending cache cleanup journal: %w", err)
		}
		return nil, fmt.Errorf("datadir: pending cache cleanup journal changed while reading")
	}
	if len(payload) > pendingCacheCleanupMaxBytes {
		return nil, fmt.Errorf("%w: journal exceeds %d bytes", errInvalidPendingCacheCleanup, pendingCacheCleanupMaxBytes)
	}
	var records []pendingCacheCleanupRecord
	if err := json.Unmarshal(payload, &records); err != nil {
		return nil, fmt.Errorf("%w: parse journal: %v", errInvalidPendingCacheCleanup, err)
	}
	if records == nil {
		return nil, fmt.Errorf("%w: journal must contain a JSON array", errInvalidPendingCacheCleanup)
	}
	for i := range records {
		target, err := normalizeCacheCleanupTarget(CacheCleanupTarget{
			Base: records[i].Base, Directory: records[i].Directory, Marker: records[i].Marker, MarkerRequired: records[i].Marker != "",
		})
		if err != nil {
			return nil, fmt.Errorf("%w: invalid record %d: %v", errInvalidPendingCacheCleanup, i, err)
		}
		if records[i].Timestamp.IsZero() || records[i].Attempts < 0 || records[i].Attempts >= pendingCacheCleanupMaxTries {
			return nil, fmt.Errorf("%w: record %d has invalid retry metadata", errInvalidPendingCacheCleanup, i)
		}
		records[i].Base = target.Base
		records[i].Directory = target.Directory
	}
	return records, nil
}

func writePendingCacheCleanup(configDir string, records []pendingCacheCleanupRecord) error {
	path := filepath.Join(configDir, pendingCacheCleanupFileName)
	payload, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return fmt.Errorf("datadir: encode pending cache cleanup journal: %w", err)
	}
	if len(payload) > pendingCacheCleanupMaxBytes {
		return fmt.Errorf("datadir: pending cache cleanup journal exceeds %d bytes", pendingCacheCleanupMaxBytes)
	}
	temp, err := os.CreateTemp(configDir, ".pending-cache-cleanup-*.tmp")
	if err != nil {
		return fmt.Errorf("datadir: create pending cache cleanup journal: %w", err)
	}
	tempPath := temp.Name()
	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(tempPath)
	}
	if err := temp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("datadir: secure pending cache cleanup journal: %w", err)
	}
	if _, err := temp.Write(payload); err != nil {
		cleanup()
		return fmt.Errorf("datadir: write pending cache cleanup journal: %w", err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("datadir: sync pending cache cleanup journal: %w", err)
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("datadir: close pending cache cleanup journal: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("datadir: publish pending cache cleanup journal: %w", err)
	}
	return nil
}

func quarantineInvalidPendingCacheCleanup(path string, cause error) error {
	directory := filepath.Dir(path)
	baseName := filepath.Base(path)
	prefix := baseName + ".bad-"
	entries, err := os.ReadDir(directory)
	if err != nil {
		return fmt.Errorf("datadir: list prior cache cleanup quarantines: %w", err)
	}
	// Keep only the latest quarantined copy. os.Remove unlinks a symlink rather
	// than following it and refuses to recursively remove a non-empty folder.
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		if err := os.Remove(filepath.Join(directory, entry.Name())); err != nil {
			return fmt.Errorf("datadir: remove previous cache cleanup quarantine %q: %w", entry.Name(), err)
		}
	}
	quarantine := path + ".bad-" + time.Now().UTC().Format("20060102T150405.000000000Z")
	if err := os.Rename(path, quarantine); err != nil {
		return fmt.Errorf("datadir: quarantine invalid cache cleanup journal: %w", err)
	}
	slog.Warn("datadir: quarantined invalid cache cleanup journal", "path", path, "quarantine", quarantine, "error", cause)
	return nil
}

func removePendingCacheCleanupFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("datadir: remove pending cache cleanup journal: %w", err)
	}
	return nil
}

func removePendingCacheTree(target CacheCleanupTarget, preserveMountStaging bool) error {
	target, err := normalizeCacheCleanupTarget(target)
	if err != nil {
		return err
	}
	dataDir, err := dataDirectoryPath()
	if err != nil {
		return fmt.Errorf("resolve persistent data directory before cleanup: %w", err)
	}
	cacheDir := filepath.Join(target.Base, target.Directory)
	if cacheLocationPathsOverlap(cacheDir, dataDir) {
		return fmt.Errorf("refusing to remove a cache path that overlaps persistent application data")
	}
	root, err := os.OpenRoot(target.Base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: open previous cache base: %w", errUnavailableCacheCleanupBase, err)
		}
		return fmt.Errorf("open previous cache base: %w", err)
	}
	defer root.Close()
	rootInfo, err := root.Stat(".")
	if err != nil {
		return fmt.Errorf("inspect previous cache base: %w", err)
	}
	baseInfo, err := os.Lstat(target.Base)
	if err != nil || !baseInfo.IsDir() || !os.SameFile(rootInfo, baseInfo) {
		if err == nil {
			err = fmt.Errorf("previous cache base changed")
		}
		return fmt.Errorf("previous cache base changed: %w", err)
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
	if preserveMountStaging {
		cacheRootInfo, err := root.Lstat(target.Directory)
		if err == nil {
			if !cacheRootInfo.IsDir() {
				return fmt.Errorf("previous TDrive cache root is not a real directory")
			}
			cacheRootPath := filepath.Join(target.Base, target.Directory)
			cacheRoot, err := os.OpenRoot(cacheRootPath)
			if err != nil {
				return fmt.Errorf("open previous TDrive cache root: %w", err)
			}
			openedInfo, statErr := cacheRoot.Stat(".")
			if statErr != nil || !os.SameFile(cacheRootInfo, openedInfo) {
				_ = cacheRoot.Close()
				if statErr == nil {
					statErr = fmt.Errorf("previous TDrive cache root changed")
				}
				return fmt.Errorf("previous TDrive cache root changed: %w", statErr)
			}
			pending, pendingErr := hasPendingMountStaging(cacheRoot)
			closeErr := cacheRoot.Close()
			if pendingErr != nil {
				return pendingErr
			}
			if closeErr != nil {
				return fmt.Errorf("close previous TDrive cache root: %w", closeErr)
			}
			if pending {
				return errPendingMountStaging
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect previous TDrive cache root: %w", err)
		}
	}
	return removeCacheDirOnRoot(root, target.Base, target.Directory, validate)
}

// hasPendingMountStaging returns true while any old drive staging directory
// still contains an entry. The persistent mount-write journal stores absolute
// staging paths; deleting their parent before recovery would orphan them.
func hasPendingMountStaging(cacheRoot *os.Root) (bool, error) {
	stagingInfo, err := cacheRoot.Lstat("mount-staging")
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("inspect previous mount staging: %w", err)
	}
	if !stagingInfo.IsDir() {
		return false, fmt.Errorf("previous mount staging is not a real directory")
	}
	stagingDir, err := cacheRoot.Open("mount-staging")
	if err != nil {
		return false, fmt.Errorf("open previous mount staging: %w", err)
	}
	defer stagingDir.Close()
	openedInfo, err := stagingDir.Stat()
	if err != nil || !os.SameFile(stagingInfo, openedInfo) {
		if err == nil {
			err = fmt.Errorf("previous mount staging changed")
		}
		return false, fmt.Errorf("previous mount staging changed: %w", err)
	}
	drives, err := stagingDir.ReadDir(-1)
	if err != nil {
		return false, fmt.Errorf("read previous mount staging: %w", err)
	}
	for _, drive := range drives {
		if !drive.IsDir() {
			return true, nil
		}
		driveName := filepath.Join("mount-staging", drive.Name())
		driveDir, err := cacheRoot.Open(driveName)
		if err != nil {
			return false, fmt.Errorf("open previous drive staging: %w", err)
		}
		driveInfo, statErr := drive.Info()
		openedDriveInfo, openStatErr := driveDir.Stat()
		if statErr != nil || openStatErr != nil || !os.SameFile(driveInfo, openedDriveInfo) {
			_ = driveDir.Close()
			if statErr != nil {
				err = statErr
			} else if openStatErr != nil {
				err = openStatErr
			} else {
				err = fmt.Errorf("previous drive staging changed")
			}
			return false, fmt.Errorf("previous drive staging changed: %w", err)
		}
		entries, readErr := driveDir.ReadDir(-1)
		_ = driveDir.Close()
		if readErr != nil {
			return false, fmt.Errorf("read previous drive staging: %w", readErr)
		}
		if len(entries) != 0 {
			return true, nil
		}
	}
	return false, nil
}

func validCacheCleanupDirectory(name string) bool {
	if name == appDir {
		return true
	}
	const profilePrefix = appDir + "-profile-"
	if !strings.HasPrefix(name, profilePrefix) {
		return false
	}
	suffix := strings.TrimPrefix(name, profilePrefix)
	if len(suffix) != 32 {
		return false
	}
	for _, char := range suffix {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f')) {
			return false
		}
	}
	return true
}

func sameCacheCleanupDirectory(leftBase, leftDirectory, rightBase, rightDirectory string) bool {
	return sameCacheCleanupPath(filepath.Join(leftBase, leftDirectory), filepath.Join(rightBase, rightDirectory))
}

func sameCacheCleanupPath(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

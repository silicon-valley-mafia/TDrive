package datadir

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)
// clearOverride resets the package-global override around a test so cases do
// not leak into each other.
func clearOverride(t *testing.T) {
	t.Helper()
	Set("")
	SetCache("")
	t.Cleanup(func() {
		Set("")
		SetCache("")
	})
}


func saveCacheLocationPreferenceForTest(t *testing.T, base, marker string) {
	t.Helper()
	configDir, err := Dir()
	if err != nil {
		t.Fatalf("resolve config directory: %v", err)
	}
	payload, err := json.Marshal(cacheLocationPreference{Base: base, Marker: marker})
	if err != nil {
		t.Fatalf("encode cache location preference: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, CacheLocationConfigName), payload, 0o600); err != nil {
		t.Fatalf("write cache location preference: %v", err)
	}
}

func TestCleanupPendingCacheLocationsQuarantinesInvalidJournalAndContinues(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload []byte
	}{
		{name: "malformed JSON", payload: []byte("{")},
		{name: "invalid record", payload: []byte(`[{"base":"/tmp/old-cache","timestamp":"2026-12-08T09:00:00Z","attempts":0}]`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearOverride(t)
			Set(t.TempDir())
			journalPath := filepath.Join(mustDataDir(t), pendingCacheCleanupFileName)
			if err := os.WriteFile(journalPath, tc.payload, 0o600); err != nil {
				t.Fatal(err)
			}
			oldQuarantine := journalPath + ".bad-previous"
			if err := os.WriteFile(oldQuarantine, []byte("older quarantine"), 0o600); err != nil {
				t.Fatal(err)
			}

			if err := CleanupPendingCacheLocations(); err != nil {
				t.Fatalf("startup cleanup should continue after quarantining invalid journal: %v", err)
			}
			if _, err := os.Lstat(journalPath); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("invalid journal remained at active path: %v", err)
			}
			quarantines, err := filepath.Glob(journalPath + ".bad-*")
			if err != nil || len(quarantines) != 1 {
				t.Fatalf("quarantine files = %v, err=%v; want exactly one", quarantines, err)
			}
			got, err := os.ReadFile(quarantines[0])
			if err != nil || !bytes.Equal(got, tc.payload) {
				t.Fatalf("quarantined journal = %q, err=%v; want original bytes %q", got, err, tc.payload)
			}
		})
	}
}

func TestScheduleCacheCleanupRejectsRelativeBase(t *testing.T) {
	clearOverride(t)
	Set(t.TempDir())
	if err := ScheduleCacheCleanup(CacheCleanupTarget{Base: filepath.Join("relative", "cache"), Directory: appDir}); err == nil {
		t.Fatal("expected relative cache cleanup base to be rejected")
	}
	if _, err := os.Lstat(filepath.Join(mustDataDir(t), pendingCacheCleanupFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("relative cleanup request wrote a journal: %v", err)
	}
}

func TestPendingCacheStagingRootsRejectsPersistentDataOverlap(t *testing.T) {
	clearOverride(t)
	dataDir := t.TempDir()
	Set(dataDir)
	SetCache(t.TempDir())

	const driveID int64 = 42
	stagingRoot := filepath.Join(dataDir, appDir, "mount-staging", "42")
	if err := os.MkdirAll(stagingRoot, 0o700); err != nil {
		t.Fatalf("create overlapping staging root: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stagingRoot, "pending.stage"), []byte("must stay private data"), 0o600); err != nil {
		t.Fatalf("create staged file: %v", err)
	}
	if err := ScheduleCacheCleanup(CacheCleanupTarget{Base: dataDir, Directory: appDir}); err != nil {
		t.Fatalf("schedule overlapping cleanup target: %v", err)
	}

	roots, err := PendingCacheStagingRoots(driveID)
	if err != nil {
		t.Fatalf("resolve previous cache staging roots: %v", err)
	}
	for _, root := range roots {
		if filepath.Clean(root) == filepath.Clean(stagingRoot) {
			t.Fatalf("pending staging roots included persistent application data path %q", root)
		}
	}
}

func TestPendingCacheStagingRootsSkipsActiveCacheLocation(t *testing.T) {
	clearOverride(t)
	Set(t.TempDir())
	cacheBase := t.TempDir()
	SetCache(cacheBase)

	cacheDirectory, err := CacheDir()
	if err != nil {
		t.Fatalf("resolve active cache directory: %v", err)
	}
	activeStagingRoot := filepath.Join(cacheDirectory, "mount-staging", "42")
	if err := os.MkdirAll(activeStagingRoot, 0o700); err != nil {
		t.Fatalf("create active staging root: %v", err)
	}
	if err := os.WriteFile(filepath.Join(activeStagingRoot, "active.stage"), []byte("active write"), 0o600); err != nil {
		t.Fatalf("create active stage: %v", err)
	}
	if err := ScheduleCacheCleanup(CacheCleanupTarget{Base: cacheBase, Directory: appDir}); err != nil {
		t.Fatalf("schedule active cache cleanup: %v", err)
	}

	roots, err := PendingCacheStagingRoots(42)
	if err != nil {
		t.Fatalf("resolve previous cache staging roots: %v", err)
	}
	if len(roots) != 0 {
		t.Fatalf("pending staging roots = %#v, want none for the active cache location", roots)
	}
	if _, err := PendingCacheStagingRoots(0); err == nil {
		t.Fatal("expected zero drive ID to be rejected")
	}
}

func TestCurrentCacheCleanupTargetUsesResolvedDefaultCacheBase(t *testing.T) {
	clearOverride(t)
	profile := t.TempDir()
	dataRoot := filepath.Join(profile, "data")
	cacheRoot := filepath.Join(profile, "local-cache")
	for _, dir := range []string{dataRoot, cacheRoot} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", profile)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(profile, "config"))
	t.Setenv("XDG_CACHE_HOME", cacheRoot)
	t.Setenv("APPDATA", filepath.Join(profile, "roaming-profile"))
	t.Setenv("LOCALAPPDATA", cacheRoot)
	Set(dataRoot)
	SetCache("")

	resolvedDirectory, err := cacheDirectoryPath("")
	if err != nil {
		t.Fatalf("resolve default cache directory: %v", err)
	}
	got, err := CurrentCacheCleanupTarget()
	if err != nil {
		t.Fatalf("resolve current default cache cleanup target: %v", err)
	}
	if want := filepath.Dir(resolvedDirectory); got.Base != want {
		t.Fatalf("cleanup base = %q, want parent of resolved default cache directory %q", got.Base, resolvedDirectory)
	}
	if want := filepath.Base(resolvedDirectory); got.Directory != want {
		t.Fatalf("cleanup directory = %q, want exact resolved default cache leaf %q", got.Directory, want)
	}
	if got.Marker != "" || got.MarkerRequired {
		t.Fatalf("default cleanup target unexpectedly requires volume marker: %+v", got)
	}
}


func TestCleanupPendingCacheLocationsRemovesOnlyNonstandardWindowsProfileCache(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows profile-specific default cache paths are Windows-only")
	}
	clearOverride(t)
	profile := t.TempDir()
	roaming := filepath.Join(profile, "Roaming-Profile")
	local := filepath.Join(profile, "Local-Profile")
	for _, dir := range []string{roaming, local} {
		if err := os.MkdirAll(dir, 0o700); err != nil { t.Fatal(err) }
	}
	t.Setenv("APPDATA", roaming)
	t.Setenv("LOCALAPPDATA", local)
	target, err := CurrentCacheCleanupTarget()
	if err != nil { t.Fatalf("resolve previous default cache target: %v", err) }
	if target.Directory == appDir { t.Fatalf("fixture resolved conventional cache leaf %q", target.Directory) }
	previousProfileCache := filepath.Join(target.Base, target.Directory)
	otherProfileCache := filepath.Join(target.Base, appDir)
	if err := os.MkdirAll(previousProfileCache, 0o700); err != nil { t.Fatal(err) }
	if err := os.MkdirAll(otherProfileCache, 0o700); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(previousProfileCache, "old.bin"), []byte("old profile"), 0o600); err != nil { t.Fatal(err) }
	otherProfileFile := filepath.Join(otherProfileCache, "keep.bin")
	if err := os.WriteFile(otherProfileFile, []byte("other profile"), 0o600); err != nil { t.Fatal(err) }
	if err := ScheduleCacheCleanup(target); err != nil { t.Fatalf("schedule previous profile cache cleanup: %v", err) }
	active := t.TempDir()
	SetCustomCache(active, "active-volume-token")
	if err := CleanupPendingCacheLocations(); err != nil { t.Fatalf("cleanup previous profile cache: %v", err) }
	if _, err := os.Lstat(previousProfileCache); !errors.Is(err, os.ErrNotExist) { t.Fatalf("previous profile cache remains: %v", err) }
	if got, err := os.ReadFile(otherProfileFile); err != nil || string(got) != "other profile" {
		t.Fatalf("another profile's TDrive cache was modified: contents=%q err=%v", got, err)
	}
}

func TestCleanupPendingCacheLocationsRemovesPreviousCustomRoot(t *testing.T) {
	clearOverride(t)
	Set(t.TempDir())

	previous := t.TempDir()
	active := t.TempDir()
	writeCacheCleanupMarkerForTest(t, previous, "previous-volume-token")
	writeCacheCleanupMarkerForTest(t, active, "active-volume-token")
	previousCache := filepath.Join(previous, appDir)
	if err := os.MkdirAll(filepath.Join(previousCache, "thumbnails"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(previousCache, "thumbnails", "old.bin"), []byte("old cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	activeCache := filepath.Join(active, appDir)
	if err := os.MkdirAll(activeCache, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(activeCache, "keep.bin"), []byte("active cache"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := ScheduleCacheCleanup(CacheCleanupTarget{
		Base: previous, Directory: appDir, Marker: "previous-volume-token", MarkerRequired: true,
	}); err != nil {
		t.Fatalf("schedule previous cache cleanup: %v", err)
	}
	SetCustomCache(active, "active-volume-token")
	if err := CleanupPendingCacheLocations(); err != nil {
		t.Fatalf("cleanup previous cache location: %v", err)
	}
	if _, err := os.Lstat(previousCache); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("previous cache tree remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(activeCache, "keep.bin")); err != nil {
		t.Fatalf("active cache was modified: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(mustDataDir(t), pendingCacheCleanupFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("completed cleanup journal remains: %v", err)
	}
}

func TestCleanupPendingCacheLocationsRetainsMarkerMismatchAndRetries(t *testing.T) {
	clearOverride(t)
	Set(t.TempDir())

	previous := t.TempDir()
	active := t.TempDir()
	writeCacheCleanupMarkerForTest(t, previous, "previous-volume-token")
	writeCacheCleanupMarkerForTest(t, active, "active-volume-token")
	previousCache := filepath.Join(previous, appDir)
	if err := os.MkdirAll(previousCache, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(previousCache, "old.bin"), []byte("old cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ScheduleCacheCleanup(CacheCleanupTarget{
		Base: previous, Directory: appDir, Marker: "previous-volume-token", MarkerRequired: true,
	}); err != nil {
		t.Fatalf("schedule previous cache cleanup: %v", err)
	}
	SetCustomCache(active, "active-volume-token")

	writeCacheCleanupMarkerForTest(t, previous, "replacement-volume-token")
	if err := CleanupPendingCacheLocations(); err == nil {
		t.Fatal("expected cleanup to defer while the old volume marker does not match")
	}
	if _, err := os.Stat(filepath.Join(previousCache, "old.bin")); err != nil {
		t.Fatalf("cache data on a replacement volume was removed: %v", err)
	}
	journal, err := readPendingCacheCleanup(filepath.Join(mustDataDir(t), pendingCacheCleanupFileName))
	if err != nil || len(journal) != 1 || journal[0].Attempts != 1 {
		t.Fatalf("pending record after marker mismatch = %#v, err=%v; want one record with one attempt", journal, err)
	}

	writeCacheCleanupMarkerForTest(t, previous, "previous-volume-token")
	if err := CleanupPendingCacheLocations(); err != nil {
		t.Fatalf("cleanup after the original volume returns: %v", err)
	}
	if _, err := os.Lstat(previousCache); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("previous cache tree remains after remount: %v", err)
	}
}

func TestCleanupPendingCacheLocationsSkipsSameBase(t *testing.T) {
	clearOverride(t)
	Set(t.TempDir())

	active := t.TempDir()
	writeCacheCleanupMarkerForTest(t, active, "active-volume-token")
	activeCache := filepath.Join(active, appDir)
	if err := os.MkdirAll(activeCache, 0o700); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(activeCache, "keep.bin")
	if err := os.WriteFile(keep, []byte("active cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	SetCustomCache(active, "active-volume-token")
	if err := ScheduleCurrentCacheCleanup(); err != nil {
		t.Fatalf("schedule active cache cleanup: %v", err)
	}
	if err := CleanupPendingCacheLocations(); err != nil {
		t.Fatalf("consume same-base cleanup journal: %v", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("active cache was removed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(mustDataDir(t), pendingCacheCleanupFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("same-base record was not consumed: %v", err)
	}
}

func TestCleanupPendingCacheLocationsNeverFollowsSymlinkedTDriveChild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory symlinks may require elevated privileges on Windows")
	}
	clearOverride(t)
	Set(t.TempDir())

	previous := t.TempDir()
	active := t.TempDir()
	writeCacheCleanupMarkerForTest(t, previous, "previous-volume-token")
	writeCacheCleanupMarkerForTest(t, active, "active-volume-token")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "keep.bin"), []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(previous, appDir)); err != nil {
		t.Skipf("directory symlink unavailable: %v", err)
	}
	if err := ScheduleCacheCleanup(CacheCleanupTarget{
		Base: previous, Directory: appDir, Marker: "previous-volume-token", MarkerRequired: true,
	}); err != nil {
		t.Fatalf("schedule previous cache cleanup: %v", err)
	}
	SetCustomCache(active, "active-volume-token")
	if err := CleanupPendingCacheLocations(); err == nil {
		t.Fatal("expected symlinked cache child to be rejected")
	}
	if _, err := os.Stat(filepath.Join(outside, "keep.bin")); err != nil {
		t.Fatalf("symlink target was modified: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(mustDataDir(t), pendingCacheCleanupFileName)); err != nil {
		t.Fatalf("unsafe cleanup record was not retained: %v", err)
	}
}

func TestCleanupPendingCacheLocationsRetainsUnavailableVolume(t *testing.T) {
	clearOverride(t)
	Set(t.TempDir())

	previous := filepath.Join(t.TempDir(), "removed-volume")
	active := t.TempDir()
	if err := os.MkdirAll(previous, 0o700); err != nil {
		t.Fatal(err)
	}
	writeCacheCleanupMarkerForTest(t, previous, "previous-volume-token")
	writeCacheCleanupMarkerForTest(t, active, "active-volume-token")
	if err := os.MkdirAll(filepath.Join(previous, appDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := ScheduleCacheCleanup(CacheCleanupTarget{
		Base: previous, Directory: appDir, Marker: "previous-volume-token", MarkerRequired: true,
	}); err != nil {
		t.Fatalf("schedule previous cache cleanup: %v", err)
	}
	SetCustomCache(active, "active-volume-token")
	if err := os.RemoveAll(previous); err != nil {
		t.Fatal(err)
	}
	if err := CleanupPendingCacheLocations(); err == nil {
		t.Fatal("expected unavailable previous volume to defer cleanup")
	}
	journal, err := readPendingCacheCleanup(filepath.Join(mustDataDir(t), pendingCacheCleanupFileName))
	if err != nil || len(journal) != 1 || journal[0].Attempts != 1 {
		t.Fatalf("pending record after volume loss = %#v, err=%v", journal, err)
	}
}

func TestCleanupPendingCacheLocationsDefersWhileMountStagingHasPendingFiles(t *testing.T) {
	clearOverride(t)
	Set(t.TempDir())

	previous := t.TempDir()
	active := t.TempDir()
	writeCacheCleanupMarkerForTest(t, previous, "previous-volume-token")
	writeCacheCleanupMarkerForTest(t, active, "active-volume-token")
	staged := filepath.Join(previous, appDir, "mount-staging", "42", "pending.stage")
	if err := os.MkdirAll(filepath.Dir(staged), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, []byte("pending mount write"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ScheduleCacheCleanup(CacheCleanupTarget{
		Base: previous, Directory: appDir, Marker: "previous-volume-token", MarkerRequired: true,
	}); err != nil {
		t.Fatalf("schedule previous cache cleanup: %v", err)
	}
	SetCustomCache(active, "active-volume-token")
	if err := CleanupPendingCacheLocations(); err == nil {
		t.Fatal("expected pending mount staging to defer cache cleanup")
	}
	if _, err := os.Stat(staged); err != nil {
		t.Fatalf("pending mount staging was removed: %v", err)
	}
	if err := os.Remove(staged); err != nil {
		t.Fatal(err)
	}
	if err := CleanupPendingCacheLocations(); err != nil {
		t.Fatalf("cleanup after mount staging was drained: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(previous, appDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("previous cache remains after staging drained: %v", err)
	}
}


func TestScheduleCacheCleanupPreservesConcurrentAppends(t *testing.T) {
	clearOverride(t)
	Set(t.TempDir())
	const writers = 8
	targets := make([]CacheCleanupTarget, writers)
	for i := range targets {
		targets[i] = CacheCleanupTarget{Base: t.TempDir(), Directory: appDir}
	}

	var wait sync.WaitGroup
	failures := make(chan error, writers)
	for _, target := range targets {
		wait.Add(1)
		go func(target CacheCleanupTarget) {
			defer wait.Done()
			failures <- ScheduleCacheCleanup(target)
		}(target)
	}
	wait.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Errorf("schedule concurrent cache cleanup: %v", err)
		}
	}

	records, err := readPendingCacheCleanup(filepath.Join(mustDataDir(t), pendingCacheCleanupFileName))
	if err != nil {
		t.Fatalf("read concurrent cleanup journal: %v", err)
	}
	if len(records) != writers {
		t.Fatalf("pending records = %d, want all %d concurrent appends", len(records), writers)
	}
	seen := make(map[string]bool, writers)
	for _, record := range records {
		seen[record.Base] = true
	}
	for _, target := range targets {
		if !seen[target.Base] {
			t.Errorf("concurrent append for cache base %q was lost", target.Base)
		}
	}
}

func TestScheduleCacheCleanupDoesNotDuplicateSameBaseAndMarker(t *testing.T) {
	clearOverride(t)
	Set(t.TempDir())
	previous := t.TempDir()
	target := CacheCleanupTarget{Base: previous, Directory: appDir, Marker: "volume-token", MarkerRequired: true}
	if err := ScheduleCacheCleanup(target); err != nil {
		t.Fatalf("schedule first cleanup: %v", err)
	}
	journalPath := filepath.Join(mustDataDir(t), pendingCacheCleanupFileName)
	first, err := readPendingCacheCleanup(journalPath)
	if err != nil || len(first) != 1 {
		t.Fatalf("first pending journal = %#v, err=%v", first, err)
	}
	if err := ScheduleCacheCleanup(target); err != nil {
		t.Fatalf("schedule duplicate cleanup: %v", err)
	}
	second, err := readPendingCacheCleanup(journalPath)
	if err != nil || len(second) != 1 {
		t.Fatalf("duplicate cleanup journal = %#v, err=%v; want one record", second, err)
	}
	if second[0].Timestamp != first[0].Timestamp || second[0].Attempts != first[0].Attempts {
		t.Fatalf("duplicate scheduling reset retry metadata: first=%+v second=%+v", first[0], second[0])
	}
}

func TestScheduleCacheCleanupAppendsRecordsAndDropsAfterFiveFailures(t *testing.T) {
	clearOverride(t)
	dataDirectory := t.TempDir()
	Set(dataDirectory)
	active := t.TempDir()
	SetCache(active)
	previousA := t.TempDir()
	previousB := t.TempDir()
	if err := ScheduleCacheCleanup(CacheCleanupTarget{Base: previousA, Directory: appDir}); err != nil {
		t.Fatalf("schedule first cleanup: %v", err)
	}
	if err := ScheduleCacheCleanup(CacheCleanupTarget{Base: previousB, Directory: appDir}); err != nil {
		t.Fatalf("append second cleanup: %v", err)
	}
	if err := os.RemoveAll(previousA); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(previousB); err != nil {
		t.Fatal(err)
	}
	journalPath := filepath.Join(mustDataDir(t), pendingCacheCleanupFileName)
	journal, err := readPendingCacheCleanup(journalPath)
	if err != nil || len(journal) != 2 || journal[0].Timestamp.IsZero() || journal[1].Timestamp.IsZero() {
		t.Fatalf("pending records = %#v, err=%v; want two timestamped records", journal, err)
	}

	SetCustomCache(active, "active-volume-token")
	for attempt := 1; attempt <= pendingCacheCleanupMaxTries; attempt++ {
		if err := CleanupPendingCacheLocations(); err == nil {
			t.Fatalf("cleanup attempt %d = nil, want unavailable-root retry error", attempt)
		}
	}
	if _, err := readPendingCacheCleanup(journalPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("journal read after retry limit = %v, want os.ErrNotExist", err)
	}
}

func mustDataDir(t *testing.T) string {
	t.Helper()
	dir, err := Dir()
	if err != nil {
		t.Fatalf("resolve data directory: %v", err)
	}
	return dir
}

func writeCacheCleanupMarkerForTest(t *testing.T, base, marker string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(base, CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultCacheDirRejectsMissingChildBelowSymlinkIntoPersistentData(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating directory symlinks may require elevated privileges on Windows")
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("environment-controlled cache roots are tested on Linux and macOS")
	}
	clearOverride(t)
	dataBase := t.TempDir()
	Set(dataBase)
	dataDir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}

	var cacheRoot string
	if runtime.GOOS == "darwin" {
		// macOS ignores XDG_CACHE_HOME. Its UserCacheDir is
		// $HOME/Library/Caches, so make that platform-defined root a symlink
		// into TDrive's persistent data directory.
		home := t.TempDir()
		t.Setenv("HOME", home)
		library := filepath.Join(home, "Library")
		if err := os.Mkdir(library, 0o700); err != nil {
			t.Fatal(err)
		}
		cacheParent := filepath.Join(library, "Caches")
		if err := os.Symlink(dataDir, cacheParent); err != nil {
			t.Skipf("create macOS cache-root symlink: %v", err)
		}
		cacheRoot = filepath.Join(cacheParent, appDir)
	} else {
		cacheParent := filepath.Join(t.TempDir(), "cache-alias")
		if err := os.Symlink(dataDir, cacheParent); err != nil {
			t.Skipf("create cache parent symlink: %v", err)
		}
		t.Setenv("XDG_CACHE_HOME", filepath.Join(cacheParent, "not-created-yet"))
		cacheRoot = filepath.Join(cacheParent, "not-created-yet", appDir)
	}
	if _, err := os.Lstat(cacheRoot); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("test setup unexpectedly created the cache path: %v", err)
	}
	if _, err := CacheDir(); err == nil || !strings.Contains(err.Error(), "persistent application data") {
		t.Fatalf("CacheDir error = %v, want symlink overlap error (dataDir=%q)", err, dataDir)
	}
	if _, err := os.Lstat(cacheRoot); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("overlapping cache path was created through a symlink: %v", err)
	}
}

func TestDefaultCacheDirRejectsMissingChildBelowWindowsJunctionIntoPersistentData(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows directory junctions are specific to Windows")
	}
	clearOverride(t)
	Set(t.TempDir())
	dataDir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}

	// Directory junctions can be created without enabling Windows' symbolic
	// link privilege. They are common in redirected profiles and can make two
	// different-looking LOCALAPPDATA/APPDATA paths name the same storage.
	junction := filepath.Join(t.TempDir(), "cache-junction")
	createWindowsDirectoryJunction(t, junction, dataDir)

	t.Setenv("LOCALAPPDATA", filepath.Join(junction, "not-created-yet"))
	cacheRoot := filepath.Join(junction, "not-created-yet", appDir)
	if _, err := os.Lstat(cacheRoot); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("test setup unexpectedly created the cache path: %v", err)
	}
	if _, err := CacheDir(); err == nil || !strings.Contains(err.Error(), "persistent application data") {
		t.Fatalf("CacheDir error = %v, want Windows junction overlap rejection (dataDir=%q)", err, dataDir)
	}
	if _, err := os.Lstat(cacheRoot); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("overlapping cache path was created through a Windows junction: %v", err)
	}
}

func createWindowsDirectoryJunction(t *testing.T, link, target string) {
	t.Helper()
	cmd := exec.Command("cmd.exe", "/c", "mklink", "/J", link, target)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Skipf("create Windows directory junction: %v: %s", err, output)
	}
	t.Cleanup(func() {
		if err := os.Remove(link); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Errorf("remove Windows junction %q: %v", link, err)
		}
	})
}

func TestLoadCustomCacheLocationRejectsWindowsJunctionBaseIntoPersistentData(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows directory junctions are specific to Windows")
	}
	clearOverride(t)
	Set(t.TempDir())
	dataDir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	marker := "selected-volume-token"
	if err := os.WriteFile(filepath.Join(dataDir, CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(t.TempDir(), "cache-junction")
	createWindowsDirectoryJunction(t, junction, dataDir)
	saveCacheLocationPreferenceForTest(t, junction, marker)

	if err := LoadCustomCacheLocation(); err == nil {
		t.Fatal("expected a selected cache base junction into persistent data to be rejected")
	}
	if !CustomCacheConfigured() {
		t.Fatal("unsafe junction preference did not leave cache access fail-closed")
	}
	if _, err := CacheDir(); err == nil {
		t.Fatal("cache directory resolved through a junction into persistent data")
	}
	if _, err := os.Lstat(filepath.Join(dataDir, appDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache directory was created below persistent data: %v", err)
	}
}

func TestLoadCustomCacheLocationRejectsWindowsCacheChildJunctionIntoPersistentData(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows directory junctions are specific to Windows")
	}
	clearOverride(t)
	Set(t.TempDir())
	dataDir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	marker := "selected-volume-token"
	if err := os.WriteFile(filepath.Join(base, CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	createWindowsDirectoryJunction(t, filepath.Join(base, appDir), dataDir)
	saveCacheLocationPreferenceForTest(t, base, marker)

	if err := LoadCustomCacheLocation(); err == nil {
		t.Fatal("expected a TDrive cache child junction into persistent data to be rejected")
	}
	if !CustomCacheConfigured() {
		t.Fatal("unsafe cache-child junction preference did not leave cache access fail-closed")
	}
	if _, err := CacheDir(); err == nil {
		t.Fatal("cache directory resolved through a child junction into persistent data")
	}
}

func TestDefaultCacheDirRejectsPersistentDataOverlap(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("environment-controlled default cache roots are tested on Windows and Linux")
	}
	for _, tc := range []struct {
		name          string
		dataBase      func(string) string
		cacheBase     func(string) string
	}{
		{
			name: "same root",
			dataBase: func(root string) string { return root },
			cacheBase: func(root string) string { return root },
		},
		{
			name: "cache nested under persistent data",
			dataBase: func(root string) string { return root },
			cacheBase: func(root string) string { return filepath.Join(root, appDir) },
		},
		{
			name: "persistent data nested under cache",
			dataBase: func(root string) string { return filepath.Join(root, appDir) },
			cacheBase: func(root string) string { return root },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearOverride(t)
			root := t.TempDir()
			dataBase, cacheBase := tc.dataBase(root), tc.cacheBase(root)
			if runtime.GOOS == "windows" {
				t.Setenv("APPDATA", dataBase)
				t.Setenv("LOCALAPPDATA", cacheBase)
			} else {
				t.Setenv("XDG_CONFIG_HOME", dataBase)
				t.Setenv("XDG_CACHE_HOME", cacheBase)
			}
			dataDir, err := Dir()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := CacheDir(); err == nil || !strings.Contains(err.Error(), "overlap") {
				t.Fatalf("CacheDir error = %v, want persistent-data overlap error", err)
			}
			cacheRoot := filepath.Join(cacheBase, appDir)
			if _, err := os.Lstat(cacheRoot); errors.Is(err, os.ErrNotExist) {
				// Same-root and nested cases may resolve to the already-created
				// persistent directory. The guard must never create a new cache tree.
				return
			} else if err != nil {
				t.Fatalf("inspect overlapping cache path %q: %v", cacheRoot, err)
			}
			if info, err := os.Stat(cacheRoot); err != nil || !info.IsDir() {
				t.Fatalf("overlapping path is not the persistent directory: info=%v err=%v dataDir=%q", info, err, dataDir)
			}
		})
	}
}

func TestDefaultCacheDirRejectsCaseInsensitiveWindowsOverlap(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows path casing is case-insensitive")
	}
	clearOverride(t)
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	// Different spelling, identical Windows directory. This catches a
	// launcher that supplies a differently-cased LOCALAPPDATA value.
	t.Setenv("LOCALAPPDATA", strings.ToUpper(root))

	if _, err := Dir(); err != nil {
		t.Fatalf("resolve Windows persistent data directory: %v", err)
	}
	if _, err := CacheDir(); err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Fatalf("CacheDir error = %v, want case-insensitive APPDATA/LOCALAPPDATA overlap rejection", err)
	}
}

func TestLoadCustomCacheLocationAppliesSavedBase(t *testing.T) {
	clearOverride(t)
	Set(t.TempDir())
	base := t.TempDir()
	marker := "selected-volume-token"
	if err := os.WriteFile(filepath.Join(base, CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	saveCacheLocationPreferenceForTest(t, base, marker)

	if err := LoadCustomCacheLocation(); err != nil {
		t.Fatalf("load saved cache location: %v", err)
	}
	canonical, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	if !CustomCacheConfigured() || CacheBase() != canonical {
		t.Fatalf("loaded cache override = (%q, %v), want (%q, true)", CacheBase(), CustomCacheConfigured(), canonical)
	}
	got, err := CacheDir()
	if err != nil {
		t.Fatalf("resolve selected cache directory: %v", err)
	}
	if want := filepath.Join(canonical, "TDrive"); got != want {
		t.Fatalf("cache directory = %q, want %q", got, want)
	}
}

func TestLoadCustomCacheLocationKeepsUnavailableOverrideFailClosed(t *testing.T) {
	clearOverride(t)
	Set(t.TempDir())
	base := filepath.Join(t.TempDir(), "offline-volume")
	saveCacheLocationPreferenceForTest(t, base, "selected-volume-token")

	if err := LoadCustomCacheLocation(); err == nil {
		t.Fatal("expected unavailable selected volume to be reported")
	}
	absolute, err := filepath.Abs(base)
	if err != nil {
		t.Fatal(err)
	}
	if !CustomCacheConfigured() || CacheBase() != absolute {
		t.Fatalf("unavailable cache override = (%q, %v), want (%q, true)", CacheBase(), CustomCacheConfigured(), absolute)
	}
	if _, err := CacheDir(); err == nil {
		t.Fatal("cache resolution silently fell back while selected volume was unavailable")
	}
}

func TestLoadCustomCacheLocationRejectsMarkerMismatchWithoutFallback(t *testing.T) {
	clearOverride(t)
	Set(t.TempDir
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

func TestPendingMountStagingKeepsCacheCleanupRecordUntilRecovery(t *testing.T) {
	clearOverride(t)
	Set(t.TempDir())

	active := t.TempDir()
	const activeMarker = "active-volume-token"
	writeCacheCleanupMarkerForTest(t, active, activeMarker)
	previous := t.TempDir()
	const previousMarker = "previous-volume-token"
	writeCacheCleanupMarkerForTest(t, previous, previousMarker)

	const driveID int64 = 42
	cacheDir := filepath.Join(previous, appDir)
	staged := filepath.Join(cacheDir, "mount-staging", "42", "pending.stage")
	if err := os.MkdirAll(filepath.Dir(staged), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, []byte("pending mount write"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ScheduleCacheCleanup(CacheCleanupTarget{
		Base: previous, Directory: appDir, Marker: previousMarker, MarkerRequired: true,
	}); err != nil {
		t.Fatalf("schedule previous cache cleanup: %v", err)
	}
	SetCustomCache(active, activeMarker)

	journalPath := filepath.Join(mustDataDir(t), pendingCacheCleanupFileName)
	for attempt := 1; attempt <= pendingCacheCleanupMaxTries+2; attempt++ {
		err := CleanupPendingCacheLocations()
		if !errors.Is(err, errPendingMountStaging) {
			t.Fatalf("cleanup attempt %d = %v, want pending mount staging", attempt, err)
		}
		records, readErr := readPendingCacheCleanup(journalPath)
		if readErr != nil || len(records) != 1 {
			t.Fatalf("cleanup journal after attempt %d = %#v, %v; want one retained record", attempt, records, readErr)
		}
		if records[0].Attempts != 0 {
			t.Fatalf("cleanup attempts = %d after mount recovery deferral, want 0", records[0].Attempts)
		}
		roots, rootsErr := PendingCacheStagingRoots(driveID)
		if rootsErr != nil || len(roots) != 1 || filepath.Clean(roots[0]) != filepath.Join(previous, appDir, "mount-staging", "42") {
			t.Fatalf("pending staging roots after attempt %d = %v, %v", attempt, roots, rootsErr)
		}
		if _, statErr := os.Stat(staged); statErr != nil {
			t.Fatalf("staged write disappeared before recovery: %v", statErr)
		}
	}

	if err := os.Remove(staged); err != nil {
		t.Fatalf("simulate recovered staging file removal: %v", err)
	}
	if err := os.Remove(filepath.Dir(staged)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Dir(filepath.Dir(staged))); err != nil {
		t.Fatal(err)
	}
	if err := CleanupPendingCacheLocations(); err != nil {
		t.Fatalf("cleanup after mount staging recovery: %v", err)
	}
	if _, err := os.Lstat(cacheDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("previous cache directory remains after recovery: %v", err)
	}
	if _, err := readPendingCacheCleanup(journalPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cleanup journal after recovery = %v, want os.ErrNotExist", err)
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
	Set(t.TempDir())
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, CacheVolumeMarkerName), []byte("actual-volume-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	saveCacheLocationPreferenceForTest(t, base, "different-volume-token")

	if err := LoadCustomCacheLocation(); err == nil {
		t.Fatal("expected a mismatched volume marker to be rejected")
	}
	if !CustomCacheConfigured() {
		t.Fatal("mismatched cache preference was cleared and could fall back to the OS cache")
	}
	if _, err := CacheDir(); err == nil {
		t.Fatal("mismatched cache preference resolved successfully")
	}
}

func TestLoadCustomCacheLocationRejectsPersistentDataOverlap(t *testing.T) {
	clearOverride(t)
	dataRoot := t.TempDir()
	Set(dataRoot)
	dataDir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	marker := "selected-volume-token"
	if err := os.WriteFile(filepath.Join(dataDir, CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	saveCacheLocationPreferenceForTest(t, dataDir, marker)

	if err := LoadCustomCacheLocation(); err == nil {
		t.Fatal("expected cache location overlapping persistent application data to be rejected")
	}
	if !CustomCacheConfigured() || CacheBase() != "" {
		t.Fatalf("unsafe cache preference was not left fail-closed: base=%q configured=%v", CacheBase(), CustomCacheConfigured())
	}
	if _, err := CacheDir(); !errors.Is(err, ErrCacheUnavailable) {
		t.Fatalf("CacheDir error = %v, want ErrCacheUnavailable", err)
	}
}

func TestLoadCustomCacheLocationRejectsCacheSymlinkIntoPersistentData(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating directory symlinks may require elevated privileges on Windows")
	}
	clearOverride(t)
	Set(t.TempDir())
	dataDir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	if err := os.Symlink(dataDir, filepath.Join(base, appDir)); err != nil {
		t.Skipf("creating directory symlink: %v", err)
	}
	marker := "selected-volume-token"
	if err := os.WriteFile(filepath.Join(base, CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	saveCacheLocationPreferenceForTest(t, base, marker)

	if err := LoadCustomCacheLocation(); err == nil {
		t.Fatal("expected cache directory symlink into persistent application data to be rejected")
	}
	if !CustomCacheConfigured() || CacheBase() != "" {
		t.Fatalf("unsafe cache preference was not left fail-closed: base=%q configured=%v", CacheBase(), CustomCacheConfigured())
	}
	if _, err := CacheDir(); !errors.Is(err, ErrCacheUnavailable) {
		t.Fatalf("CacheDir error = %v, want ErrCacheUnavailable", err)
	}
}

func TestLoadCustomCacheLocationRejectsSymlinkedBase(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating directory symlinks may require elevated privileges on Windows")
	}
	clearOverride(t)
	Set(t.TempDir())
	target := t.TempDir()
	marker := "selected-volume-token"
	if err := os.WriteFile(filepath.Join(target, CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "cache-link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("creating directory symlink: %v", err)
	}
	saveCacheLocationPreferenceForTest(t, link, marker)

	if err := LoadCustomCacheLocation(); err == nil {
		t.Fatal("expected symlinked cache base to be rejected")
	}
	if !CustomCacheConfigured() {
		t.Fatal("invalid selected cache base was cleared and could fall back to the OS cache")
	}
}

func TestDirDefaultsToUserConfigDir(t *testing.T) {
	clearOverride(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("APPDATA", filepath.Join(home, "APPDATA"))

	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("UserConfigDir: %v", err)
	}
	want := filepath.Join(base, "TDrive")

	got, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	if got != want {
		t.Fatalf("Dir = %q, want %q", got, want)
	}
	assertPrivateDir(t, got)
}


func captureDatadirTrace(t *testing.T) *bytes.Buffer {
	t.Helper()
	previous := slog.Default()
	var output bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&output, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &output
}

func TestLogTempFileWriteDistinguishesCacheAndSourceLocalStaging(t *testing.T) {
	clearOverride(t)
	base := t.TempDir()
	SetCache(base)
	t.Setenv("TDRIVE_CACHE_TRACE", "1")
	output := captureDatadirTrace(t)
	cacheFile, err := CreateCacheTemp("tdrive-logger-test-*")
	if err != nil { t.Fatal(err) }
	payload := []byte("synthetic cache payload")
	if _, err := cacheFile.Write(payload); err != nil { t.Fatal(err) }
	LogTempFileWrite("logger-cache-test", cacheFile, nil)
	if err := RemoveCacheTemp(cacheFile); err != nil { t.Fatal(err) }

	externalDir := t.TempDir()
	sourceFile, err := os.CreateTemp(externalDir, "tdrive-source-stage-*")
	if err != nil { t.Fatal(err) }
	sourcePayload := []byte("synthetic source-local payload")
	if _, err := sourceFile.Write(sourcePayload); err != nil { t.Fatal(err) }
	sourceName := sourceFile.Name()
	LogTempFileWrite("upload-part", sourceFile, nil)
	pathLeakErr := &os.PathError{Op: "write", Path: sourceName, Err: os.ErrPermission}
	LogTempFileWrite("upload-part", sourceFile, pathLeakErr)
	_ = sourceFile.Close()

	tempFile, err := os.CreateTemp("", "tdrive-os-temp-trace-*")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tempFile.Write([]byte("synthetic OS temp frame")); err != nil {
		t.Fatal(err)
	}
	LogTempFileWrite("video-temp-test", tempFile, nil)
	_ = tempFile.Close()

	destinationFile, err := os.CreateTemp(externalDir, "tdrive-download-destination-*")
	if err != nil {
		t.Fatal(err)
	}
	destinationPayload := []byte("synthetic destination-local download")
	if _, err := destinationFile.Write(destinationPayload); err != nil {
		t.Fatal(err)
	}
	destinationName := destinationFile.Name()
	for _, component := range []string{"download-final", "download-ciphertext", "download-part", "folder-download-workspace"} {
		LogTempFileWrite(component, destinationFile, nil)
	}
	_ = destinationFile.Close()

	got := output.String()
	for _, want := range []string{"logger-cache-test", "storage=tdrive_cache",
		"cache_dir="+filepath.Join(base, appDir), "bytes="+fmt.Sprint(len(payload)),
		"upload-part", "storage=source_local", "bytes="+fmt.Sprint(len(sourcePayload)),
		"error_class=permission_denied", "video-temp-test", "storage=os_temp_dir",
		"download-final", "download-ciphertext", "download-part", "folder-download-workspace",
		"storage=destination_local", "bytes="+fmt.Sprint(len(destinationPayload))} {
		if !strings.Contains(got, want) { t.Errorf("log missing %q:\n%s", want, got) }
	}
	if strings.Contains(got, sourceName) || strings.Contains(got, destinationName) ||
		strings.Contains(got, string(payload)) || strings.Contains(got, string(sourcePayload)) ||
		strings.Contains(got, string(destinationPayload)) {
		t.Fatalf("log contains a file name or payload: %s", got)
	}
}

func TestLogCacheConfigurationReportsWindowsEnvironment(t *testing.T) {
	if runtime.GOOS != "windows" { t.Skip("Windows cache environment is specific to Windows") }
	clearOverride(t)
	home := t.TempDir()
	appData, localAppData := filepath.Join(home, "Profiles", "A", "Roaming"), filepath.Join(home, "AppData", "Local")
	t.Setenv("APPDATA", appData)
	t.Setenv("LOCALAPPDATA", localAppData)
	t.Setenv("USERPROFILE", home)
	t.Setenv("TEMP", filepath.Join(home, "Temp"))
	t.Setenv("TMP", filepath.Join(home, "Tmp"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "wrong-xdg-cache"))
	t.Setenv("TDRIVE_CACHE_TRACE", "1")
	output := captureDatadirTrace(t)
	cacheDir, err := CacheDir()
	if err != nil { t.Fatal(err) }
	if filepath.Dir(cacheDir) != localAppData || !strings.HasPrefix(filepath.Base(cacheDir), appDir+"-profile-") {
		t.Fatalf("resolved cache = %q, want profile-scoped child of LOCALAPPDATA %q", cacheDir, localAppData)
	}
	LogCacheConfiguration("windows-cache-test")
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test executable: %v", err)
	}
	file, err := CreateCacheTemp("tdrive-windows-cache-trace-*")
	if err != nil { t.Fatal(err) }
	payload := []byte("windows cache write probe")
	if _, err := file.Write(payload); err != nil { t.Fatal(err) }
	LogTempFileWrite("windows-cache-write-test", file, nil)
	if err := RemoveCacheTemp(file); err != nil { t.Fatal(err) }

	got := output.String()
	for _, want := range []string{"process=windows-cache-test", "cache_source=windows_profile_scoped_default",
		"cache_dir="+cacheDir, "go_user_cache_dir="+localAppData, "env_appdata="+appData,
		"env_localappdata="+localAppData, "env_temp="+filepath.Join(home, "Temp"),
		"env_tmp="+filepath.Join(home, "Tmp"), "env_xdg_cache_home="+filepath.Join(home, "wrong-xdg-cache"),
		"wails_webview_user_data_default="+filepath.Join(appData, filepath.Base(executable)),
		"windows-cache-write-test", "storage=tdrive_cache", "bytes="+fmt.Sprint(len(payload))} {
		if !strings.Contains(got, want) { t.Errorf("Windows diagnostic missing %q:\n%s", want, got) }
	}
	if _, err := os.Lstat(filepath.Join(localAppData, appDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("shared default LOCALAPPDATA cache directory was created: %v", err)
	}
}


func TestRemoveCacheDirRemovesOnlyDirectCacheChildren(t *testing.T) {
	clearOverride(t)
	base := t.TempDir()
	SetCache(base)
	cacheDir, err := CacheDir()
	if err != nil {
		t.Fatalf("resolve cache directory: %v", err)
	}
	target := filepath.Join(cacheDir, "photo-backup-desktop")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "staged.jpg"), []byte("staged photo"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", ".", "..", "../outside", "nested/child", `nested\child`, cacheDir} {
		if err := RemoveCacheDir(invalid); err == nil {
			t.Errorf("RemoveCacheDir(%q) unexpectedly succeeded", invalid)
		}
	}
	if err := RemoveCacheDir("photo-backup-desktop"); err != nil {
		t.Fatalf("remove cache directory: %v", err)
	}
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache directory still exists: %v", err)
	}
}

func TestRemoveCacheDirStaysBoundToOpenedVolumeDuringMountPathSwap(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an opened directory is not supported by Windows")
	}
	clearOverride(t)
	base := t.TempDir()
	SetCache(base)
	cacheDir, err := CacheDir()
	if err != nil {
		t.Fatalf("resolve cache directory: %v", err)
	}
	name := "photo-backup-desktop"
	originalTarget := filepath.Join(cacheDir, name)
	if err := os.Mkdir(originalTarget, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(originalTarget, "original.jpg"), []byte("mounted volume"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(cacheDir)
	if err != nil {
		t.Fatalf("open cache root: %v", err)
	}
	defer root.Close()

	detached := cacheDir + "-detached"
	fallback := filepath.Join(cacheDir, name)
	validateAndSwap := func() error {
		if err := os.Rename(cacheDir, detached); err != nil {
			return fmt.Errorf("simulate selected volume disappearing: %w", err)
		}
		if err := os.MkdirAll(fallback, 0o700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(fallback, "underlying.jpg"), []byte("underlying mount-point data"), 0o600)
	}
	if err := removeCacheDirOnRoot(root, cacheDir, name, validateAndSwap); err != nil {
		t.Fatalf("remove using pinned cache root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(detached, name)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("directory in the opened volume was not removed: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(fallback, "underlying.jpg")); err != nil || string(got) != "underlying mount-point data" {
		t.Fatalf("replacement mount-point data was changed: got=%q err=%v", got, err)
	}
}


func TestCacheDirDefaultsToUserCacheDir(t *testing.T) {
	clearOverride(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	if runtime.GOOS == "windows" {
		local := filepath.Join(home, "AppData", "Local")
		t.Setenv("LOCALAPPDATA", local)
		t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	} else {
		t.Setenv("LOCALAPPDATA", filepath.Join(home, "LOCALAPPDATA"))
	}

	base, err := os.UserCacheDir()
	if err != nil {
		t.Fatalf("UserCacheDir: %v", err)
	}
	dataDir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	want, err := defaultCachePath(base, dataDir)
	if err != nil {
		t.Fatal(err)
	}

	got, err := CacheDir()
	if err != nil {
		t.Fatalf("CacheDir: %v", err)
	}
	if got != want {
		t.Fatalf("CacheDir = %q, want %q", got, want)
	}
	assertPrivateDir(t, got)
}

func TestWindowsDefaultCacheKeepsConventionalProfilePath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows profile cache conventions are specific to Windows")
	}
	clearOverride(t)
	home := t.TempDir()
	local := filepath.Join(home, "AppData", "Local")
	roaming := filepath.Join(home, "AppData", "Roaming")
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("APPDATA", roaming)

	got, err := CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(local, appDir)
	if got != want {
		t.Fatalf("default cache directory = %q, want conventional profile path %q", got, want)
	}
	if source := cacheSourceLabel(); source != "windows_localappdata_default" {
		t.Fatalf("default cache source = %q, want windows_localappdata_default", source)
	}
}

func TestWindowsDefaultCacheSeparatesDifferentAPPDATAProfiles(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows profile cache isolation is specific to Windows")
	}
	clearOverride(t)
	home := t.TempDir()
	local := filepath.Join(home, "AppData", "Local")
	profileA := filepath.Join(home, "TDriveProfiles", "A", "Roaming")
	profileB := filepath.Join(home, "TDriveProfiles", "B", "Roaming")
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("APPDATA", profileA)

	cacheA, err := CacheDir()
	if err != nil {
		t.Fatalf("resolve profile A cache: %v", err)
	}
	tempA := filepath.Join(cacheA, "tdrive-upload-profile-a")
	if err := os.WriteFile(tempA, []byte("profile A"), 0o600); err != nil {
		t.Fatal(err)
	}

	// A separate APPDATA profile launched with the same LOCALAPPDATA must
	// receive a different default cache directory, just as it receives a
	// different persistent data directory.
	t.Setenv("APPDATA", profileB)
	Set("")
	SetCache("")
	cacheB, err := CacheDir()
	if err != nil {
		t.Fatalf("resolve profile B cache: %v", err)
	}
	if filepath.Clean(cacheA) == filepath.Clean(cacheB) {
		t.Fatalf("different APPDATA profiles share one cache directory: %q", cacheA)
	}
	if filepath.Dir(cacheA) != local || filepath.Dir(cacheB) != local {
		t.Fatalf("profile caches are not siblings below LOCALAPPDATA: A=%q B=%q", cacheA, cacheB)
	}

	tempB := filepath.Join(cacheB, "tdrive-upload-profile-b")
	if err := os.WriteFile(tempB, []byte("profile B"), 0o600); err != nil {
		t.Fatal(err)
	}
	if relative, owned, err := relativeToCacheDir(tempB); err != nil || !owned || relative != filepath.Base(tempB) {
		t.Fatalf("profile B cache ownership = (%q, %v, %v), want its isolated cache entry", relative, owned, err)
	}
	if _, owned, err := relativeToCacheDir(tempA); err != nil || owned {
		t.Fatalf("profile B incorrectly claimed profile A cache file: owned=%v err=%v", owned, err)
	}
	if err := CleanupCacheTemps(); err != nil {
		t.Fatalf("clean profile B cache: %v", err)
	}
	if got, err := os.ReadFile(tempA); err != nil || string(got) != "profile A" {
		t.Fatalf("profile B cleanup touched profile A cache: contents=%q err=%v", got, err)
	}
	if _, err := os.Lstat(tempB); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("profile B orphan was not cleaned from its own cache: %v", err)
	}
}

func TestWindowsDefaultCacheProfileHashIgnoresPathCase(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows profile paths are case-insensitive")
	}
	root := t.TempDir()
	cacheBase := filepath.Join(root, "AppData", "Local")
	dataDir := filepath.Join(root, "alternate", "Roaming", appDir)
	first, err := defaultCachePath(cacheBase, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := defaultCachePath(cacheBase, strings.ToUpper(dataDir))
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("case-only APPDATA difference changed profile cache path: %q != %q", first, second)
	}
}

func TestOverridesAreIndependent(t *testing.T) {
	clearOverride(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "LOCALAPPDATA"))

	data := t.TempDir()
	Set(data)
	if got, _ := Dir(); got != filepath.Join(data, "TDrive") {
		t.Fatalf("Dir = %q, want under %q", got, data)
	}
	// Set must leave the cache on its default, which is what iOS relies on.
	base, err := os.UserCacheDir()
	if err != nil {
		t.Fatalf("UserCacheDir: %v", err)
	}
	expected, err := defaultCachePath(base, filepath.Join(data, appDir))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := CacheDir(); got != expected {
		t.Fatalf("CacheDir after Set = %q, want default profile cache %q", got, expected)
	}

	cache := t.TempDir()
	SetCache(cache)
	got, err := CacheDir()
	if err != nil {
		t.Fatalf("CacheDir: %v", err)
	}
	if got != filepath.Join(cache, "TDrive") {
		t.Fatalf("CacheDir = %q, want under %q", got, cache)
	}
	assertPrivateDir(t, got)
}

func TestValidateCacheVolumeIsReadOnlyAndChecksMarker(t *testing.T) {
	clearOverride(t)
	base := t.TempDir()
	markerPath := filepath.Join(base, CacheVolumeMarkerName)
	if err := os.WriteFile(markerPath, []byte("selected-volume-token"), 0o600); err != nil {
		t.Fatal(err)
	}
	SetCustomCache(base, "selected-volume-token")

	if err := ValidateCacheVolume(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(base, "TDrive")); !os.IsNotExist(err) {
		t.Fatalf("read-only volume validation created the cache directory: %v", err)
	}

	if err := os.WriteFile(markerPath, []byte("different-volume-token"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateCacheVolume(); err == nil {
		t.Fatal("expected changed volume marker to fail read-only validation")
	}
}

func TestCacheDirDoesNotRecreateMissingCustomBase(t *testing.T) {
	clearOverride(t)
	missing := filepath.Join(t.TempDir(), "unmounted-cache-volume")
	SetCache(missing)

	if _, err := CacheDir(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("CacheDir error = %v, want os.ErrNotExist", err)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("missing cache base was recreated: %v", err)
	}
}

func TestCacheDirRequiresMatchingVolumeMarker(t *testing.T) {
	clearOverride(t)
	base := t.TempDir()
	SetCustomCache(base, "selected-volume-token")

	if _, err := CacheDir(); err == nil {
		t.Fatal("expected cache resolution to fail when the volume marker is missing")
	}
	if _, err := os.Stat(filepath.Join(base, "TDrive")); !os.IsNotExist(err) {
		t.Fatalf("cache directory was created without a matching volume marker: %v", err)
	}
}

func TestValidateCacheVolumeRejectsReplacedBaseHandle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not permit renaming an opened directory handle")
	}
	clearOverride(t)
	basePath := filepath.Join(t.TempDir(), "selected-cache")
	if err := os.Mkdir(basePath, 0o700); err != nil {
		t.Fatal(err)
	}
	marker := "selected-volume-token"
	markerPath := filepath.Join(basePath, CacheVolumeMarkerName)
	if err := os.WriteFile(markerPath, []byte(marker), 0o600); err != nil {
		t.Fatal(err)
	}
	opened, err := os.OpenRoot(basePath)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	openedInfo, err := opened.Stat(".")
	if err != nil {
		t.Fatal(err)
	}
	relocated := basePath + "-opened"
	if err := os.Rename(basePath, relocated); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(basePath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(basePath, CacheVolumeMarkerName), []byte(marker), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := validateCacheVolumeOnOpenBase(basePath, opened, openedInfo, marker, true); err == nil {
		t.Fatal("expected validation to reject a replaced cache base even with a copied marker")
	}
}

func TestRemoveCacheTempRejectsFilesOutsideConfiguredCacheDirectory(t *testing.T) {
	clearOverride(t)
	SetCache(t.TempDir())
	outside := t.TempDir()
	file, err := os.CreateTemp(outside, "tdrive-outside-*")
	if err != nil {
		t.Fatal(err)
	}
	path := file.Name()
	if _, err := file.WriteString("must remain outside cache"); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := RemoveCacheTemp(file); err == nil {
		t.Fatal("expected cache temp cleanup to reject a file outside the cache directory")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "must remain outside cache" {
		t.Fatalf("outside file changed: contents=%q err=%v", got, err)
	}
}
func TestCacheDirRejectsReplacedBaseBeforeCreatingCacheChild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not permit renaming an opened directory handle")
	}
	clearOverride(t)
	base := filepath.Join(t.TempDir(), "selected-cache")
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}
	marker := "selected-volume-token"
	if err := os.WriteFile(filepath.Join(base, CacheVolumeMarkerName), []byte(marker), 0o600); err != nil {
		t.Fatal(err)
	}
	opened, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	openedInfo, err := opened.Stat(".")
	if err != nil {
		t.Fatal(err)
	}
	relocated := base + "-opened"
	if err := os.Rename(base, relocated); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(relocated) })
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := ensureCacheDirOnOpenBase(base, opened, openedInfo, marker, true); err == nil {
		t.Fatal("expected a replaced cache base to be rejected")
	}
	if _, err := os.Lstat(filepath.Join(base, appDir)); !os.IsNotExist(err) {
		t.Fatalf("replacement cache base received a TDrive directory: %v", err)
	}
}
func TestOpenCacheFileKeepsSelectedVolumeDescriptorAfterPathReplacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an opened cache directory is not supported on Windows")
	}
	clearOverride(t)
	base := t.TempDir()
	marker := "selected-volume-token"
	if err := os.WriteFile(filepath.Join(base, CacheVolumeMarkerName), []byte(marker), 0o600); err != nil {
		t.Fatal(err)
	}
	SetCustomCache(base, marker)
	cacheDir, err := CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cacheDir, "photo-backup-desktop", "resource-1", "photo.jpg")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("selected volume bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	file, err := OpenCacheFile(path)
	if err != nil {
		t.Fatalf("open cache file: %v", err)
	}
	defer file.Close()
	relocated := base + "-opened"
	if err := os.Rename(base, relocated); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, CacheVolumeMarkerName), []byte(marker), 0o600); err != nil {
		t.Fatal(err)
	}
	replacement := filepath.Join(base, "TDrive", "photo-backup-desktop", "resource-1", "photo.jpg")
	if err := os.MkdirAll(filepath.Dir(replacement), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(replacement, []byte("underlying replacement bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(file)
	if err != nil || string(got) != "selected volume bytes" {
		t.Fatalf("opened cache file = %q err=%v", got, err)
	}
}

func TestOpenCacheFileTreatsWindowsJunctionToCacheAsCacheOwned(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows directory junctions are specific to Windows")
	}
	clearOverride(t)
	base := t.TempDir()
	marker := "selected-volume-token"
	if err := os.WriteFile(filepath.Join(base, CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	SetCustomCache(base, marker)
	cacheDir, err := CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	const name = "junction-cache-source.jpg"
	if err := os.WriteFile(filepath.Join(cacheDir, name), []byte("cache-owned bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(t.TempDir(), "cache-junction")
	createWindowsDirectoryJunction(t, junction, cacheDir)

	file, err := OpenCacheFile(filepath.Join(junction, name))
	if err != nil {
		t.Fatalf("open cache file through a Windows junction: %v", err)
	}
	defer file.Close()
	got, err := io.ReadAll(file)
	if err != nil || string(got) != "cache-owned bytes" {
		t.Fatalf("cache file through junction = %q err=%v", got, err)
	}
	if relative, owned, err := relativeToCacheDir(filepath.Join(junction, name)); err != nil || !owned || relative != name {
		t.Fatalf("relativeToCacheDir through junction = (%q, %v, %v), want (%q, true, nil)", relative, owned, err, name)
	}
}

func TestRemoveTempFileLeavesCacheFileWhenPreferenceMarkerIsUntrusted(t *testing.T) {
	clearOverride(t)
	base := t.TempDir()
	marker := "selected-volume-token"
	if err := os.WriteFile(filepath.Join(base, CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	SetCustomCache(base, marker)
	tmp, err := CreateCacheTemp("tdrive-untrusted-marker-*")
	if err != nil {
		t.Fatal(err)
	}
	path := tmp.Name()
	if _, err := tmp.WriteString("retain cache temp"); err != nil {
		_ = tmp.Close()
		t.Fatal(err)
	}
	SetCustomCache(base, "")
	if err := RemoveTempFile(tmp); !errors.Is(err, ErrCacheUnavailable) {
		t.Fatalf("RemoveTempFile error = %v, want ErrCacheUnavailable", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "retain cache temp" {
		t.Fatalf("cache temp after untrusted preference = %q err=%v", got, err)
	}
}

func TestOpenCacheFileTreatsWindowsFileSymlinkToJunctionBackedCacheAsCacheOwned(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows symlink and directory junction behavior is platform-specific")
	}
	clearOverride(t)
	physicalParent := t.TempDir()
	base := fil
...[32751 more characters cut]
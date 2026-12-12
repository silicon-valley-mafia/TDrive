package datadir

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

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

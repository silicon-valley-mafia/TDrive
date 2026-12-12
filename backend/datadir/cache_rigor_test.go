package datadir

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// Rigorous edge-case, concurrency and leak tests for the configurable cache:
// live scratch protection, link handling, fail-closed volume checks, racing
// selection changes and resource leaks.

func requireNoLiveEntries(t *testing.T) {
	t.Helper()
	if count := liveCacheEntryCount(); count != 0 {
		liveMu.Lock()
		names := make([]string, 0, len(liveEntries))
		for name := range liveEntries {
			names = append(names, name)
		}
		liveMu.Unlock()
		t.Fatalf("%d scratch entries still recorded as live: %v", count, names)
	}
}

func makeOld(t *testing.T, path string) {
	t.Helper()
	old := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func openFDs() int {
	if runtime.GOOS != "linux" {
		return -1
	}
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1
	}
	return len(entries)
}

func ownedLeftovers(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if isOwnedCacheTemp(entry.Name()) || strings.HasPrefix(entry.Name(), "tdrive-import-") {
			names = append(names, entry.Name())
		}
	}
	return names
}

func useCustomVolume(t *testing.T, base, marker string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(base, CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	SetCustomCache(base, marker)
	t.Cleanup(func() { SetCache("") })
}

func TestStaleCleanKeepsLiveScratchFileWhateverItsAge(t *testing.T) {
	useTempDataAndCache(t)
	file, err := CreateCacheTemp("tdrive-upload-*")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("ciphertext of a slow upload")); err != nil {
		t.Fatal(err)
	}
	makeOld(t, file.Name())
	dir, _ := CacheDir()
	orphan := filepath.Join(dir, "tdrive-upload-orphan")
	writeTestFile(t, orphan, 7, time.Now().Add(-72*time.Hour))

	removed, freed, err := RemoveStaleCacheFiles(CacheCategoryTemporary, time.Now().Add(-StaleTemporaryAge))
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 || freed != 7 {
		t.Fatalf("removed %d files / %d bytes, want only the orphan (1 / 7)", removed, freed)
	}
	if _, err := os.Stat(file.Name()); err != nil {
		t.Fatalf("a live upload scratch file was removed by age-based cleaning: %v", err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatal("an orphaned scratch file survived age-based cleaning")
	}
	if err := RemoveCacheTemp(file); err != nil {
		t.Fatal(err)
	}
	requireNoLiveEntries(t)
}

func TestStaleCleanKeepsLiveWorkspaceAndRemovesItAfterRelease(t *testing.T) {
	useTempDataAndCache(t)
	path, info, err := CreateCacheDir("tdrive-import-*")
	if err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(path, "nested", "entry.bin")
	writeTestFile(t, inner, 11, time.Now().Add(-72*time.Hour))
	makeOld(t, filepath.Join(path, "nested"))
	makeOld(t, path)

	if removed, _, err := RemoveStaleCacheFiles(CacheCategoryTemporary, time.Now().Add(-StaleTemporaryAge)); err != nil || removed != 0 {
		t.Fatalf("removed %d files (%v) from a live import workspace", removed, err)
	}
	if _, err := os.Stat(inner); err != nil {
		t.Fatalf("live workspace content removed: %v", err)
	}
	if err := RemoveCacheDirIfSame(filepath.Base(path), info); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("workspace survived RemoveCacheDirIfSame")
	}
	requireNoLiveEntries(t)

	// The same layout left behind by a crash is cleaned bottom-up.
	dir, _ := CacheDir()
	crashed := filepath.Join(dir, "tdrive-import-crashed")
	writeTestFile(t, filepath.Join(crashed, "a", "b", "c.bin"), 5, time.Now().Add(-72*time.Hour))
	for _, sub := range []string{"a/b", "a", ""} {
		makeOld(t, filepath.Join(crashed, filepath.FromSlash(sub)))
	}
	removed, freed, err := RemoveStaleCacheFiles(CacheCategoryTemporary, time.Now().Add(-StaleTemporaryAge))
	if err != nil || removed != 1 || freed != 5 {
		t.Fatalf("crashed workspace clean = %d files / %d bytes / %v, want 1 / 5 / nil", removed, freed, err)
	}
	if _, err := os.Stat(crashed); !os.IsNotExist(err) {
		t.Fatal("emptied crashed workspace directories were not removed")
	}
}

func TestStaleCleanCoversTheTemporaryFilesFolder(t *testing.T) {
	useTempDataAndCache(t)
	base := t.TempDir()
	staging, err := PrepareStagingBase(base)
	if err != nil {
		t.Fatal(err)
	}
	setStagingDir(staging)
	live, err := CreateCacheTemp("tdrive-enc-*")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(live.Name()) != staging {
		t.Fatalf("temp created in %q, want the temporary-files folder %q", filepath.Dir(live.Name()), staging)
	}
	makeOld(t, live.Name())
	orphan := filepath.Join(staging, "tdrive-enc-orphan")
	writeTestFile(t, orphan, 9, time.Now().Add(-72*time.Hour))
	foreign := filepath.Join(staging, "holiday.mov")
	writeTestFile(t, foreign, 3, time.Now().Add(-72*time.Hour))

	removed, freed, err := RemoveStaleCacheFiles(CacheCategoryTemporary, time.Now().Add(-StaleTemporaryAge))
	if err != nil || removed != 1 || freed != 9 {
		t.Fatalf("staging clean = %d files / %d bytes / %v, want 1 / 9 / nil", removed, freed, err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatal("stale scratch file in the temporary-files folder survived")
	}
	for _, keep := range []string{live.Name(), foreign} {
		if _, err := os.Stat(keep); err != nil {
			t.Fatalf("%s was removed: %v", keep, err)
		}
	}
	if err := RemoveCacheTemp(live); err != nil {
		t.Fatal(err)
	}
	requireNoLiveEntries(t)
}

func TestCacheCleaningAndUsageNeverFollowLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	useTempDataAndCache(t)
	dir, _ := CacheDir()
	outside := t.TempDir()
	victimFile := filepath.Join(outside, "precious.bin")
	writeTestFile(t, victimFile, 4096, time.Now().Add(-72*time.Hour))
	victimDir := filepath.Join(outside, "folder")
	writeTestFile(t, filepath.Join(victimDir, "inner.bin"), 4096, time.Now().Add(-72*time.Hour))

	links := map[string]string{
		"tdrive-upload-link":   victimFile,
		"tdrive-import-link":   victimDir,
		"updates":              victimDir,
		"thumbnails":           victimDir,
		"tdrive-health-dangle": filepath.Join(outside, "missing"),
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, category := range []string{CacheCategoryTemporary, CacheCategoryUpdates} {
		if _, _, err := RemoveStaleCacheFiles(category, time.Now().Add(time.Hour)); err != nil {
			t.Fatalf("clear %s: %v", category, err)
		}
	}
	if err := CleanupCacheTemps(); err != nil {
		t.Fatal(err)
	}
	for _, keep := range []string{victimFile, filepath.Join(victimDir, "inner.bin")} {
		if _, err := os.Stat(keep); err != nil {
			t.Fatalf("cleaning followed a link and removed %s: %v", keep, err)
		}
	}
	usage, err := MeasureCacheUsage()
	if err != nil {
		t.Fatal(err)
	}
	if usage.Bytes != 0 {
		t.Fatalf("usage counted %d bytes through links, want 0", usage.Bytes)
	}
}

func TestRemovedVolumeMarkerFailsClosedAndRecovers(t *testing.T) {
	useTempDataAndCache(t)
	base := t.TempDir()
	useCustomVolume(t, base, "rigor-volume")
	cacheDir, err := CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	held, err := CreateCacheTemp("tdrive-upload-*")
	if err != nil {
		t.Fatal(err)
	}

	markerPath := filepath.Join(base, CacheVolumeMarkerName)
	if err := os.Remove(markerPath); err != nil {
		t.Fatal(err)
	}
	before := ownedLeftovers(t, cacheDir)
	if file, err := CreateCacheTemp("tdrive-upload-*"); err == nil {
		_ = file.Close()
		t.Fatal("CreateCacheTemp succeeded without the volume marker")
	}
	if _, _, err := CreateCacheDir("tdrive-import-*"); err == nil {
		t.Fatal("CreateCacheDir succeeded without the volume marker")
	}
	if _, _, err := RemoveStaleCacheFiles(CacheCategoryTemporary, time.Now().Add(time.Hour)); err == nil {
		t.Fatal("RemoveStaleCacheFiles ran without the volume marker")
	}
	if err := RemoveCacheTemp(held); err == nil {
		t.Fatal("RemoveCacheTemp removed a file while the volume could not be confirmed")
	}
	after := ownedLeftovers(t, cacheDir)
	if len(after) != len(before) {
		t.Fatalf("files appeared on an unconfirmed volume: before %v, after %v", before, after)
	}
	requireNoLiveEntries(t)

	// A different volume mounted at the same place is refused too.
	if err := os.WriteFile(markerPath, []byte("another-volume\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := CacheDir(); err == nil {
		t.Fatal("a volume with another identity was accepted")
	}

	if err := os.WriteFile(markerPath, []byte("rigor-volume\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := CreateCacheTemp("tdrive-upload-*")
	if err != nil {
		t.Fatalf("cache did not recover when the volume returned: %v", err)
	}
	if err := RemoveCacheTemp(file); err != nil {
		t.Fatal(err)
	}
	if err := CleanupCacheTemps(); err != nil {
		t.Fatal(err)
	}
	if left := ownedLeftovers(t, cacheDir); len(left) != 0 {
		t.Fatalf("scratch left after recovery: %v", left)
	}
}

func TestCacheBaseReplacedByLinkIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	useTempDataAndCache(t)
	parent := t.TempDir()
	base := filepath.Join(parent, "volume")
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}
	useCustomVolume(t, base, "linked-volume")
	if _, err := CacheDir(); err != nil {
		t.Fatal(err)
	}
	// Swap the selected folder for a link to a look-alike that carries a copy
	// of the marker.
	lookAlike := filepath.Join(parent, "look-alike")
	if err := os.Mkdir(lookAlike, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lookAlike, CacheVolumeMarkerName), []byte("linked-volume\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(base, filepath.Join(parent, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(lookAlike, base); err != nil {
		t.Fatal(err)
	}
	if file, err := CreateCacheTemp("tdrive-upload-*"); err == nil {
		_ = file.Close()
		t.Fatal("cache accepted a selected folder replaced by a link")
	}
	if entries, _ := os.ReadDir(lookAlike); len(entries) != 1 {
		t.Fatalf("files were written through the link: %d entries", len(entries))
	}
}

func TestConcurrentScratchLifecycleWithSweepsLeaksNothing(t *testing.T) {
	useTempDataAndCache(t)
	cacheDir, _ := CacheDir()
	runtime.GC()
	fdsBefore := openFDs()
	goroutinesBefore := runtime.NumGoroutine()

	const workers = 16
	const rounds = 40
	stop := make(chan struct{})
	var sweeps sync.WaitGroup
	sweeps.Add(1)
	go func() {
		defer sweeps.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			// Every scratch file below is backdated, so only the live
			// record keeps the sweep away from it.
			_, _, _ = RemoveStaleCacheFiles(CacheCategoryTemporary, time.Now().Add(-time.Hour))
			_, _ = MeasureCacheUsage()
		}
	}()

	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for round := 0; round < rounds; round++ {
				payload := []byte(fmt.Sprintf("worker %d round %d", worker, round))
				file, err := CreateCacheTemp("tdrive-upload-*")
				if err != nil {
					errs <- err
					return
				}
				if _, err := file.Write(payload); err != nil {
					errs <- err
					return
				}
				old := time.Now().Add(-72 * time.Hour)
				if err := os.Chtimes(file.Name(), old, old); err != nil {
					errs <- err
					return
				}
				path, info, err := CreateCacheDir("tdrive-import-*")
				if err != nil {
					errs <- err
					return
				}
				inner := filepath.Join(path, "part.bin")
				if err := os.WriteFile(inner, payload, 0o600); err != nil {
					errs <- err
					return
				}
				_ = os.Chtimes(inner, old, old)
				_ = os.Chtimes(path, old, old)
				runtime.Gosched()
				if got, err := os.ReadFile(file.Name()); err != nil || !bytes.Equal(got, payload) {
					errs <- fmt.Errorf("live scratch file lost during sweep: %v", err)
					return
				}
				if got, err := os.ReadFile(inner); err != nil || !bytes.Equal(got, payload) {
					errs <- fmt.Errorf("live workspace file lost during sweep: %v", err)
					return
				}
				if err := RemoveCacheTemp(file); err != nil {
					errs <- err
					return
				}
				if err := RemoveCacheDirIfSame(filepath.Base(path), info); err != nil {
					errs <- err
					return
				}
			}
		}(worker)
	}
	wg.Wait()
	close(stop)
	sweeps.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}

	requireNoLiveEntries(t)
	if left := ownedLeftovers(t, cacheDir); len(left) != 0 {
		t.Fatalf("scratch left behind: %v", left)
	}
	runtime.GC()
	if fdsBefore >= 0 {
		if after := openFDs(); after > fdsBefore+2 {
			t.Fatalf("file descriptors grew from %d to %d", fdsBefore, after)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > goroutinesBefore+1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > goroutinesBefore+1 {
		t.Fatalf("goroutines grew from %d to %d", goroutinesBefore, after)
	}
}

func TestSelectionSwitchingDuringWritesNeverStrandsFiles(t *testing.T) {
	useTempDataAndCache(t)
	baseA, baseB := t.TempDir(), t.TempDir()
	markerA, markerB := "switch-a", "switch-b"
	if err := os.WriteFile(filepath.Join(baseA, CacheVolumeMarkerName), []byte(markerA+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baseB, CacheVolumeMarkerName), []byte(markerB+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { SetCache("") })
	SetCustomCache(baseA, markerA)
	dirA, err := CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	SetCustomCache(baseB, markerB)
	dirB, err := CacheDir()
	if err != nil {
		t.Fatal(err)
	}

	stop := make(chan struct{})
	var switcher sync.WaitGroup
	switcher.Add(1)
	go func() {
		defer switcher.Done()
		for flip := 0; ; flip++ {
			select {
			case <-stop:
				return
			default:
			}
			if flip%2 == 0 {
				SetCustomCache(baseA, markerA)
			} else {
				SetCustomCache(baseB, markerB)
			}
			runtime.Gosched()
		}
	}()

	var wg sync.WaitGroup
	var mu sync.Mutex
	var stray []string
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for round := 0; round < 60; round++ {
				file, err := CreateCacheTemp("tdrive-upload-*")
				if err != nil {
					continue // a selection change while creating is refused, not misplaced
				}
				parent := filepath.Dir(file.Name())
				if parent != dirA && parent != dirB {
					mu.Lock()
					stray = append(stray, file.Name())
					mu.Unlock()
				}
				_ = RemoveTempFile(file)
			}
		}()
	}
	wg.Wait()
	close(stop)
	switcher.Wait()
	if len(stray) != 0 {
		t.Fatalf("scratch files created outside both selected caches: %v", stray)
	}
	SetCustomCache(baseA, markerA)
	_ = CleanupCacheTemps()
	SetCustomCache(baseB, markerB)
	_ = CleanupCacheTemps()
	for _, dir := range []string{dirA, dirB} {
		if left := ownedLeftovers(t, dir); len(left) != 0 {
			t.Fatalf("scratch left in %s after cleanup: %v", dir, left)
		}
	}
	requireNoLiveEntries(t)
}

func TestConcurrentPreferenceWritesStayValid(t *testing.T) {
	useTempDataAndCache(t)
	var wg sync.WaitGroup
	for writer := 0; writer < 24; writer++ {
		wg.Add(1)
		go func(writer int) {
			defer wg.Done()
			_, _ = SaveCacheMaintenance(CacheMaintenance{MaxAgeDays: writer + 1, ClearOnLogout: writer%2 == 0})
			if writer%3 == 0 {
				_ = SaveStagingLocation(filepath.Join(t.TempDir(), fmt.Sprint(writer)))
			}
			_, _ = LoadCacheMaintenance()
			_, _ = SavedStagingBase()
		}(writer)
	}
	wg.Wait()
	loaded, err := LoadCacheMaintenance()
	if err != nil || loaded.MaxAgeDays < 1 || loaded.MaxAgeDays > 24 {
		t.Fatalf("preferences after concurrent writes = %+v, %v", loaded, err)
	}
	if _, err := SavedStagingBase(); err != nil {
		t.Fatalf("staging preference after concurrent writes: %v", err)
	}
	dataDir, _ := Dir()
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Fatalf("atomic write left %s behind", entry.Name())
		}
	}
}

func TestPreferenceFilesRejectLinksOversizeAndJunk(t *testing.T) {
	useTempDataAndCache(t)
	dataDir, _ := Dir()
	path := filepath.Join(dataDir, CacheMaintenanceConfigName)

	if err := os.WriteFile(path, bytes.Repeat([]byte(" "), 5<<10), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCacheMaintenance(); err == nil {
		t.Fatal("oversized preference file was accepted")
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCacheMaintenance(); err == nil {
		t.Fatal("malformed preference file was accepted")
	}
	payload, _ := json.Marshal(map[string]any{"thumbnail_limit_bytes": -5, "max_age_days": -1})
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if loaded, err := LoadCacheMaintenance(); err != nil || loaded != (CacheMaintenance{}) {
		t.Fatalf("negative preferences were not clamped: %+v, %v", loaded, err)
	}
	staging := filepath.Join(dataDir, StagingLocationConfigName)
	if err := os.WriteFile(staging, []byte(`{"base":"relative/dir"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := SavedStagingBase(); err == nil {
		t.Fatal("relative temporary-files folder was accepted")
	}
	if runtime.GOOS == "windows" {
		return
	}
	target := filepath.Join(t.TempDir(), "elsewhere.json")
	if err := os.WriteFile(target, []byte(`{"max_age_days":5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(path)
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCacheMaintenance(); err == nil {
		t.Fatal("a preference file that is a link was followed")
	}
}

func TestPrepareStagingBaseRejectsUnsafeFolders(t *testing.T) {
	useTempDataAndCache(t)
	file := filepath.Join(t.TempDir(), "file")
	writeTestFile(t, file, 1, time.Time{})
	if _, err := PrepareStagingBase(file); err == nil {
		t.Fatal("a file was accepted as the temporary-files folder")
	}
	base := t.TempDir()
	writeTestFile(t, filepath.Join(base, stagingDirName), 1, time.Time{})
	if _, err := PrepareStagingBase(base); err == nil {
		t.Fatal("a file named TDrive-temp was accepted as the staging directory")
	}
	if runtime.GOOS == "windows" {
		return
	}
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareStagingBase(link); err == nil {
		t.Fatal("a link was accepted as the temporary-files folder")
	}
	other := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(other, stagingDirName)); err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareStagingBase(other); err == nil {
		t.Fatal("TDrive-temp as a link was accepted")
	}
}

func TestStagingFolderDisappearingFallsBackToCache(t *testing.T) {
	useTempDataAndCache(t)
	base := t.TempDir()
	staging, err := PrepareStagingBase(base)
	if err != nil {
		t.Fatal(err)
	}
	setStagingDir(staging)
	if err := os.RemoveAll(staging); err != nil {
		t.Fatal(err)
	}
	file, err := CreateCacheTemp("tdrive-upload-*")
	if err != nil {
		t.Fatalf("scratch creation failed after the temporary-files folder vanished: %v", err)
	}
	cacheDir, _ := CacheDir()
	if filepath.Dir(file.Name()) != cacheDir {
		t.Fatalf("scratch created in %q, want the cache %q", filepath.Dir(file.Name()), cacheDir)
	}
	if err := RemoveCacheTemp(file); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(staging); !os.IsNotExist(err) {
		t.Fatal("the vanished temporary-files folder was silently recreated")
	}
	requireNoLiveEntries(t)
}

func TestLiveRecordPrunesForgottenNames(t *testing.T) {
	liveMu.Lock()
	saved := liveEntries
	liveEntries = map[string]string{}
	liveMu.Unlock()
	t.Cleanup(func() {
		liveMu.Lock()
		liveEntries = saved
		liveMu.Unlock()
	})
	gone := t.TempDir()
	for index := 0; index < maxLiveCacheEntries-1; index++ {
		markLiveCacheEntry(fmt.Sprintf("tdrive-upload-gone-%d", index), filepath.Join(gone, fmt.Sprint(index)))
	}
	keep := filepath.Join(t.TempDir(), "tdrive-upload-kept")
	writeTestFile(t, keep, 1, time.Time{})
	markLiveCacheEntry("tdrive-upload-kept", keep)
	markLiveCacheEntry("tdrive-upload-new", filepath.Join(gone, "new"))
	if count := liveCacheEntryCount(); count != 2 {
		t.Fatalf("record holds %d entries after pruning, want 2", count)
	}
	if !liveCacheEntry("tdrive-upload-kept") || !liveCacheEntry("tdrive-upload-new") {
		t.Fatal("pruning dropped an entry whose file still exists or the new entry")
	}
}

func TestPortableFolderMustBeWritable(t *testing.T) {
	writable := filepath.Join(t.TempDir(), "data")
	if err := preparePortableDir(writable); err != nil {
		t.Fatalf("writable portable folder refused: %v", err)
	}
	if entries, _ := os.ReadDir(writable); len(entries) != 0 {
		t.Fatalf("the writability probe was left behind: %d entries", len(entries))
	}
	file := filepath.Join(t.TempDir(), "cache")
	writeTestFile(t, file, 1, time.Time{})
	if err := preparePortableDir(file); err == nil {
		t.Fatal("a file was accepted as a portable folder")
	}
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	locked := t.TempDir()
	if err := os.Mkdir(filepath.Join(locked, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(locked, "data"), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(locked, "data"), 0o700) })
	if err := preparePortableDir(filepath.Join(locked, "data")); err == nil {
		t.Fatal("a read-only portable folder was accepted")
	}
}

func TestHealthProbeLeavesNothingBehindOnFailure(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX permissions enforced for this user")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	health := CheckDirectoryHealth(dir)
	if health.OK || health.Message == "" {
		t.Fatalf("read-only folder reported healthy: %+v", health)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("probe left %d entries in a read-only folder", len(entries))
	}
	missing := CheckDirectoryHealth(filepath.Join(dir, "missing"))
	if missing.OK || missing.FreeBytes != -1 {
		t.Fatalf("missing folder reported healthy: %+v", missing)
	}
}

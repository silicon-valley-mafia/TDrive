package file

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"TDrive/backend/datadir"
)

func TestResumableUploadEligibilityRejectsCacheOwnedSources(t *testing.T) {
	if !resumableUploadEligible(true, false) {
		t.Fatal("ordinary external sources should retain resumable uploads")
	}
	if resumableUploadEligible(true, true) {
		t.Fatal("cache-owned sources must not be reopened by resumable path")
	}
	if resumableUploadEligible(false, false) {
		t.Fatal("a caller that did not request resumable upload must keep it disabled")
	}
}

func TestOpenUploadSourcePinsConfiguredCacheFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an opened cache directory is not supported on Windows")
	}
	base := t.TempDir()
	marker := "selected-volume-token"
	if err := os.WriteFile(filepath.Join(base, datadir.CacheVolumeMarkerName), []byte(marker), 0o600); err != nil {
		t.Fatal(err)
	}
	datadir.SetCustomCache(base, marker)
	t.Cleanup(func() { datadir.SetCache("") })
	cacheDir, err := datadir.CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cacheDir, "photo-backup-desktop", "resource-1", "photo.jpg")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("selected volume"), 0o600); err != nil {
		t.Fatal(err)
	}

	file, cacheOwned, err := openUploadSource(path)
	if err != nil {
		t.Fatalf("open upload source: %v", err)
	}
	if !cacheOwned {
		t.Fatal("cache source was not marked as cache-owned")
	}
	defer file.Close()
	relocated := base + "-opened"
	if err := os.Rename(base, relocated); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, datadir.CacheVolumeMarkerName), []byte(marker), 0o600); err != nil {
		t.Fatal(err)
	}
	replacement := filepath.Join(base, "TDrive", "photo-backup-desktop", "resource-1", "photo.jpg")
	if err := os.MkdirAll(filepath.Dir(replacement), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(replacement, []byte("underlay"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(file)
	if err != nil || string(got) != "selected volume" {
		t.Fatalf("opened upload source = %q err=%v", got, err)
	}
}

func TestOpenUploadSourceFallsBackForExternalPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "external.jpg")
	if err := os.WriteFile(path, []byte("external"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, cacheOwned, err := openUploadSource(path)
	if err != nil {
		t.Fatalf("open external upload source: %v", err)
	}
	if cacheOwned {
		t.Fatal("external source was incorrectly marked as cache-owned")
	}
	defer file.Close()
	got, err := io.ReadAll(file)
	if err != nil || string(got) != "external" {
		t.Fatalf("external upload source = %q err=%v", got, err)
	}
}

func TestCreateTempWithFallbackUsesConfiguredCacheRoot(t *testing.T) {
	cacheBase := t.TempDir()
	datadir.SetCache(cacheBase)
	t.Cleanup(func() { datadir.SetCache("") })

	sourceDir := t.TempDir()
	tmp, err := createTempWithFallback(sourceDir, ".tdrive-test-*")
	if err != nil {
		t.Fatalf("createTempWithFallback: %v", err)
	}
	name := tmp.Name()
	if err := tmp.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}

	wantDir := filepath.Join(cacheBase, "TDrive")
	if gotDir := filepath.Dir(name); gotDir != wantDir {
		t.Fatalf("temporary file directory = %q, want configured cache directory %q", gotDir, wantDir)
	}
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("source directory unexpectedly received cache scratch files: %v", entries)
	}
}

func TestDiscardStagedTempLeavesFileWhenCustomCacheVolumeChanges(t *testing.T) {
	cacheBase := t.TempDir()
	marker := "selected-volume-token"
	markerPath := filepath.Join(cacheBase, datadir.CacheVolumeMarkerName)
	if err := os.WriteFile(markerPath, []byte(marker), 0o600); err != nil {
		t.Fatal(err)
	}
	datadir.SetCustomCache(cacheBase, marker)
	t.Cleanup(func() { datadir.SetCache("") })

	tmp, err := datadir.CreateCacheTemp("tdrive-test-*")
	if err != nil {
		t.Fatalf("create cache temp: %v", err)
	}
	path := tmp.Name()
	if _, err := tmp.WriteString("staged payload"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(markerPath, []byte("replacement-volume-token"), 0o600); err != nil {
		t.Fatal(err)
	}

	discardStagedTemp(tmp)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("staged file was removed after cache volume identity changed: %v", err)
	}
}

func TestDiscardStagedTempRemovesFileWhenCacheIsValid(t *testing.T) {
	cacheBase := t.TempDir()
	datadir.SetCache(cacheBase)
	t.Cleanup(func() { datadir.SetCache("") })

	tmp, err := datadir.CreateCacheTemp("tdrive-test-*")
	if err != nil {
		t.Fatalf("create cache temp: %v", err)
	}
	path := tmp.Name()
	discardStagedTemp(tmp)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("staged file still exists after safe cleanup: %v", err)
	}
}

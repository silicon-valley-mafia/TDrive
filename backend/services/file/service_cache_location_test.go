package file

import (
	"errors"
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

func TestOpenUploadSourceTreatsExternalSymlinkToCacheAsCacheOwned(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks may require elevated privileges on Windows")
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
	target := filepath.Join(cacheDir, "photo-backup-desktop", "resource-1", "photo.jpg")
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("selected cache source"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "photo.jpg")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	file, cacheOwned, err := openUploadSource(link)
	if err != nil {
		t.Fatalf("open symlink to cache source: %v", err)
	}
	defer file.Close()
	if !cacheOwned {
		t.Fatal("symlink resolving into the cache was treated as an external source")
	}
	got, err := io.ReadAll(file)
	if err != nil || string(got) != "selected cache source" {
		t.Fatalf("opened symlink source = %q err=%v", got, err)
	}
}

func TestOpenUploadSourceRejectsCacheSymlinkToOutside(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks may require elevated privileges on Windows")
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
	outside := filepath.Join(t.TempDir(), "outside.jpg")
	if err := os.WriteFile(outside, []byte("outside cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(cacheDir, "photo.jpg")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	file, cacheOwned, err := openUploadSource(link)
	if file != nil {
		_ = file.Close()
		t.Fatal("cache symlink to an outside file unexpectedly opened")
	}
	if err == nil {
		t.Fatal("expected cache symlink to outside file to be rejected")
	}
	if cacheOwned {
		t.Fatal("rejected cache symlink was marked as cache-owned")
	}
}

func TestOpenUploadSourceDoesNotFallBackWhenCachePreferenceIsUntrusted(t *testing.T) {
	for _, tc := range []struct {
		name      string
		configure func()
	}{
		{
			name: "unavailable preference directory",
			configure: func() { datadir.SetCacheUnavailable() },
		},
		{
			name: "untrusted preference marker",
			configure: func() { datadir.SetCustomCache(t.TempDir(), "") },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			datadir.SetCache("")
			t.Cleanup(func() { datadir.SetCache("") })
			path := filepath.Join(t.TempDir(), "existing-external-source.jpg")
			if err := os.WriteFile(path, []byte("source bytes"), 0o600); err != nil {
				t.Fatal(err)
			}
			tc.configure()

			file, cacheOwned, err := openUploadSource(path)
			if file != nil {
				_ = file.Close()
				t.Fatal("upload source fell back to os.Open while cache preference was untrusted")
			}
			if cacheOwned {
				t.Fatal("source without a trusted cache root was marked cache-owned")
			}
			if !errors.Is(err, datadir.ErrCacheUnavailable) {
				t.Fatalf("openUploadSource error = %v, want ErrCacheUnavailable", err)
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != "source bytes" {
				t.Fatalf("existing source changed after rejected open: got %q err=%v", got, err)
			}
		})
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

func TestCreateTempWithFallbackDoesNotUseSourceWhenCachePreferenceIsUnavailable(t *testing.T) {
	datadir.SetCacheUnavailable()
	t.Cleanup(func() { datadir.SetCache("") })
	sourceDir := t.TempDir()

	if _, err := createTempWithFallback(sourceDir, ".tdrive-test-*"); err == nil {
		t.Fatal("expected upload staging to fail while cache preference is unavailable")
	}
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("upload staging bypassed the unavailable cache and used the source directory: %v", entries)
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

	if err := discardStagedTemp(tmp); err == nil {
		t.Fatal("expected staged-file cleanup to fail after cache volume identity changed")
	}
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
	if err := discardStagedTemp(tmp); err != nil {
		t.Fatalf("safe staged-file cleanup: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("staged file still exists after safe cleanup: %v", err)
	}
}

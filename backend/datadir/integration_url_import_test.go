package datadir

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// URL import (PR #3) stages downloads in tdrive-url-import-* directories it
// creates itself. With the configurable cache (PR #2) those go to the
// large-temporary-files folder when one is active, and crash cleanup removes
// leftovers there and in the cache through the pinned roots.

func TestLargeTempDirPrefersTheTemporaryFilesFolder(t *testing.T) {
	useTempDataAndCache(t)
	cacheDir, err := CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := LargeTempDir(); err != nil || got != cacheDir {
		t.Fatalf("without a temporary-files folder LargeTempDir = %q, %v; want the cache %q", got, err, cacheDir)
	}
	staging, err := PrepareStagingBase(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setStagingDir(staging)
	if got, err := LargeTempDir(); err != nil || got != staging {
		t.Fatalf("LargeTempDir = %q, %v; want the temporary-files folder %q", got, err, staging)
	}
	if err := os.RemoveAll(staging); err != nil {
		t.Fatal(err)
	}
	if got, err := LargeTempDir(); err != nil || got != cacheDir {
		t.Fatalf("after the folder vanished LargeTempDir = %q, %v; want the cache %q", got, err, cacheDir)
	}
}

func TestCrashCleanupRemovesURLImportWorkspacesOnly(t *testing.T) {
	useTempDataAndCache(t)
	cacheDir, err := CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	staging, err := PrepareStagingBase(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setStagingDir(staging)
	for _, dir := range []string{cacheDir, staging} {
		writeTestFile(t, filepath.Join(dir, "tdrive-url-import-crashed", "payload.bin"), 8, time.Time{})
		writeTestFile(t, filepath.Join(dir, "tdrive-upload-foreign-directory", "keep.bin"), 8, time.Time{})
		writeTestFile(t, filepath.Join(dir, "unrelated", "keep.bin"), 8, time.Time{})
	}
	if err := CleanupCacheTemps(); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{cacheDir, staging} {
		if _, err := os.Stat(filepath.Join(dir, "tdrive-url-import-crashed")); !os.IsNotExist(err) {
			t.Fatalf("URL import leftover survived in %s: %v", dir, err)
		}
		for _, keep := range []string{"tdrive-upload-foreign-directory", "unrelated"} {
			if _, err := os.Stat(filepath.Join(dir, keep, "keep.bin")); err != nil {
				t.Fatalf("%s/%s was removed: %v", dir, keep, err)
			}
		}
	}
}

func TestURLImportCleanupRespectsAMissingVolume(t *testing.T) {
	useTempDataAndCache(t)
	base := t.TempDir()
	useCustomVolume(t, base, "url-import-volume")
	cacheDir, err := CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	leftover := filepath.Join(cacheDir, "tdrive-url-import-crashed", "payload.bin")
	writeTestFile(t, leftover, 8, time.Time{})
	if err := os.Remove(filepath.Join(base, CacheVolumeMarkerName)); err != nil {
		t.Fatal(err)
	}
	if err := CleanupCacheTemps(); err == nil {
		t.Fatal("cleanup ran on a volume that could not be confirmed")
	}
	if _, err := os.Stat(leftover); err != nil {
		t.Fatalf("URL import leftover removed from an unconfirmed volume: %v", err)
	}
}

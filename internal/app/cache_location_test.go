package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"TDrive/backend/datadir"
)

func isolateCacheLocationConfig(t *testing.T) {
	t.Helper()
	dataRoot := t.TempDir()
	datadir.Set(dataRoot)
	datadir.SetCache("")
	t.Cleanup(func() {
		datadir.Set("")
		datadir.SetCache("")
	})
}

func canonicalTestPath(t *testing.T, path string) string {
	t.Helper()
	absolute, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("resolve test path %q: %v", path, err)
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		t.Fatalf("canonicalize test path %q: %v", path, err)
	}
	return resolved
}

func TestValidateCacheBaseCreatesPrivateTDriveDirectory(t *testing.T) {
	isolateCacheLocationConfig(t)
	base := t.TempDir()

	gotBase, gotDirectory, err := validateCacheBase(base)
	if err != nil {
		t.Fatal(err)
	}
	if want := canonicalTestPath(t, base); gotBase != want {
		t.Fatalf("base = %q, want canonical path %q", gotBase, want)
	}
	wantDirectory := canonicalTestPath(t, filepath.Join(base, "TDrive"))
	if gotDirectory != wantDirectory {
		t.Fatalf("directory = %q, want canonical path %q", gotDirectory, wantDirectory)
	}
	info, err := os.Stat(gotDirectory)
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Fatalf("cache path %q is not a directory", gotDirectory)
	}
	entries, err := os.ReadDir(gotDirectory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("cache validation left probe files behind: %v", entries)
	}
}

func TestValidateCacheBasePreservesWhitespaceInPath(t *testing.T) {
	isolateCacheLocationConfig(t)
	base := filepath.Join(t.TempDir(), " cache-volume")
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}

	gotBase, _, err := validateCacheBase(base)
	if err != nil {
		t.Fatal(err)
	}
	if want := canonicalTestPath(t, base); gotBase != want {
		t.Fatalf("cache base = %q, want canonical path preserving whitespace %q", gotBase, want)
	}
}

func TestValidateCacheBaseRejectsPersistentDataOverlap(t *testing.T) {
	isolateCacheLocationConfig(t)
	dataDirectory, err := datadir.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := validateCacheBase(dataDirectory); err == nil {
		t.Fatal("expected cache location overlapping persistent data to be rejected")
	}
}

func TestValidateCacheBaseRejectsCacheSymlinkIntoPersistentData(t *testing.T) {
	isolateCacheLocationConfig(t)
	if runtime.GOOS == "windows" {
		t.Skip("creating directory symlinks may require elevated privileges on Windows")
	}

	dataDirectory, err := datadir.Dir()
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	cachePath := filepath.Join(base, "TDrive")
	if err := os.Symlink(dataDirectory, cachePath); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}

	if _, _, err := validateCacheBase(base); err == nil {
		t.Fatal("expected cache symlink into persistent data to be rejected")
	}
}

func TestThumbnailCacheDoesNotFallbackWhenConfiguredDriveIsUnavailable(t *testing.T) {
	isolateCacheLocationConfig(t)
	blockedBase := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blockedBase, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	datadir.SetCache(blockedBase)

	if got := thumbnailCacheDir(); got != "" {
		t.Fatalf("thumbnail cache fallback = %q, want disabled cache", got)
	}
}

func TestCacheLocationDirectoriesAndPreferenceArePrivate(t *testing.T) {
	isolateCacheLocationConfig(t)
	base := t.TempDir()
	gotBase, directory, err := validateCacheBase(base)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveCacheLocation(gotBase); err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" {
		cacheInfo, err := os.Stat(directory)
		if err != nil {
			t.Fatal(err)
		}
		if got := cacheInfo.Mode().Perm(); got != 0o700 {
			t.Fatalf("cache directory mode = %04o, want 0700", got)
		}

		configDir, err := datadir.Dir()
		if err != nil {
			t.Fatal(err)
		}
		configInfo, err := os.Stat(filepath.Join(configDir, cacheLocationConfigName))
		if err != nil {
			t.Fatal(err)
		}
		if got := configInfo.Mode().Perm(); got != 0o600 {
			t.Fatalf("cache preference mode = %04o, want 0600", got)
		}
	}
}

func TestLoadCacheLocationAppliesSavedBase(t *testing.T) {
	isolateCacheLocationConfig(t)
	base := t.TempDir()
	if err := saveCacheLocation(base); err != nil {
		t.Fatal(err)
	}
	datadir.SetCache("")

	if err := loadCacheLocation(); err != nil {
		t.Fatal(err)
	}
	wantBase := canonicalTestPath(t, base)
	if got := datadir.CacheBase(); got != wantBase {
		t.Fatalf("cache base = %q, want canonical path %q", got, wantBase)
	}
	gotDirectory, err := datadir.CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := canonicalTestPath(t, filepath.Join(base, "TDrive")); gotDirectory != want {
		t.Fatalf("cache directory = %q, want canonical path %q", gotDirectory, want)
	}
}

func TestLoadCacheLocationRejectsPersistentDataOverlap(t *testing.T) {
	isolateCacheLocationConfig(t)
	dataDirectory, err := datadir.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := saveCacheLocation(dataDirectory); err != nil {
		t.Fatal(err)
	}

	if err := loadCacheLocation(); err == nil {
		t.Fatal("expected persisted cache location overlapping app data to be rejected")
	}
	if got := datadir.CacheBase(); got != "" {
		t.Fatalf("unsafe cache override was activated: %q", got)
	}
}

func TestLoadCacheLocationRejectsCacheSymlinkIntoPersistentData(t *testing.T) {
	isolateCacheLocationConfig(t)
	if runtime.GOOS == "windows" {
		t.Skip("creating directory symlinks may require elevated privileges on Windows")
	}
	dataDirectory, err := datadir.Dir()
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	if err := os.Symlink(dataDirectory, filepath.Join(base, "TDrive")); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	if err := saveCacheLocation(base); err != nil {
		t.Fatal(err)
	}

	if err := loadCacheLocation(); err == nil {
		t.Fatal("expected persisted cache symlink into app data to be rejected")
	}
	if got := datadir.CacheBase(); got != "" {
		t.Fatalf("unsafe cache override was activated: %q", got)
	}
}

func TestLoadCacheLocationKeepsOverrideWhenCacheSubdirectoryIsUnwritable(t *testing.T) {
	isolateCacheLocationConfig(t)
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "TDrive"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := saveCacheLocation(base); err != nil {
		t.Fatal(err)
	}

	if err := loadCacheLocation(); err == nil {
		t.Fatal("expected cache subdirectory creation to fail")
	}
	if got, err := filepath.Abs(base); err != nil {
		t.Fatal(err)
	} else if datadir.CacheBase() != got {
		t.Fatalf("cache base = %q, want retained override %q", datadir.CacheBase(), got)
	}
	if _, err := datadir.CacheDir(); err == nil {
		t.Fatal("cache operations should fail rather than fall back when the selected cache is unusable")
	}
}

func TestLoadCacheLocationRejectsUnavailableSavedBase(t *testing.T) {
	isolateCacheLocationConfig(t)
	missing := filepath.Join(t.TempDir(), "drive-not-mounted")
	if err := saveCacheLocation(missing); err != nil {
		t.Fatal(err)
	}
	datadir.SetCache("")

	if err := loadCacheLocation(); err == nil {
		t.Fatal("expected unavailable configured cache location to fail")
	}
	if got, err := filepath.Abs(missing); err != nil {
		t.Fatal(err)
	} else if datadir.CacheBase() != got {
		t.Fatalf("unavailable cache base = %q, want retained override %q", datadir.CacheBase(), got)
	}
	if _, err := datadir.CacheDir(); err == nil {
		t.Fatal("expected cache operations to fail while the selected volume is unavailable")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("unavailable cache root was recreated: %v", err)
	}
}

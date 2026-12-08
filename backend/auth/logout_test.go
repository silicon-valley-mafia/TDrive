package auth

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"TDrive/backend/datadir"
)

func TestClearUserData(t *testing.T) {
	t.Run("soft keeps everything but session", func(t *testing.T) {
		dir := setupConfigDir(t, "session.json", "config.json", "tdrive.db", "imp_config.json", "photo-backup.db", "photo-backup.db-wal", "photo-backup.db-shm")
		if err := ClearUserData(LogoutSoft); err != nil {
			t.Fatalf("ClearUserData: %v", err)
		}
		assertGone(t, dir, "session.json")
		assertPresent(t, dir, "config.json", "tdrive.db", "imp_config.json", "photo-backup.db", "photo-backup.db-wal", "photo-backup.db-shm")
	})

	t.Run("full removes all user-scoped files", func(t *testing.T) {
		dir := setupConfigDir(t, "session.json", "config.json", "tdrive.db", "imp_config.json", "photo-backup.db", "photo-backup.db-wal", "photo-backup.db-shm")
		cacheDir := setupThumbnailCache(t)
		cacheRoot := filepath.Dir(cacheDir)
		stagingRoots := []string{filepath.Join(cacheRoot, "photo-backup-stage"), filepath.Join(cacheRoot, "photo-backup-desktop")}
		nativeCache, err := os.UserCacheDir()
		if err != nil {
			t.Fatal(err)
		}
		nativePhotoStage := filepath.Join(nativeCache, "TDrivePhotoBackup")
		if runtime.GOOS == "ios" {
			stagingRoots = append(stagingRoots, nativePhotoStage)
		} else {
			// Only the iOS native bridge owns this system-cache directory. A
			// desktop full logout must not remove a same-named directory from
			// %LOCALAPPDATA% or another OS cache root.
			if err := os.MkdirAll(nativePhotoStage, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(nativePhotoStage, "keep.jpg"), []byte("not ours on desktop"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		for _, root := range stagingRoots {
			if err := os.MkdirAll(root, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "original.jpg"), []byte("private staged photo"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		for _, name := range []string{"tdrive-upload-crash", "tdrive-enc-crash", ".tdrive-upload-part-crash", "tdrive-mountdav-put-crash"} {
			if err := os.WriteFile(filepath.Join(cacheRoot, name), []byte("plaintext"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(cacheRoot, "keep.cache"), []byte("unrelated"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := ClearUserData(LogoutFull); err != nil {
			t.Fatalf("ClearUserData: %v", err)
		}
		assertGone(t, dir, "session.json", "config.json", "tdrive.db", "imp_config.json", "photo-backup.db", "photo-backup.db-wal", "photo-backup.db-shm")
		if _, err := os.Stat(cacheDir); !os.IsNotExist(err) {
			t.Fatalf("thumbnail cache still exists (err=%v)", err)
		}
		assertGone(t, cacheRoot, "tdrive-upload-crash", "tdrive-enc-crash", ".tdrive-upload-part-crash", "tdrive-mountdav-put-crash")
		assertPresent(t, cacheRoot, "keep.cache")
		for _, root := range stagingRoots {
			if _, err := os.Stat(root); !os.IsNotExist(err) {
				t.Errorf("native staging survives full logout: %s, %v", root, err)
			}
		}
		if runtime.GOOS != "ios" {
			if _, err := os.Stat(filepath.Join(nativePhotoStage, "keep.jpg")); err != nil {
				t.Errorf("desktop full logout removed an unrelated system-cache directory: %v", err)
			}
		}
	})

	t.Run("full logout completes when the selected cache volume is unavailable", func(t *testing.T) {
		dir := setupConfigDir(t, "session.json", "config.json", "tdrive.db", "imp_config.json")
		selected := filepath.Join(t.TempDir(), "removed-cache-volume")
		if err := os.MkdirAll(selected, 0o700); err != nil {
			t.Fatal(err)
		}
		marker := "selected-volume-token"
		if err := os.WriteFile(filepath.Join(selected, datadir.CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(selected, "TDrive", "thumbnails"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(selected, "TDrive", "thumbnails", "private.bin"), []byte("private"), 0o600); err != nil {
			t.Fatal(err)
		}
		// This subtest intentionally poisons the selected volume after logout.
		// Restore the package's default data/cache overrides for subsequent tests.
		t.Cleanup(func() {
			datadir.Set("")
			datadir.SetCache("")
		})
		datadir.SetCustomCache(selected, marker)
		if err := os.RemoveAll(selected); err != nil {
			t.Fatal(err)
		}

		if err := ClearUserData(LogoutFull); err != nil {
			t.Fatalf("full logout must complete despite unavailable cache volume: %v", err)
		}
		assertGone(t, dir, "session.json", "config.json", "tdrive.db", "imp_config.json")
		if !datadir.CustomCacheConfigured() {
			t.Fatal("logout unexpectedly reset the missing custom cache preference")
		}
	})

	t.Run("idempotent on missing files", func(t *testing.T) {
		setupConfigDir(t)
		if err := ClearUserData(LogoutFull); err != nil {
			t.Fatalf("first call: %v", err)
		}
		if err := ClearUserData(LogoutFull); err != nil {
			t.Fatalf("second call: %v", err)
		}
	})

	t.Run("rejects unknown mode", func(t *testing.T) {
		setupConfigDir(t)
		if err := ClearUserData("nuke"); err == nil {
			t.Fatal("expected error for unknown mode")
		}
	})

	t.Run("preserves unrelated files", func(t *testing.T) {
		dir := setupConfigDir(t, "session.json", "user_notes.txt")
		if err := ClearUserData(LogoutFull); err != nil {
			t.Fatalf("ClearUserData: %v", err)
		}
		assertPresent(t, dir, "user_notes.txt")
	})
}

func setupThumbnailCache(t *testing.T) string {
	t.Helper()
	cacheRoot, err := datadir.CacheDir()
	if err != nil {
		t.Fatalf("CacheDir: %v", err)
	}
	dir := filepath.Join(cacheRoot, "thumbnails")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cached.bin"), []byte("ciphertext"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// setupConfigDir points os.UserConfigDir at a fresh temp directory and
// seeds the given files inside its TDrive subfolder. Returns the TDrive
// dir itself. It also supplies separate cache roots so production's data/cache
// overlap guard remains active during logout tests.
func setupConfigDir(t *testing.T, files ...string) string {
	t.Helper()
	dataRoot := t.TempDir()
	cacheRoot := t.TempDir()

	// Keep persistent data and disposable cache roots distinct. Windows reads
	// %AppData% for UserConfigDir and %LocalAppData% for UserCacheDir; pointing
	// both at one fixture would now (correctly) trip the production overlap
	// guard instead of exercising logout behavior.
	t.Setenv("XDG_CONFIG_HOME", dataRoot)
	t.Setenv("XDG_CACHE_HOME", cacheRoot)
	t.Setenv("HOME", dataRoot)
	t.Setenv("APPDATA", dataRoot)
	t.Setenv("LOCALAPPDATA", cacheRoot)

	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("UserConfigDir: %v", err)
	}
	tdriveDir := filepath.Join(base, "TDrive")
	if err := os.MkdirAll(tdriveDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(tdriveDir, name), []byte("x"), 0o644); err != nil {
			t.Fatalf("seed %s: %v", name, err)
		}
	}
	return tdriveDir
}

func assertGone(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s still exists (err=%v)", name, err)
		}
	}
}

func assertPresent(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s missing: %v", name, err)
		}
	}
}

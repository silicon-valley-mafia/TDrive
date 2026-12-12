package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"TDrive/backend/datadir"
)

func TestUseDefaultCacheLocationRemovesPreferenceWhenCacheIsUnavailable(t *testing.T) {
	isolateCacheLocationConfig(t)
	base := t.TempDir()
	saveTestCacheLocation(t, base)
	if err := loadCacheLocation(); err != nil {
		t.Fatalf("load selected cache location: %v", err)
	}

	cacheDirectory := filepath.Join(base, "TDrive")
	if err := os.MkdirAll(cacheDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	staleEntry := filepath.Join(cacheDirectory, "stale-cache-entry")
	if err := os.WriteFile(staleEntry, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}

	configDir, err := datadir.Dir()
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(configDir, cacheLocationConfigName)
	datadir.SetCacheUnavailable()

	if err := (&App{}).UseDefaultCacheLocation(); err != nil {
		t.Fatalf("reset unavailable cache location: %v", err)
	}
	if _, err := os.Lstat(configPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache preference still exists after reset: %v", err)
	}

	// A fresh process can load the default and consume the marker-pinned cleanup
	// record that was created while the current process had no usable cache.
	datadir.SetCache("")
	if err := datadir.LoadCustomCacheLocation(); err != nil {
		t.Fatalf("load default cache location after reset: %v", err)
	}
	if datadir.CustomCacheConfigured() {
		t.Fatal("custom cache remains configured after unavailable-volume reset")
	}
	if _, err := os.Lstat(staleEntry); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale entry under previous cache root remains after deferred cleanup: %v", err)
	}
}

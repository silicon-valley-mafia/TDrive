package file

import (
	"os"
	"path/filepath"
	"testing"

	"TDrive/backend/datadir"
)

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

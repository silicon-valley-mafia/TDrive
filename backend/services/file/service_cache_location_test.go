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

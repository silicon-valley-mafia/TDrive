package daemon

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"

	"TDrive/backend/memorylimit"
)

func TestApplyMemoryLimitPreferenceUsesSharedPersistedAutoSetting(t *testing.T) {
	dataDir := t.TempDir()
	path := filepath.Join(dataDir, memorylimit.PreferenceFileName)
	if err := os.WriteFile(path, []byte(`{"mode":"auto"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	previous := debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(previous)

	effective, err := applyMemoryLimitPreference(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if effective.EffectiveMiB == 0 {
		t.Fatalf("daemon effective memory limit = %+v, want a positive limit", effective)
	}
	got := debug.SetMemoryLimit(-1)
	debug.SetMemoryLimit(got)
	want := int64(effective.EffectiveMiB * memorylimit.MiB)
	if got != want {
		t.Fatalf("daemon Go soft memory limit = %d bytes, want %d", got, want)
	}
}

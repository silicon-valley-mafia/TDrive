package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"TDrive/backend/datadir"
	"TDrive/backend/memorylimit"
)

func withPhysicalMemory(t *testing.T, bytes uint64, queryErr error) {
	t.Helper()
	original := detectPhysicalMemory
	detectPhysicalMemory = func() (uint64, error) { return bytes, queryErr }
	t.Cleanup(func() { detectPhysicalMemory = original })
}

func TestMemoryLimitPreferencePersistsAcrossAppInstances(t *testing.T) {
	datadir.Set(t.TempDir())
	t.Cleanup(func() { datadir.Set("") })
	withPhysicalMemory(t, 8*1024*memorylimit.MiB, nil)

	first := &App{}
	initial, err := first.GetMemoryLimit()
	if err != nil {
		t.Fatal(err)
	}
	if initial.Preference.Mode != memorylimit.ModeAuto || initial.EffectiveMiB != 819 {
		t.Fatalf("initial memory limit = %+v, want Auto at 819 MiB", initial)
	}

	want := memorylimit.Preference{Mode: memorylimit.ModeCustom, CustomMiB: 768}
	saved, err := first.SetMemoryLimit(want)
	if err != nil {
		t.Fatal(err)
	}
	if saved.EffectiveMiB != want.CustomMiB {
		t.Fatalf("saved effective limit = %d, want %d", saved.EffectiveMiB, want.CustomMiB)
	}

	got, err := (&App{}).GetMemoryLimit()
	if err != nil {
		t.Fatal(err)
	}
	if got.Preference != want || got.EffectiveMiB != want.CustomMiB {
		t.Fatalf("restored memory limit = %+v, want preference %+v", got, want)
	}
}

func TestSetMemoryLimitRejectsInvalidCustomValueWithoutReplacingPreference(t *testing.T) {
	datadir.Set(t.TempDir())
	t.Cleanup(func() { datadir.Set("") })
	withPhysicalMemory(t, 1024*memorylimit.MiB, nil)

	app := &App{}
	valid := memorylimit.Preference{Mode: memorylimit.ModeCustom, CustomMiB: 128}
	if _, err := app.SetMemoryLimit(valid); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SetMemoryLimit(memorylimit.Preference{Mode: memorylimit.ModeCustom, CustomMiB: 154}); !errors.Is(err, memorylimit.ErrCustomAboveMax) {
		t.Fatalf("invalid custom value error = %v, want %v", err, memorylimit.ErrCustomAboveMax)
	}
	got, err := app.GetMemoryLimit()
	if err != nil {
		t.Fatal(err)
	}
	if got.Preference != valid {
		t.Fatalf("invalid update replaced persisted preference: %+v", got.Preference)
	}
}

func TestGetMemoryLimitUsesSafeFallbackWhenPhysicalRAMCannotBeRead(t *testing.T) {
	datadir.Set(t.TempDir())
	t.Cleanup(func() { datadir.Set("") })
	withPhysicalMemory(t, 0, errors.New("sysctl denied"))

	got, err := (&App{}).GetMemoryLimit()
	if err != nil {
		t.Fatal(err)
	}
	if got.RAMKnown || got.EffectiveMiB == 0 || got.MaxMiB == 0 || got.Reason == "" {
		t.Fatalf("memory detection fallback = %+v", got)
	}
}

func TestLoadMemoryLimitPreferenceRejectsSymlinkAndTrailingJSON(t *testing.T) {
	dir := t.TempDir()
	datadir.Set(dir)
	t.Cleanup(func() { datadir.Set("") })
	target := filepath.Join(dir, "target.json")
	if err := os.WriteFile(target, []byte("{\"mode\":\"auto\"}"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, memoryLimitPreferenceFilename)
	if err := os.Symlink(target, path); err == nil {
		if _, err := loadMemoryLimitPreference(); err == nil {
			t.Fatal("accepted symlinked memory preference")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, []byte("{\"mode\":\"auto\"} {\"mode\":\"high\"}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadMemoryLimitPreference(); err == nil {
		t.Fatal("accepted trailing JSON value")
	}
	if err := os.WriteFile(path, []byte("{\"mode\":\"auto\"} trailing bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadMemoryLimitPreference(); err == nil {
		t.Fatal("accepted malformed trailing bytes")
	}
}

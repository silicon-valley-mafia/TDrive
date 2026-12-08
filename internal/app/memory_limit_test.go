package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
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
	dataDir, err := datadir.Dir()
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dataDir, "target.json")
	if err := os.WriteFile(target, []byte("{\"mode\":\"auto\"}"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dataDir, memoryLimitPreferenceFilename)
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
	if err := os.WriteFile(path, make([]byte, (4<<10)+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadMemoryLimitPreference(); err == nil {
		t.Fatal("accepted oversized memory preference")
	}
}



func TestReadPreferenceRejectsSymlinkedPreference(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.json")
	if err := os.WriteFile(target, []byte(`{"mode":"auto"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, memorylimit.PreferenceFileName)
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := memorylimit.ReadPreference(path); err == nil {
		t.Fatal("accepted symlinked memory preference")
	}
}

func TestSetMemoryLimitAppliesToCurrentGoProcess(t *testing.T) {
	datadir.Set(t.TempDir())
	t.Cleanup(func() { datadir.Set("") })
	withPhysicalMemory(t, 8*1024*memorylimit.MiB, nil)
	previous := debug.SetMemoryLimit(-1)
	t.Cleanup(func() { debug.SetMemoryLimit(previous) })
	if _, err := (&App{}).SetMemoryLimit(memorylimit.Preference{Mode: memorylimit.ModeCustom, CustomMiB: 256}); err != nil {
		t.Fatal(err)
	}
	got := debug.SetMemoryLimit(-1)
	debug.SetMemoryLimit(got)
	want := int64(256 * memorylimit.MiB)
	if got != want {
		t.Fatalf("Go soft memory limit = %d bytes, want %d", got, want)
	}
}

func TestSaveMemoryLimitPreferenceUsesPrivateModeAndPreservesOldFileOnReplaceFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits are not exposed by Windows")
	}
	dir := t.TempDir()
	datadir.Set(dir)
	t.Cleanup(func() { datadir.Set("") })
	dataDir, err := datadir.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := saveMemoryLimitPreference(memorylimit.Preference{Mode: memorylimit.ModeAuto}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dataDir, memoryLimitPreferenceFilename)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("memory preference mode = %04o, want 0600", info.Mode().Perm())
	}
	previous := []byte("{\"mode\":\"auto\"}\n")
	if err := os.WriteFile(path, previous, 0o600); err != nil {
		t.Fatal(err)
	}
	replace := replaceMemoryLimitPreferenceFile
	replaceMemoryLimitPreferenceFile = func(string, string) error { return errors.New("injected replace failure") }
	t.Cleanup(func() { replaceMemoryLimitPreferenceFile = replace })
	if err := saveMemoryLimitPreference(memorylimit.Preference{Mode: memorylimit.ModeHigh}); err == nil {
		t.Fatal("expected atomic replacement failure")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(previous) {
		t.Fatalf("existing preference changed on failed replacement: %q", got)
	}
}

func TestGetMemoryLimitUsesAutoWhenSavedPreferenceIsMalformed(t *testing.T) {
	dir := t.TempDir()
	datadir.Set(dir)
	t.Cleanup(func() { datadir.Set("") })
	dataDir, err := datadir.Dir()
	if err != nil {
		t.Fatal(err)
	}
	withPhysicalMemory(t, 8*1024*memorylimit.MiB, nil)

	if err := os.WriteFile(filepath.Join(dataDir, memoryLimitPreferenceFilename), []byte("{\"mode\":"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := (&App{}).GetMemoryLimit()
	if err != nil {
		t.Fatal(err)
	}
	if got.Preference.Mode != memorylimit.ModeAuto || got.EffectiveMiB != 819 {
		t.Fatalf("malformed preference result = %+v, want Auto at 819 MiB", got)
	}
	if !strings.Contains(got.Reason, "invalid saved preference") {
		t.Fatalf("fallback reason = %q, want malformed-preference notice", got.Reason)
	}
}

func TestApplyMemoryLimitPreferenceAppliesSavedSettingForGUIStartup(t *testing.T) {
	datadir.Set(t.TempDir())
	t.Cleanup(func() { datadir.Set("") })
	withPhysicalMemory(t, 8*1024*memorylimit.MiB, nil)

	previous := debug.SetMemoryLimit(-1)
	t.Cleanup(func() { debug.SetMemoryLimit(previous) })

	if err := saveMemoryLimitPreference(memorylimit.Preference{Mode: memorylimit.ModeCustom, CustomMiB: 256}); err != nil {
		t.Fatal(err)
	}
	if err := applyMemoryLimitPreference(false); err != nil {
		t.Fatal(err)
	}
	got := debug.SetMemoryLimit(-1)
	debug.SetMemoryLimit(got)
	want := int64(256 * memorylimit.MiB)
	if got != want {
		t.Fatalf("GUI startup Go soft memory limit = %d bytes, want %d", got, want)
	}
}

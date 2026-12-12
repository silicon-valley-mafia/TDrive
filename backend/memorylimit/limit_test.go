package memorylimit

import (
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

func TestCalculateAutoUsesPlatformShareAndClamp(t *testing.T) {
	eightGiB := uint64(8 * 1024) * MiB
	tests := []struct {
		name       string
		mobile     bool
		wantMax    uint64
		wantActive uint64
	}{
		{name: "desktop", wantMax: 1228, wantActive: 819},
		{name: "mobile", mobile: true, wantMax: 512, wantActive: 409},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := Calculate(Preference{Mode: ModeAuto}, eightGiB, test.mobile)
			if err != nil {
				t.Fatal(err)
			}
			if got.EffectiveMiB != test.wantActive || got.MaxMiB != test.wantMax {
				t.Fatalf("effective/max = %d/%d MiB, want %d/%d MiB", got.EffectiveMiB, got.MaxMiB, test.wantActive, test.wantMax)
			}
		})
	}
}

func TestCalculateAutoAndPresetsOnLowRAM(t *testing.T) {
	oneGiB := uint64(1024) * MiB
	desktop, err := Calculate(Preference{Mode: ModeAuto}, oneGiB, false)
	if err != nil {
		t.Fatal(err)
	}
	if desktop.EffectiveMiB != 128 || desktop.MaxMiB != 153 {
		t.Fatalf("desktop low-RAM effective/max = %d/%d, want 128/153", desktop.EffectiveMiB, desktop.MaxMiB)
	}
	high, err := Calculate(Preference{Mode: ModeHigh}, oneGiB, false)
	if err != nil {
		t.Fatal(err)
	}
	if high.EffectiveMiB != high.MaxMiB {
		t.Fatalf("high preset = %d, want clamp to max %d", high.EffectiveMiB, high.MaxMiB)
	}
	mobile, err := Calculate(Preference{Mode: ModeAuto}, oneGiB, true)
	if err != nil {
		t.Fatal(err)
	}
	if mobile.EffectiveMiB != 64 || mobile.MaxMiB != 81 {
		t.Fatalf("mobile low-RAM effective/max = %d/%d, want 64/81", mobile.EffectiveMiB, mobile.MaxMiB)
	}
}

func TestCalculateCustomFloorAndCeiling(t *testing.T) {
	oneGiB := uint64(1024) * MiB
	for _, test := range []struct {
		name    string
		pref    Preference
		mobile  bool
		wantErr error
		want    uint64
	}{
		{name: "desktop floor accepted", pref: Preference{Mode: ModeCustom, CustomMiB: 128}, want: 128},
		{name: "desktop below floor rejected", pref: Preference{Mode: ModeCustom, CustomMiB: 127}, wantErr: ErrCustomBelowFloor},
		{name: "desktop ceiling accepted", pref: Preference{Mode: ModeCustom, CustomMiB: 153}, want: 153},
		{name: "desktop above ceiling rejected", pref: Preference{Mode: ModeCustom, CustomMiB: 154}, wantErr: ErrCustomAboveMax},
		{name: "mobile floor accepted", pref: Preference{Mode: ModeCustom, CustomMiB: 64}, mobile: true, want: 64},
		{name: "mobile below floor rejected", pref: Preference{Mode: ModeCustom, CustomMiB: 63}, mobile: true, wantErr: ErrCustomBelowFloor},
		{name: "mobile ceiling accepted", pref: Preference{Mode: ModeCustom, CustomMiB: 81}, mobile: true, want: 81},
		{name: "mobile above ceiling rejected", pref: Preference{Mode: ModeCustom, CustomMiB: 82}, mobile: true, wantErr: ErrCustomAboveMax},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := Calculate(test.pref, oneGiB, test.mobile)
			if test.wantErr != nil {
				if !errors.Is(err, test.wantErr) {
					t.Fatalf("error = %v, want %v", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.EffectiveMiB != test.want {
				t.Fatalf("effective = %d, want %d", got.EffectiveMiB, test.want)
			}
		})
	}
}

func TestCalculateUnknownRAMUsesSafeDefault(t *testing.T) {
	for _, test := range []struct {
		mobile bool
		want   uint64
	}{
		{want: desktopFallbackMiB},
		{mobile: true, want: mobileFallbackMiB},
	} {
		got, err := Calculate(Preference{Mode: ModeAuto}, 0, test.mobile)
		if err != nil {
			t.Fatal(err)
		}
		if got.RAMKnown || got.MaxMiB != test.want || got.EffectiveMiB != test.want || got.MinimumCustomMiB != 0 {
			t.Fatalf("unknown RAM result = %+v, want fallback %d MiB and no Custom", got, test.want)
		}
		if _, err := Calculate(Preference{Mode: ModeCustom, CustomMiB: test.want}, 0, test.mobile); !errors.Is(err, ErrCustomUnavailable) {
			t.Errorf("Custom with unknown RAM error = %v, want ErrCustomUnavailable", err)
		}
	}
}

func TestCalculateRejectsUnknownModeAndCustomUnavailable(t *testing.T) {
	if _, err := Calculate(Preference{Mode: "extreme"}, 8*1024*MiB, false); !errors.Is(err, ErrInvalidMode) {
		t.Fatalf("unknown mode error = %v", err)
	}
	if _, err := Calculate(Preference{Mode: ModeCustom, CustomMiB: 64}, 512*MiB, false); !errors.Is(err, ErrCustomUnavailable) {
		t.Fatalf("custom on sub-floor device error = %v", err)
	}
}

func TestCalculateUsesFallbackForZeroPhysicalRAM(t *testing.T) {
	got, err := Calculate(Preference{}, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Reason == "" || got.EffectiveMiB != desktopFallbackMiB {
		t.Fatalf("fallback = %+v", got)
	}
}


func TestMobileMaximumIsHardCappedAt512MiB(t *testing.T) {
	got, err := Calculate(Preference{Mode: ModeAuto}, 8*1024*MiB, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.MaxMiB != 512 {
		t.Fatalf("mobile Max = %d MiB, want platform cap 512 MiB", got.MaxMiB)
	}
	if _, err := Calculate(Preference{Mode: ModeCustom, CustomMiB: 513}, 8*1024*MiB, true); !errors.Is(err, ErrCustomAboveMax) {
		t.Fatalf("mobile Custom 513 MiB error = %v, want ErrCustomAboveMax", err)
	}
}

func TestApplySetsValidatedGoSoftMemoryLimitAndTransientBudget(t *testing.T) {
	previous := debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(previous)
	previousBudget := ProcessBudget().Limit()
	defer ProcessBudget().SetLimit(previousBudget)

	const effective = uint64(192)
	want := int64(effective * MiB)
	Apply(Effective{EffectiveMiB: effective})
	got := debug.SetMemoryLimit(-1)
	debug.SetMemoryLimit(got)
	if got != want {
		t.Fatalf("Go soft memory limit = %d bytes, want %d", got, want)
	}
	if got, want := ProcessBudget().Limit(), percentage(effective*MiB, 70); got != want {
		t.Fatalf("transient budget = %d bytes, want 70%% of effective limit (%d)", got, want)
	}
	Apply(Effective{EffectiveMiB: 0})
	got = debug.SetMemoryLimit(-1)
	debug.SetMemoryLimit(got)
	if got != want {
		t.Fatalf("zero effective setting changed Go soft limit to %d, want %d", got, want)
	}
	if got, want := ProcessBudget().Limit(), percentage(effective*MiB, 70); got != want {
		t.Fatalf("zero effective setting changed transient budget to %d, want %d", got, want)
	}
}


func TestReadPreferenceDefaultsToAutoAndRejectsNonObjects(t *testing.T) {
	path := filepath.Join(t.TempDir(), PreferenceFileName)
	got, err := ReadPreference(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode != ModeAuto {
		t.Fatalf("missing preference = %+v, want Auto", got)
	}

	for _, test := range []struct {
		name    string
		payload string
	}{
		{name: "empty", payload: ""},
		{name: "null", payload: "null"},
		{name: "array", payload: "[]"},
		{name: "trailing value", payload: "{\"mode\":\"auto\"} []"},
		{name: "malformed trailing bytes", payload: "{\"mode\":\"auto\"} trailing"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(test.payload), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadPreference(path); err == nil {
				t.Fatalf("accepted invalid preference payload %q", test.payload)
			}
		})
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPreference(path); err == nil {
		t.Fatal("accepted a directory as a memory preference file")
	}
}

func TestReadPreferenceLoadsCustomMebibytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), PreferenceFileName)
	if err := os.WriteFile(path, []byte("{\"mode\":\"custom\",\"custom_mib\":256}"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadPreference(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode != ModeCustom || got.CustomMiB != 256 {
		t.Fatalf("preference = %+v, want Custom 256 MiB", got)
	}
}

func TestCalculateSaturatesExtremePhysicalMemoryWithoutOverflow(t *testing.T) {
	got, err := Calculate(Preference{Mode: ModeAuto}, ^uint64(0), false)
	if err != nil {
		t.Fatal(err)
	}
	if got.MaxMiB != desktopAbsoluteMax || got.EffectiveMiB != desktopAbsoluteMax {
		t.Fatalf("extreme RAM result = %+v, want Max and Auto capped at %d MiB", got, desktopAbsoluteMax)
	}
}

package memorylimit

import (
	"errors"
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
		{name: "mobile", mobile: true, wantMax: 655, wantActive: 409},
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
		if got.RAMKnown || got.MaxMiB != test.want || got.EffectiveMiB != test.want {
			t.Fatalf("unknown RAM result = %+v, want fallback %d MiB", got, test.want)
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

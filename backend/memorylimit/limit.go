// Package memorylimit computes a bounded, platform-aware memory preference.
// It does not itself reserve memory; consumers use the process memory budget.
package memorylimit

import (
	"errors"
	"fmt"
)

const MiB uint64 = 1 << 20

type Mode string

const (
	ModeAuto     Mode = "auto"
	ModeLow      Mode = "low"
	ModeBalanced Mode = "balanced"
	ModeHigh     Mode = "high"
	ModeCustom   Mode = "custom"
)

var (
	ErrInvalidMode      = errors.New("invalid memory-limit mode")
	ErrCustomBelowFloor = errors.New("custom memory limit is below the minimum")
	ErrCustomAboveMax   = errors.New("custom memory limit exceeds the device maximum")
	ErrCustomUnavailable = errors.New("custom memory limit is unavailable on this device")
)

type Preference struct {
	Mode      Mode   `json:"mode"`
	CustomMiB uint64 `json:"custom_mib,omitempty"`
}

type Effective struct {
	Preference  Preference `json:"preference"`
	PhysicalMiB uint64     `json:"physical_mib"`
	EffectiveMiB uint64    `json:"effective_mib"`
	MaxMiB      uint64     `json:"max_mib"`
	MinimumCustomMiB uint64 `json:"minimum_custom_mib"`
	Mobile      bool       `json:"mobile"`
	RAMKnown    bool       `json:"ram_known"`
	Reason      string     `json:"reason"`
}

const (
	desktopFallbackMiB uint64 = 128
	mobileFallbackMiB  uint64 = 64
	desktopCustomFloor uint64 = 128
	mobileCustomFloor  uint64 = 64
	desktopAutoShare   uint64 = 10
	mobileAutoShare    uint64 = 5
	desktopMaxShare    uint64 = 15
	mobileMaxShare     uint64 = 8
	desktopAbsoluteMax uint64 = 2048
	mobileAbsoluteMax  uint64 = 512
	desktopLow         uint64 = 256
	desktopBalanced    uint64 = 512
	desktopHigh        uint64 = 1024
	mobileLow          uint64 = 96
	mobileBalanced     uint64 = 192
	mobileHigh         uint64 = 384
)

// Calculate resolves a persisted preference against an injected physical RAM
// value. A zero RAM value represents an unavailable OS query and selects the
// conservative platform fallback. Percentages are calculated in MiB to avoid
// overflowing byte arithmetic on unusual platform reports.
func Calculate(preference Preference, physicalBytes uint64, mobile bool) (Effective, error) {
	mode := preference.Mode
	if mode == "" {
		mode = ModeAuto
	}
	preference.Mode = mode

	var (
		physicalMiB uint64
		ramKnown    = physicalBytes >= MiB
		fallback    uint64
		floor       uint64
		autoShare   uint64
		maxShare    uint64
		absoluteMax uint64
		low         uint64
		balanced    uint64
		high        uint64
	)
	if mobile {
		fallback = mobileFallbackMiB
		floor = mobileCustomFloor
		autoShare = mobileAutoShare
		maxShare = mobileMaxShare
		absoluteMax = mobileAbsoluteMax
		low, balanced, high = mobileLow, mobileBalanced, mobileHigh
	} else {
		fallback = desktopFallbackMiB
		floor = desktopCustomFloor
		autoShare = desktopAutoShare
		maxShare = desktopMaxShare
		absoluteMax = desktopAbsoluteMax
		low, balanced, high = desktopLow, desktopBalanced, desktopHigh
	}

	if ramKnown {
		physicalMiB = physicalBytes / MiB
	}
	maxMiB := fallback
	if ramKnown {
		maxMiB = percentage(physicalMiB, maxShare)
		if maxMiB > absoluteMax {
			maxMiB = absoluteMax
		}
	}
	minCustom := floor
	if maxMiB < floor {
		minCustom = 0
	}

	effective := Effective{
		Preference:      preference,
		PhysicalMiB:     physicalMiB,
		MaxMiB:          maxMiB,
		MinimumCustomMiB: minCustom,
		Mobile:          mobile,
		RAMKnown:        ramKnown,
	}

	switch mode {
	case ModeAuto:
		target := fallback
		if ramKnown {
			target = percentage(physicalMiB, autoShare)
			if target < floor {
				target = floor
			}
		}
		if target > maxMiB {
			target = maxMiB
		}
		effective.EffectiveMiB = target
		if !ramKnown {
			effective.Reason = fmt.Sprintf("Auto: %d MiB (physical memory unavailable; safe default)", target)
		} else {
			effective.Reason = fmt.Sprintf("Auto: %d MiB of %d MiB physical RAM", target, physicalMiB)
		}
	case ModeLow, ModeBalanced, ModeHigh:
		target := low
		switch mode {
		case ModeBalanced:
			target = balanced
		case ModeHigh:
			target = high
		}
		effective.EffectiveMiB = min(target, maxMiB)
		effective.Reason = fmt.Sprintf("%s: %d MiB", modeLabel(mode), effective.EffectiveMiB)
	case ModeCustom:
		if minCustom == 0 {
			return Effective{}, ErrCustomUnavailable
		}
		if preference.CustomMiB < minCustom {
			return Effective{}, fmt.Errorf("%w: minimum is %d MiB", ErrCustomBelowFloor, minCustom)
		}
		if preference.CustomMiB > maxMiB {
			return Effective{}, fmt.Errorf("%w: maximum is %d MiB", ErrCustomAboveMax, maxMiB)
		}
		effective.EffectiveMiB = preference.CustomMiB
		effective.Reason = fmt.Sprintf("Custom: %d MiB", preference.CustomMiB)
	default:
		return Effective{}, fmt.Errorf("%w: %q", ErrInvalidMode, mode)
	}

	return effective, nil
}

func percentage(value, percent uint64) uint64 {
	return (value/100)*percent + ((value%100)*percent)/100
}

func modeLabel(mode Mode) string {
	switch mode {
	case ModeLow:
		return "Low"
	case ModeBalanced:
		return "Balanced"
	case ModeHigh:
		return "High"
	default:
		return string(mode)
	}
}

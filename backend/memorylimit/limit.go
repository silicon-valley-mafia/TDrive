// Package memorylimit computes a bounded, platform-aware memory preference and
// provides the process-wide admission budget for TDrive-managed working memory.
package memorylimit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
)

const (
	MiB                uint64 = 1 << 20
	PreferenceFileName        = "memory-limit.json"
)

type Mode string

const (
	ModeAuto     Mode = "auto"
	ModeLow      Mode = "low"
	ModeBalanced Mode = "balanced"
	ModeHigh     Mode = "high"
	ModeCustom   Mode = "custom"
)

var (
	ErrInvalidMode       = errors.New("invalid memory-limit mode")
	ErrCustomBelowFloor  = errors.New("custom memory limit is below the minimum")
	ErrCustomAboveMax    = errors.New("custom memory limit exceeds the device maximum")
	ErrCustomUnavailable = errors.New("custom memory limit is unavailable on this device")
)

type Preference struct {
	Mode      Mode   `json:"mode"`
	CustomMiB uint64 `json:"custom_mib,omitempty"`
}

type Effective struct {
	Preference       Preference `json:"preference"`
	PhysicalMiB      uint64     `json:"physical_mib"`
	EffectiveMiB     uint64     `json:"effective_mib"`
	MaxMiB           uint64     `json:"max_mib"`
	MinimumCustomMiB uint64     `json:"minimum_custom_mib"`
	Mobile           bool       `json:"mobile"`
	RAMKnown         bool       `json:"ram_known"`
	Reason           string     `json:"reason"`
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
	if !ramKnown || maxMiB < floor {
		minCustom = 0
	}

	effective := Effective{
		Preference:       preference,
		PhysicalMiB:      physicalMiB,
		MaxMiB:           maxMiB,
		MinimumCustomMiB: minCustom,
		Mobile:           mobile,
		RAMKnown:         ramKnown,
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

// Apply sets the Go runtime's soft memory target and TDrive's transient
// reservation budget from the validated effective limit. The 30% unreserved
// headroom is for runtime metadata and allocations not yet admitted by the
// budget. WebView, mpv and native decoders are outside both controls.
func Apply(settings Effective) {
	if settings.EffectiveMiB == 0 || settings.EffectiveMiB > uint64(^uint64(0)>>1)/MiB {
		return
	}
	effectiveBytes := settings.EffectiveMiB * MiB
	debug.SetMemoryLimit(int64(effectiveBytes))
	ProcessBudget().SetLimit(percentage(effectiveBytes, 70))
}

const maxPreferenceBytes int64 = 4 << 10

// ReadPreference loads a small regular preference file. It pins the parent
// directory and opens the entry relative to that root so symlink/path swaps
// cannot redirect this read. Symlinks, malformed JSON, trailing values and
// oversized files are rejected.
func ReadPreference(path string) (Preference, error) {
	dir, name := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	if name == "" || name == "." || name == string(filepath.Separator) {
		return Preference{}, fmt.Errorf("invalid memory preference path")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Preference{Mode: ModeAuto}, nil
		}
		return Preference{}, fmt.Errorf("open memory preference directory: %w", err)
	}
	defer root.Close()

	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return Preference{Mode: ModeAuto}, nil
	}
	if err != nil {
		return Preference{}, fmt.Errorf("inspect memory preference: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxPreferenceBytes {
		return Preference{}, fmt.Errorf("invalid memory preference: expected a regular file no larger than %d bytes", maxPreferenceBytes)
	}
	file, err := root.Open(name)
	if err != nil {
		return Preference{}, fmt.Errorf("open memory preference: %w", err)
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return Preference{}, fmt.Errorf("inspect open memory preference: %w", err)
	}
	current, err := root.Lstat(name)
	if err != nil {
		return Preference{}, fmt.Errorf("reinspect memory preference: %w", err)
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) || !os.SameFile(opened, current) {
		return Preference{}, fmt.Errorf("invalid memory preference: file changed while opening")
	}
	payload, err := io.ReadAll(io.LimitReader(file, maxPreferenceBytes+1))
	if err != nil {
		return Preference{}, fmt.Errorf("read memory preference: %w", err)
	}
	if int64(len(payload)) > maxPreferenceBytes {
		return Preference{}, fmt.Errorf("invalid memory preference: file exceeds %d bytes", maxPreferenceBytes)
	}
	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return Preference{}, fmt.Errorf("invalid memory preference: expected a JSON object")
	}
	var preference Preference
	decoder := json.NewDecoder(bytes.NewReader(payload))
	if err := decoder.Decode(&preference); err != nil {
		return Preference{}, fmt.Errorf("decode memory preference: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return Preference{}, fmt.Errorf("invalid memory preference: trailing JSON value")
		}
		return Preference{}, fmt.Errorf("decode trailing memory preference data: %w", err)
	}
	return preference, nil
}

// ResolveFromFile uses Auto whenever the saved preference is missing or
// invalid. A bad file is reported to the caller, but the returned settings
// are still safe to apply so startup is not blocked by a corrupt preference.
func ResolveFromFile(path string, mobile bool) (Effective, error) {
	preference, readErr := ReadPreference(path)
	if readErr != nil {
		preference = Preference{Mode: ModeAuto}
	}
	physical, detectErr := DetectPhysicalRAM()
	if detectErr != nil {
		physical = 0
	}
	effective, calcErr := Calculate(preference, physical, mobile)
	if calcErr != nil {
		effective, _ = Calculate(Preference{Mode: ModeAuto}, physical, mobile)
	}
	if readErr != nil || calcErr != nil {
		effective.Reason += " (invalid saved preference; using Auto)"
	}
	return effective, errors.Join(readErr, calcErr)
}

// ApplyFromFile resolves the preference and applies its effective Go soft
// memory target. The Auto fallback is applied even when the file is invalid.
func ApplyFromFile(path string, mobile bool) (Effective, error) {
	effective, err := ResolveFromFile(path, mobile)
	Apply(effective)
	return effective, err
}

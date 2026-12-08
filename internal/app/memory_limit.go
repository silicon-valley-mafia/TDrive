package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"TDrive/backend/datadir"
	"TDrive/backend/memorylimit"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const memoryLimitPreferenceFilename = "memory-limit.json"

var detectPhysicalMemory = memorylimit.DetectPhysicalRAM

// GetMemoryLimit returns the persisted memory preference resolved against this
// device's physical RAM. A failed hardware query uses the calculator's safe
// platform fallback rather than preventing the app from starting.
func (a *App) GetMemoryLimit() (memorylimit.Effective, error) {
	preference, err := loadMemoryLimitPreference()
	if err != nil {
		return memorylimit.Effective{}, err
	}
	physical, err := detectPhysicalMemory()
	if err != nil {
		physical = 0
	}
	return memorylimit.Calculate(preference, physical, application.System.IsMobile())
}

// SetMemoryLimit validates and atomically persists a memory preference. The
// new setting is applied by the backend runtime on the next TDrive restart.
func (a *App) SetMemoryLimit(preference memorylimit.Preference) (memorylimit.Effective, error) {
	physical, err := detectPhysicalMemory()
	if err != nil {
		physical = 0
	}
	effective, err := memorylimit.Calculate(preference, physical, application.System.IsMobile())
	if err != nil {
		return memorylimit.Effective{}, err
	}
	if err := saveMemoryLimitPreference(preference); err != nil {
		return memorylimit.Effective{}, err
	}
	return effective, nil
}

func loadMemoryLimitPreference() (memorylimit.Preference, error) {
	dir, err := datadir.Dir()
	if err != nil {
		return memorylimit.Preference{}, fmt.Errorf("resolve memory preference directory: %w", err)
	}
	path := filepath.Join(dir, memoryLimitPreferenceFilename)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return memorylimit.Preference{Mode: memorylimit.ModeAuto}, nil
	}
	if err != nil {
		return memorylimit.Preference{}, fmt.Errorf("inspect memory preference: %w", err)
	}
	if !info.Mode().IsRegular() {
		return memorylimit.Preference{}, errors.New("memory preference is not a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return memorylimit.Preference{}, fmt.Errorf("open memory preference: %w", err)
	}
	defer file.Close()
	var preference memorylimit.Preference
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&preference); err != nil {
		return memorylimit.Preference{}, fmt.Errorf("decode memory preference: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return memorylimit.Preference{}, errors.New("memory preference contains trailing JSON data")
		}
		return memorylimit.Preference{}, fmt.Errorf("decode trailing memory preference data: %w", err)
	}
	return preference, nil
}

func saveMemoryLimitPreference(preference memorylimit.Preference) error {
	dir, err := datadir.Dir()
	if err != nil {
		return fmt.Errorf("resolve memory preference directory: %w", err)
	}
	file, err := os.CreateTemp(dir, ".memory-limit-*")
	if err != nil {
		return fmt.Errorf("create memory preference: %w", err)
	}
	path := file.Name()
	defer os.Remove(path)
	writeErr := json.NewEncoder(file).Encode(preference)
	syncErr := file.Sync()
	closeErr := file.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return fmt.Errorf("write memory preference: %w", err)
	}
	if err := os.Rename(path, filepath.Join(dir, memoryLimitPreferenceFilename)); err != nil {
		return fmt.Errorf("replace memory preference: %w", err)
	}
	return nil
}

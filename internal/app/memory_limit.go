package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"TDrive/backend/datadir"
	"TDrive/backend/memorylimit"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const memoryLimitPreferenceFilename = memorylimit.PreferenceFileName

func randomMemoryPreferenceSuffix() string {
	var value [8]byte
	if _, err := rand.Read(value[:]); err != nil {
		return fmt.Sprintf("%d", os.Getpid())
	}
	return hex.EncodeToString(value[:])
}

var (
	detectPhysicalMemory             = memorylimit.DetectPhysicalRAM
	memoryLimitWriteMu               sync.Mutex
	replaceMemoryLimitPreferenceFile = replaceCacheLocationFile
)

// GetMemoryLimit returns the persisted memory preference resolved against this
// device's physical RAM. A failed hardware query uses the calculator's safe
// platform fallback rather than preventing the app from starting.
func (a *App) GetMemoryLimit() (memorylimit.Effective, error) {
	preference, readErr := loadMemoryLimitPreference()
	if readErr != nil {
		preference = memorylimit.Preference{Mode: memorylimit.ModeAuto}
	}
	physical, detectErr := detectPhysicalMemory()
	if detectErr != nil {
		physical = 0
	}
	effective, calcErr := memorylimit.Calculate(preference, physical, application.System.IsMobile())
	if calcErr != nil {
		effective, _ = memorylimit.Calculate(memorylimit.Preference{Mode: memorylimit.ModeAuto}, physical, application.System.IsMobile())
	}
	if readErr != nil || calcErr != nil {
		effective.Reason += " (invalid saved preference; using Auto)"
	}
	return effective, nil
}

// SetMemoryLimit validates and atomically persists a memory preference, then
// applies the new Go soft memory limit immediately in this process.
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
	memorylimit.Apply(effective)
	return effective, nil
}

func memoryLimitPreferencePath() (string, error) {
	dir, err := datadir.Dir()
	if err != nil {
		return "", fmt.Errorf("resolve memory preference directory: %w", err)
	}
	return filepath.Join(dir, memoryLimitPreferenceFilename), nil
}

func loadMemoryLimitPreference() (memorylimit.Preference, error) {
	path, err := memoryLimitPreferencePath()
	if err != nil {
		return memorylimit.Preference{}, err
	}
	return memorylimit.ReadPreference(path)
}

func saveMemoryLimitPreference(preference memorylimit.Preference) error {
	memoryLimitWriteMu.Lock()
	defer memoryLimitWriteMu.Unlock()

	dir, err := datadir.Dir()
	if err != nil {
		return fmt.Errorf("resolve memory preference directory: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open memory preference directory: %w", err)
	}
	defer root.Close()
	payload, err := json.MarshalIndent(preference, "", "  ")
	if err != nil {
		return fmt.Errorf("encode memory preference: %w", err)
	}
	if len(payload) == 0 || len(payload) > 4<<10 {
		return fmt.Errorf("memory preference exceeds 4 KiB")
	}
	file, err := root.OpenFile(".memory-limit-"+randomMemoryPreferenceSuffix()+".tmp", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create memory preference: %w", err)
	}
	name := file.Name()
	path := filepath.Join(dir, name)
	cleanup := func() {
		_ = file.Close()
		_ = root.Remove(name)
	}
	if err := file.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("secure memory preference: %w", err)
	}
	if _, err := file.Write(payload); err != nil {
		cleanup()
		return fmt.Errorf("write memory preference: %w", err)
	}
	if err := file.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync memory preference: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("close memory preference: %w", err)
	}
	destination := filepath.Join(dir, memoryLimitPreferenceFilename)
	if err := replaceMemoryLimitPreferenceFile(path, destination); err != nil {
		_ = root.Remove(name)
		return fmt.Errorf("replace memory preference: %w", err)
	}
	return nil
}

func applyMemoryLimitPreference(mobile bool) error {
	path, err := memoryLimitPreferencePath()
	if err != nil {
		return err
	}
	effective, applyErr := memorylimit.ApplyFromFile(path, mobile)
	fmt.Printf("memory limit applied: %s\n", effective.Reason)
	return applyErr
}

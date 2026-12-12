package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"TDrive/backend/datadir"
	"TDrive/backend/thumbnail"
	"TDrive/backend/updater"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Cache maintenance: usage per category, clearing, a thumbnail size limit,
// age-based cleanup, a health check, a separate folder for large temporary
// files, copying thumbnails to a newly chosen folder, restart and storage
// diagnostics. Everything here is best-effort housekeeping on disposable data.

const (
	// lowCacheSpaceBytes triggers the "disk nearly full" warning.
	lowCacheSpaceBytes int64 = 5 << 30
	// minCacheSpaceBytes refuses a newly selected folder below this.
	minCacheSpaceBytes int64 = 1 << 30
	// runtimeLowSpaceBytes is the warning threshold for the active cache.
	runtimeLowSpaceBytes int64 = 2 << 30
	// staleUpdateAge keeps a just-downloaded update for the installer.
	staleUpdateAge = time.Hour
	// maintenanceFirstRun waits for startup work to settle first.
	maintenanceFirstRun = 2 * time.Minute
	maintenanceInterval = 6 * time.Hour
)

type cacheMaintenanceState struct {
	mu sync.Mutex
	// thumbs is the live thumbnail cache built at startup.
	thumbs *thumbnail.Cache
	// previousDir/selectedDir describe the last folder change in this run,
	// so the thumbnails can be copied over before restarting.
	previousDir string
	selectedDir string
	stop        chan struct{}
	// stagingIssue explains why the temporary-files folder is not in use.
	stagingIssue string
}

// CacheCategoryUsage is one row of the storage usage breakdown.
type CacheCategoryUsage struct {
	Category  string `json:"category"`
	Bytes     int64  `json:"bytes"`
	Files     int    `json:"files"`
	Clearable bool   `json:"clearable"`
}

// CacheUsageReport is the Settings > Storage usage breakdown.
type CacheUsageReport struct {
	Directory  string               `json:"directory"`
	Categories []CacheCategoryUsage `json:"categories"`
	TotalBytes int64                `json:"total_bytes"`
	// FreeBytes is the free space on the cache disk, -1 when unknown.
	FreeBytes int64 `json:"free_bytes"`
	LowSpace  bool  `json:"low_space"`
	// ThumbnailLimitBytes is the active thumbnail budget.
	ThumbnailLimitBytes int64 `json:"thumbnail_limit_bytes"`
	Truncated           bool  `json:"truncated"`
}

// CacheClearResult reports what a Clear action removed.
type CacheClearResult struct {
	Category string `json:"category"`
	Files    int    `json:"files"`
	Bytes    int64  `json:"bytes"`
}

// CacheMaintenanceSettings mirrors datadir.CacheMaintenance for the UI and
// adds the platform default thumbnail limit.
type CacheMaintenanceSettings struct {
	ThumbnailLimitBytes        int64 `json:"thumbnail_limit_bytes"`
	DefaultThumbnailLimitBytes int64 `json:"default_thumbnail_limit_bytes"`
	MaxAgeDays                 int   `json:"max_age_days"`
	ClearOnLogout              bool  `json:"clear_on_logout"`
}

// CacheHealthReport is the result of "Test folder".
type CacheHealthReport struct {
	Directory      string  `json:"directory"`
	OK             bool    `json:"ok"`
	Error          string  `json:"error,omitempty"`
	WriteMBps      float64 `json:"write_mbps"`
	ReadMBps       float64 `json:"read_mbps"`
	FreeBytes      int64   `json:"free_bytes"`
	LowSpace       bool    `json:"low_space"`
	ProbeSizeBytes int64   `json:"probe_size_bytes"`
}

// StagingLocation describes the folder for large temporary files.
type StagingLocation struct {
	// Base is the saved folder ("" = use the cache folder).
	Base string `json:"base"`
	// Directory is the folder in use right now ("" = the cache folder).
	Directory string `json:"directory"`
	// PendingRestart is true when the saved choice differs from the one in use.
	PendingRestart bool   `json:"pending_restart"`
	Issue          string `json:"issue,omitempty"`
	FreeBytes      int64  `json:"free_bytes"`
}

// ThumbnailCopyResult reports CopyThumbnailsToSelectedLocation.
type ThumbnailCopyResult struct {
	Files   int   `json:"files"`
	Bytes   int64 `json:"bytes"`
	Skipped int   `json:"skipped"`
}

// StorageDiagnostics is copied to the clipboard for bug reports.
type StorageDiagnostics struct {
	Version         string `json:"version"`
	OS              string `json:"os"`
	DataDirectory   string `json:"data_directory"`
	CacheDirectory  string `json:"cache_directory"`
	CacheBase       string `json:"cache_base"`
	CustomCache     bool   `json:"custom_cache"`
	CacheIssue      string `json:"cache_issue,omitempty"`
	StagingDir      string `json:"staging_directory"`
	StagingIssue    string `json:"staging_issue,omitempty"`
	Portable        bool   `json:"portable"`
	PortableRoot    string `json:"portable_root,omitempty"`
	CacheFreeBytes  int64  `json:"cache_free_bytes"`
	CacheUsageBytes int64  `json:"cache_usage_bytes"`
	Text            string `json:"text"`
}

func (a *App) setThumbnailCache(cache *thumbnail.Cache) {
	a.cacheMaint.mu.Lock()
	a.cacheMaint.thumbs = cache
	a.cacheMaint.mu.Unlock()
}

func (a *App) thumbnailCache() *thumbnail.Cache {
	a.cacheMaint.mu.Lock()
	defer a.cacheMaint.mu.Unlock()
	return a.cacheMaint.thumbs
}

func (a *App) rememberCacheSelection(previousDir, selectedDir string) {
	a.cacheMaint.mu.Lock()
	a.cacheMaint.previousDir = previousDir
	a.cacheMaint.selectedDir = selectedDir
	a.cacheMaint.mu.Unlock()
}

// defaultThumbnailLimit is the platform budget used without a preference.
func defaultThumbnailLimit() int64 {
	return thumbnailCacheBudget()
}

// effectiveThumbnailLimit applies the saved preference over the default.
func effectiveThumbnailLimit() int64 {
	preferences, err := datadir.LoadCacheMaintenance()
	if err == nil && preferences.ThumbnailLimitBytes > 0 {
		return preferences.ThumbnailLimitBytes
	}
	return defaultThumbnailLimit()
}

func freeSpaceOrUnknown(path string) int64 {
	if path == "" {
		return -1
	}
	free, err := datadir.FreeSpace(path)
	if err != nil {
		return -1
	}
	return free
}

// checkCacheBaseSpace refuses a folder with too little free space and warns
// when it is nearly full. Unknown free space is accepted silently.
func checkCacheBaseSpace(base string) (int64, string, error) {
	free := freeSpaceOrUnknown(base)
	if free < 0 {
		return -1, "", nil
	}
	if free < minCacheSpaceBytes {
		return free, "", fmt.Errorf("the selected folder has only %s free; TDrive needs at least %s for its cache", formatBytes(free), formatBytes(minCacheSpaceBytes))
	}
	if free < lowCacheSpaceBytes {
		return free, fmt.Sprintf("The selected disk has only %s free. Thumbnails and large uploads may fill it up.", formatBytes(free)), nil
	}
	return free, "", nil
}

func formatBytes(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size)
	suffixes := []string{"KB", "MB", "GB", "TB", "PB"}
	index := -1
	for value >= unit && index < len(suffixes)-1 {
		value /= unit
		index++
	}
	return fmt.Sprintf("%.1f %s", value, suffixes[index])
}

// GetCacheUsage measures the cache folder by category.
func (a *App) GetCacheUsage() (CacheUsageReport, error) {
	usage, err := datadir.MeasureCacheUsage()
	if err != nil {
		return CacheUsageReport{}, err
	}
	report := CacheUsageReport{
		Directory:           usage.Directory,
		TotalBytes:          usage.Bytes,
		FreeBytes:           usage.FreeBytes,
		ThumbnailLimitBytes: effectiveThumbnailLimit(),
		Truncated:           usage.Truncated,
	}
	report.LowSpace = report.FreeBytes >= 0 && report.FreeBytes < runtimeLowSpaceBytes
	for _, category := range usage.Categories {
		report.Categories = append(report.Categories, CacheCategoryUsage{
			Category:  category.ID,
			Bytes:     category.Bytes,
			Files:     category.Files,
			Clearable: category.Clearable,
		})
	}
	return report, nil
}

// ClearCache removes one clearable category. Thumbnails are cleared through
// the live cache so its index stays consistent; temporary files and updates
// only lose entries old enough that no running transfer can still use them.
func (a *App) ClearCache(category string) (CacheClearResult, error) {
	result := CacheClearResult{Category: category}
	switch category {
	case datadir.CacheCategoryThumbnails:
		cache := a.thumbnailCache()
		if cache == nil {
			if err := datadir.RemoveCacheDir("thumbnails"); err != nil {
				return result, err
			}
			return result, nil
		}
		used, _, entries := cache.Usage()
		if err := cache.Clear(); err != nil {
			return result, fmt.Errorf("clear thumbnails: %w", err)
		}
		result.Files, result.Bytes = entries, used
		return result, nil
	case datadir.CacheCategoryTemporary:
		files, bytes, err := datadir.RemoveStaleCacheFiles(category, time.Now().Add(-datadir.StaleTemporaryAge))
		result.Files, result.Bytes = files, bytes
		return result, err
	case datadir.CacheCategoryUpdates:
		if a.updatePayloadInUse() {
			return result, fmt.Errorf("an update is being downloaded or installed; clear updates after it finishes")
		}
		files, bytes, err := datadir.RemoveStaleCacheFiles(category, time.Now().Add(-staleUpdateAge))
		result.Files, result.Bytes = files, bytes
		return result, err
	default:
		return result, fmt.Errorf("%s cannot be cleared from here", category)
	}
}

// updatePayloadInUse reports whether the updater is writing, holding or
// installing a payload in the updates cache. A verified payload waiting for
// "Install and restart" can be hours old, so age alone cannot protect it.
func (a *App) updatePayloadInUse() bool {
	if a == nil || a.updates == nil || a.updates.service == nil {
		return false
	}
	switch a.updates.service.State().Phase {
	case updater.PhaseDownloading, updater.PhaseReady, updater.PhaseInstalling:
		return true
	}
	return false
}

// GetCacheMaintenance returns the cache housekeeping preferences.
func (a *App) GetCacheMaintenance() (CacheMaintenanceSettings, error) {
	preferences, err := datadir.LoadCacheMaintenance()
	settings := CacheMaintenanceSettings{
		ThumbnailLimitBytes:        preferences.ThumbnailLimitBytes,
		DefaultThumbnailLimitBytes: defaultThumbnailLimit(),
		MaxAgeDays:                 preferences.MaxAgeDays,
		ClearOnLogout:              preferences.ClearOnLogout,
	}
	return settings, err
}

// SetCacheMaintenance saves the preferences and applies the thumbnail limit
// and age cleanup right away.
func (a *App) SetCacheMaintenance(settings CacheMaintenanceSettings) (CacheMaintenanceSettings, error) {
	saved, err := datadir.SaveCacheMaintenance(datadir.CacheMaintenance{
		ThumbnailLimitBytes: settings.ThumbnailLimitBytes,
		MaxAgeDays:          settings.MaxAgeDays,
		ClearOnLogout:       settings.ClearOnLogout,
	})
	if err != nil {
		return CacheMaintenanceSettings{}, err
	}
	if cache := a.thumbnailCache(); cache != nil {
		limit := saved.ThumbnailLimitBytes
		if limit <= 0 {
			limit = defaultThumbnailLimit()
		}
		cache.SetMaxBytes(limit)
	}
	go a.runCacheMaintenance()
	return CacheMaintenanceSettings{
		ThumbnailLimitBytes:        saved.ThumbnailLimitBytes,
		DefaultThumbnailLimitBytes: defaultThumbnailLimit(),
		MaxAgeDays:                 saved.MaxAgeDays,
		ClearOnLogout:              saved.ClearOnLogout,
	}, nil
}

// runCacheMaintenance applies the age limit and removes stale scratch files.
func (a *App) runCacheMaintenance() {
	preferences, _ := datadir.LoadCacheMaintenance()
	now := time.Now()
	if preferences.MaxAgeDays > 0 {
		cutoff := now.AddDate(0, 0, -preferences.MaxAgeDays)
		if cache := a.thumbnailCache(); cache != nil {
			cache.RemoveUnusedSince(cutoff)
		}
	}
	_, _, _ = datadir.RemoveStaleCacheFiles(datadir.CacheCategoryTemporary, now.Add(-datadir.StaleTemporaryAge))
}

// startCacheMaintenance runs housekeeping shortly after startup and then
// every few hours until shutdown.
func (a *App) startCacheMaintenance() {
	if application.System.IsMobile() {
		return
	}
	a.cacheMaint.mu.Lock()
	if a.cacheMaint.stop != nil {
		a.cacheMaint.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	a.cacheMaint.stop = stop
	a.cacheMaint.mu.Unlock()
	go func() {
		timer := time.NewTimer(maintenanceFirstRun)
		defer timer.Stop()
		for {
			select {
			case <-stop:
				return
			case <-timer.C:
				a.runCacheMaintenance()
				timer.Reset(maintenanceInterval)
			}
		}
	}()
}

func (a *App) stopCacheMaintenance() {
	a.cacheMaint.mu.Lock()
	defer a.cacheMaint.mu.Unlock()
	if a.cacheMaint.stop != nil {
		close(a.cacheMaint.stop)
		a.cacheMaint.stop = nil
	}
}

// TestCacheLocation writes and reads a probe file in the cache folder and
// reports its speed and free space.
func (a *App) TestCacheLocation() CacheHealthReport {
	health := datadir.CheckCacheHealth()
	return cacheHealthReport(health)
}

func cacheHealthReport(health datadir.CacheHealth) CacheHealthReport {
	report := CacheHealthReport{
		Directory:      health.Directory,
		OK:             health.OK,
		Error:          health.Message,
		WriteMBps:      health.WriteMBps,
		ReadMBps:       health.ReadMBps,
		ProbeSizeBytes: health.TestedSize,
		FreeBytes:      health.FreeBytes,
	}
	report.LowSpace = report.FreeBytes >= 0 && report.FreeBytes < runtimeLowSpaceBytes
	return report
}

// RestartApp starts a fresh TDrive that waits for this one to exit, then
// quits. Used after changing folders that apply on restart.
func (a *App) RestartApp() error {
	if application.System.IsMobile() {
		return fmt.Errorf("restart is only available on desktop")
	}
	if a.wails == nil {
		return fmt.Errorf("the application is not running")
	}
	command, err := restartCommand(runtime.GOOS, os.Getpid())
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return fmt.Errorf("start TDrive again: %w", err)
	}
	go func() { _ = command.Wait() }()
	a.wails.Quit()
	return nil
}

func restartCommand(goos string, pid int) (*exec.Cmd, error) {
	wait := []string{updater.WaitForPIDFlag, strconv.Itoa(pid)}
	if image := os.Getenv("APPIMAGE"); goos == "linux" && image != "" && filepath.IsAbs(image) {
		return exec.Command(image, wait...), nil
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("find the TDrive program: %w", err)
	}
	if goos == "darwin" {
		if bundle := strings.Index(executable, ".app/Contents/MacOS/"); bundle >= 0 {
			args := append([]string{"-n", executable[:bundle+len(".app")], "--args"}, wait...)
			return exec.Command("/usr/bin/open", args...), nil
		}
	}
	command := exec.Command(executable, wait...)
	command.Dir = filepath.Dir(executable)
	return command, nil
}

// CopyThumbnailsToSelectedLocation copies the current thumbnails into the
// folder chosen earlier in this session, so the gallery stays fast after the
// restart. Existing files in the new folder are kept.
func (a *App) CopyThumbnailsToSelectedLocation() (ThumbnailCopyResult, error) {
	a.cacheMaint.mu.Lock()
	from, to := a.cacheMaint.previousDir, a.cacheMaint.selectedDir
	a.cacheMaint.mu.Unlock()
	if from == "" || to == "" {
		return ThumbnailCopyResult{}, fmt.Errorf("choose a new cache folder first")
	}
	if datadir.SameCacheDirectoryPath(from, to) {
		return ThumbnailCopyResult{}, nil
	}
	return copyThumbnailTree(filepath.Join(from, "thumbnails"), filepath.Join(to, "thumbnails"))
}

// copyThumbnailTree copies regular files beneath source into target through
// pinned roots, never following links and never overwriting.
func copyThumbnailTree(source, target string) (ThumbnailCopyResult, error) {
	var result ThumbnailCopyResult
	sourceRoot, err := os.OpenRoot(source)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return result, fmt.Errorf("open current thumbnails: %w", err)
	}
	defer sourceRoot.Close()
	if err := os.MkdirAll(target, 0o700); err != nil {
		return result, fmt.Errorf("create thumbnails folder: %w", err)
	}
	targetRoot, err := os.OpenRoot(target)
	if err != nil {
		return result, fmt.Errorf("open new thumbnails folder: %w", err)
	}
	defer targetRoot.Close()
	if info, err := os.Lstat(target); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return result, fmt.Errorf("new thumbnails folder is not a real directory")
	}
	var walk func(dir string, depth int) error
	walk = func(dir string, depth int) error {
		if depth > 4 {
			return nil
		}
		handle, err := sourceRoot.Open(dir)
		if err != nil {
			return err
		}
		entries, err := handle.ReadDir(-1)
		_ = handle.Close()
		if err != nil {
			return err
		}
		for _, entry := range entries {
			name := filepath.Join(dir, entry.Name())
			switch {
			case entry.IsDir():
				if err := targetRoot.Mkdir(name, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
					result.Skipped++
					continue
				}
				if err := walk(name, depth+1); err != nil {
					return err
				}
			case entry.Type().IsRegular():
				copied, err := copyRootFile(sourceRoot, targetRoot, name)
				if err != nil || copied < 0 {
					result.Skipped++
					continue
				}
				result.Files++
				result.Bytes += copied
			}
		}
		return nil
	}
	if err := walk(".", 0); err != nil {
		return result, fmt.Errorf("copy thumbnails: %w", err)
	}
	return result, nil
}

// copyRootFile copies one file and keeps its modification time, which the
// thumbnail cache uses as last-used time. It returns -1 when the target
// already exists.
func copyRootFile(sourceRoot, targetRoot *os.Root, name string) (int64, error) {
	if _, err := targetRoot.Lstat(name); err == nil {
		return -1, nil
	}
	input, err := sourceRoot.Open(name)
	if err != nil {
		return 0, err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return 0, fmt.Errorf("not a regular file")
	}
	output, err := targetRoot.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, err
	}
	written, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil || closeErr != nil {
		_ = targetRoot.Remove(name)
		return 0, errors.Join(copyErr, closeErr)
	}
	_ = targetRoot.Chtimes(name, info.ModTime(), info.ModTime())
	return written, nil
}

// GetStagingLocation reports the folder for large temporary files.
func (a *App) GetStagingLocation() StagingLocation {
	saved, err := datadir.SavedStagingBase()
	location := StagingLocation{Base: saved, Directory: datadir.StagingDir(), FreeBytes: -1}
	a.cacheMaint.mu.Lock()
	location.Issue = a.cacheMaint.stagingIssue
	a.cacheMaint.mu.Unlock()
	if err != nil && location.Issue == "" {
		location.Issue = err.Error()
	}
	active := ""
	if location.Directory != "" {
		active = filepath.Dir(location.Directory)
		location.FreeBytes = freeSpaceOrUnknown(location.Directory)
	}
	location.PendingRestart = filepath.Clean(active) != filepath.Clean(saved) && !(active == "" && saved == "")
	return location
}

// SelectStagingLocation lets the user choose a folder for large temporary
// files (uploads, encryption output). It applies after restart.
func (a *App) SelectStagingLocation() (StagingLocation, error) {
	if application.System.IsMobile() {
		return StagingLocation{}, fmt.Errorf("this option is only available on desktop")
	}
	if a.wails == nil {
		return StagingLocation{}, fmt.Errorf("native folder picker is unavailable")
	}
	selected, err := a.wails.Dialog.OpenFile().
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(true).
		SetTitle("Choose a folder for large temporary files").
		PromptForSingleSelection()
	if err != nil {
		return StagingLocation{}, err
	}
	if selected == "" {
		return a.GetStagingLocation(), nil
	}
	if free := freeSpaceOrUnknown(selected); free >= 0 && free < minCacheSpaceBytes {
		return StagingLocation{}, fmt.Errorf("the selected folder has only %s free", formatBytes(free))
	}
	if _, err := datadir.PrepareStagingBase(selected); err != nil {
		return StagingLocation{}, err
	}
	if err := datadir.SaveStagingLocation(selected); err != nil {
		return StagingLocation{}, err
	}
	return a.GetStagingLocation(), nil
}

// UseDefaultStagingLocation keeps large temporary files in the cache folder
// again after restart.
func (a *App) UseDefaultStagingLocation() (StagingLocation, error) {
	if err := datadir.SaveStagingLocation(""); err != nil {
		return StagingLocation{}, err
	}
	return a.GetStagingLocation(), nil
}

// loadStagingLocation activates the saved temporary-files folder at startup.
func (a *App) loadStagingLocation() {
	if application.System.IsMobile() {
		return
	}
	if err := datadir.LoadStagingLocation(); err != nil {
		a.cacheMaint.mu.Lock()
		a.cacheMaint.stagingIssue = err.Error()
		a.cacheMaint.mu.Unlock()
		fmt.Printf("Warning: %v\n", err)
	}
}

// GetStorageDiagnostics gathers the storage facts useful in a bug report.
func (a *App) GetStorageDiagnostics() StorageDiagnostics {
	diagnostics := StorageDiagnostics{
		Version:        a.appVersion(),
		OS:             runtime.GOOS + "/" + runtime.GOARCH,
		CacheBase:      datadir.CacheBase(),
		CustomCache:    datadir.CustomCacheConfigured(),
		CacheIssue:     a.GetCacheLocationStartupIssue(),
		StagingDir:     datadir.StagingDir(),
		PortableRoot:   datadir.PortableRoot(),
		CacheFreeBytes: -1,
	}
	diagnostics.Portable = diagnostics.PortableRoot != ""
	a.cacheMaint.mu.Lock()
	diagnostics.StagingIssue = a.cacheMaint.stagingIssue
	a.cacheMaint.mu.Unlock()
	if dir, err := datadir.Dir(); err == nil {
		diagnostics.DataDirectory = dir
	}
	if dir, err := datadir.CacheDir(); err == nil {
		diagnostics.CacheDirectory = dir
		diagnostics.CacheFreeBytes = freeSpaceOrUnknown(dir)
	} else if diagnostics.CacheIssue == "" {
		diagnostics.CacheIssue = err.Error()
	}
	if usage, err := datadir.MeasureCacheUsage(); err == nil {
		diagnostics.CacheUsageBytes = usage.Bytes
	}
	diagnostics.Text = storageDiagnosticsText(diagnostics)
	if issue := datadir.PortableIssue(); issue != "" {
		diagnostics.Text += "\nPortable issue: " + issue
	}
	return diagnostics
}

func (a *App) appVersion() string {
	if a.updates == nil {
		return ""
	}
	return a.updates.version
}

func storageDiagnosticsText(d StorageDiagnostics) string {
	orDefault := func(value, fallback string) string {
		if value == "" {
			return fallback
		}
		return value
	}
	free := "unknown"
	if d.CacheFreeBytes >= 0 {
		free = formatBytes(d.CacheFreeBytes)
	}
	lines := []string{
		"TDrive storage diagnostics",
		"Version: " + orDefault(d.Version, "unknown"),
		"OS: " + d.OS,
		"Data folder: " + orDefault(d.DataDirectory, "unavailable"),
		"Cache folder: " + orDefault(d.CacheDirectory, "unavailable"),
		"Custom cache: " + strconv.FormatBool(d.CustomCache),
		"Cache base: " + orDefault(d.CacheBase, "system default"),
		"Cache used: " + formatBytes(d.CacheUsageBytes),
		"Cache disk free: " + free,
		"Temporary files folder: " + orDefault(d.StagingDir, "cache folder"),
		"Portable mode: " + strconv.FormatBool(d.Portable),
	}
	if d.PortableRoot != "" {
		lines = append(lines, "Portable folder: "+d.PortableRoot)
	}
	if d.CacheIssue != "" {
		lines = append(lines, "Cache issue: "+d.CacheIssue)
	}
	if d.StagingIssue != "" {
		lines = append(lines, "Temporary files issue: "+d.StagingIssue)
	}
	return strings.Join(lines, "\n")
}

// clearCacheOnSoftLogout honours the "clear cache when signing out" option.
// Full logout always clears the cache already.
func (a *App) clearCacheOnSoftLogout() {
	preferences, err := datadir.LoadCacheMaintenance()
	if err != nil || !preferences.ClearOnLogout {
		return
	}
	if cache := a.thumbnailCache(); cache != nil {
		_ = cache.Clear()
	} else {
		_ = datadir.RemoveCacheDir("thumbnails")
	}
	_ = datadir.CleanupCacheTemps()
}

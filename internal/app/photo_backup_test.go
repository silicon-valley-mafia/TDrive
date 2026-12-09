package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"TDrive/backend/datadir"
	"TDrive/backend/photobackup"
	_ "modernc.org/sqlite"
)

func TestPhotoBackupScopeDoesNotQueryTelegramBeforeDriveSelection(t *testing.T) {
	app, _, telegram := setupEncryptionAppWithPolicyRefresh(t, nil)
	t.Cleanup(app.engine.Close)
	app.engine.SetActiveChannelID(0)
	telegram.SetSelfID(0)

	if _, err := app.photoBackupScope(context.Background()); err == nil || err.Error() != "photo backup: drive unavailable" {
		t.Fatalf("scope before drive selection error = %v, want drive unavailable", err)
	}

	app.engine.SetActiveChannelID(testEncryptionChannelID)
	if _, err := app.photoBackupScope(context.Background()); err == nil || err.Error() != "photo backup: account unavailable" {
		t.Fatalf("scope with selected drive error = %v, want account unavailable", err)
	}
}

func TestPhotoBackupAcceptsAndroidNamedStage(t *testing.T) {
	datadir.SetCache(t.TempDir())
	t.Cleanup(func() { datadir.SetCache("") })
	cache, err := datadir.CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(cache, "photo-backup-stage", "image-42")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "IMG_0042.jpg")
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateNativePhotoBackupPath(path); err != nil {
		t.Fatalf("native Android staging rejected: %v", err)
	}
}

func TestValidateNativePhotoBackupPathDoesNotTrustDesktopCacheDirectory(t *testing.T) {
	if runtime.GOOS == "ios" || runtime.GOOS == "android" {
		t.Skip("native staging roots are app-private on mobile")
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("desktop cache environment is controlled on Windows, Linux, and macOS")
	}

	home := t.TempDir()
	nativeCache := filepath.Join(home, "cache")
	switch runtime.GOOS {
	case "windows":
		t.Setenv("LocalAppData", nativeCache)
	case "linux":
		t.Setenv("XDG_CACHE_HOME", nativeCache)
	case "darwin":
		t.Setenv("HOME", home)
		nativeCache = filepath.Join(home, "Library", "Caches")
		if err := os.MkdirAll(nativeCache, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	datadir.Set(t.TempDir())
	datadir.SetCache(t.TempDir())
	t.Cleanup(func() {
		datadir.Set("")
		datadir.SetCache("")
	})

	// This is the old iOS-native staging layout. It must not become trusted
	// merely because the desktop process has a same-named folder under its
	// default system cache directory.
	stageDir := filepath.Join(nativeCache, "TDrivePhotoBackup", "123e4567-e89b-12d3-a456-426614174000")
	if err := os.MkdirAll(stageDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(stageDir, "photo.jpg")
	if err := os.WriteFile(path, []byte("photo"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateNativePhotoBackupPath(path); err == nil {
		t.Fatal("desktop process accepted a staging file below the default OS cache directory")
	}
}

func TestValidatePhotoBackupPathRequiresRegularExactSourceFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "photo.jpg")
	if err := os.WriteFile(path, []byte("photo"), 0o600); err != nil {
		t.Fatal(err)
	}
	source := photobackup.Source{Root: root}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	asset := photobackup.Asset{Path: path, Size: 5, Version: fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())}
	if err := validatePhotoBackupPath(path, asset, source); err != nil {
		t.Fatalf("valid path: %v", err)
	}
	asset.Size = 6
	if err := validatePhotoBackupPath(path, asset, source); err == nil || !strings.Contains(err.Error(), "size changed") {
		t.Fatalf("size error=%v", err)
	}
	outside := filepath.Join(t.TempDir(), "photo.jpg")
	if err := os.WriteFile(outside, []byte("photo"), 0o600); err != nil {
		t.Fatal(err)
	}
	asset.Path, asset.Size = outside, 5
	outsideInfo, err := os.Stat(outside)
	if err != nil {
		t.Fatal(err)
	}
	asset.Version = fmt.Sprintf("%d:%d", outsideInfo.ModTime().UnixNano(), outsideInfo.Size())
	if err := validatePhotoBackupPath(outside, asset, source); err == nil || !strings.Contains(err.Error(), "escaped") {
		t.Fatalf("escape error=%v", err)
	}
}

func TestPhotoBackupWriterRejectsUnavailableCustomCacheVolume(t *testing.T) {
	isolateCacheLocationConfig(t)
	base := t.TempDir()
	marker, err := ensureCacheVolumeMarker(base)
	if err != nil {
		t.Fatal(err)
	}
	datadir.SetCustomCache(base, marker)

	var destination bytes.Buffer
	writer := photoBackupWriter{destination: &destination, validateCache: datadir.ValidateCacheVolume}
	if err := os.WriteFile(filepath.Join(base, datadir.CacheVolumeMarkerName), []byte("replaced-volume-token"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := writer.Write([]byte("must not be written")); err == nil || n != 0 {
		t.Fatalf("Write = (%d, %v), want (0, volume validation error)", n, err)
	}
	if destination.Len() != 0 {
		t.Fatalf("wrote %d bytes after the selected volume changed", destination.Len())
	}
}

func TestRemovePhotoBackupCachePathPreservesDataWhenVolumeUnavailable(t *testing.T) {
	isolateCacheLocationConfig(t)
	base := t.TempDir()
	marker, err := ensureCacheVolumeMarker(base)
	if err != nil {
		t.Fatal(err)
	}
	datadir.SetCustomCache(base, marker)
	cache, err := datadir.CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	root, err := ensurePhotoBackupCacheRoot(cache)
	if err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(root, "resource-test")
	if err := os.Mkdir(staging, 0o700); err != nil {
		t.Fatal(err)
	}
	payload := filepath.Join(staging, "media.bin")
	if err := os.WriteFile(payload, []byte("retain on unmount"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, datadir.CacheVolumeMarkerName), []byte("different-volume-token"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := removePhotoBackupCachePath(cache, staging); err == nil {
		t.Fatal("expected cleanup to reject an unavailable selected volume")
	}
	if got, err := os.ReadFile(payload); err != nil || string(got) != "retain on unmount" {
		t.Fatalf("staged data changed during unavailable-volume cleanup: contents=%q err=%v", got, err)
	}
}

func TestRemovePhotoBackupCacheRootPreservesDataWhenVolumeUnavailable(t *testing.T) {
	isolateCacheLocationConfig(t)
	base := t.TempDir()
	marker, err := ensureCacheVolumeMarker(base)
	if err != nil {
		t.Fatal(err)
	}
	datadir.SetCustomCache(base, marker)
	cache, err := datadir.CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	root, err := ensurePhotoBackupCacheRoot(cache)
	if err != nil {
		t.Fatal(err)
	}
	payload := filepath.Join(root, "keep.bin")
	if err := os.WriteFile(payload, []byte("retain on unmount"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, datadir.CacheVolumeMarkerName), []byte("different-volume-token"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := removePhotoBackupCacheRoot(cache); err == nil {
		t.Fatal("expected cleanup to reject an unavailable selected volume")
	}
	if got, err := os.ReadFile(payload); err != nil || string(got) != "retain on unmount" {
		t.Fatalf("staging data changed during unavailable-volume cleanup: contents=%q err=%v", got, err)
	}
}
func TestRemovePhotoBackupCacheCleanupIsIdempotentWithoutStagingRoot(t *testing.T) {
	isolateCacheLocationConfig(t)
	cache, err := datadir.CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(cache, photoBackupCacheRootName, "resource-missing")
	if err := removePhotoBackupCachePath(cache, missing); err != nil {
		t.Fatalf("remove absent resource staging directory: %v", err)
	}
	if err := removePhotoBackupCacheRoot(cache); err != nil {
		t.Fatalf("remove absent photo backup staging root: %v", err)
	}
}
func TestStagePhotoBackupFileCreatesPrivateNamedSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "holiday.jpg")
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	asset := photobackup.Asset{Name: "holiday.jpg", Version: fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size()), Size: info.Size()}
	staged, cleanup, err := stagePhotoBackupFile(context.Background(), path, asset)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	stagingDir := filepath.Dir(staged)
	if filepath.Base(staged) != "holiday.jpg" || filepath.Dir(staged) == filepath.Dir(path) {
		t.Fatalf("staged=%q", staged)
	}
	if err := os.WriteFile(path, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(staged)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "original" {
		t.Fatalf("snapshot=%q", content)
	}
	cleanup()
	if _, err := os.Stat(stagingDir); !os.IsNotExist(err) {
		t.Fatalf("staging directory still exists after cleanup: %v", err)
	}
}

func TestStagePhotoBackupFileCleansStagingDirectoryOnVolumeLoss(t *testing.T) {
	for _, failAt := range []int{2, 3} {
		t.Run(fmt.Sprintf("validation-%d", failAt), func(t *testing.T) {
			isolateCacheLocationConfig(t)
			base := t.TempDir()
			marker, err := ensureCacheVolumeMarker(base)
			if err != nil {
				t.Fatal(err)
			}
			datadir.SetCustomCache(base, marker)

			source := filepath.Join(t.TempDir(), "photo.jpg")
			if err := os.WriteFile(source, []byte("photo bytes"), 0o600); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(source)
			if err != nil {
				t.Fatal(err)
			}
			asset := photobackup.Asset{
				Name:    "photo.jpg",
				Version: fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size()),
				Size:    info.Size(),
			}

			checks := 0
			validate := func() error {
				checks++
				if checks == failAt {
					return errors.New("selected cache volume became unavailable")
				}
				return datadir.ValidateCacheVolume()
			}
			if _, _, err := stagePhotoBackupFileWithValidator(context.Background(), source, asset, validate); err == nil {
				t.Fatal("expected staging to fail when volume validation fails")
			}
			cache, err := datadir.CacheDir()
			if err != nil {
				t.Fatal(err)
			}
			stageRoot := filepath.Join(cache, photoBackupCacheRootName)
			entries, err := os.ReadDir(stageRoot)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Fatalf("staging directory leaked after volume validation failure: %v", entries)
			}
		})
	}
}

func TestStagePhotoBackupFileRejectsOversizedSparseResource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oversized.mov")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(maxPhotoBackupResourceBytes + 1); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	asset := photobackup.Asset{Name: "oversized.mov", Version: fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size()), Size: info.Size()}
	if _, _, err := stagePhotoBackupFile(context.Background(), path, asset); err == nil || !strings.Contains(err.Error(), "4 GiB") {
		t.Fatalf("error=%v", err)
	}
}

func TestPhotoBackupPolicyFailsClosedAndExpires(t *testing.T) {
	app := &App{}
	if err := app.photoBackupPolicyAllows(photobackup.Settings{}); err != nil {
		t.Fatalf("unrestricted policy: %v", err)
	}
	settings := photobackup.Settings{WiFiOnly: true}
	if err := app.photoBackupPolicyAllows(settings); err == nil || !errors.Is(err, errPhotoBackupPolicyUnavailable) {
		t.Fatalf("missing policy error=%v", err)
	}
	app.SetPhotoBackupPolicy(PhotoBackupPolicy{WiFi: true, ObservedAt: time.Now().Add(-photoBackupPolicyTTL - time.Second).UnixMilli()})
	if err := app.photoBackupPolicyAllows(settings); err == nil || !errors.Is(err, errPhotoBackupPolicyUnavailable) {
		t.Fatalf("expired policy error=%v", err)
	}
	app.SetPhotoBackupPolicy(PhotoBackupPolicy{ObservedAt: time.Now().UnixMilli()})
	if err := app.photoBackupPolicyAllows(settings); err == nil || !errors.Is(err, errPhotoBackupWaitingForWiFi) {
		t.Fatalf("Wi-Fi error=%v", err)
	}
	app.SetPhotoBackupPolicy(PhotoBackupPolicy{WiFi: true, ObservedAt: time.Now().UnixMilli()})
	if err := app.photoBackupPolicyAllows(settings); err != nil {
		t.Fatalf("allowed policy: %v", err)
	}
}

func TestPhotoBackupStateUsesStableWirePhases(t *testing.T) {
	settings := photobackup.Settings{Enabled: true, Photos: true, DestinationParentID: "d:photos"}
	sources := []photobackup.Source{{ID: "camera", Kind: "library", Root: "Camera", Enabled: true}}
	state := photoBackupState(settings, sources, photobackup.Status{Pending: 2}, false, false)
	if state.Status.Phase != "queued" || state.Status.Pending != 2 || state.Destination.ID != "d:photos" || len(state.Sources) != 1 || !state.Settings.Encrypt {
		t.Fatalf("state=%+v", state)
	}
	state = photoBackupState(settings, sources, photobackup.Status{Error: 1, LastError: "offline"}, false, true)
	if state.Status.Phase != "paused" || state.Status.Message != "Paused by you." {
		t.Fatalf("paused state=%+v", state.Status)
	}
	state = photoBackupState(settings, sources, photobackup.Status{Pending: 1, Paused: 1, LastError: "upload interrupted; remote outcome unknown"}, true, false)
	if state.Status.Phase != "uploading" || state.Status.Paused != 1 {
		t.Fatalf("running with interrupted item state=%+v", state.Status)
	}
}

func TestResolvePhotoBackupResourceRejectsUnknownAndUntrustedPaths(t *testing.T) {
	app := &App{photoBackupWaiters: make(map[string]chan photoBackupMaterialization)}
	outside := filepath.Join(t.TempDir(), "photo.jpg")
	if err := os.WriteFile(outside, []byte("photo"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := app.ResolvePhotoBackupResource("missing", outside, ""); err == nil {
		t.Fatal("unknown token accepted")
	}
	wait := make(chan photoBackupMaterialization, 1)
	app.photoBackupWaiters["known"] = wait
	if err := app.ResolvePhotoBackupResource("known", outside, ""); err != nil {
		t.Fatal(err)
	}
	result := <-wait
	if !strings.Contains(result.err, "outside native staging") {
		t.Fatalf("result=%+v", result)
	}
	if len(app.photoBackupWaiters) != 0 {
		t.Fatal("resolved token retained")
	}
}

func TestDesktopDiscoveryRetainsCursorReconcilesAndRestarts(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "backup.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	engine, err := photobackup.Open(db, photobackup.Options{PageSize: 128})
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	scope := photobackup.Scope{AccountID: "actor", DriveID: 42}
	if err := engine.PutSettings(ctx, photobackup.Settings{Scope: scope, Enabled: true, Photos: true}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for index := range 300 {
		path := filepath.Join(root, fmt.Sprintf("%03d.jpg", index))
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	source := photobackup.Source{Scope: scope, ID: "folder", Kind: "folder", Root: root, Enabled: true}
	if err := engine.UpsertSource(ctx, source); err != nil {
		t.Fatal(err)
	}
	app := &App{photoBackupAdapters: make(map[string]*photobackup.LocalFolderAdapter)}
	closeAdapters := func() {
		for _, adapter := range app.photoBackupAdapters {
			adapter.Close()
		}
	}
	t.Cleanup(closeAdapters)
	resetAdapters := func() {
		closeAdapters()
		app.photoBackupAdapters = make(map[string]*photobackup.LocalFolderAdapter)
	}
	discoverAll := func() {
		for attempts := 0; attempts < 10 && app.discoverDesktopSources(ctx, engine, scope, []photobackup.Source{source}, ""); attempts++ {
		}
	}
	discoverAll()
	status, err := engine.Status(ctx, scope)
	if err != nil || status.Pending != 300 {
		t.Fatalf("initial status=%+v err=%v", status, err)
	}
	if err := os.WriteFile(filepath.Join(root, "new.jpg"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := engine.ResetDiscovery(ctx, scope, source.ID); err != nil {
		t.Fatal(err)
	}
	resetAdapters()
	discoverAll()
	status, err = engine.Status(ctx, scope)
	if err != nil || status.Pending != 301 {
		t.Fatalf("reconciled status=%+v err=%v", status, err)
	}
	if err := engine.ResetDiscovery(ctx, scope, source.ID); err != nil {
		t.Fatal(err)
	}
	if !app.discoverDesktopSources(ctx, engine, scope, []photobackup.Source{source}, "") {
		t.Fatal("first restart page reported complete")
	}
	resetAdapters()
	discoverAll()
	status, err = engine.Status(ctx, scope)
	if err != nil || status.Pending != 301 {
		t.Fatalf("restart status=%+v err=%v", status, err)
	}
}

func TestPhotoBackupRunLogsUnavailableStatusWithoutZeroCounts(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		t.Run(fmt.Sprintf("canceled=%t", canceled), func(t *testing.T) {
			db, err := sql.Open("sqlite", ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			engine, err := photobackup.Open(db, photobackup.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if canceled {
				cancel()
			}
			var output bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })
			logPhotoBackupRunStatus(ctx, engine, photobackup.Scope{AccountID: "test", DriveID: 1}, "finished", 3)
			var record map[string]any
			if err := json.Unmarshal(output.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			if _, present := record["pending"]; present || record["status_error"] == nil {
				t.Fatalf("unavailable status logged as counts: %s", output.Bytes())
			}
			wantLevel := "WARN"
			if canceled {
				wantLevel = "INFO"
			}
			if record["level"] != wantLevel || record["uploaded"] != float64(3) {
				t.Fatalf("run outcome missing or unexpected severity: %s", output.Bytes())
			}
		})
	}
}

func configurePhotoBackupWriteScenario(t *testing.T, custom bool) (selectedCache, defaultCache, tempRoot string) {
	t.Helper()

	parent := t.TempDir()
	home := filepath.Join(parent, "home")
	cacheBase := filepath.Join(parent, "os-cache")
	configBase := filepath.Join(parent, "os-config")
	tempRoot = filepath.Join(parent, "os-temp")
	for _, dir := range []string{home, cacheBase, configBase, tempRoot} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("create isolated %s: %v", dir, err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", cacheBase)
	t.Setenv("XDG_CONFIG_HOME", configBase)
	t.Setenv("TMPDIR", tempRoot)
	t.Setenv("TEMP", tempRoot)
	t.Setenv("TMP", tempRoot)
	if runtime.GOOS == "windows" {
		localAppData := filepath.Join(parent, "local-app-data")
		appData := filepath.Join(parent, "app-data")
		for _, dir := range []string{localAppData, appData} {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatalf("create isolated Windows profile directory: %v", err)
			}
		}
		t.Setenv("LOCALAPPDATA", localAppData)
		t.Setenv("APPDATA", appData)
		t.Setenv("USERPROFILE", home)
	}

	datadir.Set(filepath.Join(parent, "persistent-data"))
	datadir.SetCache("")
	t.Cleanup(func() {
		datadir.Set("")
		datadir.SetCache("")
	})
	var err error
	defaultCache, err = datadir.CacheDir()
	if err != nil {
		t.Fatalf("resolve isolated default cache: %v", err)
	}
	if custom {
		customBase := filepath.Join(parent, "custom-cache")
		if err := os.MkdirAll(customBase, 0o700); err != nil {
			t.Fatalf("create isolated custom cache base: %v", err)
		}
		datadir.SetCache(customBase)
	}
	selectedCache, err = datadir.CacheDir()
	if err != nil {
		t.Fatalf("resolve selected cache: %v", err)
	}
	return selectedCache, defaultCache, tempRoot
}

func TestStagePhotoBackupFileCanceledDuringCopyRemovesPartialStage(t *testing.T) {
	payload := bytes.Repeat([]byte{0x6d}, 2*(1<<20)+123)

	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		t.Run(cacheCase.name, func(t *testing.T) {
			selectedCache, defaultCache, tempRoot := configurePhotoBackupWriteScenario(t, cacheCase.custom)
			t.Setenv("TDRIVE_CACHE_TRACE", "1")

			sourceDir := filepath.Join(filepath.Dir(tempRoot), "photo-source")
			if err := os.MkdirAll(sourceDir, 0o700); err != nil {
				t.Fatalf("create photo source directory: %v", err)
			}
			sourcePath := filepath.Join(sourceDir, "cancel-during-copy.jpg")
			if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
				t.Fatalf("create photo-backup source: %v", err)
			}
			sourceInfo, err := os.Stat(sourcePath)
			if err != nil {
				t.Fatal(err)
			}
			asset := photobackup.Asset{
				Name:    "cancel-during-copy.jpg",
				Version: fmt.Sprintf("%d:%d", sourceInfo.ModTime().UnixNano(), sourceInfo.Size()),
				Size:    sourceInfo.Size(),
			}

			var trace bytes.Buffer
			previousLogger := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&trace, &slog.HandlerOptions{Level: slog.LevelDebug})))
			defer slog.SetDefault(previousLogger)

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			validations := 0
			canceledDuringWrite := false
			validateCache := func() error {
				validations++
				// The first three checks guard setup and OpenFile. The next check
				// is photoBackupWriter.Write immediately before its first buffer.
				if validations == 4 {
					canceledDuringWrite = true
					cancel()
				}
				return nil
			}
			staged, cleanup, stageErr := stagePhotoBackupFileWithValidator(
				ctx, sourcePath, asset, validateCache,
			)
			if staged != "" {
				cleanup()
			}
			if !errors.Is(stageErr, context.Canceled) {
				t.Fatalf("staging error = %v; want cancellation during copy", stageErr)
			}
			if !canceledDuringWrite || validations < 4 {
				t.Fatalf("cache validator calls = %d, canceled-during-write=%t; want cancellation on first writer check",
					validations, canceledDuringWrite)
			}
			if staged != "" {
				t.Fatalf("canceled staging published path %q", staged)
			}

			stageRoot := filepath.Join(selectedCache, photoBackupCacheRootName)
			remaining, err := os.ReadDir(stageRoot)
			if err != nil {
				t.Fatalf("read photo-backup staging root after cancellation: %v", err)
			}
			if len(remaining) != 0 {
				t.Fatalf("partial photo-backup resource directory remains after cancellation: %v", remaining)
			}
			logged := trace.String()
			if !strings.Contains(logged, "component=photo-backup-stage") ||
				!strings.Contains(logged, fmt.Sprintf("bytes=%d", 1<<20)) ||
				!strings.Contains(logged, "cache_dir="+selectedCache) {
				t.Fatalf("partial photo-backup write was not traced with selected cache and exact 1 MiB bytes: %s", logged)
			}
			if cacheCase.custom {
				defaultStageRoot := filepath.Join(defaultCache, photoBackupCacheRootName)
				if _, err := os.Lstat(defaultStageRoot); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("canceled photo staging touched unselected default cache %q: %v", defaultStageRoot, err)
				}
			}
			tempEntries, err := os.ReadDir(tempRoot)
			if err != nil {
				t.Fatalf("read isolated OS temp directory: %v", err)
			}
			if len(tempEntries) != 0 {
				t.Fatalf("canceled photo staging wrote to OS temp: %v", tempEntries)
			}
			sourceAfter, err := os.ReadFile(sourcePath)
			if err != nil || !bytes.Equal(sourceAfter, payload) {
				t.Fatalf("canceled staging changed original photo source: bytes=%d err=%v", len(sourceAfter), err)
			}
		})
	}
}

func TestStagePhotoBackupFileMeasuresSelectedCacheAndCleanupDefaultAndCustom(t *testing.T) {
	payload := bytes.Repeat([]byte("photo-backup-stage"), (1<<20)/len("photo-backup-stage")+17)
	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		t.Run(cacheCase.name, func(t *testing.T) {
			selectedCache, defaultCache, tempRoot := configurePhotoBackupWriteScenario(t, cacheCase.custom)
			t.Setenv("TDRIVE_CACHE_TRACE", "1")

			sourceDir := filepath.Join(filepath.Dir(tempRoot), "photo-source")
			if err := os.MkdirAll(sourceDir, 0o700); err != nil {
				t.Fatalf("create photo source directory: %v", err)
			}
			sourcePath := filepath.Join(sourceDir, "holiday.jpg")
			if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
				t.Fatalf("create photo-backup source: %v", err)
			}
			sourceInfo, err := os.Stat(sourcePath)
			if err != nil {
				t.Fatal(err)
			}
			asset := photobackup.Asset{
				Name:    "holiday.jpg",
				Version: fmt.Sprintf("%d:%d", sourceInfo.ModTime().UnixNano(), sourceInfo.Size()),
				Size:    sourceInfo.Size(),
			}

			var trace bytes.Buffer
			previousLogger := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&trace, &slog.HandlerOptions{Level: slog.LevelDebug})))
			defer slog.SetDefault(previousLogger)

			staged, cleanup, err := stagePhotoBackupFile(context.Background(), sourcePath, asset)
			if err != nil {
				t.Fatalf("stage photo-backup source: %v", err)
			}
			stageRoot := filepath.Join(selectedCache, photoBackupCacheRootName)
			resourceDir := filepath.Dir(staged)
			if filepath.Base(resourceDir) == "" || !strings.HasPrefix(filepath.Base(resourceDir), "resource-") {
				cleanup()
				t.Fatalf("staging directory = %q, want private resource-* child", resourceDir)
			}
			relative, err := filepath.Rel(stageRoot, staged)
			if err != nil || filepath.IsAbs(relative) || relative == ".." ||
				strings.HasPrefix(relative, ".."+string(os.PathSeparator)) ||
				filepath.ToSlash(relative) != filepath.ToSlash(filepath.Join(filepath.Base(resourceDir), asset.Name)) {
				cleanup()
				t.Fatalf("staged path %q is not an asset below selected cache root %q (relative=%q, err=%v)",
					staged, stageRoot, relative, err)
			}
			stagedInfo, err := os.Stat(staged)
			if err != nil {
				cleanup()
				t.Fatalf("stat staged photo: %v", err)
			}
			if stagedInfo.Size() != int64(len(payload)) {
				cleanup()
				t.Fatalf("staged photo size = %d, want %d", stagedInfo.Size(), len(payload))
			}
			if runtime.GOOS != "windows" && stagedInfo.Mode().Perm() != 0o600 {
				cleanup()
				t.Fatalf("staged photo mode = %04o, want private 0600", stagedInfo.Mode().Perm())
			}
			got, err := os.ReadFile(staged)
			if err != nil || !bytes.Equal(got, payload) {
				cleanup()
				t.Fatalf("staged photo bytes mismatch: got=%d err=%v want=%d", len(got), err, len(payload))
			}
			logged := trace.String()
			if !strings.Contains(logged, "component=photo-backup-stage") ||
				!strings.Contains(logged, fmt.Sprintf("bytes=%d", len(payload))) ||
				!strings.Contains(logged, "cache_dir="+selectedCache) {
				cleanup()
				t.Fatalf("photo-backup write was not traced with selected cache and exact bytes %d: %s", len(payload), logged)
			}
			if cacheCase.custom {
				defaultStageRoot := filepath.Join(defaultCache, photoBackupCacheRootName)
				if _, err := os.Lstat(defaultStageRoot); !errors.Is(err, os.ErrNotExist) {
					cleanup()
					t.Fatalf("photo-backup staging touched unselected default cache %q: %v", defaultStageRoot, err)
				}
			}
			tempEntries, err := os.ReadDir(tempRoot)
			if err != nil {
				cleanup()
				t.Fatalf("read isolated OS temp directory: %v", err)
			}
			if len(tempEntries) != 0 {
				cleanup()
				t.Fatalf("photo-backup staging wrote to OS temp: %v", tempEntries)
			}

			cleanup()
			if _, err := os.Lstat(resourceDir); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("photo-backup resource directory remains after cleanup: %v", err)
			}
			remaining, err := os.ReadDir(stageRoot)
			if err != nil {
				t.Fatalf("read photo-backup staging root after cleanup: %v", err)
			}
			if len(remaining) != 0 {
				t.Fatalf("photo-backup resource staging leaked after cleanup: %v", remaining)
			}
			sourceAfter, err := os.ReadFile(sourcePath)
			if err != nil || !bytes.Equal(sourceAfter, payload) {
				t.Fatalf("cleanup changed original photo source: bytes=%d err=%v", len(sourceAfter), err)
			}
		})
	}
}


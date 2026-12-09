package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"TDrive/backend/datadir"
)

func isolateDaemonCacheLocationEnvironment(t *testing.T) string {
	t.Helper()
	parent := t.TempDir()
	home := filepath.Join(parent, "home")
	cacheHome := filepath.Join(parent, "os-cache")
	configHome := filepath.Join(parent, "os-config")
	tempHome := filepath.Join(parent, "os-temp")
	localAppData := filepath.Join(parent, "local-app-data")
	appData := filepath.Join(parent, "app-data")
	for _, dir := range []string{home, cacheHome, configHome, tempHome, localAppData, appData} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("create isolated daemon environment %q: %v", dir, err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("TMPDIR", tempHome)
	t.Setenv("TEMP", tempHome)
	t.Setenv("TMP", tempHome)
	t.Setenv("LOCALAPPDATA", localAppData)
	t.Setenv("APPDATA", appData)
	t.Setenv("USERPROFILE", home)

	dataBase := filepath.Join(parent, "persistent-data")
	datadir.Set(dataBase)
	datadir.SetCache("")
	t.Cleanup(func() {
		datadir.Set("")
		datadir.SetCache("")
	})
	return parent
}

func sameDirectory(t *testing.T, got, want string) bool {
	t.Helper()
	gotInfo, err := os.Stat(got)
	if err != nil {
		t.Fatalf("stat actual directory %q: %v", got, err)
		return false
	}
	wantInfo, err := os.Stat(want)
	if err != nil {
		t.Fatalf("stat expected directory %q: %v", want, err)
		return false
	}
	if !gotInfo.IsDir() || !wantInfo.IsDir() {
		t.Fatalf("directory comparison requires directories: got %q (dir=%t), want %q (dir=%t)",
			got, gotInfo.IsDir(), want, wantInfo.IsDir())
		return false
	}
	return os.SameFile(gotInfo, wantInfo)
}

func TestDaemonLoadsSharedCacheLocationPreferenceBeforeWritingCacheFiles(t *testing.T) {
	parent := isolateDaemonCacheLocationEnvironment(t)
	dataDir, err := datadir.Dir()
	if err != nil {
		t.Fatalf("resolve isolated persistent data directory: %v", err)
	}
	defaultCache, err := datadir.DefaultCachePath()
	if err != nil {
		t.Fatalf("resolve default cache path: %v", err)
	}

	selectedBase := filepath.Join(parent, "selected-volume")
	if err := os.MkdirAll(selectedBase, 0o700); err != nil {
		t.Fatalf("create selected cache volume: %v", err)
	}
	marker := "daemon-shared-cache-volume-identity"
	if err := os.WriteFile(
		filepath.Join(selectedBase, datadir.CacheVolumeMarkerName),
		[]byte(marker+"\n"),
		0o600,
	); err != nil {
		t.Fatalf("write selected cache volume marker: %v", err)
	}
	preference, err := json.Marshal(map[string]string{
		"base": selectedBase,
		"marker": marker,
	})
	if err != nil {
		t.Fatalf("encode shared cache location preference: %v", err)
	}
	preferencePath := filepath.Join(dataDir, datadir.CacheLocationConfigName)
	if err := os.WriteFile(preferencePath, preference, 0o600); err != nil {
		t.Fatalf("write shared cache location preference: %v", err)
	}

	// This is the same loader called by daemon.Run before core.New, and by the
	// GUI startup path. Persist the preference rather than setting datadir's
	// process-local override directly.
	if err := datadir.LoadCustomCacheLocation(); err != nil {
		t.Fatalf("load GUI-saved cache preference in daemon: %v", err)
	}
	selectedCache, err := datadir.CacheDir()
	if err != nil {
		t.Fatalf("resolve daemon selected cache: %v", err)
	}
	if want := filepath.Join(selectedBase, "TDrive"); !sameDirectory(t, selectedCache, want) {
		t.Fatalf("daemon selected cache = %q, want persisted location %q", selectedCache, want)
	}

	payload := []byte("daemon upload cache staging")
	temp, err := datadir.CreateCacheTemp("tdrive-upload-daemon-*")
	if err != nil {
		t.Fatalf("create daemon upload staging file: %v", err)
	}
	tempPath := temp.Name()
	if !sameDirectory(t, filepath.Dir(tempPath), selectedCache) {
		_ = datadir.RemoveCacheTemp(temp)
		t.Fatalf("daemon staging path = %q, want selected cache %q", tempPath, selectedCache)
	}
	written, writeErr := temp.Write(payload)
	if writeErr != nil || written != len(payload) {
		_ = datadir.RemoveCacheTemp(temp)
		t.Fatalf("daemon staging write = %d bytes, err=%v; want %d", written, writeErr, len(payload))
	}
	info, err := temp.Stat()
	if err != nil || info.Size() != int64(len(payload)) {
		_ = datadir.RemoveCacheTemp(temp)
		t.Fatalf("daemon staging file size = %v, err=%v; want %d", info, err, len(payload))
	}
	if err := datadir.RemoveCacheTemp(temp); err != nil {
		t.Fatalf("remove daemon staging file: %v", err)
	}
	if _, err := os.Lstat(tempPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("daemon cache temp remains after cleanup: %v", err)
	}
	if _, err := os.Lstat(defaultCache); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("daemon created or used the unselected default cache %q: %v", defaultCache, err)
	}
	if _, err := os.Stat(preferencePath); err != nil {
		t.Fatalf("daemon cache writes changed the persistent preference: %v", err)
	}
}

func TestDaemonRestartSwitchesDefaultCacheToPersistedCustomLocation(t *testing.T) {
	parent := isolateDaemonCacheLocationEnvironment(t)
	dataDir, err := datadir.Dir()
	if err != nil {
		t.Fatalf("resolve persistent data directory: %v", err)
	}

	defaultCache, err := datadir.CacheDir()
	if err != nil {
		t.Fatalf("resolve default cache before selection: %v", err)
	}
	oldPayload := []byte("existing default-cache file must remain untouched")
	oldTemp, err := datadir.CreateCacheTemp("tdrive-upload-before-restart-*")
	if err != nil {
		t.Fatalf("create pre-selection cache file: %v", err)
	}
	oldPath := oldTemp.Name()
	written, err := oldTemp.Write(oldPayload)
	if err != nil || written != len(oldPayload) {
		_ = oldTemp.Close()
		t.Fatalf("write pre-selection file = %d bytes, err=%v; want %d", written, err, len(oldPayload))
	}
	if err := oldTemp.Close(); err != nil {
		t.Fatalf("close pre-selection file: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(oldPath) })
	defaultEntriesBefore, err := os.ReadDir(defaultCache)
	if err != nil {
		t.Fatalf("snapshot default cache before selection: %v", err)
	}
	if len(defaultEntriesBefore) != 1 || defaultEntriesBefore[0].Name() != filepath.Base(oldPath) {
		t.Fatalf("default cache before selection = %v, want only pre-existing temp %q",
			defaultEntriesBefore, filepath.Base(oldPath))
	}

	selectedBase := filepath.Join(parent, "custom-volume-after-restart")
	if err := os.MkdirAll(selectedBase, 0o700); err != nil {
		t.Fatalf("create new selected volume: %v", err)
	}
	marker := "default-to-custom-restart-volume"
	if err := os.WriteFile(
		filepath.Join(selectedBase, datadir.CacheVolumeMarkerName),
		[]byte(marker+"\n"),
		0o600,
	); err != nil {
		t.Fatalf("write new selected volume marker: %v", err)
	}
	preference, err := json.Marshal(map[string]string{"base": selectedBase, "marker": marker})
	if err != nil {
		t.Fatalf("encode new persisted cache preference: %v", err)
	}
	preferencePath := filepath.Join(dataDir, datadir.CacheLocationConfigName)
	if err := os.WriteFile(preferencePath, preference, 0o600); err != nil {
		t.Fatalf("persist new cache preference: %v", err)
	}

	// Clear the process-local choice as a restart would. Only the persisted
	// preference and selected-volume marker survive this transition.
	datadir.SetCache("")
	var startupWarning string
	if err := loadDaemonCacheLocation(func(format string, args ...any) {
		startupWarning = fmt.Sprintf(format, args...)
	}); err != nil {
		t.Fatalf("reload persisted custom location through daemon startup loader: %v", err)
	}
	if startupWarning != "" {
		t.Fatalf("valid persisted custom cache produced a daemon startup warning: %q", startupWarning)
	}
	selectedCache, err := datadir.CacheDir()
	if err != nil {
		t.Fatalf("resolve post-restart cache: %v", err)
	}
	if want := filepath.Join(selectedBase, "TDrive"); !sameDirectory(t, selectedCache, want) {
		t.Fatalf("post-restart selected cache = %q, want %q", selectedCache, want)
	}

	newPayload := []byte("new writes must use the post-restart custom cache")
	newTemp, err := datadir.CreateCacheTemp("tdrive-upload-after-restart-*")
	if err != nil {
		t.Fatalf("create post-restart upload temp: %v", err)
	}
	newPath := newTemp.Name()
	if !sameDirectory(t, filepath.Dir(newPath), selectedCache) {
		_ = datadir.RemoveCacheTemp(newTemp)
		t.Fatalf("post-restart temp = %q, want selected cache %q", newPath, selectedCache)
	}
	written, err = newTemp.Write(newPayload)
	if err != nil || written != len(newPayload) {
		_ = datadir.RemoveCacheTemp(newTemp)
		t.Fatalf("write post-restart temp = %d bytes, err=%v; want %d", written, err, len(newPayload))
	}
	info, err := newTemp.Stat()
	if err != nil || info.Size() != int64(len(newPayload)) {
		_ = datadir.RemoveCacheTemp(newTemp)
		t.Fatalf("post-restart temp size = %v, err=%v; want %d", info, err, len(newPayload))
	}
	if err := datadir.RemoveCacheTemp(newTemp); err != nil {
		t.Fatalf("remove post-restart temp: %v", err)
	}
	if _, err := os.Lstat(newPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("post-restart temp remains after cleanup: %v", err)
	}

	defaultEntriesAfter, err := os.ReadDir(defaultCache)
	if err != nil {
		t.Fatalf("read default cache after custom selection: %v", err)
	}
	if len(defaultEntriesAfter) != len(defaultEntriesBefore) {
		t.Fatalf("default cache entries after custom selection = %v, before = %v",
			defaultEntriesAfter, defaultEntriesBefore)
	}
	for i := range defaultEntriesBefore {
		if defaultEntriesAfter[i].Name() != defaultEntriesBefore[i].Name() {
			t.Fatalf("default cache changed after custom selection: before=%v after=%v",
				defaultEntriesBefore, defaultEntriesAfter)
		}
	}
	if got, err := os.ReadFile(oldPath); err != nil || !bytes.Equal(got, oldPayload) {
		t.Fatalf("pre-existing default-cache file changed after selection: bytes=%d err=%v", len(got), err)
	}
	customEntries, err := os.ReadDir(selectedCache)
	if err != nil {
		t.Fatalf("read custom cache after staged-temp cleanup: %v", err)
	}
	if len(customEntries) != 0 {
		t.Fatalf("custom cache leaked post-restart staging files: %v", customEntries)
	}
	if _, err := os.Stat(preferencePath); err != nil {
		t.Fatalf("persisted cache preference missing after restart simulation: %v", err)
	}
}

func TestDaemonSwitchesCustomCacheBackToDefault(t *testing.T) {
	parent := isolateDaemonCacheLocationEnvironment(t)
	dataDir, err := datadir.Dir()
	if err != nil {
		t.Fatalf("resolve persistent data directory: %v", err)
	}
	defaultCache, err := datadir.DefaultCachePath()
	if err != nil {
		t.Fatalf("resolve OS-default cache path: %v", err)
	}

	customBase := filepath.Join(parent, "custom-volume-before-default")
	if err := os.MkdirAll(customBase, 0o700); err != nil {
		t.Fatalf("create custom cache volume: %v", err)
	}
	marker := "custom-to-default-restart-volume"
	if err := os.WriteFile(filepath.Join(customBase, datadir.CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
		t.Fatalf("write custom cache marker: %v", err)
	}
	preference, err := json.Marshal(map[string]string{"base": customBase, "marker": marker})
	if err != nil {
		t.Fatalf("encode custom cache preference: %v", err)
	}
	preferencePath := filepath.Join(dataDir, datadir.CacheLocationConfigName)
	if err := os.WriteFile(preferencePath, preference, 0o600); err != nil {
		t.Fatalf("persist custom cache preference: %v", err)
	}
	if err := datadir.LoadCustomCacheLocation(); err != nil {
		t.Fatalf("load custom cache preference: %v", err)
	}
	customCache, err := datadir.CacheDir()
	if err != nil {
		t.Fatalf("resolve selected custom cache: %v", err)
	}
	if want := filepath.Join(customBase, "TDrive"); !sameDirectory(t, customCache, want) {
		t.Fatalf("selected custom cache = %q, want %q", customCache, want)
	}

	oldPayload := []byte("pre-existing custom-cache data must survive switching back")
	oldTemp, err := datadir.CreateCacheTemp("tdrive-upload-before-default-switch-*")
	if err != nil {
		t.Fatalf("create pre-switch custom-cache temp: %v", err)
	}
	oldPath := oldTemp.Name()
	written, err := oldTemp.Write(oldPayload)
	if err != nil || written != len(oldPayload) {
		_ = oldTemp.Close()
		t.Fatalf("write pre-switch custom temp = %d bytes, err=%v; want %d", written, err, len(oldPayload))
	}
	if err := oldTemp.Close(); err != nil {
		t.Fatalf("close pre-switch custom temp: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(oldPath) })
	customEntriesBefore, err := os.ReadDir(customCache)
	if err != nil {
		t.Fatalf("snapshot custom cache before switching: %v", err)
	}
	if len(customEntriesBefore) != 1 || customEntriesBefore[0].Name() != filepath.Base(oldPath) {
		t.Fatalf("custom cache before switch = %v, want only old temp %q", customEntriesBefore, filepath.Base(oldPath))
	}

	// Removing the preference and clearing the process-local override models
	// choosing "Use default" and then restarting the daemon.
	if err := os.Remove(preferencePath); err != nil {
		t.Fatalf("remove saved custom cache preference: %v", err)
	}
	datadir.SetCache("")
	var startupWarning string
	if err := loadDaemonCacheLocation(func(format string, args ...any) {
		startupWarning = fmt.Sprintf(format, args...)
	}); err != nil {
		t.Fatalf("load default-cache state through daemon startup loader after preference removal: %v", err)
	}
	if startupWarning != "" {
		t.Fatalf("removed custom preference produced a daemon startup warning: %q", startupWarning)
	}
	selectedDefault, err := datadir.CacheDir()
	if err != nil {
		t.Fatalf("resolve default cache after switch: %v", err)
	}
	if !sameDirectory(t, selectedDefault, defaultCache) {
		t.Fatalf("cache after custom-to-default switch = %q, want OS default %q", selectedDefault, defaultCache)
	}

	newPayload := []byte("new uploads must use default after preference removal")
	newTemp, err := datadir.CreateCacheTemp("tdrive-upload-after-default-switch-*")
	if err != nil {
		t.Fatalf("create post-switch default-cache temp: %v", err)
	}
	newPath := newTemp.Name()
	if !sameDirectory(t, filepath.Dir(newPath), defaultCache) {
		_ = datadir.RemoveCacheTemp(newTemp)
		t.Fatalf("new temp = %q, want OS-default cache %q", newPath, defaultCache)
	}
	written, err = newTemp.Write(newPayload)
	if err != nil || written != len(newPayload) {
		_ = datadir.RemoveCacheTemp(newTemp)
		t.Fatalf("write post-switch default temp = %d bytes, err=%v; want %d", written, err, len(newPayload))
	}
	info, err := newTemp.Stat()
	if err != nil || info.Size() != int64(len(newPayload)) {
		_ = datadir.RemoveCacheTemp(newTemp)
		t.Fatalf("post-switch default temp size = %v, err=%v; want %d", info, err, len(newPayload))
	}
	if err := datadir.RemoveCacheTemp(newTemp); err != nil {
		t.Fatalf("remove post-switch default temp: %v", err)
	}
	if _, err := os.Lstat(newPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("post-switch default temp remains after cleanup: %v", err)
	}

	customEntriesAfter, err := os.ReadDir(customCache)
	if err != nil {
		t.Fatalf("read custom cache after switch to default: %v", err)
	}
	if len(customEntriesAfter) != len(customEntriesBefore) ||
		customEntriesAfter[0].Name() != customEntriesBefore[0].Name() {
		t.Fatalf("custom cache entries changed after switch: before=%v after=%v",
			customEntriesBefore, customEntriesAfter)
	}
	if got, err := os.ReadFile(oldPath); err != nil || !bytes.Equal(got, oldPayload) {
		t.Fatalf("old custom-cache file changed after switch: bytes=%d err=%v", len(got), err)
	}
	defaultEntries, err := os.ReadDir(defaultCache)
	if err != nil {
		t.Fatalf("read OS-default cache after switch: %v", err)
	}
	if len(defaultEntries) != 0 {
		t.Fatalf("default-cache staging files leaked after switch: %v", defaultEntries)
	}
	if _, err := os.Stat(preferencePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("custom cache preference remains after Use default: %v", err)
	}
}

func TestDaemonMissingCustomCacheVolumeFailsClosedAndWarnsWithoutWrites(t *testing.T) {
	parent := isolateDaemonCacheLocationEnvironment(t)
	dataDir, err := datadir.Dir()
	if err != nil {
		t.Fatalf("resolve persistent data directory: %v", err)
	}
	defaultCache, err := datadir.DefaultCachePath()
	if err != nil {
		t.Fatalf("resolve OS-default cache path: %v", err)
	}

	selectedBase := filepath.Join(parent, "missing-selected-volume")
	if err := os.MkdirAll(selectedBase, 0o700); err != nil {
		t.Fatalf("create selected volume before simulated unplug: %v", err)
	}
	marker := "daemon-missing-volume-identity"
	if err := os.WriteFile(filepath.Join(selectedBase, datadir.CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
		t.Fatalf("write selected volume marker: %v", err)
	}
	preference, err := json.Marshal(map[string]string{"base": selectedBase, "marker": marker})
	if err != nil {
		t.Fatalf("encode missing-volume preference: %v", err)
	}
	preferencePath := filepath.Join(dataDir, datadir.CacheLocationConfigName)
	if err := os.WriteFile(preferencePath, preference, 0o600); err != nil {
		t.Fatalf("persist missing-volume cache preference: %v", err)
	}
	// The preference still points at the original mounted location, but that
	// mount is gone. Its path now has no directory and must not fall back.
	if err := os.RemoveAll(selectedBase); err != nil {
		t.Fatalf("simulate selected-volume removal: %v", err)
	}
	dataEntriesBefore, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("snapshot persistent data before daemon startup: %v", err)
	}

	var warning string
	loadErr := loadDaemonCacheLocation(func(format string, args ...any) {
		warning = fmt.Sprintf(format, args...)
	})
	if loadErr == nil {
		t.Fatal("daemon cache loader accepted a missing custom volume")
	}
	if !strings.Contains(warning, "configured cache location could not be loaded") ||
		!strings.Contains(warning, "configured cache location is unavailable") {
		t.Fatalf("daemon startup warning = %q, want missing-volume notice and cause", warning)
	}
	if _, err := datadir.CacheDir(); err == nil {
		t.Fatal("cache operations succeeded after configured custom volume disappeared")
	}
	if _, err := os.Lstat(defaultCache); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("daemon fell back to or created OS-default cache %q: %v", defaultCache, err)
	}
	tempRoot := filepath.Join(parent, "os-temp")
	tempEntries, err := os.ReadDir(tempRoot)
	if err != nil {
		t.Fatalf("read isolated OS temp directory: %v", err)
	}
	if len(tempEntries) != 0 {
		t.Fatalf("daemon wrote to OS temp after custom volume disappeared: %v", tempEntries)
	}
	if _, err := os.Lstat(selectedBase); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("daemon recreated unavailable selected-volume mount point %q: %v", selectedBase, err)
	}
	dataEntriesAfter, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("read persistent data after fail-closed startup: %v", err)
	}
	if len(dataEntriesAfter) != len(dataEntriesBefore) {
		t.Fatalf("persistent data entries changed on missing-volume startup: before=%v after=%v",
			dataEntriesBefore, dataEntriesAfter)
	}
	for i := range dataEntriesBefore {
		if dataEntriesAfter[i].Name() != dataEntriesBefore[i].Name() {
			t.Fatalf("persistent data changed on missing-volume startup: before=%v after=%v",
				dataEntriesBefore, dataEntriesAfter)
		}
	}
}

func TestDaemonMalformedCacheLocationPreferenceFailsClosedWithoutWrites(t *testing.T) {
	parent := isolateDaemonCacheLocationEnvironment(t)
	dataDir, err := datadir.Dir()
	if err != nil {
		t.Fatalf("resolve persistent data directory: %v", err)
	}
	defaultCache, err := datadir.DefaultCachePath()
	if err != nil {
		t.Fatalf("resolve OS-default cache path: %v", err)
	}

	preferencePath := filepath.Join(dataDir, datadir.CacheLocationConfigName)
	malformed := []byte("{\"base\":")
	if err := os.WriteFile(preferencePath, malformed, 0o600); err != nil {
		t.Fatalf("write malformed shared cache preference: %v", err)
	}
	dataEntriesBefore, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("snapshot persistent data before daemon startup: %v", err)
	}

	var warning string
	loadErr := loadDaemonCacheLocation(func(format string, args ...any) {
		warning = fmt.Sprintf(format, args...)
	})
	if loadErr == nil {
		t.Fatal("daemon accepted a truncated cache location preference")
	}
	if !strings.Contains(warning, "configured cache location could not be loaded") ||
		!strings.Contains(warning, "parse cache location preference") {
		t.Fatalf("daemon startup warning = %q; want malformed-preference fail-closed notice", warning)
	}
	if !datadir.CustomCacheConfigured() {
		t.Fatal("malformed persisted preference did not retain an explicit fail-closed cache override")
	}
	if _, err := datadir.CacheDir(); err == nil {
		t.Fatal("cache operations succeeded after malformed preference; expected fail-closed behavior")
	}
	if _, err := os.Lstat(defaultCache); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("daemon fell back to or created OS-default cache %q: %v", defaultCache, err)
	}

	tempRoot := filepath.Join(parent, "os-temp")
	tempEntries, err := os.ReadDir(tempRoot)
	if err != nil {
		t.Fatalf("read isolated OS temp directory: %v", err)
	}
	if len(tempEntries) != 0 {
		t.Fatalf("daemon wrote to OS temp after malformed preference: %v", tempEntries)
	}
	dataEntriesAfter, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("read persistent data after malformed-preference startup: %v", err)
	}
	if len(dataEntriesAfter) != len(dataEntriesBefore) {
		t.Fatalf("persistent data entries changed after malformed-preference startup: before=%v after=%v",
			dataEntriesBefore, dataEntriesAfter)
	}
	for i := range dataEntriesBefore {
		if dataEntriesAfter[i].Name() != dataEntriesBefore[i].Name() {
			t.Fatalf("persistent data changed after malformed-preference startup: before=%v after=%v",
				dataEntriesBefore, dataEntriesAfter)
		}
	}
	preferenceAfter, err := os.ReadFile(preferencePath)
	if err != nil || !bytes.Equal(preferenceAfter, malformed) {
		t.Fatalf("daemon rewrote malformed cache preference: bytes=%d err=%v", len(preferenceAfter), err)
	}
}

func TestDaemonReplacementCacheVolumeFailsClosedWithoutWrites(t *testing.T) {
	parent := isolateDaemonCacheLocationEnvironment(t)
	dataDir, err := datadir.Dir()
	if err != nil {
		t.Fatalf("resolve persistent data directory: %v", err)
	}
	defaultCache, err := datadir.DefaultCachePath()
	if err != nil {
		t.Fatalf("resolve OS-default cache path: %v", err)
	}

	selectedBase := filepath.Join(parent, "replaced-selected-volume")
	if err := os.MkdirAll(selectedBase, 0o700); err != nil {
		t.Fatalf("create selected volume mountpoint: %v", err)
	}
	originalMarker := "daemon-original-volume-identity"
	markerPath := filepath.Join(selectedBase, datadir.CacheVolumeMarkerName)
	if err := os.WriteFile(markerPath, []byte(originalMarker+"\n"), 0o600); err != nil {
		t.Fatalf("write original volume marker: %v", err)
	}
	preference, err := json.Marshal(map[string]string{"base": selectedBase, "marker": originalMarker})
	if err != nil {
		t.Fatalf("encode selected-volume preference: %v", err)
	}
	preferencePath := filepath.Join(dataDir, datadir.CacheLocationConfigName)
	if err := os.WriteFile(preferencePath, preference, 0o600); err != nil {
		t.Fatalf("persist selected-volume preference: %v", err)
	}

	// The old mountpoint still exists, but a different volume is now mounted
	// there. Path existence alone must not authorize writes to the replacement.
	replacementMarker := "daemon-replacement-volume-identity"
	if err := os.WriteFile(markerPath, []byte(replacementMarker+"\n"), 0o600); err != nil {
		t.Fatalf("replace mounted-volume identity marker: %v", err)
	}
	dataEntriesBefore, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("snapshot persistent data before daemon startup: %v", err)
	}
	markerBefore, err := os.ReadFile(markerPath)
	if err != nil {
		t.Fatalf("read replacement marker before daemon startup: %v", err)
	}

	var warning string
	loadErr := loadDaemonCacheLocation(func(format string, args ...any) {
		warning = fmt.Sprintf(format, args...)
	})
	if loadErr == nil {
		t.Fatal("daemon accepted a replacement volume mounted at the saved cache path")
	}
	if !strings.Contains(warning, "configured cache location could not be loaded") ||
		!strings.Contains(warning, "configured cache volume identity does not match the selected volume") {
		t.Fatalf("daemon startup warning = %q; want replacement-volume identity mismatch", warning)
	}
	if !datadir.CustomCacheConfigured() {
		t.Fatal("replacement-volume mismatch did not retain an explicit fail-closed cache override")
	}
	if _, err := datadir.CacheDir(); err == nil {
		t.Fatal("cache operations succeeded on a different volume mounted at the saved path")
	}
	if _, err := os.Lstat(defaultCache); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("daemon fell back to or created OS-default cache %q: %v", defaultCache, err)
	}
	if _, err := os.Lstat(filepath.Join(selectedBase, "TDrive")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("daemon created a TDrive cache child on the replacement volume: %v", err)
	}

	tempRoot := filepath.Join(parent, "os-temp")
	tempEntries, err := os.ReadDir(tempRoot)
	if err != nil {
		t.Fatalf("read isolated OS temp directory: %v", err)
	}
	if len(tempEntries) != 0 {
		t.Fatalf("daemon wrote to OS temp after volume identity mismatch: %v", tempEntries)
	}
	dataEntriesAfter, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("read persistent data after replacement-volume startup: %v", err)
	}
	if len(dataEntriesAfter) != len(dataEntriesBefore) {
		t.Fatalf("persistent data entries changed after replacement-volume startup: before=%v after=%v",
			dataEntriesBefore, dataEntriesAfter)
	}
	for i := range dataEntriesBefore {
		if dataEntriesAfter[i].Name() != dataEntriesBefore[i].Name() {
			t.Fatalf("persistent data changed after replacement-volume startup: before=%v after=%v",
				dataEntriesBefore, dataEntriesAfter)
		}
	}
	preferenceAfter, err := os.ReadFile(preferencePath)
	if err != nil || !bytes.Equal(preferenceAfter, preference) {
		t.Fatalf("daemon rewrote saved cache preference: bytes=%d err=%v", len(preferenceAfter), err)
	}
	markerAfter, err := os.ReadFile(markerPath)
	if err != nil || !bytes.Equal(markerAfter, markerBefore) {
		t.Fatalf("daemon rewrote replacement volume marker: bytes=%d err=%v", len(markerAfter), err)
	}
}

func TestDaemonUnavailableCustomCacheDoesNotFallbackOrWriteTemp(t *testing.T) {
	parent := isolateDaemonCacheLocationEnvironment(t)
	dataDir, err := datadir.Dir()
	if err != nil {
		t.Fatalf("resolve persistent data directory: %v", err)
	}
	defaultCache, err := datadir.DefaultCachePath()
	if err != nil {
		t.Fatalf("resolve OS-default cache path: %v", err)
	}

	selectedBase := filepath.Join(parent, "read-only-custom-volume")
	if err := os.MkdirAll(selectedBase, 0o700); err != nil {
		t.Fatalf("create selected cache volume: %v", err)
	}
	marker := "daemon-read-only-volume-identity"
	if err := os.WriteFile(filepath.Join(selectedBase, datadir.CacheVolumeMarkerName), []byte(marker+"\n"), 0o600); err != nil {
		t.Fatalf("write selected cache volume marker: %v", err)
	}
	preference, err := json.Marshal(map[string]string{"base": selectedBase, "marker": marker})
	if err != nil {
		t.Fatalf("encode read-only cache preference: %v", err)
	}
	preferencePath := filepath.Join(dataDir, datadir.CacheLocationConfigName)
	if err := os.WriteFile(preferencePath, preference, 0o600); err != nil {
		t.Fatalf("persist read-only cache preference: %v", err)
	}
	cacheChild := filepath.Join(selectedBase, "TDrive")
	var windowsSentinel []byte
	if runtime.GOOS == "windows" {
		// chmod does not make Windows directories read-only. A regular file
		// at the cache-child path deterministically makes that selected child
		// unusable while preserving the real selected-volume marker.
		windowsSentinel = []byte("not a cache directory")
		if err := os.WriteFile(cacheChild, windowsSentinel, 0o600); err != nil {
			t.Fatalf("create unusable Windows cache-child sentinel: %v", err)
		}
	} else {
		if err := os.Chmod(selectedBase, 0o500); err != nil {
			t.Fatalf("make selected cache root read-only: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(selectedBase, 0o700) })
	}

	// The selected volume and marker are readable and valid. On POSIX the
	// read-only base prevents child creation; on Windows a file occupies the
	// child path. Both conditions must fail closed rather than fall back.
	loadErr := datadir.LoadCustomCacheLocation()
	if runtime.GOOS == "windows" {
		if loadErr == nil || !strings.Contains(loadErr.Error(), "configured cache directory is not a real directory") {
			t.Fatalf("Windows cache preference load error = %v; want regular-file TDrive child to be rejected", loadErr)
		}
	} else if loadErr != nil {
		t.Fatalf("load readable read-only cache preference: %v", loadErr)
	}
	if _, err := datadir.CacheDir(); err == nil {
		t.Fatal("read-only custom cache unexpectedly created or opened a writable TDrive cache")
	}
	if runtime.GOOS == "windows" {
		got, err := os.ReadFile(cacheChild)
		if err != nil || !bytes.Equal(got, windowsSentinel) {
			t.Fatalf("cache failure changed Windows sentinel child: bytes=%q err=%v", got, err)
		}
	} else if _, err := os.Lstat(cacheChild); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read-only custom volume gained a TDrive cache child: %v", err)
	}
	if _, err := os.Lstat(defaultCache); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read-only custom cache fell back to OS-default cache %q: %v", defaultCache, err)
	}

	customEntries, err := os.ReadDir(selectedBase)
	if err != nil {
		t.Fatalf("read read-only custom root: %v", err)
	}
	wantEntries := map[string]bool{datadir.CacheVolumeMarkerName: true}
	if runtime.GOOS == "windows" {
		wantEntries["TDrive"] = true
	}
	if len(customEntries) != len(wantEntries) {
		t.Fatalf("unusable custom root entries = %v, want exactly %v", customEntries, wantEntries)
	}
	for _, entry := range customEntries {
		if !wantEntries[entry.Name()] {
			t.Fatalf("unexpected entry in unusable custom cache root: %q", entry.Name())
		}
	}
	tempRoot := filepath.Join(parent, "os-temp")
	tempEntries, err := os.ReadDir(tempRoot)
	if err != nil {
		t.Fatalf("read isolated OS temp root: %v", err)
	}
	if len(tempEntries) != 0 {
		t.Fatalf("read-only custom cache failure spilled to OS temp: %v", tempEntries)
	}
	dataEntries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("read persistent preference directory: %v", err)
	}
	if len(dataEntries) != 1 || dataEntries[0].Name() != datadir.CacheLocationConfigName {
		t.Fatalf("persistent data entries after read-only failure = %v, want only cache preference", dataEntries)
	}
}


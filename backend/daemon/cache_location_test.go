package daemon

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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
	if want := filepath.Join(selectedBase, "TDrive"); filepath.Clean(selectedCache) != filepath.Clean(want) {
		t.Fatalf("daemon selected cache = %q, want persisted location %q", selectedCache, want)
	}

	payload := []byte("daemon upload cache staging")
	temp, err := datadir.CreateCacheTemp("tdrive-upload-daemon-*")
	if err != nil {
		t.Fatalf("create daemon upload staging file: %v", err)
	}
	tempPath := temp.Name()
	if filepath.Clean(filepath.Dir(tempPath)) != filepath.Clean(selectedCache) {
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

package app

import (
	"errors"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"

	"TDrive/backend/datadir"
	"TDrive/backend/updater"
)

func TestUpdateCleanupDoesNotStartAfterMountStartupFailure(t *testing.T) {
	t.Parallel()

	cleanupCalls := 0
	started := scheduleUpdateCleanup(
		errors.New("mount controller unavailable"),
		func() error {
			cleanupCalls++
			return nil
		},
	)

	if started {
		t.Fatal("update cleanup was scheduled after mount startup failed")
	}
	if cleanupCalls != 0 {
		t.Fatalf("update cleanup calls = %d, want 0", cleanupCalls)
	}
}

func TestStoreUpdatesNeverUseGitHubInstaller(t *testing.T) {
	t.Parallel()
	shell := &updateTestShell{}
	svc := newUpdateService(nil, shell, nil, "2.1.0")
	svc.storeManaged = true
	svc.initUpdater()
	if svc.service != nil || !svc.AppVersion().StoreManaged {
		t.Fatal("Store install initialized the GitHub updater")
	}
	for _, state := range []updater.State{svc.GetUpdateState(), svc.CheckForUpdate()} {
		if state.Phase != updater.PhaseDisabled || state.CurrentVersion != "2.1.0" {
			t.Fatalf("Store update state = %+v", state)
		}
	}
	for _, action := range []func() error{svc.DownloadUpdate, svc.InstallUpdateAndRestart} {
		if err := action(); !errors.Is(err, updater.ErrDisabled) {
			t.Fatalf("Store update action = %v, want disabled", err)
		}
	}
	svc.CancelUpdateDownload()
	svc.finishCleanup(nil)
	svc.OpenUpdatePage()
	if shell.url != "ms-windows-store://pdp/?productid=9PK3XTTDC0C0" || shell.quitCalled {
		t.Fatalf("Store update action opened %q, quit=%v", shell.url, shell.quitCalled)
	}
}

// Native CI runs this executable outside MSIX, so it also exercises Windows'
// no-package result rather than only the injected Store policy case above.
func TestUpdaterUsesConfiguredCacheLocation(t *testing.T) {
	if goruntime.GOOS == "android" || goruntime.GOOS == "ios" {
		t.Skip("desktop updater is disabled on mobile")
	}
	oldBase := datadir.CacheBase()
	t.Cleanup(func() { datadir.SetCache(oldBase) })
	base := t.TempDir()
	datadir.SetCache(base)

	updatesDir := filepath.Join(base, "TDrive", "updates")
	if err := os.MkdirAll(updatesDir, 0o700); err != nil {
		t.Fatal(err)
	}
	stalePayload := filepath.Join(updatesDir, "TDrive-v1.0.0-test.zip")
	if err := os.WriteFile(stalePayload, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := newUpdateService(nil, &updateTestShell{}, nil, "2.1.0")
	svc.initUpdater()
	if svc.service == nil {
		t.Fatal("updater was not initialized")
	}
	defer svc.service.Close()

	if _, err := os.Stat(stalePayload); !os.IsNotExist(err) {
		t.Fatalf("stale updater payload in configured cache was not pruned: %v", err)
	}
}

func TestUpdaterDoesNotFallBackWhenCustomCacheIsUnavailable(t *testing.T) {
	if goruntime.GOOS == "android" || goruntime.GOOS == "ios" {
		t.Skip("desktop updater is disabled on mobile")
	}
	oldBase := datadir.CacheBase()
	t.Cleanup(func() { datadir.SetCache(oldBase) })
	missing := filepath.Join(t.TempDir(), "unmounted-cache-volume")
	datadir.SetCustomCache(missing, "expected-cache-volume-marker")

	svc := newUpdateService(nil, &updateTestShell{}, nil, "2.1.0")
	svc.initUpdater()
	if svc.service != nil {
		t.Fatal("updater initialized with an unavailable custom cache volume")
	}
	if state := svc.GetUpdateState(); state.Phase != updater.PhaseDisabled {
		t.Fatalf("updater state = %+v, want disabled", state)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("unavailable cache root was recreated: %v", err)
	}
}

func TestUpdaterDoesNotFallBackWhenDefaultCacheOverlapsPersistentData(t *testing.T) {
	if goruntime.GOOS != "windows" && goruntime.GOOS != "linux" {
		t.Skip("environment-controlled default cache roots are tested on Windows and Linux")
	}
	root := t.TempDir()
	if goruntime.GOOS == "windows" {
		// Go reads APPDATA for UserConfigDir and LOCALAPPDATA for
		// UserCacheDir. A launcher or service manager can accidentally make
		// them equal; updater.New must not bypass datadir's overlap guard.
		t.Setenv("APPDATA", root)
		t.Setenv("LOCALAPPDATA", root)
	} else {
		t.Setenv("XDG_CONFIG_HOME", root)
		t.Setenv("XDG_CACHE_HOME", root)
	}

	oldCacheBase := datadir.CacheBase()
	datadir.Set("")
	datadir.SetCache("")
	t.Cleanup(func() {
		datadir.Set("")
		datadir.SetCache(oldCacheBase)
	})
	dataDir, err := datadir.Dir()
	if err != nil {
		t.Fatalf("resolve persistent data directory: %v", err)
	}

	svc := newUpdateService(nil, &updateTestShell{}, nil, "2.1.0")
	svc.initUpdater()
	if svc.service != nil {
		t.Fatal("updater initialized after the default cache overlap guard rejected the OS cache")
	}
	if _, err := os.Lstat(filepath.Join(dataDir, "updates")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("updater bypassed the cache overlap guard and created an updates directory in persistent data: %v", err)
	}
}

func TestUnpackagedBuildRetainsGitHubUpdates(t *testing.T) {
	t.Parallel()
	svc := newUpdateService(nil, &updateTestShell{}, nil, "2.1.0")
	if svc.AppVersion().StoreManaged {
		t.Fatal("unpackaged test process was detected as Store managed")
	}
}

type updateTestShell struct {
	url        string
	quitCalled bool
}

func (s *updateTestShell) quit()              { s.quitCalled = true }
func (s *updateTestShell) openURL(url string) { s.url = url }

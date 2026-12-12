package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
	"testing/synctest"
	"time"

	"TDrive/backend"
	"TDrive/backend/core"
	"TDrive/backend/datadir"
	"TDrive/backend/processlock"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func preserveGoMemoryLimit(t *testing.T) int64 {
	t.Helper()
	previous := debug.SetMemoryLimit(-1)
	// Reading the previous value temporarily sets the runtime limit to MaxInt64.
	// Restore it immediately so the test does not discard an existing GOMEMLIMIT.
	debug.SetMemoryLimit(previous)
	t.Cleanup(func() { debug.SetMemoryLimit(previous) })
	return previous
}


func TestPreserveGoMemoryLimitReturnsAndRestoresPreviousValue(t *testing.T) {
	const configuredLimit = int64(256 << 20)
	original := debug.SetMemoryLimit(configuredLimit)
	t.Cleanup(func() { debug.SetMemoryLimit(original) })

	if got := preserveGoMemoryLimit(t); got != configuredLimit {
		t.Fatalf("captured limit = %d, want pre-existing limit %d", got, configuredLimit)
	}
	current := debug.SetMemoryLimit(-1)
	debug.SetMemoryLimit(current)
	if current != configuredLimit {
		t.Fatalf("runtime limit after helper = %d, want preserved limit %d", current, configuredLimit)
	}
}

func TestBackendReadinessWaitsForStartupPublication(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := NewApp("test")
		result := make(chan error, 1)
		go func() { result <- app.WaitForBackendReady(t.Context()) }()
		synctest.Wait()
		select {
		case err := <-result:
			t.Fatalf("readiness returned before startup: %v", err)
		default:
		}
		app.engine = &core.Engine{}
		app.finishBackendStartup(nil)
		if err := <-result; err != nil {
			t.Fatalf("readiness after publication: %v", err)
		}
		if err := app.WaitForBackendReady(t.Context()); err != nil {
			t.Fatalf("subsequent readiness: %v", err)
		}
	})
}

func TestBackendReadinessPropagatesStartupFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := NewApp("test")
		result := make(chan error, 1)
		go func() { result <- app.WaitForBackendReady(t.Context()) }()
		synctest.Wait()
		failure := errors.New("initialize database: permission denied")
		app.finishBackendStartup(failure)
		if err := <-result; !errors.Is(err, failure) {
			t.Fatalf("readiness error = %v, want startup failure", err)
		}
		if err := app.WaitForBackendReady(t.Context()); !errors.Is(err, failure) {
			t.Fatalf("subsequent readiness error = %v, want startup failure", err)
		}
	})
}

func TestPersonalDrivePreparationCanCancelWhileBackendStarts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := NewApp("test")
		ctx, cancel := context.WithCancel(t.Context())
		result := make(chan error, 1)
		go func() {
			_, err := app.drives.PreparePersonalDrive(ctx)
			result <- err
		}()
		synctest.Wait()
		select {
		case err := <-result:
			t.Fatalf("saved-drive preparation returned before readiness: %v", err)
		default:
		}
		cancel()
		if err := <-result; !errors.Is(err, context.Canceled) {
			t.Fatalf("preparation error = %v, want cancellation", err)
		}
	})
}

func TestBackendShutdownUnblocksReadiness(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := NewApp("test")
		result := make(chan error, 1)
		go func() { result <- app.WaitForBackendReady(t.Context()) }()
		synctest.Wait()
		if err := app.ServiceShutdown(); err != nil {
			t.Fatalf("shutdown: %v", err)
		}
		if err := <-result; !errors.Is(err, context.Canceled) {
			t.Fatalf("readiness after shutdown = %v, want cancellation", err)
		}
	})
}

func TestBackendStartupLockFailureReleasesReadiness(t *testing.T) {
	preserveGoMemoryLimit(t)
	datadir.Set(t.TempDir())
	t.Cleanup(func() { datadir.Set("") })
	lock, err := processlock.Acquire("test")
	if err != nil {
		t.Fatalf("acquire existing owner: %v", err)
	}
	t.Cleanup(func() {
		if err := lock.Release(); err != nil {
			t.Errorf("release existing owner: %v", err)
		}
	})
	app := NewApp("test")
	if err := app.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatalf("startup: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := app.WaitForBackendReady(ctx); !errors.Is(err, processlock.ErrAlreadyRunning) {
		t.Fatalf("readiness = %v, want existing backend owner", err)
	}
}

func TestUnavailableCustomCacheDoesNotBlockBackendStartup(t *testing.T) {
	previousLimit := preserveGoMemoryLimit(t)
	datadir.Set(t.TempDir())
	t.Cleanup(func() { datadir.Set("") })
	cacheBase := filepath.Join(t.TempDir(), "cache-blocker")
	if err := os.WriteFile(cacheBase, []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("write cache blocker: %v", err)
	}
	if err := saveCacheLocation(cacheBase, "test-volume-marker"); err != nil {
		t.Fatalf("save unavailable cache preference: %v", err)
	}
	datadir.SetCache("")

	app := NewApp("test")
	if err := app.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatalf("startup: %v", err)
	}
	appliedLimit := debug.SetMemoryLimit(-1)
	debug.SetMemoryLimit(appliedLimit)
	if appliedLimit <= 0 || appliedLimit >= previousLimit {
		t.Fatalf("successful backend startup limit = %d, want a positive value below the previous limit %d", appliedLimit, previousLimit)
	}
	stopped := false
	t.Cleanup(func() {
		if !stopped {
			if err := app.ServiceShutdown(); err != nil {
				t.Errorf("shutdown: %v", err)
			}
		}
		// The production process exits after ServiceShutdown, but the test
		// runner continues and must explicitly release SQLite's file handle
		// before testing.T removes the temporary data directory (notably on
		// Windows, where an open database prevents TempDir cleanup).
		if backend.DB != nil {
			if err := backend.DB.Close(); err != nil {
				t.Errorf("close test database: %v", err)
			}
			backend.DB = nil
		}
	})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := app.WaitForBackendReady(ctx); err != nil {
		t.Fatalf("backend readiness with unavailable cache = %v, want success", err)
	}
	if got := datadir.CacheBase(); got != cacheBase {
		t.Fatalf("unavailable cache base = %q, want retained override %q", got, cacheBase)
	}
	if _, err := datadir.CacheDir(); err == nil {
		t.Fatal("cache operations should fail closed while the selected volume is unavailable")
	}
	if _, err := processlock.Acquire("replacement"); !errors.Is(err, processlock.ErrAlreadyRunning) {
		t.Fatalf("backend lock error = %v, want existing backend owner", err)
	}

	if err := app.ServiceShutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	stopped = true
	lock, err := processlock.Acquire("replacement")
	if err != nil {
		t.Fatalf("shutdown retained backend lock: %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("release replacement owner: %v", err)
	}
}

func TestBackendConstructionFailureReleasesReadinessAndLock(t *testing.T) {
	previousLimit := preserveGoMemoryLimit(t)
	dataRoot := t.TempDir()
	datadir.Set(dataRoot)
	t.Cleanup(func() { datadir.Set("") })
	// A directory at the actual SQLite file path makes the post-lock database
	// open fail, without relying on the cache behavior this PR changes.
	databasePath := filepath.Join(dataRoot, "TDrive", "tdrive.db")
	if err := os.MkdirAll(filepath.Dir(databasePath), 0o700); err != nil {
		t.Fatalf("create database directory: %v", err)
	}
	if err := os.Mkdir(databasePath, 0o700); err != nil {
		t.Fatalf("create database path blocker: %v", err)
	}
	app := NewApp("test")
	if err := app.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatalf("startup: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := app.WaitForBackendReady(ctx)
	if err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("readiness = %v, want backend construction failure", err)
	}
	appliedLimit := debug.SetMemoryLimit(-1)
	debug.SetMemoryLimit(appliedLimit)
	if appliedLimit != previousLimit {
		t.Fatalf("failed backend construction changed the Go memory limit to %d, want previous value %d", appliedLimit, previousLimit)
	}
	if _, err := app.drives.PreparePersonalDrive(ctx); !errors.Is(err, app.backendStartupErr) {
		t.Fatalf("saved-drive error = %v, want startup cause", err)
	}
	lock, err := processlock.Acquire("replacement")
	if err != nil {
		t.Fatalf("startup retained backend lock: %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("release replacement owner: %v", err)
	}
}

func TestLoginSuccessEnablesAuthenticatedBackgroundWork(t *testing.T) {
	app := &App{}
	sink := runtimeEventSink{app: app}

	sink.Emit("login-code-required")
	if app.authReady.Load() {
		t.Fatal("background work became ready before login succeeded")
	}

	sink.Emit("login-success", true)
	if !app.authReady.Load() {
		t.Fatal("background work did not become ready after login succeeded")
	}
}

func TestCheckLoginStatusReusesVerifiedProcessState(t *testing.T) {
	app := &App{}
	app.authReady.Store(true)
	if !app.CheckLoginStatus() {
		t.Fatal("login status opened a second client despite verified process state")
	}
}

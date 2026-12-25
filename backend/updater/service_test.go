package updater

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeSource struct {
	mu      sync.Mutex
	release Release
	err     error
	calls   int
}

func (f *fakeSource) LatestRelease(context.Context) (Release, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.release, f.err
}

type fakeInstaller struct {
	mu          sync.Mutex
	target      Target
	targetErr   error
	installErr  error
	installHook func(string) error
	installed   []string
	relaunched  []int
	cleaned     int
}

func (f *fakeInstaller) Target() (Target, error) { return f.target, f.targetErr }

func (f *fakeInstaller) Install(payload string, _ Target) error {
	if f.installHook != nil {
		if err := f.installHook(payload); err != nil {
			return err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.installErr != nil {
		return f.installErr
	}
	f.installed = append(f.installed, payload)
	return nil
}

func (f *fakeInstaller) Relaunch(_ Target, pid int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.relaunched = append(f.relaunched, pid)
	return nil
}

func (f *fakeInstaller) Cleanup(Target) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cleaned++
	return nil
}

// fixture wires a service to an in-memory release whose assets are served by
// httptest, mirroring the real GitHub layout (payload + signed checksums.txt).
type fixture struct {
	t          *testing.T
	service    *Service
	source     *fakeSource
	installer  *fakeInstaller
	server     *httptest.Server
	payload    []byte
	assetName  string
	cacheDir   string
	events     chan State
	blockBody  chan struct{}
	mu         sync.Mutex
	serveSums  string
	serveSig   []byte
	signingKey manifestTestKey
	serveBody  bool
}

func newFixture(t *testing.T, current, latest string) *fixture {
	t.Helper()
	f := &fixture{t: t, cacheDir: t.TempDir(), events: make(chan State, 256)}
	f.payload = []byte("payload for " + latest)
	f.assetName, _ = appAssetName("v"+latest, Platform{OS: "darwin", Arch: "arm64"})
	f.serveSums = sha256Hex(f.payload) + "  " + f.assetName + "\n" + sha256Hex([]byte("cli")) + "  TDrive-v" + latest + "-darwin-arm64-cli.tar.gz\n"
	f.signingKey = newManifestTestKey(t)
	f.serveSig = []byte(manifestRecord(t, f.signingKey, []byte(f.serveSums)))
	f.serveBody = true

	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		sums, signature, serveBody, block := f.serveSums, append([]byte(nil), f.serveSig...), f.serveBody, f.blockBody
		f.mu.Unlock()
		switch r.URL.Path {
		case "/" + checksumsAssetName:
			if sums == "" {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte(sums))
		case "/" + checksumsSignatureAssetName:
			_, _ = w.Write(signature)
		case "/" + f.assetName:
			if !serveBody {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if block != nil {
				w.Header().Set("Content-Length", strconv.Itoa(len(f.payload)))
				_, _ = w.Write(f.payload[:1])
				if fl, ok := w.(http.Flusher); ok {
					fl.Flush()
				}
				select {
				case <-block:
					_, _ = w.Write(f.payload[1:])
				case <-r.Context().Done():
				}
				return
			}
			_, _ = w.Write(f.payload)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.server.Close)

	f.source = &fakeSource{release: Release{
		Tag:         "v" + latest,
		Version:     mustVersion(t, latest),
		PageURL:     "https://github.com/jeetrex17/TDrive/releases/tag/v" + latest,
		PublishedAt: time.Date(2026, 8, 25, 9, 18, 39, 0, time.UTC),
		Assets: []Asset{
			{Name: f.assetName, Size: int64(len(f.payload)), URL: f.server.URL + "/" + f.assetName},
			{Name: "TDrive-v" + latest + "-darwin-arm64-cli.tar.gz", Size: 3, URL: f.server.URL + "/cli"},
			{Name: checksumsAssetName, Size: int64(len(f.serveSums)), URL: f.server.URL + "/" + checksumsAssetName},
			{Name: checksumsSignatureAssetName, Size: int64(len(f.serveSig)), URL: f.server.URL + "/" + checksumsSignatureAssetName},
		},
	}}
	f.installer = &fakeInstaller{target: Target{Path: filepath.Join(t.TempDir(), "TDrive.app"), Kind: "bundle"}}
	f.service = New(Options{
		CurrentVersion:     current,
		Platform:           Platform{OS: "darwin", Arch: "arm64"},
		Source:             f.source,
		Client:             f.server.Client(),
		CacheDir:           f.cacheDir,
		Installer:          f.installer,
		manifestPublicKeys: []ed25519.PublicKey{f.signingKey.publicKey},
		OnChange:           func(s State) { f.events <- s },
	})
	t.Cleanup(f.service.Close)
	return f
}

func (f *fixture) setManifest(manifest string) {
	f.t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.serveSums = manifest
	f.serveSig = []byte(manifestRecord(f.t, f.signingKey, []byte(manifest)))
}

func (f *fixture) waitPhase(phase Phase) State {
	f.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if s := f.service.State(); s.Phase == phase {
			return s
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.t.Fatalf("phase never reached %q, last state %+v", phase, f.service.State())
	return State{}
}

func (f *fixture) drainEvents() []State {
	var out []State
	for {
		select {
		case s := <-f.events:
			out = append(out, s)
		case <-time.After(50 * time.Millisecond):
			return out
		}
	}
}

func TestDevBuildIsDisabled(t *testing.T) {
	s := New(Options{CurrentVersion: "dev", CacheDir: t.TempDir(), Installer: &fakeInstaller{}, Source: &fakeSource{}})
	if s.State().Phase != PhaseDisabled {
		t.Fatalf("phase = %s, want disabled", s.State().Phase)
	}
	if got := s.Check(context.Background()); got.Phase != PhaseDisabled || got.CheckedAt != 0 {
		t.Fatalf("Check on a dev build must be a no-op, got %+v", got)
	}
	if err := s.StartDownload(); !errors.Is(err, ErrDisabled) {
		t.Fatalf("StartDownload = %v, want ErrDisabled", err)
	}
}

func TestCheckFailsClosedWhenCustomCacheVolumeIsUnavailable(t *testing.T) {
	f := newFixture(t, "1.7.0", "1.8.0")
	mounted := false
	f.service.opts.CacheValidator = func() error {
		if !mounted {
			return errors.New("selected cache volume is unavailable")
		}
		return nil
	}

	state := f.service.Check(context.Background())
	if state.Phase != PhaseIdle || state.ErrorStage != "cache" || state.Error == "" {
		t.Fatalf("Check state = %+v, want an idle state with a cache error", state)
	}
	f.source.mu.Lock()
	calls := f.source.calls
	f.source.mu.Unlock()
	if calls != 0 {
		t.Fatalf("update source was called %d times while cache volume was unavailable", calls)
	}
}

func TestStartDownloadRejectsCustomCacheVolumeThatDisappeared(t *testing.T) {
	f := newFixture(t, "1.7.0", "1.8.0")
	mounted := true
	f.service.opts.CacheValidator = func() error {
		if !mounted {
			return errors.New("selected cache volume is unavailable")
		}
		return nil
	}
	if state := f.service.Check(context.Background()); state.Phase != PhaseAvailable {
		t.Fatalf("Check state = %+v, want available before simulated unmount", state)
	}

	mounted = false
	if err := f.service.StartDownload(); err == nil {
		t.Fatal("StartDownload succeeded after the selected cache volume disappeared")
	}
	if state := f.service.State(); state.Phase != PhaseAvailable {
		t.Fatalf("state after rejected download = %+v, want available", state)
	}
}

func TestCheckReportsUpToDate(t *testing.T) {
	f := newFixture(t, "1.7.0", "1.7.0")
	got := f.service.Check(context.Background())
	if got.Phase != PhaseUpToDate || got.Latest != nil || got.CheckedAt == 0 {
		t.Fatalf("state = %+v", got)
	}
	f.source.release.Version = mustVersion(t, "1.6.0")
	if got := f.service.Check(context.Background()); got.Phase != PhaseUpToDate {
		t.Fatalf("older latest must still be up to date, got %+v", got)
	}
}

func TestCheckNoReleaseIsUpToDate(t *testing.T) {
	f := newFixture(t, "1.7.0", "1.8.0")
	f.source.err = ErrNoRelease
	if got := f.service.Check(context.Background()); got.Phase != PhaseUpToDate || got.Error != "" {
		t.Fatalf("state = %+v", got)
	}
}

func TestFullLifecycle(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")

	got := f.service.Check(context.Background())
	if got.Phase != PhaseAvailable || !got.Installable || got.Latest == nil {
		t.Fatalf("after check: %+v", got)
	}
	if got.Latest.Version != "1.7.0" || got.Latest.AssetName != f.assetName || got.TotalBytes != int64(len(f.payload)) {
		t.Fatalf("latest = %+v", got.Latest)
	}
	if got.Latest.PublishedAt != "2026-08-25T09:18:39Z" {
		t.Fatalf("published_at = %q", got.Latest.PublishedAt)
	}
	if f.service.ReleasePageURL() != "https://github.com/jeetrex17/TDrive/releases/tag/v1.7.0" {
		t.Fatalf("ReleasePageURL = %q", f.service.ReleasePageURL())
	}

	if err := f.service.StartDownload(); err != nil {
		t.Fatalf("StartDownload: %v", err)
	}
	if err := f.service.StartDownload(); !errors.Is(err, ErrNotAvailable) {
		t.Fatalf("second StartDownload = %v, want ErrNotAvailable", err)
	}
	ready := f.waitPhase(PhaseReady)
	if ready.DownloadedBytes != int64(len(f.payload)) || ready.Error != "" {
		t.Fatalf("ready state = %+v", ready)
	}
	if _, err := os.Stat(filepath.Join(f.cacheDir, f.assetName)); err != nil {
		t.Fatalf("payload missing from cache: %v", err)
	}

	if err := f.service.Relaunch(); !errors.Is(err, ErrNotReady) {
		t.Fatalf("Relaunch before Install = %v, want ErrNotReady", err)
	}
	if err := f.service.Install(); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if got := f.service.State(); got.Phase != PhaseInstalled {
		t.Fatalf("after install: %+v", got)
	}
	if len(f.installer.installed) != 1 ||
		filepath.Dir(f.installer.installed[0]) != filepath.Dir(f.installer.target.Path) ||
		!strings.HasPrefix(filepath.Base(f.installer.installed[0]), verifiedPayloadStagingPrefix) {
		t.Fatalf("installer did not receive a private staged payload beside its target: %v", f.installer.installed)
	}
	if exists(f.installer.installed[0]) {
		t.Fatal("private verified staging file was not removed after installation")
	}
	if _, err := os.Stat(filepath.Join(f.cacheDir, f.assetName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("payload must be removed after install: %v", err)
	}
	if err := f.service.Relaunch(); err != nil {
		t.Fatalf("Relaunch: %v", err)
	}
	if len(f.installer.relaunched) != 1 || f.installer.relaunched[0] != os.Getpid() {
		t.Fatalf("relaunch pids = %v", f.installer.relaunched)
	}
	if got := f.service.Check(context.Background()); got.Phase != PhaseInstalled {
		t.Fatalf("Check after install must be a no-op, got %+v", got)
	}

	// Events arrive in order and progress never regresses.
	events := f.drainEvents()
	var lastBytes int64
	var seenChecking, seenDownloading bool
	for _, e := range events {
		switch e.Phase {
		case PhaseChecking:
			seenChecking = true
		case PhaseDownloading:
			seenDownloading = true
			if e.DownloadedBytes < lastBytes {
				t.Fatalf("progress regressed: %d after %d", e.DownloadedBytes, lastBytes)
			}
			lastBytes = e.DownloadedBytes
		}
	}
	if !seenChecking || !seenDownloading || events[len(events)-1].Phase != PhaseInstalled {
		t.Fatalf("unexpected event sequence: %+v", events)
	}
}

type unmountAfterInstallInstaller struct {
	*fakeInstaller
	mounted *bool
}

func (i *unmountAfterInstallInstaller) Install(payload string, target Target) error {
	if err := i.fakeInstaller.Install(payload, target); err != nil {
		return err
	}
	*i.mounted = false
	return nil
}

func TestSetUpToDatePreservesPayloadWhenCacheVolumeIsUnavailable(t *testing.T) {
	f := newFixture(t, "1.7.0", "1.8.0")
	payloadPath := filepath.Join(f.cacheDir, "cached-update.zip")
	if err := os.WriteFile(payloadPath, []byte("cached payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.service.payload = payloadPath
	f.service.opts.CacheValidator = func() error {
		return errors.New("selected cache volume is unavailable")
	}

	f.service.mu.Lock()
	f.service.setUpToDateLocked()
	f.service.mu.Unlock()

	if _, err := os.Stat(payloadPath); err != nil {
		t.Fatalf("payload was removed while cache volume was unavailable: %v", err)
	}
}


func TestInstallUsesPinnedVerifiedPayloadWhenCachePathIsReplaced(t *testing.T) {
	f := newFixture(t, "1.7.0", "1.8.0")
	mounted := true
	f.service.opts.CacheValidator = func() error {
		if !mounted {
			return errors.New("selected cache volume is unavailable")
		}
		return nil
	}
	if state := f.service.Check(context.Background()); state.Phase != PhaseAvailable {
		t.Fatalf("Check state = %+v, want available", state)
	}
	if err := f.service.StartDownload(); err != nil {
		t.Fatal(err)
	}
	f.waitPhase(PhaseReady)

	payloadPath := filepath.Join(f.cacheDir, f.assetName)
	selectedVolume := f.cacheDir + "-selected-volume"
	var stagedPath string
	f.installer.installHook = func(path string) error {
		stagedPath = path
		// Replace the cache mount point after the verified bytes have been
		// copied, but before the installer opens the path it was given.
		mounted = false
		if err := os.Rename(f.cacheDir, selectedVolume); err != nil {
			return fmt.Errorf("move selected cache volume: %w", err)
		}
		if err := os.Mkdir(f.cacheDir, 0o700); err != nil {
			return fmt.Errorf("create replacement mount point: %w", err)
		}
		if err := os.WriteFile(payloadPath, []byte("unverified underlying file"), 0o600); err != nil {
			return fmt.Errorf("create underlying replacement: %w", err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("installer read staged payload: %w", err)
		}
		if string(got) != string(f.payload) {
			return fmt.Errorf("installer received %q, want verified payload %q", got, f.payload)
		}
		return nil
	}

	if err := f.service.Install(); err != nil {
		t.Fatalf("Install with cache-path replacement: %v", err)
	}
	if mounted {
		t.Fatal("test did not simulate cache-volume disappearance")
	}
	if stagedPath == "" || filepath.Dir(stagedPath) != filepath.Dir(f.installer.target.Path) {
		t.Fatalf("installer staging path = %q, want private file beside target %q", stagedPath, f.installer.target.Path)
	}
	if got, err := os.ReadFile(payloadPath); err != nil || string(got) != "unverified underlying file" {
		t.Fatalf("underlying mount-point replacement was modified: %q, %v", got, err)
	}
	if exists(stagedPath) {
		t.Fatal("private verified payload staging file was not cleaned up")
	}
}

func TestInstallKeepsReadyPayloadWhenLocalStagingDirectoryIsUnavailable(t *testing.T) {
	f := newFixture(t, "1.7.0", "1.8.0")
	if state := f.service.Check(context.Background()); state.Phase != PhaseAvailable {
		t.Fatalf("Check state = %+v, want available", state)
	}
	if err := f.service.StartDownload(); err != nil {
		t.Fatal(err)
	}
	f.waitPhase(PhaseReady)
	payloadPath := filepath.Join(f.cacheDir, f.assetName)

	// Change the already-resolved target only after the release is downloaded.
	// This simulates the install directory becoming unavailable between Check
	// and Install, without disabling installability during release resolution.
	f.service.target.Path = filepath.Join(t.TempDir(), "missing-install-dir", "TDrive.app")
	// A local staging failure is not a payload-integrity failure and must not
	// discard the verified download.
	if err := f.service.Install(); err == nil {
		t.Fatal("Install succeeded with a missing target directory")
	}
	state := f.service.State()
	if state.Phase != PhaseReady || state.ErrorStage != "install" || state.Error == "" {
		t.Fatalf("state after local staging failure = %+v, want ready with install error", state)
	}
	if _, err := os.Stat(payloadPath); err != nil {
		t.Fatalf("verified cache payload was discarded after local staging failure: %v", err)
	}
	if len(f.installer.installed) != 0 {
		t.Fatalf("installer was invoked despite local staging failure: %v", f.installer.installed)
	}
}

func TestInstallPreservesPayloadWhenVolumeDisappearsDuringInstaller(t *testing.T) {
	f := newFixture(t, "1.7.0", "1.8.0")
	mounted := true
	f.service.opts.CacheValidator = func() error {
		if !mounted {
			return errors.New("selected cache volume is unavailable")
		}
		return nil
	}
	if state := f.service.Check(context.Background()); state.Phase != PhaseAvailable {
		t.Fatalf("Check state = %+v, want available", state)
	}
	if err := f.service.StartDownload(); err != nil {
		t.Fatal(err)
	}
	f.waitPhase(PhaseReady)
	payloadPath := f.service.payload

	f.service.opts.Installer = &unmountAfterInstallInstaller{
		fakeInstaller: f.installer,
		mounted:       &mounted,
	}
	if err := f.service.Install(); err != nil {
		t.Fatal(err)
	}
	if mounted {
		t.Fatal("test installer did not simulate cache volume loss")
	}
	if _, err := os.Stat(payloadPath); err != nil {
		t.Fatalf("verified payload was removed after volume loss: %v", err)
	}
}

func TestCheckReusesVerifiedCachedPayload(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	if err := os.WriteFile(filepath.Join(f.cacheDir, f.assetName), f.payload, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.cacheDir, "TDrive-v1.6.5-macos-arm64.zip"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := f.service.Check(context.Background())
	if got.Phase != PhaseReady || got.DownloadedBytes != int64(len(f.payload)) {
		t.Fatalf("state = %+v", got)
	}
	if exists(filepath.Join(f.cacheDir, "TDrive-v1.6.5-macos-arm64.zip")) {
		t.Fatalf("superseded cached payload must be pruned")
	}
}

func TestCheckDiscardsCorruptCachedPayload(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	path := filepath.Join(f.cacheDir, f.assetName)
	if err := os.WriteFile(path, []byte("corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := f.service.Check(context.Background()); got.Phase != PhaseAvailable {
		t.Fatalf("state = %+v", got)
	}
	if exists(path) {
		t.Fatalf("corrupt payload must be deleted")
	}
}

func TestNewPrunesCacheBelowCurrentVersion(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir, "TDrive-v1.6.0-macos-arm64.zip")
	touch(t, dir, "TDrive-v1.7.0-macos-arm64.zip.part")
	New(Options{CurrentVersion: "1.7.0", CacheDir: dir, Installer: &fakeInstaller{}, Source: &fakeSource{}})
	if exists(filepath.Join(dir, "TDrive-v1.6.0-macos-arm64.zip")) || exists(filepath.Join(dir, "TDrive-v1.7.0-macos-arm64.zip.part")) {
		t.Fatalf("startup prune did not run")
	}
}

func TestMissingPlatformAssetIsNotInstallable(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.source.release.Assets = f.source.release.Assets[1:]
	got := f.service.Check(context.Background())
	if got.Phase != PhaseAvailable || got.Installable || got.InstallHint == "" || got.Latest == nil {
		t.Fatalf("state = %+v", got)
	}
	var notInstallable *NotInstallableError
	if err := f.service.StartDownload(); !errors.As(err, &notInstallable) {
		t.Fatalf("StartDownload = %v, want NotInstallableError", err)
	}
}

func TestCheckLinuxAppImageNames(t *testing.T) {
	const preferred = "TDrive-v2.0.2-x86_64.AppImage"
	const legacy = "TDrive-v2.0.2-linux-amd64.AppImage"
	cases := []struct {
		name   string
		assets []string
		want   string
	}{
		{"renamed AppImage", []string{preferred}, preferred},
		{"legacy AppImage", []string{legacy}, legacy},
		{"prefer renamed regardless of order", []string{legacy, preferred}, preferred},
		{"reject different tag and CLI", []string{"TDrive-v2.0.1-x86_64.AppImage", "TDrive-v2.0.2-linux-amd64-cli.AppImage"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, "2.0.1", "2.0.2")
			release := f.source.release
			release.Assets = []Asset{}
			for _, name := range tc.assets {
				release.Assets = append(release.Assets, Asset{Name: name, Size: int64(len(f.payload)), URL: f.server.URL + "/" + name})
			}
			release.Assets = append(release.Assets, f.source.release.Assets[2:]...)
			f.setManifest(sha256Hex(f.payload) + "  " + tc.want + "\n")
			if tc.want != "" {
				if err := os.WriteFile(filepath.Join(f.cacheDir, tc.want), f.payload, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			opts := f.service.opts
			opts.Platform = Platform{OS: "linux", Arch: "amd64"}
			opts.Source = &fakeSource{release: release}
			opts.manifestPublicKeys = []ed25519.PublicKey{f.signingKey.publicKey}
			opts.OnChange = nil
			service := New(opts)
			t.Cleanup(service.Close)
			got := service.Check(t.Context())
			if got.Latest == nil || got.Latest.AssetName != tc.want || got.Error != "" {
				t.Fatalf("selected release = %+v", got)
			}
			if tc.want == "" {
				if got.Installable || got.Phase != PhaseAvailable {
					t.Fatalf("unmatched assets must require a manual update: %+v", got)
				}
				return
			}
			if !got.Installable || got.Phase != PhaseReady {
				t.Fatalf("signed checksum and cached payload must use the selected name: %+v", got)
			}
		})
	}
}

func TestUnsupportedPlatformIsNotInstallable(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.service.opts.Platform = Platform{OS: "linux", Arch: "arm64"}
	got := f.service.Check(context.Background())
	if got.Installable || got.InstallHint != "No automatic update is published for Linux arm64." {
		t.Fatalf("state = %+v", got)
	}
}

func TestMissingChecksumsIsNotInstallable(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.source.release.Assets = f.source.release.Assets[:2]
	got := f.service.Check(context.Background())
	if got.Phase != PhaseAvailable || got.Installable || got.InstallHint == "" {
		t.Fatalf("state = %+v", got)
	}
}

func TestChecksumFetchFailureIsAFailedCheck(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.mu.Lock()
	f.serveSums = ""
	f.mu.Unlock()
	got := f.service.Check(context.Background())
	if got.Phase != PhaseIdle || got.ErrorStage != "check" || got.Error == "" || got.Latest != nil {
		t.Fatalf("state = %+v", got)
	}
	f.setManifest(sha256Hex(f.payload) + "  " + f.assetName + "\n")
	if got := f.service.Check(context.Background()); got.Phase != PhaseAvailable || got.Error != "" {
		t.Fatalf("retry must succeed, got %+v", got)
	}
}

func TestNotInstallableTargetKeepsReleaseVisible(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.installer.targetErr = &NotInstallableError{Reason: "TDrive is running from a temporary location."}
	got := f.service.Check(context.Background())
	if got.Phase != PhaseAvailable || got.Installable || got.InstallHint != "TDrive is running from a temporary location." {
		t.Fatalf("state = %+v", got)
	}
}

func TestMissingManifestSignatureIsNotInstallable(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.source.release.Assets = f.source.release.Assets[:len(f.source.release.Assets)-1]

	got := f.service.Check(context.Background())
	if got.Phase != PhaseAvailable || got.Installable || got.InstallHint == "" {
		t.Fatalf("state = %+v", got)
	}
	if err := f.service.StartDownload(); err == nil {
		t.Fatalf("unsigned release must not be downloadable")
	}
}

func TestTamperedManifestIsNotInstallable(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.mu.Lock()
	f.serveSums += "# changed after signing\n"
	f.mu.Unlock()

	got := f.service.Check(context.Background())
	if got.Phase != PhaseAvailable || got.Installable || got.InstallHint == "" {
		t.Fatalf("state = %+v", got)
	}
}

func TestTamperedManifestSignatureIsNotInstallable(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.mu.Lock()
	f.serveSig = []byte(manifestRecord(t, f.signingKey, []byte("different manifest\n")))
	f.mu.Unlock()

	got := f.service.Check(context.Background())
	if got.Phase != PhaseAvailable || got.Installable || got.InstallHint == "" {
		t.Fatalf("state = %+v", got)
	}
}

func TestOversizedManifestSignatureIsNotInstallable(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.mu.Lock()
	f.serveSig = make([]byte, manifestSignatureMaxBytes+1)
	f.mu.Unlock()

	got := f.service.Check(context.Background())
	if got.Phase != PhaseAvailable || got.Installable || got.InstallHint == "" {
		t.Fatalf("state = %+v", got)
	}
}

func TestSourceFailureKeepsPreviousPhase(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.service.Check(context.Background())
	if err := f.service.StartDownload(); err != nil {
		t.Fatal(err)
	}
	f.waitPhase(PhaseReady)

	f.source.err = errors.New("dial tcp: connection refused")
	got := f.service.Check(context.Background())
	if got.Phase != PhaseReady || got.ErrorStage != "check" || got.Error == "" {
		t.Fatalf("a failed re-check must keep the verified payload, got %+v", got)
	}
	if err := f.service.Install(); err != nil {
		t.Fatalf("Install after failed re-check: %v", err)
	}
}

func TestDownloadCancelReturnsToAvailableWithoutError(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.mu.Lock()
	f.blockBody = make(chan struct{})
	f.mu.Unlock()
	releaseBody := sync.OnceFunc(func() { close(f.blockBody) })
	t.Cleanup(releaseBody)

	f.service.Check(t.Context())
	if err := f.service.StartDownload(); err != nil {
		t.Fatal(err)
	}
	// Wait until bytes reach the client so cancellation exercises a blocked body
	// read, rather than racing with response validation or request startup.
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		got := f.service.State()
		if got.Phase != PhaseDownloading {
			t.Fatalf("download ended before receiving the partial body: %+v", got)
		}
		if got.DownloadedBytes == 1 {
			break
		}
		select {
		case <-tick.C:
		case <-timeout.C:
			t.Fatalf("partial body was not received: %+v", f.service.State())
		}
	}
	if got := f.service.Check(t.Context()); got.Phase != PhaseDownloading {
		t.Fatalf("Check during download must be a no-op, got %+v", got)
	}
	f.service.CancelDownload()
	got := f.waitPhase(PhaseAvailable)
	if got.Error != "" || got.DownloadedBytes != 0 {
		t.Fatalf("state after cancel = %+v", got)
	}
	if exists(filepath.Join(f.cacheDir, f.assetName+partSuffix)) {
		t.Fatalf("partial file must be removed after cancel")
	}
	if err := f.service.StartDownload(); err != nil {
		t.Fatalf("download must be restartable after cancel: %v", err)
	}
	releaseBody()
	if got := f.waitPhase(PhaseReady); got.Error != "" || got.DownloadedBytes != int64(len(f.payload)) {
		t.Fatalf("state after retry = %+v", got)
	}
}

func TestDownloadFailureReportsError(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.mu.Lock()
	f.serveBody = false
	f.mu.Unlock()
	f.service.Check(context.Background())
	if err := f.service.StartDownload(); err != nil {
		t.Fatal(err)
	}
	got := f.waitPhase(PhaseAvailable)
	if got.ErrorStage != "download" || got.Error == "" {
		t.Fatalf("state = %+v", got)
	}
}

func TestChecksumMismatchDiscardsDownload(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.setManifest(sha256Hex([]byte("something else")) + "  " + f.assetName + "\n")
	f.service.Check(context.Background())
	if err := f.service.StartDownload(); err != nil {
		t.Fatal(err)
	}
	got := f.waitPhase(PhaseAvailable)
	if !errors.Is(ErrChecksumMismatch, ErrChecksumMismatch) || got.Error != userMessage(ErrChecksumMismatch) {
		t.Fatalf("state = %+v", got)
	}
	if exists(filepath.Join(f.cacheDir, f.assetName)) {
		t.Fatalf("mismatched payload must not be kept")
	}
}

func TestInstallFailureReturnsToReady(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.service.Check(context.Background())
	if err := f.service.StartDownload(); err != nil {
		t.Fatal(err)
	}
	f.waitPhase(PhaseReady)
	f.installer.installErr = errors.New("move current version aside: permission denied")
	if err := f.service.Install(); err == nil {
		t.Fatalf("expected install error")
	}
	got := f.service.State()
	if got.Phase != PhaseReady || got.ErrorStage != "install" || got.Error == "" {
		t.Fatalf("state = %+v", got)
	}
	if !exists(filepath.Join(f.cacheDir, f.assetName)) {
		t.Fatalf("payload must survive a failed install for a retry")
	}
	f.installer.installErr = nil
	if err := f.service.Install(); err != nil {
		t.Fatalf("retry: %v", err)
	}
}

func TestInstallRejectsMutatedReadyPayload(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.service.Check(context.Background())
	if err := f.service.StartDownload(); err != nil {
		t.Fatal(err)
	}
	f.waitPhase(PhaseReady)
	payloadPath := filepath.Join(f.cacheDir, f.assetName)
	mutatedPayload := append([]byte(nil), f.payload...)
	mutatedPayload[0] ^= 0xff
	if err := os.WriteFile(payloadPath, mutatedPayload, 0o644); err != nil {
		t.Fatal(err)
	}

	err := f.service.Install()
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("Install = %v, want ErrChecksumMismatch", err)
	}
	got := f.service.State()
	if got.Phase != PhaseAvailable || got.DownloadedBytes != 0 || got.ErrorStage != "install" || got.Error == "" {
		t.Fatalf("state = %+v", got)
	}
	if len(f.installer.installed) != 0 {
		t.Fatalf("installer received mutated payload: %v", f.installer.installed)
	}
	if exists(payloadPath) {
		t.Fatalf("mutated payload must be removed")
	}
}

func TestInstallRequiresReady(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	if err := f.service.Install(); !errors.Is(err, ErrNotReady) {
		t.Fatalf("Install = %v, want ErrNotReady", err)
	}
}

func TestNewerReleaseSupersedesReadyPayload(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.service.Check(context.Background())
	if err := f.service.StartDownload(); err != nil {
		t.Fatal(err)
	}
	f.waitPhase(PhaseReady)

	// Promote the fixture release to 1.8.0 with a fresh payload.
	f.source.mu.Lock()
	f.source.release.Tag = "v1.8.0"
	f.source.release.Version = mustVersion(t, "1.8.0")
	newName, _ := appAssetName("v1.8.0", Platform{OS: "darwin", Arch: "arm64"})
	f.source.release.Assets[0].Name = newName
	f.source.release.Assets[0].URL = f.server.URL + "/" + f.assetName
	f.source.mu.Unlock()
	f.setManifest(sha256Hex(f.payload) + "  " + newName + "\n")

	got := f.service.Check(context.Background())
	if got.Phase != PhaseAvailable || got.Latest.Version != "1.8.0" {
		t.Fatalf("state = %+v", got)
	}
	if exists(filepath.Join(f.cacheDir, f.assetName)) {
		t.Fatalf("the superseded 1.7.0 payload must be pruned")
	}
}

func TestCleanupAfterRestartUsesInstallerTarget(t *testing.T) {
	f := newFixture(t, "1.7.0", "1.7.0")
	if err := f.service.CleanupAfterRestart(); err != nil {
		t.Fatal(err)
	}
	if f.installer.cleaned != 1 {
		t.Fatalf("cleanup calls = %d", f.installer.cleaned)
	}
	f.installer.targetErr = &NotInstallableError{Reason: "nope"}
	if err := f.service.CleanupAfterRestart(); err != nil || f.installer.cleaned != 1 {
		t.Fatalf("cleanup must be skipped when the target is unknown")
	}
}

func TestUserMessage(t *testing.T) {
	cases := map[error]string{
		&NotInstallableError{Reason: "custom"}: "custom",
		ErrRateLimited:                         userMessage(ErrRateLimited),
		context.DeadlineExceeded:               "GitHub took too long to respond. Try again later.",
		errDownloadStalled:                     "The download stalled. Check your connection and try again.",
		errors.New("plain"):                    "plain",
	}
	for err, want := range cases {
		if got := userMessage(err); got != want {
			t.Errorf("userMessage(%v) = %q, want %q", err, got, want)
		}
	}
}

package datadir_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tdcrypto "TDrive/backend/crypto"
	"TDrive/backend/datadir"
	"TDrive/backend/media"
	"TDrive/backend/memorylimit"
	"TDrive/backend/mountadapter"
	"TDrive/backend/mountdav"
	"TDrive/backend/mountfs"
	"TDrive/backend/mountwrite"
	"TDrive/backend/projection"
	filesvc "TDrive/backend/services/file"
	"TDrive/backend/tgclient"
	"TDrive/backend/thumbnail"

	_ "modernc.org/sqlite"
)

type writePathRoot struct {
	name string
	path string
}

type writePathState struct {
	size    int64
	mode    os.FileMode
	modTime int64
}

type writePathDelta struct {
	path, root, category, kind string
	size                       int64
}

type writePathEvent struct {
	component, category, storage, cacheDir string
	bytes                                   int64
}

type writePathReport struct {
	deltas, removed []writePathDelta
	unknown         []string
	events          []writePathEvent
	peakBytes       map[string]int64
}

type writePathLogBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *writePathLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *writePathLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

type writePathHarness struct {
	roots           []writePathRoot
	customCacheBase string
	defaultCacheDir string
	selectedCache   string
	dataDir         string
	logBuffer       *writePathLogBuffer
	mu              sync.Mutex
	peakBytes       map[string]int64
}

func runWritePathScenario(t *testing.T, custom bool, scenario func(*writePathHarness) error) (writePathReport, error) {
	t.Helper()
	if datadir.CustomCacheConfigured() {
		return writePathReport{}, fmt.Errorf("cannot replace a marker-backed cache during a write-path scenario")
	}
	priorDataDir, err := datadir.Dir()
	if err != nil {
		return writePathReport{}, fmt.Errorf("resolve prior data directory: %w", err)
	}
	priorCacheBase := datadir.CacheBase()

	// Allocate the parent before changing TEMP/TMP so testing.T keeps its own
	// cleanup root outside the trees being measured.
	callerParent := t.TempDir()
	parent := callerParent
	canonicalParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return writePathReport{}, fmt.Errorf("canonicalize write-path parent: %w", err)
	}
	parent = canonicalParent
	envRoots := []struct{ key, name string }{
		{"HOME", "home"},
		{"XDG_CACHE_HOME", "xdg-cache"},
		{"XDG_CONFIG_HOME", "xdg-config"},
		{"TMPDIR", "tmpdir"},
		{"LOCALAPPDATA", "local-app-data"},
		{"APPDATA", "app-data"},
		{"TEMP", "windows-temp"},
		{"TMP", "windows-tmp"},
		{"USERPROFILE", "user-profile"},
	}
	roots := make([]writePathRoot, 0, len(envRoots)+6)
	for _, item := range envRoots {
		path := filepath.Join(parent, item.name)
		if err := os.MkdirAll(path, 0o700); err != nil {
			return writePathReport{}, fmt.Errorf("create %s root: %w", item.name, err)
		}
		t.Setenv(item.key, path)
		roots = append(roots, writePathRoot{name: item.name, path: path})
	}
	t.Setenv("TDRIVE_CACHE_TRACE", "1")

	datadir.Set("")
	datadir.SetCache("")
	defer func() {
		// Dir returns the app directory itself; Set expects its parent base.
		datadir.Set(filepath.Dir(priorDataDir))
		datadir.SetCache(priorCacheBase)
	}()

	dataDir, err := datadir.Dir()
	if err != nil {
		return writePathReport{}, fmt.Errorf("resolve persistent data directory: %w", err)
	}
	defaultCache, err := datadir.CacheDir()
	if err != nil {
		return writePathReport{}, fmt.Errorf("resolve default cache directory: %w", err)
	}
	// Keep the original caller spelling for the stale-cleanup alias test;
	// measured roots below use the canonical parent exactly once.
	customBase := filepath.Join(callerParent, "custom-cache")
	if err := os.MkdirAll(customBase, 0o700); err != nil {
		return writePathReport{}, fmt.Errorf("create custom cache base: %w", err)
	}
	selectedCache := defaultCache
	if custom {
		datadir.SetCache(customBase)
		selectedCache, err = datadir.CacheDir()
		if err != nil {
			return writePathReport{}, fmt.Errorf("resolve selected custom cache: %w", err)
		}
	}
	customCacheRoot := filepath.Join(parent, "custom-cache")
	if custom {
		// CacheDir is <base>/TDrive; keep the measured root at the canonical
		// base so the volume marker and private child share one classification.
		customCacheRoot = filepath.Dir(selectedCache)
	}
	roots = append(roots,
		writePathRoot{name: "default-cache", path: defaultCache},
		writePathRoot{name: "custom-cache", path: customCacheRoot},
		writePathRoot{name: "selected-cache", path: selectedCache},
		writePathRoot{name: "persistent-data", path: dataDir},
		writePathRoot{name: "os-temp", path: os.TempDir()},
	)
	if p, err := os.UserCacheDir(); err == nil {
		roots = append(roots, writePathRoot{name: "os-user-cache", path: p})
	}
	if p, err := os.UserConfigDir(); err == nil {
		roots = append(roots, writePathRoot{name: "os-user-config", path: p})
	}
	before, err := snapshotWritePathTrees(roots)
	if err != nil {
		return writePathReport{}, fmt.Errorf("snapshot before scenario: %w", err)
	}

	buffer := &writePathLogBuffer{}
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buffer, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previousLogger) })

	h := &writePathHarness{
		roots: roots, customCacheBase: customBase, defaultCacheDir: defaultCache,
		selectedCache: selectedCache, dataDir: dataDir, logBuffer: buffer,
		peakBytes: make(map[string]int64),
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				h.samplePeakBytes()
			case <-stop:
				return
			}
		}
	}()
	scenarioErr := scenario(h)
	close(stop)
	<-done
	h.samplePeakBytes()

	after, err := snapshotWritePathTrees(roots)
	if err != nil {
		return writePathReport{}, errors.Join(scenarioErr, fmt.Errorf("snapshot after scenario: %w", err))
	}
	report := diffWritePathTrees(before, after, roots, dataDir)
	report.events = parseWritePathEvents(buffer.String())
	for _, event := range report.events {
		if event.category == "unknown" {
			report.unknown = append(report.unknown, "unclassified write component: "+event.component)
		}
		if event.bytes > report.peakBytes[event.category] {
			report.peakBytes[event.category] = event.bytes
		}
	}
	h.mu.Lock()
	for category, size := range h.peakBytes {
		if size > report.peakBytes[category] {
			report.peakBytes[category] = size
		}
	}
	h.mu.Unlock()
	sort.Strings(report.unknown)
	return report, scenarioErr
}

func (h *writePathHarness) samplePeakBytes() {
	snapshot, err := snapshotWritePathTrees(h.roots)
	if err != nil {
		return
	}
	current := make(map[string]int64)
	for path, state := range snapshot {
		if category, ok := writePathCategoryForPath(path, h.roots, h.dataDir); ok {
			current[category] += state.size
		}
	}
	h.mu.Lock()
	for category, size := range current {
		if size > h.peakBytes[category] {
			h.peakBytes[category] = size
		}
	}
	h.mu.Unlock()
}

func parseWritePathEvents(output string) []writePathEvent {
	var events []writePathEvent
	for _, line := range strings.Split(output, "\n") {
		if !strings.Contains(line, "datadir: staging write ") && !strings.Contains(line, "datadir: cache write ") {
			continue
		}
		fields := make(map[string]string)
		for _, field := range strings.Fields(line) {
			key, value, ok := strings.Cut(field, "=")
			if ok {
				fields[key] = strings.Trim(value, "\"")
			}
		}
		component := fields["component"]
		if component == "" {
			continue
		}
		size, _ := strconv.ParseInt(fields["bytes"], 10, 64)
		cacheDir := fields["cache_dir"]
		if index := strings.Index(line, " cache_dir="); index >= 0 {
			raw := strings.TrimSpace(line[index+len(" cache_dir="):])
			quoted, quoteErr := strconv.QuotedPrefix(raw)
			if quoteErr == nil {
				if unquoted, err := strconv.Unquote(quoted); err == nil {
					cacheDir = unquoted
				} else {
					cacheDir = raw
				}
			} else {
				// TextHandler quotes paths containing spaces. For an unquoted
				// value, the first field is the path and later fields are
				// structured error attributes such as error_class/error_type.
				if values := strings.Fields(raw); len(values) > 0 {
					cacheDir = values[0]
				} else {
					cacheDir = raw
				}
			}
		}
		events = append(events, writePathEvent{
			component: component, category: writePathCategoryForComponent(component),
			storage: fields["storage"], cacheDir: cacheDir, bytes: size,
		})
	}
	return events
}

func snapshotWritePathTrees(roots []writePathRoot) (map[string]writePathState, error) {
	snapshot := make(map[string]writePathState)
	seen := make(map[string]bool)
	for _, root := range roots {
		absolute, err := filepath.Abs(root.path)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", root.name, err)
		}
		absolute = filepath.Clean(absolute)
		if seen[absolute] {
			continue
		}
		seen[absolute] = true
		err = filepath.WalkDir(absolute, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				if errors.Is(walkErr, os.ErrNotExist) {
					return nil
				}
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			info, err := os.Lstat(path)
			if err != nil {
				return err
			}
			snapshot[filepath.Clean(path)] = writePathState{
				size: info.Size(), mode: info.Mode(), modTime: info.ModTime().UnixNano(),
			}
			return nil
		})
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("walk %s: %w", root.name, err)
		}
	}
	return snapshot, nil
}

func diffWritePathTrees(before, after map[string]writePathState, roots []writePathRoot, dataDir string) writePathReport {
	report := writePathReport{peakBytes: make(map[string]int64)}
	for path, current := range after {
		previous, existed := before[path]
		if existed && previous == current {
			continue
		}
		kind := "created"
		if existed {
			kind = "changed"
		}
		category, known := writePathCategoryForPath(path, roots, dataDir)
		if !known {
			report.unknown = append(report.unknown, path)
			category = "unknown"
		}
		report.deltas = append(report.deltas, writePathDelta{
			path: path, root: writePathRootName(path, roots), category: category, kind: kind, size: current.size,
		})
	}
	for path, previous := range before {
		if _, exists := after[path]; exists {
			continue
		}
		category, known := writePathCategoryForPath(path, roots, dataDir)
		if !known {
			report.unknown = append(report.unknown, path)
			category = "unknown"
		}
		report.removed = append(report.removed, writePathDelta{
			path: path, root: writePathRootName(path, roots), category: category, kind: "removed", size: previous.size,
		})
	}
	sort.Slice(report.deltas, func(i, j int) bool { return report.deltas[i].path < report.deltas[j].path })
	sort.Slice(report.removed, func(i, j int) bool { return report.removed[i].path < report.removed[j].path })
	sort.Strings(report.unknown)
	return report
}

func writePathRootName(path string, roots []writePathRoot) string {
	best, bestLength := "", -1
	for _, root := range roots {
		if writePathWithin(root.path, path) && len(root.path) > bestLength {
			best, bestLength = root.name, len(root.path)
		}
	}
	return best
}

func writePathWithin(root, path string) bool {
	absoluteRoot, rootErr := filepath.Abs(root)
	absolutePath, pathErr := filepath.Abs(path)
	if rootErr != nil || pathErr != nil {
		return false
	}
	relative, err := filepath.Rel(filepath.Clean(absoluteRoot), filepath.Clean(absolutePath))
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}

func writePathCategoryForComponent(component string) string {
	switch component {
	case "upload-ciphertext":
		return "upload-ciphertext"
	case "thumbnail":
		return "thumbnails"
	case "upload-part":
		return "upload-part"
	case "encryption-ciphertext":
		return "encryption-ciphertext"
	case "rendition-source":
		return "rendition-source"
	case "webdav-put-buffer":
		return "webdav-put-buffer"
	case "download-final":
		return "download-final"
	case "download-ciphertext":
		return "download-cipher"
	case "download-part":
		return "download-part"
	case "folder-download-workspace":
		return "folder-download staging"
	case "video-thumbnail-workspace", "video-thumbnail-frame", "mpv-thumbnail-session",
		"video-poster-workspace", "video-poster-frame":
		return "video-thumbnail workspace"
	case "archive-import-workspace", "archive-import-extraction":
		return "archive-import workspace"
	case "mountdav-resume":
		return "mountdav-resume"
	case "updater-download", "updater-install-stage":
		return "other"
	default:
		return "unknown"
	}
}

func writePathCategoryForPath(path string, roots []writePathRoot, dataDir string) (string, bool) {
	name := strings.ToLower(filepath.Base(path))
	normalized := strings.ToLower(filepath.ToSlash(filepath.Clean(path)))
	switch {
	case strings.HasPrefix(name, ".tdrive-download-cipher-"):
		return "download-cipher", true
	case strings.HasPrefix(name, ".tdrive-download-part-"):
		return "download-part", true
	case strings.HasPrefix(name, ".tdrive-download-"), strings.HasPrefix(name, ".tdrive-backup-"):
		return "download-final", true
	case strings.HasPrefix(name, ".tdrive-folder-download-"):
		return "folder-download staging", true
	case strings.HasPrefix(name, ".tdrive-upload-part-"), strings.HasPrefix(name, "tdrive-upload-part-"):
		return "upload-part", true
	case strings.HasPrefix(name, "tdrive-upload-"):
		return "upload-ciphertext", true
	case strings.HasPrefix(name, "tdrive-enc-"):
		return "encryption-ciphertext", true
	case strings.HasPrefix(name, "tdrive-rendition-source-"):
		return "rendition-source", true
	case strings.HasPrefix(name, "tdrive-mountdav-put-"):
		return "webdav-put-buffer", true
	case strings.HasPrefix(name, "tdrive-video-thumb-"), strings.HasPrefix(name, "tdrive-poster-"),
		strings.HasPrefix(name, "mpv-thumbnail-"):
		return "video-thumbnail workspace", true
	case strings.HasPrefix(name, "tdrive-import-") || strings.Contains(normalized, "/tdrive-import-"):
		return "archive-import workspace", true
	case strings.HasPrefix(name, "tdrive-mountdav-resume-"):
		return "mountdav-resume", true
	case strings.HasPrefix(name, "tdrive-cat-"):
		return "download-final", true
	case strings.HasPrefix(name, "tdrive-mpv-"):
		return "other", true
	case name == "daemon.sock" && strings.Contains(normalized, "/tdrive-"):
		return "other", true
	case strings.Contains(normalized, "/mount-staging/"):
		return "mount-staging", true
	case name == "thumbnails", strings.Contains(normalized, "/thumbnails/"):
		return "thumbnails", true
	case name == datadir.CacheLocationConfigName, name == "memory-limit.json":
		return "preference", true
	case strings.Contains(name, "cache-cleanup"):
		return "cleanup journal", true
	case strings.Contains(name, "cache-volume"), strings.Contains(name, "volume-marker"):
		return "marker", true
	case name == "analytics-notice-v1", strings.Contains(normalized, "/analytics/"):
		return "analytics", true
	case dataDir != "" && writePathWithin(dataDir, path):
		return "other", true
	default:
		for _, root := range roots {
			if root.name == "persistent-data" && writePathWithin(root.path, path) {
				return "other", true
			}
			if root.name == "selected-cache" && writePathWithin(root.path, path) {
				return "other", true
			}
		}
		return "", false
	}
}

func TestWritePathHarnessMeasuresDefaultAndCustomCacheTemp(t *testing.T) {
	for _, custom := range []bool{false, true} {
		name := "default"
		if custom {
			name = "custom"
		}
		t.Run(name, func(t *testing.T) {
			payload := []byte("cache write measurement")
			report, err := runWritePathScenario(t, custom, func(h *writePathHarness) (resultErr error) {
				file, err := datadir.CreateCacheTemp("tdrive-upload-*")
				if err != nil {
					return err
				}
				defer func() { resultErr = errors.Join(resultErr, datadir.RemoveCacheTemp(file)) }()
				if !writePathWithin(h.selectedCache, file.Name()) {
					return fmt.Errorf("cache temp %q escaped selected cache %q", file.Name(), h.selectedCache)
				}
				if _, err := file.Write(payload); err != nil {
					return err
				}
				datadir.LogTempFileWrite("upload-ciphertext", file, nil)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(report.unknown) != 0 {
				t.Fatalf("unclassified write paths: %v", report.unknown)
			}
			if len(report.deltas) != 0 {
				t.Fatalf("temporary cache files remain after scenario: %+v", report.deltas)
			}
			if len(report.removed) != 0 {
				t.Fatalf("scenario removed pre-existing files: %+v", report.removed)
			}
			if got := report.peakBytes["upload-ciphertext"]; got != int64(len(payload)) {
				t.Fatalf("peak upload-ciphertext bytes = %d, want %d; events=%+v", got, len(payload), report.events)
			}
			if len(report.events) != 1 {
				t.Fatalf("captured write events = %d, want 1: %+v", len(report.events), report.events)
			}
			event := report.events[0]
			if event.component != "upload-ciphertext" || event.category != "upload-ciphertext" ||
				event.storage != "tdrive_cache" || event.bytes != int64(len(payload)) {
				t.Fatalf("captured event = %+v", event)
			}
		})
	}
}

func TestWritePathHarnessRestoresDatadirOverrides(t *testing.T) {
	dataBase := t.TempDir()
	cacheBase := t.TempDir()
	datadir.Set(dataBase)
	datadir.SetCache(cacheBase)
	t.Cleanup(func() {
		datadir.Set("")
		datadir.SetCache("")
	})

	wantDataDir, err := datadir.Dir()
	if err != nil {
		t.Fatal(err)
	}
	wantCacheBase := datadir.CacheBase()

	if _, err := runWritePathScenario(t, false, func(*writePathHarness) error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	gotDataDir, err := datadir.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if gotDataDir != wantDataDir {
		t.Fatalf("data directory after scenario = %q, want %q", gotDataDir, wantDataDir)
	}
	if got := datadir.CacheBase(); got != wantCacheBase {
		t.Fatalf("cache base after scenario = %q, want %q", got, wantCacheBase)
	}
}

const writePathUploadChannelID int64 = 818181

type writePathUploadPeerResolver struct {
	peer tgclient.InputPeer
}

func (resolver writePathUploadPeerResolver) ResolvePeer(context.Context, int64) (tgclient.InputPeer, error) {
	return resolver.peer, nil
}

func newWritePathUploadService(t *testing.T) *filesvc.Service {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open write-path upload database: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if err := projection.MigratePersonalChannel(db, writePathUploadChannelID); err != nil {
		t.Fatalf("migrate write-path upload database: %v", err)
	}

	peer := tgclient.InputPeer{ChannelID: writePathUploadChannelID, AccessHash: 99}
	fake := tgclient.NewFake(7)
	fake.SeedChannel(peer, "Personal")
	const actorID int64 = 7
	var messageID int64 = 1000

	return &filesvc.Service{
		DB:    db,
		TG:    fake,
		Peers: writePathUploadPeerResolver{peer: peer},
		EmitOp: func(channelID int64, op projection.Op) (int64, error) {
			messageID++
			header := projection.Format(op)
			_, err := projection.ProjectFromOp(db, channelID, messageID, op, actorID, header)
			return messageID, err
		},
		ActorID: func(context.Context) (int64, error) {
			return actorID, nil
		},
		Now: func() time.Time {
			return time.Unix(1234, 0)
		},
	}
}

type writePathBlockingUploadTelegram struct {
	*tgclient.Fake
	entered chan<- struct{}
	release <-chan struct{}
}

func (client *writePathBlockingUploadTelegram) waitForUploadRelease(ctx context.Context) error {
	select {
	case client.entered <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-client.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (client *writePathBlockingUploadTelegram) SendFile(
	ctx context.Context,
	peer tgclient.InputPeer,
	source io.Reader,
	name, caption string,
	totalSize int64,
	onProgress func(sent, total int64),
) (tgclient.SendFileResult, error) {
	if err := client.waitForUploadRelease(ctx); err != nil {
		return tgclient.SendFileResult{}, err
	}
	return client.Fake.SendFile(ctx, peer, source, name, caption, totalSize, onProgress)
}

func (client *writePathBlockingUploadTelegram) SendFileWithRandomID(
	ctx context.Context,
	peer tgclient.InputPeer,
	source io.Reader,
	name, caption string,
	totalSize int64,
	onProgress func(sent, total int64),
	randomID int64,
) (tgclient.SendFileResult, error) {
	if err := client.waitForUploadRelease(ctx); err != nil {
		return tgclient.SendFileResult{}, err
	}
	return client.Fake.SendFileWithRandomID(ctx, peer, source, name, caption, totalSize, onProgress, randomID)
}

func TestWritePathHarnessMeasuresSmallUploadDefaultAndCustom(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "small-upload.txt")
	payload := []byte("small plaintext upload; no scratch file should be needed")
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatalf("create small upload source: %v", err)
	}

	for _, tc := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, err := runWritePathScenario(t, tc.custom, func(*writePathHarness) error {
				service := newWritePathUploadService(t)
				uploaded, err := service.Upload(
					context.Background(),
					writePathUploadChannelID,
					[]string{sourcePath},
					[]string{""},
					false,
				)
				if err != nil {
					return fmt.Errorf("upload small plaintext source: %w", err)
				}
				if len(uploaded) != 1 || uploaded[0].Size != int64(len(payload)) {
					return fmt.Errorf("uploaded metadata = %+v; want one %d-byte file", uploaded, len(payload))
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(report.unknown) != 0 {
				t.Fatalf("unclassified write paths: %v", report.unknown)
			}
			if len(report.deltas) != 0 {
				t.Fatalf("small upload created or changed temporary/cache files: %+v", report.deltas)
			}
			if len(report.removed) != 0 {
				t.Fatalf("small upload removed pre-existing files: %+v", report.removed)
			}
			if len(report.events) != 0 {
				t.Fatalf("small plaintext upload emitted staging/cache write events: %+v", report.events)
			}
		})
	}
}

func TestWritePathHarnessMeasuresMultipartUploadDefaultAndCustom(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "multipart-upload.bin")
	payload := []byte("abcdefghijklm")
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatalf("create multipart upload source: %v", err)
	}

	for _, tc := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, err := runWritePathScenario(t, tc.custom, func(*writePathHarness) error {
				service := newWritePathUploadService(t)
				service.MaxUploadBytes = 4
				uploaded, err := service.Upload(
					context.Background(),
					writePathUploadChannelID,
					[]string{sourcePath},
					[]string{""},
					false,
				)
				if err != nil {
					return fmt.Errorf("upload multipart plaintext source: %w", err)
				}
				if len(uploaded) != 1 || uploaded[0].Size != int64(len(payload)) {
					return fmt.Errorf("uploaded metadata = %+v; want one %d-byte multipart file", uploaded, len(payload))
				}
				parts, err := projection.MultipartParts(service.DB, writePathUploadChannelID, int64(uploaded[0].MsgID))
				if err != nil {
					return fmt.Errorf("resolve multipart parts: %w", err)
				}
				wantSizes := []int64{4, 4, 4, 1}
				if len(parts) != len(wantSizes) {
					return fmt.Errorf("multipart parts = %d, want %d: %+v", len(parts), len(wantSizes), parts)
				}
				var total int64
				for i, part := range parts {
					if part.Size != wantSizes[i] {
						return fmt.Errorf("part %d size = %d, want %d", i, part.Size, wantSizes[i])
					}
					total += part.Size
				}
				if total != int64(len(payload)) {
					return fmt.Errorf("multipart stored bytes = %d, want %d", total, len(payload))
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(report.unknown) != 0 {
				t.Fatalf("unclassified write paths: %v", report.unknown)
			}
			if len(report.deltas) != 0 {
				t.Fatalf("multipart upload created or changed temporary/cache files: %+v", report.deltas)
			}
			if len(report.removed) != 0 {
				t.Fatalf("multipart upload removed pre-existing files: %+v", report.removed)
			}
			if len(report.events) != 0 {
				t.Fatalf("plain multipart upload emitted staging/cache write events: %+v", report.events)
			}
		})
	}
}

func TestWritePathHarnessEncryptedMultipartSourceLocalStagingAndCacheOverride(t *testing.T) {
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		t.Skip("mobile encrypted multipart staging uses the app-private cache, not source-local storage")
	}

	const partSize int64 = 64 * 1024
	payload := bytes.Repeat([]byte{0x53}, int(2*partSize+777))

	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default source-local"},
		{name: "custom cache override", custom: true},
	} {
		t.Run(cacheCase.name, func(t *testing.T) {
			var selectedCache string
			var storedSize int64
			report, err := runWritePathScenario(t, cacheCase.custom, func(h *writePathHarness) error {
				selectedCache = h.selectedCache
				sourceDir := filepath.Join(h.roots[0].path, "external-source-volume")
				if err := os.MkdirAll(sourceDir, 0o700); err != nil {
					return fmt.Errorf("create named source directory: %w", err)
				}
				sourcePath := filepath.Join(sourceDir, "large-encrypted-source.bin")
				if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
					return fmt.Errorf("write multipart source file: %w", err)
				}
				defer os.Remove(sourcePath)

				service := newWritePathUploadService(t)
				service.MaxUploadBytes = partSize
				service.MasterKeyForUpload = func(_ int64, encrypted bool) ([]byte, error) {
					if !encrypted {
						return nil, nil
					}
					return bytes.Repeat([]byte{0x5a}, 32), nil
				}

				fake := service.TG.(*tgclient.Fake)
				entered := make(chan struct{}, 8)
				release := make(chan struct{})
				var releaseOnce sync.Once
				releaseSends := func() { releaseOnce.Do(func() { close(release) }) }
				uploadCtx, cancelUpload := context.WithTimeout(context.Background(), 15*time.Second)
				var uploadWG sync.WaitGroup
				defer func() {
					releaseSends()
					cancelUpload()
					uploadWG.Wait()
				}()
				service.TG = &writePathBlockingUploadTelegram{
					Fake: fake, entered: entered, release: release,
				}

				type uploadResult struct {
					files []filesvc.Metadata
					err   error
				}
				results := make(chan uploadResult, 1)
				uploadWG.Add(1)
				go func() {
					defer uploadWG.Done()
					files, err := service.Upload(
						uploadCtx, writePathUploadChannelID,
						[]string{sourcePath}, []string{""}, true,
					)
					results <- uploadResult{files: files, err: err}
				}()

				select {
				case <-entered:
				case result := <-results:
					releaseSends()
					return fmt.Errorf("encrypted multipart upload returned before staging its first part: files=%d err=%v",
						len(result.files), result.err)
				case <-time.After(5 * time.Second):
					releaseSends()
					return fmt.Errorf("encrypted multipart upload did not reach the first Telegram send")
				}
				h.samplePeakBytes()

				stagingDir := sourceDir
				if cacheCase.custom {
					stagingDir = selectedCache
				}
				stagingEntries, err := os.ReadDir(stagingDir)
				if err != nil {
					return fmt.Errorf("read live staged-part directory %q: %w", stagingDir, err)
				}
				var stagedPath string
				for _, entry := range stagingEntries {
					if strings.HasPrefix(entry.Name(), ".tdrive-upload-part-") {
						stagedPath = filepath.Join(stagingDir, entry.Name())
						break
					}
				}
				if stagedPath == "" {
					return fmt.Errorf("no live .tdrive-upload-part-* file in %q while Telegram send is blocked", stagingDir)
				}
				stagedInfo, err := os.Stat(stagedPath)
				if err != nil || stagedInfo.Size() != partSize {
					return fmt.Errorf("live staged part info=%v err=%v; want exactly one %d-byte part", stagedInfo, err, partSize)
				}
				sourceEntries, err := os.ReadDir(sourceDir)
				if err != nil {
					return fmt.Errorf("read original source directory: %w", err)
				}
				wantSourceEntries := 2
				if cacheCase.custom {
					wantSourceEntries = 1
				}
				if len(sourceEntries) != wantSourceEntries {
					return fmt.Errorf("source directory entries while first send is blocked = %v; want %d (source plus source-local stage only when default)", sourceEntries, wantSourceEntries)
				}

				releaseSends()
				var uploaded uploadResult
				select {
				case uploaded = <-results:
				case <-uploadCtx.Done():
					return fmt.Errorf("encrypted multipart upload did not finish after releasing Telegram sends: %w", uploadCtx.Err())
				}
				if uploaded.err != nil {
					return fmt.Errorf("encrypted multipart upload: %w", uploaded.err)
				}
				if len(uploaded.files) != 1 || !uploaded.files[0].Encrypted {
					return fmt.Errorf("encrypted multipart metadata = %+v; want one encrypted logical file", uploaded.files)
				}
				storedSize = uploaded.files[0].Size
				wantStoredSize := int64(len(payload)) + 50 + 16*3
				if storedSize != wantStoredSize {
					return fmt.Errorf("encrypted multipart stored size = %d; want TDE1 stored size %d", storedSize, wantStoredSize)
				}

				remainingSourceEntries, err := os.ReadDir(sourceDir)
				if err != nil {
					return fmt.Errorf("read source directory after upload cleanup: %w", err)
				}
				if len(remainingSourceEntries) != 1 || remainingSourceEntries[0].Name() != filepath.Base(sourcePath) {
					return fmt.Errorf("source directory after multipart cleanup = %v; want only original source", remainingSourceEntries)
				}
				remainingStagingEntries, err := os.ReadDir(stagingDir)
				if err != nil {
					return fmt.Errorf("read staging directory after upload cleanup: %w", err)
				}
				for _, entry := range remainingStagingEntries {
					if strings.HasPrefix(entry.Name(), ".tdrive-upload-part-") {
						return fmt.Errorf("staged part %q remains after successful send", entry.Name())
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(report.unknown) != 0 {
				t.Fatalf("unclassified source-local multipart writes: %v", report.unknown)
			}
			if len(report.deltas) != 0 || len(report.removed) != 0 {
				t.Fatalf("encrypted multipart upload left or removed files: created/changed=%+v removed=%+v",
					report.deltas, report.removed)
			}
			expectedStorage := "source_local"
			if cacheCase.custom {
				expectedStorage = "tdrive_cache"
			}
			var totalBytes, largestPart int64
			for _, event := range report.events {
				if event.component != "upload-part" || event.category != "upload-part" ||
					event.storage != expectedStorage {
					t.Fatalf("multipart staging event = %+v; want component/category upload-part and storage %s",
						event, expectedStorage)
				}
				if cacheCase.custom {
					if filepath.Clean(event.cacheDir) != filepath.Clean(selectedCache) {
						t.Fatalf("custom-cache upload-part event = %+v; want cache %q", event, selectedCache)
					}
				} else if event.cacheDir != "" {
					t.Fatalf("source-local upload-part event unexpectedly names cache directory: %+v", event)
				}
				if event.bytes <= 0 || event.bytes > partSize {
					t.Fatalf("staged part event has invalid byte count: %+v", event)
				}
				totalBytes += event.bytes
				if event.bytes > largestPart {
					largestPart = event.bytes
				}
			}
			wantParts := int((storedSize + partSize - 1) / partSize)
			if len(report.events) != wantParts || wantParts != 3 {
				t.Fatalf("multipart staging events = %d; want %d parts: %+v", len(report.events), wantParts, report.events)
			}
			if totalBytes != storedSize {
				t.Fatalf("sum of staged-part bytes = %d; want uploaded ciphertext metadata size %d", totalBytes, storedSize)
			}
			if largestPart != partSize || report.peakBytes["upload-part"] != partSize {
				t.Fatalf("largest part / sampled peak = %d/%d; want one %d-byte staging part",
					largestPart, report.peakBytes["upload-part"], partSize)
			}
		})
	}
}

func TestWritePathHarnessMeasuresEncryptedAndPlainUploadDefaultAndCustom(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "encrypted-upload.txt")
	payload := []byte("measure the encrypted ciphertext upload temp")
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatalf("create encrypted upload source: %v", err)
	}

	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		for _, encrypted := range []bool{false, true} {
			kind := "plain"
			if encrypted {
				kind = "encrypted"
			}
			t.Run(cacheCase.name+"/"+kind, func(t *testing.T) {
				selectedCache := ""
				report, err := runWritePathScenario(t, cacheCase.custom, func(h *writePathHarness) error {
					selectedCache = h.selectedCache
					service := newWritePathUploadService(t)
					if encrypted {
						service.MasterKeyForUpload = func(_ int64, wantEncrypted bool) ([]byte, error) {
							if !wantEncrypted {
								return nil, nil
							}
							return bytes.Repeat([]byte{0x4d}, 32), nil
						}
					}
					uploaded, err := service.Upload(
						context.Background(),
						writePathUploadChannelID,
						[]string{sourcePath},
						[]string{""},
						encrypted,
					)
					if err != nil {
						return fmt.Errorf("upload source (encrypted=%t): %w", encrypted, err)
					}
					if len(uploaded) != 1 || uploaded[0].Encrypted != encrypted {
						return fmt.Errorf("uploaded metadata = %+v; want one file encrypted=%t", uploaded, encrypted)
					}
					wantSize := int64(len(payload))
					if encrypted {
						// TDE1 has a 50-byte header and one 16-byte AEAD tag
						// for this source (well below the 64 KiB chunk boundary).
						wantSize += 50 + 16
					}
					if uploaded[0].Size != wantSize {
						return fmt.Errorf("uploaded stored size = %d, want %d", uploaded[0].Size, wantSize)
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				if len(report.unknown) != 0 {
					t.Fatalf("unclassified write paths: %v", report.unknown)
				}
				if len(report.deltas) != 0 {
					t.Fatalf("upload left temporary/cache files: %+v", report.deltas)
				}
				if len(report.removed) != 0 {
					t.Fatalf("upload removed pre-existing files: %+v", report.removed)
				}
				if !encrypted {
					if len(report.events) != 0 {
						t.Fatalf("plain upload unexpectedly staged bytes: %+v", report.events)
					}
					return
				}
				if len(report.events) != 1 {
					t.Fatalf("encrypted upload write events = %d, want one ciphertext temp: %+v", len(report.events), report.events)
				}
				event := report.events[0]
				wantBytes := int64(50 + len(payload) + 16)
				if event.component != "upload-ciphertext" || event.category != "upload-ciphertext" ||
					event.storage != "tdrive_cache" || filepath.Clean(event.cacheDir) != filepath.Clean(selectedCache) ||
					event.bytes != wantBytes || report.peakBytes["upload-ciphertext"] != wantBytes {
					t.Fatalf("encrypted upload write event = %+v, peak bytes=%d; want cache=%q bytes=%d",
						event, report.peakBytes["upload-ciphertext"], selectedCache, wantBytes)
				}
			})
		}
	}
}

func TestWritePathHarnessLowMemoryUploadDoesNotSpill(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "low-memory-upload.bin")
	payload := bytes.Repeat([]byte("m"), (1<<20)+23)
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatalf("create low-memory upload source: %v", err)
	}

	for _, tc := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, err := runWritePathScenario(t, tc.custom, func(*writePathHarness) error {
				previousGoLimit := debug.SetMemoryLimit(-1)
				previousBudgetLimit := memorylimit.ProcessBudget().Limit()
				defer func() {
					debug.SetMemoryLimit(previousGoLimit)
					memorylimit.ProcessBudget().SetLimit(previousBudgetLimit)
				}()

				low, err := memorylimit.Calculate(
					memorylimit.Preference{Mode: memorylimit.ModeLow},
					8*1024*memorylimit.MiB,
					false,
				)
				if err != nil {
					return fmt.Errorf("calculate desktop Low memory profile: %w", err)
				}
				if low.EffectiveMiB != 256 {
					return fmt.Errorf("Low profile effective limit = %d MiB, want 256 MiB", low.EffectiveMiB)
				}
				memorylimit.Apply(low)
				actualGoLimit := debug.SetMemoryLimit(-1)
				debug.SetMemoryLimit(actualGoLimit)
				wantGoLimit := int64(low.EffectiveMiB * memorylimit.MiB)
				if actualGoLimit != wantGoLimit {
					return fmt.Errorf("Go soft memory limit = %d, want %d", actualGoLimit, wantGoLimit)
				}
				wantBudget := wantGoLimit * 70 / 100
				if got := memorylimit.ProcessBudget().Limit(); got != uint64(wantBudget) {
					return fmt.Errorf("transient budget = %d, want 70%% Low-profile budget %d", got, wantBudget)
				}

				service := newWritePathUploadService(t)
				service.MaxUploadBytes = 128 << 10
				uploaded, err := service.Upload(
					context.Background(),
					writePathUploadChannelID,
					[]string{sourcePath},
					[]string{""},
					false,
				)
				if err != nil {
					return fmt.Errorf("upload under Low memory profile: %w", err)
				}
				if len(uploaded) != 1 || uploaded[0].Size != int64(len(payload)) {
					return fmt.Errorf("uploaded metadata = %+v; want one %d-byte file", uploaded, len(payload))
				}
				parts, err := projection.MultipartParts(service.DB, writePathUploadChannelID, int64(uploaded[0].MsgID))
				if err != nil {
					return fmt.Errorf("resolve Low-profile multipart parts: %w", err)
				}
				const partBytes int64 = 128 << 10
				wantParts := int((int64(len(payload)) + partBytes - 1) / partBytes)
				if len(parts) != wantParts {
					return fmt.Errorf("Low-profile multipart parts = %d, want %d", len(parts), wantParts)
				}
				var total int64
				for i, part := range parts {
					want := min(partBytes, int64(len(payload))-int64(i)*partBytes)
					if part.Size != want {
						return fmt.Errorf("Low-profile part %d size = %d, want %d", i, part.Size, want)
					}
					total += part.Size
				}
				if total != int64(len(payload)) {
					return fmt.Errorf("Low-profile stored bytes = %d, want %d", total, len(payload))
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(report.unknown) != 0 {
				t.Fatalf("unclassified write paths: %v", report.unknown)
			}
			if len(report.deltas) != 0 {
				t.Fatalf("Low-profile upload left temporary/cache files: %+v", report.deltas)
			}
			if len(report.removed) != 0 {
				t.Fatalf("Low-profile upload removed pre-existing files: %+v", report.removed)
			}
			if len(report.events) != 0 {
				t.Fatalf("Low-profile plaintext upload emitted staging/cache write events: %+v", report.events)
			}
		})
	}
}

type writePathCancelingTelegram struct {
	*tgclient.Fake
	cancel          context.CancelFunc
	cancelAtPercent int64
}

func (client *writePathCancelingTelegram) sendUntilCanceled(
	ctx context.Context,
	peer tgclient.InputPeer,
	source io.Reader,
	name, caption string,
	totalSize int64,
	onProgress func(sent, total int64),
	send func(io.Reader) (tgclient.SendFileResult, error),
) (tgclient.SendFileResult, error) {
	if client.cancelAtPercent <= 0 {
		client.cancel()
		return tgclient.SendFileResult{}, context.Canceled
	}
	targetBytes := (totalSize*client.cancelAtPercent + 99) / 100
	var body bytes.Buffer
	buffer := make([]byte, 32*1024)
	var sent int64
	for {
		if err := ctx.Err(); err != nil {
			return tgclient.SendFileResult{}, err
		}
		n, readErr := source.Read(buffer)
		if n > 0 {
			_, _ = body.Write(buffer[:n])
			sent += int64(n)
			if onProgress != nil {
				onProgress(sent, totalSize)
			}
			if sent >= targetBytes {
				client.cancel()
				return tgclient.SendFileResult{}, context.Canceled
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return tgclient.SendFileResult{}, readErr
		}
	}
	return send(bytes.NewReader(body.Bytes()))
}

func (client *writePathCancelingTelegram) SendFile(
	ctx context.Context,
	peer tgclient.InputPeer,
	source io.Reader,
	name, caption string,
	totalSize int64,
	onProgress func(sent, total int64),
) (tgclient.SendFileResult, error) {
	return client.sendUntilCanceled(ctx, peer, source, name, caption, totalSize, onProgress,
		func(body io.Reader) (tgclient.SendFileResult, error) {
			return client.Fake.SendFile(ctx, peer, body, name, caption, totalSize, nil)
		})
}

func (client *writePathCancelingTelegram) SendFileWithRandomID(
	ctx context.Context,
	peer tgclient.InputPeer,
	source io.Reader,
	name, caption string,
	totalSize int64,
	onProgress func(sent, total int64),
	randomID int64,
) (tgclient.SendFileResult, error) {
	return client.sendUntilCanceled(ctx, peer, source, name, caption, totalSize, onProgress,
		func(body io.Reader) (tgclient.SendFileResult, error) {
			return client.Fake.SendFileWithRandomID(ctx, peer, body, name, caption, totalSize, nil, randomID)
		})
}

func TestWritePathHarnessCanceledEncryptedUploadCleansCiphertextTemp(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "canceled-encrypted-upload.bin")
	payload := bytes.Repeat([]byte("c"), (2<<16)+5)
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatalf("create cancellation upload source: %v", err)
	}
	chunks := int64(len(payload))/(64*1024) + 1
	wantCipherBytes := int64(50+len(payload)) + 16*chunks

	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		for _, percent := range []int64{0, 50, 99} {
			t.Run(fmt.Sprintf("%s/%d-percent", cacheCase.name, percent), func(t *testing.T) {
				selectedCache := ""
				report, err := runWritePathScenario(t, cacheCase.custom, func(h *writePathHarness) error {
					selectedCache = h.selectedCache
					service := newWritePathUploadService(t)
					fake := service.TG.(*tgclient.Fake)
					ctx, cancel := context.WithCancel(context.Background())
					defer cancel()
					service.TG = &writePathCancelingTelegram{
						Fake: fake, cancel: cancel, cancelAtPercent: percent,
					}
					service.RequireEncryptionKey = func(encrypted bool) ([]byte, error) {
						if !encrypted {
							return nil, nil
						}
						return bytes.Repeat([]byte{0x61}, 32), nil
					}
					service.MasterKeyForUpload = func(_ int64, encrypted bool) ([]byte, error) {
						if !encrypted {
							return nil, nil
						}
						return bytes.Repeat([]byte{0x61}, 32), nil
					}

					uploaded, err := service.Upload(
						ctx,
						writePathUploadChannelID,
						[]string{sourcePath},
						[]string{""},
						true,
					)
					if !errors.Is(err, context.Canceled) {
						return fmt.Errorf("encrypted upload error = %v, want context.Canceled", err)
					}
					if len(uploaded) != 0 {
						return fmt.Errorf("canceled encrypted upload returned metadata: %+v", uploaded)
					}
					if accepted := len(fake.SentFiles()); accepted != 0 {
						return fmt.Errorf("fake Telegram accepted %d files before cancellation", accepted)
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				if len(report.unknown) != 0 {
					t.Fatalf("unclassified cancellation writes: %v", report.unknown)
				}
				if len(report.deltas) != 0 {
					t.Fatalf("encrypted ciphertext temp remains after %d%% cancellation: %+v", percent, report.deltas)
				}
				if len(report.removed) != 0 {
					t.Fatalf("canceled upload removed pre-existing files: %+v", report.removed)
				}
				if len(report.events) != 1 {
					t.Fatalf("canceled encrypted upload events = %d, want one ciphertext temp: %+v", len(report.events), report.events)
				}
				event := report.events[0]
				if event.component != "upload-ciphertext" || event.category != "upload-ciphertext" ||
					event.storage != "tdrive_cache" ||
					filepath.Clean(event.cacheDir) != filepath.Clean(selectedCache) ||
					event.bytes != wantCipherBytes ||
					report.peakBytes["upload-ciphertext"] != wantCipherBytes {
					t.Fatalf("canceled ciphertext event = %+v, peak=%d; want cache=%q bytes=%d",
						event, report.peakBytes["upload-ciphertext"], selectedCache, wantCipherBytes)
				}
			})
		}
	}
}

func TestWritePathHarnessTelegramFailureCleansEncryptedCiphertextTemp(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "telegram-failure-upload.bin")
	payload := bytes.Repeat([]byte("f"), (64<<10)+17)
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatalf("create failing upload source: %v", err)
	}
	chunks := int64(len(payload))/(64*1024) + 1
	wantCipherBytes := int64(50+len(payload)) + 16*chunks

	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		t.Run(cacheCase.name, func(t *testing.T) {
			selectedCache := ""
			report, err := runWritePathScenario(t, cacheCase.custom, func(h *writePathHarness) error {
				selectedCache = h.selectedCache
				service := newWritePathUploadService(t)
				fake := service.TG.(*tgclient.Fake)
				fake.FailNextSend()
				key := bytes.Repeat([]byte{0x42}, 32)
				service.RequireEncryptionKey = func(encrypted bool) ([]byte, error) {
					if !encrypted {
						return nil, nil
					}
					return bytes.Clone(key), nil
				}
				service.MasterKeyForUpload = func(_ int64, encrypted bool) ([]byte, error) {
					if !encrypted {
						return nil, nil
					}
					return bytes.Clone(key), nil
				}

				uploaded, err := service.Upload(
					context.Background(),
					writePathUploadChannelID,
					[]string{sourcePath},
					[]string{""},
					true,
				)
				if !errors.Is(err, tgclient.ErrInjectedSend) {
					return fmt.Errorf("encrypted upload error = %v, want injected Telegram send failure", err)
				}
				if len(uploaded) != 0 {
					return fmt.Errorf("failed encrypted upload returned metadata: %+v", uploaded)
				}
				if accepted := len(fake.SentFiles()); accepted != 0 {
					return fmt.Errorf("fake Telegram accepted %d files despite injected send failure", accepted)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(report.unknown) != 0 {
				t.Fatalf("unclassified Telegram-failure writes: %v", report.unknown)
			}
			if len(report.deltas) != 0 {
				t.Fatalf("ciphertext temp remains after Telegram failure: %+v", report.deltas)
			}
			if len(report.removed) != 0 {
				t.Fatalf("failed upload removed pre-existing files: %+v", report.removed)
			}
			if len(report.events) != 1 {
				t.Fatalf("failed encrypted upload events = %d, want one ciphertext temp: %+v", len(report.events), report.events)
			}
			event := report.events[0]
			if event.component != "upload-ciphertext" || event.category != "upload-ciphertext" ||
				event.storage != "tdrive_cache" ||
				filepath.Clean(event.cacheDir) != filepath.Clean(selectedCache) ||
				event.bytes != wantCipherBytes ||
				report.peakBytes["upload-ciphertext"] != wantCipherBytes {
				t.Fatalf("failed ciphertext event = %+v, peak=%d; want cache=%q bytes=%d",
					event, report.peakBytes["upload-ciphertext"], selectedCache, wantCipherBytes)
			}
		})
	}
}

type writePathCancelingDownloadClient struct {
	*tgclient.Fake
	body            []byte
	cancel          context.CancelFunc
	cancelAtPercent int64
}

func (client *writePathCancelingDownloadClient) DownloadFileAt(
	ctx context.Context,
	_ tgclient.InputPeer,
	_ int64,
	destination io.WriterAt,
	baseOffset int64,
	onProgress func(done, total int64),
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	bytesToWrite := int64(len(client.body)) * client.cancelAtPercent / 100
	if bytesToWrite > 0 {
		n, err := destination.WriteAt(client.body[:bytesToWrite], baseOffset)
		if err != nil {
			return err
		}
		if int64(n) != bytesToWrite {
			return io.ErrShortWrite
		}
		if onProgress != nil {
			onProgress(bytesToWrite, int64(len(client.body)))
		}
	}
	client.cancel()
	return context.Canceled
}

func TestWritePathHarnessCanceledDownloadRemovesDestinationLocalTemp(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "download-source.bin")
	payload := bytes.Repeat([]byte("d"), 1000)
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatalf("create upload source for download fixture: %v", err)
	}

	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		for _, percent := range []int64{0, 50, 99} {
			t.Run(fmt.Sprintf("%s/%d-percent", cacheCase.name, percent), func(t *testing.T) {
				destination := ""
				report, err := runWritePathScenario(t, cacheCase.custom, func(h *writePathHarness) error {
					destinationDir := filepath.Join(h.roots[0].path, "downloads")
					if err := os.MkdirAll(destinationDir, 0o700); err != nil {
						return fmt.Errorf("create tracked destination directory: %w", err)
					}
					destination = filepath.Join(destinationDir, "download.bin")

					service := newWritePathUploadService(t)
					uploaded, err := service.Upload(
						context.Background(),
						writePathUploadChannelID,
						[]string{sourcePath},
						[]string{""},
						false,
					)
					if err != nil {
						return fmt.Errorf("upload download fixture: %w", err)
					}
					fake := service.TG.(*tgclient.Fake)
					ctx, cancel := context.WithCancel(context.Background())
					defer cancel()
					service.TG = &writePathCancelingDownloadClient{
						Fake: fake, body: payload, cancel: cancel, cancelAtPercent: percent,
					}

					result := service.Download(
						ctx,
						writePathUploadChannelID,
						uploaded[0].MsgID,
						uploaded[0].MsgID,
						func(string) (string, error) { return destination, nil },
					)
					if result.Status != "canceled" || !errors.Is(result.Err, context.Canceled) {
						return fmt.Errorf("download result = %+v, want canceled", result)
					}
					if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
						return fmt.Errorf("canceled download published its destination: %v", err)
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				if len(report.unknown) != 0 {
					t.Fatalf("unclassified download writes: %v", report.unknown)
				}
				if len(report.deltas) != 0 {
					t.Fatalf("destination-local download temp remains after %d%% cancellation: %+v", percent, report.deltas)
				}
				if len(report.removed) != 0 {
					t.Fatalf("canceled download removed pre-existing files: %+v", report.removed)
				}
				if len(report.events) != 1 {
					t.Fatalf("canceled download events = %d, want one final temp write: %+v", len(report.events), report.events)
				}
				event := report.events[0]
				wantBytes := int64(len(payload)) * percent / 100
				if event.component != "download-final" || event.category != "download-final" ||
					event.storage != "destination_local" || event.cacheDir != "" || event.bytes != wantBytes {
					t.Fatalf("canceled download event = %+v, want destination-local bytes=%d", event, wantBytes)
				}
			})
		}
	}
}

func seedWritePathDownloadRecord(
	t *testing.T,
	service *filesvc.Service,
	fake *tgclient.Fake,
	parent, name string,
	body []byte,
	encrypted bool,
	plaintextSize int64,
) int {
	t.Helper()
	op := projection.Op{
		Type:           projection.OpFileUpload,
		Parent:         parent,
		Name:           name,
		FileSize:       int64(len(body)),
		FileUploadTime: 1234,
	}
	if encrypted {
		op.Encrypted = true
		op.PlaintextSize = plaintextSize
		op.EncryptionVersion = 1
	}
	msgID, err := service.EmitOp(writePathUploadChannelID, op)
	if err != nil {
		t.Fatalf("project download fixture %q: %v", name, err)
	}
	fake.SeedHistory(tgclient.HistoryMessage{
		MsgID:        msgID,
		Date:         1234,
		FromID:       7,
		Outgoing:     true,
		HasMedia:     true,
		MediaSize:    int64(len(body)),
		DocumentName: name,
	})
	fake.SeedDocumentBody(msgID, body)
	return int(msgID)
}

func assertNoWritePathDownloadTemps(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if strings.HasPrefix(entry.Name(), ".tdrive-download-") ||
			strings.HasPrefix(entry.Name(), ".tdrive-folder-download-") {
			return fmt.Errorf("download temp artifact remains: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWritePathHarnessEncryptedDownloadCancellationRemovesCipherAndFinalTemps(t *testing.T) {
	ciphertext := bytes.Repeat([]byte{0xa7}, 4096)
	masterKey := bytes.Repeat([]byte{0x5c}, 32)

	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		for _, percent := range []int64{0, 50, 99} {
			t.Run(fmt.Sprintf("%s/%d-percent", cacheCase.name, percent), func(t *testing.T) {
				report, err := runWritePathScenario(t, cacheCase.custom, func(h *writePathHarness) error {
					service := newWritePathUploadService(t)
					fake := service.TG.(*tgclient.Fake)
					msgID := seedWritePathDownloadRecord(
						t, service, fake, "", "encrypted-download.bin", ciphertext, true, 2048,
					)
					var providedKey []byte
					keyRequested := false
					service.RequireEncryptionKey = func(encrypted bool) ([]byte, error) {
						if !encrypted {
							return nil, nil
						}
						keyRequested = true
						providedKey = bytes.Clone(masterKey)
						return providedKey, nil
					}

					destinationDir := filepath.Join(h.roots[0].path, "encrypted-downloads")
					if err := os.MkdirAll(destinationDir, 0o700); err != nil {
						return fmt.Errorf("create encrypted download destination: %w", err)
					}
					destination := filepath.Join(destinationDir, "encrypted-download.bin")
					ctx, cancel := context.WithCancel(context.Background())
					defer cancel()
					service.TG = &writePathCancelingDownloadClient{
						Fake: fake, body: ciphertext, cancel: cancel, cancelAtPercent: percent,
					}

					result := service.Download(
						ctx, writePathUploadChannelID, msgID, msgID,
						func(string) (string, error) { return destination, nil },
					)
					if result.Status != "canceled" || !errors.Is(result.Err, context.Canceled) {
						return fmt.Errorf("encrypted download result = %+v, want canceled", result)
					}
					if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
						return fmt.Errorf("canceled encrypted download published destination: %v", err)
					}
					if !keyRequested || len(providedKey) != len(masterKey) {
						return fmt.Errorf("encrypted download key was not requested (requested=%v, len=%d)",
							keyRequested, len(providedKey))
					}
					if !bytes.Equal(providedKey, make([]byte, len(providedKey))) {
						return fmt.Errorf("download encryption key was not zeroed")
					}
					assertNoWritePathDownloadTemps(t, destinationDir)
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				if len(report.unknown) != 0 {
					t.Fatalf("unclassified encrypted-download writes: %v", report.unknown)
				}
				if len(report.deltas) != 0 || len(report.removed) != 0 {
					t.Fatalf("encrypted download left or removed files: created/changed=%+v removed=%+v",
						report.deltas, report.removed)
				}
				if len(report.events) != 2 {
					t.Fatalf("encrypted cancellation emitted %d events, want ciphertext and final temp: %+v",
						len(report.events), report.events)
				}
				events := make(map[string]writePathEvent, len(report.events))
				for _, event := range report.events {
					if event.storage != "destination_local" || event.cacheDir != "" {
						t.Fatalf("encrypted download temp event = %+v, want destination-local storage", event)
					}
					if _, exists := events[event.component]; exists {
						t.Fatalf("duplicate encrypted download event for %q: %+v", event.component, report.events)
					}
					events[event.component] = event
				}
				wantCipherBytes := int64(len(ciphertext)) * percent / 100
				for component, wantBytes := range map[string]int64{
					"download-ciphertext": wantCipherBytes,
					"download-final":      0,
				} {
					event, ok := events[component]
					wantCategory := writePathCategoryForComponent(component)
					if !ok || event.category != wantCategory || event.bytes != wantBytes {
						t.Fatalf("%s event = (%+v, %v), want category=%q destination-local bytes=%d",
							component, event, ok, wantCategory, wantBytes)
					}
				}
			})
		}
	}
}

func TestWritePathHarnessFolderDownloadCancellationRemovesStagingAndFileTemps(t *testing.T) {
	body := bytes.Repeat([]byte("folder-download"), 256)
	const folderID = "d:write-path-cancel-folder"

	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		for _, percent := range []int64{0, 50, 99} {
			t.Run(fmt.Sprintf("%s/%d-percent", cacheCase.name, percent), func(t *testing.T) {
				report, err := runWritePathScenario(t, cacheCase.custom, func(h *writePathHarness) error {
					service := newWritePathUploadService(t)
					fake := service.TG.(*tgclient.Fake)
					if _, err := service.EmitOp(writePathUploadChannelID, projection.Op{
						Type: projection.OpMkdir, Obj: folderID,
						Parent: projection.RootParent, Name: "CanceledFolder",
					}); err != nil {
						return fmt.Errorf("project folder download fixture: %w", err)
					}
					msgID := seedWritePathDownloadRecord(
						t, service, fake, folderID, "inside.bin", body, false, 0,
					)

					destinationParent := filepath.Join(h.roots[0].path, "folder-download-destinations")
					if err := os.MkdirAll(destinationParent, 0o700); err != nil {
						return fmt.Errorf("create folder download destination parent: %w", err)
					}
					ctx, cancel := context.WithCancel(context.Background())
					defer cancel()
					service.TG = &writePathCancelingDownloadClient{
						Fake: fake, body: body, cancel: cancel, cancelAtPercent: percent,
					}

					result := service.DownloadFolder(
						ctx, writePathUploadChannelID, folderID,
						func(string) (string, error) { return destinationParent, nil },
					)
					if result.Status != "canceled" || !errors.Is(result.Err, context.Canceled) {
						return fmt.Errorf("folder download result = %+v, want canceled (fixture msg=%d)", result, msgID)
					}
					finalPath := filepath.Join(destinationParent, "CanceledFolder")
					if _, err := os.Lstat(finalPath); !errors.Is(err, os.ErrNotExist) {
						return fmt.Errorf("canceled folder download published final tree: %v", err)
					}
					entries, err := os.ReadDir(destinationParent)
					if err != nil {
						return fmt.Errorf("read folder download destination parent: %w", err)
					}
					if len(entries) != 0 {
						return fmt.Errorf("folder staging directory remains after cancellation: %v", entries)
					}
					assertNoWritePathDownloadTemps(t, destinationParent)
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				if len(report.unknown) != 0 {
					t.Fatalf("unclassified folder-download writes: %v", report.unknown)
				}
				if len(report.deltas) != 0 || len(report.removed) != 0 {
					t.Fatalf("folder download left or removed files: created/changed=%+v removed=%+v",
						report.deltas, report.removed)
				}
				if len(report.events) != 2 {
					t.Fatalf("folder cancellation emitted %d events, want folder workspace and nested download temp: %+v",
						len(report.events), report.events)
				}
				wantBytes := int64(len(body)) * percent / 100
				events := make(map[string]writePathEvent, len(report.events))
				for _, event := range report.events {
					if event.storage != "destination_local" || event.cacheDir != "" {
						t.Fatalf("folder cancellation event = %+v; want destination-local storage", event)
					}
					if _, exists := events[event.component]; exists {
						t.Fatalf("duplicate folder cancellation event %q: %+v", event.component, report.events)
					}
					events[event.component] = event
				}
				workspace, workspaceOK := events["folder-download-workspace"]
				if !workspaceOK || workspace.category != "folder-download staging" || workspace.bytes != 0 {
					t.Fatalf("folder workspace event = (%+v, %v); want zero-byte destination-local staging event", workspace, workspaceOK)
				}
				finalTemp, finalOK := events["download-final"]
				if !finalOK || finalTemp.category != "download-final" || finalTemp.bytes != wantBytes {
					t.Fatalf("nested final-temp event = (%+v, %v); want destination-local bytes=%d", finalTemp, finalOK, wantBytes)
				}
			})
		}
	}
}

type writePathCountingRangeClient struct {
	tgclient.RangeClient
	mu    sync.Mutex
	calls int
	bytes int64
}

func (client *writePathCountingRangeClient) ReadDocumentRange(
	ctx context.Context,
	ref tgclient.DocumentRef,
	offset int64,
	dst []byte,
) (int, error) {
	n, err := client.RangeClient.ReadDocumentRange(ctx, ref, offset, dst)
	if err == nil {
		client.mu.Lock()
		client.calls++
		client.bytes += int64(n)
		client.mu.Unlock()
	}
	return n, err
}

func (client *writePathCountingRangeClient) snapshot() (int, int64) {
	client.mu.Lock()
	defer client.mu.Unlock()
	return client.calls, client.bytes
}

type writePathDisabledVideoThumbnailer struct{}

func (writePathDisabledVideoThumbnailer) Available() bool { return false }

func (writePathDisabledVideoThumbnailer) GenerateVideoThumbnail(context.Context, string, string, int) error {
	return errors.New("video thumbnail generation disabled in write-path test")
}

func TestWritePathHarnessImagePreviewAndVideoRangeCacheDoNotWriteDisk(t *testing.T) {
	imageBytes := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89,
	}
	imagePath := filepath.Join(t.TempDir(), "preview.png")
	if err := os.WriteFile(imagePath, imageBytes, 0o600); err != nil {
		t.Fatalf("create image preview source: %v", err)
	}
	videoBytes := bytes.Repeat([]byte{0x37}, int(tgclient.RangeReadMaxBytes))
	videoPath := filepath.Join(t.TempDir(), "range-cache.mp4")
	if err := os.WriteFile(videoPath, videoBytes, 0o600); err != nil {
		t.Fatalf("create video range source: %v", err)
	}

	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		t.Run(cacheCase.name, func(t *testing.T) {
			report, err := runWritePathScenario(t, cacheCase.custom, func(*writePathHarness) error {
				service := newWritePathUploadService(t)
				imageUpload, err := service.Upload(
					context.Background(), writePathUploadChannelID,
					[]string{imagePath}, []string{""}, false,
				)
				if err != nil {
					return fmt.Errorf("upload image preview fixture: %w", err)
				}
				videoUpload, err := service.Upload(
					context.Background(), writePathUploadChannelID,
					[]string{videoPath}, []string{""}, false,
				)
				if err != nil {
					return fmt.Errorf("upload video range fixture: %w", err)
				}

				preview, err := service.PreviewFile(context.Background(), writePathUploadChannelID, imageUpload[0].MsgID)
				if err != nil {
					return fmt.Errorf("preview image file: %w", err)
				}
				decodedPreview, err := base64.StdEncoding.DecodeString(preview.DataBase64)
				if err != nil || !bytes.Equal(decodedPreview, imageBytes) || preview.MimeType != "image/png" {
					return fmt.Errorf("image preview mime=%q bytes=%d err=%v; want exact %d-byte PNG",
						preview.MimeType, len(decodedPreview), err, len(imageBytes))
				}

				fake := service.TG.(*tgclient.Fake)
				previewKey := bytes.Repeat([]byte{0x2a}, 32)
				var encryptedImage bytes.Buffer
				if err := tdcrypto.EncryptStream(bytes.NewReader(imageBytes), &encryptedImage, previewKey, int64(len(imageBytes))); err != nil {
					return fmt.Errorf("encrypt in-memory image preview fixture: %w", err)
				}
				encryptedMsgID := seedWritePathDownloadRecord(
					t, service, fake, "", "encrypted-preview.png", encryptedImage.Bytes(), true, int64(len(imageBytes)),
				)
				var suppliedPreviewKey []byte
				service.RequireEncryptionKey = func(encrypted bool) ([]byte, error) {
					if !encrypted {
						return nil, nil
					}
					suppliedPreviewKey = bytes.Clone(previewKey)
					return suppliedPreviewKey, nil
				}
				encryptedPreview, err := service.PreviewFile(context.Background(), writePathUploadChannelID, encryptedMsgID)
				if err != nil {
					return fmt.Errorf("preview encrypted image file: %w", err)
				}
				decodedEncryptedPreview, err := base64.StdEncoding.DecodeString(encryptedPreview.DataBase64)
				if err != nil || !bytes.Equal(decodedEncryptedPreview, imageBytes) || encryptedPreview.MimeType != "image/png" {
					return fmt.Errorf("encrypted image preview mime=%q bytes=%d err=%v; want exact %d-byte PNG",
						encryptedPreview.MimeType, len(decodedEncryptedPreview), err, len(imageBytes))
				}
				if !bytes.Equal(suppliedPreviewKey, make([]byte, len(suppliedPreviewKey))) {
					return fmt.Errorf("encrypted preview key was not zeroed")
				}

				ranges := &writePathCountingRangeClient{RangeClient: fake}
				videoService := media.NewService(media.Config{
					DB:             service.DB,
					Peers:          writePathUploadPeerResolver{peer: tgclient.InputPeer{ChannelID: writePathUploadChannelID, AccessHash: 99}},
					Ranges:         ranges,
					ThumbGenerator: writePathDisabledVideoThumbnailer{},
				})
				defer videoService.Close()

				opened, err := videoService.Open(context.Background(), writePathUploadChannelID, int64(videoUpload[0].MsgID))
				if err != nil {
					return fmt.Errorf("open video stream: %w", err)
				}
				defer videoService.CloseSession(opened.Token)

				readRange := func() ([]byte, error) {
					req, err := http.NewRequestWithContext(
						context.Background(), http.MethodGet, opened.URL, nil,
					)
					if err != nil {
						return nil, err
					}
					req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", len(videoBytes)-1))
					resp, err := http.DefaultClient.Do(req)
					if err != nil {
						return nil, err
					}
					defer resp.Body.Close()
					if resp.StatusCode != http.StatusPartialContent {
						return nil, fmt.Errorf("video range status = %d, want 206", resp.StatusCode)
					}
					if got, want := resp.Header.Get("Content-Range"), fmt.Sprintf("bytes 0-%d/%d", len(videoBytes)-1, len(videoBytes)); got != want {
						return nil, fmt.Errorf("video Content-Range = %q, want %q", got, want)
					}
					return io.ReadAll(resp.Body)
				}
				first, err := readRange()
				if err != nil || !bytes.Equal(first, videoBytes) {
					return fmt.Errorf("first video range bytes=%d err=%v; want %d bytes", len(first), err, len(videoBytes))
				}
				firstCalls, firstBytes := ranges.snapshot()
				// The first foreground read deliberately fetches a 256 KiB
				// startup prefix before filling the full 1 MiB aligned cache
				// block. Those bytes overlap, but both reads are required by
				// RangeReader's startup-latency contract.
				wantFirstFetchBytes := int64(len(videoBytes)) + 256*1024
				if firstCalls != 2 || firstBytes != wantFirstFetchBytes {
					return fmt.Errorf("first video range fetched calls=%d bytes=%d; want 2 reads (256 KiB prefix + 1 MiB cache block), %d bytes",
						firstCalls, firstBytes, wantFirstFetchBytes)
				}
				second, err := readRange()
				if err != nil || !bytes.Equal(second, videoBytes) {
					return fmt.Errorf("cached video range bytes=%d err=%v; want %d bytes", len(second), err, len(videoBytes))
				}
				secondCalls, secondBytes := ranges.snapshot()
				if secondCalls != firstCalls || secondBytes != firstBytes {
					return fmt.Errorf("second identical range performed extra Telegram reads: before=%d/%d after=%d/%d",
						firstCalls, firstBytes, secondCalls, secondBytes)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(report.unknown) != 0 {
				t.Fatalf("unclassified preview/range writes: %v", report.unknown)
			}
			if len(report.deltas) != 0 {
				t.Fatalf("image preview or video range cache created/changed disk files: %+v", report.deltas)
			}
			if len(report.removed) != 0 {
				t.Fatalf("preview/range cache removed pre-existing files: %+v", report.removed)
			}
			if len(report.events) != 0 {
				t.Fatalf("image preview or video range cache emitted disk-write events: %+v", report.events)
			}
		})
	}
}

func TestWritePathHarnessThreeConcurrentUploadsAndPreview(t *testing.T) {
	const concurrentUploads = 3
	imageBytes := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89,
	}
	imagePath := filepath.Join(t.TempDir(), "concurrent-preview.png")
	if err := os.WriteFile(imagePath, imageBytes, 0o600); err != nil {
		t.Fatalf("create concurrent preview source: %v", err)
	}
	uploadPaths := make([]string, concurrentUploads)
	for i := range uploadPaths {
		name := fmt.Sprintf("concurrent-encrypted-%d.bin", i)
		uploadPaths[i] = filepath.Join(t.TempDir(), name)
		payload := bytes.Repeat([]byte{byte(0x41 + i)}, 128*1024)
		if err := os.WriteFile(uploadPaths[i], payload, 0o600); err != nil {
			t.Fatalf("create concurrent upload source %q: %v", name, err)
		}
	}

	var expectedCiphertextBytes int64
	var selectedCache string
	report, err := runWritePathScenario(t, true, func(h *writePathHarness) error {
		selectedCache = h.selectedCache
		service := newWritePathUploadService(t)
		service.MaxConcurrentUploads = concurrentUploads
		service.MasterKeyForUpload = func(_ int64, encrypted bool) ([]byte, error) {
			if !encrypted {
				return nil, nil
			}
			return bytes.Repeat([]byte{0x5a}, 32), nil
		}

		// The test service's SQLite projection callback is made safe for the
		// three independent Upload calls; actual send and preview traffic stay
		// concurrent through the goroutine-safe Telegram fake.
		var emitMu sync.Mutex
		var nextMessageID int64 = 1000
		service.EmitOp = func(channelID int64, op projection.Op) (int64, error) {
			emitMu.Lock()
			defer emitMu.Unlock()
			nextMessageID++
			header := projection.Format(op)
			_, err := projection.ProjectFromOp(service.DB, channelID, nextMessageID, op, 7, header)
			return nextMessageID, err
		}

		previewFixture, err := service.Upload(
			context.Background(), writePathUploadChannelID, []string{imagePath}, []string{""}, false,
		)
		if err != nil {
			return fmt.Errorf("upload preview fixture: %w", err)
		}
		if len(previewFixture) != 1 {
			return fmt.Errorf("preview fixture upload count = %d, want 1", len(previewFixture))
		}

		fake := service.TG.(*tgclient.Fake)
		entered := make(chan struct{}, concurrentUploads)
		release := make(chan struct{})
		var releaseOnce sync.Once
		releaseUploads := func() { releaseOnce.Do(func() { close(release) }) }
		defer releaseUploads()
		uploadCtx, cancelUploads := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancelUploads()
		var uploadWG sync.WaitGroup
		defer func() {
			releaseUploads()
			cancelUploads()
			uploadWG.Wait()
		}()
		service.TG = &writePathBlockingUploadTelegram{
			Fake: fake, entered: entered, release: release,
		}

		type uploadResult struct {
			files []filesvc.Metadata
			err   error
		}
		results := make(chan uploadResult, concurrentUploads)
		start := make(chan struct{})
		for _, sourcePath := range uploadPaths {
			uploadWG.Add(1)
			go func(source string) {
				defer uploadWG.Done()
				<-start
				files, err := service.Upload(
					uploadCtx, writePathUploadChannelID, []string{source}, []string{""}, true,
				)
				results <- uploadResult{files: files, err: err}
			}(sourcePath)
		}
		close(start)

		// Each send is held only after encryption has produced its selected-
		// cache temp file, so all three ciphertext files coexist at this point.
		for i := 0; i < concurrentUploads; i++ {
			select {
			case <-entered:
			case result := <-results:
				releaseUploads()
				return fmt.Errorf("upload completed before all concurrent sends entered: files=%d err=%v", len(result.files), result.err)
			case <-time.After(5 * time.Second):
				releaseUploads()
				return fmt.Errorf("only %d of %d encrypted uploads reached the blocked send", i, concurrentUploads)
			}
		}
		h.samplePeakBytes()

		previewCtx, cancelPreview := context.WithTimeout(context.Background(), 5*time.Second)
		previewDone := make(chan error, 1)
		go func() {
			preview, err := service.PreviewFile(previewCtx, writePathUploadChannelID, previewFixture[0].MsgID)
			if err != nil {
				previewDone <- fmt.Errorf("preview during concurrent uploads: %w", err)
				return
			}
			decoded, err := base64.StdEncoding.DecodeString(preview.DataBase64)
			if err != nil || preview.MimeType != "image/png" || !bytes.Equal(decoded, imageBytes) {
				previewDone <- fmt.Errorf("concurrent preview mime=%q bytes=%d err=%v; want exact %d-byte PNG",
					preview.MimeType, len(decoded), err, len(imageBytes))
				return
			}
			previewDone <- nil
		}()
		var previewErr error
		previewTimedOut := false
		select {
		case previewErr = <-previewDone:
		case <-previewCtx.Done():
			previewErr = fmt.Errorf("image preview did not finish while all three upload sends were blocked: %w", previewCtx.Err())
			previewTimedOut = true
		}
		cancelPreview()
		releaseUploads()

		for i := 0; i < concurrentUploads; i++ {
			select {
			case result := <-results:
				if result.err != nil {
					return fmt.Errorf("concurrent encrypted upload %d: %w", i, result.err)
				}
				if len(result.files) != 1 || !result.files[0].Encrypted {
					return fmt.Errorf("concurrent encrypted upload %d metadata = %+v", i, result.files)
				}
				expectedCiphertextBytes += result.files[0].Size
			case <-uploadCtx.Done():
				return fmt.Errorf("concurrent encrypted upload %d did not finish after releasing Telegram sends: %w", i, uploadCtx.Err())
			}
		}
		if previewTimedOut {
			select {
			case <-previewDone:
			case <-time.After(2 * time.Second):
				return fmt.Errorf("timed-out image preview did not stop after cancellation")
			}
		}
		if previewErr != nil {
			return previewErr
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.unknown) != 0 {
		t.Fatalf("unclassified concurrent upload/preview paths: %v", report.unknown)
	}
	if len(report.deltas) != 0 || len(report.removed) != 0 {
		t.Fatalf("concurrent uploads/preview left or removed files: created/changed=%+v removed=%+v", report.deltas, report.removed)
	}
	if len(report.events) != concurrentUploads {
		t.Fatalf("concurrent upload/preview emitted %d disk-write events, want three ciphertext writes: %+v", len(report.events), report.events)
	}
	var eventBytes int64
	for _, event := range report.events {
		if event.component != "upload-ciphertext" || event.category != "upload-ciphertext" ||
			event.storage != "tdrive_cache" || filepath.Clean(event.cacheDir) != filepath.Clean(selectedCache) {
			t.Fatalf("concurrent upload write event escaped selected cache: %+v; want cache %q", event, selectedCache)
		}
		eventBytes += event.bytes
	}
	if expectedCiphertextBytes <= 0 || eventBytes != expectedCiphertextBytes ||
		report.peakBytes["upload-ciphertext"] != expectedCiphertextBytes {
		t.Fatalf("concurrent ciphertext bytes events/peak/metadata = %d/%d/%d; want one aggregate peak across all three uploads",
			eventBytes, report.peakBytes["upload-ciphertext"], expectedCiphertextBytes)
	}
}

type writePathThumbnailTelegram struct {
	*tgclient.Fake
	imageThumb []byte

	mu             sync.Mutex
	thumbnailCalls int
}

func (client *writePathThumbnailTelegram) GetFileDocument(
	ctx context.Context,
	peer tgclient.InputPeer,
	msgID int64,
) (tgclient.FileDocument, error) {
	doc, err := client.Fake.GetFileDocument(ctx, peer, msgID)
	if err != nil {
		return tgclient.FileDocument{}, err
	}
	doc.Thumbs = []tgclient.FileThumb{{
		Type: "m", Width: 1, Height: 1, Size: len(client.imageThumb),
	}}
	return doc, nil
}

func (client *writePathThumbnailTelegram) DownloadFileThumbnail(
	ctx context.Context,
	peer tgclient.InputPeer,
	msgID int64,
	thumbType string,
	dst io.Writer,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	client.mu.Lock()
	client.thumbnailCalls++
	client.mu.Unlock()
	_, err := dst.Write(client.imageThumb)
	return err
}

func (client *writePathThumbnailTelegram) thumbnailCallCount() int {
	client.mu.Lock()
	defer client.mu.Unlock()
	return client.thumbnailCalls
}

type writePathVideoThumbnailGenerator struct {
	mu    sync.Mutex
	calls int
	frame []byte
}

func (*writePathVideoThumbnailGenerator) Available() bool { return true }

func (generator *writePathVideoThumbnailGenerator) GenerateVideoThumbnail(
	ctx context.Context,
	sourceURL string,
	outPath string,
	seconds int,
) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Range", "bytes=0-7")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	source, readErr := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if readErr != nil {
		return readErr
	}
	if response.StatusCode != http.StatusPartialContent || len(source) != 8 {
		return fmt.Errorf("video thumbnail source status/bytes = %d/%d, want 206/8", response.StatusCode, len(source))
	}
	frame := []byte(fmt.Sprintf("generated-video-thumbnail-frame-%d-%x", seconds, source))
	if err := os.WriteFile(outPath, frame, 0o600); err != nil {
		return err
	}
	generator.mu.Lock()
	generator.calls++
	generator.frame = bytes.Clone(frame)
	generator.mu.Unlock()
	return nil
}

func (generator *writePathVideoThumbnailGenerator) snapshot() (int, []byte) {
	generator.mu.Lock()
	defer generator.mu.Unlock()
	return generator.calls, bytes.Clone(generator.frame)
}

func readWritePathVideoThumbnail(url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	client := &http.Client{Timeout: time.Second}
	for {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		response, err := client.Do(request)
		if err != nil {
			return nil, err
		}
		if response.StatusCode == http.StatusOK {
			body, readErr := io.ReadAll(response.Body)
			_ = response.Body.Close()
			return body, readErr
		}
		status := response.StatusCode
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		if status != http.StatusAccepted {
			return nil, fmt.Errorf("video thumbnail HTTP status = %d, want pending or 200", status)
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("video thumbnail generation did not finish: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

func TestWritePathHarnessImageAndVideoThumbnailCachesUseSelectedCache(t *testing.T) {
	imageSource := filepath.Join(t.TempDir(), "still.png")
	imageBody := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89,
	}
	if err := os.WriteFile(imageSource, imageBody, 0o600); err != nil {
		t.Fatalf("create image source: %v", err)
	}
	videoSource := filepath.Join(t.TempDir(), "clip.mp4")
	videoBody := bytes.Repeat([]byte{0x4a}, 4096)
	if err := os.WriteFile(videoSource, videoBody, 0o600); err != nil {
		t.Fatalf("create video source: %v", err)
	}
	imageThumb := bytes.Clone(imageBody)
	cacheMaxBytes := int64(8 << 20)

	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		t.Run(cacheCase.name, func(t *testing.T) {
			selectedCache := ""
			thumbnailDir := ""
			var videoFrame []byte
			report, err := runWritePathScenario(t, cacheCase.custom, func(h *writePathHarness) error {
				selectedCache = h.selectedCache
				thumbnailDir = filepath.Join(selectedCache, "thumbnails")
				thumbCache := thumbnail.NewCache(thumbnailDir, cacheMaxBytes)

				service := newWritePathUploadService(t)
				service.Thumbs = thumbCache
				service.CacheNamespace = "write-path-thumbnail-account"
				uploadedImage, err := service.Upload(
					context.Background(), writePathUploadChannelID,
					[]string{imageSource}, []string{""}, false,
				)
				if err != nil {
					return fmt.Errorf("upload image thumbnail fixture: %w", err)
				}
				uploadedVideo, err := service.Upload(
					context.Background(), writePathUploadChannelID,
					[]string{videoSource}, []string{""}, false,
				)
				if err != nil {
					return fmt.Errorf("upload video thumbnail fixture: %w", err)
				}

				fake := service.TG.(*tgclient.Fake)
				thumbTelegram := &writePathThumbnailTelegram{Fake: fake, imageThumb: imageThumb}
				service.TG = thumbTelegram
				firstImage, err := service.Thumbnail(context.Background(), writePathUploadChannelID, uploadedImage[0].MsgID)
				if err != nil {
					return fmt.Errorf("fetch image thumbnail: %w", err)
				}
				decoded, err := base64.StdEncoding.DecodeString(firstImage.DataBase64)
				if err != nil || firstImage.MimeType != "image/png" || !bytes.Equal(decoded, imageThumb) {
					return fmt.Errorf("image thumbnail mime=%q bytes=%d err=%v", firstImage.MimeType, len(decoded), err)
				}
				firstImageCalls := thumbTelegram.thumbnailCallCount()
				if firstImageCalls != 1 {
					return fmt.Errorf("native image thumbnail calls = %d, want 1 cache fill", firstImageCalls)
				}
				secondImage, err := service.Thumbnail(context.Background(), writePathUploadChannelID, uploadedImage[0].MsgID)
				if err != nil || secondImage != firstImage {
					return fmt.Errorf("image thumbnail cache hit = %+v, %v; want first payload %+v", secondImage, err, firstImage)
				}
				if got := thumbTelegram.thumbnailCallCount(); got != firstImageCalls {
					return fmt.Errorf("image cache hit made another Telegram thumbnail request: %d -> %d", firstImageCalls, got)
				}

				videoGenerator := &writePathVideoThumbnailGenerator{}
				videoService := media.NewService(media.Config{
					DB:             service.DB,
					Peers:          writePathUploadPeerResolver{peer: tgclient.InputPeer{ChannelID: writePathUploadChannelID, AccessHash: 99}},
					Ranges:         thumbTelegram,
					Thumbs:         thumbCache,
					ThumbGenerator: videoGenerator,
				})
				opened, err := videoService.Open(
					context.Background(), writePathUploadChannelID, int64(uploadedVideo[0].MsgID),
				)
				if err != nil {
					_ = videoService.Close()
					return fmt.Errorf("open video thumbnail session: %w", err)
				}
				videoURL := opened.ThumbnailURL + "?t=14"
				videoFrame, err = readWritePathVideoThumbnail(videoURL)
				if err != nil {
					_ = videoService.Close()
					return fmt.Errorf("generate video thumbnail: %w", err)
				}
				calls, generatedFrame := videoGenerator.snapshot()
				if calls != 1 || !bytes.Equal(videoFrame, generatedFrame) {
					_ = videoService.Close()
					return fmt.Errorf("video thumbnail calls=%d served=%d generated=%d", calls, len(videoFrame), len(generatedFrame))
				}
				secondVideoFrame, err := readWritePathVideoThumbnail(videoURL)
				if err != nil || !bytes.Equal(secondVideoFrame, videoFrame) {
					_ = videoService.Close()
					return fmt.Errorf("video thumbnail cache hit bytes=%d err=%v", len(secondVideoFrame), err)
				}
				if callsAfterHit, _ := videoGenerator.snapshot(); callsAfterHit != calls {
					_ = videoService.Close()
					return fmt.Errorf("video thumbnail cache hit regenerated the frame: %d -> %d", calls, callsAfterHit)
				}
				if err := videoService.Close(); err != nil {
					return fmt.Errorf("close video thumbnail session: %w", err)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(report.unknown) != 0 {
				t.Fatalf("unclassified image/video thumbnail writes: %v", report.unknown)
			}
			if len(report.removed) != 0 {
				t.Fatalf("thumbnail caching removed pre-existing files: %+v", report.removed)
			}

			regularFiles := make(map[int64]int)
			for _, delta := range report.deltas {
				if !writePathWithin(thumbnailDir, delta.path) || delta.category != "thumbnails" {
					t.Fatalf("thumbnail cache write escaped selected cache classification: %+v", delta)
				}
				info, err := os.Lstat(delta.path)
				if err != nil {
					t.Fatalf("stat thumbnail cache delta %q: %v", delta.path, err)
				}
				if info.Mode().IsRegular() {
					regularFiles[info.Size()]++
				}
			}
			if regularFiles[int64(len(imageThumb))] != 1 || regularFiles[int64(len(videoFrame))] != 1 || len(regularFiles) != 2 {
				t.Fatalf("persisted thumbnail file sizes = %v, want one %d-byte image and one %d-byte video frame",
					regularFiles, len(imageThumb), len(videoFrame))
			}
			if report.peakBytes["thumbnails"] < int64(len(imageThumb)+len(videoFrame)) {
				t.Fatalf("peak thumbnail cache bytes = %d, want at least %d",
					report.peakBytes["thumbnails"], len(imageThumb)+len(videoFrame))
			}
			cacheWrites, videoFrameWrites, videoWorkspaceWrites := 0, 0, 0
			for _, event := range report.events {
				switch event.component {
				case "thumbnail":
					cacheWrites++
					if event.category != "thumbnails" || filepath.Clean(event.cacheDir) != filepath.Clean(thumbnailDir) ||
						(event.bytes != int64(len(imageThumb)) && event.bytes != int64(len(videoFrame))) {
						t.Fatalf("thumbnail cache write event = %+v", event)
					}
				case "video-thumbnail-workspace":
					videoWorkspaceWrites++
					if event.category != "video-thumbnail workspace" || event.storage != "tdrive_cache" ||
						filepath.Clean(event.cacheDir) != filepath.Clean(selectedCache) || event.bytes != 0 {
						t.Fatalf("video thumbnail workspace event = %+v", event)
					}
				case "video-thumbnail-frame":
					videoFrameWrites++
					if event.category != "video-thumbnail workspace" || event.storage != "tdrive_cache" ||
						filepath.Clean(event.cacheDir) != filepath.Clean(selectedCache) || event.bytes != int64(len(videoFrame)) {
						t.Fatalf("video thumbnail workspace frame event = %+v", event)
					}
				default:
					t.Fatalf("unexpected write event during thumbnail generation: %+v", event)
				}
			}
			if cacheWrites != 2 || videoFrameWrites != 1 || videoWorkspaceWrites != 1 {
				t.Fatalf("thumbnail cache/frame/workspace write events = %d/%d/%d, want 2/1/1: %+v",
					cacheWrites, videoFrameWrites, videoWorkspaceWrites, report.events)
			}
		})
	}
}

type writePathFailingVideoThumbnailGenerator struct {
	mu      sync.Mutex
	calls   int
	outPath string
}

func (*writePathFailingVideoThumbnailGenerator) Available() bool { return true }

func (generator *writePathFailingVideoThumbnailGenerator) GenerateVideoThumbnail(
	_ context.Context,
	_ string,
	outPath string,
	_ int,
) error {
	generator.mu.Lock()
	generator.calls++
	generator.outPath = outPath
	generator.mu.Unlock()
	if err := os.WriteFile(outPath, []byte("partial video thumbnail"), 0o600); err != nil {
		return err
	}
	return errors.New("injected video thumbnail generation failure after partial output")
}

func (generator *writePathFailingVideoThumbnailGenerator) snapshot() (int, string) {
	generator.mu.Lock()
	defer generator.mu.Unlock()
	return generator.calls, generator.outPath
}

func TestWritePathHarnessFailedVideoThumbnailRemovesPartialFrameAndWorkspace(t *testing.T) {
	videoSource := filepath.Join(t.TempDir(), "failed-thumbnail.mp4")
	videoBody := bytes.Repeat([]byte{0x6d}, 4096)
	if err := os.WriteFile(videoSource, videoBody, 0o600); err != nil {
		t.Fatalf("create failing video source: %v", err)
	}

	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		t.Run(cacheCase.name, func(t *testing.T) {
			selectedCache := ""
			report, err := runWritePathScenario(t, cacheCase.custom, func(h *writePathHarness) error {
				selectedCache = h.selectedCache
				service := newWritePathUploadService(t)
				uploaded, err := service.Upload(
					context.Background(), writePathUploadChannelID,
					[]string{videoSource}, []string{""}, false,
				)
				if err != nil {
					return fmt.Errorf("upload failing video thumbnail fixture: %w", err)
				}
				if len(uploaded) != 1 {
					return fmt.Errorf("video fixture upload count = %d, want 1", len(uploaded))
				}

				generator := &writePathFailingVideoThumbnailGenerator{}
				thumbnailDir := filepath.Join(selectedCache, "thumbnails")
				videoService := media.NewService(media.Config{
					DB:             service.DB,
					Peers:          writePathUploadPeerResolver{peer: tgclient.InputPeer{ChannelID: writePathUploadChannelID, AccessHash: 99}},
					Ranges:         service.TG.(*tgclient.Fake),
					Thumbs:         thumbnail.NewCache(thumbnailDir, 8<<20),
					ThumbGenerator: generator,
				})
				closed := false
				defer func() {
					if !closed {
						_ = videoService.Close()
					}
				}()
				opened, err := videoService.Open(
					context.Background(), writePathUploadChannelID, int64(uploaded[0].MsgID),
				)
				if err != nil {
					return fmt.Errorf("open video thumbnail failure session: %w", err)
				}
				_, requestErr := readWritePathVideoThumbnail(opened.ThumbnailURL + "?t=14")
				if requestErr == nil {
					return fmt.Errorf("thumbnail request succeeded despite injected partial-frame generation failure")
				}

				calls, outPath := generator.snapshot()
				if calls != 1 || outPath == "" {
					return fmt.Errorf("failing thumbnail generator calls/path = %d/%q; want one call with an output path", calls, outPath)
				}
				workspace := filepath.Dir(outPath)
				if !writePathWithin(selectedCache, workspace) {
					return fmt.Errorf("video thumbnail workspace %q escaped selected cache %q", workspace, selectedCache)
				}
				workspaceInfo, err := os.Lstat(workspace)
				if err != nil || !workspaceInfo.IsDir() {
					return fmt.Errorf("failed thumbnail workspace info=%v err=%v; want workspace retained until session close", workspaceInfo, err)
				}
				if _, err := os.Lstat(outPath); !errors.Is(err, os.ErrNotExist) {
					return fmt.Errorf("partial frame still exists after generator error: %v", err)
				}
				workspaceEntries, err := os.ReadDir(workspace)
				if err != nil {
					return fmt.Errorf("read failed thumbnail workspace: %w", err)
				}
				if len(workspaceEntries) != 0 {
					return fmt.Errorf("failed thumbnail workspace contains leftover files: %v", workspaceEntries)
				}
				if err := videoService.Close(); err != nil {
					return fmt.Errorf("close failed video thumbnail session: %w", err)
				}
				closed = true
				if _, err := os.Lstat(workspace); !errors.Is(err, os.ErrNotExist) {
					return fmt.Errorf("failed thumbnail workspace survived session close: %v", err)
				}
				if _, err := os.Stat(thumbnailDir); err == nil {
					entries, readErr := os.ReadDir(thumbnailDir)
					if readErr != nil {
						return fmt.Errorf("read thumbnail cache after failed generation: %w", readErr)
					}
					if len(entries) != 0 {
						return fmt.Errorf("failed frame was published to persistent thumbnail cache: %v", entries)
					}
				} else if !errors.Is(err, os.ErrNotExist) {
					return fmt.Errorf("inspect thumbnail cache after failure: %w", err)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(report.unknown) != 0 {
				t.Fatalf("unclassified failed-thumbnail writes: %v", report.unknown)
			}
			if len(report.deltas) != 0 || len(report.removed) != 0 {
				t.Fatalf("failed thumbnail left or removed files: created/changed=%+v removed=%+v",
					report.deltas, report.removed)
			}
			if len(report.events) != 2 {
				t.Fatalf("failed thumbnail emitted %d events, want workspace and failed frame writes: %+v",
					len(report.events), report.events)
			}
			seen := make(map[string]bool, len(report.events))
			for _, event := range report.events {
				if event.storage != "tdrive_cache" || filepath.Clean(event.cacheDir) != filepath.Clean(selectedCache) ||
					event.category != "video-thumbnail workspace" || event.bytes != 0 {
					t.Fatalf("failed video thumbnail event = %+v; want selected-cache workspace category with zero committed bytes", event)
				}
				if seen[event.component] {
					t.Fatalf("duplicate failed thumbnail event component %q: %+v", event.component, report.events)
				}
				seen[event.component] = true
			}
			if !seen["video-thumbnail-workspace"] || !seen["video-thumbnail-frame"] {
				t.Fatalf("failed thumbnail events missing workspace/frame pair: %+v", report.events)
			}
		})
	}
}

type writePathCountingWriter struct {
	dst     io.Writer
	written int64
}

func (writer *writePathCountingWriter) Write(payload []byte) (int, error) {
	n, err := writer.dst.Write(payload)
	writer.written += int64(n)
	return n, err
}

type writePathPreparationTelegram struct {
	*tgclient.Fake

	mu             sync.Mutex
	downloads      int
	downloadedSize int64
}

func (client *writePathPreparationTelegram) DownloadFile(
	ctx context.Context,
	peer tgclient.InputPeer,
	msgID int64,
	dst io.Writer,
	progress func(int64, int64),
) error {
	counter := &writePathCountingWriter{dst: dst}
	err := client.Fake.DownloadFile(ctx, peer, msgID, counter, progress)
	client.mu.Lock()
	client.downloads++
	client.downloadedSize += counter.written
	client.mu.Unlock()
	return err
}

func (client *writePathPreparationTelegram) downloadSnapshot() (int, int64) {
	client.mu.Lock()
	defer client.mu.Unlock()
	return client.downloads, client.downloadedSize
}

func writePathJPEG(t *testing.T) []byte {
	t.Helper()
	pixels := image.NewRGBA(image.Rect(0, 0, 48, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 48; x++ {
			pixels.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 5) % 256),
				G: uint8((y * 7) % 256),
				B: uint8((x + y) * 3 % 256),
				A: 255,
			})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, pixels, &jpeg.Options{Quality: 82}); err != nil {
		t.Fatalf("encode rendition-preparation JPEG: %v", err)
	}
	return encoded.Bytes()
}

func TestWritePathHarnessRenditionPreparationUsesSelectedCache(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "prepare-renditions.jpg")
	plainSource := writePathJPEG(t)
	if err := os.WriteFile(sourcePath, plainSource, 0o600); err != nil {
		t.Fatalf("create rendition-preparation source: %v", err)
	}
	masterKey := bytes.Repeat([]byte{0x53}, 32)

	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		for _, encrypted := range []bool{false, true} {
			kind := "plain"
			if encrypted {
				kind = "encrypted"
			}
			t.Run(cacheCase.name+"/"+kind, func(t *testing.T) {
				selectedCache := ""
				report, err := runWritePathScenario(t, cacheCase.custom, func(h *writePathHarness) error {
					selectedCache = h.selectedCache
					service := newWritePathUploadService(t)
					if encrypted {
						service.MasterKeyForUpload = func(_ int64, wantEncrypted bool) ([]byte, error) {
							if !wantEncrypted {
								return nil, nil
							}
							return bytes.Clone(masterKey), nil
						}
						service.RequireEncryptionKey = func(wantEncrypted bool) ([]byte, error) {
							if !wantEncrypted {
								return nil, nil
							}
							return bytes.Clone(masterKey), nil
						}
					}

					uploaded, err := service.Upload(
						context.Background(),
						writePathUploadChannelID,
						[]string{sourcePath},
						[]string{""},
						encrypted,
					)
					if err != nil || len(uploaded) != 1 {
						return fmt.Errorf("upload rendition-preparation source = %+v, err=%v", uploaded, err)
					}
					wantStoredSize := int64(len(plainSource))
					if encrypted {
						wantStoredSize = tdcrypto.CiphertextSize(int64(len(plainSource)))
					}
					if uploaded[0].Size != wantStoredSize {
						return fmt.Errorf("uploaded stored size = %d, want %d", uploaded[0].Size, wantStoredSize)
					}

					preparationTG := &writePathPreparationTelegram{Fake: service.TG.(*tgclient.Fake)}
					service.TG = preparationTG
					prepared, err := service.PrepareRemoteRenditions(
						context.Background(), writePathUploadChannelID, int64(uploaded[0].MsgID),
					)
					if err != nil || prepared != wantStoredSize {
						return fmt.Errorf("prepared source bytes = %d, err=%v; want %d", prepared, err, wantStoredSize)
					}
					for _, renditionKind := range []string{projection.RenditionThumbnail, projection.RenditionPreview} {
						rendition, err := projection.CurrentFileRendition(
							context.Background(), service.DB, writePathUploadChannelID, int64(uploaded[0].MsgID), renditionKind,
						)
						if err != nil || rendition.Size <= 0 || rendition.Encrypted != encrypted {
							return fmt.Errorf("%s rendition = %+v, err=%v; encrypted=%t", renditionKind, rendition, err, encrypted)
						}
					}
					pending, err := projection.PendingRenditionIDs(context.Background(), service.DB, writePathUploadChannelID, 128)
					if err != nil || len(pending) != 0 {
						return fmt.Errorf("pending rendition jobs after successful publish = %v, err=%v", pending, err)
					}

					// A second pass must observe both durable renditions and avoid
					// downloading the original or creating another staging file.
					preparedAgain, err := service.PrepareRemoteRenditions(
						context.Background(), writePathUploadChannelID, int64(uploaded[0].MsgID),
					)
					if err != nil || preparedAgain != 0 {
						return fmt.Errorf("second preparation bytes = %d, err=%v; want no-op", preparedAgain, err)
					}
					downloads, downloadedSize := preparationTG.downloadSnapshot()
					if downloads != 1 || downloadedSize != wantStoredSize {
						return fmt.Errorf("original download count/bytes = %d/%d, want 1/%d", downloads, downloadedSize, wantStoredSize)
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				if len(report.unknown) != 0 {
					t.Fatalf("unclassified rendition-preparation writes: %v", report.unknown)
				}
				if len(report.deltas) != 0 {
					t.Fatalf("rendition preparation left temporary/cache files: %+v", report.deltas)
				}
				if len(report.removed) != 0 {
					t.Fatalf("rendition preparation removed pre-existing files: %+v", report.removed)
				}

				wantSourceBytes := int64(len(plainSource))
				if encrypted {
					wantSourceBytes = tdcrypto.CiphertextSize(int64(len(plainSource)))
				}
				renditionEvents, uploadCipherEvents := 0, 0
				for _, event := range report.events {
					switch event.component {
					case "rendition-source":
						renditionEvents++
						if event.category != "rendition-source" || event.storage != "tdrive_cache" ||
							filepath.Clean(event.cacheDir) != filepath.Clean(selectedCache) || event.bytes != wantSourceBytes {
							t.Fatalf("rendition source staging event = %+v; want cache %q bytes %d",
								event, selectedCache, wantSourceBytes)
						}
					case "upload-ciphertext":
						uploadCipherEvents++
						if !encrypted || event.category != "upload-ciphertext" || event.storage != "tdrive_cache" ||
							filepath.Clean(event.cacheDir) != filepath.Clean(selectedCache) || event.bytes != wantSourceBytes {
							t.Fatalf("upload ciphertext staging event = %+v; encrypted=%t", event, encrypted)
						}
					default:
						t.Fatalf("unexpected write event during rendition preparation: %+v", event)
					}
				}
				wantUploadCipherEvents := 0
				if encrypted {
					wantUploadCipherEvents = 1
				}
				if renditionEvents != 1 || uploadCipherEvents != wantUploadCipherEvents {
					t.Fatalf("rendition/upload-ciphertext events = %d/%d, want 1/%d: %+v",
						renditionEvents, uploadCipherEvents, wantUploadCipherEvents, report.events)
				}
				if report.peakBytes["rendition-source"] != wantSourceBytes {
					t.Fatalf("peak rendition-source bytes = %d, want %d",
						report.peakBytes["rendition-source"], wantSourceBytes)
				}
				if encrypted && report.peakBytes["upload-ciphertext"] != wantSourceBytes {
					t.Fatalf("peak upload-ciphertext bytes = %d, want %d",
						report.peakBytes["upload-ciphertext"], wantSourceBytes)
				}
			})
		}
	}
}

const writePathMountDriveID int64 = 818182

type writePathMountResolver struct{}

func (writePathMountResolver) Resolve(ctx context.Context, path string) (mountadapter.Node, bool, error) {
	if err := ctx.Err(); err != nil {
		return mountadapter.Node{}, false, err
	}
	if path == "/" {
		return mountadapter.Node{
			ObjectID: projection.RootParent,
			Kind:     mountfs.KindDirectory,
		}, true, nil
	}
	return mountadapter.Node{}, false, nil
}

type writePathMountSnapshotCache struct{}

func (writePathMountSnapshotCache) InvalidateDirectories(...string) {}
func (writePathMountSnapshotCache) InvalidateSubtree(string)         {}

type writePathMountDirectorySource struct{}

func (writePathMountDirectorySource) ListDirectory(
	ctx context.Context,
	_ int64,
	_ string,
) ([]mountfs.SourceEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, nil
}

type writePathMountContentOpener struct{}

func (writePathMountContentOpener) OpenContent(
	context.Context,
	int64,
	mountfs.SourceEntry,
) (mountfs.RandomAccessContent, error) {
	return nil, errors.New("unexpected read of empty mount filesystem")
}

type writePathMountRemote struct {
	onUpload          func(mountwrite.HiddenUpload, io.ReadSeeker) error
	sample            func()
	recoverHiddenFunc func(context.Context, mountwrite.HiddenUpload, io.ReadSeeker) (mountwrite.RemoteBody, error)
	discardHiddenFunc func(context.Context, string, *mountwrite.RemoteBody) error

	mu           sync.Mutex
	uploadedSize int64
	uploadedHash [sha256.Size]byte
	recoverCalls int
	discardCalls int
	commitCalls  int
}

func (remote *writePathMountRemote) UploadHidden(
	ctx context.Context,
	request mountwrite.HiddenUpload,
	source io.ReadSeeker,
) (mountwrite.RemoteBody, error) {
	if err := ctx.Err(); err != nil {
		return mountwrite.RemoteBody{}, err
	}
	if remote.onUpload != nil {
		if err := remote.onUpload(request, source); err != nil {
			return mountwrite.RemoteBody{}, err
		}
	}
	if remote.sample != nil {
		remote.sample()
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return mountwrite.RemoteBody{}, err
	}
	hasher := sha256.New()
	size, err := io.Copy(hasher, source)
	if err != nil {
		return mountwrite.RemoteBody{}, err
	}
	var digest [sha256.Size]byte
	copy(digest[:], hasher.Sum(nil))
	if size != request.StoredSize || digest != request.StoredSHA256 {
		return mountwrite.RemoteBody{}, fmt.Errorf(
			"remote received %d bytes with digest %x; want %d bytes with digest %x",
			size, digest, request.StoredSize, request.StoredSHA256,
		)
	}
	remote.mu.Lock()
	remote.uploadedSize = size
	remote.uploadedHash = digest
	remote.mu.Unlock()
	return mountwrite.RemoteBody{
		ContentRef:        "write-path-hidden-content",
		PlaintextSize:     request.PlaintextSize,
		StoredSize:        request.StoredSize,
		Encrypted:         request.Encrypted,
		EncryptionVersion: request.EncryptionVersion,
		SHA256:            request.SHA256,
		StoredSHA256:      request.StoredSHA256,
	}, nil
}

func (remote *writePathMountRemote) RecoverHidden(
	ctx context.Context,
	request mountwrite.HiddenUpload,
	source io.ReadSeeker,
) (mountwrite.RemoteBody, error) {
	remote.mu.Lock()
	remote.recoverCalls++
	recoverFn := remote.recoverHiddenFunc
	remote.mu.Unlock()
	if recoverFn == nil {
		return mountwrite.RemoteBody{}, errors.New("unexpected hidden-upload recovery")
	}
	return recoverFn(ctx, request, source)
}

func (remote *writePathMountRemote) Commit(_ context.Context, request mountwrite.CommitRequest) (mountwrite.MutationResult, error) {
	remote.mu.Lock()
	remote.commitCalls++
	remote.mu.Unlock()
	if request.Body == nil {
		return mountwrite.MutationResult{}, errors.New("mount PUT commit has no staged body")
	}
	return mountwrite.MutationResult{
		OperationID: request.OperationID,
		ObjectID:    "file:write-path-webdav",
		Revision:    1,
		Created:     true,
		Size:        request.Body.StoredSize,
		SHA256:      request.Body.SHA256,
	}, nil
}

func (*writePathMountRemote) Reconcile(context.Context, string) (mountwrite.MutationResult, bool, error) {
	return mountwrite.MutationResult{}, false, nil
}

func (remote *writePathMountRemote) DiscardHidden(
	ctx context.Context,
	operationID string,
	body *mountwrite.RemoteBody,
) error {
	remote.mu.Lock()
	remote.discardCalls++
	discardFn := remote.discardHiddenFunc
	remote.mu.Unlock()
	if discardFn == nil {
		return nil
	}
	return discardFn(ctx, operationID, body)
}

func (remote *writePathMountRemote) snapshot() (int64, [sha256.Size]byte) {
	remote.mu.Lock()
	defer remote.mu.Unlock()
	return remote.uploadedSize, remote.uploadedHash
}

func (remote *writePathMountRemote) lifecycleCounts() (recover, discard, commit int) {
	remote.mu.Lock()
	defer remote.mu.Unlock()
	return remote.recoverCalls, remote.discardCalls, remote.commitCalls
}

func TestWritePathHarnessWebDAVPutAndMountStagingUseSelectedCache(t *testing.T) {
	const payloadBytes = int64(64 << 20)
	payload := bytes.Repeat([]byte{0x57}, int(payloadBytes))
	wantHash := sha256.Sum256(payload)

	for _, cacheCase := range []struct {
		name   string
		custom bool
	}{
		{name: "default cache"},
		{name: "custom cache", custom: true},
	} {
		t.Run(cacheCase.name, func(t *testing.T) {
			selectedCache := ""
			stagingRoot := ""
			remote := &writePathMountRemote{}
			const failedPayloadBytes = int64(2 << 20)
			failedPayload := bytes.Repeat([]byte{0x39}, int(failedPayloadBytes))
			failedHash := sha256.Sum256(failedPayload)
			failNextUpload := false
			remote.onUpload = func(request mountwrite.HiddenUpload, source io.ReadSeeker) error {
				expectedSize, expectedHash := payloadBytes, wantHash
				if failNextUpload {
					expectedSize, expectedHash = failedPayloadBytes, failedHash
				}
				if request.PlaintextSize != expectedSize || request.StoredSize != expectedSize ||
					request.EncryptionVersion != mountwrite.EncryptionNone {
					return fmt.Errorf("mountwrite upload plan = %+v; want %d-byte plaintext stage", request, expectedSize)
				}
				named, ok := source.(interface{ Name() string })
				if !ok {
					return fmt.Errorf("mount staging source %T does not expose its file name", source)
				}
				stagedPath := named.Name()
				if !writePathWithin(stagingRoot, stagedPath) {
					return fmt.Errorf("mount staging file %q escaped selected staging root %q", stagedPath, stagingRoot)
				}
				stagedInfo, err := os.Stat(stagedPath)
				if err != nil || stagedInfo.Size() != expectedSize {
					return fmt.Errorf("mount staging file info = %+v, err=%v; want %d bytes", stagedInfo, err, expectedSize)
				}

				entries, err := os.ReadDir(selectedCache)
				if err != nil {
					return fmt.Errorf("read selected cache while mount upload is active: %w", err)
				}
				bufferFiles := 0
				for _, entry := range entries {
					if !strings.HasPrefix(entry.Name(), "tdrive-mountdav-put-") {
						continue
					}
					bufferFiles++
					bufferPath := filepath.Join(selectedCache, entry.Name())
					bufferInfo, statErr := os.Stat(bufferPath)
					if statErr != nil || bufferInfo.Size() != expectedSize {
						return fmt.Errorf("WebDAV PUT buffer info = %+v, err=%v; want %d bytes", bufferInfo, statErr, expectedSize)
					}
					if !writePathWithin(selectedCache, bufferPath) {
						return fmt.Errorf("WebDAV PUT buffer %q escaped selected cache %q", bufferPath, selectedCache)
					}
				}
				if bufferFiles != 1 {
					return fmt.Errorf("active WebDAV PUT buffers = %d, want exactly one", bufferFiles)
				}
				if request.StoredSHA256 != expectedHash {
					return fmt.Errorf("mount staging digest = %x, want %x", request.StoredSHA256, expectedHash)
				}
				if failNextUpload {
					// Sample both live files before returning the injected remote
					// failure; the coordinator must recover/discard its receipt.
					if remote.sample != nil {
						remote.sample()
					}
					return errors.New("injected hidden upload failure after staging")
				}
				return nil
			}
			remote.recoverHiddenFunc = func(_ context.Context, request mountwrite.HiddenUpload, source io.ReadSeeker) (mountwrite.RemoteBody, error) {
				if _, err := source.Seek(0, io.SeekStart); err != nil {
					return mountwrite.RemoteBody{}, err
				}
				hasher := sha256.New()
				size, err := io.Copy(hasher, source)
				if err != nil {
					return mountwrite.RemoteBody{}, err
				}
				var digest [sha256.Size]byte
				copy(digest[:], hasher.Sum(nil))
				if size != request.StoredSize || digest != request.StoredSHA256 ||
					size != failedPayloadBytes || digest != failedHash {
					return mountwrite.RemoteBody{}, fmt.Errorf("recovered hidden upload bytes/hash = %d/%x; want %d/%x",
						size, digest, failedPayloadBytes, failedHash)
				}
				return mountwrite.RemoteBody{
					UploadUUID:         "write-path-recovered-hidden-upload",
					PartCount:          1,
					MessageIDs:         []int64{991122},
					PlaintextSize:      request.PlaintextSize,
					StoredSize:         request.StoredSize,
					Encrypted:          request.Encrypted,
					EncryptionVersion:  request.EncryptionVersion,
					SHA256:             request.SHA256,
					StoredSHA256:       request.StoredSHA256,
				}, nil
			}
			remote.discardHiddenFunc = func(_ context.Context, operationID string, body *mountwrite.RemoteBody) error {
				if operationID == "" || body == nil || body.UploadUUID != "write-path-recovered-hidden-upload" ||
					len(body.MessageIDs) != 1 || body.MessageIDs[0] != 991122 {
					return fmt.Errorf("discard hidden receipt = operation %q body %+v", operationID, body)
				}
				return nil
			}

			report, err := runWritePathScenario(t, cacheCase.custom, func(h *writePathHarness) error {
				selectedCache = h.selectedCache
				remote.sample = h.samplePeakBytes
				stagingRoot = filepath.Join(selectedCache, "mount-staging", fmt.Sprint(writePathMountDriveID))
				if err := os.MkdirAll(selectedCache, 0o700); err != nil {
					return fmt.Errorf("create selected cache root: %w", err)
				}
				parentRoot, err := os.OpenRoot(selectedCache)
				if err != nil {
					return fmt.Errorf("open selected cache root: %w", err)
				}

				db, err := sql.Open("sqlite", ":memory:")
				if err != nil {
					_ = parentRoot.Close()
					return fmt.Errorf("open mount journal database: %w", err)
				}
				db.SetMaxOpenConns(1)
				defer db.Close()

				session, err := mountadapter.New(context.Background(), mountadapter.Config{
					DriveID: writePathMountDriveID,
					Policy: mountadapter.DrivePolicy{
						Kind:   projection.KindPersonal,
						Online: true,
					},
					DB:                  db,
					StagingRoot:         stagingRoot,
					StagingParentRoot:   parentRoot,
					StagingRootRelative: filepath.Join("mount-staging", fmt.Sprint(writePathMountDriveID)),
					Resolver:            writePathMountResolver{},
					Remote:              remote,
					Cache:               writePathMountSnapshotCache{},
					MaxObjectBytes:      payloadBytes + 1,
					MaxAggregateBytes:   payloadBytes + 1,
					MaxConcurrentStaging: 1,
					MaxActiveOperations:  1,
					MaxQueuedOperations:  1,
				})
				_ = parentRoot.Close()
				if err != nil {
					return fmt.Errorf("create mountadapter session: %w", err)
				}

				readFS, err := mountfs.New(
					writePathMountDriveID,
					writePathMountDirectorySource{},
					writePathMountContentOpener{},
				)
				if err != nil {
					_ = session.Close(context.Background())
					return fmt.Errorf("create mount read filesystem: %w", err)
				}
				server := mountdav.NewServer()
				status, err := server.Start(context.Background(), mountdav.StartConfig{
					FS:        readFS,
					DriveID:   writePathMountDriveID,
					DriveTitle: "Write Path T5",
					Writable:  true,
					Writer:    session,
				})
				if err != nil {
					_ = session.Close(context.Background())
					return fmt.Errorf("start writable WebDAV server: %w", err)
				}
				defer func() {
					_ = server.Stop(context.Background())
					_ = session.Close(context.Background())
				}()

				ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
				defer cancel()
				request, err := http.NewRequestWithContext(
					ctx,
					http.MethodPut,
					strings.TrimRight(status.URL, "/")+"/mount-copy-in-64m.bin",
					bytes.NewReader(payload),
				)
				if err != nil {
					return fmt.Errorf("create chunked WebDAV PUT request: %w", err)
				}
				request.ContentLength = -1
				response, err := (&http.Client{Timeout: 90 * time.Second}).Do(request)
				if err != nil {
					return fmt.Errorf("send 64 MiB chunked WebDAV PUT: %w", err)
				}
				if response.StatusCode != http.StatusCreated {
					body, _ := io.ReadAll(response.Body)
					_ = response.Body.Close()
					return fmt.Errorf("WebDAV PUT status = %d, want 201; body=%s", response.StatusCode, body)
				}
				_ = response.Body.Close()
				h.samplePeakBytes()

				// Fail a second PUT after its selected-cache buffer and pinned
				// mount staging file are complete. A recovered receipt must be
				// discarded before the staging file can be safely removed.
				failNextUpload = true
				failedRequest, err := http.NewRequestWithContext(
					ctx,
					http.MethodPut,
					strings.TrimRight(status.URL, "/")+"/mount-copy-in-failed-2m.bin",
					bytes.NewReader(failedPayload),
				)
				if err != nil {
					return fmt.Errorf("create failing chunked WebDAV PUT request: %w", err)
				}
				failedRequest.ContentLength = -1
				failedResponse, err := (&http.Client{Timeout: 90 * time.Second}).Do(failedRequest)
				if err != nil {
					return fmt.Errorf("send failing 2 MiB chunked WebDAV PUT: %w", err)
				}
				failedBody, _ := io.ReadAll(failedResponse.Body)
				_ = failedResponse.Body.Close()
				if failedResponse.StatusCode != http.StatusServiceUnavailable {
					return fmt.Errorf("failed WebDAV PUT status = %d; want 503 for ErrWriteUnavailable; body=%s",
						failedResponse.StatusCode, failedBody)
				}

				stagedEntries, err := os.ReadDir(stagingRoot)
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					return fmt.Errorf("read mount staging root after failed PUT: %w", err)
				}
				if len(stagedEntries) != 0 {
					return fmt.Errorf("mount staging files remained after receipt recovery/discard: %v", stagedEntries)
				}
				cacheEntries, err := os.ReadDir(selectedCache)
				if err != nil {
					return fmt.Errorf("read selected cache after failed PUT: %w", err)
				}
				for _, entry := range cacheEntries {
					if strings.HasPrefix(entry.Name(), "tdrive-mountdav-put-") {
						return fmt.Errorf("WebDAV PUT buffer %q remains after failed request", entry.Name())
					}
				}
				h.samplePeakBytes()
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if size, digest := remote.snapshot(); size != payloadBytes || digest != wantHash {
				t.Fatalf("mount remote received %d bytes with digest %x; want %d bytes with digest %x",
					size, digest, payloadBytes, wantHash)
			}
			if len(report.unknown) != 0 {
				t.Fatalf("unclassified mount PUT write paths: %v", report.unknown)
			}
			if len(report.deltas) != 0 {
				t.Fatalf("64 MiB WebDAV PUT left temporary/cache files: %+v", report.deltas)
			}
			if len(report.removed) != 0 {
				t.Fatalf("64 MiB WebDAV PUT removed pre-existing files: %+v", report.removed)
			}
			if report.peakBytes["webdav-put-buffer"] != payloadBytes {
				t.Fatalf("peak WebDAV PUT buffer bytes = %d, want %d", report.peakBytes["webdav-put-buffer"], payloadBytes)
			}
			if report.peakBytes["mount-staging"] < payloadBytes {
				t.Fatalf("peak mount staging bytes = %d, want at least %d", report.peakBytes["mount-staging"], payloadBytes)
			}
			recoverCalls, discardCalls, commitCalls := remote.lifecycleCounts()
			if recoverCalls != 1 || discardCalls != 1 || commitCalls != 1 {
				t.Fatalf("remote lifecycle recovery/discard/commit = %d/%d/%d; want 1/1/1", recoverCalls, discardCalls, commitCalls)
			}
			if len(report.events) != 2 {
				t.Fatalf("write events = %+v; want successful 64 MiB + failed 2 MiB WebDAV PUT buffer events", report.events)
			}
			wantEventBytes := map[int64]int{payloadBytes: 1, 2 << 20: 1}
			for _, event := range report.events {
				if event.component != "webdav-put-buffer" || event.category != "webdav-put-buffer" ||
					event.storage != "tdrive_cache" || filepath.Clean(event.cacheDir) != filepath.Clean(selectedCache) {
					t.Fatalf("WebDAV PUT buffer event = %+v; want selected cache %q", event, selectedCache)
				}
				if wantEventBytes[event.bytes] != 1 {
					t.Fatalf("unexpected or duplicate WebDAV PUT buffer byte count %d: %+v", event.bytes, report.events)
				}
				wantEventBytes[event.bytes]--
			}
			if wantEventBytes[payloadBytes] != 0 || wantEventBytes[2<<20] != 0 {
				t.Fatalf("WebDAV PUT buffer event byte counts = %+v; want %d and %d", wantEventBytes, payloadBytes, 2<<20)
			}
		})
	}
}

func TestWritePathHarnessMeasuresArchiveImportDefaultAndCustom(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "write-path-archive.zip")
	entries := []struct {
		name string
		body []byte
	}{
		{name: "source/readme.txt", body: []byte("archive-a")},
		{name: "source/nested/data.bin", body: []byte{0, 1, 2, 3, 4}},
	}
	archiveFile, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create archive fixture: %v", err)
	}
	archiveWriter := zip.NewWriter(archiveFile)
	for _, entry := range entries {
		writer, err := archiveWriter.Create(entry.name)
		if err != nil {
			_ = archiveWriter.Close()
			_ = archiveFile.Close()
			t.Fatalf("create archive entry %q: %v", entry.name, err)
		}
		if _, err := writer.Write(entry.body); err != nil {
			_ = archiveWriter.Close()
			_ = archiveFile.Close()
			t.Fatalf("write archive entry %q: %v", entry.name, err)
		}
	}
	if err := archiveWriter.Close(); err != nil {
		_ = archiveFile.Close()
		t.Fatalf("close archive writer: %v", err)
	}
	if err := archiveFile.Close(); err != nil {
		t.Fatalf("close archive fixture: %v", err)
	}

	wantSizes := []int64{int64(len(entries[0].body)), int64(len(entries[1].body))}
	var wantTotal int64
	for _, size := range wantSizes {
		wantTotal += size
	}

	for _, encrypted := range []bool{false, true} {
		kind := "plain"
		if encrypted {
			kind = "encrypted"
		}
		for _, cacheCase := range []struct {
			name   string
			custom bool
		}{
			{name: "default cache"},
			{name: "custom cache", custom: true},
		} {
			t.Run(cacheCase.name+"/"+kind, func(t *testing.T) {
			selectedCache := ""
			report, err := runWritePathScenario(t, cacheCase.custom, func(h *writePathHarness) error {
				selectedCache = h.selectedCache
				service := newWritePathUploadService(t)
				service.MaxConcurrentUploads = 1
				if encrypted {
					service.MasterKeyForUpload = func(_ int64, wantEncrypted bool) ([]byte, error) {
						if !wantEncrypted {
							return nil, nil
						}
						return bytes.Repeat([]byte{0x6b}, 32), nil
					}
					service.WriteCiphertextTemp = func(plain io.Reader, plaintextSize int64, masterKey []byte) (*os.File, error) {
						tmp, err := datadir.CreateCacheTemp("tdrive-upload-*")
						if err != nil {
							return nil, err
						}
						keyCopy := bytes.Clone(masterKey)
						defer clear(keyCopy)
						writeErr := tdcrypto.EncryptStream(plain, tmp, keyCopy, plaintextSize)
						if writeErr == nil {
							_, writeErr = tmp.Seek(0, io.SeekStart)
						}
						datadir.LogTempFileWrite("upload-ciphertext", tmp, writeErr)
						if writeErr == nil {
							// The upload is serialized in this fixture, so this
							// snapshot deterministically captures the one live TDE1
							// ciphertext temp before the Telegram send completes.
							h.samplePeakBytes()
						}
						if writeErr != nil {
							return nil, errors.Join(writeErr, datadir.RemoveTempFile(tmp))
						}
						return tmp, nil
					}
				}
				var folderSequence int64
				service.CreateFolder = func(ctx context.Context, channelID int64, name, parentID string) (string, error) {
					if err := ctx.Err(); err != nil {
						return "", err
					}
					folderSequence++
					folderID := projection.FolderIDPrefix + fmt.Sprintf("write-path-%d", folderSequence)
					op := projection.Op{
						Type: projection.OpMkdir, Obj: folderID, Parent: parentID, Name: name,
					}
					tx, err := service.DB.BeginTx(ctx, nil)
					if err != nil {
						return "", err
					}
					if err := projection.ApplyOp(tx, channelID, 80000+folderSequence, op, 7); err != nil {
						_ = tx.Rollback()
						return "", err
					}
					if err := tx.Commit(); err != nil {
						return "", err
					}
					// RunImport has completed extraction before it creates the
					// imported folder. Sample here while all extracted files still
					// coexist, instead of relying on the ticker to catch a short
					// archive extraction window.
					h.samplePeakBytes()
					return folderID, nil
				}
				if err := service.RunImport(
					context.Background(),
					writePathUploadChannelID,
					[]string{archivePath},
					"",
					encrypted,
					true,
				); err != nil {
					return fmt.Errorf("RunImport archive: %w", err)
				}
				fake, ok := service.TG.(*tgclient.Fake)
				if !ok {
					return fmt.Errorf("write-path upload service uses unexpected Telegram client %T", service.TG)
				}
				sent := fake.SentFiles()
				if len(sent) != len(wantSizes) {
					return fmt.Errorf("archive sent files = %d, want %d: %+v", len(sent), len(wantSizes), sent)
				}
				expectedByName := make(map[string]int64, len(entries))
				for i, entry := range entries {
					storedSize := wantSizes[i]
					if encrypted {
						storedSize = tdcrypto.CiphertextSize(storedSize)
					}
					expectedByName[filepath.Base(entry.name)] = storedSize
				}
				for _, sentFile := range sent {
					expected, ok := expectedByName[sentFile.Name]
					if !ok {
						return fmt.Errorf("unexpected uploaded archive entry %q (size %d)", sentFile.Name, sentFile.Size)
					}
					if sentFile.Size != expected {
						return fmt.Errorf("uploaded archive entry %q size = %d, want %d", sentFile.Name, sentFile.Size, expected)
					}
					delete(expectedByName, sentFile.Name)
				}
				if len(expectedByName) != 0 {
					return fmt.Errorf("archive entries not uploaded: %v", expectedByName)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(report.unknown) != 0 {
				t.Fatalf("unclassified write paths: %v", report.unknown)
			}
			if len(report.deltas) != 0 {
				t.Fatalf("archive import left new or changed files: %+v", report.deltas)
			}
			if len(report.removed) != 0 {
				t.Fatalf("archive import removed pre-existing files: %+v", report.removed)
			}
			wantEventCount := len(wantSizes) + 1
			if encrypted {
				wantEventCount += len(wantSizes)
			}
			if len(report.events) != wantEventCount {
				ciphertextCount := 0
				if encrypted {
					ciphertextCount = len(wantSizes)
				}
				t.Fatalf("archive write events = %d, want workspace + %d extracted files + %d ciphertext temps: %+v",
					len(report.events), len(wantSizes), ciphertextCount, report.events)
			}
			workspace := report.events[0]
			if workspace.component != "archive-import-workspace" ||
				workspace.category != "archive-import workspace" ||
				workspace.storage != "tdrive_cache" ||
				filepath.Clean(workspace.cacheDir) != filepath.Clean(selectedCache) ||
				workspace.bytes != 0 {
				t.Fatalf("archive workspace event = %+v; want selected cache %q", workspace, selectedCache)
			}
			extractionSizes := make(map[int64]int, len(wantSizes))
			ciphertextSizes := make(map[int64]int, len(wantSizes))
			var largestCiphertext int64
			for _, size := range wantSizes {
				extractionSizes[size]++
				storedSize := tdcrypto.CiphertextSize(size)
				ciphertextSizes[storedSize]++
				if storedSize > largestCiphertext {
					largestCiphertext = storedSize
				}
			}
			extractionEvents, ciphertextEvents := 0, 0
			for _, event := range report.events[1:] {
				if event.storage != "tdrive_cache" || filepath.Clean(event.cacheDir) != filepath.Clean(selectedCache) {
					t.Fatalf("archive import write escaped selected cache %q: %+v", selectedCache, event)
				}
				switch event.component {
				case "archive-import-extraction":
					if event.category != "archive-import workspace" || extractionSizes[event.bytes] == 0 {
						t.Fatalf("archive extraction event = %+v; expected plaintext sizes %v", event, wantSizes)
					}
					extractionSizes[event.bytes]--
					extractionEvents++
				case "upload-ciphertext":
					if !encrypted || event.category != "upload-ciphertext" || ciphertextSizes[event.bytes] == 0 {
						t.Fatalf("archive ciphertext event = %+v; encrypted=%t expected TDE1 sizes %v", event, encrypted, ciphertextSizes)
					}
					ciphertextSizes[event.bytes]--
					ciphertextEvents++
				default:
					t.Fatalf("unexpected write event during archive import: %+v", event)
				}
			}
			remainingExtraction, remainingCiphertext := 0, 0
			for _, count := range extractionSizes {
				remainingExtraction += count
			}
			for _, count := range ciphertextSizes {
				remainingCiphertext += count
			}
			if extractionEvents != len(wantSizes) || remainingExtraction != 0 {
				t.Fatalf("archive extraction event count/remaining = %d/%d; want %d exact plaintext entries",
					extractionEvents, remainingExtraction, len(wantSizes))
			}
			wantCiphertextEvents := 0
			if encrypted {
				wantCiphertextEvents = len(wantSizes)
			}
			if ciphertextEvents != wantCiphertextEvents || (encrypted && remainingCiphertext != 0) {
				t.Fatalf("archive ciphertext event count/remaining = %d/%d; want %d exact TDE1 entries",
					ciphertextEvents, remainingCiphertext, wantCiphertextEvents)
			}
			if encrypted {
				if got := report.peakBytes["upload-ciphertext"]; got != largestCiphertext {
					t.Fatalf("peak archive upload-ciphertext bytes = %d, want largest one-file TDE1 temp %d", got, largestCiphertext)
				}
			}
			if got := report.peakBytes["archive-import workspace"]; got != wantTotal {
				t.Fatalf("peak extracted archive bytes = %d, want simultaneous %d-byte workspace", got, wantTotal)
			}
			cacheEntries, err := os.ReadDir(selectedCache)
			if err != nil {
				t.Fatalf("read selected cache after archive import: %v", err)
			}
			for _, entry := range cacheEntries {
				if strings.HasPrefix(entry.Name(), "tdrive-import-") {
					t.Fatalf("archive workspace %q remains after import", entry.Name())
				}
			}
		})
		}
	}
}

func TestWritePathHarnessCustomCacheFullStopsEncryptedUploadWithoutFallback(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "cache-full-encrypted-upload.txt")
	payload := []byte("ciphertext cannot be staged because the selected custom volume is full")
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatalf("create encrypted upload source: %v", err)
	}
	errNoSpace := errors.New("no space left on device")
	attempted := false
	var attemptedCache, selectedCache string

	report, err := runWritePathScenario(t, true, func(h *writePathHarness) error {
		selectedCache = h.selectedCache
		service := newWritePathUploadService(t)
		service.MasterKeyForUpload = func(_ int64, wantEncrypted bool) ([]byte, error) {
			if !wantEncrypted {
				return nil, nil
			}
			return bytes.Repeat([]byte{0x6d}, 32), nil
		}
		service.WriteCiphertextTemp = func(_ io.Reader, _ int64, _ []byte) (*os.File, error) {
			attempted = true
			cacheDir, err := datadir.CacheDir()
			if err != nil {
				return nil, fmt.Errorf("resolve selected cache before simulated full-disk write: %w", err)
			}
			attemptedCache = cacheDir
			if filepath.Clean(cacheDir) != filepath.Clean(h.selectedCache) {
				return nil, fmt.Errorf("ciphertext temp hook selected cache = %q, want %q", cacheDir, h.selectedCache)
			}
			return nil, fmt.Errorf("write encrypted ciphertext temp under %q: %w", cacheDir, errNoSpace)
		}

		_, uploadErr := service.Upload(
			context.Background(),
			writePathUploadChannelID,
			[]string{sourcePath},
			[]string{""},
			true,
		)
		if !errors.Is(uploadErr, errNoSpace) {
			return fmt.Errorf("encrypted upload error = %v, want injected ENOSPC", uploadErr)
		}
		fake, ok := service.TG.(*tgclient.Fake)
		if !ok {
			return fmt.Errorf("write-path upload service uses unexpected Telegram client %T", service.TG)
		}
		if sent := fake.SentFiles(); len(sent) != 0 {
			return fmt.Errorf("Telegram accepted %d files after ciphertext staging failed: %+v", len(sent), sent)
		}
		sourceAfter, err := os.ReadFile(sourcePath)
		if err != nil || !bytes.Equal(sourceAfter, payload) {
			return fmt.Errorf("ENOSPC handling changed source file: bytes=%d err=%v", len(sourceAfter), err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !attempted {
		t.Fatal("encrypted upload did not reach the ciphertext-temp write hook")
	}
	if filepath.Clean(attemptedCache) != filepath.Clean(selectedCache) {
		t.Fatalf("ciphertext temp attempted under %q, want selected custom cache %q", attemptedCache, selectedCache)
	}
	if len(report.unknown) != 0 {
		t.Fatalf("unclassified write paths: %v", report.unknown)
	}
	if len(report.deltas) != 0 {
		t.Fatalf("failed encrypted upload left temporary/cache files: %+v", report.deltas)
	}
	if len(report.removed) != 0 {
		t.Fatalf("failed encrypted upload removed pre-existing files: %+v", report.removed)
	}
	if len(report.events) != 0 {
		t.Fatalf("failed ciphertext write unexpectedly emitted completed write events: %+v", report.events)
	}
}

func TestWritePathHarnessCrashRestartCleansOnlyOwnedCacheTemps(t *testing.T) {
	foreignPayload := []byte("foreign cache data must survive startup cleanup")
	orphanSpecs := []struct {
		pattern   string
		component string
		payload   []byte
	}{
		{pattern: "tdrive-rendition-source-orphan-*", component: "rendition-source", payload: []byte("rendition-source-before-crash")},
		{pattern: "tdrive-upload-orphan-*", component: "upload-ciphertext", payload: []byte("upload-ciphertext-before-crash")},
		{pattern: ".tdrive-upload-part-orphan-*", component: "upload-part", payload: []byte("upload-part-before-crash")},
		{pattern: "tdrive-enc-orphan-*", component: "encryption-ciphertext", payload: []byte("encryption-ciphertext-before-crash")},
		{pattern: "tdrive-mountdav-put-orphan-*", component: "webdav-put-buffer", payload: []byte("webdav-put-buffer-before-crash")},
	}

	report, err := runWritePathScenario(t, true, func(h *writePathHarness) error {
		marker := "write-path-crash-restart-volume"
		if err := os.WriteFile(
			filepath.Join(h.customCacheBase, datadir.CacheVolumeMarkerName),
			[]byte(marker+"\n"),
			0o600,
		); err != nil {
			return fmt.Errorf("write selected cache volume marker: %w", err)
		}
		preference, err := json.Marshal(map[string]string{
			"base": h.customCacheBase, "marker": marker,
		})
		if err != nil {
			return fmt.Errorf("encode persisted cache preference: %w", err)
		}
		preferencePath := filepath.Join(h.dataDir, datadir.CacheLocationConfigName)
		if err := os.WriteFile(preferencePath, preference, 0o600); err != nil {
			return fmt.Errorf("persist selected cache preference: %w", err)
		}
		datadir.SetCustomCache(h.customCacheBase, marker)
		selectedBeforeCrash, err := datadir.CacheDir()
		if err != nil {
			return fmt.Errorf("resolve selected cache before simulated crash: %w", err)
		}
		if filepath.Clean(selectedBeforeCrash) != filepath.Clean(h.selectedCache) {
			return fmt.Errorf("selected cache before crash = %q, want %q", selectedBeforeCrash, h.selectedCache)
		}

		orphanPaths := make([]string, 0, len(orphanSpecs))
		for _, spec := range orphanSpecs {
			file, err := datadir.CreateCacheTemp(spec.pattern)
			if err != nil {
				return fmt.Errorf("create interrupted %s temp: %w", spec.component, err)
			}
			if _, err := file.Write(spec.payload); err != nil {
				_ = file.Close()
				return fmt.Errorf("write interrupted %s temp: %w", spec.component, err)
			}
			datadir.LogTempFileWrite(spec.component, file, nil)
			orphanPaths = append(orphanPaths, file.Name())
			if err := file.Close(); err != nil {
				return fmt.Errorf("close interrupted %s temp: %w", spec.component, err)
			}
			h.samplePeakBytes()
		}
		foreignPath := filepath.Join(h.selectedCache, "foreign.keep")
		if err := os.WriteFile(foreignPath, foreignPayload, 0o600); err != nil {
			return fmt.Errorf("create unrelated cache file: %w", err)
		}
		// A directory whose name shares an owned temp prefix is not an
		// interrupted temp file and must never be recursively deleted.
		foreignOwnedLookingDir := filepath.Join(h.selectedCache, "tdrive-upload-foreign-directory")
		if err := os.MkdirAll(foreignOwnedLookingDir, 0o700); err != nil {
			return fmt.Errorf("create foreign directory with owned-looking name: %w", err)
		}
		foreignNestedPath := filepath.Join(foreignOwnedLookingDir, "nested.keep")
		if err := os.WriteFile(foreignNestedPath, foreignPayload, 0o600); err != nil {
			return fmt.Errorf("create nested foreign directory file: %w", err)
		}
		h.samplePeakBytes()

		// Preserve a cleanup record that uses the original caller spelling.
		// Startup must recognize it as the same directory after the persisted
		// preference canonicalizes the base path.
		if err := datadir.ScheduleCacheCleanup(datadir.CacheCleanupTarget{
			Base: h.customCacheBase, Directory: filepath.Base(h.selectedCache),
			Marker: marker, MarkerRequired: true,
		}); err != nil {
			return fmt.Errorf("schedule selected cache as previous before simulated restart: %w", err)
		}
		cleanupJournalPath := filepath.Join(h.dataDir, "pending-cache-cleanup.json")
		if _, err := os.Stat(cleanupJournalPath); err != nil {
			return fmt.Errorf("inspect pending cache cleanup journal before restart: %w", err)
		}

		// Reset the process-local selection, then recover it from the same
		// persisted base/marker a new process reads during startup.
		datadir.SetCache("")
		if err := datadir.LoadCustomCacheLocation(); err != nil {
			return fmt.Errorf("reload cache preference after simulated crash: %w", err)
		}
		selectedAfterRestart, err := datadir.CacheDir()
		if err != nil || filepath.Clean(selectedAfterRestart) != filepath.Clean(h.selectedCache) {
			return fmt.Errorf("selected cache after restart = %q, err=%v; want stable spelling %q",
				selectedAfterRestart, err, h.selectedCache)
		}
		if _, err := os.Lstat(cleanupJournalPath); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("cleanup journal still retains a record for the active cache alias: %v", err)
		}

		// core.New runs this same orphan cleanup before constructing the engine.
		if err := datadir.CleanupCacheTemps(); err != nil {
			return fmt.Errorf("clean interrupted cache temps after restart: %w", err)
		}
		for _, orphanPath := range orphanPaths {
			if _, err := os.Lstat(orphanPath); !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("TDrive-owned orphan %q remains after restart cleanup: %v", orphanPath, err)
			}
		}
		if got, err := os.ReadFile(foreignPath); err != nil || !bytes.Equal(got, foreignPayload) {
			return fmt.Errorf("foreign cache file changed during cleanup: bytes=%d err=%v", len(got), err)
		}
		if got, err := os.ReadFile(foreignNestedPath); err != nil || !bytes.Equal(got, foreignPayload) {
			return fmt.Errorf("nested foreign file inside owned-looking directory changed: bytes=%d err=%v", len(got), err)
		}
		remaining, err := os.ReadDir(h.selectedCache)
		if err != nil {
			return fmt.Errorf("read selected cache after restart cleanup: %w", err)
		}
		remainingNames := make(map[string]bool, len(remaining))
		for _, entry := range remaining {
			remainingNames[entry.Name()] = true
		}
		if len(remainingNames) != 2 || !remainingNames[filepath.Base(foreignPath)] || !remainingNames[filepath.Base(foreignOwnedLookingDir)] {
			return fmt.Errorf("selected cache entries after cleanup = %v, want foreign.keep and owned-looking foreign directory", remaining)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.unknown) != 0 {
		t.Fatalf("unclassified writes during crash/restart scenario: %v", report.unknown)
	}
	if len(report.removed) != 0 {
		t.Fatalf("restart cleanup removed files that existed before the scenario: %+v", report.removed)
	}
	if len(report.events) != len(orphanSpecs) {
		t.Fatalf("orphan write events = %d, want %d: %+v", len(report.events), len(orphanSpecs), report.events)
	}
	expectedCategories := map[string]int64{
		"rendition-source":       int64(len(orphanSpecs[0].payload)),
		"upload-ciphertext":      int64(len(orphanSpecs[1].payload)),
		"upload-part":            int64(len(orphanSpecs[2].payload)),
		"encryption-ciphertext":  int64(len(orphanSpecs[3].payload)),
		"webdav-put-buffer":      int64(len(orphanSpecs[4].payload)),
	}
	for _, event := range report.events {
		wantBytes, ok := expectedCategories[event.category]
		if !ok || event.storage != "tdrive_cache" || event.bytes != wantBytes {
			t.Fatalf("orphan cache event = %+v, expected one classified event with %d bytes", event, wantBytes)
		}
		delete(expectedCategories, event.category)
	}
	if len(expectedCategories) != 0 {
		t.Fatalf("missing orphan cache byte events: %v", expectedCategories)
	}
	if len(report.deltas) != 4 {
		t.Fatalf("expected only marker, preference, two preserved foreign files to remain; deltas=%+v", report.deltas)
	}
	remainingCategories := map[string]int{}
	for _, delta := range report.deltas {
		remainingCategories[delta.category]++
	}
	if remainingCategories["marker"] != 1 || remainingCategories["preference"] != 1 || remainingCategories["other"] != 2 {
		t.Fatalf("remaining write categories = %v, want marker/preference/two foreign files only", remainingCategories)
	}
}


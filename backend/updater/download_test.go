package updater

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)
func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}


func TestStageVerifiedPayloadLogsInstallTargetSeparatelyFromCache(t *testing.T) {
	cacheDir := t.TempDir()
	installDir := t.TempDir()
	payload := []byte("verified updater payload")
	name := "TDrive-v1.2.3-windows-amd64.zip"
	if err := os.WriteFile(filepath.Join(cacheDir, name), payload, 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("TDRIVE_CACHE_TRACE", "1")
	previous := slog.Default()
	var output bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&output, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	stagedPath, stagedInfo, err := stageVerifiedPayloadFromCache(
		cacheDir, name, installDir, int64(len(payload)), sha256Hex(payload), nil,
	)
	if err != nil {
		t.Fatalf("stage verified payload: %v", err)
	}
	defer os.Remove(stagedPath)
	if stagedInfo == nil || stagedInfo.Size() != int64(len(payload)) {
		t.Fatalf("staged info = %v, want %d bytes", stagedInfo, len(payload))
	}

	got := output.String()
	for _, want := range []string{
		"component=updater-install-stage",
		"storage=install_target",
		"bytes=" + strconv.Itoa(len(payload)),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("updater handoff trace missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, stagedPath) || strings.Contains(got, string(payload)) {
		t.Fatalf("updater handoff trace leaked a path or payload: %s", got)
	}
}


func TestDownloadFileVerifiesAndRenames(t *testing.T) {
	payload := make([]byte, 3*downloadBufferSize+17)
	for i := range payload {
		payload[i] = byte(i)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	dest := filepath.Join(t.TempDir(), "TDrive-v1.7.0-macos-arm64.zip")
	var last, calls int64
	err := downloadFile(context.Background(), server.Client(), "ua", server.URL, dest, int64(len(payload)), sha256Hex(payload), func(done, total int64) {
		calls++
		if done < last {
			t.Errorf("progress went backwards: %d after %d", done, last)
		}
		if total != int64(len(payload)) {
			t.Errorf("total = %d, want %d", total, len(payload))
		}
		last = done
	})
	if err != nil {
		t.Fatalf("downloadFile: %v", err)
	}
	if calls == 0 || last != int64(len(payload)) {
		t.Fatalf("progress calls=%d last=%d", calls, last)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read dest: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("payload mismatch")
	}
	if _, err := os.Stat(dest + partSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf(".part file left behind: %v", err)
	}
	if err := verifyFile(dest, int64(len(payload)), sha256Hex(payload)); err != nil {
		t.Fatalf("verifyFile: %v", err)
	}
	if err := verifyFile(dest, int64(len(payload)), sha256Hex([]byte("other"))); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("verifyFile with wrong digest = %v", err)
	}
}

func TestOpenDownloadPartRejectsSymlink(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("creating symlinks may require elevated privileges on Windows")
	}
	part := filepath.Join(t.TempDir(), "update.zip.part")
	outside := filepath.Join(t.TempDir(), "outside")
	original := []byte("do not truncate the symlink target")
	if err := os.WriteFile(outside, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, part); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if file, err := openDownloadPart(part, nil); err == nil {
		_ = file.Close()
		t.Fatal("openDownloadPart followed an existing symlink")
	}
	if got, err := os.ReadFile(outside); err != nil || string(got) != string(original) {
		t.Fatalf("symlink target changed: contents=%q err=%v", got, err)
	}
}

func TestOpenDownloadPartReplacesStaleRegularPartial(t *testing.T) {
	part := filepath.Join(t.TempDir(), "update.zip.part")
	if err := os.WriteFile(part, []byte("stale partial"), 0o600); err != nil {
		t.Fatal(err)
	}

	file, err := openDownloadPart(part, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("fresh")); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(part); err != nil || string(got) != "fresh" {
		t.Fatalf("partial file = %q, err=%v; want fresh contents", got, err)
	}
}

func TestDownloadFileStopsWritingWhenCacheVolumeDisappears(t *testing.T) {
	payload := []byte("first-second-chunk")
	allowSecondChunk := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload[:5])
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		select {
		case <-allowSecondChunk:
			_, _ = w.Write(payload[5:])
		case <-r.Context().Done():
		}
	}))
	defer server.Close()

	mounted := true
	validate := func() error {
		if !mounted {
			return errors.New("selected cache volume disappeared")
		}
		return nil
	}
	dest := filepath.Join(t.TempDir(), "update.zip")
	err := downloadFileWithLimitsAndValidator(
		context.Background(),
		server.Client(),
		"",
		server.URL,
		dest,
		int64(len(payload)),
		sha256Hex(payload),
		func(done, _ int64) {
			if done > 0 {
				mounted = false
				close(allowSecondChunk)
			}
		},
		downloadLimits{responseHeaderTimeout: time.Second, maxBytes: int64(len(payload))},
		validate,
	)
	if err == nil {
		t.Fatal("download continued after the selected cache volume disappeared")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("unverified payload was published after unmount: %v", err)
	}
	partial, err := os.ReadFile(dest + partSuffix)
	if err != nil {
		t.Fatalf("partial payload should be left untouched while the volume is unavailable: %v", err)
	}
	if string(partial) != string(payload[:5]) {
		t.Fatalf("partial payload = %q, want only the chunk written before unmount", partial)
	}
}

func TestOpenDownloadPartPinsParentAgainstPathReplacement(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("renaming an opened update directory is not supported on Windows")
	}
	parent := filepath.Join(t.TempDir(), "updates")
	if err := os.Mkdir(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	part := filepath.Join(parent, "update.zip.part")
	openedParent := parent + "-opened"
	calls := 0
	validate := func() error {
		calls++
		if calls == 4 {
			if err := os.Rename(parent, openedParent); err != nil {
				return err
			}
			if err := os.Mkdir(parent, 0o700); err != nil {
				return err
			}
			if err := os.WriteFile(part, []byte("underlying replacement"), 0o600); err != nil {
				return err
			}
		}
		return nil
	}

	file, root, name, err := openDownloadPartRooted(part, validate)
	if err != nil {
		t.Fatalf("open rooted download part: %v", err)
	}
	defer root.Close()
	if _, err := file.WriteString("selected-volume payload"); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	underlying, err := os.ReadFile(part)
	if err != nil || string(underlying) != "underlying replacement" {
		t.Fatalf("underlying replacement changed: contents=%q err=%v", underlying, err)
	}
	selected, err := os.ReadFile(filepath.Join(openedParent, name))
	if err != nil || string(selected) != "selected-volume payload" {
		t.Fatalf("selected-volume file = %q err=%v", selected, err)
	}
}
func TestDownloadFileLeavesReplacementWhenVolumeDisappearsAfterOpen(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("renaming an opened update directory is not supported on Windows")
	}
	payload := []byte("first-second-chunk")
	allowSecondChunk := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload[:5])
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		select {
		case <-allowSecondChunk:
			_, _ = w.Write(payload[5:])
		case <-r.Context().Done():
		}
	}))
	defer server.Close()

	parent := filepath.Join(t.TempDir(), "updates")
	if err := os.Mkdir(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	openedParent := parent + "-opened"
	dest := filepath.Join(parent, "update.zip")
	mounted := true
	validate := func() error {
		if !mounted {
			return errors.New("selected cache volume disappeared")
		}
		return nil
	}
	var replacementErr error
	errDone := make(chan error, 1)
	go func() {
		errDone <- downloadFileWithLimitsAndValidator(
			context.Background(), server.Client(), "", server.URL, dest, int64(len(payload)), sha256Hex(payload),
			func(done, _ int64) {
				if done == 0 || !mounted {
					return
				}
				if err := os.Rename(parent, openedParent); err != nil {
					replacementErr = err
					mounted = false
					close(allowSecondChunk)
					return
				}
				if err := os.Mkdir(parent, 0o700); err != nil {
					replacementErr = err
					mounted = false
					close(allowSecondChunk)
					return
				}
				if err := os.WriteFile(dest+partSuffix, []byte("underlying replacement"), 0o600); err != nil {
					replacementErr = err
					mounted = false
					close(allowSecondChunk)
					return
				}
				mounted = false
				close(allowSecondChunk)
			},
			downloadLimits{responseHeaderTimeout: time.Second, maxBytes: int64(len(payload))}, validate,
		)
	}()
	if err := <-errDone; err == nil {
		t.Fatal("download continued after the selected cache volume disappeared")
	}
	if replacementErr != nil {
		t.Fatalf("replace cache directory: %v", replacementErr)
	}
	underlying, err := os.ReadFile(dest + partSuffix)
	if err != nil || string(underlying) != "underlying replacement" {
		t.Fatalf("underlying replacement changed: contents=%q err=%v", underlying, err)
	}
	partial, err := os.ReadFile(filepath.Join(openedParent, filepath.Base(dest)+partSuffix))
	if err != nil || string(partial) != string(payload[:5]) {
		t.Fatalf("opened-volume partial = %q err=%v; want first chunk only", partial, err)
	}
}
func TestVerifyFileWithValidatorReadsOpenedRootAfterPathReplacement(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("renaming an opened updater cache directory is not supported on Windows")
	}
	dir := filepath.Join(t.TempDir(), "updates")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	payload := []byte("selected release payload")
	name := "TDrive-v1.8.0-linux-amd64.AppImage"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	openedDir := dir + "-opened"
	calls := 0
	validate := func() error {
		calls++
		if calls == 3 {
			if err := os.Rename(dir, openedDir); err != nil {
				return err
			}
			if err := os.Mkdir(dir, 0o700); err != nil {
				return err
			}
			if err := os.WriteFile(path, []byte("underlying replacement"), 0o600); err != nil {
				return err
			}
		}
		return nil
	}

	if err := verifyFileWithValidator(dir, name, int64(len(payload)), sha256Hex(payload), validate); err != nil {
		t.Fatalf("verify opened payload after path replacement: %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "underlying replacement" {
		t.Fatalf("underlying replacement changed: contents=%q err=%v", got, err)
	}
}

func TestVerifyFileRejectsSymlinkedPayload(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("creating symlinks may require elevated privileges on Windows")
	}
	outside := filepath.Join(t.TempDir(), "payload")
	payload := []byte("verified-looking bytes")
	if err := os.WriteFile(outside, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "TDrive-v2.0.0-linux-amd64.AppImage")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if err := verifyFile(link, int64(len(payload)), sha256Hex(payload)); err == nil {
		t.Fatal("verifyFile followed a symlinked cached payload")
	}
	if contents, err := os.ReadFile(outside); err != nil || string(contents) != string(payload) {
		t.Fatalf("outside target changed: contents=%q err=%v", contents, err)
	}
}

func TestDownloadFileRejectsChecksumMismatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("tampered"))
	}))
	defer server.Close()

	dest := filepath.Join(t.TempDir(), "payload.zip")
	err := downloadFile(context.Background(), server.Client(), "", server.URL, dest, 0, sha256Hex([]byte("expected")), nil)
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("err = %v, want ErrChecksumMismatch", err)
	}
	for _, path := range []string{dest, dest + partSuffix} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s should not exist after a failed verification", path)
		}
	}
}

func TestDownloadFileRejectsSizeMismatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("short"))
	}))
	defer server.Close()
	dest := filepath.Join(t.TempDir(), "payload.zip")
	err := downloadFile(context.Background(), server.Client(), "", server.URL, dest, 99, sha256Hex([]byte("short")), nil)
	if err == nil {
		t.Fatalf("expected size mismatch error")
	}
	if _, statErr := os.Stat(dest); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("dest must not exist after size mismatch")
	}
}

func TestDownloadFileHonoursCancellation(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		_, _ = w.Write(make([]byte, 1024))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-release
	}))
	defer server.Close()
	defer close(release)

	ctx, cancel := context.WithCancel(context.Background())
	dest := filepath.Join(t.TempDir(), "payload.zip")
	done := make(chan error, 1)
	go func() {
		done <- downloadFile(ctx, server.Client(), "", server.URL, dest, 0, sha256Hex(nil), func(got, total int64) {
			if got > 0 {
				cancel()
			}
		})
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("download did not stop after cancellation")
	}
	if _, err := os.Stat(dest + partSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf(".part must be removed after cancellation")
	}
}

func TestDownloadFileRequiresChecksum(t *testing.T) {
	if err := downloadFile(context.Background(), http.DefaultClient, "", "http://127.0.0.1:1", filepath.Join(t.TempDir(), "x"), 0, "", nil); err == nil {
		t.Fatalf("download without an expected checksum must fail closed")
	}
}

func TestDownloadFileTimesOutWaitingForResponseHeaders(t *testing.T) {
	release := make(chan struct{})
	requestCanceled := make(chan bool, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			requestCanceled <- true
		case <-release:
			requestCanceled <- false
		}
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})

	dest := filepath.Join(t.TempDir(), "payload.zip")
	result := make(chan error, 1)
	go func() {
		result <- downloadFileWithLimits(
			context.Background(),
			server.Client(),
			"",
			server.URL,
			dest,
			1,
			sha256Hex([]byte{0}),
			nil,
			downloadLimits{
				responseHeaderTimeout: 100 * time.Millisecond,
				maxBytes:              maxDownloadBytes,
			},
		)
	}()

	select {
	case err := <-result:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("download did not time out while waiting for response headers")
	}

	select {
	case canceled := <-requestCanceled:
		if !canceled {
			t.Fatalf("header timeout did not cancel the request")
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("server did not observe request cancellation")
	}
	if _, err := os.Stat(dest + partSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf(".part must not exist after a response-header timeout")
	}
}

func TestDownloadFileResponseHeaderTimeoutDoesNotBoundBody(t *testing.T) {
	payload := []byte("body arrived after headers")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		time.Sleep(250 * time.Millisecond)
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	err := downloadFileWithLimits(
		context.Background(),
		server.Client(),
		"",
		server.URL,
		filepath.Join(t.TempDir(), "payload.zip"),
		int64(len(payload)),
		sha256Hex(payload),
		nil,
		downloadLimits{
			responseHeaderTimeout: 100 * time.Millisecond,
			maxBytes:              maxDownloadBytes,
		},
	)
	if err != nil {
		t.Fatalf("downloadFileWithLimits: %v", err)
	}
}

func TestDownloadFileRejectsExpectedSizeAboveHardCapBeforeRequest(t *testing.T) {
	if maxDownloadBytes != 1<<30 {
		t.Fatalf("maxDownloadBytes = %d, want 1 GiB", maxDownloadBytes)
	}

	requested := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested <- struct{}{}
	}))
	defer server.Close()

	err := downloadFile(
		context.Background(),
		server.Client(),
		"",
		server.URL,
		filepath.Join(t.TempDir(), "payload.zip"),
		maxDownloadBytes+1,
		sha256Hex(nil),
		nil,
	)
	if err == nil {
		t.Fatalf("expected an oversized release asset to be rejected")
	}
	select {
	case <-requested:
		t.Fatalf("oversized release asset triggered a network request")
	default:
	}
}

func TestDownloadFileStopsChunkedResponseAtSizeLimit(t *testing.T) {
	tests := []struct {
		name     string
		wantSize int64
		limits   downloadLimits
	}{
		{
			name:     "expected asset size",
			wantSize: 32,
			limits: downloadLimits{
				responseHeaderTimeout: githubTimeout,
				maxBytes:              maxDownloadBytes,
			},
		},
		{
			name:     "hard cap when expected size is unknown",
			wantSize: 0,
			limits: downloadLimits{
				responseHeaderTimeout: githubTimeout,
				maxBytes:              32,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			streamLimit := test.limits.maxBytes
			if test.wantSize > 0 {
				streamLimit = test.wantSize
			}
			release := make(chan struct{})
			requestCanceled := make(chan bool, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				flusher, ok := w.(http.Flusher)
				if !ok {
					t.Errorf("response writer does not support flushing")
					return
				}
				w.WriteHeader(http.StatusOK)
				flusher.Flush()
				_, _ = w.Write(make([]byte, streamLimit+1))
				flusher.Flush()

				select {
				case <-r.Context().Done():
					requestCanceled <- true
				case <-release:
					requestCanceled <- false
				}
			}))
			t.Cleanup(func() {
				close(release)
				server.Close()
			})

			dest := filepath.Join(t.TempDir(), "payload.zip")
			var lastProgress int64
			result := make(chan error, 1)
			go func() {
				result <- downloadFileWithLimits(
					context.Background(),
					server.Client(),
					"",
					server.URL,
					dest,
					test.wantSize,
					sha256Hex(nil),
					func(done, total int64) {
						lastProgress = done
					},
					test.limits,
				)
			}()

			select {
			case err := <-result:
				if err == nil {
					t.Fatalf("expected chunked response to be rejected at the size limit")
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("download did not stop when the chunked response exceeded its size limit")
			}
			if lastProgress > streamLimit {
				t.Fatalf("progress reached %d bytes, limit is %d", lastProgress, streamLimit)
			}
			select {
			case canceled := <-requestCanceled:
				if !canceled {
					t.Fatalf("size-limit failure did not cancel the request")
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("server did not observe request cancellation")
			}
			for _, path := range []string{dest, dest + partSuffix} {
				if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("%s should not exist after a size-limit failure", path)
				}
			}
		})
	}
}

func TestFetchSmallCapsResponseSize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(make([]byte, smallAssetLimitBytes+1))
	}))
	defer server.Close()
	if _, err := fetchSmall(context.Background(), server.Client(), "", server.URL); err == nil {
		t.Fatalf("oversized response must be rejected")
	}
}

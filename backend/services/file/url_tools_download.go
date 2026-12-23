package file

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Helper tools TDrive downloads itself come from the projects' official
// GitHub releases and are saved in TDrive's own tools folder. A copy the user
// installed (override, PATH or a package-manager folder) is never replaced
// and is still preferred; see locateURLTool.
const (
	urlToolChecksumMaxBytes    = 1 << 20
	urlToolReleaseInfoMaxBytes = 4 << 20
	urlToolDownloadUserAgent   = "TDrive (helper tool download)"
)

// Test seams.
var (
	urlToolGitHubBase    = "https://github.com"
	urlToolGitHubAPIBase = "https://api.github.com"
	// Downloads fail only when no data arrives for this long, never on the
	// total time a large archive takes over a slow connection.
	urlToolDownloadIdle     = 60 * time.Second
	urlToolDownloadMaxBytes = int64(400 << 20)
	urlToolDownloadClient   = newURLToolDownloadClient()
	urlToolDownloadDirFunc  = urlToolDownloadDir

	urlToolDownloadMu sync.Mutex
)

func newURLToolDownloadClient() *http.Client {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		IdleConnTimeout:       90 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			if via[0].URL.Scheme == "https" && request.URL.Scheme != "https" {
				return errors.New("refusing a redirect away from HTTPS")
			}
			return nil
		},
	}
}

// urlToolDownloadDir is TDrive's per-user tools folder: %LocalAppData%\TDrive\tools
// on Windows (not the roaming profile: FFmpeg alone is over 100 MB) and
// <user config dir>/TDrive/tools elsewhere. It is not created here.
func urlToolDownloadDir() string {
	var base string
	var err error
	if runtime.GOOS == "windows" {
		base, err = os.UserCacheDir()
	} else {
		base, err = os.UserConfigDir()
	}
	if err != nil || base == "" || !filepath.IsAbs(base) {
		return ""
	}
	return filepath.Join(base, "TDrive", "tools")
}

// urlToolDownloadSupported reports whether TDrive offers tool downloads on
// this operating system: desktop builds only.
func urlToolDownloadSupported(goos string) bool {
	switch goos {
	case "windows", "darwin", "linux":
		return true
	}
	return false
}

// urlToolAsset is one release file to fetch for a tool.
type urlToolAsset struct {
	url     string
	name    string
	sha256  string // expected digest when the release lists it directly
	sumsURL string // checksum list naming the asset
	archive string // "", "zip" or "tar.xz"
	member  string // executable inside the archive (base name)
	tarPath string // path of member inside a tar archive
}

// urlToolDownloadPlan picks the official release file for a tool and
// platform. An error explains how to install the tool where no build exists.
func urlToolDownloadPlan(ctx context.Context, name, goos, goarch string) (urlToolAsset, error) {
	switch name {
	case URLToolYTDLP:
		asset := ""
		switch {
		case goos == "windows" && goarch == "amd64":
			asset = "yt-dlp.exe"
		case goos == "windows" && goarch == "386":
			asset = "yt-dlp_x86.exe"
		case goos == "windows" && goarch == "arm64":
			asset = "yt-dlp_arm64.exe"
		case goos == "darwin":
			asset = "yt-dlp_macos"
		case goos == "linux" && goarch == "amd64":
			asset = "yt-dlp_linux"
		case goos == "linux" && goarch == "arm64":
			asset = "yt-dlp_linux_aarch64"
		}
		if asset == "" {
			return urlToolAsset{}, errors.New("yt-dlp publishes no build for this system. Install it with pip: python -m pip install -U yt-dlp")
		}
		base := urlToolGitHubBase + "/yt-dlp/yt-dlp/releases/latest/download/"
		return urlToolAsset{url: base + asset, name: asset, sumsURL: base + "SHA2-256SUMS"}, nil
	case URLToolAria2c:
		switch goos {
		case "windows":
		case "darwin":
			return urlToolAsset{}, errors.New("aria2 publishes no macOS build. Install it with Homebrew: brew install aria2")
		default:
			return urlToolAsset{}, errors.New("aria2 publishes no build for this system. Install aria2 with your package manager, for example: sudo apt install aria2")
		}
		suffix := "-win-64bit-build1.zip"
		if goarch == "386" {
			suffix = "-win-32bit-build1.zip"
		}
		return urlToolGitHubReleaseAsset(ctx, "aria2/aria2", func(asset string) bool {
			return strings.HasPrefix(asset, "aria2-") && strings.HasSuffix(asset, suffix)
		}, "zip", "aria2c.exe")
	case URLToolFFmpeg:
		build, archive := "", ""
		switch {
		case goos == "windows" && goarch == "amd64":
			build, archive = "ffmpeg-master-latest-win64-gpl", "zip"
		case goos == "windows" && goarch == "arm64":
			build, archive = "ffmpeg-master-latest-winarm64-gpl", "zip"
		case goos == "linux" && goarch == "amd64":
			build, archive = "ffmpeg-master-latest-linux64-gpl", "tar.xz"
		case goos == "linux" && goarch == "arm64":
			build, archive = "ffmpeg-master-latest-linuxarm64-gpl", "tar.xz"
		}
		if build == "" {
			if goos == "darwin" {
				return urlToolAsset{}, errors.New("FFmpeg has no official macOS download TDrive can use. Install it with Homebrew: brew install ffmpeg")
			}
			return urlToolAsset{}, errors.New("FFmpeg has no download for this system. Install FFmpeg with your package manager")
		}
		member := urlToolExecutableNameFor(URLToolFFmpeg, goos)
		asset := build + "." + archive
		base := urlToolGitHubBase + "/BtbN/FFmpeg-Builds/releases/download/latest/"
		return urlToolAsset{
			url:     base + asset,
			name:    asset,
			sumsURL: base + "checksums.sha256",
			archive: archive,
			member:  member,
			tarPath: build + "/bin/" + member,
		}, nil
	}
	return urlToolAsset{}, fmt.Errorf("unknown helper tool %q", name)
}

func urlToolExecutableNameFor(name, goos string) string {
	if goos == "windows" {
		return name + ".exe"
	}
	return name
}

// urlToolGitHubReleaseAsset finds a file of a repository's latest release
// through the GitHub API, with the SHA-256 digest GitHub records for it.
func urlToolGitHubReleaseAsset(ctx context.Context, repo string, match func(string) bool, archive, member string) (urlToolAsset, error) {
	data, err := urlToolFetchSmall(ctx, urlToolGitHubAPIBase+"/repos/"+repo+"/releases/latest", urlToolReleaseInfoMaxBytes, "application/vnd.github+json")
	if err != nil {
		return urlToolAsset{}, fmt.Errorf("could not look up the latest %s release: %w", repo, err)
	}
	var release struct {
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(data, &release); err != nil {
		return urlToolAsset{}, fmt.Errorf("could not read the latest %s release: %w", repo, err)
	}
	for _, asset := range release.Assets {
		if !match(asset.Name) {
			continue
		}
		if !strings.HasPrefix(asset.URL, urlToolGitHubBase+"/"+repo+"/releases/download/") {
			return urlToolAsset{}, fmt.Errorf("the latest %s release links outside GitHub", repo)
		}
		sum := ""
		if digest := strings.ToLower(strings.TrimSpace(asset.Digest)); digest != "" {
			sum = strings.TrimPrefix(digest, "sha256:")
			if !validSHA256Hex(sum) {
				return urlToolAsset{}, fmt.Errorf("the latest %s release has an unusable checksum", repo)
			}
		}
		return urlToolAsset{url: asset.URL, name: asset.Name, sha256: sum, archive: archive, member: member}, nil
	}
	return urlToolAsset{}, fmt.Errorf("the latest %s release has no build for this system", repo)
}

func validSHA256Hex(text string) bool {
	if len(text) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(text)
	return err == nil
}

// urlToolIdleBody cancels its request when no data arrives for idle.
type urlToolIdleBody struct {
	body       io.ReadCloser
	timer      *time.Timer
	idle       time.Duration
	parent     context.Context
	requestCtx context.Context
	cancel     context.CancelFunc
}

func (b *urlToolIdleBody) Read(p []byte) (int, error) {
	n, err := b.body.Read(p)
	if n > 0 {
		b.timer.Reset(b.idle)
	}
	if err != nil && err != io.EOF && b.parent.Err() == nil && b.requestCtx.Err() != nil {
		err = fmt.Errorf("the download stopped: no data arrived for %s", b.idle)
	}
	return n, err
}

func (b *urlToolIdleBody) Close() error {
	b.timer.Stop()
	err := b.body.Close()
	b.cancel()
	return err
}

func urlToolGet(ctx context.Context, rawURL, accept string) (io.ReadCloser, int64, error) {
	requestCtx, cancel := context.WithCancel(ctx)
	idle := urlToolDownloadIdle
	timer := time.AfterFunc(idle, cancel)
	fail := func(err error) (io.ReadCloser, int64, error) {
		timer.Stop()
		cancel()
		return nil, 0, err
	}
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fail(err)
	}
	request.Header.Set("User-Agent", urlToolDownloadUserAgent)
	if accept != "" {
		request.Header.Set("Accept", accept)
	}
	response, err := urlToolDownloadClient.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return fail(ctx.Err())
		}
		if requestCtx.Err() != nil {
			return fail(fmt.Errorf("%s did not answer for %s", urlToolHost(rawURL), idle))
		}
		return fail(fmt.Errorf("could not reach %s: %w", urlToolHost(rawURL), err))
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		return fail(fmt.Errorf("%s answered HTTP %d for %s", urlToolHost(rawURL), response.StatusCode, path.Base(request.URL.Path)))
	}
	timer.Reset(idle)
	return &urlToolIdleBody{body: response.Body, timer: timer, idle: idle, parent: ctx, requestCtx: requestCtx, cancel: cancel}, response.ContentLength, nil
}

func urlToolHost(rawURL string) string {
	if parsed, err := url.Parse(rawURL); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return "the server"
}

func urlToolFetchSmall(ctx context.Context, rawURL string, limit int64, accept string) ([]byte, error) {
	body, _, err := urlToolGet(ctx, rawURL, accept)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is larger than expected", path.Base(rawURL))
	}
	return data, nil
}

// urlToolChecksum reads the SHA-256 of assetName from a release's checksum
// list ("<hex>  <name>" lines, as sha256sum writes them).
func urlToolChecksum(ctx context.Context, sumsURL, assetName string) (string, error) {
	data, err := urlToolFetchSmall(ctx, sumsURL, urlToolChecksumMaxBytes, "")
	if err != nil {
		return "", fmt.Errorf("could not read the published checksums: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		listed := strings.TrimPrefix(strings.TrimPrefix(fields[1], "*"), "./")
		sum := strings.ToLower(fields[0])
		if listed == assetName && validSHA256Hex(sum) {
			return sum, nil
		}
	}
	return "", fmt.Errorf("the published checksums do not list %s", assetName)
}

// urlToolDownloadFile saves rawURL to a hidden temporary file in dir and
// checks its SHA-256 when one is known.
func urlToolDownloadFile(ctx context.Context, rawURL, dir, wantSHA256 string) (string, error) {
	body, size, err := urlToolGet(ctx, rawURL, "")
	if err != nil {
		return "", err
	}
	defer body.Close()
	if size > urlToolDownloadMaxBytes {
		return "", fmt.Errorf("%s is larger than %d MB", path.Base(rawURL), urlToolDownloadMaxBytes>>20)
	}
	file, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return "", fmt.Errorf("could not write to the tools folder: %w", err)
	}
	tempPath := file.Name()
	hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(body, urlToolDownloadMaxBytes+1))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil && written > urlToolDownloadMaxBytes {
		err = fmt.Errorf("%s is larger than %d MB", path.Base(rawURL), urlToolDownloadMaxBytes>>20)
	}
	if err == nil && wantSHA256 != "" && hex.EncodeToString(hash.Sum(nil)) != wantSHA256 {
		err = fmt.Errorf("%s does not match its published checksum", path.Base(rawURL))
	}
	if err != nil {
		_ = os.Remove(tempPath)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", err
	}
	return tempPath, nil
}

// urlToolExtractZip copies the first file named member out of a zip archive
// into a hidden temporary file in dir.
func urlToolExtractZip(archivePath, member, dir string) (string, error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return "", fmt.Errorf("could not open the downloaded archive: %w", err)
	}
	defer reader.Close()
	for _, entry := range reader.File {
		name := strings.ReplaceAll(entry.Name, `\`, "/")
		if entry.FileInfo().IsDir() || path.Base(name) != member {
			continue
		}
		if entry.UncompressedSize64 > uint64(urlToolDownloadMaxBytes) {
			return "", fmt.Errorf("%s in the archive is too large", member)
		}
		source, err := entry.Open()
		if err != nil {
			return "", fmt.Errorf("could not read %s from the archive: %w", member, err)
		}
		out, err := os.CreateTemp(dir, ".extract-*")
		if err != nil {
			_ = source.Close()
			return "", fmt.Errorf("could not write to the tools folder: %w", err)
		}
		written, copyErr := io.Copy(out, io.LimitReader(source, urlToolDownloadMaxBytes+1))
		_ = source.Close()
		if closeErr := out.Close(); copyErr == nil {
			copyErr = closeErr
		}
		if copyErr == nil && written > urlToolDownloadMaxBytes {
			copyErr = fmt.Errorf("%s in the archive is too large", member)
		}
		if copyErr != nil {
			_ = os.Remove(out.Name())
			return "", fmt.Errorf("could not unpack %s: %w", member, copyErr)
		}
		return out.Name(), nil
	}
	return "", fmt.Errorf("%s is missing from the downloaded archive", member)
}

// urlToolExtractTarXZ unpacks one member of a .tar.xz with the system tar
// (Go has no xz decoder); every Linux desktop ships tar and xz.
func urlToolExtractTarXZ(ctx context.Context, archivePath, member, dir string) (string, error) {
	tarTool, err := exec.LookPath("tar")
	if err != nil {
		return "", errors.New("unpacking this download needs tar; install the tool with your package manager instead")
	}
	stage, err := os.MkdirTemp(dir, ".extract-*")
	if err != nil {
		return "", fmt.Errorf("could not write to the tools folder: %w", err)
	}
	defer os.RemoveAll(stage)
	cmd := exec.CommandContext(ctx, tarTool, "-xJf", archivePath, "-C", stage, member)
	stderr := &boundedBuffer{limit: 4 << 10}
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		detail := strings.TrimSpace(stderr.buffer.String())
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("could not unpack the download (tar and xz are needed): %s", truncateUTF8(detail, 240))
	}
	extracted := filepath.Join(stage, filepath.FromSlash(member))
	info, err := os.Lstat(extracted)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is missing from the downloaded archive", path.Base(member))
	}
	if info.Size() > urlToolDownloadMaxBytes {
		return "", fmt.Errorf("%s in the archive is too large", path.Base(member))
	}
	out := filepath.Join(dir, fmt.Sprintf(".extract-%d-%s", time.Now().UnixNano(), path.Base(member)))
	if err := os.Rename(extracted, out); err != nil {
		return "", fmt.Errorf("could not unpack %s: %w", path.Base(member), err)
	}
	return out, nil
}

// downloadURLTool fetches one tool for goos/goarch into dir, verifies it
// against the published SHA-256 and moves it into place atomically. It
// returns the saved executable's path.
func downloadURLTool(ctx context.Context, name, dir, goos, goarch string) (string, error) {
	asset, err := urlToolDownloadPlan(ctx, name, goos, goarch)
	if err != nil {
		return "", err
	}
	want := asset.sha256
	if want == "" && asset.sumsURL != "" {
		if want, err = urlToolChecksum(ctx, asset.sumsURL, asset.name); err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("could not create the tools folder: %w", err)
	}
	downloaded, err := urlToolDownloadFile(ctx, asset.url, dir, want)
	if err != nil {
		return "", err
	}
	defer os.Remove(downloaded)
	executable := downloaded
	switch asset.archive {
	case "zip":
		executable, err = urlToolExtractZip(downloaded, asset.member, dir)
	case "tar.xz":
		executable, err = urlToolExtractTarXZ(ctx, downloaded, asset.tarPath, dir)
	}
	if err != nil {
		return "", err
	}
	if executable != downloaded {
		defer os.Remove(executable)
	}
	if err := os.Chmod(executable, 0o755); err != nil {
		return "", fmt.Errorf("could not mark %s executable: %w", name, err)
	}
	final := filepath.Join(dir, urlToolExecutableNameFor(name, goos))
	if err := renameURLTool(executable, final); err != nil {
		return "", fmt.Errorf("could not save %s: %w", filepath.Base(final), err)
	}
	return final, nil
}

// renameURLTool retries briefly: on Windows a virus scanner may still hold a
// freshly written executable open.
func renameURLTool(from, to string) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		if runtime.GOOS != "windows" {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * 200 * time.Millisecond)
	}
	return err
}

// DownloadURLImportTools downloads every helper that is not installed into
// TDrive's own tools folder, then reports all helpers again. Copies already
// installed are left alone and keep precedence. Message explains, per tool,
// why it is still missing.
func DownloadURLImportTools(ctx context.Context) []URLToolStatus {
	if ctx == nil {
		ctx = context.Background()
	}
	urlToolDownloadMu.Lock()
	defer urlToolDownloadMu.Unlock()
	statuses := URLImportToolStatuses(ctx)
	if !urlToolDownloadSupported(runtime.GOOS) {
		for index := range statuses {
			if !statuses[index].Available {
				statuses[index].Message = "Helper tools cannot be downloaded on this device."
			}
		}
		return statuses
	}
	dir := urlToolDownloadDirFunc()
	messages := map[string]string{}
	saved := map[string]string{}
	for _, status := range statuses {
		if status.Available {
			continue
		}
		switch {
		case dir == "":
			messages[status.Name] = "TDrive has no folder to save helper tools in."
		case ctx.Err() != nil:
			messages[status.Name] = "The download was cancelled."
		default:
			savedPath, err := downloadURLTool(ctx, status.Name, dir, runtime.GOOS, runtime.GOARCH)
			if err != nil {
				if ctx.Err() != nil {
					messages[status.Name] = "The download was cancelled."
				} else {
					messages[status.Name] = "Could not download: " + truncateUTF8(redactURLQueries(err.Error()), 300)
				}
			} else {
				saved[status.Name] = savedPath
			}
		}
	}
	resetURLToolCache()
	statuses = URLImportToolStatuses(ctx)
	for index := range statuses {
		status := &statuses[index]
		if status.Available {
			continue
		}
		if message, ok := messages[status.Name]; ok {
			status.Message = message
		} else if savedPath, ok := saved[status.Name]; ok {
			status.Message = "Downloaded to " + savedPath + ", but it did not start yet. Check again in a moment."
		}
	}
	return statuses
}

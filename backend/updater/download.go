package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"TDrive/backend/datadir"
)

// ErrChecksumMismatch means the payload on disk does not match the digest the
// release published for it. The file is discarded; nothing unverified is ever
// left at a final payload path.
var ErrChecksumMismatch = errors.New("payload failed checksum verification")

// errDownloadStalled is raised when no bytes arrive for downloadIdleTimeout.
var errDownloadStalled = errors.New("download stalled")

const (
	downloadResponseHeaderTimeout       = githubTimeout
	downloadIdleTimeout                 = 60 * time.Second
	downloadBufferSize                  = 256 * 1024
	smallAssetLimitBytes                = 256 * 1024
	maxDownloadBytes              int64 = 1 << 30
	partSuffix                          = ".part"
)

type downloadLimits struct {
	responseHeaderTimeout time.Duration
	maxBytes              int64
}

// fetchSmall GETs a small text asset (the checksum manifest) with a hard size cap.
func fetchSmall(ctx context.Context, client *http.Client, userAgent, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, githubTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: status %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, smallAssetLimitBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > smallAssetLimitBytes {
		return nil, fmt.Errorf("fetch %s: response larger than %d bytes", url, smallAssetLimitBytes)
	}
	return body, nil
}

// downloadFile streams url into dest. The bytes land in dest+".part" and are
// only renamed into place once both the size and the SHA-256 digest match, so
// a file that exists at dest has always been verified. progress receives
// cumulative byte counts; total is 0 when the server did not announce one.
func openDownloadPart(part string, validateCache func() error) (*os.File, error) {
	file, root, _, err := openDownloadPartRooted(part, validateCache)
	if err != nil {
		return nil, err
	}
	// The caller only needs the descriptor; the download path keeps the root
	// open for the full transfer through openDownloadPartRooted.
	_ = root.Close()
	return file, nil
}

func openDownloadPartRooted(part string, validateCache func() error) (*os.File, *os.Root, string, error) {
	root, err := openValidatedCacheRoot(filepath.Dir(part), validateCache)
	if err != nil {
		return nil, nil, "", err
	}
	name := filepath.Base(part)
	for attempt := 0; attempt < 2; attempt++ {
		if validateCache != nil {
			if err := validateCache(); err != nil {
				_ = root.Close()
				return nil, nil, "", fmt.Errorf("download: cache volume is unavailable: %w", err)
			}
		}
		file, openErr := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if openErr == nil {
			openedInfo, statErr := file.Stat()
			pathInfo, pathErr := root.Lstat(name)
			if statErr != nil || pathErr != nil || !openedInfo.Mode().IsRegular() || !pathInfo.Mode().IsRegular() || !os.SameFile(openedInfo, pathInfo) {
				_ = file.Close()
				_ = root.Close()
				if statErr != nil {
					return nil, nil, "", fmt.Errorf("download: inspect newly created partial file: %w", statErr)
				}
				if pathErr != nil {
					return nil, nil, "", fmt.Errorf("download: inspect partial file path: %w", pathErr)
				}
				return nil, nil, "", fmt.Errorf("download: partial path changed while opening")
			}
			if validateCache != nil {
				if err := validateCache(); err != nil {
					_ = file.Close()
					_ = root.Close()
					return nil, nil, "", fmt.Errorf("download: cache volume became unavailable after opening partial file: %w", err)
				}
			}
			return file, root, name, nil
		}
		if !errors.Is(openErr, os.ErrExist) {
			_ = root.Close()
			return nil, nil, "", openErr
		}
		info, statErr := root.Lstat(name)
		if errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		if statErr != nil {
			_ = root.Close()
			return nil, nil, "", statErr
		}
		if !info.Mode().IsRegular() {
			_ = root.Close()
			return nil, nil, "", fmt.Errorf("download: partial path is not a regular file")
		}
		if validateCache != nil {
			if err := validateCache(); err != nil {
				_ = root.Close()
				return nil, nil, "", fmt.Errorf("download: cache volume is unavailable: %w", err)
			}
		}
		currentInfo, err := root.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !os.SameFile(info, currentInfo) {
			_ = root.Close()
			if err == nil {
				err = fmt.Errorf("partial file changed while replacing stale partial")
			}
			return nil, nil, "", fmt.Errorf("download: inspect stale partial: %w", err)
		}
		if validateCache != nil {
			if err := validateCache(); err != nil {
				_ = root.Close()
				return nil, nil, "", fmt.Errorf("download: cache volume is unavailable: %w", err)
			}
		}
		if err := root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			_ = root.Close()
			return nil, nil, "", err
		}
	}
	_ = root.Close()
	return nil, nil, "", fmt.Errorf("download: could not create a fresh partial file")
}

func downloadFile(ctx context.Context, client *http.Client, userAgent, url, dest string, wantSize int64, wantSHA string, progress func(done, total int64)) error {
	return downloadFileWithValidator(ctx, client, userAgent, url, dest, wantSize, wantSHA, progress, nil)
}

// downloadFileWithValidator is downloadFile with a caller-provided cache-volume
// check. It is invoked before opening the staging file, before each body write,
// and before publishing the verified payload.
func downloadFileWithValidator(ctx context.Context, client *http.Client, userAgent, url, dest string, wantSize int64, wantSHA string, progress func(done, total int64), validateCache func() error) error {
	return downloadFileWithLimitsAndValidator(
		ctx,
		client,
		userAgent,
		url,
		dest,
		wantSize,
		wantSHA,
		progress,
		downloadLimits{
			responseHeaderTimeout: downloadResponseHeaderTimeout,
			maxBytes:              maxDownloadBytes,
		},
		validateCache,
	)
}

func downloadFileWithLimits(ctx context.Context, client *http.Client, userAgent, url, dest string, wantSize int64, wantSHA string, progress func(done, total int64), limits downloadLimits) error {
	return downloadFileWithLimitsAndValidator(ctx, client, userAgent, url, dest, wantSize, wantSHA, progress, limits, nil)
}

func downloadFileWithLimitsAndValidator(ctx context.Context, client *http.Client, userAgent, url, dest string, wantSize int64, wantSHA string, progress func(done, total int64), limits downloadLimits, validateCache func() error) (err error) {
	cacheWriteStarted := false
	cacheWritePath := dest + partSuffix
	var cacheWriteBytes int64
	defer func() {
		if cacheWriteStarted { datadir.LogStagingWrite("updater-download", cacheWritePath, cacheWriteBytes, err) }
	}()
	if validateCache != nil {
		if err := validateCache(); err != nil {
			return fmt.Errorf("download: cache volume is unavailable: %w", err)
		}
	}
	if wantSHA == "" {
		return errors.New("download: no expected checksum")
	}
	if limits.responseHeaderTimeout <= 0 {
		return errors.New("download: response header timeout must be positive")
	}
	if limits.maxBytes <= 0 {
		return errors.New("download: maximum size must be positive")
	}
	if wantSize < 0 {
		return errors.New("download: expected size cannot be negative")
	}
	if wantSize > limits.maxBytes {
		return fmt.Errorf("download: release lists %d bytes, maximum is %d", wantSize, limits.maxBytes)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	var responseHeaderTimedOut atomic.Bool
	responseHeaderTimerDone := make(chan struct{})
	responseHeaderTimer := time.AfterFunc(limits.responseHeaderTimeout, func() {
		responseHeaderTimedOut.Store(true)
		cancel()
		close(responseHeaderTimerDone)
	})
	resp, err := client.Do(req)
	if !responseHeaderTimer.Stop() {
		<-responseHeaderTimerDone
	}
	if err != nil {
		if responseHeaderTimedOut.Load() {
			return fmt.Errorf("download: response headers: %w", context.DeadlineExceeded)
		}
		return err
	}
	if responseHeaderTimedOut.Load() {
		_ = resp.Body.Close()
		return fmt.Errorf("download: response headers: %w", context.DeadlineExceeded)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: status %d", resp.StatusCode)
	}
	total := resp.ContentLength
	if total > limits.maxBytes {
		return fmt.Errorf("download: server reports %d bytes, maximum is %d", total, limits.maxBytes)
	}
	if wantSize > 0 && total > 0 && total != wantSize {
		return fmt.Errorf("download: server reports %d bytes, release lists %d", total, wantSize)
	}
	if total <= 0 {
		total = wantSize
	}

	if validateCache != nil {
		if err := validateCache(); err != nil {
			return fmt.Errorf("download: cache volume is unavailable: %w", err)
		}
	}
	part := dest + partSuffix
	f, root, partName, err := openDownloadPartRooted(part, validateCache)
	if err != nil { return err }
	cacheWriteStarted = true
	defer root.Close()
	partInfo, statErr := f.Stat()
	if statErr != nil {
		_ = f.Close()
		return fmt.Errorf("download: inspect open partial file: %w", statErr)
	}
	if !partInfo.Mode().IsRegular() {
		_ = f.Close()
		return fmt.Errorf("download: opened partial path is not a regular file")
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			if validateCache != nil && validateCache() != nil {
				return
			}
			currentInfo, statErr := root.Lstat(partName)
			if statErr != nil || !currentInfo.Mode().IsRegular() || !os.SameFile(partInfo, currentInfo) {
				return
			}
			if validateCache != nil && validateCache() != nil {
				return
			}
			latestInfo, statErr := root.Lstat(partName)
			if statErr == nil && latestInfo.Mode().IsRegular() && os.SameFile(partInfo, latestInfo) {
				_ = root.Remove(partName)
			}
		}
	}()

	var stalled atomic.Bool
	body := newIdleReader(resp.Body, downloadIdleTimeout, func() {
		stalled.Store(true)
		cancel()
	})
	defer body.stop()

	hasher := sha256.New()
	writer := io.MultiWriter(f, hasher)
	buf := make([]byte, downloadBufferSize)
	streamLimit := limits.maxBytes
	if wantSize > 0 {
		streamLimit = wantSize
	}
	var done int64
	for {
		n, readErr := body.Read(buf)
		if n > 0 {
			if validateCache != nil {
				if err := validateCache(); err != nil {
					return fmt.Errorf("download: cache volume became unavailable: %w", err)
				}
			}
			if int64(n) > streamLimit-done {
				if wantSize > 0 {
					return fmt.Errorf("download: response exceeds expected size of %d bytes", wantSize)
				}
				return fmt.Errorf("download: response exceeds maximum size of %d bytes", limits.maxBytes)
			}
			written, werr := writer.Write(buf[:n])
			cacheWriteBytes += int64(written)
			if werr != nil { return werr }
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if stalled.Load() {
				return errDownloadStalled
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return readErr
		}
	}

	if wantSize > 0 && done != wantSize {
		return fmt.Errorf("download: got %d bytes, expected %d", done, wantSize)
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if sum := hex.EncodeToString(hasher.Sum(nil)); sum != wantSHA {
		return ErrChecksumMismatch
	}
	if validateCache != nil {
		if err := validateCache(); err != nil {
			return fmt.Errorf("download: cache volume became unavailable before publishing payload: %w", err)
		}
	}
	if err := root.Rename(partName, filepath.Base(dest)); err != nil {
		return err
	}
	return nil
}

// verifyFile re-checks a payload left in the cache by an earlier session.
func verifyFile(path string, wantSize int64, wantSHA string) error {
	return verifyFileWithValidator(filepath.Dir(path), filepath.Base(path), wantSize, wantSHA, nil)
}

// verifyFileWithValidator verifies one payload relative to an opened cache
// root. The validator runs around the read so a disappeared selected volume
// cannot be mistaken for a file at its underlying mount-point path.
func verifyFileWithValidator(dir, name string, wantSize int64, wantSHA string, validate func() error) error {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return fmt.Errorf("verify: invalid payload name")
	}
	root, err := openValidatedCacheRoot(dir, validate)
	if err != nil {
		return err
	}
	defer root.Close()
	pathInfo, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !pathInfo.Mode().IsRegular() {
		return fmt.Errorf("verify: %s is not a regular file", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	fileInfo, err := f.Stat()
	if err != nil {
		return err
	}
	currentInfo, err := root.Lstat(name)
	if err != nil || !fileInfo.Mode().IsRegular() || !os.SameFile(pathInfo, fileInfo) || !os.SameFile(fileInfo, currentInfo) {
		if err == nil {
			err = fmt.Errorf("payload changed while opening")
		}
		return fmt.Errorf("verify: %s changed while opening: %w", name, err)
	}
	if validate != nil {
		if err := validate(); err != nil {
			return fmt.Errorf("verify: cache volume became unavailable after opening payload: %w", err)
		}
	}
	if wantSize > 0 && fileInfo.Size() != wantSize {
		return fmt.Errorf("verify: size %d, expected %d", fileInfo.Size(), wantSize)
	}
	hasher := sha256.New()
	if _, err := io.Copy(hasher, f); err != nil {
		return err
	}
	if validate != nil {
		if err := validate(); err != nil {
			return fmt.Errorf("verify: cache volume became unavailable while reading payload: %w", err)
		}
	}
	latestInfo, err := root.Lstat(name)
	if err != nil || !latestInfo.Mode().IsRegular() || !os.SameFile(fileInfo, latestInfo) {
		if err == nil {
			err = fmt.Errorf("payload changed while reading")
		}
		return fmt.Errorf("verify: %s changed while reading: %w", name, err)
	}
	if hex.EncodeToString(hasher.Sum(nil)) != wantSHA {
		return ErrChecksumMismatch
	}
	return nil
}

// idleReader aborts a transfer that stops delivering bytes. Each successful
// Read pushes the deadline back; a server that hangs mid-body would otherwise
// leave the download "in progress" forever, since http.Client.Timeout is
// unsuitable for multi-minute bodies.
type idleReader struct {
	r     io.Reader
	timer *time.Timer
	idle  time.Duration
}

func newIdleReader(r io.Reader, idle time.Duration, onIdle func()) *idleReader {
	return &idleReader{r: r, idle: idle, timer: time.AfterFunc(idle, onIdle)}
}

func (ir *idleReader) Read(p []byte) (int, error) {
	n, err := ir.r.Read(p)
	if n > 0 {
		ir.timer.Reset(ir.idle)
	}
	return n, err
}

func (ir *idleReader) stop() {
	ir.timer.Stop()
}


 // stageVerifiedPayloadFromCache opens the verified payload relative to a pinned
 // cache root, copies those exact bytes to a private temporary file beside the
 // install target, and hashes the copied bytes before returning its path. The
 // platform installer can then consume a stable local file without reopening a
 // pathname that may have become the underlying mount-point directory.
func stageVerifiedPayloadFromCache(dir, name, installDir string, wantSize int64, wantSHA string, validate func() error) (stagedPath string, stagedInfo os.FileInfo, resultErr error) {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return "", nil, fmt.Errorf("verify: invalid payload name")
	}
	if wantSize <= 0 || wantSHA == "" {
		return "", nil, fmt.Errorf("verify: invalid expected size or checksum")
	}
	root, err := openValidatedCacheRoot(dir, validate)
	if err != nil {
		return "", nil, err
	}
	defer root.Close()

	pathInfo, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil, ErrChecksumMismatch
	}
	if err != nil {
		return "", nil, err
	}
	if !pathInfo.Mode().IsRegular() || pathInfo.Size() != wantSize {
		return "", nil, ErrChecksumMismatch
	}
	source, err := root.Open(name)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil, ErrChecksumMismatch
	}
	if err != nil {
		return "", nil, err
	}
	defer source.Close()
	openedInfo, err := source.Stat()
	if err != nil {
		return "", nil, err
	}
	currentInfo, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil, ErrChecksumMismatch
	}
	if err != nil {
		return "", nil, fmt.Errorf("verify: inspect payload while opening: %w", err)
	}
	if !openedInfo.Mode().IsRegular() || !os.SameFile(pathInfo, openedInfo) || !os.SameFile(openedInfo, currentInfo) {
		return "", nil, fmt.Errorf("%w: payload changed while opening", ErrChecksumMismatch)
	}
	if validate != nil {
		if err := validate(); err != nil {
			return "", nil, fmt.Errorf("verify: cache volume became unavailable after opening payload: %w", err)
		}
	}

	temporary, err := os.CreateTemp(installDir, verifiedPayloadStagingPrefix+"*.tmp")
	if err != nil {
		return "", nil, fmt.Errorf("stage verified update beside install target: %w", err)
	}
	temporaryPath := temporary.Name()
	var copied int64
	defer func() {
		datadir.LogStagingWrite("updater-install-stage", temporaryPath, copied, resultErr)
	}()
	temporaryInfo, statErr := temporary.Stat()
	if statErr != nil {
		_ = temporary.Close()
		_ = os.Remove(temporaryPath)
		return "", nil, fmt.Errorf("inspect staged update: %w", statErr)
	}
	keep := false
	defer func() {
		if !keep {
			_ = temporary.Close()
			removeStagedPayloadIfSame(temporaryPath, temporaryInfo)
		}
	}()

	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(temporary, hasher), io.LimitReader(source, wantSize+1))
	copied = written
	if err != nil {
		return "", nil, fmt.Errorf("copy verified update payload: %w", err)
	}
	if written != wantSize || hex.EncodeToString(hasher.Sum(nil)) != wantSHA {
		return "", nil, ErrChecksumMismatch
	}
	if validate != nil {
		if err := validate(); err != nil {
			return "", nil, fmt.Errorf("verify: cache volume became unavailable while staging update: %w", err)
		}
	}
	latestSourceInfo, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil, ErrChecksumMismatch
	}
	if err != nil {
		return "", nil, fmt.Errorf("verify: inspect payload after staging: %w", err)
	}
	if !latestSourceInfo.Mode().IsRegular() || !os.SameFile(openedInfo, latestSourceInfo) {
		return "", nil, fmt.Errorf("%w: payload changed while staging", ErrChecksumMismatch)
	}
	if err := temporary.Sync(); err != nil {
		return "", nil, fmt.Errorf("sync staged update: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return "", nil, fmt.Errorf("close staged update: %w", err)
	}
	stagedInfo, err := os.Lstat(temporaryPath)
	if err != nil || !stagedInfo.Mode().IsRegular() || !os.SameFile(temporaryInfo, stagedInfo) {
		if err == nil {
			err = fmt.Errorf("staged update path changed")
		}
		return "", nil, fmt.Errorf("inspect staged update: %w", err)
	}
	keep = true
	return temporaryPath, temporaryInfo, nil
}

// removeStagedPayloadIfSame removes only the exact private file created by
// stageVerifiedPayloadFromCache. It never follows a replacement at the path.
func removeStagedPayloadIfSame(path string, expected os.FileInfo) {
	if path == "" || expected == nil {
		return
	}
	current, err := os.Lstat(path)
	if err == nil && current.Mode().IsRegular() && os.SameFile(expected, current) {
		_ = os.Remove(path)
	}
}


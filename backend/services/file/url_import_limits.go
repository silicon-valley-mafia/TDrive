package file

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"hash"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// URL import speed limit. One cap (bytes per second) is shared by every URL
// import download in the process: the Go HTTP loop draws from a shared token
// bucket, and aria2c / yt-dlp get the cap divided by the number of external
// downloads running when they start. 0 means unlimited.

// urlImportMinRateLimit keeps a cap from stalling a download into the idle
// timeout; smaller positive values are raised to it.
const urlImportMinRateLimit int64 = 32 << 10

var (
	urlImportRateLimit   atomic.Int64
	urlImportToolRunning atomic.Int64
	urlImportBucket      struct {
		mu   sync.Mutex
		next time.Time
	}
)

// SetURLImportRateLimit sets the shared URL import download cap in bytes per
// second; 0 or a negative value removes it.
func SetURLImportRateLimit(bytesPerSecond int64) {
	if bytesPerSecond <= 0 {
		urlImportRateLimit.Store(0)
		return
	}
	urlImportRateLimit.Store(max(bytesPerSecond, urlImportMinRateLimit))
}

// URLImportRateLimit reports the current cap in bytes per second (0 = none).
func URLImportRateLimit() int64 {
	return urlImportRateLimit.Load()
}

// waitURLImportRate blocks until n more bytes fit under the shared cap. Up to
// one second of unused allowance may be spent at once.
func waitURLImportRate(ctx context.Context, n int) error {
	rate := urlImportRateLimit.Load()
	if rate <= 0 || n <= 0 {
		return nil
	}
	cost := time.Duration(float64(n) / float64(rate) * float64(time.Second))
	urlImportBucket.mu.Lock()
	now := time.Now()
	if floor := now.Add(-time.Second); urlImportBucket.next.Before(floor) {
		urlImportBucket.next = floor
	}
	urlImportBucket.next = urlImportBucket.next.Add(cost)
	wait := urlImportBucket.next.Sub(now)
	urlImportBucket.mu.Unlock()
	if wait <= 0 {
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// rateLimitedTimeout stretches an overall download deadline so a capped
// download of up to maxBytes can still finish; stalls are still caught by the
// idle timeout.
func rateLimitedTimeout(base time.Duration, maxBytes int64) time.Duration {
	rate := urlImportRateLimit.Load()
	if rate <= 0 {
		return base
	}
	if maxBytes <= 0 {
		maxBytes = URLDownloadMaxBytes
	}
	needed := time.Duration(maxBytes/rate)*time.Second + 10*time.Minute
	return max(base, needed)
}

// urlToolRateLimit registers one external download and returns its share of
// the cap (0 = unlimited) plus a release func.
func urlToolRateLimit() (int64, func()) {
	running := urlImportToolRunning.Add(1)
	var once sync.Once
	release := func() { once.Do(func() { urlImportToolRunning.Add(-1) }) }
	rate := urlImportRateLimit.Load()
	if rate <= 0 {
		return 0, release
	}
	return max(rate/max(running, 1), urlImportMinRateLimit), release
}

// ErrURLChecksumMismatch reports a download whose bytes differ from the
// checksum the server published for them.
var ErrURLChecksumMismatch = errors.New("downloaded file does not match the checksum published by the server")

type urlDigest struct {
	algorithm string
	sum       []byte
}

// urlDigestStrength orders supported algorithms; the strongest one is used.
var urlDigestStrength = map[string]int{"md5": 1, "sha-256": 2, "sha-512": 3}

// responseDigest picks the strongest published checksum of the payload from
// Repr-Digest / Content-Digest (RFC 9530), Digest (RFC 3230) or Content-MD5.
// It returns false when the response has none, or when a non-identity
// content coding means the checksum describes other bytes.
func responseDigest(header http.Header) (urlDigest, bool) {
	if header == nil {
		return urlDigest{}, false
	}
	if coding := strings.TrimSpace(strings.ToLower(header.Get("Content-Encoding"))); coding != "" && coding != "identity" {
		return urlDigest{}, false
	}
	var best urlDigest
	consider := func(algorithm, encoded string) {
		algorithm = strings.ToLower(strings.TrimSpace(algorithm))
		if algorithm == "sha256" {
			algorithm = "sha-256"
		} else if algorithm == "sha512" {
			algorithm = "sha-512"
		}
		strength, known := urlDigestStrength[algorithm]
		if !known || strength <= urlDigestStrength[best.algorithm] {
			return
		}
		sum, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
		if err != nil || len(sum) != urlDigestSize(algorithm) {
			return
		}
		best = urlDigest{algorithm: algorithm, sum: sum}
	}
	for _, name := range []string{"Repr-Digest", "Content-Digest"} {
		for _, value := range header.Values(name) {
			for _, member := range strings.Split(value, ",") {
				key, raw, ok := strings.Cut(member, "=")
				if !ok {
					continue
				}
				raw = strings.TrimSpace(raw)
				if len(raw) < 2 || raw[0] != ':' || raw[len(raw)-1] != ':' {
					continue
				}
				consider(key, raw[1:len(raw)-1])
			}
		}
	}
	for _, value := range header.Values("Digest") {
		for _, member := range strings.Split(value, ",") {
			if key, raw, ok := strings.Cut(member, "="); ok {
				consider(key, raw)
			}
		}
	}
	if value := header.Get("Content-MD5"); value != "" {
		consider("md5", value)
	}
	return best, best.algorithm != ""
}

func urlDigestSize(algorithm string) int {
	switch algorithm {
	case "md5":
		return md5.Size
	case "sha-256":
		return sha256.Size
	case "sha-512":
		return sha512.Size
	}
	return -1
}

func newURLDigestHash(algorithm string) hash.Hash {
	switch algorithm {
	case "md5":
		return md5.New()
	case "sha-256":
		return sha256.New()
	default:
		return sha512.New()
	}
}

// verifyResponseDigest checks a staged payload against the checksum its
// response published. Responses without a usable checksum pass.
func verifyResponseDigest(ctx context.Context, path string, header http.Header) error {
	digest, ok := responseDigest(header)
	if !ok {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	hasher := newURLDigestHash(digest.algorithm)
	buffer := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := file.Read(buffer)
		hasher.Write(buffer[:n])
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if string(hasher.Sum(nil)) != string(digest.sum) {
		return ErrURLChecksumMismatch
	}
	return nil
}

func formatURLRate(bytesPerSecond int64) string {
	return strconv.FormatInt(bytesPerSecond, 10)
}

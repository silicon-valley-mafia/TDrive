package file

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResponseDigestPicksStrongestUsableChecksum(t *testing.T) {
	payload := []byte("hello checksum")
	md5Sum := md5.Sum(payload)
	shaSum := sha256.Sum256(payload)
	md5Value := base64.StdEncoding.EncodeToString(md5Sum[:])
	shaValue := base64.StdEncoding.EncodeToString(shaSum[:])

	header := http.Header{}
	header.Set("Content-MD5", md5Value)
	header.Set("Repr-Digest", "sha-256=:"+shaValue+":, unknown=:abc:")
	digest, ok := responseDigest(header)
	if !ok || digest.algorithm != "sha-256" || string(digest.sum) != string(shaSum[:]) {
		t.Fatalf("digest = %+v ok=%v, want sha-256", digest, ok)
	}

	legacy := http.Header{}
	legacy.Set("Digest", "SHA-256="+shaValue)
	if digest, ok := responseDigest(legacy); !ok || digest.algorithm != "sha-256" {
		t.Fatalf("RFC 3230 digest = %+v ok=%v", digest, ok)
	}

	encoded := http.Header{}
	encoded.Set("Content-Encoding", "gzip")
	encoded.Set("Content-MD5", md5Value)
	if _, ok := responseDigest(encoded); ok {
		t.Fatal("a content-coded response must not be checked against its checksum")
	}

	malformed := http.Header{}
	malformed.Set("Content-MD5", "not base64!")
	malformed.Set("Repr-Digest", "sha-256=:"+md5Value+":")
	if _, ok := responseDigest(malformed); ok {
		t.Fatal("malformed or wrong-length checksums must be ignored")
	}
}

func TestVerifyResponseDigestDetectsMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "payload")
	if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	good := md5.Sum([]byte("abc"))
	bad := md5.Sum([]byte("abd"))
	header := http.Header{}
	header.Set("Content-MD5", base64.StdEncoding.EncodeToString(good[:]))
	if err := verifyResponseDigest(context.Background(), path, header); err != nil {
		t.Fatalf("matching checksum: %v", err)
	}
	header.Set("Content-MD5", base64.StdEncoding.EncodeToString(bad[:]))
	if err := verifyResponseDigest(context.Background(), path, header); !errors.Is(err, ErrURLChecksumMismatch) {
		t.Fatalf("mismatch error = %v", err)
	}
	if err := verifyResponseDigest(context.Background(), path, http.Header{}); err != nil {
		t.Fatalf("no checksum must pass: %v", err)
	}
}

func TestURLDownloaderRejectsChecksumMismatch(t *testing.T) {
	payload := []byte("checked payload bytes")
	for _, tc := range []struct {
		name    string
		payload []byte
		wantErr bool
	}{
		{name: "match", payload: payload},
		{name: "mismatch", payload: []byte("tampered payload byte"), wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sum := md5.Sum(payload)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Content-Disposition", `attachment; filename="file.bin"`)
				w.Header().Set("Content-MD5", base64.StdEncoding.EncodeToString(sum[:]))
				_, _ = w.Write(tc.payload)
			}))
			defer server.Close()
			d := testURLDownloader()
			d.DisableAria2c = true
			d.dialOverride = localURLDialer(t, server.Listener)
			d.freeSpaceOverride = func(string) (uint64, error) { return 1 << 40, nil }
			stagingDir := t.TempDir()
			result, err := d.Download(context.Background(), testServerURL(t, server, "checksum.test")+"/file.bin", stagingDir, nil)
			if tc.wantErr {
				if !errors.Is(err, ErrURLChecksumMismatch) {
					t.Fatalf("error = %v, want checksum mismatch", err)
				}
				entries, _ := os.ReadDir(stagingDir)
				if len(entries) != 0 {
					t.Fatalf("a rejected download left %d staging entries", len(entries))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(filepath.Dir(result.Path))
			if result.Size != int64(len(payload)) {
				t.Fatalf("size = %d", result.Size)
			}
		})
	}
}

func TestURLImportRateLimitPacesDownloads(t *testing.T) {
	defer SetURLImportRateLimit(0)
	SetURLImportRateLimit(1)
	if got := URLImportRateLimit(); got != urlImportMinRateLimit {
		t.Fatalf("tiny limit = %d, want floor %d", got, urlImportMinRateLimit)
	}
	SetURLImportRateLimit(256 << 10)
	urlImportBucket.mu.Lock()
	urlImportBucket.next = time.Time{}
	urlImportBucket.mu.Unlock()
	start := time.Now()
	// One second of burst is free; the next 128 KiB take about half a second.
	for i := 0; i < 3; i++ {
		if err := waitURLImportRate(context.Background(), 128<<10); err != nil {
			t.Fatal(err)
		}
	}
	if elapsed := time.Since(start); elapsed < 300*time.Millisecond {
		t.Fatalf("rate limit did not pace downloads (elapsed %v)", elapsed)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitURLImportRate(ctx, 1<<20); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled wait error = %v", err)
	}
	if timeout := rateLimitedTimeout(time.Minute, 1<<30); timeout <= time.Minute {
		t.Fatalf("a capped download must get a longer deadline, got %v", timeout)
	}
	SetURLImportRateLimit(0)
	if err := waitURLImportRate(context.Background(), 1<<30); err != nil {
		t.Fatal(err)
	}
	if timeout := rateLimitedTimeout(time.Minute, 1<<30); timeout != time.Minute {
		t.Fatalf("uncapped deadline = %v", timeout)
	}
}

func TestURLToolRateLimitSharesTheCap(t *testing.T) {
	defer SetURLImportRateLimit(0)
	SetURLImportRateLimit(4 << 20)
	first, releaseFirst := urlToolRateLimit()
	second, releaseSecond := urlToolRateLimit()
	releaseFirst()
	releaseFirst()
	releaseSecond()
	if first != 4<<20 || second != 2<<20 {
		t.Fatalf("shares = %d, %d; want full then half", first, second)
	}
	if running := urlImportToolRunning.Load(); running != 0 {
		t.Fatalf("running tools = %d after release", running)
	}
}

func TestYouTubeListURLRecognisesPlaylistsAndChannels(t *testing.T) {
	cases := map[string]string{
		"https://www.youtube.com/playlist?list=PL1234567890":      "https://www.youtube.com/playlist?list=PL1234567890",
		"https://m.youtube.com/playlist?list=PLabc_-x":            "https://www.youtube.com/playlist?list=PLabc_-x",
		"https://www.youtube.com/@SomeCreator":                    "https://www.youtube.com/@SomeCreator/videos",
		"https://www.youtube.com/@SomeCreator/shorts":             "https://www.youtube.com/@SomeCreator/shorts",
		"https://www.youtube.com/@SomeCreator/featured":           "https://www.youtube.com/@SomeCreator/videos",
		"https://youtube.com/channel/UCabcdefghijklmnop/":         "https://www.youtube.com/channel/UCabcdefghijklmnop/videos",
		"https://www.youtube.com/c/Name/streams":                  "https://www.youtube.com/c/Name/streams",
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=PL1234": "",
		"https://www.youtube.com/playlist?list=bad%20id":          "",
		"https://www.youtube.com/@SomeCreator/community":          "",
		"https://example.com/playlist?list=PL1234567890":          "",
	}
	for raw, want := range cases {
		parsed, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := youtubeListURL(parsed)
		if got != want || ok != (want != "") {
			t.Errorf("youtubeListURL(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}

func TestParseYouTubeFlatPlaylist(t *testing.T) {
	entries := []string{
		`{"_type":"url","id":"aaaaaaaaaaa","title":"First","duration":61}`,
		`{"_type":"url","id":"aaaaaaaaaaa","title":"Duplicate"}`,
		`{"_type":"url","id":"bbbbbbbbbbb","title":"[Private video]"}`,
		`{"_type":"url","id":"bad"}`,
		`{"_type":"url","id":"ccccccccccc","title":""}`,
	}
	raw := `{"title":"My list","playlist_count":5,"entries":[` + strings.Join(entries, ",") + `]}`
	playlist, err := parseYouTubeFlatPlaylist([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if playlist.Title != "My list" || playlist.Total != 5 || playlist.Truncated || len(playlist.Entries) != 2 {
		t.Fatalf("playlist = %+v", playlist)
	}
	if playlist.Entries[0].URL != "https://www.youtube.com/watch?v=aaaaaaaaaaa" || playlist.Entries[0].DurationSeconds != 61 {
		t.Fatalf("first entry = %+v", playlist.Entries[0])
	}
	if playlist.Entries[1].Title != "ccccccccccc" {
		t.Fatalf("untitled entry should use its id, got %+v", playlist.Entries[1])
	}

	many := make([]string, 0, 60)
	for i := 0; i < 60; i++ {
		id := strings.Repeat(string(rune('a'+i%26)), 10) + string(rune('A'+i/26))
		many = append(many, `{"_type":"url","id":"`+id+`","title":"v"}`)
	}
	playlist, err = parseYouTubeFlatPlaylist([]byte(`{"title":"Big","entries":[` + strings.Join(many, ",") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(playlist.Entries) != urlPlaylistMaxEntries || !playlist.Truncated {
		t.Fatalf("big playlist entries=%d truncated=%v", len(playlist.Entries), playlist.Truncated)
	}

	if _, err := parseYouTubeFlatPlaylist([]byte(`{"title":"Empty","entries":[]}`)); !errors.Is(err, ErrURLMediaUnavailable) {
		t.Fatalf("empty playlist error = %v", err)
	}
}

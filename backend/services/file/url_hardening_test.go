package file

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"TDrive/backend/mountpath"
)

// hardenedTestDownloader routes every validated dial to server and pins free
// space so the matrix never depends on the runner's disk.
func hardenedTestDownloader(t *testing.T, listeners ...net.Listener) *URLDownloader {
	t.Helper()
	d := testURLDownloader()
	d.dialOverride = localURLDialer(t, listeners...)
	d.freeSpaceOverride = func(string) (uint64, error) { return 1 << 40, nil }
	d.DisableAria2c = true
	return d
}

func requireEmptyStaging(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Fatalf("staging directory not cleaned: %v", names)
	}
}

// TestURLDownloaderMisbehavingServerMatrix drives Download against servers
// that lie about lengths, stall, loop, or send fragments, and requires a
// clean error with no staged leftovers (or a correct file when legitimate).
func TestURLDownloaderMisbehavingServerMatrix(t *testing.T) {
	payload := strings.Repeat("0123456789abcdef", 64) // 1 KiB, not HTML
	cases := []struct {
		name    string
		handler http.HandlerFunc
		setup   func(*URLDownloader)
		wantErr error
		wantOK  string
	}{
		{
			name: "body shorter than Content-Length without validator",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", "4096")
				_, _ = w.Write([]byte(payload[:100]))
			},
		},
		{
			name: "206 fragment to a plain GET",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Range", "bytes 100-199/1024")
				w.Header().Set("Content-Length", "100")
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write([]byte(payload[100:200]))
			},
			wantErr: ErrURLDownloadPartialResponse,
		},
		{
			name: "206 without Content-Range",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write([]byte(payload))
			},
			wantErr: ErrURLDownloadPartialResponse,
		},
		{
			name: "206 covering the whole file",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Range", "bytes 0-1023/1024")
				w.Header().Set("Content-Length", "1024")
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write([]byte(payload))
			},
			wantOK: payload,
		},
		{
			name: "endless chunked body",
			handler: func(w http.ResponseWriter, r *http.Request) {
				flusher, _ := w.(http.Flusher)
				chunk := []byte(payload)
				for r.Context().Err() == nil {
					if _, err := w.Write(chunk); err != nil {
						return
					}
					flusher.Flush()
				}
			},
			setup:   func(d *URLDownloader) { d.MaxBytes = 256 << 10 },
			wantErr: ErrURLDownloadTooLarge,
		},
		{
			name: "Content-Length above the limit",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", "999999")
				_, _ = w.Write([]byte(payload))
			},
			setup:   func(d *URLDownloader) { d.MaxBytes = 4096 },
			wantErr: ErrURLDownloadTooLarge,
		},
		{
			name: "slow response headers",
			handler: func(w http.ResponseWriter, r *http.Request) {
				select {
				case <-time.After(2 * time.Second):
				case <-r.Context().Done():
				}
			},
			setup:   func(d *URLDownloader) { d.HeaderTimeout = 150 * time.Millisecond },
			wantErr: ErrURLDownloadTimeout,
		},
		{
			name: "body stalls after the first bytes",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Length", "4096")
				_, _ = w.Write([]byte(payload))
				w.(http.Flusher).Flush()
				select {
				case <-time.After(3 * time.Second):
				case <-r.Context().Done():
				}
			},
			setup:   func(d *URLDownloader) { d.IdleTimeout = 200 * time.Millisecond },
			wantErr: ErrURLDownloadTimeout,
		},
		{
			name: "redirect to file scheme",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
			},
			wantErr: ErrURLDownloadBlocked,
		},
		{
			name: "redirect to cloud metadata",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
			},
			wantErr: ErrURLDownloadBlocked,
		},
		{
			name: "redirect to inet_aton loopback",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "http://2130706433/", http.StatusFound)
			},
			wantErr: ErrURLDownloadBlocked,
		},
		{
			name: "redirect loop",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, r.URL.Path+"x", http.StatusFound)
			},
			wantErr: ErrURLDownloadTooManyRedirects,
		},
		{
			name: "HTML disguised as a binary",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Content-Disposition", `attachment; filename="setup.bin"`)
				_, _ = w.Write([]byte("<!DOCTYPE html><html><body>login</body></html>"))
			},
			wantErr: ErrURLDownloadNotDirectFile,
		},
		{
			name:    "204 No Content",
			handler: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) },
		},
		{
			name: "server error",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "boom", http.StatusInternalServerError)
			},
		},
		{
			name: "path traversal in Content-Disposition",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Disposition", `attachment; filename="..\\..\\Windows\\System32\\evil.dll"`)
				_, _ = w.Write([]byte(payload))
			},
			wantOK: payload,
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(tc.handler)
			defer server.Close()
			d := hardenedTestDownloader(t, server.Listener)
			if tc.setup != nil {
				tc.setup(d)
			}
			dir := t.TempDir()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			result, err := d.Download(ctx, testServerURL(t, server, "files.example")+"/dl/file", dir, nil)
			if tc.wantOK != "" {
				if err != nil {
					t.Fatalf("Download error = %v, want success", err)
				}
				data, readErr := os.ReadFile(result.Path)
				if readErr != nil || string(data) != tc.wantOK {
					t.Fatalf("staged content mismatch (err %v, %d bytes)", readErr, len(data))
				}
				if strings.ContainsAny(result.Name, `/\:`) || strings.Contains(result.Name, "..") {
					t.Fatalf("unsafe staged name %q", result.Name)
				}
				return
			}
			if err == nil {
				t.Fatalf("Download succeeded with %+v, want an error", result)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("Download error = %v, want %v", err, tc.wantErr)
			}
			if result.Path != "" {
				t.Fatalf("failed download returned path %q", result.Path)
			}
			requireEmptyStaging(t, dir)
		})
	}
}

// rawHTTPServer answers every connection with fixed bytes, for responses the
// net/http server refuses to produce.
func rawHTTPServer(t *testing.T, response string) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	t.Cleanup(func() {
		_ = listener.Close()
		wg.Wait()
	})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				reader := bufio.NewReader(conn)
				for {
					line, readErr := reader.ReadString('\n')
					if readErr != nil || line == "\r\n" {
						break
					}
				}
				_, _ = conn.Write([]byte(response))
			}()
		}
	}()
	return listener
}

func TestURLDownloaderRejectsMalformedRawResponses(t *testing.T) {
	cases := map[string]string{
		"conflicting Content-Length":  "HTTP/1.1 200 OK\r\nContent-Length: 5\r\nContent-Length: 9\r\n\r\nhello",
		"negative Content-Length":     "HTTP/1.1 200 OK\r\nContent-Length: -5\r\n\r\nhello",
		"malformed chunk size":        "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\nzz\r\nhello\r\n0\r\n\r\n",
		"truncated chunked body":      "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n400\r\n" + strings.Repeat("x", 600),
		"garbage status line":         "HTTQ/9 OK\r\n\r\nhello",
		"header without a colon":      "HTTP/1.1 200 OK\r\nBroken header\r\nContent-Length: 5\r\n\r\nhello",
		"truncated fixed-length body": "HTTP/1.1 200 OK\r\nContent-Length: 2048\r\nConnection: close\r\n\r\n" + strings.Repeat("y", 700),
	}
	for name, raw := range cases {
		raw := raw
		t.Run(name, func(t *testing.T) {
			listener := rawHTTPServer(t, raw)
			d := hardenedTestDownloader(t, listener)
			_, port, _ := net.SplitHostPort(listener.Addr().String())
			dir := t.TempDir()
			result, err := d.Download(context.Background(), "http://raw.example:"+port+"/f.bin", dir, nil)
			if err == nil {
				t.Fatalf("Download accepted malformed response: %+v", result)
			}
			requireEmptyStaging(t, dir)
		})
	}
}

type countingURLResolver struct {
	mu      sync.Mutex
	answers map[string][][]netip.Addr
	calls   map[string]int
}

func (r *countingURLResolver) LookupNetIP(_ context.Context, _ string, host string) ([]netip.Addr, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	host = strings.ToLower(host)
	sequence := r.answers[host]
	if len(sequence) == 0 {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}
	index := r.calls[host]
	r.calls[host] = index + 1
	if index >= len(sequence) {
		index = len(sequence) - 1
	}
	return sequence[index], nil
}

// TestURLDownloaderSSRFBypassMatrix covers address spellings and resolver
// tricks that have bypassed SSRF filters elsewhere. None may reach a dial.
func TestURLDownloaderSSRFBypassMatrix(t *testing.T) {
	public := netip.MustParseAddr("8.8.8.8")
	resolver := &countingURLResolver{
		calls: map[string]int{},
		answers: map[string][][]netip.Addr{
			"metadata.google.internal": {{netip.MustParseAddr("169.254.169.254")}},
			"mixed.example":            {{public, netip.MustParseAddr("10.0.0.7")}},
			"v6loop.example":           {{netip.MustParseAddr("::1")}},
			"mapped.example":           {{netip.MustParseAddr("::ffff:192.168.1.1")}},
			"empty.example":            {{}},
			"nat64.example":            {{netip.MustParseAddr("64:ff9b::a00:1")}},
			"teredo.example":           {{netip.MustParseAddr("2001:0:4136:e378:8000:63bf:3fff:fdd2")}},
		},
	}
	urls := []string{
		"http://127.1/x",
		"http://2130706433/x",
		"http://0x7f000001/x",
		"http://0x7f.0.0.1/x",
		"http://017700000001/x",
		"http://0177.0.0.1/x",
		"http://10.1/x",
		"http://[::ffff:127.0.0.1]/x",
		"http://[::ffff:7f00:1]/x",
		"http://[::127.0.0.1]/x",
		"http://[0:0:0:0:0:ffff:a9fe:a9fe]/x",
		"http://[fe80::1%25eth0]/x",
		"http://[64:ff9b::a00:1]/x",
		"http://[2002:7f00:1::]/x",
		"http://[fd00:ec2::254]/latest",
		"http://[::]/x",
		"http://0.0.0.0/x",
		"http://169.254.169.254/latest/meta-data",
		"http://100.100.100.200/latest",
		"http://168.63.129.16/machine",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://mixed.example/x",
		"http://v6loop.example/x",
		"http://mapped.example/x",
		"http://empty.example/x",
		"http://nat64.example/x",
		"http://teredo.example/x",
		"http://localhost/x",
		"http://user:pass@8.8.8.8/x",
		"http://8.8.8.8:0/x",
		"http://8.8.8.8:65536/x",
		"gopher://8.8.8.8/x",
		"file:///etc/passwd",
	}
	var dials atomic.Int32
	d := testURLDownloader()
	d.Resolver = resolver
	d.freeSpaceOverride = func(string) (uint64, error) { return 1 << 40, nil }
	d.dialOverride = func(context.Context, string, string) (net.Conn, error) {
		dials.Add(1)
		return nil, errors.New("test dial must not happen")
	}
	for _, raw := range urls {
		raw := raw
		t.Run(raw, func(t *testing.T) {
			before := dials.Load()
			dir := t.TempDir()
			if _, err := d.Download(context.Background(), raw, dir, nil); err == nil {
				t.Fatalf("Download(%q) succeeded", raw)
			} else if !errors.Is(err, ErrURLDownloadBlocked) && !errors.Is(err, ErrURLDownloadInvalid) {
				t.Fatalf("Download(%q) error = %v, want blocked or invalid", raw, err)
			}
			preflight := d.Resolve(context.Background(), raw)
			switch preflight.State {
			case URLImportPreflightUnsafe, URLImportPreflightInvalid, URLImportPreflightUnsupportedScheme:
			default:
				t.Fatalf("Resolve(%q) state = %q, want unsafe/invalid", raw, preflight.State)
			}
			if dials.Load() != before {
				t.Fatalf("%q reached the dialer", raw)
			}
			requireEmptyStaging(t, dir)
		})
	}
}

// TestURLDownloaderDNSRebindingBetweenPreflightAndDownload resolves to a
// public address for the preflight and to loopback for the download.
func TestURLDownloaderDNSRebindingBetweenPreflightAndDownload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "4")
		_, _ = w.Write([]byte("data"))
	}))
	defer server.Close()
	d := hardenedTestDownloader(t, server.Listener)
	d.Resolver = &countingURLResolver{calls: map[string]int{}, answers: map[string][][]netip.Addr{
		"rebind.example": {{netip.MustParseAddr("8.8.8.8")}, {netip.MustParseAddr("127.0.0.1")}},
	}}
	target := testServerURL(t, server, "rebind.example") + "/f.bin"
	if preflight := d.Resolve(context.Background(), target); preflight.State != URLImportPreflightValid {
		t.Fatalf("preflight = %+v, want valid on the public answer", preflight)
	}
	dir := t.TempDir()
	if _, err := d.Download(context.Background(), target, dir, nil); !errors.Is(err, ErrURLDownloadBlocked) {
		t.Fatalf("Download after rebinding error = %v, want blocked", err)
	}
	requireEmptyStaging(t, dir)
}

func TestNumericLookingHost(t *testing.T) {
	for host, want := range map[string]bool{
		"127.1": true, "2130706433": true, "0x7f000001": true, "0x7f.1": true, "1.2.3.0x4": true,
		"017700000001": true, "example.123": true, "127.1.": true,
		"8.8.8.8": false, "::1": false, "example.com": false, "123.example.com": false,
		"0xdeadbeef.example": false, "a0x1": false, "": false, "xn--80ak6aa92e.com": false,
	} {
		if got := numericLookingHost(host); got != want {
			t.Errorf("numericLookingHost(%q) = %v, want %v", host, got, want)
		}
	}
}

// requireSafeFilename is the invariant every staged or displayed name holds.
func requireSafeFilename(t *testing.T, input, got string) {
	t.Helper()
	if got == "" {
		return
	}
	if !utf8.ValidString(got) {
		t.Fatalf("%q -> invalid UTF-8 %q", input, got)
	}
	if len(got) > 180 {
		t.Fatalf("%q -> %d bytes, want <= 180", input, len(got))
	}
	if got == "." || got == ".." || strings.HasSuffix(got, ".") || strings.HasSuffix(got, " ") || strings.HasPrefix(got, " ") {
		t.Fatalf("%q -> unsafe edges %q", input, got)
	}
	if strings.ContainsAny(got, "/\\:<>\"|?*\u200b\u2060\ufeff\u00ad") {
		t.Fatalf("%q -> reserved character in %q", input, got)
	}
	for _, r := range got {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || unicode.In(r, unicode.Zl, unicode.Zp) {
			t.Fatalf("%q -> control/bidi rune %U in %q", input, r, got)
		}
	}
	stem := got
	if dot := strings.IndexByte(stem, '.'); dot >= 0 {
		stem = stem[:dot]
	}
	if mountpath.IsWindowsReservedComponent(strings.TrimRight(strings.TrimSpace(stem), ". ")) {
		t.Fatalf("%q -> Windows reserved name %q", input, got)
	}
}

func TestURLDownloadFilenameHostileNames(t *testing.T) {
	source := mustParseURL(t, "https://files.example/download/fallback.bin")
	cases := map[string]string{
		`attachment; filename*=UTF-8''..%5C..%5CWindows%5CSystem32%5Cevil.dll`: "evil.dll",
		`attachment; filename*=UTF-8''%E2%80%AEfdp.exe`:                        "fdp.exe",
		`attachment; filename="CON.txt"`:                                       "_CON.txt",
		`attachment; filename="aux.tar.gz"`:                                    "_aux.tar.gz",
		`attachment; filename="nul"`:                                           "_nul",
		`attachment; filename="report.pdf   ..."`:                              "report.pdf",
		`attachment; filename="file:stream.txt"`:                               "filestream.txt",
		`attachment; filename*=UTF-8''in%E2%80%8Bvoice%C2%AD.pdf`:              "invoice.pdf",
		`attachment; filename*=UTF-8''line%E2%80%A8break.txt`:                  "linebreak.txt",
		`attachment; filename=".."`:                                            "fallback.bin",
		`attachment; filename="   "`:                                           "fallback.bin",
		`attachment; filename*=UTF-8''%FF%FE.bin`:                              "",
		`attachment; filename="a<b>c|d?e*f.txt"`:                               "a_b_c_d_e_f.txt",
		`inline; filename="/etc/shadow"`:                                       "shadow",
		`attachment; filename="` + strings.Repeat("😀", 80) + `.mp4"`:           "",
	}
	for disposition, want := range cases {
		got := safeURLDownloadFilename(disposition, source)
		requireSafeFilename(t, disposition, got)
		if want != "" && got != want {
			t.Errorf("safeURLDownloadFilename(%q) = %q, want %q", disposition, got, want)
		}
		if strings.Contains(disposition, "😀") && !strings.HasSuffix(got, ".mp4") {
			t.Errorf("long emoji name lost its extension: %q", got)
		}
	}
	// A URL with no usable path is named after the host instead of failing.
	if got := safeURLDownloadFilename("", mustParseURL(t, "https://cdn.example/?id=7")); got != "cdn.example" {
		t.Errorf("root URL name = %q, want cdn.example", got)
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

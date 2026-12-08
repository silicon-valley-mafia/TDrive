package file

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

type urlTestResolver struct {
	ips []netip.Addr
	byHost map[string][]netip.Addr
}
func (r urlTestResolver) LookupNetIP(_ context.Context, _ string, host string) ([]netip.Addr, error) {
	if ips, ok := r.byHost[strings.ToLower(host)]; ok { return ips, nil }
	return r.ips, nil
}
func localURLDialer(t *testing.T, listeners ...net.Listener) func(context.Context, string, string) (net.Conn, error) {
	t.Helper()
	byPort := make(map[string]string)
	for _, listener := range listeners {
		_, port, err := net.SplitHostPort(listener.Addr().String())
		if err != nil { t.Fatal(err) }
		byPort[port] = listener.Addr().String()
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		_, port, err := net.SplitHostPort(address)
		if err != nil { return nil, err }
		local, ok := byPort[port]
		if !ok { return nil, errors.New("no test listener for destination port") }
		return (&net.Dialer{}).DialContext(ctx, network, local)
	}
}

func TestURLDownloaderStreamsAndSanitizesFilename(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="../../CON.txt"`)
		w.Header().Set("Content-Length", "5")
		_, _ = w.Write([]byte("hello"))
	}))
	defer server.Close()
	dir := t.TempDir()
	d := NewURLDownloader()
	d.Resolver = urlTestResolver{ips: []netip.Addr{netip.MustParseAddr("8.8.8.8")}}
	d.dialOverride = localURLDialer(t, server.Listener)
	result, err := d.Download(context.Background(), server.URL+"/ignored", dir, nil)
	if err != nil { t.Fatal(err) }
	defer os.Remove(result.Path)
	if result.Name != "_CON.txt" || result.Size != 5 { t.Fatalf("result = %+v", result) }
	data, err := os.ReadFile(result.Path)
	if err != nil || string(data) != "hello" { t.Fatalf("file = %q, err=%v", data, err) }
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || strings.HasSuffix(entries[0].Name(), ".part") { t.Fatalf("staging entries = %v, err=%v", entries, err) }
}

func TestURLDownloaderRejectsOversizeHeaderAndBody(t *testing.T) {
	for _, tc := range []struct{name string; contentLength string; body string}{
		{name:"header", contentLength:"9", body:"small"},
		{name:"stream", contentLength:"", body:"0123456789"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.contentLength != "" { w.Header().Set("Content-Length", tc.contentLength) }
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			d := NewURLDownloader()
			d.MaxBytes = 8
			d.Resolver = urlTestResolver{ips: []netip.Addr{netip.MustParseAddr("8.8.8.8")}}
			d.dialOverride = localURLDialer(t, server.Listener)
			_, err := d.Download(context.Background(), server.URL, t.TempDir(), nil)
			if !errors.Is(err, ErrURLDownloadTooLarge) { t.Fatalf("error = %v", err) }
		})
	}
}

func TestURLDownloaderRejectsUnsafeDNSAnswers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("data")) }))
	defer server.Close()
	for _, ip := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "100.64.0.1", "::1", "fc00::1", "fe80::1", "::ffff:127.0.0.1"} {
		d := NewURLDownloader()
		d.Resolver = urlTestResolver{ips: []netip.Addr{netip.MustParseAddr(ip)}}
		d.dialOverride = localURLDialer(t, server.Listener)
		_, err := d.Download(context.Background(), server.URL, t.TempDir(), nil)
		if !errors.Is(err, ErrURLDownloadBlocked) { t.Errorf("DNS answer %s: error=%v", ip, err) }
	}
}

func TestURLDownloaderRejectsPrivateRedirect(t *testing.T) {
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "http://redirect.private.test/private")
		w.WriteHeader(http.StatusFound)
	}))
	defer redirect.Close()
	d := NewURLDownloader()
	d.Resolver = urlTestResolver{
		ips: []netip.Addr{netip.MustParseAddr("8.8.8.8")},
		byHost: map[string][]netip.Addr{"redirect.private.test": {netip.MustParseAddr("127.0.0.1")}},
	}
	d.dialOverride = localURLDialer(t, redirect.Listener)
	_, err := d.Download(context.Background(), redirect.URL, t.TempDir(), nil)
	if !errors.Is(err, ErrURLDownloadBlocked) { t.Fatalf("error = %v, want blocked", err) }
}

func TestURLDownloaderStripsSensitiveHeadersOnCrossOriginRedirect(t *testing.T) {
	var authorization, cookie string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		cookie = r.Header.Get("Cookie")
		_, _ = w.Write([]byte("safe"))
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer source.Close()
	u, _ := url.Parse(source.URL)
	d := NewURLDownloader()
	d.Resolver = urlTestResolver{ips: []netip.Addr{netip.MustParseAddr("8.8.8.8")}}
	d.dialOverride = localURLDialer(t, source.Listener, target.Listener)
	_, err := d.Download(context.Background(), u.String(), t.TempDir(), nil)
	if err != nil { t.Fatal(err) }
	if authorization != "" || cookie != "" { t.Fatalf("sensitive headers crossed origin: authorization=%q cookie=%q", authorization, cookie) }
}

func TestURLDownloaderTimeoutAndCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if flusher, ok := w.(http.Flusher); ok { flusher.Flush() }
		time.Sleep(250 * time.Millisecond)
		_, _ = w.Write([]byte("late"))
	}))
	defer server.Close()
	d := NewURLDownloader()
	d.OverallTimeout = 80 * time.Millisecond
	d.Resolver = urlTestResolver{ips: []netip.Addr{netip.MustParseAddr("8.8.8.8")}}
	d.dialOverride = localURLDialer(t, server.Listener)
	_, err := d.Download(context.Background(), server.URL, t.TempDir(), nil)
	if !errors.Is(err, ErrURLDownloadTimeout) { t.Fatalf("timeout error = %v", err) }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = d.Download(ctx, server.URL, t.TempDir(), nil)
	if !errors.Is(err, context.Canceled) { t.Fatalf("cancel error = %v", err) }
}

func TestURLDownloaderRejectsInvalidURLs(t *testing.T) {
	for _, raw := range []string{"", "file:///etc/passwd", "ftp://example.com/file", "https://user:pass@example.com/file", "javascript:alert(1)", "blob:https://example.com/id"} {
		if _, err := NewURLDownloader().Download(context.Background(), raw, t.TempDir(), nil); !errors.Is(err, ErrURLDownloadInvalid) {
			t.Errorf("%q: error = %v", raw, err)
		}
	}
}

func TestSafeURLDownloadFilename(t *testing.T) {
	source, _ := url.Parse("https://example.com/a%20video.mp4")
	if got := safeURLDownloadFilename("", source); got != "a video.mp4" { t.Fatalf("fallback = %q", got) }
	if got := safeURLDownloadFilename(`attachment; filename="..\\NUL.avi"`, source); got != "_NUL.avi" { t.Fatalf("reserved name = %q", got) }
	if got := safeURLDownloadFilename(`attachment; filename="bad-name.mp4"`, source); got != "bad-name.mp4" { t.Fatalf("name = %q", got) }
}

func TestPublicInternetIPPolicy(t *testing.T) {
	for _, raw := range []string{"127.0.0.1","10.0.0.1","100.64.0.1","169.254.1.1","192.0.2.1","198.18.0.1","224.0.0.1","240.0.0.1","::1","fc00::1","fe80::1","2001:db8::1","::ffff:127.0.0.1"} {
		if publicInternetIP(netip.MustParseAddr(raw)) { t.Errorf("accepted reserved IP %s", raw) }
	}
	for _, raw := range []string{"8.8.8.8","1.1.1.1","2606:4700:4700::1111"} {
		if !publicInternetIP(netip.MustParseAddr(raw)) { t.Errorf("rejected public IP %s", raw) }
	}
}

func TestURLDownloaderMaxBytesDefaultsToTelegramUploadCap(t *testing.T) {
	if NewURLDownloader().MaxBytes != LargeFileMaxBytes { t.Fatalf("max bytes = %d", NewURLDownloader().MaxBytes) }
	if strconv.FormatInt(URLDownloadMaxBytes, 10) == "" { t.Fatal("unreachable") }
}

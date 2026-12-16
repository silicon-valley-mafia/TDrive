package file

import (
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func FuzzSanitizeURLDownloadFilename(f *testing.F) {
	for _, seed := range []string{
		"", ".", "..", "CON", "con.txt", "a/b\\c", "name.", "name ", "\u202eexe.pdf",
		"in\u200bvoice", strings.Repeat("ü", 200) + ".mkv", strings.Repeat("a", 179) + ".x",
		"x." + strings.Repeat("e", 300), "\xff\xfe", "COM1.tar.gz", "  . . ", "file:alt",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, name string) {
		got := sanitizeURLDownloadFilename(name)
		requireSafeFilename(t, name, got)
		if got != "" {
			if again := sanitizeURLDownloadFilename(got); again != got {
				t.Fatalf("not idempotent: %q -> %q -> %q", name, got, again)
			}
		}
	})
}

func FuzzSafeURLDownloadFilename(f *testing.F) {
	f.Add(`attachment; filename="a.txt"`, "/dir/b.bin")
	f.Add(`attachment; filename*=UTF-8''%E2%80%AEx.exe`, "/")
	f.Add(`inline; filename="..\\..\\x"`, "/..")
	f.Add("", "/%2e%2e/")
	f.Fuzz(func(t *testing.T, disposition, urlPath string) {
		source := &url.URL{Scheme: "https", Host: "files.example", Path: urlPath}
		got := safeURLDownloadFilename(disposition, source)
		requireSafeFilename(t, disposition+" | "+urlPath, got)
	})
}

func FuzzParseContentRange(f *testing.F) {
	for _, seed := range []string{"bytes 0-0/1", "bytes 5-9/10", "bytes */10", "bytes 9-5/10", "BYTES 0-1/-1", "bytes 0-9223372036854775807/9223372036854775807", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, header string) {
		start, end, total, ok := parseContentRange(header)
		if ok && (start < 0 || end < start || total <= end) {
			t.Fatalf("parseContentRange(%q) = %d-%d/%d accepted", header, start, end, total)
		}
	})
}

func FuzzValidDirectURL(f *testing.F) {
	for _, seed := range []string{
		"https://example.com/a", "http://127.0.0.1/", "http://[::ffff:10.0.0.1]/", "http://2130706433/",
		"http://0x7f.1/", "https://user@example.com/", "http://example.com:99999/", "http://[fe80::1%25en0]/",
		"http://exa\\mple.com/", "javascript:alert(1)", "http://[64:ff9b::7f00:1]/",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		parsed, err := url.Parse(raw)
		if err != nil {
			return
		}
		if !validDirectURL(parsed) {
			return
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			t.Fatalf("%q accepted with scheme %q", raw, parsed.Scheme)
		}
		host := parsed.Hostname()
		if host == "" || parsed.User != nil {
			t.Fatalf("%q accepted without host or with credentials", raw)
		}
		if ip, ipErr := netip.ParseAddr(strings.Trim(host, "[]")); ipErr == nil && !publicInternetIP(ip) {
			t.Fatalf("%q accepted a non-public literal %s", raw, ip)
		}
		if numericLookingHost(host) {
			t.Fatalf("%q accepted an inet_aton-style host", raw)
		}
		// Classifiers run on every accepted URL and must never panic.
		_, _, _ = archiveURLKind(parsed)
		_, _ = youtubeListURL(parsed)
		_, _ = platformURLKind(parsed)
	})
}

func FuzzPublicInternetIP(f *testing.F) {
	f.Add([]byte{8, 8, 8, 8})
	f.Add([]byte{127, 0, 0, 1})
	f.Add(netip.MustParseAddr("::ffff:10.0.0.1").AsSlice())
	f.Add(netip.MustParseAddr("64:ff9b::a9fe:a9fe").AsSlice())
	f.Add(netip.MustParseAddr("2606:4700::1111").AsSlice())
	f.Fuzz(func(t *testing.T, raw []byte) {
		ip, ok := netip.AddrFromSlice(raw)
		if !ok || !publicInternetIP(ip) {
			return
		}
		unmapped := ip.Unmap()
		if unmapped.IsLoopback() || unmapped.IsPrivate() || unmapped.IsLinkLocalUnicast() || unmapped.IsMulticast() || unmapped.IsUnspecified() {
			t.Fatalf("%s treated as public", ip)
		}
		if ip.Is4In6() && !publicInternetIP(unmapped) {
			t.Fatalf("mapped %s public but %s not", ip, unmapped)
		}
		for _, blocked := range []string{"169.254.0.0/16", "100.64.0.0/10", "fc00::/7", "fe80::/10", "2002::/16", "::/96"} {
			if netip.MustParsePrefix(blocked).Contains(unmapped) {
				t.Fatalf("%s in %s treated as public", ip, blocked)
			}
		}
	})
}

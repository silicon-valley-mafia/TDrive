package app

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestURLFailureNameDoesNotExposeSignedQuery(t *testing.T) {
	got := urlFailureName("https://cdn.example.test/media%20clip.mp4?token=secret&expires=123")
	if got != "media clip.mp4" {
		t.Fatalf("filename = %q, want sanitized path basename", got)
	}
}

func TestURLFailureNameHandlesInvalidAndRootURLs(t *testing.T) {
	for _, raw := range []string{"http://[::1", "https://cdn.example.test/"} {
		got := urlFailureName(raw)
		if got == "" || got == raw {
			t.Errorf("urlFailureName(%q) = %q", raw, got)
		}
	}
}

func TestURLFailureNameBoundsUnicodeWithoutBreakingUTF8(t *testing.T) {
	raw := "https://cdn.example.test/" + strings.Repeat("é", 100)
	got := urlFailureName(raw)
	if len(got) > 160 {
		t.Fatalf("filename is %d bytes, want at most 160", len(got))
	}
	if !utf8.ValidString(got) {
		t.Fatalf("filename is not valid UTF-8: %q", got)
	}
}

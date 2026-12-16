package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	fileservice "TDrive/backend/services/file"
)

func TestParseImportArgs(t *testing.T) {
	opts, err := parseImportArgs([]string{"-e", "--extract", "--dest=/Inbox", "--preset", "720p", "-k", "https://a.example/x.zip", "https://b.example/y"})
	if err != nil {
		t.Fatal(err)
	}
	if !opts.encrypt || !opts.extract || !opts.keepGoing || opts.dest != "/Inbox" || opts.preset != "720p" || len(opts.urls) != 2 {
		t.Fatalf("parsed %+v", opts)
	}
	for _, bad := range [][]string{
		{},
		{"--dest"},
		{"--preset", "4k", "https://a.example"},
		{"--preset", "100p", "https://a.example"},
		{"--bogus", "https://a.example"},
		{"-"},
	} {
		if _, err := parseImportArgs(bad); err == nil {
			t.Errorf("parseImportArgs(%q) accepted", bad)
		}
	}
	many := make([]string, importCLIMaxURLs+1)
	for index := range many {
		many[index] = "https://a.example/f"
	}
	if _, err := parseImportArgs(many); err == nil {
		t.Error("more than the link cap accepted")
	}
}

func TestChooseImportVariant(t *testing.T) {
	media := fileservice.URLImportMedia{
		DefaultVariant: "v720",
		Variants: []fileservice.URLImportVariant{
			{ID: "v1080", Height: 1080, Size: 900, Available: true},
			{ID: "v720", Height: 720, Size: 500, Available: true},
			{ID: "v360", Height: 360, Size: 100, Available: true},
			{ID: "v2160", Height: 2160, Size: 3000, Available: false},
			{ID: "a128", AudioOnly: true, Bitrate: 128000, Size: 50, Available: true},
			{ID: "a64", AudioOnly: true, Bitrate: 64000, Size: 20, Available: true},
		},
	}
	for preset, want := range map[string]string{"best": "v720", "smallest": "a64", "audio": "a128", "1080p": "v1080", "480p": "v360", "720p": "v720", "144p": "a64"} {
		got, ok := chooseImportVariant(media, preset)
		if !ok || got.ID != want {
			t.Errorf("chooseImportVariant(%q) = %q, %v; want %q", preset, got.ID, ok, want)
		}
	}
	if _, ok := chooseImportVariant(fileservice.URLImportMedia{Variants: []fileservice.URLImportVariant{{ID: "x"}}}, "best"); ok {
		t.Error("unavailable-only media chose a variant")
	}
}

func TestImportResultJSONRedactsLink(t *testing.T) {
	payload, err := json.Marshal(newImportResult("https://user:pw@s3.example/f.bin?X-Amz-Signature=secret"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(payload), "secret") || strings.Contains(string(payload), "pw@") {
		t.Fatalf("import JSON leaked the link: %s", payload)
	}
}

func TestWriteImportJSONFailsWhenAnyLinkFailed(t *testing.T) {
	var out bytes.Buffer
	if err := writeImportJSON(&out, importJSONResult{Results: []importResult{{URL: "https://a.example/x", OK: true}}, Imported: 1}); err != nil {
		t.Fatalf("all links imported: %v", err)
	}
	var success machineEnvelope
	if err := json.Unmarshal(out.Bytes(), &success); err != nil || !success.OK {
		t.Fatalf("full success envelope = %s (%v)", out.Bytes(), err)
	}

	out.Reset()
	partial := importJSONResult{
		Results:  []importResult{{URL: "https://a.example/x", OK: true}, {URL: "https://b.example/y", Error: "not found"}},
		Imported: 1,
		Failed:   1,
	}
	err := writeImportJSON(&out, partial)
	var cliErr *CLIError
	if !errors.As(err, &cliErr) || cliErr.Code != "import_failed" {
		t.Fatalf("partial failure error = %v, want import_failed", err)
	}
	var failure struct {
		OK    bool             `json:"ok"`
		Data  importJSONResult `json:"data"`
		Error commandError     `json:"error"`
	}
	if err := json.Unmarshal(out.Bytes(), &failure); err != nil {
		t.Fatal(err)
	}
	if failure.OK || failure.Data.Failed != 1 || len(failure.Data.Results) != 2 || failure.Error.Code != "import_failed" {
		t.Fatalf("partial failure envelope = %s", out.Bytes())
	}
}

func TestImportDestination(t *testing.T) {
	for _, tc := range []struct {
		raw      string
		explicit bool
		want     string
	}{
		{"", false, ""},
		{"Inbox", false, "Inbox/"},
		{"/Inbox", false, "/Inbox/"},
		{"", true, "/"},
		{"/", true, "/"},
		{"/Inbox", true, "/Inbox/"},
		{" /Inbox/ ", true, "/Inbox/"},
	} {
		got, err := importDestination(tc.raw, tc.explicit)
		if err != nil || got != tc.want {
			t.Errorf("importDestination(%q, %v) = %q, %v; want %q", tc.raw, tc.explicit, got, err, tc.want)
		}
	}
	for _, bad := range []string{"Inbox", "Inbox/Sub", "/a/../b"} {
		_, err := importDestination(bad, true)
		var cliErr *CLIError
		if !errors.As(err, &cliErr) || cliErr.Code != "invalid_argument" {
			t.Errorf("importDestination(%q) with a drive ID = %v, want invalid_argument", bad, err)
		}
	}
}

func TestRedactImportURL(t *testing.T) {
	got := redactImportURL("https://user:pw@s3.example/bucket/f.bin?X-Amz-Signature=secret#frag")
	if strings.Contains(got, "secret") || strings.Contains(got, "pw") || strings.Contains(got, "frag") {
		t.Fatalf("redactImportURL leaked: %q", got)
	}
}

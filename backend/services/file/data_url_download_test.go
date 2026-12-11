package file

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestURLDownloaderStagesDataImageWithGeneratedNameAndBatchAccounting(t *testing.T) {
	content := []byte(strings.Repeat("image-data-", 30_000))
	raw := "data:image/png;base64," + base64.StdEncoding.EncodeToString(content)
	d := testURLDownloader()
	d.freeSpaceOverride = func(string) (uint64, error) { return urlDownloadMinFreeBytes + (2 << 20), nil }
	var charged int64
	d.ConsumeBytes = func(size int64) error {
		charged += size
		return nil
	}
	dir := t.TempDir()
	result, err := d.DownloadDataURI(context.Background(), raw, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(filepath.Dir(result.Path))
	if result.Name != "Dropped image.png" || result.ContentType != "image/png" || result.Size != int64(len(content)) {
		t.Fatalf("result = %+v", result)
	}
	if charged != int64(len(content)) {
		t.Fatalf("charged %d bytes, want %d", charged, len(content))
	}
	if filepath.Base(result.Path) == result.Name || !strings.HasPrefix(filepath.Base(result.Path), "payload-") {
		t.Fatalf("staging path %q must use a generated basename, not %q", result.Path, result.Name)
	}
	got, err := os.ReadFile(result.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Fatal("staged data does not match decoded data URL")
	}
}

func TestURLDownloaderDecodesPercentEncodedVideoDataURL(t *testing.T) {
	d := testURLDownloader()
	d.freeSpaceOverride = func(string) (uint64, error) { return urlDownloadMinFreeBytes + (1 << 20), nil }
	dir := t.TempDir()
	result, err := d.DownloadDataURI(context.Background(), "data:video/mp4,abc+def%20ghi%2Cend", dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(filepath.Dir(result.Path))
	got, err := os.ReadFile(result.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "abc+def ghi,end" {
		t.Fatalf("decoded content = %q", got)
	}
	if result.Name != "Dropped video.mp4" {
		t.Fatalf("display name = %q", result.Name)
	}
}

func TestURLDownloaderRejectsInvalidAndOversizedDataURIs(t *testing.T) {
	d := testURLDownloader()
	dir := t.TempDir()
	cases := []struct {
		name string
		uri  string
		want error
	}{
		{name: "text payload", uri: "data:text/html,hello", want: ErrURLDataURIInvalid},
		{name: "missing separator", uri: "data:image/png;base64", want: ErrURLDataURIInvalid},
		{name: "malformed base64", uri: "data:image/png;base64,%%%%", want: ErrURLDataURIInvalid},
		{name: "malformed percent escape", uri: "data:image/png,%Q0", want: ErrURLDataURIInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := d.DownloadDataURI(context.Background(), tc.uri, dir, nil); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}

	overLimit := "data:image/png;base64," + strings.Repeat("A", base64.StdEncoding.EncodedLen(int(URLDataURIMaxBytes))+1)
	if _, err := d.DownloadDataURI(context.Background(), overLimit, dir, nil); !errors.Is(err, ErrURLDataURITooLarge) {
		t.Fatalf("oversized encoded input error = %v, want %v", err, ErrURLDataURITooLarge)
	}
}

func TestURLDownloaderRemovesPartialDataURIWhenBatchBudgetRejectsChunk(t *testing.T) {
	content := []byte(strings.Repeat("x", 256<<10))
	raw := "data:image/png;base64," + base64.StdEncoding.EncodeToString(content)
	d := testURLDownloader()
	d.freeSpaceOverride = func(string) (uint64, error) { return urlDownloadMinFreeBytes + (1 << 20), nil }
	calls := 0
	batchErr := errors.New("batch quota exhausted")
	d.ConsumeBytes = func(int64) error {
		calls++
		if calls > 1 {
			return batchErr
		}
		return nil
	}
	dir := t.TempDir()
	if _, err := d.DownloadDataURI(context.Background(), raw, dir, nil); !errors.Is(err, batchErr) {
		t.Fatalf("error = %v, want batch quota error", err)
	}
	if calls < 2 {
		t.Fatalf("consume callback calls = %d, want multiple bounded chunks", calls)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("partial staging entries remain: %+v", entries)
	}
}

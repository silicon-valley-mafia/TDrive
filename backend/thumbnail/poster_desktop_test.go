//go:build (darwin && !ios) || (linux && !android) || windows

package thumbnail

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func posterTestJPEG(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	for y := 0; y < 6; y++ {
		for x := 0; x < 8; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 20), G: uint8(y * 30), A: 255})
		}
	}
	if err := jpeg.Encode(&buffer, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func withPosterDecodeSlot(t *testing.T, run func()) {
	t.Helper()
	select {
	case localDecodeSlot <- struct{}{}:
		defer func() { <-localDecodeSlot }()
	case <-t.Context().Done():
		t.Fatal("test context canceled while acquiring poster decode slot")
	}
	run()
}

func TestOpenSinglePosterFrameSkipsEmptyAndNonRegularEntries(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "00-directory"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "01-empty.jpg"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.jpg")
	if err := os.WriteFile(outside, posterTestJPEG(t), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "02-link.jpg")); err != nil {
		t.Logf("file symlink unavailable; continuing without it: %v", err)
	}
	want := filepath.Join(dir, "03-frame.jpg")
	if err := os.WriteFile(want, posterTestJPEG(t), 0o600); err != nil {
		t.Fatal(err)
	}

	frame, err := openSinglePosterFrame(dir)
	if err != nil {
		t.Fatalf("openSinglePosterFrame: %v", err)
	}
	defer frame.Close()
	if got := filepath.Clean(frame.Name()); got != filepath.Clean(want) {
		t.Fatalf("opened frame = %q, want %q", got, want)
	}
	info, err := frame.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		t.Fatalf("opened frame info = %#v, err=%v", info, err)
	}
}

func TestDesktopPosterUsesBudgetedLocalFileDecode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "frame.jpg")
	if err := os.WriteFile(path, posterTestJPEG(t), 0o600); err != nil {
		t.Fatal(err)
	}
	frame, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer frame.Close()

	withPosterDecodeSlot(t, func() {
		poster, err := generateLocalUnderSlot(context.Background(), frame, 320)
		if err != nil {
			t.Fatalf("generateLocalUnderSlot: %v", err)
		}
		if len(poster) < 3 || !bytes.Equal(poster[:3], []byte{0xFF, 0xD8, 0xFF}) {
			t.Fatalf("poster is not a non-empty JPEG: %x", poster[:min(3, len(poster))])
		}
	})
}

func TestDesktopPosterRejectsOversizedFrameBeforeReading(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oversized.jpg")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(localSourceLimit + 1); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	frame, err := openSinglePosterFrame(filepath.Dir(path))
	if err != nil {
		t.Fatalf("open oversized poster frame: %v", err)
	}
	defer frame.Close()
	before, err := frame.Seek(0, 1)
	if err != nil {
		t.Fatal(err)
	}
	withPosterDecodeSlot(t, func() {
		_, err := generateLocalUnderSlot(context.Background(), frame, 320)
		if !errors.Is(err, ErrTooLarge) {
			t.Fatalf("generateLocalUnderSlot error = %v, want ErrTooLarge", err)
		}
	})
	after, err := frame.Seek(0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("oversized frame read advanced offset to %d, want %d", after, before)
	}
}

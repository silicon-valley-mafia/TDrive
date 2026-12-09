package nativeplayer

import (
	"bytes"
	"errors"
	"fmt"
	"image"

	"TDrive/backend/memorylimit"

	// Register the decoders for the formats the seek-thumbnail generator emits.
	_ "image/jpeg"
	_ "image/png"

	xdraw "golang.org/x/image/draw"
)

// overlayBitmap is a decoded, scaled seek-thumbnail ready to be handed to a
// Windows DIB section. Pixels are 32-bit BGRA, top-down (row 0 is the top),
// tightly packed at a stride of Width*4 bytes. Width and Height are in physical
// pixels. The format matches a BITMAPINFOHEADER with a negative height, so the
// Windows side can copy Pixels straight into a CreateDIBSection buffer.
//
// This type and composeSeekThumbnail are deliberately platform-neutral so the
// image pipeline is unit-testable off Windows; only the DIB upload is OS code.
type overlayBitmap struct {
	Width  int
	Height int
	Pixels []byte
}

// maxOverlayDimension bounds the rendered overlay so a malformed size can never
// allocate an unreasonable buffer. The seek preview is a small thumbnail; this
// is purely a safety ceiling, not the expected size.
const (
	maxOverlayDimension    = 2048
	maxOverlaySourcePixels = 24_000_000
	// MaxSeekThumbnailBytes bounds the compressed frame accepted from the
	// frontend bridge before base64 decoding or image metadata inspection.
	MaxSeekThumbnailBytes = 8 << 20
)

var errSeekThumbnailMemoryBudget = errors.New("native overlay: thumbnail exceeds the memory budget")

// composeSeekThumbnail decodes a JPEG/PNG seek-thumbnail and renders it into a
// width×height BGRA buffer. Source and destination surfaces are reserved before
// image.Decode so an 8K frame cannot bypass the process-wide memory budget.
func composeSeekThumbnail(data []byte, width, height int) (*overlayBitmap, error) {
	return composeSeekThumbnailWithBudget(data, width, height, memorylimit.ProcessBudget())
}

func composeSeekThumbnailWithBudget(data []byte, width, height int, budget *memorylimit.Budget) (*overlayBitmap, error) {
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("native overlay: invalid size %dx%d", width, height)
	}
	if width > maxOverlayDimension || height > maxOverlayDimension {
		return nil, fmt.Errorf("native overlay: size %dx%d exceeds limit", width, height)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("native overlay: empty thumbnail")
	}
	if len(data) > MaxSeekThumbnailBytes {
		return nil, fmt.Errorf("native overlay: compressed thumbnail exceeds limit")
	}

	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, fmt.Errorf("native overlay: invalid JPEG/PNG thumbnail")
	}
	sourceBytes, ok := overlaySurfaceBytes(config.Width, config.Height, maxOverlaySourcePixels)
	if !ok {
		return nil, fmt.Errorf("native overlay: source dimensions exceed limit")
	}
	destinationBytes, ok := overlaySurfaceBytes(width, height, int64(maxOverlayDimension*maxOverlayDimension))
	if !ok || sourceBytes > ^uint64(0)-destinationBytes {
		return nil, fmt.Errorf("native overlay: invalid surface size")
	}
	reservedBytes := sourceBytes + destinationBytes
	if uint64(len(data)) > ^uint64(0)-reservedBytes {
		return nil, fmt.Errorf("native overlay: invalid working-set size")
	}
	reservedBytes += uint64(len(data))
	reservation, ok := budget.TryReserve(reservedBytes)
	if !ok {
		return nil, fmt.Errorf("%w: need %d bytes", errSeekThumbnailMemoryBudget, reservedBytes)
	}
	defer reservation.Release()

	src, decodedFormat, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("native overlay: decode thumbnail: %w", err)
	}
	if decodedFormat != format || src.Bounds().Dx() != config.Width || src.Bounds().Dy() != config.Height {
		return nil, fmt.Errorf("native overlay: decoded thumbnail dimensions changed")
	}

	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)

	// image.NewRGBA is top-down RGBA; convert in place to the BGRA byte order a
	// Windows 32bpp DIB expects. Seek thumbnails are opaque, but we copy alpha
	// through so a future translucent source still renders correctly.
	pix := dst.Pix
	for i := 0; i+3 < len(pix); i += 4 {
		pix[i], pix[i+2] = pix[i+2], pix[i]
	}

	return &overlayBitmap{Width: width, Height: height, Pixels: pix}, nil
}

func overlaySurfaceBytes(width, height int, maxPixels int64) (uint64, bool) {
	if width <= 0 || height <= 0 || int64(width) > maxPixels/int64(height) {
		return 0, false
	}
	pixels := uint64(width) * uint64(height)
	if pixels > ^uint64(0)/4 {
		return 0, false
	}
	return pixels * 4, true
}

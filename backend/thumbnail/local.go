package thumbnail

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"io"
	"os"
	"runtime"

	"TDrive/backend/memorylimit"
)

const localSourceLimit = 30 << 20

// MaxLocalSourceBytes bounds source transfers for sampled preview generation.
const MaxLocalSourceBytes = localSourceLimit

// A generation owns its decoder working set until it returns. Network upload
// concurrency must never multiply simultaneous full-resolution decodes.
var localDecodeSlot = make(chan struct{}, 1)

// GenerateLocal creates an upload rendition without altering the source reader's
// position. Native decoders sample large named files directly; the portable
// fallback admits only sources whose full decode fits a conservative budget.
func GenerateLocal(ctx context.Context, source io.ReadSeeker, maxEdge int) ([]byte, error) {
	if ctx == nil {
		return nil, fmt.Errorf("thumbnail: context required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if source == nil || maxEdge < 1 || maxEdge > 1600 {
		return nil, fmt.Errorf("thumbnail: invalid local rendition size")
	}
	select {
	case localDecodeSlot <- struct{}{}:
		defer func() { <-localDecodeSlot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return generateLocalUnderSlot(ctx, source, maxEdge)
}

// generateLocalUnderSlot runs the bounded local-file decoder for a caller that
// already owns localDecodeSlot. Desktop video-poster extraction shares that
// slot across mpv decoding and the rendered-frame read.
func generateLocalUnderSlot(ctx context.Context, source io.ReadSeeker, maxEdge int) ([]byte, error) {
	if ctx == nil {
		return nil, fmt.Errorf("thumbnail: context required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if source == nil || maxEdge < 1 || maxEdge > 1600 {
		return nil, fmt.Errorf("thumbnail: invalid local rendition size")
	}
	position, err := source.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, err
	}
	defer func() { _, _ = source.Seek(position, io.SeekStart) }()

	file, isFile := source.(*os.File)
	if isFile {
		info, err := file.Stat()
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > localSourceLimit {
			return nil, ErrTooLarge
		}
		// Native metadata probes cover HEIC/HEIF as well as formats known to Go.
		// A successful probe lets ImageIO / BitmapFactory sample directly from
		// the pinned file without first making a second compressed byte copy.
		width, height, known, sampled, err := nativeImageDimensionsLocal(file.Name())
		if err != nil {
			return nil, err
		}
		if known {
			reservation, err := reserveLocalPixelSurface(width, height, maxEdge, sampled)
			if err != nil {
				return nil, err
			}
			result, handled, generateErr := generateNativeLocal(file.Name(), maxEdge)
			if handled {
				reservation.Release()
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				return result, generateErr
			}
			reservation.Release()
		}
	}

	// Seekable sources have a known compressed length. Reserve enough for the
	// Go snapshot and a possible JNI-owned copy before ReadAll starts allocating.
	if _, err := source.Seek(0, io.SeekEnd); err != nil {
		return nil, err
	}
	sourceBytes, err := source.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, err
	}
	if sourceBytes < 0 || sourceBytes > localSourceLimit {
		return nil, ErrTooLarge
	}
	const compressedCopies = uint64(2)
	if uint64(sourceBytes) > ^uint64(0)/compressedCopies {
		return nil, ErrTooLarge
	}
	rawReservation, ok := memorylimit.ProcessBudget().TryReserve(uint64(sourceBytes) * compressedCopies)
	if !ok {
		return nil, ErrMemoryBudgetExceeded
	}
	defer rawReservation.Release()
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(source, localSourceLimit+1))
	defer clear(raw)
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) != sourceBytes {
		return nil, fmt.Errorf("thumbnail: source changed while reading")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	width, height, known, sampled, err := nativeImageDimensionsBytes(raw)
	if err != nil {
		return nil, err
	}
	if !known {
		cfg, _, decodeErr := image.DecodeConfig(bytes.NewReader(raw))
		if decodeErr != nil {
			return nil, ErrUnsupported
		}
		width, height = cfg.Width, cfg.Height
	}
	pixelReservation, err := reserveLocalPixelSurface(width, height, maxEdge, sampled)
	if err != nil {
		return nil, err
	}
	defer pixelReservation.Release()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if result, handled, generateErr := generateNativeBytes(raw, maxEdge); handled {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return result, generateErr
	}
	return generatePortableLocalReserved(ctx, raw, maxEdge)
}

const (
	// ImageIO can keep a sampled CGImage, a flattened bitmap context, and the
	// resulting CGImage alive during JPEG encoding. The native encoder caps its
	// CFData/malloc output at 8 MiB; the Go bridge makes one additional copy.
	nativeSampledImageSurfaceCopies      = uint64(3)
	nativeSampledImageEncodedBufferBytes = uint64(16 << 20)
)

// reserveLocalPixelSurface admits the source surface before a native decoder
// starts. Formats known to ImageIO's decode-time sampler are charged for the
// bounded thumbnail surfaces and bounded encode/copy buffers, not the much
// larger compressed image dimensions. Other codecs retain the full-raster
// reservation because they may expand the source before downsampling.
func reserveLocalPixelSurface(width, height, maxEdge int, sampled bool) (*memorylimit.Reservation, error) {
	return reserveLocalPixelSurfaceWithBudget(memorylimit.ProcessBudget(), width, height, maxEdge, sampled)
}

func reserveLocalPixelSurfaceWithBudget(budget *memorylimit.Budget, width, height, maxEdge int, sampled bool) (*memorylimit.Reservation, error) {
	if !sampled {
		return reservePixelSurfaceWithBudget(budget, width, height)
	}
	if width <= 0 || height <= 0 || maxEdge <= 0 {
		return nil, ErrUnsupported
	}
	if int64(width) > maxNativeSourcePixels/int64(height) {
		return nil, ErrTooLarge
	}
	outWidth, outHeight := fitWithin(width, height, maxEdge)
	w, h := uint64(outWidth), uint64(outHeight)
	if w == 0 || h == 0 || w > ^uint64(0)/h {
		return nil, ErrTooLarge
	}
	pixels := w * h
	if pixels > ^uint64(0)/4 {
		return nil, ErrTooLarge
	}
	surfaceBytes := pixels * 4
	if surfaceBytes > ^uint64(0)/nativeSampledImageSurfaceCopies {
		return nil, ErrTooLarge
	}
	workingBytes := surfaceBytes * nativeSampledImageSurfaceCopies
	if workingBytes > ^uint64(0)-nativeSampledImageEncodedBufferBytes {
		return nil, ErrTooLarge
	}
	workingBytes += nativeSampledImageEncodedBufferBytes
	reservation, ok := budget.TryReserve(workingBytes)
	if !ok {
		return nil, ErrMemoryBudgetExceeded
	}
	return reservation, nil
}

func generatePortableLocal(ctx context.Context, raw []byte, maxEdge int) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, ErrUnsupported
	}
	if err := checkPortablePixelLimit(cfg); err != nil {
		return nil, err
	}
	reservation, err := reservePixelSurface(cfg.Width, cfg.Height)
	if err != nil {
		return nil, err
	}
	defer reservation.Release()
	return generatePortableLocalReserved(ctx, raw, maxEdge)
}

// generatePortableLocalReserved is called only after the source pixel surface
// has been reserved by the caller.
func generatePortableLocalReserved(ctx context.Context, raw []byte, maxEdge int) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, ErrUnsupported
	}
	if err := checkPortablePixelLimit(cfg); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result, err := generateDecoded(raw, maxEdge)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return result, err
}

func checkPortablePixelLimit(cfg image.Config) error {
	// Desktop fallback stays below roughly 96 MB for a four-byte source bitmap.
	// Mobile hosts require sampled native decoding for ordinary camera photos.
	pixelLimit := int64(maxSourcePixels)
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		pixelLimit = 2_000_000
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width) > pixelLimit/int64(cfg.Height) {
		return ErrTooLarge
	}
	return nil
}

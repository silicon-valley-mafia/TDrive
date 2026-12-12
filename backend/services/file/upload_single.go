package file

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"TDrive/backend/datadir"
	"TDrive/backend/memorylimit"
	"TDrive/backend/projection"
	"TDrive/backend/tgclient"
	"TDrive/backend/thumbnail"
)

// openUploadSource pins cache-owned files to an open descriptor. The boolean
// reports whether resumable upload's path-based reopen must be disabled.
// resumableUploadEligible is false for cache-owned sources because the
// resumable path reopens by pathname instead of retaining the pinned descriptor.
func resumableUploadEligible(requested, cacheOwnedSource bool) bool {
	return requested && !cacheOwnedSource
}

func openUploadSource(path string) (*os.File, bool, error) {
	file, err := datadir.OpenCacheFile(path)
	if errors.Is(err, datadir.ErrPathOutsideCache) {
		file, err = os.Open(path)
		return file, false, err
	}
	return file, err == nil, err
}

func (s *Service) uploadSingle(ctx context.Context, uploadID int, filePath string, parentID string, channelID int64, wantEncrypted bool) (Metadata, projection.Op, string, error) {
	peer, err := s.Peers.ResolvePeer(ctx, channelID)
	if err != nil {
		return Metadata{}, projection.Op{}, "", err
	}
	return s.uploadSingleWithObserver(
		ctx,
		uploadID,
		filePath,
		parentID,
		channelID,
		wantEncrypted,
		peer,
		detailedUploadObserver{service: s},
		false,
		nil,
	)
}

func (s *Service) uploadSingleWithObserver(ctx context.Context, uploadID int, filePath string, parentID string, channelID int64, wantEncrypted bool, peer tgclient.InputPeer, observer uploadObserver, resumable bool, expected *ImportRetryFile) (Metadata, projection.Op, string, error) {
	return s.uploadSingleWithObserverNamed(ctx, uploadID, filePath, "", parentID, channelID, wantEncrypted, peer, observer, resumable, expected)
}

func (s *Service) uploadSingleWithObserverNamed(ctx context.Context, uploadID int, filePath, displayName, parentID string, channelID int64, wantEncrypted bool, peer tgclient.InputPeer, observer uploadObserver, resumable bool, expected *ImportRetryFile) (Metadata, projection.Op, string, error) {
	if channelID == 0 {
		return Metadata{}, projection.Op{}, "", fmt.Errorf("drive channel id not found")
	}

	filename := filepath.Base(filePath)
	if displayName != "" {
		filename = displayName
	}
	sourceStarted := time.Now()

	var checked os.FileInfo
	if expected != nil {
		if err := s.checkImportRetryName(channelID, expected, filename); err != nil {
			return Metadata{}, projection.Op{}, "", err
		}
		info, err := os.Lstat(filePath)
		if errors.Is(err, os.ErrNotExist) {
			return Metadata{}, projection.Op{}, "", errImportRetrySourceMissing
		}
		if err != nil {
			return Metadata{}, projection.Op{}, "", fmt.Errorf("%w: cannot inspect the original file", errUploadSource)
		}
		if !filepath.IsAbs(filePath) || !expected.matches(info) {
			return Metadata{}, projection.Op{}, "", errImportRetrySourceChanged
		}
		checked = info
	}

	plainFile, cacheOwnedSource, err := openUploadSource(filePath)
	if err != nil {
		if expected != nil && errors.Is(err, os.ErrNotExist) {
			return Metadata{}, projection.Op{}, "", errImportRetrySourceMissing
		}
		slog.Error("file: upload open source failed", "channel_id", channelID, "name", filename, "error", err)
		return Metadata{}, projection.Op{}, "", fmt.Errorf("%w: %w", errUploadSource, err)
	}
	defer plainFile.Close()

	info, err := plainFile.Stat()
	if err != nil {
		return Metadata{}, projection.Op{}, "", fmt.Errorf("%w: %w", errUploadSource, err)
	}
	if expected != nil && (!os.SameFile(checked, info) || !expected.matches(info)) {
		return Metadata{}, projection.Op{}, "", errImportRetrySourceChanged
	}
	plaintextSize := info.Size()
	if uploadByteSize(plaintextSize, wantEncrypted) == 0 {
		return Metadata{}, projection.Op{}, "", fmt.Errorf("%s: %w", filename, ErrEmptyFile)
	}
	// A photo's original and derivatives must use one immutable source. The
	// user can replace the selected path while Telegram is uploading; native
	// decoding that path later would otherwise publish unrelated image pixels.
	var source io.ReadSeeker = plainFile
	var photoSnapshot []byte
	if thumbnail.IsImage(filename) && plaintextSize <= maxPhotoSnapshotBytes {
		reservation, admitted, reserveErr := reservePhotoSnapshotWithBudget(ctx, s.photoSnapshotBudgetForUploads(), plaintextSize)
		if reserveErr != nil {
			return Metadata{}, projection.Op{}, "", reserveErr
		}
		if admitted {
			defer reservation.Release()
			snapshot, readErr := io.ReadAll(io.LimitReader(plainFile, maxPhotoSnapshotBytes+1))
			if readErr != nil {
				return Metadata{}, projection.Op{}, "", readErr
			}
			defer clear(snapshot)
			if int64(len(snapshot)) != plaintextSize {
				return Metadata{}, projection.Op{}, "", fmt.Errorf("photo changed while preparing upload")
			}
			source = bytes.NewReader(snapshot)
			photoSnapshot = snapshot
		}
	}
	reportUploadTiming(ctx, "source_prepare", sourceStarted)
	// Announce the operation once the local source is known, before validating
	// remote metadata. That keeps failed uploads visible to callers while
	// avoiding the duplicate start event that used to be emitted at two layers.
	observer.Started(uploadID, filename, uploadByteSize(plaintextSize, wantEncrypted), parentID)
	slog.Debug("file: uploading", "channel_id", channelID, "name", filename, "size", plaintextSize, "encrypt", wantEncrypted, "parent_id", parentID)
	// Resumable upload reopens its source by path. Cache-owned sources must
	// stay on the descriptor pinned above, so use the regular streaming
	// multipart path for those files instead.
	meta, op, header, err := s.uploadVisibleSource(ctx, uploadID, source, filePath, filename, plaintextSize, parentID, channelID, wantEncrypted, peer, observer, resumableUploadEligible(resumable, cacheOwnedSource))
	if err != nil {
		slog.Error("file: upload failed", "channel_id", channelID, "name", filename, "size", plaintextSize, "error", err)
	} else {
		slog.Debug("file: upload succeeded", "channel_id", channelID, "name", filename, "msg_id", meta.MsgID, "stored_size", meta.Size)
	}
	// Optional derivative consumers must use the exact immutable bytes sent,
	// never reopen a path the user/native provider may have replaced.
	if meta.MsgID > 0 && wantEncrypted && len(photoSnapshot) > 0 {
		if receiver, ok := observer.(interface{ CapturePhotoSnapshot([]byte) }); ok {
			receiver.CapturePhotoSnapshot(photoSnapshot)
		}
	}
	return meta, op, header, err
}

const maxPhotoSnapshotBytes int64 = 30 << 20

func (s *Service) photoSnapshotBudgetForUploads() *memorylimit.Budget {
	if s != nil && s.photoSnapshotBudget != nil {
		return s.photoSnapshotBudget
	}
	return memorylimit.ProcessBudget()
}

// reservePhotoSnapshotWithBudget allows deterministic tests to use an isolated
// Budget instead of mutating the process-wide singleton from test bubbles.
func reservePhotoSnapshotWithBudget(ctx context.Context, budget *memorylimit.Budget, size int64) (*memorylimit.Reservation, bool, error) {
	if size <= 0 || size > maxPhotoSnapshotBytes {
		return nil, false, nil
	}
	if budget == nil {
		return nil, false, errors.New("file: photo snapshot memory budget is unavailable")
	}
	reservation, err := budget.Reserve(ctx, uint64(size))
	if errors.Is(err, memorylimit.ErrReservationTooLarge) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return reservation, true, nil
}

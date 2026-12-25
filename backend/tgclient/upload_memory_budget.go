package tgclient

import (
	"context"

	"TDrive/backend/memorylimit"

	"github.com/gotd/td/constant"
	"github.com/gotd/td/telegram/uploader"
)

// uploadPartWorkingSetBytes estimates the peak buffers allocated by gotd's
// uploader and request encoder. Small uploads use one part buffer; big or
// unknown-size uploads use a producer, a threads-sized queue, and one buffer
// per worker. bin.Buffer.ResetN adds one part-sized scratch allocation, and
// each in-flight RPC has a serialized payload buffer. Reserving the whole
// working set before starting avoids waiting while part buffers are held.
func uploadPartWorkingSetBytes(totalSize int64, thumbnailSize int) uint64 {
	buffers := uint64(3) // one part buffer, ResetN scratch, and one RPC payload
	bigUpload := totalSize <= 0 || totalSize > int64(constant.UploadMaxSmallSize) ||
		thumbnailSize > constant.UploadMaxSmallSize
	if bigUpload {
		buffers = uint64(3*UploadThreads + 2)
	}
	return uint64(uploader.MaximumPartSize) * buffers
}

func (g *Gotd) reserveUploadPartWorkingSet(ctx context.Context, totalSize int64, thumbnailSize int) (*memorylimit.Reservation, error) {
	budget := memorylimit.ProcessBudget()
	if g != nil && g.uploadPartBudget != nil {
		budget = g.uploadPartBudget
	}
	return budget.Reserve(ctx, uploadPartWorkingSetBytes(totalSize, thumbnailSize))
}

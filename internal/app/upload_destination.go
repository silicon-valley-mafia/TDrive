package app

import (
	"errors"

	"TDrive/backend"
	"TDrive/backend/core"
	"TDrive/backend/projection"
)

// errUploadDestinationUnavailable refuses queued work whose drive this
// account can no longer write to: it left the shared drive, or the drive is
// unknown here.
var errUploadDestinationUnavailable = errors.New("upload destination is no longer available")

// requireUploadDestination accepts My Drive or a shared drive this account
// joined as the destination of a queued upload or import. The destination
// need not be the drive open in the window: every queued call carries its own
// drive, and the file service resolves that drive's peer, kind and encryption
// itself, so a drive switch never redirects the work.
func requireUploadDestination(channelID int64) error {
	if channelID <= 0 || backend.DB == nil {
		return errUploadDestinationUnavailable
	}
	drive, err := projection.GetChannel(backend.DB, channelID)
	if err != nil {
		return errUploadDestinationUnavailable
	}
	switch drive.Kind {
	case projection.KindPersonal:
		if channelID != core.PersonalChannelID() {
			return errUploadDestinationUnavailable
		}
	case projection.KindShared:
	default:
		return errUploadDestinationUnavailable
	}
	return nil
}

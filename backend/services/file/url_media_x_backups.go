package file

import "sync/atomic"

// urlImportXBackupsOff turns off the third-party X backups (FixTweet and
// vxTwitter). X's own syndication endpoint and yt-dlp still run. The
// backups are on by default; Settings > Imports can turn them off.
var urlImportXBackupsOff atomic.Bool

// SetURLImportXBackups turns the FixTweet and vxTwitter backups on or off
// for every later X lookup in this process.
func SetURLImportXBackups(enabled bool) { urlImportXBackupsOff.Store(!enabled) }

// URLImportXBackupsEnabled reports whether the X backups may be used.
func URLImportXBackupsEnabled() bool { return !urlImportXBackupsOff.Load() }

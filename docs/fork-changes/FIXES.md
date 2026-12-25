# Bug fixes on the fork

Fixes to code that also exists upstream are marked **(upstream code)**. The others fix code added on the fork.

## Uploads, downloads and Telegram

- An upload records the message Telegram created for that upload, instead of the first new message in the reply. Message ids are no longer guessed from a reply. **(upstream code)**
- A read cancelled by its caller no longer pauses fast downloads from that data center for 30 seconds. **(upstream code)**
- An interrupted large upload with a long file name resumes from the parts already in Telegram, instead of failing every Resume and Discard with "remote part N does not match job". Telegram rewrites long attachment names (spaces and dashes become underscores), and the part name is only cosmetic. **(upstream code)**
- A part whose size really differs asks for a restart, and its error says which size differs. Discard parts removes all of the upload's parts and clears it from Activity. **(upstream code)**
- Pause and Discard work again on an upload resumed with Check and retry.
- Discarding a resumable download that was stopped while saving puts the previous file back, instead of leaving it under a hidden backup name. **(upstream code)**
- Queued uploads keep running while the import review is open.
- Media connections are scoped to their download. **(upstream code)**
- The self profile lookup logs through slog.

## Sync, folders, trash and search

- Sync no longer treats a Telegram answer it cannot confirm as every message being deleted. **(upstream code)**
- Restoring a trashed folder brings back only what that trash took down, not files deleted for good or vanished from Telegram meanwhile. **(upstream code)**
- The trash shows the plaintext size of encrypted files. **(upstream code)**
- Trash calls take the channel id.
- Search matches `%` and `_` in names literally instead of as wildcards. **(upstream code)**
- The folder tree query has a loop guard, so a folder cycle can no longer hang it. **(upstream code)**
- The initial scan spool keeps the mime type. **(upstream code)**
- A gallery timeline load cancelled by one window no longer fails another window waiting for the same load. **(upstream code)**

## Mounted drive

- A file just created empty can be moved, renamed, listed, read and have its properties set before it uploads. A move leaves nothing at the old name. **(upstream code)**
- A permanent delete that Telegram already committed is no longer reported as cancelled after 30 seconds while its cleanup finishes. **(upstream code)**
- Mount resume, recovery and pending create fixes. **(upstream code)**
- A portable copy or a second Windows profile no longer deletes the installed copy's unsent mounted-drive writes during recovery. That older staging folder is only read, never pruned or counted.
- Leftover files in a previous cache's mount staging folder no longer use up the staging quota once recovery has finished.
- The Linux mount location only matches a GVFS mount for the current endpoint. **(upstream code)**
- `tdrive mount` help describes encrypted writes.

## Media and previews

- Matroska files with a nested seek head play. **(upstream code)**
- Renditions honour If-None-Match, and the rendition lookup is fixed. **(upstream code)**
- Opening an image or streaming HLS can drop cached video blocks instead of failing for memory.
- Uploads, downloads and mount writes no longer wait forever on memory held by an idle video cache.
- The shared media cache is keyed by document, not only message. **(upstream code)**
- Video thumbnails keep working under a deep cache folder.
- Video prefetch ignores stale loads. **(upstream code)**
- Preview names with brackets display. **(upstream code)**
- Android photo thumbnails reserve memory for the reduced decode, not the full photo.

## App, settings and sign-in

- The 2FA password is sent as typed, so leading or trailing spaces work. **(upstream code)**
- Login generation and create locks prevent races. **(upstream code)**
- A backend that starts while another process checks the single instance lock no longer fails to start. **(upstream code)**
- A daemon folder create gets a unique child name, and request frame reads stop when their context ends. **(upstream code)**
- The updater no longer runs without a cache folder.
- The cache panel reverts a refused change, and a reset reloads the config.
- Move refreshes the list after a partial failure, and a retry only re-sends the items that failed. **(upstream code)**
- Escape closes only the top modal. **(upstream code)**
- Stricter link handling in the text viewer. **(upstream code)**
- Share only opens files from the downloads folder. **(upstream code)**
- Phone tap in selection mode, compact checkboxes and radios, and the Settings > Mount switch inset.
- Nine translations that had been replaced by English are restored.

## Android, iOS and Windows build

- Android backups leave out secure preferences and export receipts. **(upstream code)**
- Config changes no longer restart the Android activity. **(upstream code)**
- Downloads export only reads from TDrive/Downloads. **(upstream code)**
- Secure preferences are synchronized. **(upstream code)**
- The foreground service stops when the activity is destroyed. **(upstream code)**
- Android folder picks number their files per pick, so an older import can no longer read a file from a newer pick, and an old pick's cache folder is removed. **(upstream code)**
- The problem notification's button opens TDrive directly. Android 12 and later block opening it from the background receiver. The notification is removed only after the action reaches the app. **(upstream code)**
- Android folder imports upload every file after rows are cancelled.
- The iOS photo bridge checks its origin (`wails://localhost`). **(upstream code)**
- The Windows installer sign step signs `build/bin/<name>-<arch>-installer.exe`, the file NSIS actually writes. **(upstream code)**

## Link import and copy

- Link renames stay on their link when a row is removed. Link import payloads are kept when their owner check fails, and released when removed early.
- Link import tool error lines keep the text after an invalid byte.
- Merging yt-dlp formats or embedding subtitles no longer counts the temporary copy against the size and batch limits. A yt-dlp timeout is reported as a timeout.
- An encrypted or decrypted copy whose uploaded parts could not be pinned finishes on retry. A transient source drive sync failure no longer fails the rest of a copy batch. Partly cancelled copies are not labelled copied. Supergroup shared drive copies work.
- A prompt can be cancelled during copy transforms.

## Tests

- The channels end-to-end tests fail on unexpected page errors, like the other specs.
- `TestTrashedFileThumbnailIsServedAndCached` sets up its thumbnail cache.
- Flaky end-to-end fixes from fork PR #6.

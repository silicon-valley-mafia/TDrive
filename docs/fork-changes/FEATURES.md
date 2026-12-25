# Features added on the fork

Each section is one candidate upstream PR. "Main files" lists where the feature lives; FILES.md has the complete list.

## 1. Cache location and memory guard (fork PR #2)

- Settings > Storage (`CacheStoragePanel.svelte`) lets the user choose where the cache is stored, return to the default location, and see Storage usage, including the large temporary files.
- A separate large temporary files folder can be set. `datadir.LargeTempDir()` returns it when usable, otherwise the cache folder. URL downloads, prefetch and archive staging use it. It cannot sit inside the current or saved cache folder.
- A cache folder whose existing TDrive folder holds other files is refused, so a later move or reset cannot delete them. The default TDrive cache folder can always be chosen.
- A cache move needs a restart. Settings offers the restart and keeps the hint until the backend reports no restart is pending. Portable copies show the same hint.
- Cleanup is fail-closed: `CleanupCacheTemps` works through a pinned root (`os.Root`), re-validates the volume and checks SameFile before deleting.
- Low space warnings name the folder that is short. Free space is read per platform (`free_space_unix.go`, `free_space_windows.go`, `free_space_other.go`).
- A full logout wipes old thumbnails, photo staging and database WAL/SHM files. If the cache drive is unplugged, the wipe finishes when it returns (`logout_cache_wipe.go`).
- Memory guard (`backend/memorylimit`): detects system memory per platform (Linux, macOS `hw.memsize`, Windows, fallback), keeps a shared memory budget for uploads, downloads, previews, mount staging and the video cache, and reclaims idle video cache blocks instead of failing.
- CLI: `tdrive cache path` and `tdrive cache usage` (`cmd/tdrive/cache.go`). They do not delete a previous cache folder or run a pending logout wipe while the app may still use it.
- Main files: `backend/datadir/*`, `backend/memorylimit/*`, `backend/thumbnail/cache_maintenance.go`, `internal/app/cache_location*.go`, `internal/app/cache_maintenance.go`, `internal/app/memory_limit.go`, `frontend/src/api/cache-location.ts`, `frontend/src/api/cache-maintenance.ts`, `frontend/src/api/memory-limit.ts`, `docs/architecture/cache-storage.md`.

## 2. Import from links (fork PR #3)

- An Import from links dialog (`UrlImportModal.svelte`) accepts:
  - direct file links,
  - video pages through yt-dlp (with format presets and subtitle embedding),
  - aria2c downloads,
  - Internet Archive items and collections (members can be picked while the collection loads),
  - cloud share links (`url_cloud_share.go`),
  - playlists (`url_playlist.go`),
  - Telegram post links (`url_telegram_post.go`). Message ids above 2147483647 are refused.
- Archives can be opened and their contents picked before import (`ArchiveImportPicker.svelte`, `url_archive.go`). An archive whose root folder appears in different letter cases imports into one folder.
- An import review lists every link with rename, filters, link history, clipboard paste and a keyboard shortcut. A duplicate check runs before Queue, and Queue keeps edits made while the check ran.
- A destination picker (`ImportDestinationPicker.svelte`) chooses the drive and folder. The choice is remembered.
- Limits:
  - One link or browser-dropped file can be as large as a picked file: 40 GiB, uploaded in parts.
  - A download is ended only when it stops making progress: connect, header and 45 second idle timeouts, plus a ten-minute stall check for yt-dlp and aria2c. There is no fixed wall-clock limit.
  - Per-batch byte budget: 8 GiB, or 64 GiB for Internet Archive, with room for every item at the file cap.
  - Free space is checked before a download (`url_import_space.go`).
- A staged link payload above 2 GB is kept across a crash so its resumable upload can continue. Cancelled links are not offered again on the next start.
- Downloads go through an egress proxy with network hardening (`url_egress_proxy.go`, `url_hardening_test.go`, `url_fuzz_test.go`).
- Workspaces are `tdrive-url-import-*` folders in the large temporary files folder. They are tracked while in use and only removed after checking they really are link import workspaces. The 24 hour cleanup never deletes a pending link import.
- CLI: `tdrive import` (`cmd/tdrive/import.go`) with `--json` (links redacted, `ok:false` on failure), `--dest` (checked before any download), Ctrl-C cancel, and retried links saved again.
- Main files: `backend/services/file/url_*.go`, `backend/services/file/data_url_download.go`, `internal/app/url_*.go`, `frontend/src/modules/url-import-*.ts`, `frontend/src/modules/import-*.ts`, `frontend/src/modules/modals/url-import.ts`, `frontend/src/ui/modals/UrlImportModal.svelte`, `frontend/e2e/url-import.spec.ts`.

## 3. Copy to (replaces Copy to My Drive)

- Files and folders can be copied into My Drive or any writable shared drive, into a chosen folder or a new one.
- Each copy can Keep, Encrypt or Decrypt the content. Decrypt asks for confirmation. Encrypt is unavailable for shared drives.
- Activity shows live progress with downloading and encrypting stages, plus cancel and retry. The phone Transfers tab has copy rows (`MobileCopyRow.svelte`), and failed copies badge the tab.
- Cancel also stops folder creation and verification and leaves no orphan parts. Resume totals stay right. Copies stranded by a restart or early stop offer Retry.
- An imported or copied folder whose name a sibling already uses gets the next free name, such as "Photos (2)".
- Main files: `backend/services/file/source_copy*.go`, `backend/services/file/shared_copy.go`, `internal/app/copy_to.go`, `internal/app/copy_runner.go`, `internal/app/source_copy*.go`, `frontend/src/modules/source-copies.ts`, `frontend/src/modules/copy-*.ts`, `frontend/src/ui/modals/SourceCopyModal.svelte`, `frontend/e2e/copy-to.spec.ts`.

## 4. Encrypt new uploads and imports by default

- Settings > Imports: "Encrypt new uploads and imports by default".
- Each import has its own Encrypt checkbox. Drag and drop follows the default.
- Encrypted drops ask for the vault password first.
- Main files: `frontend/src/modules/drop-import-preferences.ts`, `frontend/src/modules/encryption-capabilities.ts`, `frontend/src/modules/drop-payload.ts`.

## 5. Mounted drive encryption setting (jeetrex17/TDrive#211)

- Settings > Mount: "Encrypt new files saved to the mounted drive", on by default.
- When off, new files saved to a mounted encrypted drive upload without encryption. An encrypted file is never overwritten by an unencrypted copy:
  - a save in place stays encrypted,
  - renaming a plaintext temporary file over an encrypted file is refused,
  - an editor that renames or deletes the encrypted original before writing keeps it encrypted.
- Applies from the next mount, in the GUI and in the CLI daemon.
- Main files: `internal/app/mount_encryption.go`, `backend/datadir/mount_preferences.go`, `backend/mountadapter/session.go`, `frontend/src/ui/mount/MountEncryptionSetting.svelte`, `frontend/src/ui/mount/mount-encryption-store.ts`.

## 6. Shared drive encryption hook (#189)

- Not implemented. Jeet owns #189.
- `backend/services/file/shared_drive_encryption.go` documents the `SharedDriveEncryption` hook that a later implementation plugs into.

## 7. Temporary encryption password reset

- Settings > Encryption has a reset that sends a one-time code to the user's Telegram Saved Messages (`PasswordResetPanel.svelte`).
- If the vault is unlocked, the master key is re-wrapped with the new password.
- If the vault is locked, typing RESET creates a new vault. Files encrypted before the reset stay unreadable unless the old password is remembered.
- The code only proves control of the signed-in Telegram session. It adds no cryptographic protection. README explains this.
- Main files: `backend/services/encryption/password_reset.go`, `internal/app/password_reset.go`, `frontend/src/modules/password-reset.ts`.

## 8. Failed upload retry

- Picked files and folder imports that fail without Telegram accepting them (an exhausted flood wait, a rejected part, a local read error) appear in Failed uploads with Retry failed files.
- A file whose upload receipt was lost appears in Review failed files. It can be uploaded again from Upload unconfirmed files again, after a warning that it may create a duplicate.
- Files dropped or pasted from a browser keep their bytes while TDrive is open (`internal/app/browser_file_import.go`), so a failed drop offers Retry in Activity and on the failure notice. If Telegram may already have the file, Activity asks first and the notice offers no Retry.
- Files too large to upload are reported as too large and are not offered for retry.
- Phone:
  - picks too large for the picker's own copy retry from the copy TDrive kept,
  - Android folder imports retry from the saved document list,
  - the Transfers tab has a Details button for failed uploads,
  - the folder import notice links to Review failed files.
- Desktop failure reports are saved: up to 20 reports, for 7 days, 1.5 MB in total. Retry still works after a restart.
  - Local paths and links in their saved error text are redacted.
  - They are cleared with Activity history, on account switch and at any logout.
- A cancelled retry keeps its files listed. A retried file stays marked unconfirmed until that retry settles.
- New strings are machine translated into all 24 desktop languages.
- Main files: `frontend/src/modules/import-retry-store.ts`, `frontend/src/modules/browser-file-import.ts`, `frontend/src/ui/modals/FailedUploadsModal.svelte`, `frontend/src/ui/modals/failed-upload-report-history.ts`, `frontend/src/ui/modals/failed-uploads-store.ts`, `backend/services/file/upload_failures.go`, `backend/services/file/import_retry.go`.

## 9. Name conflicts

- New folder, Rename and Move refuse a name a sibling file or folder already uses, ignoring case. Before, the item showed under a generated alias such as "Photos (folder 1a2b3c4d5e6f)".
- Imports and copies use the next free name instead ("Photos (2)"), for subfolders too.
- CLI `tdrive mv` with a new name renames first when the destination already holds the old name.
- A path through two sibling folders with the same name is refused as ambiguous.
- Main files: `backend/services/folder/service.go`, `backend/services/file/mutations.go`, `backend/services/file/import_tree.go`, `backend/core/paths.go`, `backend/projection/namespace.go`.

## 10. Screenshots

- `docs/screenshots/pr-217/`: 65 PNG pages (desktop and phone) plus `INDEX.md`, captured by `frontend/e2e/screenshots/pages.capture.ts` with `frontend/playwright.screenshots.config.ts`.

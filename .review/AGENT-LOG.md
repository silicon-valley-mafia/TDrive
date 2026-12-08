# Agent log (agent-owned, append-only)

Format reminders (see README.md):
- `### Baseline <UTC>`, `### Design <UTC>`, `### Bug hunt <item>`, `### QUESTION <UTC>`, `### HH:MM UTC progress`
- `## <item>: DONE <real UTC> <SHA from git log>`
- After each CI run: every job and its result.
- `## Strings to localize` (keep it current)
- `## READY FOR REVIEWER <UTC> <SHA>`



### Baseline 2026-12-08 13:00 UTC

Branch baseline: `feature/url-import` at `44b53d768ec4e6c1ce578dc2e2bf544b8534410e`, parent/master `d1f8b257f2aecebbbc2da542b2f4d17df86d3c24`. Rechecked named source areas against this branch; the research snapshot at `fc01ebf3` is not the code baseline.

- Upload service: `backend/services/file/upload.go:21-25` exposes `Service.Upload`; `:68+` owns batch upload. Reusable seekable-source path is `:312-347` (`uploadVisibleSource`), used to plan single/multipart, encryption and resumable upload. `backend/services/file/upload_failures.go:42-72` exposes `UploadWithFailures`, preserving per-input failure/retry classification. Caller must acquire a safe local staged file before using this API.
- App upload bridge: `internal/app/app.go:309-355` exposes `UploadToDriveFS` / `RetryUploadToDriveFS`; validates destination, obtains app transfer context, invokes `stageMobileUploadPaths`, then calls `svc.UploadWithFailures`. This is the reuse point for staged files. `:481-507` is the folder/complex import path.
- Upload failure lifecycle: per-file observer and returned `UploadFailure` are in `backend/services/file/upload_failures.go:13-20,42-72`; result conversion is `internal/app/app.go:357-363`. New transient URL stages must be removed after the upload settles, except when the backend has taken durable resumable-source ownership.
- App lifecycle: `internal/app/app.go:840-913` sets app context and startup, enables native file drop at `:872-876`, then builds engine; mobile resumable source sweep at `:898-900`. Shutdown begins at `:790+`. The app context is the cancellation parent.
- Native drop: `internal/app/run.go:72-105` sets `EnableFileDrop: true`, receives Wails `WindowFilesDropped`, obtains `DroppedFiles() []string` and target coordinates, then emits `files_dropped`. Wails is pinned at `go.mod:9` to `v3.0.0-beta.22`; its tagged documentation and context API specify absolute OS paths, not HTML5 File/Blob objects or `text/uri-list`. Browser-origin file drags are therefore not guaranteed to reach this native API.
- Existing frontend drop: `frontend/src/modules/drag-drop.ts:18-38` handles highlighting/internal drive item moves; `:104-135` toggles native drop forwarding around internal drags. `frontend/src/modules/drop-overlay.ts:34-37,170-182` only detects `DataTransfer.types.includes('Files')` to show a visual overlay; its drop listener only hides the overlay. `frontend/src/ui/transfers/DropOverlay.svelte:16-23` is pointer-events-free.
- Frontend intake and queue: `frontend/src/modules/transfers.ts:1461-1514` is the common `importSelection` entry after a picker/drop supplies local paths; it plans the selection, captures encryption/destination, and queues it. `frontend/src/modules/upload-queue.ts:8-16,27-65` caps waiting batches at 10 and uses release callbacks. `frontend/src/api/files.ts:1-33,277-287` wraps generated path-based upload methods; there is no URL-import method yet.
- Existing local staging: mobile resumable source staging is `datadir.Dir()/resumable-upload-sources` in `internal/app/upload_staging.go:21-35`; this is durable journal source ownership and must not be reused as transient URL scratch. `backend/datadir/datadir.go` provides private `CacheDir()` and `CreateCacheTemp()`; its cleanup only recognizes explicit app-owned prefixes. A new URL-import prefix and a startup sweep are needed for crash leftovers.
- The upload queue is session-only and waiting entries release owned sources on removal/disposal; reuse it instead of making a second upload scheduler. `docs/architecture/transfers-and-mounts.md` documents current transfer and failure semantics.
- Updater code moved from the research path `updater/download.go` to `backend/updater/download.go`; it is checksum-pinned update acquisition, not suitable as a general arbitrary-URL downloader.
- Attempted code search in `silicon-valley-mafia/public-shed-1` returned no indexed matches for the proposal paths named in the directive. Scope and baseline conclusions here are grounded in PR #3's current branch and the directive's proposal index.

### Design 2026-12-08 13:00 UTC

- Entry point: add Import from URL alongside existing upload actions in `frontend/src/ui/chrome/UploadMenu.svelte`. It opens a dedicated URL intake modal in the transfers domain, captures the current drive/folder/encryption choice, then enters the existing session upload queue. Existing native path drops continue via `files_dropped` and the current selection/import flow.
- Browser drop: Wails beta.22's native `WindowFilesDropped` exposes absolute paths via `DroppedFiles`; Wails documents native OS file drops and HTML5 drag-and-drop as separate mechanisms. The current frontend has no `drop` payload reader. Browser-to-app URL drags are webview/browser/platform-dependent; inspect `DataTransfer` types and accept only valid `text/uri-list` / URL text when a real drop event reaches the webview. Accept `Files` only when a genuine bounded File is available. Reject `blob:` URLs because they are webview-local, and reject ambiguous or unsupported payloads. Do not assume Chrome image drags will trigger Wails native file drops.
- Data flow: URL parse/resolve -> secure HTTP fetch to private cache staging (fixed-size streaming) -> sanitized filename + staged path -> existing upload queue -> captured drive, parent and encryption -> `RetryUploadToDriveFS` / app upload bridge -> `UploadWithFailures`. The URL downloader does not call Telegram itself. For multi-URL, keep URL/file association and failure indexes stable through queue execution.
- Stage root: use `datadir.CacheDir()` / `datadir.CreateCacheTemp` with dedicated `tdrive-url-import-` names. Do not use durable `resumable-upload-sources`. Close/remove an ephemeral stage on success, ordinary failure and cancellation after the upload call settles. For large/resumable uploads, coordinate durable source ownership before removing the input; do not delete a path referenced by a resumable job. App quit cancels through the app context. A startup sweep must run after process lock acquisition and remove only URL-import-owned regular files/dirs.
- Limits proposal: at most 20 URLs in one intake; 20 dropped items; 2 GiB per acquired file (subject to existing Telegram stored-size/encryption limits); 8 GiB aggregate per intake; at most 2 downloads globally and 1 per host; preserve at least 1 GiB free cache space; 128 KiB bounded copy buffer. Enforce content-length before body and exact byte cap while streaming; handle ENOSPC regardless of preflight. Keep only bounded URL/name/status metadata in memory.
- SSRF policy: only absolute HTTP/HTTPS; no URL userinfo; resolve host and reject loopback, private, link-local, CGNAT, multicast, unspecified, metadata endpoints and forbidden IPv4-mapped IPv6. Pin the validated IP for the actual dial; revalidate every redirect (maximum 5), avoiding DNS rebinding. Set connect, TLS handshake, response-header, idle-read and overall deadlines. Strip query/fragment from logs and user-visible errors; never log signed URL credentials. Filename from Content-Disposition or URL path is only a hint; strip both path separators, controls, reserved Windows device names, trailing dots/spaces and enforce a bounded length. MIME is also only a hint.
- Activity/cancel: show resolving/downloading/ready-to-upload/uploading/done/failed/cancelled as stages of existing upload Activity. During resolution/acquisition, cancellation cancels request context and removes partial file. During upload, delegate to existing upload cancellation; preserve accepted or uncertain Telegram outcomes. A failed URL must not prevent other batch members settling.
- Paste: text URLs are accepted only by a focused URL intake textarea; ordinary paste elsewhere is unchanged. Clipboard File/Blob intake requires bounded chunked bridge staging (not one base64 string) and Go-side byte/item limits, followed by object URL revocation. Unsupported clipboard payloads receive explicit rejection feedback.
- Translation work stays deferred to T. New UI strings are enumerated below until catalog edits are authorized.
- Hook points: `internal/app/run.go:72-105` native event; `internal/app/app.go:309-355` upload bridge and stage ownership; `:840-913` app context/startup; `frontend/src/ui/chrome/UploadMenu.svelte` menu entry; `frontend/src/modules/transfers.ts:1461-1514` selection and queue; `frontend/src/modules/upload-queue.ts:8-65` queue lifecycle/bound; `frontend/src/api/files.ts:174-176,277-287` native API wrappers; `backend/datadir/datadir.go` private cache staging.

## Strings to localize
- Import from URL
- Paste one or more direct file URLs, one per line
- Review files
- Downloading
- Preparing download
- Ready to upload
- Remove URL
- Cancel import
- Unsupported URL
- This link does not point to a directly downloadable file
- URL is blocked for security reasons
- Download exceeds the per-file size limit
- Not enough free cache space
- Import queue is full
- Some files could not be imported
- Drag files or links here
- Paste a file or URL
- Unsupported drop content
- Browser file data could not be staged
- Invalid URL
- Download timed out
- Download failed
- File name could not be determined

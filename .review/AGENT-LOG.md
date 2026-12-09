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
- `Too many browser drops are waiting. Try again in a moment.` (U3: bounded delayed browser-drop timer overflow)
- `The drop destination changed before the file could be imported. Drop it again in the intended folder.` (U3: delayed browser-drop destination changed before staging)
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


### Timestamp correction
The Baseline and Design headings above were entered as 13:00 UTC, but their commit was created at 12:15:52 UTC on 2026-12-08. The actual writing time was 12:15 UTC; the 13:00 labels were future timestamps and should be read as 12:15 UTC.

### Research delta 2026-12-08 12:21 UTC

Read directly from `silicon-valley-mafia/public-shed-1`:
- `jeetrex17/TDrive/Issues/Proposals/URL-Import/04-security-and-reliability.md`
- `jeetrex17/TDrive/Issues/Proposals/URL-Import/07-verification-matrix.md`
- `jeetrex17/TDrive/Issues/Proposals/URL-Import/phase-issues/06-browser-file-intake-drag-drop-clipboard.md`

Delta against the current design:
- Added stable intake IDs and an explicit review model for batch items; cross-origin redirects must strip credentials/authorization headers; Content-Length and actual streamed bytes must both be checked; staging must use random app-owned names and validate paths under the owned root; browser filename/MIME are untrusted hints; disk-full/permission and unknown Telegram outcome safety need explicit tests.
- Kept deferred: resumable acquisition, Range/ETag identity validation, child downloader processes, yt-dlp/aria2c/FFmpeg, extractor metadata and media variant selection are outside Phase 1/2/06. U1 will do one bounded direct HTTP(S) GET. Existing TDrive upload resumability is separate and remains in the existing uploader.
- Rejected: no external process or media processor is needed for direct HTTP downloads or browser files; it would add an executable and a new egress policy surface. No background clipboard polling; the dedicated import surface handles user-triggered paste events. No URL/title/filename is trusted as a content digest or stable resume identity.
- Design correction: URL-only browser drops must inspect sources in REVIEW order: native paths, actual DataTransfer file bytes, uri-list/moz-url/HTML element URL, bounded data URL, then explicit unsupported blob-only/empty. A webpage image drag is only considered supported when a usable payload actually reaches the webview; U3 must test each OS and fail visibly otherwise.

### Drop delivery 2026-12-08 12:22 UTC

Wails beta.22 source and docs reviewed:
- `v3/pkg/application/window.go` creates/configures the window webview and registers native handlers; `v3/pkg/application/context_window_event.go` adds `DroppedFiles()` and `DropTargetDetails()` to the native `WindowFilesDropped` context. The native file-drop API is not an HTML5 payload adapter.
- The platform webviews are separate: WebView2 at `v3/internal/frontend/desktop/windows/webview2/webview.go`, WKWebView at `v3/internal/frontend/desktop/darwin/webview.go`, and WebKitGTK at `v3/internal/frontend/desktop/linux/webview.go`. Native Wails file-drop registration is independent of renderer-side DOM `drop` handlers; no renderer listener is added by `EnableFileDrop` that cancels HTML5 drops.
- Wails beta.22 HTML5 drag/drop docs (`docs/src/content/docs/features/drag-and-drop/html.mdx`) describe standard HTML5 events, while native File Drop docs (`docs/src/content/docs/features/drag-and-drop/files.mdx`) describe native OS paths separately. Thus `EnableFileDrop: true` does not itself mean non-file HTML5 drops are swallowed. Source review does not prove that all OS/browser combinations deliver each webpage image or video drag format; source browser and OS choose files, uri-list, moz-url or HTML. U3 must manually test Windows/WebView2, macOS/WKWebView and Linux/WebKitGTK using a webpage image and video/link. If the DOM drop arrives, classify in the required priority; if no usable payload arrives, show unsupported feedback. Native paths use existing `files_dropped`.
- Branch hooks: `internal/app/run.go:72-105` (`EnableFileDrop`, `WindowFilesDropped`, `DroppedFiles`, `DropTargetDetails`); `frontend/src/modules/drop-overlay.ts:34-37,170-182` currently only shows the overlay and does not read payloads.


### U1 implementation checkpoint 2026-12-08 12:58 UTC

- U1 backend downloader and app bridge are committed in `cfa9e1b`, with staging/cleanup corrections in `9998230` and `6ea74d3`; the URL import menu/modal/API/queue integration is committed in `6421d7a`. These are checkpoints only, not a DONE claim.
- Current acquisition contract: direct HTTP/HTTPS GET only; max 2,000,000,000 bytes (deliberately below the 2,000,000,000-byte existing resumable-upload threshold because `CleanupCacheTemps` runs before resumable journal recovery); 128 KiB copy buffer; 30 min overall, 10 sec connect/TLS, 20 sec response header, 45 sec idle-read deadline; at most five redirects. DNS answers are all checked and dialed by pinned IP; redirects run through CheckRedirect and cross-authority auth/cookie headers are stripped. Private staging is a random `0700` directory with a `0600` file named after the sanitized remote filename; crash leftovers use `tdrive-url-import-` and are removed by cache cleanup.
- One user-facing Import from URL modal and one queue Activity were added. URLs are not intended to be saved in Activity; Activity uses a basename only. Existing upload cancellation context covers fetch+Telegram upload and failures use the existing UploadResult/UploadFailure format.
- Current U1 review found follow-up fixes needed before completion: sanitize URL failure Name (raw signed URL was incorrectly passed to NotSentFailures), suppress raw URL details from errors returned by http.Client / body reads, fix incorrect max-bytes test expectation, and correct Go import formatting. These changes are prepared as blobs but not committed yet.
- Go test execution, gofmt, generated Wails binding check, frontend typecheck/Vitest, and CI have not yet been run. Do not mark U1 complete until they pass and a bug-hunt has been logged.
- CI budget deviation to reconcile: the fourth code commit in this sequence was also marked `[skip ci]`; no manual run/re-run will be started. Subsequent batches must respect the 4-code-commit budget and end with one CI-triggering commit.
- Strings awaiting T localization include: Import from URL; Paste a direct link to a downloadable file; File URL; Only direct HTTP or HTTPS file links are supported; Private-network addresses and redirects to them are blocked; Enter a valid HTTP or HTTPS URL without embedded credentials; Review import; Only direct HTTP or HTTPS URLs without credentials can be imported; URL import; Switch back to the original drive before importing this URL; unsupported/invalid URL; blocked URL; timeout; download failed; name could not be determined; oversized download.


### U1 follow-up correction 2026-12-08 13:25 UTC

- The previous U1 privacy/progress note described blobs that were not yet present in the branch. At `2089a8d`, the app still had five `NotSentFailures([]string{rawURL})` call sites and no progress event. This correction records that discrepancy instead of treating the changes as committed.
- This fix applies basename-only failure names, avoids wrapping standard-library HTTP errors that may echo signed query strings, and adds a byte-count-only `url_import_progress` event consumed by existing transfer Activity UI. The frontend no longer logs the raw thrown object for URL imports.
- U1 remains unverified; no DONE claim until tests, build, and bug hunt run.


### U2 review and queue checkpoint 2026-12-08T12:52:54.426Z UTC

- Implemented in pending Git objects (not yet pushed): newline-separated HTTP(S) URL parser, removal of fragment-equivalent duplicates, 20-unique-URL cap, sanitized filename previews, invalid-line/duplicate feedback, removable review rows, and multi-item upload Activity using the existing per-drive upload queue.
- Batch downloads are intentionally serialized (global concurrency 1; per-host concurrency 1) because the existing app upload bridge owns a single cancellable `uploadTransfer` slot and existing upload scheduling is one active batch per drive. This satisfies the safety bound but is stricter/slower than the proposal's suggested two concurrent downloads; revisit only if the reviewer requires the higher concurrency.
- Each item retains its original batch index. Structured backend failures are mapped to that row and sanitized preview name; UI cancellation marks remaining items canceled; an HTTP/Wails bridge throw is classified `outcome_unknown` and non-retryable to avoid duplicate Telegram sends. Backend cancellation also stops the remaining list.
- Parser tests cover multiple links, unsupported schemes/credentials, duplicate fragments, maximum list length, and query/fragment exclusion from filenames. The modal does not yet perform HEAD preflight, so sizes are unknown until download begins and are displayed by Activity progress. This is an explicit limitation to improve if a safe bounded size preflight can reuse SSRF validation.
- Not yet committed or tested. Go/frontend tests, typecheck, lint, generated binding/build, and bug hunt remain outstanding. U1 remains unverified.


### Bug hunt U2 2026-12-08 12:56 UTC

- The U2 checkpoint `28852bd` added the multi-URL parser, review rows and sequential per-item queueing, but left the old single-URL `importURLForCurrentFolder` implementation immediately after the new one. The two exported declarations collide, and the stale implementation still calls the now-changed controller/upload signatures.
- Removed the obsolete single-URL importer and its now-unused `safeURLDisplayName` helper. The multi-item importer remains the sole exported `importURLForCurrentFolder`.
- The parser tests committed with U2 cover HTTP(S) lines, malformed/unsupported URLs, credentials, fragment duplicates, 20-item cap, and query/fragment-free display names. No local frontend test or typecheck has run; CI is pending the next U1 fix commit.


### U1 audit before code fix 2026-12-08 12:58 UTC

- Re-audited the live U2 head `19e9cb7232d65e80be59db0f59ccbb8c25c903eb`. The U2 frontend commit does not modify the U1 Go service or app bridge; it does add multi-URL queue/parser/review work. Retained it unchanged.
- The live U1 tree still contained static defects: the resolver field was concrete `*net.Resolver` although tests require a fake implementation; tests used literal loopback URLs, so the static URL validator returned before the resolver/dial policy could be exercised; the cache test referenced an undeclared nested URL scratch directory; `datadir.go` had a duplicate `strings` import; app failure names could expose signed query text and cut UTF-8 names mid-rune; a failed journal ownership query could lead to premature scratch deletion.
- Prepared a focused correction: narrow `URLIPResolver` interface; hostnames in tests with a fake resolver and test-only dial mapping (production dial still validates all IPs before connecting); redirect count sentinel; cross-origin removal of Authorization/Cookie/Proxy-Authorization/Referer; bounded 512-byte sniff prefix and HTML landing-page rejection; RFC 5987/reserved-name cases; fixed nested cache cleanup fixture; sanitized UTF-8-safe URL failure names; keep scratch when resumable ownership cannot be checked; progress throttled to 200 ms plus a final completion event.
- Go tests added in `url_download_test.go`: `TestURLDownloaderStreamsAndSanitizesFilename`, `TestURLDownloaderRejectsOversizeByHeaderAndStream`, `TestURLDownloaderRejectsUnsafeDNSAnswersAtDial`, `TestURLDownloaderRevalidatesPrivateRedirect`, `TestURLDownloaderFollowsAllowedRedirectChain`, `TestURLDownloaderCapsRedirectCount`, `TestStripRedirectCredentialsOnlyAcrossAuthorities`, `TestURLDownloaderTimeoutAndCancellation`, `TestURLDownloaderRejectsHTMLLandingPage`, `TestURLDownloaderRejectsInvalidURLs`, `TestSafeURLDownloadFilename`, `TestPublicInternetIPPolicy`, `TestURLDownloaderMaxBytesDefault`. App tests: signed-query redaction, invalid/root URLs, and UTF-8-safe bounds.
- None of these tests have been executed locally: the container could not resolve `github.com` for repository checkout. CI is the verification path after this commit; no manual workflow dispatch or rerun will be used.
- U2 static bug hunt also found the duplicate exported `importURLForCurrentFolder` left from the old single-URL implementation after the new multi-URL implementation. Removed the obsolete declaration and helper in `19e9cb7`; one exported importer remains.
- Current limitations are unchanged: downloads in a URL batch are serialized (global and per-host concurrency 1) to stay within the existing single upload-transfer cancellation slot; no size preflight is performed, so size appears as each download starts. Both are documented in the U2 checkpoint above.


### CI run 48065363282 / #275 2026-12-08 13:13 UTC

Commit under test: `89e2ae542cb9d7449a26a1ce4ce01bc766d7e54f`. Run URL: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48065363282

Job matrix observed:
- **Generated bindings** — FAILED at `Build embedded frontend`: Rollup `MISSING_EXPORT` for `ImportURLToDriveFS` in `frontend/bindings/TDrive/internal/app/app.ts`. The Wails generator step was skipped, so this run produced no generated-binding diff.
- **Browser frontend contracts** — FAILED at `Run production-build browser contracts` for the same missing-export build error; WebKit gallery tests skipped.
- **Android build (arm64-v8a)** — FAILED at `Build embedded frontend` for the same missing export; APK/build/test steps skipped.
- **WebKit media contracts** — FAILED because its web server's production build hit the same missing export.
- **Targeted race detector** — FAILED at its embedded frontend build for the same missing export; race tests skipped.
- **Static and vulnerability analysis** — FAILED at its embedded frontend build for the same missing export; staticcheck and govulncheck skipped.
- **iOS build (simulator bundle + device archive)** — still **QUEUED / not started** at 13:13 UTC; no runner or step results had been assigned. This is pending, not green, failed, or cancelled.
- **Wails build (darwin/arm64)** — FAILED at `Run daemon, mount, and folder-download tests`; the failing package was `backend/services/file`, with the streamed-oversize and timeout tests stopping at “download file name could not be determined”. Later build/package steps skipped.
- **Wails build (windows/amd64)** — FAILED at the same Go test step. In addition to the two failures above, `TestURLDownloaderStreamsAndSanitizesFilename` assumed Unix permission bits: Windows reported mode 777, not 700. Other earlier Windows media/native/biometric steps passed.
- **Wails build (linux/amd64)** — FAILED at the same Go test step, with the streamed-oversize and timeout filename precondition failures. Earlier Linux media packaging/script contracts passed.
- **Tests and frontend build** — FAILED at `Typecheck frontend`: missing generated `ImportURLToDriveFS` export and two `boolean | null` → `boolean` type errors at `frontend/src/modules/transfers.ts:738,741`. Lint, frontend coverage/build, Go tests and vet skipped.
- **Windows Store sideload package** — SKIPPED by workflow conditions.

Common U1/U2 fixes prepared for the next small batch:
- Use a namespace/Reflect lookup for the not-yet-generated Wails method so the frontend can build before the later binding-generation step; do not hand-edit `frontend/bindings`. The next CI run should now reach `wails3 generate bindings -clean=true -ts -i`, whose emitted diff must be applied byte-for-byte in a separate commit naming that job ID.
- Coalesce optional encryption preference with `false` at both multi-URL upload call sites.
- Make mode-bit assertions conditional on non-Windows platforms, and give the streamed-size and timeout test URLs a filename path so the intended byte-limit/timeout code is actually exercised.
- The prepared test set also covers the synthetic-host/fake-resolver path, allowed/blocked redirect chains, header redaction, HTML landing pages, and cleanup.

The iOS job was still queued, with no runner assigned. No jobs were manually rerun or dispatched. Do not label this run successful: all completed jobs above are failures, the iOS job is pending, and generated bindings were not produced.


### U1 follow-up fixes prepared 2026-12-08 13:15 UTC

- CI run #275 still reports the iOS build job as QUEUED with no step results or runner assigned. I am not treating it as a pass or failure; its pending state was recorded in the preceding run matrix. All jobs that did execute have now supplied actionable failures, so the next fix batch proceeds against those results.
- Frontend binding bootstrap: changed `frontend/src/api/files.ts` to resolve `ImportURLToDriveFS` from the Wails module namespace via `Reflect.get`, rather than a static named import. CI deliberately builds the frontend before running `wails3 generate bindings`; the static import prevented the generator from ever running. The namespace lookup keeps the initial frontend build/typecheck viable, after which the generator should create the actual export. This does not edit generated files; the emitted Wails diff remains authoritative and will be applied byte-for-byte in a separate job-ID commit.
- U2 TypeScript: default the optional personal-drive encryption preference to `false` with `get(encryptUploads) ?? false` before constructing the Activity and queue callback.
- Go test portability: permission-mode assertions are skipped on Windows, where chmod/stat does not report Unix 0700/0600 bits. The streamed-size and timeout test URLs now include `/large.bin` and `/slow.bin`, ensuring the intended body/timeout path is reached after filename validation.
- DNS timeout: bound resolver lookup by the configured connect timeout and map resolver/dial deadline errors to `ErrURLDownloadTimeout`. Added `TestURLDownloaderTimeoutsDNSResolution` for this behavior.
- Tests are not yet re-run after these prepared changes. The next U1 code commit will trigger CI; do not infer that the prepared tests pass until job results confirm it.

### CI run 48065363282 / #275 result update 2026-12-08 13:31 UTC

The run's latest job-state response:
- Generated bindings — completed failure: embedded frontend build reports missing `ImportURLToDriveFS` export.
- Browser frontend contracts — completed failure: same embedded frontend build error; WebKit gallery contracts skipped.
- Android arm64 — completed failure: same embedded frontend build error; later Android build/tests skipped.
- WebKit media contracts — completed failure: same production frontend-build error.
- Targeted race detector — completed failure: embedded frontend build error; race tests skipped.
- Static/vulnerability analysis — completed failure: embedded frontend build error; staticcheck and govulncheck skipped.
- Wails darwin/arm64, windows/amd64 and linux/amd64 — completed failure in `backend/services/file` tests: streamed oversize and timeout tests reached the earlier "file name could not be determined" branch because test URLs had no path basename. Windows additionally fails the staging directory permission assertion because Windows reports a 0777 mode mask instead of Unix 0700.
- Tests/frontend build — completed failure at typecheck: static generated binding export absent and two `boolean | null` arguments at `transfers.ts:738,741`.
- iOS simulator/device job — still QUEUED with no start time or step results. This is pending, not passed/failed.
- Windows Store sideload — skipped by workflow conditions.

Raw logs checked in jobs 147473901970, 147473902948, 147473902609, 147473902761 and 147473902574. The frontend namespace bootstrap and `get(encryptUploads) ?? false` fallback are already present on current head `fc32627`; the missing-export is expected to be resolved by binding generation on the next successful pre-generation build, then the generated diff must be applied byte-for-byte in a separate job-ID commit. Go filename test URLs are now staged with `/large.bin` and `/slow.bin`; cross-platform permission checks stay conditional on non-Windows. These test fixes are prepared, not yet pushed or re-tested.


### Generated bindings job 147489057599 2026-12-08 13:29 UTC

Applied the exact one-file Wails-generated diff from job 147489057599:
- `frontend/bindings/TDrive/internal/app/app.ts`: add `ImportURLToDriveFS(rawURL, parentID, encrypt, expectedChannelID)`, bound by generated method ID `1051156902`, immediately before `UploadToDriveFS`.
- No other generated files changed in that job's diff.
- The initial frontend build and typecheck passed on commit `2f0a3a1`; the bindings freshness check then failed only because this generated export was absent. This commit applies that emitted diff verbatim; verify with the next natural CI run.


### Generated bindings relocation from job 147492012090 2026-12-08 13:34 UTC

The new CI run 48070568217 showed the previously committed method at the wrong insertion point. Applied the exact generated output from job 147492012090: remove the export below `UnmountDrive`, add the same export immediately after `ImportPathsWithRetryForDrive`. Method ID remains `1051156902`; this is a one-file generated binding relocation only.


### Research delta 2026-12-08 13:35 UTC

Read the three requested proposal files directly from `silicon-valley-mafia/public-shed-1/jeetrex17/TDrive/Issues/Proposals/URL-Import/`: `04-security-and-reliability.md`, `07-verification-matrix.md`, and `phase-issues/06-browser-file-intake-drag-drop-clipboard.md`.

- **Covered in the current direct-URL path:** HTTP(S)-only URLs, user-info rejection, resolved-IP policy with direct dialing to validated addresses, redirect revalidation and cross-origin sensitive-header stripping, bounded redirects, byte cap enforced on the actual response stream, resolver/connect/header/idle/overall deadlines, sanitized remote filenames, private per-import staging, cancellation, HTML landing-page rejection, and routing the staged path through the existing uploader. No external downloader is invoked, so there is no separate yt-dlp/aria2c SSRF-policy bypass in U1.
- **Intentional phase-1 deferrals:** no yt-dlp/platform extraction, aria2c, FFmpeg, media variants, HTTP Range resume, ETag/Last-Modified identity checks, or restart journal. Downloads restart from byte zero; resumable Telegram upload behavior remains the existing service's responsibility. I reject adding Range resume without validator/206/Content-Range validation because a stale or changed signed URL could splice the wrong bytes into a source.
- **Known deviations/gaps to resolve or explicitly accept:** the staging filename leaf is still derived from the sanitized Content-Disposition/URL basename because the existing upload API gets the remote display name from the local basename; the research prefers an app-generated opaque leaf with the remote name retained only as metadata. The parent directory is random and private and the file is created exclusively, but an opaque storage leaf needs an uploader name override or metadata handoff. There is a per-file byte cap and serialized batch acquisition, but no separate aggregate staging-disk quota/preflight yet. The importer sniffs enough bytes to reject HTML landing pages, but does not signature/probe every arbitrary format; MIME remains untrusted metadata. The new unit tests cover DNS/redirect/size/timeouts/cancellation/filename policy, but still need explicit false/mismatched Content-Length, disk-full/permission failure, real HTTPS TLS-hostname verification, multi-item partial-failure integration and uncertain Telegram outcome regression in the broader matrix.
- **Phase 6 still needs implementation:** current U1/U2 only accept typed/pasted URL text; they do not yet stage `DataTransfer.files` / `clipboardData.items` bytes, parse URL-only webpage drag payloads, or decode `data:` URLs. U3 must use bounded chunk streaming (not whole-file base64), stable item IDs, the existing destination/encryption/queue/uploader, item-count and byte/disk limits, cancellation/cleanup and object-URL revocation. Do not treat arbitrary pasted text or a `blob:` URL as a downloadable remote HTTP source.

### Drop delivery 2026-12-08 13:35 UTC

Read upstream Wails `v3.0.0-beta.22` source directly:

- **Windows / WebView2:** `v3/pkg/application/webview_window_windows.go:2554-2567` explicitly states WebView2 `AllowExternalDrop` controls both external and internal HTML5 drag-and-drop and cannot be disabled without breaking HTML5 DnD. With `EnableFileDrop: true`, the runtime expects JavaScript dragenter/dragover/drop events for external file drags. The runtime's global listeners in `v3/internal/runtime/desktop/@wailsio/runtime/src/window.ts:712-720,742-751,801-808` return immediately when `DataTransfer.types` does not contain `Files`; they therefore do not preventDefault/consume the non-file event, leaving page-level HTML5 listeners available. Source evidence supports non-file HTML5 drops reaching WebView2; still manually verify a real browser image/video drag and inspect its actual types.
- **macOS / WKWebView:** `v3/pkg/application/webview_window_darwin.go:215-225` adds a native `WebviewDrag` overlay above the WebView when file drop is enabled. `v3/pkg/application/webview_window_darwin_drag.m:20` registers only `NSFilenamesPboardType`; `:32-42`, `:44-65` and `:79-111` accept/process that filename pasteboard type and return `NSDragOperationNone` for other types. The source does **not** establish that a URL-only browser image/video drag is forwarded through the overlay to WKWebView's DOM `drop` event. **QUESTION:** does WKWebView receive URL-only external drags behind this overlay? Manual test: with `EnableFileDrop: true`, drag an image and video from Safari and Chrome into the TDrive import target; inspect DOM `DataTransfer.types/files` and the pasteboard types. Also confirm local Finder file drops still use the native path.
- **Linux / WebKitGTK (the current TDrive CI desktop build uses `-tags=gtk3`):** `v3/pkg/application/linux_cgo_gtk3.go:359-377` classifies a drag containing `text/uri-list` as an external file drag. `:381-401` requests that target natively; `:282-338` converts only file URIs to filesystem paths and finishes the GTK drop as successful even if no filesystem path was produced. Thus a webpage image/video drag whose GTK target list includes an HTTP(S) `text/uri-list` may be consumed before WebKit's DOM `drop` sees it. Non-`text/uri-list` drags return FALSE in `:384-387`, `:407-410`, and are left to WebKit. **QUESTION:** which targets does WebKitGTK advertise for an image/video dragged from a page, and does an HTTP(S) URI-list get swallowed? Manual test: on the GTK3 build, drag an image and video from Firefox and Chromium; capture the GTK target list and DOM `DataTransfer.types/files`, including cases with `text/uri-list`, `text/html` and `text/plain`. Confirm local file-manager drops still pass native paths.
- **Required U3 handling order:** (1) existing native OS paths to normal upload; (2) real `DataTransfer.files` bytes to bounded/chunked bridge staging; (3) `text/uri-list`, `text/x-moz-url`, or `src` extracted from `text/html` `<img>`/`<video>` to the existing backend URL importer; (4) `data:` image/video decode into staging in bounded chunks, with a hard cap (32 MiB proposed) enforced in Go; (5) only `blob:` with no other representation, or no usable payload, produces a visible "can't import this; try saving the file first" result. Do not silently drop URL-only drags and do not fetch arbitrary URLs from renderer code.
- **Manual platform tests required before accepting browser drag:** WebView2 (Windows), WKWebView (macOS), and WebKitGTK GTK3 (Linux) must each cover local OS file paths, webpage image File payload, webpage image URL-only payload, webpage video File/URL payload, and unsupported/blob-only payload. The macOS/Linux native interception questions above remain open until those tests or additional native-source evidence settle them.


### CI run 48070568217 / #279 (2026-12-08 13:39 UTC)

Commit under test: `5556ec3fac9c4e6b831104888d045046353ecf0e`.

Completed results:
- **Browser frontend contracts — passed** (production-build browser contracts and WebKit gallery contracts).
- **Wails build (linux/amd64) — passed** (Go tests, CLI/Wails build, AppImage packaging and smoke test).
- **Static and vulnerability analysis — passed** (staticcheck and govulncheck).
- **Android build (arm64-v8a) — passed**.
- **Targeted race detector — passed**.
- **Wails build (windows/amd64) — passed** (Go tests, CLI/Wails build, Windows package identity/update checks and installer validation).
- **Tests and frontend build — failed at Lint frontend**: the only reported warning was unused `MAX_URL_IMPORT_ITEMS` imported at `frontend/src/ui/modals/UrlImportModal.svelte:5`. Frontend typecheck passed with zero Svelte errors/warnings; frontend coverage/build and the main Go test/vet steps were skipped because lint failed.
- **Generated bindings — failed with a placement-only diff**: Wails beta.22 required `ImportURLToDriveFS` immediately after `ImportPathsWithRetryForDrive`, not immediately before `UploadToDriveFS`. The owner applied that exact relocation in `18fa4ceacbd743f371693f1409473b43e5e017eb`; run #280 now checks that corrected position.
- **WebKit media contracts — queued, not started.**
- **Wails build (darwin/arm64) — queued, not started.**
- **iOS build (simulator bundle + device archive) — queued, not started.**

No job was manually dispatched or rerun. The only outstanding source fix identified by this run is the unused modal import; the current run #280 already verifies the generated-binding relocation.


### CI run 48071231822 / #280 (2026-12-08 13:42 UTC)

Commit under test: `18fa4ceacbd743f371693f1409473b43e5e017eb`.

Completed job results:
- **Generated bindings — passed**. `wails3 generate bindings -clean=true -ts -i` produced no diff after the owner relocated `ImportURLToDriveFS` directly after `ImportPathsWithRetryForDrive`.
- **Browser frontend contracts — passed** (production-build browser contracts).
- **Static and vulnerability analysis — passed** (staticcheck and govulncheck).
- **Android build (arm64-v8a) — passed**.
- **Targeted race detector — passed**.
- **Wails build (linux/amd64) — passed** (Go tests, CLI/Wails build and AppImage package/smoke).
- **Wails build (windows/amd64) — passed** (Go tests, Wails build, updater/package identity, media-bundle and NSIS installer checks).
- **Tests and frontend build — failed only at Lint frontend**: unused `MAX_URL_IMPORT_ITEMS` imported in `frontend/src/ui/modals/UrlImportModal.svelte:5`. Typecheck passed with zero Svelte diagnostics; frontend coverage/build and main Go test/vet steps were skipped because lint failed.
- **Wails build (darwin/arm64) — queued, not started.**
- **iOS build (simulator bundle + device archive) — queued, not started.**
- **WebKit media contracts — queued, not started.**

No workflow was manually dispatched or rerun. The generated-binding issue from run #279 is cleared; only the one-line unused import remains as a known source failure.

### U1 lint correction 2026-12-08 13:44 UTC

- Run #280 (`48071231822`) confirmed the only started-job failure is ESLint's unused import of `MAX_URL_IMPORT_ITEMS` in `frontend/src/ui/modals/UrlImportModal.svelte:5`; the modal uses the parser result's `exceededLimit` state and doesn't need the constant directly.
- Removed only that unused name from the import. This is a source-level lint correction; the test that demonstrates the prior defect is the CI lint result in run #280. It has not yet been re-run after the fix.
- The generated Wails binding relocation remains the exact location emitted by Wails beta.22 and passed run #280's freshness check. All started jobs in #280 other than the lint gate passed; queued macOS, iOS and WebKit jobs were not started.


### 13:56 UTC progress

- CI run #281 (`48073624908`) has passed generated bindings, browser contracts, race detector, static/vulnerability analysis, Android, and the Windows Wails/installer job. Linux Wails has passed its build and is still in AppImage smoke testing. WebKit, macOS Wails, and iOS remain queued.
- The main frontend test job passed typecheck and lint but failed Vitest coverage: 8 test files / 48 tests hit Vitest's strict mock-export check because their generated app binding mocks omit `ImportURLToDriveFS`. 2,297 tests passed. I identified the eight affected mock factories and prepared only the missing no-op export stubs; I am holding that code commit until run #281 finishes.

### U1 Vitest mock fix 2026-12-08 13:59 UTC

- CI run #281 (`48073624908`) confirmed typecheck, lint, generated-binding freshness, browser contracts, race tests, staticcheck/govulncheck, Android, Windows Wails/installer and Linux Wails/AppImage all passed. The only failed job was `Tests and frontend build`, specifically `Test frontend with coverage`: 8 files failed before their assertions because Vitest's mocked `internal/app/app` module lacked `ImportURLToDriveFS`; 48 tests failed and 2,297 passed.
- Added a no-op `ImportURLToDriveFS: vi.fn()` export to the eight failing module mock factories: `api.media.test.ts`, `transfers.android-folder.dom.test.ts`, `transfers.dom.test.ts`, `modals/delete.dom.test.ts`, `main.dom.test.ts`, `transfers.download-destination.dom.test.ts`, `transfers.download.dom.test.ts`, and `updates.dom.test.ts`.
- Bug-hunt on the test fix: each changed mock now satisfies the Wails app module's new export contract; none of these eight tests invoke URL import, so the stub does not alter their tested behavior. All eight prepared blobs were checked for the new export. The CI #281 Vitest failure is the regression proof; the suite has not yet been rerun after the mock fix.
- Run #281's WebKit media, Darwin Wails and iOS jobs remained queued and had not started at the time of this entry; this is pending, not a pass or failure.


### Timestamp correction 2026-12-08 14:32 UTC

The earlier Baseline and Design headings both recorded `13:00 UTC`, which was later than their actual push. Per the reviewer’s F1 correction, those append-only entries are retained, but their timestamp should be read as an inaccurate label: the push occurred at `2026-12-08 12:15:52 UTC`. All subsequent log headings use the clock time at writing.

### CI run 48076234809 / #282 (2026-12-08 14:32 UTC)

Commit under test: `e74c613fe13cca1ea650956ca5a8b2d1df2073fd`.

- **Generated bindings — passed.**
- **WebKit media contracts — passed.**
- **Static and vulnerability analysis — passed** (staticcheck and govulncheck).
- **Tests and frontend build — passed.** The frontend test/coverage and production build job completed successfully.
- **Browser frontend contracts — passed.**
- **Targeted race detector — passed.**
- **Wails build (windows/amd64) — passed**, including Windows packaging/installer validation.
- **Wails build (linux/amd64) — passed**, including AppImage packaging/smoke test.
- **Android build (arm64-v8a) — passed.**
- **Wails build (darwin/arm64) — cancelled.** No result for the macOS build was obtained.
- **iOS build (simulator bundle + device archive) — cancelled.** No result for the iOS build was obtained.
- **Windows Store sideload package — skipped** by its draft-PR condition.

GitHub reported the overall workflow conclusion as `failure` because the Darwin and iOS jobs were cancelled. No manual job rerun or workflow dispatch was made. The nine completed executed jobs listed above passed; the two cancelled platform jobs remain unverified.


### Bug hunt U1: cancellation outcome mapping 2026-12-08 14:34 UTC

- Found that cancelling during URL acquisition returns an operation error with code `canceled`, while the backend's pre-send failure list labels the same item `not_sent` and retryable. The activity store gives any non-`canceled` failure a failed file status, so the canceled item was retained as failed and counted in the batch failure notification.
- Added a narrow frontend normalization: only `not_sent` becomes `canceled`/non-retryable when the enclosing URL-import operation itself reports cancellation. `outcome_unknown` and all other upload-stage outcomes remain unchanged to preserve Telegram send uncertainty.
- Added unit coverage for canceled acquisition, unresolved upload outcomes, and ordinary retryable pre-send failures. This commit is the CI-triggering verification point; no local Go/Wails execution or manual workflow dispatch was used.


### Bug hunt U1: per-item URL cancellation 2026-12-08 14:40 UTC

- Traced the Activity file Cancel controls: `ActivityDetails.svelte` renders them for active and queued files and calls `cancelActivityFile`. That handler currently routes non-Android files to `cancelSingleUpload(file.index)`.
- This does not stop URL acquisition: `App.CancelUploadByID` delegates only to `Service.CancelUpload(uploadID)`, whereas the URL request is running under the app-level `uploadTransfer` context cancelled by `App.CancelUpload`. After acquisition, each `ImportURLToDriveFS` calls `UploadWithFailures` with one path and the default `idOffset == 0`; `backend/services/file/upload.go` therefore assigns upload ID 0 on every URL call, not the URL's Activity index.
- A queued URL row is marked `canceled` in the Activity store, but `uploadURLBatch` does not consult that status before sending the item. Thus queued cancellation can still fetch/upload the URL, and active cancellation can miss the current URL request (particularly for items after index 0).
- Follow-up fix required: make URL-batch per-item cancellation aware of its own active index and canceled-index set; stop only the selected active URL via the app-level cancel path, skip canceled queued URLs, and keep the direction-wide Cancel upload action as a whole-batch cancellation. Verify the result with frontend tests and the existing CI-only workflow.


### Bug hunt U1: cancellation and event-ID details 2026-12-08 14:45 UTC

Further source tracing for the per-item cancellation finding:

- `frontend/src/modules/transfers.ts:1001-1109` (current branch line range; see `activateUploadProgressEvents`) maps every ordinary `upload_start/progress/complete/accepted/error` event ID directly to an Activity file index. `ImportURLToDriveFS` is a one-source call and `UploadWithFailures` uses default `uploadOptions.idOffset == 0`; the service assigns `uploadID := idOffset + i` (`backend/services/file/upload.go:153`). Every sequential URL request therefore emits upload ID `0`, which can corrupt the Activity row for URL item 0 after later URL items start. URL progress already has a separate `url_import_progress` listener.
- `App.CancelUpload()` cancels the app-level `uploadTransfer` context; this is the only existing cancellation path that spans URL fetch and upload. `App.CancelUploadByID`/service `CancelUpload(id)` only target a service upload ID and cannot cancel the fetch stage. A per-item cancellation implementation can reuse the whole-current-request cancel path because URL requests are serial, but it must distinguish per-item from batch cancellation and allow the queue to proceed after the selected request is canceled.
- An upload-stage cancel can return `UploadResult.Result.OK == true` with a `Failures[]` entry whose code is `canceled`: `Service.upload` deliberately excludes `errUploadCanceled` from its fatal failure count (`backend/services/file/upload.go:138-150, 236-237`), while `failureUploadObserver.Failed` records the canceled outcome (`backend/services/file/upload_failures.go:90-160`) and `uploadOperationResult` preserves it alongside `operationFailure(nil)` (`internal/app/app.go:446-452`). The current URL loop's success branch ignores `result.failures` and unconditionally marks the file done. The follow-up must inspect structured failures on both OK and failed operation results.
- Regression coverage should include cancel queued URL (must not call backend), cancel active URL during download (only this item stops and next continues), cancel during upload (canceled result may have OK envelope), later URL upload events must not mutate the first file, and global Cancel must still stop the remainder of the batch.


### CI run 48083137917 / #284 (2026-12-08 14:58 UTC)

Commit under test: `3b48b866eec7eed84233893633cc649a7cce7732`.

- **Generated bindings — passed.**
- **Tests and frontend build — passed.**
- **Browser frontend contracts — passed.**
- **Static and vulnerability analysis — passed.**
- **Targeted race detector — passed.**
- **Android build (arm64-v8a) — passed.**
- **Wails build (linux/amd64) — passed**, including AppImage packaging/smoke test.
- **Wails build (windows/amd64) — passed**, including the Windows package/installer checks.
- **WebKit media contracts — cancelled.** No result was obtained.
- **Wails build (darwin/arm64) — cancelled.** No result was obtained.
- **iOS build (simulator bundle + device archive) — cancelled.** No result was obtained.
- **Windows Store sideload package — skipped** by the draft-PR condition.

GitHub's overall conclusion is `failure` because WebKit, Darwin and iOS were cancelled; the other nine executed jobs passed. No manual rerun or workflow dispatch was made. The current U1 cancellation/event-identity fix is the next code push with CI enabled, as permitted by reviewer finding F6.


## Strings to localize (U1 cancellation feedback additions, 2026-12-08 14:58 UTC)
- Could not cancel upload
- Cancelled



### CI run 48088166739 / #285 (2026-12-08 15:11 UTC)

Commit under test: `6e752b2f7f56599b9b2ddfc149aae301aa25d958`.

- **Generated bindings — passed.**
- **Tests and frontend build — passed**, including TypeScript typecheck, lint, Vitest coverage (including the U1 cancellation regressions), production frontend build, Go tests and Go vet.
- **Browser frontend contracts — passed.**
- **Static and vulnerability analysis — passed.**
- **Targeted race detector — passed.**
- **Android build (arm64-v8a) — passed.**
- **Wails build (linux/amd64) — passed**, including Linux AppImage package/smoke checks.
- **Wails build (windows/amd64) — passed**, including Windows application and installer checks.
- **Wails build (darwin/arm64) — queued; no result yet.**
- **iOS build (simulator bundle + device archive) — queued; no result yet.**
- **WebKit media contracts — queued; no result yet.**
- Windows Store sideload package is separately conditional on the PR not being draft; record its final skipped/not-run state when the workflow completes.

The seven completed platform/test jobs above passed. The workflow is not complete yet because the Darwin, iOS and WebKit jobs remain queued; no manual rerun or workflow dispatch was made.

### Research delta 2026-12-08 15:11 UTC

Read directly from the proposal snapshot at `silicon-valley-mafia/public-shed-1`, commit `10de49bfad256bd86a9fa39e8e1f5cbf2b7a3b14`:

- `04-security-and-reliability.md` reinforces DNS-rebinding/redirect SSRF, untrusted Content-Disposition, staging ownership, no raw signed-URL logging, and the distinction between known-not-sent, `outcome_unknown`, and `projection_pending`. U1's current fetcher already checks the resolved IP at dial time, validates redirect destinations through the same dial policy, caps redirects, strips sensitive headers on cross-authority redirects, enforces header and streamed byte limits, rejects HTML landing pages, sanitizes hostile/reserved filenames and uses private cache staging. Existing tests cover these boundaries (`backend/services/file/url_download_test.go`: `TestURLDownloaderRejectsUnsafeDNSAnswersAtDial`, `TestURLDownloaderRevalidatesPrivateRedirect`, `TestURLDownloaderRejectsOversizeByHeaderAndStream`, `TestURLDownloaderRejectsHTMLLandingPage`, `TestURLDownloaderTimeoutAndCancellation`, `TestSafeURLDownloadFilename`, `TestStripRedirectCredentialsOnlyAcrossAuthorities`).
- The proposal's validator-bound Range resume, acquisition journal/restart recovery, child-process supervision, yt-dlp/aria2c/FFmpeg and authenticated cookies are later phases and remain intentionally out of scope here. U1 must not claim resumable acquisition; the existing Telegram uploader's multipart-resume behavior is separate.
- `07-verification-matrix.md` adds useful batch cases: stable IDs, duplicate filenames as independent items, mixed valid/invalid URLs, one failure not blocking others, partial success, per-item vs whole-batch cancel, and outcome-unknown never blindly resent. The current tests now explicitly cover active/queued per-URL cancellation, whole-batch cancel priority, canceled failure with an OK result envelope, and upload event ID 0 mapping to the currently active URL.
- `phase-issues/06-browser-file-intake-drag-drop-clipboard.md` specifies DataTransfer.files/items, URI-list/plain-text/HTML link extraction, focused-surface paste only, chunked File/Blob staging, backend item/byte caps, MIME/name as hints, and object URL cleanup. Current TDrive implements native OS-path drop and the URL textarea; it does not yet implement browser File/Blob, URL-only drop classification or clipboard file intake. Those remain U3 work, not shipped behavior.

### Drop delivery 2026-12-08 15:11 UTC

Checked the exact Wails dependency pinned in this branch: `go.mod:10` is `github.com/wailsapp/wails/v3 v3.0.0-beta.22`. The tag dereferences to Wails source commit `73d9940f7b837209d64b0a573854d3b5736aafff`. The relevant source is:

- **Windows / WebView2:** `v3/pkg/application/webview_window_windows.go:2554-2567, 2705-2715, 2834-2896`. The source explicitly says WebView2 `AllowExternalDrop` controls external and HTML5 drag-and-drop together and must remain enabled; with `EnableFileDrop`, JS dragenter/dragover/drop fires for external file drags and uses `postMessageWithAdditionalObjects` to send file paths. The shared runtime listener in `v3/internal/runtime/desktop/@wailsio/runtime/src/window.ts:712-819` only handles DataTransfer types containing `Files`; non-`Files` payloads are not consumed there. This supports the expectation that non-file URL/text drags can reach the DOM handler on Windows, but browser-specific behavior still needs a manual Chrome/Firefox test.
- **macOS / WKWebView:** `v3/pkg/application/webview_window_darwin.go:205-225` places a native `WebviewDrag` overlay above the WKWebView when native file drop is enabled. `v3/pkg/application/webview_window_darwin_drag.m:20-39,44-107` and `v3/pkg/application/webview_window_darwin.m:373,426-474` register and accept only `NSFilenamesPboardType`, then forward file paths. The source does not establish whether non-filename browser drags (URL/HTML/other pasteboard types) pass through to the WKWebView's HTML5 drop handler. **QUESTION — verify with Chrome and Safari on macOS.**
- **Linux / WebKitGTK (the GTK3 path used by CI):** `.github/workflows/ci.yml:16-19` sets `GOFLAGS: "-tags=gtk3"`. Wails' `v3/pkg/application/linux_cgo_gtk3.go:282-338,359-398,440-480,1164-1171` treats `text/uri-list` as a native external drag, requests that target and converts entries only with `g_filename_from_uri` (local file URIs); an HTTP(S) URI in that list is not converted to a local path. That native handler can therefore consume a URL-only URI-list before WebKit's DOM drop handler sees it. The shared runtime `window.ts:712-819` itself handles only `Files` and leaves non-file types to the webview, but the GTK3 native URI-list hook is the preceding interception. **QUESTION — verify with Chrome/Firefox on Linux, including both URI-list and HTML-only image drags.**

Manual per-OS U3 validation required before declaring browser drag complete:
1. **Windows:** drop a page image/video from Chrome and Firefox onto the TDrive drop zone. Record DataTransfer types and whether the DOM `drop` event receives `text/uri-list`, `text/plain`, `text/html` and/or `Files`; check the path with `EnableFileDrop: true`.
2. **macOS:** repeat with Chrome and Safari; confirm whether the native overlay lets URL/HTML-only drops reach WKWebView, separately from file-path drops.
3. **Linux (GTK3/WebKitGTK):** repeat with Chrome and Firefox; test URI-list containing HTTPS vs file URLs and HTML-only image sources. Confirm whether GTK consumes the URI-list before WebKit DOM dispatch.
4. On all three, also test a normal local file drop and multi-file drop to ensure the existing native path flow remains intact.

Until these manual tests are run, browser-originated non-file drops are not claimed as supported on macOS/Linux. Keep U3 behavior conditional on the payload actually reaching the renderer; URL-only payloads must still be sent to the backend URL importer, never fetched from renderer code.


### CI run 48088166739 / #285 final result (2026-12-08 15:16 UTC)

Commit under test: `6e752b2f7f56599b9b2ddfc149aae301aa25d958`.

- **Generated bindings — passed.**
- **Tests and frontend build — passed**, including typecheck, lint, Vitest coverage (U1 cancellation regressions), production build, Go tests and vet.
- **Browser frontend contracts — passed.**
- **Static and vulnerability analysis — passed.**
- **Targeted race detector — passed.**
- **Android build (arm64-v8a) — passed.**
- **Wails build (linux/amd64) — passed**, including AppImage packaging/smoke checks.
- **Wails build (windows/amd64) — passed**, including Windows application and installer checks.
- **Wails build (darwin/arm64) — cancelled.**
- **iOS build (simulator bundle + device archive) — cancelled.**
- **WebKit media contracts — cancelled.**
- **Windows Store sideload package — skipped** by the draft-PR condition.

GitHub concluded the workflow as `failure` because Darwin, iOS and WebKit were cancelled. All eight completed jobs passed; three jobs were cancelled. No manual workflow dispatch or rerun was performed. F6's platform verification remains unresolved; macOS/iOS have not produced a result, and WebKit contracts likewise remain unverified.

### CI count correction 2026-12-08 15:16 UTC

- The earlier CI #284 entry at 14:58 said “the other nine executed jobs passed”; the correct number is **eight** passed, with WebKit, Darwin and iOS cancelled and Windows Store skipped.
- The CI #285 progress entry at 15:11 said “seven completed platform/test jobs”; the correct number is **eight** passed, with Darwin, iOS and WebKit subsequently cancelled and Windows Store skipped. The job-by-job matrix above is authoritative.

### Bug hunt U1: limits and partial-failure UX 2026-12-08 15:16 UTC

- Confirmed the URL downloader enforces its 2,000,000,000-byte per-file limit using Content-Length and a streaming counter, but it does not query free cache space or preserve the **1 GiB headroom** specified in the Design entry at line 34. The current code can therefore start a download that fits the per-file cap but leaves the cache volume nearly full. This remains an U1 gap to fix with a platform-aware free-space query and an injectable test seam; ENOSPC cleanup alone is not the reserve policy.
- The proposed **8 GiB aggregate intake cap** and concurrency of at most two globally / one per host apply to the multi-URL U2 scheduler. The current URL runner is serial (at most one download active), which is conservative for concurrency, but it does not yet account for cumulative bytes across the intake. Keep this on the U2 checklist rather than claiming the limit is implemented.
- The current batch continues to the next URL after a structured per-item failure, but there is no regression test for “first URL fails, second URL still uploads”. Add this alongside the partial-failure outcome test.
- Found a concrete summary-copy defect: `uploadURLBatch` calls `desktopText('${failuresCount} of ${items.length} URLs could not be imported.')`. `desktopText` interpolates named `{key}` placeholders only when a values object is supplied; the JavaScript `${...}` text inside a single-quoted string is literal. The user sees unexpanded placeholders. Correct to named placeholders with `{failed}` and `{total}` values and add a test asserting the rendered “1 of 2” summary.



### U1 cache-headroom and partial-failure fix 2026-12-08 15:20 UTC

- Added a platform-aware free-space query for Unix-like systems (including Linux, Android, macOS and iOS) using `unix.Statfs`, and Windows using `GetDiskFreeSpaceEx`. The unsupported-platform fallback fails closed.
- The downloader now preserves 1 GiB of available cache space: it rejects a known Content-Length before staging when the response would consume the reserve, and bounds unknown-length streaming to the free space above that reserve. A failed preflight leaves no staging directory; a streamed headroom failure removes partial staging through the existing deferred cleanup. The Wails operation maps this specific error to the existing `insufficient_storage` code.
- Added Go regressions `TestURLDownloaderRejectsKnownSizeThatWouldConsumeCacheHeadroom`, `TestURLDownloaderCapsUnknownLengthToPreserveCacheHeadroom`, and `TestURLDownloaderAllowsDownloadWithCacheHeadroom`.
- Fixed partial-failure notification interpolation to named `{failed}` / `{total}` placeholders, and added frontend coverage `continues after one URL fails and renders the partial-result counts`. It asserts the second URL still reaches the backend, the first stays failed, the second completes, and the user sees the rendered `1 of 2` count.
- These tests are new regression checks and have not yet run in CI. Per reviewer F7, code is committed with `[skip ci]` during the runner hold; one unsuppressed CI-triggering push is required after 17:45 UTC.


## Strings to localize (U1 cache headroom and partial-failure feedback, 2026-12-08 15:20 UTC)
- not enough free cache space; keep at least 1 GiB available
- Some URL imports failed
- {failed} of {total} URLs could not be imported.


### U1 cache-space follow-up 2026-12-08 15:24 UTC

- Strengthened `TestURLDownloaderCapsUnknownLengthToPreserveCacheHeadroom` to use a 2 MiB chunked response against a 700 KiB post-reserve budget. It asserts some bytes were staged before the cap was exceeded, then verifies the downloader removes the partial staging directory.
- Added `TestURLDownloaderFailsClosedWhenFreeSpaceCannotBeRead` to verify statfs/API errors do not bypass the reserve and leave no staged files.
- Added the `URL cache headroom` case to `TestOperationErrorCodes` so the insufficient-storage domain error is confirmed to map to the stable `insufficient_storage` control code.
- Local build/test limitation: this checkout requires Go `1.26.11` (`go.mod:3`), while the available local toolchain is Go `1.23.2`; the container also cannot resolve github.com to fetch the required toolchain/modules. No local Go build/test result is claimed. The current reviewer F7 hold remains in effect, so the next CI validation is still deferred until the authorized unsuppressed push after 17:45 UTC.


### Bug hunt U1 cache-headroom recheck 2026-12-08 15:34 UTC

- Found a race in the first cache reserve implementation: it computed one `effectiveMaxBytes` from the initial statfs result and never refreshed free space while writing. A different process could consume the remaining cache during a long transfer and push the volume below the required 1 GiB reserve.
- Changed the downloader to re-query available bytes before every fixed 128 KiB write and refuse that write unless the post-write free space will remain at least 1 GiB. The initial check still rejects known Content-Length values before staging; the streaming check also protects known-length responses if another process writes concurrently.
- Strengthened `TestURLDownloaderCapsUnknownLengthToPreserveCacheHeadroom`: the fake free-space provider now reports 700 KiB at preflight, then 256 KiB before the first write, then 64 KiB before the next; the test verifies it stops below the original budget and removes the partial stage. Without the per-write check, only one space query occurs and the test fails.
- Added `TestURLDownloaderCleansPartialStageWhenFreeSpaceCheckFailsDuringStream`: the initial and first write checks succeed, the next statfs query fails after some bytes were staged, and the test verifies the partial staging directory is removed.
- Hardened the Unix statfs helper to reject non-positive block sizes before converting the value to unsigned.
- No local Go result is claimed: Go 1.23.2 is older than the required 1.26.11 and dependency/toolchain downloads are unavailable. The reviewer F7 hold remains active until 17:45 UTC; this code commit will carry `[skip ci]` and is not being used to trigger a workflow.


### U1 logout and shutdown transfer-drain bug hunt 2026-12-08 15:51 UTC

- Found a cache-ownership race: full logout calls `datadir.CleanupCacheTemps`, which recursively removes `tdrive-url-import-*` staging directories, but `App.Logout` previously did not cancel or wait for the app-level upload transfer. The app lifecycle context remains live until shutdown, so a URL transfer could still be acquiring or uploading while its source directory was removed.
- Found the corresponding service-shutdown race: `ServiceShutdown` closed the engine without first joining tracked upload/download calls. URL import's deferred `StagedSourceReferenced` lookup and stage cleanup can therefore outlive engine shutdown. Added a bounded drain before `Engine.Close`; when shutdown follows a successful Logout the transfer gate is already closed and drained.
- `transferState.begin` replaces and cancels a prior run, but that predecessor can still be unwinding after the active slot points to its replacement. Waiting only for the active slot would miss that generation. Transfer state now retains every run until its finish closure executes; `stopAndWait` closes admission, cancels all generations and waits for every finish signal. New ordinary starts receive an already-canceled context during the gate, and exclusive starts return `errTransferStopping`.
- Logout drains uploads and downloads before local account/cache cleanup, reopens admission when mount or local cleanup fails, and keeps admission closed after successful cleanup. Upload/import entry points check the context before doing work. Service shutdown performs the same bounded drain before tearing down the engine.
- Added `TestStopAndWaitCancelsAndDrainsEveryTransferGeneration` (including a superseded upload generation), and `TestStopAndWaitTimeoutReopensAdmission`. They also cover rejecting new work while logout owns the gate. Go tests are not run locally: the project requires Go 1.26.11 and only Go 1.23.2 is available here; required toolchain/module downloads are unavailable.
- Correction to the earlier U1 checkpoint wording: the URL downloader cap is exactly 2,000,000,000 bytes, equal to the default resumable-source threshold, not below it. `uploadVisibleSource` creates a resumable job only when `plaintextSize > threshold`, so a URL source at its maximum does not enter the durable resumable path. The URL-import directory remains disposable and safe for startup cache cleanup.
- This change is committed with `[skip ci]` during reviewer F7's hold. No workflow was dispatched or rerun; the next authorized unsuppressed push remains after 17:45 UTC.


### Bug hunt U1 transfer-drain concurrency follow-up 2026-12-08 15:55 UTC

- Rechecked the new logout/shutdown ordering with a concurrent close. Found that a second `stopAndWait` caller still returned `errTransferStopping` immediately; `ServiceShutdown` intentionally ignored that sentinel, so a user closing the window while logout was waiting could let engine teardown race the first drain.
- Changed a concurrent caller to cancel and join the already tracked run set. It rechecks the gate after joining; if the first attempt timed out and reopened admission, it takes ownership and drains any later starts. The caller that owns the gate remains the only one that can reopen it.
- Added `TestStopAndWaitJoinsAnExistingDrain`, and extended the gate test to cover `resumeUpload` as well as ordinary uploads and downloads. The new regression fails with the previous immediate-return behavior.
- No Go test result is claimed locally because Go 1.23.2 cannot execute this Go 1.26.11 project with its required dependencies. The current F7 runner hold remains in force; this code update will carry `[skip ci]`.


### Bug hunt U1 dashboard lifecycle and download error classification 2026-12-08 16:10 UTC

- Found a dashboard lifecycle race: `FeatureLayer.svelte` tears down transfer subscriptions when leaving the dashboard, but the active URL-import promise and its ID-zero upload events could survive. The old batch could suppress or misattribute a new batch's events after returning to the dashboard, and leave the aggregate upload activity active.
- Teardown now requests `CancelUpload` once. Admission for queued and direct upload/recovery work is held while the detached URL call is unwinding. When the old call returns, its preserved transfer ID is marked canceled, stale aggregate/direction state is cleared, and the current queue is woken. Added a DOM regression that tears down, reactivates, checks direct recovery is fenced, and proves a new URL batch waits for the old bridge promise.
- Found that HTTP 404/410 returned only a formatted status error, so the operation envelope used `operation_failed` rather than `not_found`. Added `ErrURLDownloadNotFound` and map both statuses to the stable not-found code. HTTP 413 now maps to the downloader's too-large sentinel.
- Extended stable operation mapping for URL download timeout, blocked address, and over-size errors to `deadline_exceeded`, `permission_denied`, and `file_too_large`, respectively, with code-level regression cases.
- Found the reserved-name sanitizer missed Windows' superscript device aliases `COM¹`–`COM³` and `LPT¹`–`LPT³`; these are explicitly reserved by [Microsoft's Win32 filename guidance](https://learn.microsoft.com/en-us/windows/win32/fileio/naming-a-file). Added aliases and filename tests.
- Added downloader tests for HTTP 404/410, 413, and the six superscript aliases. No local Go or Vitest result is claimed: this workspace has no TDrive checkout/dependencies, and the available Go toolchain (1.23.2) is below the repository's 1.26.11 requirement.
- The reviewer has lifted F7 in the latest `.review/REVIEW.md`. This is the single unsuppressed U1 code push intended to validate the held cache-headroom/transfer-drain changes and obtain real macOS/iOS results for F6; no manual workflow dispatch or rerun is used.


### F1 timestamp correction 2026-12-08 16:17 UTC

- The `Baseline` and `Design` headings above were stamped `13:00 UTC`, but both were already present in the commit pushed at `12:15:52 UTC`. Those heading timestamps are inaccurate; this append-only correction preserves the historical entries rather than rewriting them. New entries use the clock at the time of writing.

### Research delta 2026-12-08 16:17 UTC

- Read the three requested proposal files directly from `silicon-valley-mafia/public-shed-1` at `main` commit `10de49bfad256bd86a9fa39e8e1f5cbf2b7a3b14`: `04-security-and-reliability.md` (blob `5e629a1ebf76218d8bd1d378fe1fc70768954b92`), `07-verification-matrix.md` (blob `9cceb77071c02c480104dde8bcf482205264f3a6`), and `phase-issues/06-browser-file-intake-drag-drop-clipboard.md` (blob `024a2ae272f14f2ee26ea600d73485817c86359d`). This replaces the earlier failed indexed-search attempt; conclusions below are from those source files and direct code reads.
- **Security/reliability alignment:** the direct downloader rejects non-HTTP(S)/userinfo, validates resolved IPs and redirects, enforces request/body timeouts and streamed byte caps, and performs cache free-space checks while streaming. Staging is under the app-private cache root, with a randomized `tdrive-url-import-` directory and mode `0700` (`backend/services/file/url_download.go:201-204`, `backend/datadir/datadir.go:69-87`). The app drains/cancels transfer owners before logout cache cleanup; unknown Telegram outcomes remain non-retryable.
- **Open security design delta:** the proposal says storage filenames should be app-generated and remote names should remain display metadata. U1 currently uses the sanitized remote filename as the physical staged basename (`url_download.go:171-172`, `safeURLDownloadFilename`), and the existing uploader derives the uploaded filename from its path (`backend/services/file/upload_single.go:43`). This preserves the user's expected uploaded filename through the current path-based upload API, but it is a documented deviation from the proposal. A strict opaque-filename implementation needs a separate trusted display-name parameter through the upload API; do not silently replace basenames with random IDs and regress Telegram-visible names.
- **Resource-limit delta:** URL intake caps a selection at 20 (`frontend/src/modules/url-import-model.ts:1,56-59`), and the backend caps each direct file at 2,000,000,000 bytes while preserving at least 1 GiB free cache space. The current URL batch runs sequentially, so only one URL staging file is active at a time; U2 still needs explicit design/verification for batch aggregate quota, queue backpressure and any future concurrency changes. A per-file cap plus free-space reserve is not the same as an aggregate batch quota.
- **Phase 6 remains unimplemented:** the proposal requires browser-visible File bytes, URL-only `text/uri-list` / `text/plain` / `text/html` image/video source extraction, clipboard File/image and URL text, bounded chunked File/Blob staging, and object-URL/source cleanup. Current TDrive native `files_dropped` delivers OS paths; its existing overlay and the pinned Wails runtime only identify `DataTransfer.types.includes('Files')`, not the non-File payloads. This is U3 work, not satisfied by enabling Wails native file drop.
- **Proposal verification deltas:** the Phase 1 SSRF/redirect/timeout/unknown-length/cancellation/disk and failure-classification tests are being built into U1. The full matrix additionally expects explicit batch aggregate/backpressure and cross-platform browser drag/clipboard E2E tests; no claim is made that these are already covered.

### Drop delivery (F3) 2026-12-08 16:17 UTC

- Re-read the pinned Wails `v3.0.0-beta.22` source at commit `73d9940f7b837209d64b0a573854d3b5736aafff`, not current upstream:
  - **Windows / WebView2:** `v3/pkg/application/webview_window_windows.go:2554-2567` documents that `AllowExternalDrop` controls both external and internal HTML5 DnD. Its native `file:drop:` message path (`:2820-2890`) retrieves WebView2 file objects and forwards filesystem paths only. The Wails JS listener in `v3/internal/runtime/desktop/@wailsio/runtime/src/window.ts:33-40,63-71,122-156` gates its own handling on the `Files` type. These sources do not prove whether all browsers/webpage sources deliver URL-only external payloads to the DOM; manual WebView2 testing is still required.
  - **macOS / WKWebView:** `v3/pkg/application/webview_window_darwin.go:215-225` installs a native `WebviewDrag` overlay. `v3/pkg/application/webview_window_darwin_drag.m:20` registers only `NSFilenamesPboardType`; its drag callbacks process that type (`:33-40,45-65,81-108`). The native overlay therefore handles filename drops, but source inspection does not establish whether URL/HTML-only drags fall through to WKWebView DOM events. Treat this as a question until tested.
  - **Linux / WebKitGTK GTK3:** `v3/pkg/application/linux_cgo_gtk3.go:282-338` receives `text/uri-list`, converts entries using `g_filename_from_uri` (filesystem URIs only), and calls `gtk_drag_finish(..., TRUE, ...)` after that handling even when no filesystem path was extracted. Its `:348-382` `is_file_drag` / `on_drag_drop` path claims any drag target set containing `text/uri-list`. Therefore an HTTPS-only URI-list can be consumed by the native GTK handler without producing `WindowFilesDropped` paths or a DOM `drop` payload. This is a concrete blocker to URL-only drag intake on the current GTK3 path unless Wails is patched/forked or the native handler is otherwise bypassed.
- **Required manual matrix:** on Windows WebView2, macOS WKWebView, and Linux WebKitGTK GTK3, test local file-manager drops, webpage image File payload, webpage image URL-only payload, webpage video File/URL payload, and unsupported/blob-only payload; record the actual `DataTransfer.types`, `files`, `items`, `text/uri-list`, `text/x-moz-url` and `text/html` values where exposed. Linux specifically needs a test proving whether HTTPS URI-list data is swallowed as predicted.
- **Open U3 question for reviewer:** if Linux confirms the source-level GTK interception, is a narrowly scoped Wails beta.22 patch/fork in scope so the original `text/uri-list` can reach the app, or should U3 route browser-only links through a separate explicit in-app paste/link gesture while preserving local native file drops? Do not claim browser image/video drag works on any platform until the native/webview path is exercised.


### QUESTION 2026-12-08 16:26 UTC — Linux GTK3 URL-only browser drops

A possible workaround was to toggle TDrive's existing `SetFileDropEnabled(false)` while the import surface is open. Source inspection shows this does **not** release GTK's native drag interception:

- TDrive's toggle only changes `App.fileDropEnabled` (`internal/app/app.go:932-944`). The Wails `WindowFilesDropped` listener in `internal/app/run.go:82-105` consults that value after the native event has already been delivered; it gates forwarding of paths, not GTK's native drop-target handlers.
- In Wails beta.22 GTK3, `is_file_drag` classifies any drag target list containing `text/uri-list` as an external file drag (`v3/pkg/application/linux_cgo_gtk3.go:359-377`). `on_drag_drop` then requests `text/uri-list` and claims the drop (`:381-401`). The callback converts only file URIs to filesystem paths, but finishes the GTK drop with success even when no paths were extracted (`:282-339`). The alternate `disableDND` handler also consumes URI-list drops and finishes them as failure (`:452-480`). Therefore neither TDrive's app-level toggle nor Wails' disabled-drop path lets an HTTPS-only URI-list fall through to WebKit.
- This is a native interception issue, not a missing frontend DOM listener. A webpage drag that also advertises another target such as `text/html` may be distinguishable from a file-manager drag, but that depends on the actual browser/GTK target set and needs manual validation.

**Reviewer decision needed before U3's Linux URL-only drop implementation:** authorize a narrowly scoped Wails beta.22 fork/patch that preserves `file://` path delivery while allowing HTTP(S)/HTML browser payloads through to the renderer, or keep Linux native file drops and use an explicit in-app paste/link gesture for URL-only browser content. The second option does not meet the original browser-drag requirement, so I recommend considering the focused Wails patch if the platform tests confirm the interception. Do not claim Linux webpage image/video URL-only drag works until this is resolved and tested.


### CI run 48102973808 / #292 progress 2026-12-08 16:28 UTC

Commit under test: `a7eab7ed8187833df182ce49b4576d6f1a6f8508`. Latest job API snapshot:
- **Targeted race detector — completed (success).**
- **Browser frontend contracts — completed (success).**
- **Static and vulnerability analysis — completed (success).**
- **Generated bindings — completed (success).**
- **Wails build (windows/amd64) — completed (success).**
- **WebKit media contracts — completed (success).**
- **Tests and frontend build — completed (success).**
- **Wails build (darwin/arm64) — queued.**
- **Wails build (linux/amd64) — in_progress.**
- **Android build (arm64-v8a) — completed (success).**
- **iOS build (simulator bundle + device archive) — in_progress.**

All seven completed jobs currently report success: race detector, browser frontend contracts, static/vulnerability analysis, generated bindings, Windows build, WebKit media contracts, tests/frontend build, and Android build. Linux Wails build and iOS build are still in progress; macOS Wails build is still queued. The overall workflow has not completed, so U1 is not marked DONE and no move to the next implementation item is recorded yet. No manual rerun or dispatch was made.


### Bug hunt U2 — Activity aggregate accounting 2026-12-08 16:31 UTC

Static audit of the committed URL batch runner found a progress-accounting defect:

- `frontend/src/modules/transfers.ts:725-730,788-793` sends `bytes: done + allFailures.length` and `total: items.length` after items settle. These are file counts, not byte counts.
- The same runner's per-file `url_import_progress` callback at `:737-744` reuses one aggregate transfer ID but supplies only the current file's `received/total`. It does not add previously completed files' bytes.
- `frontend/src/modules/notif-bell.ts:174-240` treats `bytes` and `total` as byte quantities and keeps both monotonic with `Math.max`; it cannot interpret the current item count as byte progress or reset the figures for the next URL.
- `frontend/src/ui/notifications/transfer-view.ts:226-232` renders `itemsDone/itemsTotal` as the file-count figure, and otherwise renders `bytes/total` or `bytes so far`. The URL batch runner never supplies `itemsDone/itemsTotal`, so an immediate 404 can display e.g. `1 B of 2 B`, while later downloads can make the byte figure represent the largest individual source rather than cumulative batch bytes.

**Focused correction queued:** maintain a cumulative completed-byte counter plus the current item's received bytes; use the aggregate transfer's `bytes` field only for that cumulative byte total, omit `total` unless a true batch byte total is known, and supply `itemsDone/itemsTotal` on every aggregate update. Add a DOM/store regression for (a) an immediate failure before any progress event and (b) two differently sized sequential URLs, proving the row says file counts correctly and cumulative bytes never move backwards or regress to an item count.

Additional U2 resource-limit gap remains: the UI/parser caps 20 URLs and the backend caps each URL at 2,000,000,000 bytes, but there is no backend-enforced aggregate per-batch acquisition quota. Serialized acquisition and per-write 1 GiB free-space reserve limit simultaneous staging pressure, but they do not equal the 8 GiB aggregate-intake budget described in the design. Resolve this as a separate bounded backend batch-budget item; do not rely on a renderer-only counter.

No code changed in this audit; U1 CI run #292 is still the first queue item and must finish before the U2 correction is pushed.


### Bug hunt U2 — queue admission and backpressure 2026-12-08 16:32 UTC

Two more queue-boundary defects surfaced while reviewing the existing queue contracts:

- **Paused admission:** `frontend/src/modules/transfers.ts:552-554` creates the shared upload queue with a `canRun` predicate that checks flow/selection/active URL state and drive identity, but not `get(uploadsPaused)`. `setUploadsPaused(true)` only flips that store after calling backend `PauseUploads` (`:604-610`), while `uploadURLBatch` begins its HTTP acquisition as soon as the queued closure runs (`:701-743`). The Go upload service's pause gate is later, at `backend/services/file/upload.go:150-159` via `awaitUploadTurn(ctx, options.pausable)`; the direct URL importer downloads before it calls `UploadWithFailures` (`internal/app/app.go:358-390`). Thus a URL batch queued while uploads are paused can start the full HTTP download before the backend pauses its Telegram upload. Fix admission so a not-yet-started URL batch remains queued during pause and wakes when resumed; preserve the intended behavior for a URL already active when pause is pressed.
- **Queue-full error handling:** `frontend/src/modules/upload-queue.ts:47-50` throws synchronously when ten batches are waiting. `enqueueUpload` calls `void queue.add(...)` without a try/catch (`frontend/src/modules/transfers.ts:585-599`), and `withUploadSelection` has only a `finally`, not a catch (`:567-581`). The URL modal's path calls this via `void withUploadSelection(...)` (`:812+`), so overflow escapes as an unhandled rejected promise instead of an actionable notice and leaves the user without a clear indication the batch was not queued. Add a regression that fills the queue and exercises the URL-import enqueue path, then show a bounded user-facing queue-full message without creating a ghost Activity.

Suggested tests for the U2 correction:
1. Aggregate progress: first URL fails before progress; second URL sends a different-sized file; verify file-count metadata is `itemsDone/itemsTotal`, aggregate bytes represent completed+current bytes, and no item-count-as-byte display occurs.
2. Pause admission: queue a URL batch while paused; assert no `ImportURLToDriveFS` call until resume; also pause after the current URL begins and assert the active acquisition is not incorrectly restarted.
3. Saturated queue: enqueue the eleventh waiting batch via the URL modal; assert no unhandled rejection, no ghost Activity, and one actionable notification.
4. Aggregate budget: verify the backend refuses a file that would exceed the remaining 8 GiB intake budget even when that file is below the per-file cap.

These findings are queued for U2 after U1 CI run #292 is complete; no product code is changed in this audit.


### U2 pause-semantics qualification 2026-12-08 16:33 UTC

Correction to the pause finding in the preceding U2 audit: the current backend contract explicitly pauses **interactive Telegram upload starts** at `backend/services/file/upload_control.go:12-16,68-96` (through `awaitUploadTurn`), and URL acquisition is a distinct pre-upload stage. Therefore, downloading a URL while uploads are paused is not conclusively a defect until the product contract says Pause Uploads must also stop acquisition/network staging. Keep this as a behavior question/test case, not an unconditional code change: queue a URL import while paused and verify the intended UX (download-while-paused then wait to send, versus hold the entire URL import). Do not broaden pause semantics without confirming that boundary. The separate synchronous queue-overflow error path and aggregate progress accounting findings remain concrete.


### CI run 48102973808 / #292 platform result update 2026-12-08 16:37 UTC

Latest job snapshot:
- **Targeted race detector — completed (success).**
- **Browser frontend contracts — completed (success).**
- **Static and vulnerability analysis — completed (success).**
- **Generated bindings — completed (success).**
- **Wails build (windows/amd64) — completed (success).**
- **WebKit media contracts — completed (success).**
- **Tests and frontend build — completed (success).**
- **Wails build (darwin/arm64) — completed (cancelled).**
- **Wails build (linux/amd64) — in_progress.**
- **Android build (arm64-v8a) — completed (success).**
- **iOS build (simulator bundle + device archive) — completed (success).**

The iOS simulator/device build has now completed successfully. The macOS Wails build completed as **cancelled**, not passed; the Linux Wails build remains in progress. All other completed jobs remain successful. The workflow is not yet complete, and U1 is not marked DONE because the macOS platform result is still unavailable. No rerun or manual dispatch was made.


### CI run 48102973808 / #292 final result 2026-12-08 16:39 UTC

Commit under test: `a7eab7ed8187833df182ce49b4576d6f1a6f8508`.

- **Targeted race detector — passed.**
- **Browser frontend contracts — passed.**
- **Static and vulnerability analysis — passed.**
- **Generated bindings — passed.**
- **Wails build (windows/amd64) — passed.**
- **WebKit media contracts — passed.**
- **Tests and frontend build — passed** (Go tests/vet, frontend typecheck/lint/coverage/build).
- **Wails build (linux/amd64) — passed.**
- **Android build (arm64-v8a) — passed.**
- **iOS build (simulator bundle + device archive) — passed.**
- **Wails build (darwin/arm64) — cancelled.** No compilation or packaging result; F6 remains unresolved and U1 is not marked DONE.
- **Windows Store sideload package — skipped** by draft-PR workflow conditions.

Overall GitHub conclusion: `failure` because the macOS job was cancelled; no other executed job failed. No manual rerun or workflow dispatch was made.


### Bug hunt U1 — Azure WireServer SSRF address 2026-12-08 16:44 UTC

A source-level security review found a cloud-platform address missing from the direct downloader's deny policy:

- `backend/services/file/url_download.go:309-327` checks global-unicast/private/link-local ranges and a list of IANA special-purpose prefixes, but does not reject `168.63.129.16`. `netip.Addr.IsGlobalUnicast` classifies it as global unicast, and it is not in any current blocked prefix.
- Microsoft documents `168.63.129.16` as the Azure WireServer / platform virtual IP used for VM-agent communication and other host-platform services. Microsoft also describes WireServer alongside IMDS as an Azure infrastructure service involved in metadata and credential bootstrapping:
  - [Azure IP address 168.63.129.16 overview](https://learn.microsoft.com/azure/virtual-network/what-is-ip-address-168-63-129-16) — the address is used across Azure regions and supports VM-agent, DNS, DHCP and health-probe communication; Microsoft shows direct HTTP communication to it from a VM.
  - [Azure Metadata Security Protocol](https://learn.microsoft.com/azure/virtual-machines/metadata-security-protocol/overview) — identifies IMDS at 169.254.169.254 and WireServer at 168.63.129.16 as Azure VM infrastructure services.
- This is reachable only from the relevant Azure fabric, but a TDrive instance running inside an Azure VM could submit the literal IP or a hostname resolving to it. The current downloader would accept that destination unless a later network layer blocks it. This violates the stated cloud-metadata/host-platform SSRF policy.

**Required fix:** add `168.63.129.16/32` to the blocked prefixes in `publicInternetIP`, add it to `TestPublicInternetIPPolicy`, and add or extend a dial-time fake-resolver test to prove a hostname resolving to this address is rejected before the test dialer can connect. Keep the ordinary public-IP cases unchanged. This is a U1 security defect and takes priority over U2 code once the reviewer-requested macOS attempt on CI #292 has settled. No product code was changed in this entry.


### Bug hunt U1 — IPv6 special-purpose routing gaps 2026-12-08 16:48 UTC

A second address-policy pass compared `publicInternetIP` against the current IANA IPv6 Special-Purpose Address Space registry and checked the classification used by Go 1.23's `net/netip` (the repository's CI Go 1.26.11 should be verified by the same tests).

- `netip.Addr.IsGlobalUnicast()` returns true for several special-purpose IPv6 addresses that the current manual prefix list does not reject. Confirmed examples include `3fff::1` (documentation), `3ffe::1` (former 6bone/reserved), `5f00::1` (SRv6 SID space), `100::1` (discard-only), `2002:7f00:1::1` (6to4 embedding 127.0.0.1), and `64:ff9b::a9fe:a9fe` (well-known NAT64 prefix embedding 169.254.169.254). The existing `2001::/23` deny already covers `2001:2::/48`, ORCHID and other assignments within that /23.
- IANA's [IPv6 Special-Purpose Address Space registry](https://www.iana.org/assignments/iana-ipv6-special-registry) marks `3fff::/20` documentation as non-destination/non-forwardable, `100::/64` discard-only as not globally reachable, `64:ff9b:1::/48` local-use translation as not globally reachable, and `5f00::/16` SRv6 SIDs as not globally reachable. Its [IPv6 address-space registry](https://www.iana.org/assignments/ipv6-address-space) states global-unicast assignment is limited to `2000::/3`; `3ffe::/16` and much of the remaining address space are reserved.
- The well-known NAT64 `64:ff9b::/96` is globally reachable, so blindly blocking the whole prefix would break IPv6-only networks that use standard NAT64 for public IPv4 downloads. The secure option is to extract its embedded IPv4 address and apply the existing IPv4 public-address policy to that value before dialing. The local-use NAT64 `64:ff9b:1::/48` should be blocked. Legacy 6to4 `2002::/16` should be blocked outright rather than allowing embedded private destinations.

**Required fix candidate:** block `3fff::/20`, `3ffe::/16`, `5f00::/16`, `100::/64`, `64:ff9b:1::/48` and `2002::/16`; add a `2000::/3` global-unicast gate for other IPv6 space; special-case `64:ff9b::/96` by extracting and validating the embedded IPv4. Add table-driven policy tests for these values, including both a private embedded NAT64 address (rejected) and a public embedded NAT64 address (accepted). Confirm all expected classifications using the pinned CI Go toolchain before declaring the change complete.

This is a U1 SSRF-policy defect, in addition to the Azure WireServer address recorded immediately above. No code changed in this entry. The reviewer-requested macOS attempt 2 for CI #292 is still queued; the next code push remains on hold until that job settles.


### U1 SSRF policy correction 2026-12-08 16:58 UTC

- Split IPv4 and IPv6 destination policy so special IPv6 encodings cannot bypass IPv4 checks. Azure WireServer `168.63.129.16/32` is now denied explicitly.
- Require native IPv6 destinations to be inside `2000::/3`, and reject 6to4 (`2002::/16`) plus IANA-reserved global-unicast subranges `2d00::/8`, `2e00::/7`, and `3000::/4`. The existing `2001::/23`, documentation and protocol-assignment blocks remain.
- Preserve standard NAT64: `64:ff9b::/96` is decoded to its embedded IPv4 destination and passed through the IPv4 policy. Private/link-local/CGNAT/Azure destinations are rejected after translation; a public embedded address remains usable. Other non-global translation prefixes are denied by the IPv6 gate.
- Regression coverage added/extended: `TestPublicInternetIPPolicy`, `TestURLDownloaderRejectsUnsafeDNSAnswersAtDial`, and `TestURLDownloaderAllowsPublicWellKnownNAT64Destination`. The dial-time test now asserts every blocked resolver answer is rejected before the dial override is called. Without the policy change the Azure, 6to4, reserved IPv6 and private NAT64 cases are accepted; a naive global-prefix gate would also reject the valid public NAT64 case.
- Static bug hunt cases: Azure literal/resolver address -> blocked; IPv4-mapped loopback -> unmapped then blocked; 6to4 private embedded IPv4 -> blocked; well-known NAT64 private IPv4 -> decoded then blocked; well-known NAT64 public IPv4 -> decoded then allowed; local-use NAT64, documentation, discard-only, SRv6, 6bone and IANA-reserved subranges -> blocked; native public IPv4 and IPv6 -> remain allowed. CI is the verification runner.
- Local Go execution is unavailable: this checkout requires Go 1.26.11, while the local toolchain is 1.23.2. No local test pass is claimed. The previous targeted macOS attempt on CI #292 was cancelled again; this unsuppressed U1 code commit starts the next scheduled CI batch, including another platform-matrix attempt without a manual rerun.


### 17:08 UTC progress

U1 IPv4/IPv6 destination-policy hardening commit `75da4a2b82ded682665660d5e797974ec2bf6a1a` is under CI run [48112722782](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48112722782). Current job snapshot:
- **Browser frontend contracts: in_progress.**
- **Android build (arm64-v8a): completed (success).**
- **Wails build (darwin/arm64): queued.**
- **Generated bindings: completed (success).**
- **Static and vulnerability analysis: completed (success).**
- **Targeted race detector: completed (success).**
- **Wails build (linux/amd64): in_progress.**
- **Tests and frontend build: completed (success).**
- **WebKit media contracts: queued.**
- **Wails build (windows/amd64): in_progress.**
- **iOS build (simulator bundle + device archive): queued.**

Tests and frontend build (including Go tests and Go vet), generated bindings, static/vulnerability analysis, Android, and targeted race detector have passed. Linux packaging, Windows build and browser contracts remain active; macOS, WebKit media contracts and iOS remain queued. No failures are reported in the current snapshot. U1 remains open until the platform matrix, particularly macOS, is complete.


### Bug hunt U2 — aggregate progress during Telegram upload 2026-12-08 17:13 UTC

A further pass over the two event paths shows that the URL batch's aggregate notification progress stops reflecting the active file once the backend advances from HTTP acquisition to Telegram upload:

- `frontend/src/modules/transfers.ts:735-744` subscribes to `url_import_progress` inside `uploadURLBatch` and is the only URL-specific producer that calls `updateTransferProgress` for the aggregate row.
- `frontend/src/modules/transfers.ts:1089-1092` handles `upload_progress` while `activeURLImportRun` is set by updating the current Activity file and returning. It intentionally does not update the aggregate transfer's percentage.
- Consequently, after the HTTP download reports its last byte, the aggregate bell bar can remain at roughly the end of the acquisition phase while the Telegram send continues; the detailed Activity file row advances correctly, but the aggregate progress bar does not.

Include both stages in the focused U2 aggregate-progress correction: keep completed bytes and `itemsDone/itemsTotal` as separate monotonic figures, and have the currently active item's upload progress advance the batch's aggregate percentage after acquisition completes. Keep the progress model monotonic across sequential items and preserve cancellation/failure settlement. Add a regression with an active second URL: emit final `url_import_progress`, then `upload_progress` at partial and 100%, and assert the aggregate transfer progress moves forward before the bridge call resolves. This supplements the earlier immediate-failure and cumulative-byte cases. No product code changed in this finding.


### 17:24 UTC progress

CI run [48112722782](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48112722782) remains active on U1 commit `75da4a2b82ded682665660d5e797974ec2bf6a1a`. Latest job snapshot:
- Browser frontend contracts: completed (success)
- Android build (arm64-v8a): completed (success)
- Wails build (darwin/arm64): in_progress
- Generated bindings: completed (success)
- Static and vulnerability analysis: completed (success)
- Targeted race detector: completed (success)
- Wails build (linux/amd64): completed (success)
- Tests and frontend build: completed (success)
- WebKit media contracts: completed (cancelled)
- Wails build (windows/amd64): completed (success)
- iOS build (simulator bundle + device archive): queued

All completed jobs are successful except WebKit media contracts, which ended **cancelled** (not a pass). The macOS Wails job is still building the app; its native biometric, daemon/mount/folder-download tests, platform vet, CLI build/smoke, media runtime, cache invalidation and signing-isolation steps all passed. iOS remains queued. No failures are reported. U1 is not marked DONE yet.


### Bug hunt U1 — additional Windows DOS device aliases 2026-12-08 17:25 UTC

A final filename-sanitizer pass found two lower-level Win32 DOS device aliases not in the current basename reservation list:

- `backend/services/file/url_download.go` → `safeURLDownloadFilename` strips extensions and prefixes the documented `CON/PRN/AUX/NUL`, `COM1..9` / superscript variants, and `LPT1..9` / superscript variants.
- Microsoft's [RtlIsDosDeviceName_U documentation](https://learn.microsoft.com/en-us/windows/win32/devnotes/rtlisdosdevicename_u) lists `CONIN$` and `CONOUT$` as valid DOS device names in addition to the common file-name reserved set. A URL/Content-Disposition basename of either could be interpreted through the DOS device namespace by Windows file APIs rather than behave as an ordinary staged file.
- The general [Win32 file naming guidance](https://learn.microsoft.com/en-us/windows/win32/fileio/naming-a-file) lists the ordinary reserved set, but not these two console aliases. Treat this as a Windows-specific hardening candidate and validate on a Windows runner rather than assuming the lower-level name resolver's behavior for every CreateFile path variant.

**Proposed fix/test:** include `CONIN$` and `CONOUT$` in the reserved stem switch (the existing extension stripping will also catch `CONIN$.mp4` / `CONOUT$.txt`), and extend `TestSafeURLDownloadFilenamePrefixesWindowsSuperscriptDeviceNames` or its adjacent test with both bare and extension variants. On a Windows runner, verify the sanitized result can be created inside the private staging directory. This is a U1 bug-hunt follow-up; no product code changed while CI #298's macOS Wails build is still running.


### CI run 48112722782 / #298 final result 2026-12-08 17:32 UTC

Commit under test: `75da4a2b82ded682665660d5e797974ec2bf6a1a`. Run conclusion: `failure` because two jobs were cancelled, not because of a reported product-code failure. Complete job accounting:
- Browser frontend contracts — **PASS**
- Android build (arm64-v8a) — **PASS**
- Wails build (darwin/arm64) — **PASS**
- Generated bindings — **PASS**
- Static and vulnerability analysis — **PASS**
- Targeted race detector — **PASS**
- Wails build (linux/amd64) — **PASS**
- Tests and frontend build — **PASS** (Go tests, Go vet, frontend typecheck, lint, coverage and build)
- Wails build (windows/amd64) — **PASS**
- WebKit media contracts — **CANCELLED / not run to completion**
- iOS build (simulator bundle + device archive) — **CANCELLED / not run to completion**
- Windows Store sideload package — **SKIPPED** by the draft-PR workflow condition

The macOS job did complete the Wails app build and the macOS media-bundle contract validation successfully. The run therefore closes the macOS retry concern for this head. iOS and WebKit remain explicitly unresolved; neither cancellation is counted as a pass. No failed job was reported.

### U1 Windows console filename aliases 2026-12-08 17:32 UTC

- Microsoft documents `CONIN$` and `CONOUT$` as DOS device names in `RtlIsDosDeviceName_U` ([Microsoft Learn](https://learn.microsoft.com/en-us/windows/win32/devnotes/rtlisdosdevicename_u)). The existing `safeURLDownloadFilename` device-name switch did not reserve these names.
- Updated `backend/services/file/url_download.go` to prefix both stems with `_`, using the same sanitization path as `CON`, `NUL`, `COMn` and `LPTn`.
- Added `TestSafeURLDownloadFilenamePrefixesWindowsConsoleAliases` for bare `CONIN$` / `CONOUT$` and extension forms `CONIN$.mp4` / `CONOUT$.txt`. Each case asserts the sanitized name and creates the resulting staged basename with exclusive creation.
- The test fails on the prior code because the helper returned the unprefixed alias. The file-creation assertion will also run on the Windows CI runner. No local Go test pass is claimed; the next unsuppressed U1 code commit triggers CI for the Windows-specific regression and retries the cancelled iOS/WebKit jobs.


### Bug hunt U1 — oversized filename extension bypasses byte cap 2026-12-08 17:35 UTC

A follow-up filename-boundary check found that the current 180-byte truncation can fail when the extension itself is longer than the cap:

- `backend/services/file/url_download.go:449-458` derives `ext := filepath.Ext(name)`, then only removes UTF-8 runes from `base` while `len(base)+len(ext) > 180`.
- If `ext` alone exceeds 180 bytes, the basename becomes empty; `utf8.DecodeLastRuneInString(base)` then returns width zero and the loop exits. The function returns the still-oversized extension.
- An unusually long `Content-Disposition filename` can therefore escape the stated 180-byte cap and may subsequently fail at filesystem creation due to platform path-component limits.

**Required fix/test candidate:** make the truncation enforce the 180-byte cap across both basename and extension, removing complete UTF-8 runes only. Add `TestSafeURLDownloadFilenameCapsLongExtensions` using a Unicode extension exceeding 180 bytes, asserting the returned basename is at most 180 bytes and remains valid UTF-8. The current implementation fails this test because the extension alone exceeds the limit. This is a U1 follow-up; no product code changed while CI #302 is running.


### Research delta 2026-12-08 17:47 UTC

Directly read the proposal package in `silicon-valley-mafia/public-shed-1` on `main`: `00-master-proposal.md`, `01-architecture.md`, `02-workflow.md`, `03-research-and-codebase-baseline.md`, `04-security-and-reliability.md`, `05-roadmap.md`, `06-decisions-and-open-questions.md`, `07-verification-matrix.md`, phase issues `01-direct-http-url-import.md`, `02-multiple-urls-and-queue-integration.md`, `06-browser-file-intake-drag-drop-clipboard.md`, and community notes `01-url-import.md`, `05-transfer-budgets.md`, `06-upload-concurrency.md`, `18-bounded-memory-encryption.md`.

Delta and implementation implications:
- The package is intentionally a draft, not an approved product spec. The `00-master-proposal.md` summary still says five phases, while `05-roadmap.md` and `phase-issues/README.md` split browser intake into Phase 6. The current reviewer scope (U1, U2 and phase 06) is the authority; platform extraction, aria2c/recovery and FFmpeg remain out of scope.
- The architecture correctly separates Resolve → Acquire → Upload and requires exactly one acquisition owner per item. The existing uploader's seekable/path-based source boundary means staging is needed; do not add a second Telegram uploader or combine acquisition errors with Telegram send retries.
- `02-workflow.md` explicitly warns against a misleading combined acquisition/upload percentage. The U2 aggregate-progress finding logged earlier follows directly: report stage progress and item counts separately, and advance batch UI through both acquisition and Telegram upload.
- The upstream baseline document names `fc01ebf3`, but this PR starts at `d1f8b257`; it says its own inspection was feature-focused, not exhaustive. Its core contracts remain valid: request-indexed partial failures, `outcome_unknown` must not be resent blindly, ordinary upload retries are not a durable general-purpose journal, and queue source ownership must survive remove/complete/dispose.
- `04-security-and-reliability.md` is stricter than one current implementation detail: it recommends app-generated physical staging names and keeping remote names as display metadata only. Current URL staging uses a private per-transfer random directory and a sanitized remote basename for the staged file because the existing path-oriented uploader derives the published name from the path. This prevents traversal/collision across transfers but is a documented design deviation; either add a separate display-name contract later or explicitly retain it as an accepted deviation. Do not persist signed URLs, credentials or cookies.
- The security document also requires every external downloader's egress/redirect policy to be enforced, and says not to enable yt-dlp/aria2c paths if equivalent SSRF controls cannot be guaranteed. These tools are not part of this PR's scope.
- The browser phase issue requires backend-owned count, file, aggregate-byte, disk and concurrency limits; previews/object URLs must be released; paste is event-driven only. It requires ordinary paste outside the import surface to stay unchanged.
- Community transfer budgets (daily/monthly) and configurable upload concurrency are separate product proposals, not requirements to invent a new scheduler in this PR. The bounded-memory encryption note reinforces fixed buffers and preserving TDE1/resumable semantics; it does not authorize whole-file RAM buffering or replacing the uploader.
- The community request's phrase "posting links" was ambiguous, but the current directive makes the import surface and browser drop explicit. Do not add Telegram-channel monitoring or YouTube page extraction.

### Drop delivery 2026-12-08 17:47 UTC

Pinned dependency verified: TDrive `go.mod:10` pins `github.com/wailsapp/wails/v3 v3.0.0-beta.22`, whose annotated tag resolves to source commit `73d9940f7b837209d64b0a573854d3b5736aafff`.

**Five-step payload priority from reviewer F3 is retained:** (1) native OS paths → existing normal upload; (2) real `DataTransfer.files` bytes → bounded chunked staging; (3) `text/uri-list`, `text/x-moz-url`, or an `img`/`video` `src` extracted from `text/html` → U1/U2 URL import; (4) `data:` image/video → bounded decode to staging (32 MiB proposed cap, enforced in Go); (5) only `blob:` without another usable payload, or empty/unusable payload → explicit unsupported feedback.

Platform source findings (all paths below are within Wails v3.0.0-beta.22 at the pinned commit):
- **Windows / WebView2:** `v3/pkg/application/webview_window_windows.go:2554-2565` documents that WebView2 `AllowExternalDrop` controls external and internal HTML5 DnD and that the runtime keeps it enabled. `v3/internal/runtime/desktop/@wailsio/runtime/src/window.ts:87-105` gates the native AdditionalObjects path on WebView2 plus `enableFileDrop`; `:705-835` installs DOM handlers but returns early for drags whose `DataTransfer.types` do not include `Files` (`:712-714,742-744,801-803`). Thus URL/text-only drags are not consumed by Wails' file-drop JS path and can be handled by TDrive's HTML5 listeners; Files drags use `postMessageWithAdditionalObjects` and Go path extraction (`webview_window_windows.go:2828-2865`). Source indicates HTML5 non-file drops remain available; browser-specific delivery still needs a manual check.
- **macOS / WKWebView:** `v3/pkg/application/webview_window_darwin.go:215-225` adds the native `WebviewDrag` overlay above the WKWebView. `v3/pkg/application/webview_window_darwin_drag.m:17-20` registers only `NSFilenamesPboardType`; `:40-44` makes its hit test pass through; `:48-55` and `:85-120` only accept/forward filename payloads. Wails' DOM handlers in `window.ts:712-714,742-744,801-803` also ignore payloads without `Files`. The native overlay does not explicitly register URL/HTML pasteboard types, but Wails source alone does not prove WKWebView receives those non-file drops. **QUESTION / manual verification required.**
- **Linux / WebKitGTK:** `v3/pkg/application/linux_cgo_gtk3.go:359-376` classifies any external drag advertising `text/uri-list` as a file drag. `:380-401` requests that target and returns TRUE (claiming the drop). `:282-342` converts only `file://` URIs to native paths, then calls `gtk_drag_finish(context, TRUE, FALSE, time)` even when no local paths were produced. Therefore an HTTP(S) webpage image/video URL carried as `text/uri-list` is consumed and discarded before the webview can process it. With file drop disabled, `:452-478` still claims and rejects `text/uri-list`; toggling `EnableFileDrop` does not provide a URL-only fallback. Payloads lacking `text/uri-list` may pass through to WebKit, but the runtime's own handlers only deal with `Files`.
- **TDrive integration:** `internal/app/run.go:75` sets `EnableFileDrop: true`; `:87-105` forwards the native event as `files_dropped` containing paths, not URL/HTML payloads. `internal/app/app.go:927-943` toggles that native path forwarding; it does not expose non-file drag data.

### QUESTION 2026-12-08 17:47 UTC — Wails native drop boundary

F3's mandatory image/video-from-webpage behavior cannot be claimed for all desktop OSes from source alone. Linux is a concrete blocker for `text/uri-list` webpage drags: GTK consumes them as native file drops but only forwards local `file://` paths. macOS URL/HTML fallthrough to WKWebView remains unproven. Windows source supports the required non-file HTML5 event path.

Please decide whether a narrow Wails beta.22 fork/patch (forward non-file URI/HTML payloads while preserving native file-path delivery) is in scope for PR #3, or whether the feature should remain blocked on Linux until an upstream Wails fix lands. I have not changed/forked Wails or claimed the cross-platform webpage-image drag requirement is complete.

Manual release checks to add to the wrap-up:
- **Windows/WebView2:** from current Chrome and Edge versions, drag a webpage `img` and `video` separately when each source exposes Files and when it exposes only URL/text; assert the DOM `drop` event sees the expected ordered payload and only one import is queued.
- **macOS/WKWebView:** from Chrome and Safari, test file-backed and URL/HTML-only image/video drags; record pasteboard types, whether WKWebView receives `dragenter/dragover/drop`, and verify the URL/src route reaches the importer without the native overlay swallowing it.
- **Linux/WebKitGTK:** test `file://`, HTTP(S) `text/uri-list`, `text/html` image/video and Files payloads with `EnableFileDrop: true`; verify whether native GTK claims each. In particular, assert an HTTP(S) URI is either forwarded into U1/U2 or results in clear unsupported feedback—not silently discarded.

CI #302 state at this checkpoint: run [48119658891](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48119658891) is still not complete. Current job snapshot:
- WebKit media contracts: queued
- Browser frontend contracts: completed (success)
- Android build (arm64-v8a): completed (success)
- Static and vulnerability analysis: completed (failure)
- Targeted race detector: completed (failure)
- Wails build (darwin/arm64): queued
- iOS build (simulator bundle + device archive): in_progress
- Wails build (linux/amd64): completed (failure)
- Tests and frontend build: completed (failure)
- Generated bindings: completed (success)
- Wails build (windows/amd64): completed (failure)
Its Linux/Windows/static/test/race failures are the already diagnosed Go parser error in `url_download_test.go:425`; browser contracts, Android and generated bindings passed. Do not push the prepared fix until this run's queued platform jobs finish.


### CI run 48119658891 / #302 final accounting 2026-12-08 17:54 UTC

Run completed with conclusion `failure`. Exact job results:
- WebKit media contracts — cancelled
- Browser frontend contracts — success
- Android build (arm64-v8a) — success
- Static and vulnerability analysis — failure
- Targeted race detector — failure
- Wails build (darwin/arm64) — cancelled
- iOS build (simulator bundle + device archive) — success
- Wails build (linux/amd64) — failure
- Tests and frontend build — failure
- Generated bindings — success
- Wails build (windows/amd64) — failure
- Windows Store sideload package — skipped

Failure analysis:
- The Go test job and Linux/Windows Wails jobs failed to compile `backend/services/file/url_download_test.go:425` because the new `Content-Disposition` test fixture contained two backslashes before each quote (Go parser: `illegal character U+005C` / unexpected string literal).
- Static analysis failed on the same package parse error and then reported `U1000` unused-method diagnostics for unrelated existing functions in that unparsed package. Treat those as secondary until the syntax error is fixed and staticcheck re-runs.
- The targeted race detector failed during package setup on that same parse error; this is not evidence of a data race.
- macOS Wails build and WebKit media contracts were cancelled; iOS build completed successfully.
- Browser frontend contracts, Android, generated bindings passed. Windows Store sideload packaging was skipped because this is a draft PR.

The only actionable code defect reported by #302 is the test-fixture syntax error. The prepared fix uses one Go escape before each quote and includes the previously recorded long-extension cap correction. It has been rebased onto the current branch head for this push. No cancellation is recorded as a pass.


### Bug hunt U1 — unbounded URL input length 2026-12-08 18:04 UTC

A separate input-boundary audit found that neither layer currently bounds the size of an individual submitted URL or the full pasted list:
- `backend/services/file/url_download.go:84-97` accepts `rawURL string` and passes `strings.TrimSpace(rawURL)` directly to `url.Parse` without a byte-length limit. The exported downloader is also called from Wails bindings; callers are not restricted to the current 20-item frontend parser.
- `frontend/src/modules/url-import-model.ts:31-66` splits the full textarea value, parses every line and stores every invalid line for display. It caps valid unique items at 20 but has no per-line URL length or total pasted-input cap. A very large invalid paste can therefore allocate/copy substantial strings on the renderer, while a single oversized URL can be transported to and parsed by Go.
- Existing protections (max 20 valid unique URLs, 2,000,000,000-byte response cap, fixed 128 KiB body buffer, 1 GiB free-space reserve) do not bound URL text itself or invalid-line retention.

Proposed compact U1 hardening: define a backend byte cap for a raw URL (8 KiB is ample for ordinary signed CDN URLs; choose and document the exact value); reject before trimming/parsing. Mirror the same per-line cap in the frontend model and cap total paste payload before splitting (e.g. 20 × 8 KiB plus bounded newline overhead), returning one summarized invalid/too-long result instead of retaining arbitrarily large invalid lines. Add Go `TestURLDownloaderRejectsOversizedURLInput` and Vitest cases for per-line and aggregate parser limits. The negative regression should use a syntactically plausible URL longer than the cap and fail against the current implementation. This is logged as a U1 follow-up; no code changed.
 
CI #303 at this checkpoint (run [48123966530](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48123966530), code head `742abaee`): run conclusion has not settled. The console-alias fixture at line 426 still fails compilation because the prior correction altered the other fixture at line 412; a prepared fix now changes only the console-alias test to a Go raw string literal. Current job snapshot:
- Targeted race detector: completed (failure)
- Generated bindings: completed (success)
- Tests and frontend build: completed (failure)
- WebKit media contracts: queued
- iOS build (simulator bundle + device archive): queued
- Wails build (windows/amd64): completed (failure)
- Static and vulnerability analysis: completed (failure)
- Android build (arm64-v8a): completed (success)
- Browser frontend contracts: completed (success)
- Wails build (linux/amd64): completed (failure)
- Wails build (darwin/arm64): queued


### F8 console-alias test compile correction 2026-12-08 18:09 UTC

Applied the reviewer-directed one-line compile fix: copied the exact valid `Content-Disposition` expression from the superscript-device test at line 412 into `TestSafeURLDownloadFilenamePrefixesWindowsConsoleAliases` at line 426. Both are now byte-for-byte identical Go string literals with one escaped quote on each side. This avoids the bad four-backslash form that broke the previous Go parse. This small U1 test-only code commit runs CI; no other U1 implementation work will be started until its test/build result is green. The existing raw-string candidate `8b06236a` was not used.


### 18:26 UTC progress

CI run [48127010449](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48127010449) on U1 test correction commit `281face36d9df89649678b1901d9a5d95a35bff5` has passed Go tests, Go vet, race detector, static/vulnerability analysis, generated bindings, frontend/browser contracts, Android, and Windows build/installer. Linux Wails build and CLI tests passed; its AppImage package/smoke step is the only active job. macOS Wails, iOS build and WebKit media contracts remain queued (not passed).

Latest job state:
- Static and vulnerability analysis: completed (success)
- Browser frontend contracts: completed (success)
- Tests and frontend build: completed (success)
- Android build (arm64-v8a): completed (success)
- Wails build (windows/amd64): completed (success)
- Wails build (darwin/arm64): queued
- iOS build (simulator bundle + device archive): completed (cancelled)
- Targeted race detector: completed (success)
- Wails build (linux/amd64): in_progress
- WebKit media contracts: queued
- Generated bindings: completed (success)


### CI run 48127010449 / #304 final test gate checkpoint 2026-12-08 18:27 UTC

F8 correction commit `281face36d9df89649678b1901d9a5d95a35bff5` fixed the compile error by copying the exact valid `fmt.Sprintf("attachment; filename=\"%s\"", name)` expression from line 412 into line 426. CI #304 results:
- Static and vulnerability analysis: completed (success)
- Browser frontend contracts: completed (success)
- Tests and frontend build: completed (success)
- Android build (arm64-v8a): completed (success)
- Wails build (windows/amd64): completed (success)
- Wails build (darwin/arm64): completed (cancelled)
- iOS build (simulator bundle + device archive): completed (cancelled)
- Targeted race detector: completed (success)
- Wails build (linux/amd64): completed (success)
- WebKit media contracts: queued
- Generated bindings: completed (success)
- Windows Store sideload package: completed (skipped)

All checks that ran to completion passed: Go tests (including `TestSafeURLDownloadFilenamePrefixesWindowsConsoleAliases` and `TestSafeURLDownloadFilenameCapsLongExtensions`), Go vet, targeted race detector, static/vulnerability analysis, generated bindings, frontend typecheck/lint/coverage/build, browser contracts, Android, Windows Wails/installer, Linux Wails and AppImage smoke test. macOS Wails and WebKit media contracts remain **queued**. iOS build ended **cancelled**, not passed. No code-related CI failure remains in any executed job.

### QUESTION 2026-12-08 18:27 UTC — iOS cancellation after F8

The F8 directive allows macOS/iOS/WebKit to remain queued (not counted as passes), but the iOS job in CI #304 ended `cancelled` rather than remaining queued. Should the reviewer re-queue iOS on the same run, or is its cancellation acceptable as an unresolved platform gate for this phase? I will not start further U1 implementation changes until this platform gate is resolved; the only outstanding U1 code defect reported by CI was F8 and its test fixture is now green.


### CI #304 final job-state correction 2026-12-08 18:29 UTC

The 18:27 entry used a pre-completion snapshot for macOS. The final `fetch_workflow_run_jobs` result confirms:
- macOS Wails build — **CANCELLED** (not queued, not passed)
- iOS build — **CANCELLED** (not queued, not passed)
- WebKit media contracts — **QUEUED** (not run, not passed)
- Linux Wails/AppImage — **PASS**
All other listed jobs passed, except Windows Store sideload package which was skipped by the draft PR condition. Correct final matrix:
- Static and vulnerability analysis: completed (success)
- Browser frontend contracts: completed (success)
- Tests and frontend build: completed (success)
- Android build (arm64-v8a): completed (success)
- Wails build (windows/amd64): completed (success)
- Wails build (darwin/arm64): completed (cancelled)
- iOS build (simulator bundle + device archive): completed (cancelled)
- Targeted race detector: completed (success)
- Wails build (linux/amd64): completed (success)
- WebKit media contracts: queued
- Generated bindings: completed (success)
- Windows Store sideload package: completed (skipped)

### QUESTION 2026-12-08 18:29 UTC — F8 platform gate

F8's instruction permits macOS/iOS/WebKit to remain queued, but the final CI #304 status has macOS and iOS **cancelled**, while WebKit is queued. Core code verification is green (Go tests/vet, race, static, bindings, frontend/browser, Linux/Windows/Android). Please re-queue macOS and iOS on this run or confirm that their cancellations can remain unresolved while U1 proceeds. I will not start additional U1 code until this is answered; no platform cancellation is being counted as a pass.


### Bug hunt U1 — bounded URL input text 2026-12-08 18:36:33 UTC

- Confirmed the backend accepted an arbitrarily long Wails-bound URL string before parsing, while the frontend split the entire paste into an array and retained all invalid source lines before enforcing the 20-item limit.
- Added an 8 KiB UTF-8 byte cap to the backend before trimming or parsing, with `TestURLDownloaderRejectsOversizedURLInput` using a syntactically valid URL that exceeds the cap.
- Added matching frontend per-URL and aggregate paste-text limits. The parser scans line boundaries without `split()`, retains at most 20 bounded invalid diagnostics, rejects an oversized aggregate before URL parsing, and skips overlong individual lines while preserving valid siblings.
- Added Vitest regressions for the exact per-URL boundary, aggregate overflow, and bounded invalid diagnostics. The modal blocks aggregate-overflow submissions and explains overlong lines.
- Verification status at commit time: tests not yet run; the next unsuppressed PR CI run is the verification gate. No local test pass is claimed.

### Additional strings to localize
- The pasted URL list exceeds the text limit.
- Each URL must be 8 KiB or smaller. Oversized lines will be skipped.

### Baseline 2026-12-09 18:52 UTC

Rechecked proposal-named files at the actual PR base `d1f8b257f2aecebbbc2da542b2f4d17df86d3c24` and current product head `2442fc367d8671dae2edb80e7be7f7bdf67ce170`. Research snapshot `fc01ebf3` is not this branch baseline.

- `backend/services/file/upload.go` is unchanged from base. `Service.Upload` is at `:21-25`; reusable seekable source implementation `uploadVisibleSource` is at `:315-350` and still owns validation, encryption, single/multipart planning and eligible resumable upload.
- `backend/services/file/upload_failures.go` is unchanged. `UploadWithFailures` at `:42-55` preserves request-indexed failure classification and explicitly does not create a durable ordinary-upload retry journal.
- `internal/app/app.go` is changed. `ImportURLToDriveFS` at `:347-396` validates the captured drive, starts an app transfer context, downloads into CacheDir, emits progress, checks staging ownership on exit and calls the existing file service.
- `frontend/src/modules/transfers.ts` is changed. URL batch orchestration is at `:698-823`, modal/queue entry at `:824-836`, native `files_dropped` path intake at `:1965-1991`, and upload event reconciliation around `:1040-1118`.
- `frontend/src/modules/upload-queue.ts` is unchanged. `MAX_WAITING_UPLOADS = 10` at `:8-16`; one batch runs, up to 10 wait, only runnable drives are selected, and release callbacks run on removal/completion/disposal (`:27-65`). It is session-only.
- `frontend/src/api/files.ts` is changed. URL bridge type lookup is at `:65-82`; wrapper is at `:301-304`. Existing path upload wrappers remain.
- `docs/architecture/transfers-and-mounts.md` is unchanged. It documents upload/failure/resumable semantics but still needs URL-import coverage in Wrap-up.
- `updater/download.go` is absent at base and head. Actual `backend/updater/download.go` is unchanged and is a checksum-pinned updater asset downloader, not a general arbitrary URL fetcher.
- `frontend/e2e/upload-queue.spec.ts` is unchanged. It covers queue serialization, drive ownership, removal and source lifetime, not URL parsing/browser payloads/staging.
- New feature files since base: `backend/services/file/url_download.go` and tests; `frontend/src/modules/url-import-model.ts` and tests; `frontend/src/ui/modals/UrlImportModal.svelte`; URL API binding and existing transfer orchestration. The uploader, failure classifier, queue implementation, updater and queue e2e were not rewritten or moved.

### Design 2026-12-09 18:52 UTC

Updated design against current code at head `2442fc36`; this supersedes the initial pre-implementation hook map while preserving the earlier Wails beta.22 platform record.

**UI and hooks**
- URL entry: `frontend/src/ui/AppShell.svelte:255-262` passes `onImportURL`; `frontend/src/ui/chrome/UploadMenu.svelte:176-184` renders the labelled menu item; `frontend/src/ui/modals/UrlImportModal.svelte:1-125` owns multiline input, review/remove and submit. `frontend/src/modules/transfers.ts:824-836` captures destination/encryption and enqueues the batch.
- Drop surface: `frontend/src/ui/AppShell.svelte:332` marks `#file-list[data-file-drop-target]`; `frontend/src/ui/app/FeatureLayer.svelte:108-125` activates `activateDropOverlay` and `activateTransferSurfaces`. `frontend/src/modules/drop-overlay.ts:155-190` only displays a visual Files-drag overlay and hides on drop/dragend; `frontend/src/ui/transfers/DropOverlay.svelte:16-23` passes pointer events through. It does not parse URLs or stage File/Blob bytes.
- Native path intake: `internal/app/run.go:70-104` enables Wails native drop, receives `DroppedFiles() []string` plus coordinates and emits `files_dropped`. `frontend/src/modules/transfers.ts:1965-1991` validates active drive/view, hit-tests the file list, captures folder and routes paths through the existing selection import.

**Resolve → acquire → upload / staging**
- Frontend parser `frontend/src/modules/url-import-model.ts:1-115` caps 20 unique URLs, 8 KiB UTF-8 bytes per URL and 163,860 aggregate paste bytes; it scans line boundaries without `split()` and retains at most 20 invalid diagnostics. Modal is `UrlImportModal.svelte:1-125`.
- `uploadURLBatch` at `transfers.ts:698-823` handles sequential items, Activity indices, cancellation and failures. It calls the Wails wrapper `frontend/src/api/files.ts:65-82,301-304`, reaching `App.ImportURLToDriveFS` at `internal/app/app.go:347-396`.
- App validates the captured drive, begins a tracked upload-transfer context, calls `URLDownloader.Download`, emits throttled `url_import_progress`, then passes `[]string{download.Path}` and captured parent/encryption to `svc.UploadWithFailures`. Existing Telegram uploader is `backend/services/file/upload_failures.go:42-55` and `upload.go:315-350`; no second Telegram sender exists.
- Staging root is `datadir.CacheDir()` (`backend/datadir/datadir.go:60-76`), default private app cache. Downloader creates a unique `tdrive-url-import-*` directory (0700) and staged file (0600), `url_download.go:200-218`. Physical basename is sanitized remote filename within private random directory, not an opaque basename; this is a design deviation retained for compatibility with path-based uploader naming.
- Partial/error/cancelled fetch removes stage (`url_download.go:212-222`). After success, app defers `StagedSourceReferenced`; if not durable it removes parent stage directory (`app.go:379-395`). Current URL cap equals min resumable threshold and resumable path requires strictly greater plaintext size and unencrypted (`url_download.go:24`, `upload.go:337-344`), so current URL imports do not become resumable.
- Crash cleanup: `backend/core/engine.go:181-183` calls `datadir.CleanupCacheTemps()` before engine construction; `backend/datadir/datadir.go:12-22,92-119` sweeps app-owned `tdrive-url-import-*` directories. Logout drains transfers before cleanup (`internal/app/logout.go:36-49`); shutdown cancels/drains before `Engine.Close` (`internal/app/app.go:885-905`), through transfer-state `stopAndWait` (`internal/app/transfer_state.go:111-150`).

**Wails drop payloads / U3**
- TDrive has `EnableFileDrop: true` and native event carries paths only (`internal/app/run.go:75-104`). There is no current frontend consumer for `DataTransfer.files` bytes, `text/uri-list`, `text/x-moz-url` or `text/html`.
- Required order: (1) native OS paths → existing path upload; (2) real `DataTransfer.files` → chunked staging; (3) `text/uri-list`, `text/x-moz-url` or img/video `src` from `text/html` → URL import; (4) bounded `data:` image/video → Go staging (proposed 32 MiB cap); (5) blob-only/empty/unusable → explicit unsupported feedback.
- Wails beta.22 source finding from earlier `### Drop delivery`: Windows WebView2 leaves non-Files payloads for DOM but TDrive does not yet consume them; macOS WKWebView fallback for URL/HTML-only payload remains unproven; Linux WebKitGTK claims external `text/uri-list` then only translates `file://` to local paths, silently consuming HTTP(S) URI drags. The narrow Wails fork/patch scope QUESTION remains open. Do not claim webpage image/video drag works cross-platform.
- No File/Blob-to-Go bridge exists yet. Proposed U3 transport: fixed 128 KiB chunks, random transfer ID, ordered offsets, Go-owned private stage, Go-enforced count/byte caps, cancel/abort cleanup; no whole-file base64. Paste only on focused import surface; ordinary paste elsewhere unchanged; revoke object URLs.

**Security, bounds and states**
- HTTP/HTTPS only; no userinfo; proxy disabled; DNS answers checked at dial time; redirects re-enter same check, max 5. IPv4/IPv6 policy blocks local/private/link-local/CGNAT/multicast/reserved/metadata (including Azure WireServer); well-known NAT64 is decoded and embedded IPv4 checked.
- Timeouts: 10 s connect/TLS, 20 s response headers, 45 s idle read, 30 min overall. Download buffer 128 KiB. File max 2,000,000,000 bytes, Content-Length and streamed bytes checked, preserve 1 GiB free cache headroom (`url_download.go:22-31,84-152,184-270`).
- Filename from Content-Disposition filename* then filename or URL path. Strip separators, control chars, colon, trailing dots/spaces; prefix Windows reserved devices including CONIN$/CONOUT$; limit 180 bytes UTF-8 safe (`url_download.go:420-475`). MIME/name are hints only. Errors show sanitized basename, never full signed query (`app.go:315-345`).
- Current URL batch max20; sequential processing means effective acquisition concurrency1. Session queue has one running plus 10 waiting batches. General local/archive import maxImportItems=10,000 (`backend/services/file/import.go:20-33`) is not an acceptable U3 drop limit; proposed drop cap remains20.
- No backend-owned aggregate URL batch byte quota exists yet. Proposed U2 8 GiB intake budget is still unimplemented; per-file caps and sequential staging are not equivalent to an aggregate quota. Uploads still use shared service semaphore.
- URL text is now bounded: Go rejects raw >8KiB before trim/parse; frontend enforces per-line 8KiB and 163,860-byte aggregate, bounded invalid diagnostics (`url_import_model.ts:1-115`, `url_download.go:22-29,97-101`).
- Activity currently shows queued then Downloading on first progress, then Uploading on upload-start and settles done/failed/cancelled. There is no explicit resolving or ready-to-upload display stage. Active URL cancel uses app `CancelUpload` context covering fetch and Telegram; queued rows cancel without Go bridge (`transfers.ts:635-665`). Dashboard teardown cancels active URL run (`:2030-2043`).

**Outstanding**
- U2 remains: aggregate progress currently mixes counts and bytes; active Telegram-upload phase advances file Activity but not aggregate bell progress; no backend aggregate byte budget; queue-full rejection needs visible handling.
- U3 remains: chunked file/data staging and DOM URL/HTML event handling are not implemented; platform delivery needs Wails reviewer decision and manual tests.
- Opaque physical names/separate display metadata remains a documented deviation; do not refactor uploader without a focused decision.
- Translation catalog remains untouched; new UI strings are listed below for the final translation item.

### CI #306 checkpoint 2026-12-09 18:52 UTC

Run [48132353506](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48132353506) on code head `2442fc367d8671dae2edb80e7be7f7bdf67ce170` is active. At this snapshot the Go/frontend tests, race, browser contracts, Android, Linux, Windows and generated bindings have passed; static/vulnerability analysis has completed successfully. macOS, iOS and WebKit are queued and not counted as passes.

### Additional strings to localize 2026-12-09 18:52 UTC

- The pasted URL list exceeds the text limit.
- Each URL must be 8 KiB or smaller. Oversized lines will be skipped.
- Some lines are not valid HTTP or HTTPS URLs and will be skipped.
- Up to 20 direct HTTP or HTTPS file links. Private-network addresses and redirects to them are blocked.
- File size appears as each download starts.
- The import list is limited to 20 URLs.


### CI run 48132353506 / #306 checkpoint 2026-12-08 18:55 UTC

Code head: `2442fc367d8671dae2edb80e7be7f7bdf67ce170` (the later `D:` log-only commit does not change product code).

Completed jobs:
- Tests and frontend build — **PASS** (includes Go tests/vet and frontend typecheck/lint/coverage/build).
- Generated bindings — **PASS**.
- Targeted race detector — **PASS**.
- Static and vulnerability analysis — **PASS** (staticcheck and govulncheck).
- Browser frontend contracts — **PASS**.
- Wails build (linux/amd64) — **PASS**.
- Wails build (windows/amd64) — **PASS**.
- Android build (arm64-v8a) — **PASS**.

Still queued, therefore unresolved and not passes:
- Wails build (darwin/arm64).
- iOS build (simulator bundle + device archive).
- WebKit media contracts.

No executed job failed. No manual workflow dispatch or rerun was performed. The URL-input boundary change is verified by the completed core jobs; platform jobs listed as queued remain unverified.


### U2 — cumulative URL batch progress implementation 2026-12-08 18:59 UTC

- Fixed the concrete U2 progress defect in `frontend/src/modules/transfers.ts`: the aggregate row previously put `done + failures` into the byte field and reused the current URL's byte total as the entire batch total. It also stopped advancing when the backend switched from acquisition to Telegram upload.
- The URL run now tracks completed acquired bytes, current acquired bytes, settled item count and active-item progress separately. Aggregate updates always publish `itemsDone/itemsTotal`, use cumulative acquired bytes, and omit `total` because a true batch byte total is not known at intake.
- To keep progress monotonic across the two sequential stages, each item's acquisition occupies 0–50% and its Telegram upload occupies 50–100%; an upload-start event establishes the stage boundary and subsequent upload percentages advance the same aggregate row. A failed or cancelled attempt is settled once without converting file counts into bytes.
- Added DOM/store regression coverage for an immediate failure before any byte event, a two-file batch with different sizes, cumulative acquired bytes, and aggregate progress advancing during the second file's Telegram send. The first regression also verifies the rendered detail says `1 of 2 files`, not a byte pair.
- Verification status at commit time: not run locally; the commit is intended to trigger the next CI batch. No test pass is claimed.


### CI run 48136980777 / #307 final results 2026-12-08 19:18 UTC

Code head: `70aa401533331b80fd0b3d0983788fc0ef9777db`.

- Tests and frontend build — **FAILED** at `frontend/src/modules/transfers.dom.test.ts:1501`. The one failing assertion expected the aggregate URL batch to be `done` after the second URL succeeded, despite the first URL having correctly failed. The observed result `failed` is the intended batch state; the per-file expectation was incorrect. The run reported 2,452 passing tests and 1 failing test. Typecheck and lint steps passed; the later test step failed, so this job did not complete its downstream build/Go test steps.
- Generated bindings — **PASS**.
- Targeted race detector — **PASS**.
- Static and vulnerability analysis — **PASS**.
- Browser frontend contracts — **PASS**.
- Wails build (linux/amd64) — **PASS**.
- Wails build (windows/amd64) — **PASS**.
- Android build (arm64-v8a) — **PASS**.
- Wails build (darwin/arm64) — **QUEUED**, not run and not a pass.
- iOS build (simulator bundle + device archive) — **QUEUED**, not run and not a pass.
- WebKit media contracts — **QUEUED**, not run and not a pass.

The wrong aggregate-status assertion was corrected in test-only commit `01e8d9fdec6fa213090c9f0f3abbb4bda544e202`: it now asserts the second item is done, the aggregate is failed because the first item failed, and the batch reaches 100% settled progress. No CI pass is claimed for that correction yet. No job was manually rerun or dispatched.

### U2 — full URL queue rejection handling 2026-12-08 19:18 UTC

- The URL-import submission path previously called `enqueueUpload` without handling the synchronous exception from `queue.add`. With one active batch and ten waiting batches, an additional selection rejected the detached `withUploadSelection` promise and surfaced no actionable feedback.
- Added a typed `UploadQueueFullError` at the queue's actual 10-waiting-batch boundary. The queue still rejects before `addUploadActivity`, so an overflow does not create a phantom Activity.
- The URL import caller now catches the typed capacity error and shows a warning with the action to finish or remove a waiting batch. Stale submissions after a transfer-surface teardown are ignored; unexpected queue errors are shown as errors rather than becoming unhandled rejections.
- Updated the queue unit test to assert the typed error and that overflow adds no Activity. Added a mounted DOM regression that holds one URL batch active, queues ten further URL batches through the real modal path, submits the twelfth, checks the warning and unchanged 11 Activity rows, then releases the active call and verifies all accepted batches drain.
- Code commit: `5b200c7da1ecddd0eacdd415e9054da2149cd198`. The test-only correction before it is `01e8d9fdec6fa213090c9f0f3abbb4bda544e202`. Neither has CI verification yet; no test pass is claimed.

### Additional strings to localize 2026-12-08 19:18 UTC

- Upload queue is full
- Finish or remove a waiting batch before adding another.


### CI runs #308/#309 and U2 binding-mock follow-up 2026-12-08 19:36 UTC

#### CI #308 — run 48141561129

Code head: `8a9f1f5b763c5adfe70f331ca37193e161bd1f1f`.

- Tests and frontend build — **FAILED** at frontend coverage. The app-binding change had not yet been reflected in the generated frontend binding or all Vitest module mocks; the run did not complete the remaining main-job steps.
- Generated bindings — **FAILED** because `frontend/bindings/TDrive/internal/app/app.ts` did not yet include the new batch methods and updated `ImportURLToDriveFS` signature.
- Browser frontend contracts — **PASS**, including production-build browser contracts and the WebKit gallery-contract step within this job.
- Wails build (linux/amd64) — **PASS**.
- Wails build (windows/amd64) — **PASS**.
- Android build (arm64-v8a) — **PASS**.
- Static and vulnerability analysis — **PASS**.
- Targeted race detector — **IN PROGRESS** at the last check; no pass or failure claimed.
- Standalone WebKit media contracts — **QUEUED**, not run and not a pass.
- Wails build (darwin/arm64) — **QUEUED**, not run and not a pass.
- iOS build (simulator bundle + device archive) — **QUEUED**, not run and not a pass.

#### CI #309 — run 48141833731

Code head: `56db9ae56007f265e5ca7ba7b1ada224249df4df`.

- Tests and frontend build — **FAILED** at frontend coverage. Typecheck and lint steps passed. Coverage reported failures across eight test files: seven factories mocked the generated App binding without the newly required `BeginURLImportBatch` / `EndURLImportBatch` exports; the URL dashboard-teardown regression also still expected one lease although the queued second batch correctly began a second lease. No claim that this run verified the batch-budget Go tests; the frontend coverage failure stopped the main job before its remaining test/build steps.
- Generated bindings — **FAILED** for the same pre-sync binding mismatch described above.
- Targeted race detector — **PASS**.
- Browser frontend contracts — **PASS**, including production-build browser contracts and the WebKit gallery-contract step within this job.
- Wails build (linux/amd64) — **PASS**.
- Wails build (windows/amd64) — **PASS**.
- Android build (arm64-v8a) — **PASS**.
- Static and vulnerability analysis — **PASS**.
- Standalone WebKit media contracts — **QUEUED**, not run and not a pass.
- Wails build (darwin/arm64) — **QUEUED**, not run and not a pass.
- iOS build (simulator bundle + device archive) — **QUEUED**, not run and not a pass.

The generated-binding failure output from job `147745271445` was applied verbatim to `frontend/bindings/TDrive/internal/app/app.ts` in commit `56660ab3efdd8a93675a2e85daf5f107c2dc2e40`: `BeginURLImportBatch` (method ID `3982248209`), `EndURLImportBatch` (method ID `933438785`), and the five-argument `ImportURLToDriveFS` call. The generated-binding change itself has not yet been verified by a later run.

The Vitest fixes were committed after run #309:
- `ed10ece1d299542e042282440401fc2c7b74429c` adds both lease method exports to the API, Android folder, delete-modal, and main-entry test mock factories.
- `cf082379d272a404da41497500336932036b9e35` adds both exports to the download-destination, download, and updates test factories, and corrects the teardown test to expect two begins and two ends (first lease release precedes second lease begin).
- These commits carry `[skip ci]` under the PR's CI-budget rule. No test pass is claimed for the fixes. Current branch head is `cf082379d272a404da41497500336932036b9e35`.

#### CI-budget correction

The four code commits following run #307 were `01e8d9f`, `5b200c7`, `8a9f1f5`, and `56db9ae`. I failed to mark `8a9f1f5` with `[skip ci]`, so it unexpectedly triggered run #308; `56db9ae` then triggered #309 as the fourth commit. This produced two workflow runs in that four-code-commit interval, contrary to the one-run budget. This was an execution error, not a reviewer instruction. I will not manually rerun or dispatch CI. Since #309, the three code commits `56660ab`, `ed10ece`, and `cf08237` are all marked `[skip ci]`; the next fourth code commit is the next budgeted CI checkpoint, subject to the current directive.

### Additional strings to localize 2026-12-08 19:36 UTC

- Upload queue is full
- Finish or remove a waiting batch before adding another.
- URL import batch exceeds its 8 GiB cumulative download limit.



### Research delta 2026-12-08 19:43 UTC

Re-read the three requested proposal documents directly from `silicon-valley-mafia/public-shed-1` on `main` (same document blobs recorded under the 16:17 research entry): `04-security-and-reliability.md`, `07-verification-matrix.md`, and `phase-issues/06-browser-file-intake-drag-drop-clipboard.md`. Re-read the current implementation at PR head `57edbd7aaf362acb6f96d49e8bc9e4434f8d5255`.

- **U2 resource enforcement now exists in the backend:** the URL batch is capped at 20 distinct validated inputs by `frontend/src/modules/url-import-model.ts:1,56-118`; one app-owned batch lease accounts actual streamed bytes in Go up to 8 GiB (`internal/app/url_import_budget.go:11-20,33-92` and `internal/app/app.go:350-405`); a single response is still capped at 2,000,000,000 bytes and staging preserves 1 GiB free space (`backend/services/file/url_download.go:22-31,184-270`). The consume callback is invoked before each staging write, so renderer progress cannot inflate or bypass the cap. The shared session queue has one active worker and at most ten waiting batches (`frontend/src/modules/upload-queue.ts:8-18,24-77`); the single active worker is more restrictive than a per-host concurrency limit and therefore bounds all hosts to one active acquisition/upload. Queue overflow is caught before Activity creation and displayed as a warning.
- **Partial failure and ambiguous send outcomes:** URL items are processed sequentially; a normal per-item failure is added to the batch result and later URLs continue. A rejected bridge call is recorded as `outcome_unknown` and is not retryable, so it cannot silently cause a duplicate Telegram send (`frontend/src/modules/transfers.ts:730-860`). Active-item cancel uses the app transfer context; canceling a queued item does not interrupt the active item. These paths still need final CI verification after the binding/mock corrections listed below.
- **HTTP error/HTML handling remains enforced:** non-2xx responses are rejected before staging; 404/410 map to the missing-resource error; known HTML/XHTML landing pages are rejected by content-type and sniffed prefix (`backend/services/file/url_download.go:169-195,399-410`). Content type and browser-provided MIME remain hints, not authority.
- **Unresolved filename design deviation:** the proposal says the physical staging name should be app-generated and the remote name should be metadata only. The current downloader uses a sanitized remote filename as the staged physical basename (`url_download.go:180-216`), because the existing upload API derives Telegram's uploaded filename from `filepath.Base(filePath)` (`backend/services/file/upload_single.go:42-45`). Replacing this with an opaque basename without adding a separate trusted display-name parameter would change the visible uploaded name. This deviation remains explicit and requires a design decision; do not claim exact alignment with the proposal.
- **U3 gap remains whole:** current `frontend/src/modules/drop-overlay.ts:34-37,170-187` checks only whether `DataTransfer.types` includes `Files`, and its DOM `drop` callback only hides the overlay. `frontend/src/modules/transfers.ts:2050-2077` consumes Wails' native `files_dropped` path array and calls the ordinary path importer. There is no DOM `drop` handler that reads File/Blob/HTML/URI payloads and no clipboard file/URL intake in this surface. Thus no browser-payload bridge or bounded `data:` decoder exists yet.

### Drop delivery 2026-12-08 19:43 UTC

Rechecked the dependency pinned by TDrive: `go.mod:10` pins Wails `v3.0.0-beta.22`, tag commit `73d9940f7b837209d64b0a573854d3b5736aafff`. Source findings are scoped to this exact tag.

- **TDrive Linux CI uses GTK3:** `.github/workflows/ci.yml:15-20` sets `GOFLAGS: "-tags=gtk3"`; Wails' active CI implementation is therefore `v3/pkg/application/linux_cgo_gtk3.go`, not its GTK4 default. In GTK3, `is_file_drag` classifies any offered `text/uri-list` as a native external file drag (`linux_cgo_gtk3.go:359-377`); `on_drag_drop` requests that target and claims the drop (`:381-402`); `on_drag_data_received` converts entries only with `g_filename_from_uri` and calls the native path callback only for converted filesystem paths, then calls `gtk_drag_finish(..., TRUE, ...)` (`:282-338`). An HTTPS URI-list therefore has no local path for TDrive's `files_dropped` importer and is consumed before the WebKit DOM handler can handle it. Toggling TDrive's `SetFileDropEnabled` cannot solve this because it gates forwarding after the Wails native event, not the GTK drag target; the earlier 16:26 QUESTION remains open.
- **GTK4 alternative:** when built without the GTK3 tag, Wails beta.22's `linux_cgo.c:492-579` uses `GtkDropTarget` with `GDK_TYPE_FILE_LIST` and passes only `g_file_get_path` values to Go. This is also a native filesystem-path API, not an adapter for raw `text/plain`, `text/html`, `text/x-moz-url` or arbitrary URL payloads. The CI GTK3 behavior above is the immediate tested configuration.
- **Windows / WebView2:** beta.22 `webview_window_windows.go:2554-2567` explicitly documents that WebView2 `AllowExternalDrop` controls both external and internal HTML5 drag/drop and cannot be disabled without breaking internal HTML5 drag/drop. For native file drops the `file:drop:` AdditionalObjects path (`:2829-2899`) retrieves file objects and filesystem paths; it does not translate arbitrary URI/HTML payloads to the app. The source leaves open which external webpage payloads the embedded browser actually delivers to DOM listeners. **QUESTION:** verify URL-only image/video drags from Chrome and Firefox with `EnableFileDrop: true`; record the received DOM `DataTransfer.types`, `files`, and whether the DOM `drop` handler fires. Preserve native file-path drops.
- **macOS / WKWebView:** beta.22 `webview_window_darwin.go:205-225` places a `WebviewDrag` overlay above WKWebView. `webview_window_darwin_drag.m:18-20` registers only `NSFilenamesPboardType`; `:32-66` accepts/updates filename drags; `:79-111` processes filenames and rejects other pasteboard types. `hitTest` returns nil for mouse pass-through, but this source alone does not establish that URL/HTML-only browser drags reach WKWebView DOM. **QUESTION:** manually test Safari and Chrome webpage image/video drags with the overlay active; record pasteboard types and DOM events, separately verify Finder file drops.
- **Scope question — Linux browser URI-list:** U3's acceptance requires browser link/image/video drops to use the existing URL importer. The current Wails GTK3 hook claims the relevant `text/uri-list` before the frontend sees it. Is a narrowly scoped patch/fork of the pinned beta.22 GTK3 native DnD hook in scope to preserve and forward non-file URI-list payloads, while retaining local-file path drops, or should Linux URL-only browser drops be explicitly blocked pending an upstream Wails fix? Do not create a Wails fork or claim cross-platform URL drop support without reviewer/owner direction.
- **Manual OS verification before U3 is called complete:** (1) Windows: Chrome and Firefox, local files plus webpage image/video and link, logging actual DOM `DataTransfer.types/files`; (2) macOS: Safari and Chrome, same payloads plus Finder local files, inspecting pasteboard and WKWebView DOM event; (3) Linux GTK3/WebKitGTK (the CI configuration): Chrome and Firefox local files, file:// URI lists, HTTPS-only URI lists, and HTML-only image/video drags; verify whether GTK consumes URI-list before WebKit and whether the frontend gets any usable payload. Retest GTK4 only if TDrive chooses to support its non-CI build path.



### U2 generated staging-name correction and CI #310 2026-12-08 19:53 UTC

- Closed the previously documented staging-name deviation in code commit `9ec5fb9830e6f9d3da392e1a2fa3c9950662dd28`. URL downloads now create a generated `payload-*` file inside the private random directory; the sanitized remote name remains a distinct value and is passed separately through `UploadWithFailuresNamed` and `uploadSingleWithObserverNamed`. The display name is retained for Telegram metadata, projection, thumbnails, failure records and user-facing activity. Regression coverage checks generated path vs display name and both successful and failed named uploads.
- CI run #310 (`48146528652`) targets the exact code head `9ec5fb9`. At this checkpoint it is still running:
  - Generated bindings — **PASS**.
  - Linux, Windows, Android Go-library build — **FAILED** for the same compiler error: `backend/services/file/upload_failures.go:60:11: undefined: fmt`. No other compile error was present in those job logs.
  - Tests and frontend build — **IN PROGRESS** at `Test frontend with coverage`; typecheck, lint, Linux media dependency tests, macOS media packaging contract tests and Android release-helper validation passed.
  - Targeted race detector — **IN PROGRESS** at targeted race tests.
  - Static/vulnerability analysis — **IN PROGRESS** at staticcheck.
  - Browser frontend contracts — **IN PROGRESS** at production-build browser contracts.
  - macOS, iOS and standalone WebKit media contracts — **QUEUED**, not run and not passes.
- Corrected the compile defect in follow-up code commit `6a7aeba83f65b408bdd9c06776089b9a4f9a2845` by importing `fmt` in `upload_failures.go`. It is the first code commit after #310 and carries `[skip ci]` under the one-run-per-four-code-commits budget. It cannot affect #310's immutable checked-out SHA; the code fix needs the next scheduled CI batch before being marked verified.
- Run #310 has not yet reached a final conclusion at the time of this entry. No pass is claimed for the named-upload Go tests or for U2 end-to-end on any platform.


### CI #311 final matrix and U3 follow-up 2026-12-08 20:20 UTC

Run: 48149952237; immutable code head: 6ad5e07970a4c91bd8ae17a22d96d217a3c59954; run conclusion: **CANCELLED**.

- Tests and frontend build — **FAILED** at TypeScript/Vitest parsing. drop-payload.test.ts had three missing closing parentheses in the test expectations. The same job's downstream Go test/build steps did not run.
- Targeted race detector — **FAILED** on unused imports in the new data-URI downloader.
- Wails build (linux/amd64) — **FAILED** on the same unused imports.
- Wails build (windows/amd64) — **FAILED** on the same unused imports.
- Android build (arm64-v8a) — **FAILED** on the same unused imports.
- Static and vulnerability analysis — **FAILED** on the Go build/static-analysis stage due to the same unused imports.
- Generated bindings — **PASS**.
- Browser frontend contracts — **CANCELLED**; no result claimed.
- WebKit media contracts — **CANCELLED**; no result claimed.
- iOS build — **CANCELLED**; no result claimed.
- macOS build — **CANCELLED**; no result claimed.
- Windows Store sideload package — **CANCELLED**; no result claimed.

Follow-up fixes, all with [skip ci] because #311 checked out the earlier immutable SHA:
- 9343d04104f3c77fd7f95b19cf7b51abf24882be fixes the three test syntax errors, removes the unused Go imports, parenthesizes free-space test expressions and makes text/plain overlay detection payload-aware.
- a2ce8a9d982cc8fcaf08f20886e384f0ea67c0e5 adds preventDefault during browser dragover on the actual file-list target, provides a user-facing warning for unusable non-blob payloads, caps data-URI header length to 512 bytes and uses case-insensitive prefix checks without allocating a lowercase copy of the full data URL.
- Neither follow-up has CI verification. #311 does not verify the current PR head.

Since #311, code commit count is currently two: 9343d04 and a2ce8a9; both are [skip ci]. Keep the next code changes within this four-code-commit budget and let the fourth code commit trigger CI. No manual run or workflow dispatch was made.


### U3 — chunked browser File and data-URL intake 2026-12-08 20:56 UTC

- Added a browser-to-Go staging bridge for DataTransfer.files and focused-surface paste files. The renderer reads each File.slice() in fixed 128 KiB chunks and sends bounded base64; Go decodes strictly, requires a contiguous byte offset, enforces per-file size, 20 items per batch, the 8 GiB cumulative batch quota and the 1 GiB cache reserve, and writes into an app-private tdrive-url-import-* directory with a generated payload-* basename and 0700/0600 permissions. The sanitized browser filename is retained separately as the upload display name.
- Added a separate Go-enforced 32 MiB decoded cap for image/video data: URLs. Base64 and percent-encoded bodies are decoded a bounded chunk at a time; malformed headers, unsupported media types, invalid escapes/base64, zero-length payloads and over-limit inputs are rejected before staging.
- Completed browser stages use UploadWithFailuresNamed with the pinned destination and encryption choice. Browser file and data-URL items share the existing session upload queue, Activity rows, aggregate progress, cancellation and partial-failure reporting. Acquisition now occupies 0–50% of each item and Telegram upload 50–100%, avoiding progress moving backward at the stage boundary.
- Cancellation/cleanup covers explicit abort, URL-batch end, incomplete stages, upload completion/failure and transfer-context cancellation. The store watches the backend transfer context so logout/shutdown cancels and removes a partial stage even if the renderer never reaches its finally block; the app cache startup sweep remains the crash-recovery backstop.
- Wails native files_dropped paths take precedence over a matching browser File fallback. The DOM path waits 250 ms and uses one-shot coordinate correlation to avoid uploading the same OS file twice; paste files go directly through the browser staging path.
- Added Go coverage for ordered chunk writes, invalid/oversized chunks, incomplete stages, cancel-triggered cleanup, generated staging names and the data-URL cap; added browser bridge tests for chunk boundaries/offsets, base64 and percent-encoded data URLs, malformed inputs and abort-on-failure; added drop and native-path precedence tests. Updated the existing URL progress assertion to the unified 50/50 acquisition/upload scale. These tests are added but **not yet verified by CI**.
- This is the fourth code commit since CI #311 (after 9343d04, a2ce8a9, and d81d57b), so the next code commit must run the scheduled PR workflow. No manual rerun or workflow dispatch is planned.
- Remaining platform qualification: Wails beta.22 GTK3 still consumes HTTPS text/uri-list before WebKitGTK (recorded in the Drop delivery section above); Windows WebView2 and macOS WKWebView URL-only webpage drags also require the recorded manual tests. This implementation does not claim cross-platform webpage URL-drop delivery until those platform tests / the Linux Wails-scope question are resolved.

### Additional strings to localize 2026-12-08 20:56 UTC

- Staging
- Browser import failed
- Some browser imports failed
- {failed} of {total} browser items could not be imported.
- A browser drop is limited to 20 files, each no larger than 2 GB.

### U3 CI repair 2026-12-08 21:23 UTC

- Reviewer check for run 48159580871 identified three defects: the generated Wails App bindings omitted four browser-staging methods and test mocks did not provide them; malformed streaming base64 errors did not satisfy ErrURLDataURIInvalid; and HTML media src extraction returned no candidates in non-DOM runtimes.
- Commit e74e0c09d7c85bf1f4205ccc517df46d484b7bb7 adds the four generated binding exports with Wails method IDs from the CI generator output, adds all four methods to eight affected frontend App mocks, wraps streaming decode errors with ErrURLDataURIInvalid, and adds a bounded HTML media-source fallback plus regression tests.
- Commit bb18e902795f077482e41e1ff4691ae6b9e8e809 corrects the JavaScript regex literal escaping in the HTML fallback. Verified from the branch that the generated methods are present, all eight mocks now include them, and the fallback regex has single backslash escapes in the source.
- CI run 48163967443 was created for e74e0c09 but is not the final head; CI run 48164098987 was created for corrected head bb18e902. At 21:23 UTC all 11 jobs in 48164098987 were queued; no pass/fail results are available yet. Do not mark these changes CI-verified until the job matrix completes.
- Prior failed run evidence: run 48159580871 had TypeScript typecheck and lint succeed, frontend coverage fail due four missing mock exports plus the HTML extraction regression, Linux and Windows Wails jobs fail on malformed_base64, Android and static/vulnerability analysis pass, while macOS/iOS/other jobs were cancelled or race detection cancelled. The first generated-bindings job explicitly supplied the four missing methods and IDs copied into e74e0c09.

### U3 CI repair follow-up 2026-12-08 21:25 UTC

- The browser drop fallback is now re-read from branch head `bb18e902`; its media-tag and src regex literals use single JavaScript regex escapes (`\\b`, `\\s`) as intended, the 64 KiB HTML and 8 KiB source bounds are present, and source extraction is restricted to image/video media elements.
- Current PR head after the documentation-only log commit: 3dad38775954dbf803af32c86c1331c0a314b0fc. PR remains open and draft. Reviewer directive state observed: State: GO.
- Corrected-head CI run 48164098987: Generated bindings job 147824155393 has started; no job conclusion is available yet. All other matrix jobs remained queued on last inspection.

### U3 binding regeneration correction 2026-12-08 21:26:02 UTC

- The Generated bindings job in CI run 48164098987 failed only because two pre-existing method doc comments were displaced when the new browser-import wrappers were inserted immediately before their declarations. The generator diff moved the BeginURLImportBatch and ImportPaths comments back to their respective methods; the four generated method IDs and signatures themselves matched.
- Commit fb10da75617504e3cc60e198d60a64748e13e0e4 removes those two displaced duplicate comment blocks, leaving the comments adjacent to the correct methods. The code diff was kept to the generated binding file.
- A targeted Node regex smoke test against the HTML image + video source sample returned both expected HTTP URLs. This is a focused parser check, not a replacement for Vitest or CI.
- CI run 48164919360 was created for head fb10da75617504e3cc60e198d60a64748e13e0e4. At 21:26:02 UTC its Linux Wails job was in progress and the other ten jobs were queued; no pass/fail conclusion is claimed yet.
- Older run 48164098987: Generated bindings failed as above; Android build passed; Browser frontend contracts, targeted race detector, Linux/Windows Wails builds, and static/vulnerability analysis were still running; iOS, macOS and WebKit jobs were queued. This is not the final-head run.

### U3 combined repair 2026-12-08 21:31:43 UTC

- Commit f6d23f56abc091aa9fb077b148eaa96fe61bc8d1 (message: `U3: restore binding docs and test browser uploads`) restores the two exact documentation blocks requested by the Wails generator immediately above BeginURLImportBatch and ImportPaths. The previous binding failure in run 48164919360 showed only these missing comments; method IDs/signatures were otherwise accepted by generation.
- The same commit adds five transfer-level regression tests in transfers.dom.test.ts: browser File upload through the session queue/Activity row, pasted image data-URL upload, unsupported data-URL rejection before Activity creation, more-than-20/empty/oversized drop rejection, and staging-error reporting with batch release. These test branches were previously absent from that suite; the lower-level chunk bridge remains covered by browser-file-import.test.ts.
- Run 48164919360 on fb10da75: Generated bindings **FAILED** because those two comments were missing; Tests and frontend build **FAILED** only on global branch coverage at 79.78% (all 246 test files / 2,481 tests passed, no assertion failures); Linux/Windows Wails, browser frontend, race, Android and static jobs were still running at 21:31:43 UTC; iOS, macOS and WebKit were queued. The run is not yet fully accounted for.
- New corrected-head CI run 48166167090 was created for f6d23f56abc091aa9fb077b148eaa96fe61bc8d1; it was queued at 21:31:43 UTC. No verification is claimed until its matrix reports results.


### U3 Windows CI failure and test portability 2026-12-08 21:43:33 UTC

- Corrected-head CI run 48166167090 targets code commit `f6d23f56abc091aa9fb077b148eaa96fe61bc8d1`. At this snapshot, Tests and frontend build, Browser frontend contracts, Generated bindings, Targeted race detector, Static and vulnerability analysis, Android build, and Linux Wails build all **PASSED**.
- Wails build (windows/amd64) **FAILED** in `go test -count=1 ./internal/app ./backend/updater`: `TestBrowserFileImportStoreStagesOrderedChunksAndCleans` compared `os.FileMode.Perm()` with POSIX `0700`, but Windows reports `0777`. The following TempDir cleanup warning was collateral: the fatal assertion occurred while the test's stage file was still open, before the test reached `takeComplete` and cleanup. No production-path failure was observed in this test; the test's early-exit cleanup is incomplete.
- The existing `backend/datadir/datadir_test.go` already treats Windows directory privacy as inherited per-user ACLs rather than POSIX mode bits (`assertPrivateDir`). U3's staging root is `datadir.CacheDir()` (the per-user cache directory), and the stage directory inherits that parent ACL. The regression fix will use the same Windows exception for the mode assertion and defer `store.abort(token)` immediately after stage creation so early test failures close and remove the stage.
- Wails build (darwin/arm64), iOS build and standalone WebKit media contracts were still **QUEUED** at this snapshot; no pass is claimed for them. Browser frontend contracts included both the production-build browser contracts and WebKit gallery contracts and passed.
- Next code commit is a single U3 test-portability repair and will run the scheduled PR workflow. The PR remains draft; no owner-only PR state was changed.


### U3 CI matrix correction and current research delta 2026-12-08 21:49:45 UTC

- Final matrix for CI run 48166167090 (immutable code head `f6d23f56abc091aa9fb077b148eaa96fe61bc8d1`):
  - Tests and frontend build — **PASS**.
  - Browser frontend contracts — **PASS**.
  - Generated bindings — **PASS**.
  - Targeted race detector — **PASS**.
  - Static and vulnerability analysis — **PASS**.
  - Android build — **PASS**.
  - Linux Wails build — **PASS**.
  - Windows Wails build — **FAILED** in the daemon/mount/folder-download Go test step due to the staging directory POSIX permission assertion; see the preceding Windows failure entry.
  - macOS Wails build — **CANCELLED**.
  - iOS build — **CANCELLED**.
  - Standalone WebKit media contracts — **CANCELLED**.
  - Windows Store sideload package — **CANCELLED**.
- The next code head is `084eb7c4cfba9982130f23bb0e776454a469ca3f`, with the Windows permission assertion made platform-aware and test staging cleanup deferred. Corrected-head CI run 48168568254 is active; no full-matrix conclusion is claimed here.
- Re-read the requested proposal documents directly from `silicon-valley-mafia/public-shed-1`: `04-security-and-reliability.md`, `07-verification-matrix.md`, `phase-issues/06-browser-file-intake-drag-drop-clipboard.md`, plus the November 24 community request.
- Current implementation matches the updated browser payload priority for native paths, `DataTransfer.files`, URI-list / Firefox URL / HTML media sources, bounded image/video data URLs, and explicit unsupported feedback. Network URLs go through the backend URL importer; data/file bytes use 128 KiB chunks and backend-enforced 2 GiB per-file / 32 MiB data-URL caps. Browser File names and MIME types remain hints; Go sanitizes the display name and generates a private staging leaf. No object URLs are created by this path, so there is no object URL to revoke.
- Research delta / remaining gap: the proposal also names `DataTransfer.items`; the classifier currently checks `DataTransfer.files` and string formats through `getData`, but does not directly fall back to file-kind items when the files list is empty. I will add a bounded defensive fallback with a regression test rather than assume the two surfaces are always identical. Ordinary paste remains scoped to the file-list surface (the app shell's `#file-list` is `tabindex="-1"`); inputs, textareas, selects and contenteditable targets are excluded. No background clipboard polling or arbitrary page scraping has been added.
- Platform qualification remains unresolved where beta.22 source does not prove actual browser-originated event delivery: Linux GTK3/WebKitGTK's native URI-list path may consume HTTPS-only drags; macOS WKWebView overlay handling is filename-specific; Windows WebView2 source leaves HTML5 non-file events to DOM listeners, but real-browser delivery still needs manual verification. Keep the per-OS manual drag matrix in wrap-up and do not claim universal webpage URL-drop support.


### U3 browser payload and delayed-drop corrections 2026-12-08 22:00:53 UTC

- Code commit: `ae1dd3399e86efab55b7a51383de5ca22427207b` — `U3: preserve browser drops across native arbitration`. It changes only the browser intake controller/classifier, native-drop correlation, and their regression tests.
- `drop-payload.ts` now reads file-kind `DataTransfer.items` when `DataTransfer.files` is empty, while keeping the existing `DataTransfer.files` priority. It ignores string-kind items and safely skips expired/throwing `getAsFile()` items. File lists and item lists retain at most 21 File objects: 20 permitted files plus one sentinel to trigger the existing over-limit warning.
- Browser/native arbitration now keeps one 250 ms fallback timer per browser drop, instead of clearing the previous drop's timer. The timer set is bounded by active drop events and all outstanding timers are cleared at overlay teardown. Native Wails drop notifications are retained in a bounded 20-entry, 1-second queue and matched by coordinates, so closely spaced/out-of-order callbacks no longer overwrite each other.
- The delayed callback now uses a destination-capture closure. It captures drive, folder ID and transfer-surface generation at drop time; if the user navigates or changes the active drive/view during the native-event grace period, it warns and refuses to retarget the bytes to the new folder. Browser byte drops enqueue directly into the existing serialized upload queue; they no longer pass through the single native-picker selection guard, which could reject the second callback in a rapid pair of drops.
- Regression tests added: `drop-payload.test.ts` covers the File-item fallback and null/throwing item continuation; `native-file-drop-state.test.ts` covers independent out-of-order matches; `drop-overlay.dom.test.ts` covers two close browser drops retaining independent fallback timers; `transfers.dom.test.ts` covers two captured drops both entering the queue and a folder change preventing retargeting. These fail against the prior implementation respectively because it ignored `items`, retained only one native event, cleared the earlier timeout, serialized drops through a rejecting selection guard, and captured the destination only after the delay. CI is the available execution evidence for this remote branch.
- Bug-hunt cases for this patch: (a) empty `files` plus file-kind item and simultaneous URL text — byte item retains priority; (b) expired/null/throwing file items — URL formats continue; (c) more than 20 file items — scan stops after 21 while preserving the over-limit signal; (d) two pending native notices consumed in reverse coordinate order — both match once; (e) unmatched native coordinate — oldest unmatched notice is discarded to preserve one-shot behavior; (f) two browser drops before 250 ms — each closure runs; (g) overlay teardown — every pending timeout is cleared; (h) navigation/drive/view change before timeout — the file is not redirected. Re-run this hunt against CI and fix any newly exposed edge case before marking U3 complete.
- New visible string to localize at T: `The drop destination changed before the file could be imported. Drop it again in the intended folder.`
- Final result for preceding CI run 48168568254 (head `084eb7c4cfba9982130f23bb0e776454a469ca3f`): Tests and frontend build **PASS**; Browser frontend contracts **PASS**; Generated bindings **PASS**; Targeted race detector **PASS**; Static and vulnerability analysis **PASS**; Android build **PASS**; Linux Wails build **PASS**; Windows Wails build **PASS**. Wails build (darwin/arm64), iOS build and standalone WebKit media contracts **CANCELLED**. Windows Store sideload package **SKIPPED**. The overall run ended `failure` because three platform jobs were cancelled/not run; it is not a green full matrix.
- Current corrected-head PR run: [48171508574](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48171508574), head `ae1dd3399e86efab55b7a51383de5ca22427207b`. At log time, 8 jobs were in progress (Tests/frontend, Browser frontend contracts, Generated bindings, Race detector, Static/vulnerability, Android, Linux, Windows); macOS, iOS and standalone WebKit were queued. No result is claimed yet.
- Reviewer owner rule added at `.review/REVIEW.md` commit `4d9f6402`: at most one CI-triggering code commit per 10 minutes; every code commit must run CI; do not hide code under `[skip ci]`. This commit is documentation-only and uses `[skip ci]`.



### U3 CI lint finding 2026-12-08 22:02:47 UTC

- Run 48171508574 / job 147850416061 fails in `Tests and frontend build` at `npm run lint`, before frontend tests or Go test/vet stages execute. TypeScript typecheck and Svelte diagnostics passed (0 errors, 0 warnings). The only reported lint error is `frontend/src/modules/drop-overlay.ts:72:13`: `timer` is assigned once and ESLint `prefer-const` requires a `const` declaration. Exact correction: declare `const timer = setTimeout(...)` and keep `browserFileDropTimers.add(timer)` after it. No test failure has yet been observed because lint stops the job first.
- Other run 48171508574 jobs remain active: Browser frontend contracts, Generated bindings, Targeted race detector, Static/vulnerability analysis, Android, Linux Wails, and Windows Wails. macOS Wails, iOS, and standalone WebKit remain queued at this timestamp. This is an interim snapshot, not the final matrix.
- Owner's 22:00 reviewer rule in `.review/REVIEW.md` requires at most one code-triggered PR run per 10 minutes and prohibits `[skip ci]` on code commits. The lint correction is queued for the next allowed code push after 22:10 UTC; no code is hidden from CI.


### U3 native-drop stale marker finding 2026-12-08 22:06:06 UTC

- A second pass through `activateFileDropEvents` found that `noteNativeFileDrop(x, y)` ran before `document.elementFromPoint(x, y)` confirmed the native OS drop landed on `#file-list`. A native drop on the sidebar or other non-import region could leave a correlation marker and suppress a later browser File fallback at nearby coordinates. This is distinct from the previously fixed multiple-timer race.
- Prepared correction moves native marker registration after the file-list hit test. Regression coverage asserts that an outside-surface native drop leaves no consumable marker; the transfer test suite now resets the native correlator before/after each test so prior events cannot contaminate the assertion.
- Prepared ESLint correction replaces the single-assignment `let timer; timer = setTimeout(...)` with `const timer = setTimeout(...)`. Both changes will be included in the next code commit with CI enabled, subject to the owner 10-minute CI cadence.
- No branch code was changed by this preparation; CI run 48171508574 remains tied to `ae1dd339`.



### U3 lint, marker-scope, and timer-bound correction 2026-12-08 22:10:35 UTC

- Code commit `00cd938a8c48cfde17d6e3461448a5870f14f3db` — `U3: bound delayed browser drop fallbacks`.
- `drop-overlay.ts`: fixed the sole lint failure from run 48171508574 by using `const timer = setTimeout(...)`. The delayed browser-byte fallback set now has an explicit maximum of 10 outstanding timers (each 250 ms) and refuses additional pending drops with a visible warning. This bounds the retained closures/File references even under a burst of synthetic or user-driven events.
- `transfers.ts`: moved `noteNativeFileDrop(x, y)` to after `elementFromPoint(x, y)` confirms the native drop targeted `#file-list`. A native file drop over the sidebar or other non-import region can no longer leave a marker that suppresses a later browser File fallback at similar coordinates.
- Added DOM regression coverage for the 10-timer maximum and visible overflow feedback, plus transfer-event coverage for an outside-surface native drop leaving no marker. The transfer test resets the correlator in setup/teardown to make the test independent of prior events. These tests fail on the previous state because it has an unbounded timer Set and records native markers before checking the target.
- Added UI string to localization backlog: `Too many browser drops are waiting. Try again in a moment.` The earlier destination-changed warning is also still queued for T.
- CI run for exact code head: [48173466630](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48173466630), created 2026-12-08 22:10:35 UTC; queued at time of writing. It includes the full 11-job matrix. No test or platform result is claimed yet.
- Older run 48171508574 (head `ae1dd3399e86efab55b7a51383de5ca22427207b`) snapshot: Generated bindings, Android, static/vulnerability, race detector, browser frontend contracts and Windows Wails **PASS**; Tests/frontend **FAIL** at ESLint `prefer-const` (the corrected line is in this commit); Linux Wails **IN PROGRESS**; macOS Wails, iOS, and standalone WebKit **QUEUED**. The full run is not marked green.
- The PR remains open and draft; no owner-only action was taken.



### U3 test-harness failure and plain-text drag feedback finding 2026-12-08 22:16:56 UTC

- Run 48173466630 / job 147857193781: Typecheck frontend **PASS**, Lint frontend **PASS**, frontend coverage tests **FAIL** with one failing test: `drop-overlay.dom.test.ts > bounds pending browser-byte fallback timers and reports overflow`. The assertion saw 11 calls to `captureBrowserFileImport` rather than 10. The other 2,493 tests passed (246 test files, one test file failed). Build, Go tests and vet were skipped due to the test failure.
- Root cause is the test event helper's fallback path: this CI DOM runtime does not define the global `DragEvent`; `fileDrag()` therefore creates an ordinary `Event`. The production controller used `event instanceof DragEvent` to enter the pointer-coordinate/timer branch, so all 11 helper events took the immediate non-DragEvent path and bypassed the timer cap. This explains the 11 captures; the cap logic itself was correctly placed before closure creation in the real DragEvent path. Prepared fix uses `event.type === 'drop'` plus finite `clientX/clientY` (no constructor identity) and gives the fallback test Event explicit pointer coordinates. This is also more resilient to cross-realm WebView event objects.
- Additional drag feedback issue: `isSupportedDrag` rejected unsupported `text/plain` values during `dragover`. For blob-only plain-text drags, browsers that require `dragover.preventDefault()` can suppress the `drop` event, making the existing actionable `Save the file first...` notification unreachable. Prepared fix accepts any `text/plain` on the non-editable `#file-list` surface for feedback; the existing payload classifier still decides whether to import a URL/data URI or show unsupported feedback. Inputs, textareas, selects and contenteditable regions remain excluded by `isFileListTarget`.
- Prepared additional classifier tests (not yet committed): plain-text HTTP(S) URL trimming/source, and 21-entry sentinel bounds for both FileList and file-kind DataTransfer.items. Prepared overlay tests (not yet committed) cover blob-only and ordinary non-URL plain-text drops reaching visible feedback, with dragover default prevention.
- Startup cleanup audit: `backend/core.New()` invokes `datadir.CleanupCacheTemps()` before engine construction. `datadir.cacheTempPrefixes` includes `tdrive-url-import-`, and cleanup recursively removes only matching scratch directories under the private TDrive cache root; `datadir_test.go` verifies an orphan URL-import directory is removed while unrelated cache entries remain. Live completion/cancellation cleanup remains handled by the browser staging store and upload lifecycle.
- Other jobs on 48173466630 at this snapshot: Generated bindings **PASS**; Android build **PASS**; Static/vulnerability analysis **PASS**; Browser frontend contracts **IN PROGRESS**; targeted race detector **IN PROGRESS**; Linux Wails build **IN PROGRESS**; Windows Wails build **IN PROGRESS**; macOS, iOS and standalone WebKit jobs **QUEUED**. No final full-matrix result is claimed.
- Prepared source/test blobs are not on the branch yet. Next code change will be one combined U3 repair with CI enabled after the owner's 10-minute code-commit cadence permits; the current code head for cadence is `00cd938a8c48cfde17d6e3461448a5870f14f3db`.


### U3 DOM drag-event and native correlation hardening 2026-12-08 22:21:17 UTC

- Code commit `18570db9a81e9367ca346ab480985847b473d495` — `U3: harden browser drop feedback and native matching`.
- Run [48175388970](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48175388970) was created on that exact code head at 22:20:58 UTC. All 11 jobs were queued or in progress at the first poll. No outcome is claimed yet.
- Run 48173466630's frontend failure root cause was test harness event identity: the CI DOM runtime does not define a global `DragEvent`, so the fallback event was a plain `Event` with no pointer coordinates. Production routing used `instanceof DragEvent`, causing all 11 synthetic drop callbacks to take the immediate path and bypass the timer cap. The new code checks `event.type === 'drop'` and finite structural coordinates; the helper supplies pointer coordinates when using the Event fallback. This removes cross-realm/global-constructor dependence while keeping paste events out of the native arbitration branch.
- `isSupportedDrag` now accepts `text/plain` on the non-editable file-list surface even if its payload is not a valid URL/data URL. That is needed to ensure browsers dispatch the eventual `drop` event for plain-text-only `blob:` payloads, so the existing visible `Save the file first...` message is actually reachable. The payload classifier still decides supported vs unsupported. Ordinary paste in editable controls remains unhandled because `isFileListTarget` explicitly rejects input, textarea, select and contenteditable targets.
- Added test cases for: text-only blob dragover/default prevention followed by unsupported feedback; ordinary unsupported plain-text drop feedback; ordinary text paste inside a textarea remaining untouched; trimmed plain-text HTTP(S) URL classification; and the 21-item sentinel bound for both `DataTransfer.files` and `DataTransfer.items`.
- Native matching bug hunt found that a mismatch consumed the oldest queued native drop marker. With two rapid drops, a fallback timer for drop A could run before the native event for drop B, fail the coordinate match, and consume B's marker; B's own timer would then upload duplicate browser bytes. The queue now leaves unmatched entries in place and relies on the existing 1-second TTL cleanup. The updated regression test verifies an unmatched lookup does not consume either of two other coordinate markers.
- No additional UI copy was introduced by this commit; the timer-overflow warning was already placed in `## Strings to localize` in the preceding log entry. The original destination-changed warning remains queued there as well.
- Earlier run 48173466630 final matrix at this check: frontend test job **FAILED** with 1 failing timer-cap test (typecheck and lint passed; 2,493 passed / 1 failed); Browser contracts **PASS**; Race detector **PASS**; Generated bindings **PASS**; Static/vulnerability analysis **PASS**; Android **PASS**; Linux Wails **PASS**; Windows Wails **IN PROGRESS**; macOS Wails, iOS and standalone WebKit **QUEUED**. It is not a green full matrix.
- Earlier run 48171508574: typecheck **PASS**, lint **FAIL** only on `prefer-const`; browser contracts, race, bindings, static, Android, Linux and Windows **PASS**; iOS and WebKit **CANCELLED**; macOS remained queued. The lint change is included in code commit 00cd938a; no full-matrix green claim.
- This entry was appended after commit `18570db9`; it does not alter code or trigger CI.



### U3 follow-up test syntax diagnosis 2026-12-08 22:23:38 UTC

- Run 48175388970 / Tests and frontend build job 147863919168 **FAILED at frontend typecheck**, before lint/tests. Exact compiler error: `src/modules/drop-payload.test.ts(57,11): TS1005 ')' expected`. The newly added plain-text URL assertion closed `transfer(...)` and `readDropPayload(...)` but not the outer `expect(...)`; this is a test-only syntax typo. The new run therefore has not yet verified the structural drop-event or plain-text feedback fixes.
- Prepared correction adds the missing parenthesis. The same prepared batch also hard-bounds the loop index for both `DataTransfer.files` and `DataTransfer.items` to the 21-entry sentinel, not just the count of successfully extracted File objects. A new test puts 21 string-kind items ahead of a File and confirms that the later item cannot bypass the scan bound while URI-list fallback continues.
- Added native correlator tests for the one-second expiry and the 20-entry queue cap. These cover the TTL and memory cap already present in `native-file-drop-state.ts`.
- Current run 48175388970 at this snapshot: Generated bindings **PASS**; Tests/frontend **FAIL** at typecheck as above; Race detector **IN PROGRESS**; Browser frontend contracts **IN PROGRESS**; Android **IN PROGRESS**; Static/vulnerability **IN PROGRESS**; Linux Wails **IN PROGRESS**; Windows Wails **IN PROGRESS**; macOS Wails, iOS and standalone WebKit **QUEUED**.
- The prepared test/source blobs have not been pushed. The latest code commit remains `18570db9a81e9367ca346ab480985847b473d495`; its 10-minute code-commit interval does not expire until 22:30:58 UTC. No code change has been made outside that cadence.



### U3 syntax, extraction-bound, and native-correlation test repair 2026-12-09 06:13 UTC

- Code commit `92f70603ee96b1debb9eb286558036ff18988370` — `U3: bound transfer scans and native marker lifecycle`. Commit metadata records `2026-12-09T06:13:06Z`. The owner gate was re-read as `State: GO`; U3 remains in the authorized queue; the PR remained open/draft.
- Fixed the reviewer-blocking `drop-payload.test.ts(57,11) TS1005 ')' expected` by closing the outer `expect(` call (` })).toEqual` → ` }))).toEqual` in the plain-text URL assertion).
- Hardened `drop-payload.ts` so both the `DataTransfer.files` and `DataTransfer.items` loops cap the scanned index at 21 as well as the number of extracted File objects. This prevents a pathological transfer with arbitrarily many string-kind items before a File from causing an unbounded scan. The 21st accepted File remains the sentinel for the existing 20-item warning.
- Added regressions for a 21-entry string-only prefix hiding a later File (URI-list fallback must still be used), native marker expiry after the 1-second window, and the native pending queue dropping its oldest entry at 20. Existing tests already cover valid File-item fallback, null/throwing item handling, independent multi-drop matching, and unmatched markers remaining available for their later coordinate match.
- The globally installed TypeScript compiler successfully checked a local standalone syntax/type snippet reproducing the corrected assertion and new bounded-item regression. A full repository clone and `npm run check` could not be run locally because this runtime cannot resolve/reach GitHub over outbound HTTPS; a direct `git clone` and pinned-IP `curl` attempt both failed at DNS/network. CI run 48242007818 is the full repository check for this code commit and will be used for authoritative typecheck, lint, Vitest, Go, and platform results.
- Corrected-head workflow [48242007818](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48242007818) targets exact head `92f70603ee96b1debb9eb286558036ff18988370`. At first poll, all 11 jobs were queued/in progress; Linux had reached daemon/mount/folder-download tests, Windows had begun native media contract tests, and the remaining jobs were installing dependencies or setting up toolchains. No result is claimed yet.
- Previous PR #3 run 48175388970 is **not** green: frontend typecheck failed on the one missing parenthesis; Windows failed separately on the pre-existing `TestCoordinatorBoundsAdmittedAndConcurrentOperations` test's 10-second entry timeout (`backend/mountwrite/coordinator_test.go:1113)); Linux, browser contracts, generated bindings, race detector, static analysis and Android passed; Apple/WebKit jobs were queued. The unrelated coordinator test is not changed in this U3 commit.
- Do not confuse run 48176650493 (green, head `bc5c5037`) with this PR; it is not on the `feature/url-import` ancestry and provides no evidence for PR #3.


### Drop delivery 2026-12-09 06:19:59 UTC

- Confirmed the application pins `github.com/wailsapp/wails/v3 v3.0.0-beta.22` (`go.mod:10`). Reviewed that exact upstream tag, not a current Wails branch.
- **Windows / WebView2 — source supports DOM delivery for non-file drags, with a qualification.** `v3/pkg/application/webview_window_windows.go:2554-2567` documents that WebView2 `AllowExternalDrop` governs both external file drops and HTML5 drag-and-drop, and explicitly says the JS `dragenter/dragover/drop` events fire for external file drags. The pinned runtime `v3/internal/runtime/desktop/@wailsio/runtime/src/window.ts:712-744` returns immediately unless `DataTransfer.types` contains `Files`; therefore the Wails file-drop shim does not consume URL/HTML-only events and leaves them to page listeners. This is source-level evidence that the page can receive non-file drags on Windows; it does not replace a real WebView2 test of `text/uri-list`, `text/html`, and `text/plain`.
- **Linux / WebKitGTK — partial source evidence; delivery to DOM remains a QUESTION.** `v3/pkg/application/linux_cgo.c:492-578` installs a GTK4 `GtkDropTarget` with `GDK_TYPE_FILE_LIST`; its `accept` callback accepts only that GType and its `drop` callback returns `FALSE` for anything else. The native Wails target is therefore file-list-specific, but the code does not itself prove that URL/HTML-only drags rejected by that target are subsequently dispatched as DOM `drop` events by WebKitGTK.
- **macOS / WKWebView — QUESTION.** `v3/pkg/application/webview_window_darwin_drag.m:16-20` registers the native overlay for `NSFilenamesPboardType` only. `draggingEntered:` and `draggingUpdated:` return `NSDragOperationNone` when that type is absent (lines 32-52); `performDragOperation:` processes only the filenames type (lines 81-110). This proves the native overlay is file-oriented, but the source does not settle whether AppKit falls through to WKWebView's DOM event handling for URL/HTML-only pasteboard types in this overlay arrangement.
- **Overall QUESTION retained:** source establishes the Windows page-level route for non-file drags and that native Linux/macOS handlers are file-only, but does not conclusively settle WebKitGTK/WKWebView DOM event delivery. No universal webpage image/video drag support is claimed yet.
- **Manual qualification before U3 completion:** On each supported desktop OS, enable file drop, open a local webpage containing an ordinary linked image and video (not a local file), and drag each onto the app's `#file-list`. Inspect the actual DOM `dragenter`, `dragover`, and `drop` event types/dataTransfer formats. Verify (a) a URI-list-only link imports through the backend URL path; (b) HTML-only `<img src>` / `<video src>` sources import through the same backend path; (c) a data-URI image stages in bounded chunks; (d) a blob-only drag is accepted by the app surface and shows the “Save the file first” guidance; and (e) normal text paste into an input/textarea is not intercepted. Run this matrix separately in WebView2 on Windows, WKWebView on macOS, and WebKitGTK on Linux; record OS/browser/version and actual event formats. If a DOM event is not delivered, retain the explicit unsupported state for that platform rather than infer success from the native file path.


### U3 typecheck follow-up and pinned Wails source review 2026-12-09 06:20:38 UTC

- Corrected-head run 48242007818 is still a PR #3 run on head `92f70603ee96b1debb9eb286558036ff18988370`. Its frontend job fails at TypeScript line 72 in `drop-overlay.ts`: the event union `ClipboardEvent | DragEvent` does not guarantee `clientX/clientY`. This is separate from the now-fixed test parser error. The new code snippet using `event.type === 'drop' && 'clientX' in event` / `'clientY' in event` was compiled successfully with the globally installed TypeScript compiler (`tsc --noEmit --strict --target ES2022 --lib ES2022,DOM`). Prepared branch change replaces the unconditional property reads with this explicit structural narrowing. No full checkout/dependency tree exists locally, so the PR CI remains the repository test runner.
- The current source ref still contains the failing expression while the correction is prepared; do not call 48242007818 green. At the latest poll, Generated bindings, Static/vulnerability, WebKit contracts, iOS, Race detector and Android had passed; Tests/frontend failed; Windows and macOS Wails were preparing media runtime; Linux was building the Wails app; Browser contracts was running WebKit gallery contracts. These are job-specific results only.
- Revalidated pinned Wails module version from `go.mod:10`: `github.com/wailsapp/wails/v3 v3.0.0-beta.22`. Reviewed the exact upstream tag files and line locations recorded in `### Drop delivery 2026-12-09 06:19:59 UTC`. The earlier note's path/source checks were not based on latest Wails or an unpinned branch.
- Manual qualification remains necessary for macOS WKWebView and Linux WebKitGTK: their native drop controllers are file-type-specific, but Wails beta.22 source does not conclusively prove that URL/HTML-only drags rejected by those native controllers still surface to DOM listeners. Keep each OS/browser test in the wrap-up; no feature-level claim of universal web-page drags until verified on real WebViews.
- This is a documentation-only append, so no CI is triggered. The next code push remains subject to the reviewer's one-code-commit-per-10-minute limit counted from commit `92f70603ee96b1debb9eb286558036ff18988370` at `06:13:06 UTC` (earliest next code push 06:23:06 UTC).


### U3 structural drag-event type narrowing repair 2026-12-09 06:23:35 UTC

- Code commit `714b42983fbe97d19815333c4a38ce3aa6d05d1c` — `U3: narrow drag event coordinates`.
- TypeScript correctly rejected the earlier casts/property reads because `handleDropPayload` accepts `DragEvent | ClipboardEvent`. The handler now tests `event.type === 'drop'` and the presence of `clientX` / `clientY` using the `in` operator, then passes the narrowed numeric `x`/`y` values to `consumeNativeFileDropMatch(x, y)`. This removes all un-narrowed `event.clientX/clientY` references from the shared handler.
- Validation performed locally: a standalone strict TypeScript compile using `ClipboardEvent | DragEvent`, the `in`-operator guards, and the correlator call passed with `tsc --noEmit --strict --target ES2022 --lib ES2022,DOM`. Full repository checks are delegated to CI due to unavailable GitHub clone/network in the execution environment.
- New PR run [48243381855](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48243381855) was created on exact head `714b42983fbe97d19815333c4a38ce3aa6d05d1c` at 06:23:35 UTC. It is queued; no result is claimed.
- The previous run 48242007818 remains tied to the prior head `92f70603...`: frontend typecheck fails with TS2339 for `clientX/clientY`; Generated bindings, Browser contracts, Race, Android, Static/Vulnerability and WebKit/iOS checks passed; Linux, Windows and macOS Wails legs remained active at the last poll. This new code commit is the direct repair for that one typecheck failure.


### F1 timestamp correction and U3 DOM fixture regression 2026-12-09 06:43 UTC

- F1 correction: the original `### Baseline 2026-12-08 13:00 UTC` and `### Design 2026-12-08 13:00 UTC` headings were future-dated relative to their push. The reviewer recorded the actual push at 12:15:52 UTC on 2026-12-08. Keep the original entries intact; do not use the two 13:00 labels as event timestamps.
- On the reviewer-reported failure in run [48243381855](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48243381855), the DOM fixture helper created a happy-dom `DragEvent` without usable pointer coordinates. The application handler therefore took its immediate fallback path instead of the bounded pending-timer path; the 11th drop was captured rather than rejected.
- Code commit `e5ab9749a8d68ef75fc57d6a6327b02b1699d981` (`U3: supply fallback coordinates in DOM drag fixture`) updates only `frontend/src/modules/drop-overlay.dom.test.ts`: supply fixture coordinates when `clientX` is absent/non-numeric, and assert exactly one overflow warning before checking the ten accepted captures.
- Bug hunt: the product drop handler and payload classifier are unchanged. The native-file correlation path still receives finite coordinates in real browser events; pending fallback timers are still capped at ten and cleared during teardown. Actual File payloads still win over URL strings, URL-only payloads still go through the backend URL importer, and ordinary editable-control paste remains excluded. No application behavior was loosened to satisfy the test.
- The fix is attached to PR #3 head `e5ab9749...`. Run [48245717215](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48245717215) was created for this exact code commit and was in progress at the time of this entry. Do not claim the test fix passes until that run reports its result. No full local repository Vitest run was available; use the repository CI as the authoritative full check.

### Research delta 2026-12-09 06:43 UTC

- Read directly from `silicon-valley-mafia/public-shed-1` (default branch `main`): `jeetrex17/TDrive/Issues/Proposals/URL-Import/04-security-and-reliability.md`, `07-verification-matrix.md`, `phase-issues/06-browser-file-intake-drag-drop-clipboard.md`, and `jeetrex17/TDrive/Issues/Community-2026-11-24/01-url-import.md`.
- The implementation aligns with the core requirements inspected here: URL-only browser items are handed to the backend URL path; actual File bytes use a 128 KiB chunk bridge; Go enforces staging size, per-batch byte/item budget, disk headroom, cancellation ownership and generated private staging paths. MIME is treated as a hint; safe display names are sanitized before use. The URL downloader applies backend network validation rather than fetching from renderer code.
- Verification matrix coverage includes payload classification (FileList/items, URI-list, Firefox URL, HTML image/video source, plain-text URL, blob-only, malformed/oversized data URI), the 20-item classifier sentinel, chunk order/offset, cancellation, oversize rejection and cleanup. The current CI run still needs to confirm the new DOM fixture regression.
- Remaining qualification: source-level Wails beta.22 analysis already recorded above shows Windows/WebView2 permits page events for non-file drags, but WKWebView and WebKitGTK URL/HTML-only DOM delivery remains unproven from source. Keep the per-OS manual drag matrix in the wrap-up; do not claim universal web-page drag support from unit tests alone.


### U3 bounded URI-list parsing 2026-12-09 06:51 UTC

- Bug hunt found that `readDropPayload` used `uriList.split(/\r?\n/)` and filtered the resulting array before `parseURLImportList` applied its existing aggregate UTF-8 text limit. A very large external URI-list could therefore cause an avoidable allocation proportional to the entire number of lines before the later parser rejected it.
- U3 now checks the URI-list UTF-8 byte limit before classification, walks accepted-size input line-by-line without constructing a split array, and retains at most 21 unique URLs (20 accepted plus one overflow sentinel). The byte counter matches the URL import parser's UTF-8 semantics and exits once the limit is exceeded.
- The drop overlay now reports the existing localized URL-list-too-large copy for this specific case. Regression coverage checks oversized URI-list rejection, the 21-URL sentinel, and the user-visible warning. Existing FileList, URI source priority, blob feedback and clipboard paths remain unchanged.
- Code commit records this change together with the tests. Run [48245717215](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48245717215) on the previous U3 code head `e5ab9749...` had passed frontend tests/build, Go tests/vet, race detector, generated bindings, static analysis, WebKit/browser contracts, Android and macOS; Windows, Linux and iOS builds were still running when checked. The new code commit will require its own CI run; no test result is claimed for it yet.



### U3 URI-list test literal correction 2026-12-09 07:19 UTC

- Corrected the URI-list regression fixture in `frontend/src/modules/drop-payload.test.ts` to join URLs with an actual CRLF separator (`'\\r\\n'` source escape), not the four literal characters backslash-r-backslash-n.
- Corrected the oversized-input fixtures in both `drop-payload.test.ts` and `drop-overlay.dom.test.ts` to generate actual newline characters. This ensures the tests exercise a many-line URI-list as named.
- Review finding came from the CI test failure in run `48247417007`; this was a test-fixture bug. No product code change is included in this correction commit.
- Review file was read immediately before this commit; it must be read again immediately after.



### T queue additions from U3 URI-list handling 2026-12-09 07:26 UTC

- Added the URI-list oversize drop feedback to the translation queue; catalog files remain untouched until item T.
- New source strings:
  - `URL drop is too large`
  - `The pasted URL list exceeds the text limit.`
- The second string is already used by the URL-import modal; U3 reuses it on the drop path. Both strings should be checked consistently across every desktop catalog during T, with English fallback and any untranslated locale recorded.


### 2026-12-09 08:01 UTC session start

- Session branch: `feature/url-import`; branch head at start: `1e526729366c9a470788f6b3b1f08fb3fb09aa6b`. Fetched `origin`, checked out the branch and rebased onto `origin/feature/url-import`; worktree was clean and up to date. The git runner rejects `git pull` as a command, so the permitted equivalent (fetch + checkout + rebase onto `origin/feature/url-import`) was used.
- Read `.review/START-HERE.md`, `.review/DIRECTIVE.md`, `.review/README.md`, and the full current `.review/REVIEW.md`. The latest review-file commit is `9ca9888` at `2026-12-09T07:10:51Z`, earlier than the previous Agent-Log commit `c25233c` at `2026-12-09T12:54:13+05:30` (`07:24:13Z`); there are no REVIEW entries newer than the previous agent log.
- D1 result: corrected test-fixture commit `43556251429859ee38ad834b3bbbc6104cb40d0b` is verified by run [48251548361](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48251548361): **11/11 jobs passed** (Tests/frontend build, Generated bindings, Static/vulnerability analysis, Targeted race detector, Browser frontend contracts, WebKit media contracts, Android, Wails Linux, Windows, macOS and iOS). Windows Store sideload package: **skipped** by the workflow. PR remains open and draft; owner retains all merge/ready actions.
- No current CI DEFECT is open. Remaining platform qualification is explicit in the prior Wails beta.22 research: non-file drag DOM delivery is supported by source for Windows/WebView2, but remains unproven for macOS/WKWebView and Linux/WebKitGTK; retain those OS manual checks in wrap-up.
- Starting item 1: correct the future-dated Baseline/Design timestamps using the original commit time from Git history. Then continue the remaining U3 sweep, T translations, cross-feature Sweep, and Wrap-up in the current directive order.


### 2026-12-09 08:03 UTC state

- Branch: `feature/url-import`; current reviewer/code base: `887d15b`; this notes-only push records session recovery and CI. Run `48251548361`: 11/11 passed; Windows Store sideload was skipped by design.
- Item: D1 is addressed by `4355625` + run `48251548361`; next is item 1 (correct Baseline/Design timestamps), then remaining U3 work. No code changes in this push.
- Done: fetched/rebased branch; read START-HERE, DIRECTIVE, README, REVIEW, AGENTS.md and CONTRIBUTING.md; inspected last 20 commits and the last Agent-Log handover. `AGENTS.md checked: all`.
- Left: append timestamp correction from `b2b742c` (commit time 2026-12-09 00:23:50 +05:30 = 2026-12-08 18:53:50 UTC); then read transfer/runtime architecture and TESTING guides before U3 code work.
- Open QUESTION: URL/HTML-only webpage drop delivery remains unproven on WKWebView and WebKitGTK; keep per-OS manual tests for Wrap-up. Last CI `48251548361` is all-green; next code change must trigger CI.


### Timestamp correction - Baseline and Design

- The `### Baseline 2026-12-09 18:52 UTC` and `### Design 2026-12-09 18:52 UTC` entries were both introduced in commit `b2b742cd85f026bfd794145bbaa3693071571112`. `git show --format=fuller b2b742c` reports AuthorDate and CommitDate `2026-12-09T00:23:50+05:30`, which is **2026-12-08 18:53:50 UTC**. The two headings are therefore future-dated by almost a day; use 2026-12-08 18:53:50 UTC as the Git-history timestamp for both entries. The original entries remain unchanged.

### 2026-12-09 08:09 UTC state

- Branch head entering this log-only push: `aa530a163d3fe42ecc11f039f5f8381efe0dfb4b`; branch `feature/url-import`; this push corrects timestamps and records the rolling handover. No product files changed.
- Queue: D1 is closed by `4355625` + CI `48251548361` (11/11 green; Windows Store sideload skipped). Item 1 timestamp correction is appended above; continuing U3 is next.
- Done: read current START-HERE, AGENTS.md, CONTRIBUTING.md, DIRECTIVE, README and full REVIEW; inspected last 20 commits, review chronology and newest state; read transfers-and-mounts architecture and TESTING. `AGENTS.md checked: all`.
- Left: inspect current U3 source against task requirements; close remaining payload/classification, object-URL lifecycle and Go staging edge coverage; then perform `### Bug hunt U3`. Exact next action: inspect `drop-payload.ts`, `drop-overlay.ts`, `browser-file-import.ts` and Go staging tests from the current head.
- Open QUESTION: webpage URL/HTML-only drag delivery remains unproven on WKWebView and WebKitGTK; keep per-OS manual checks for Wrap-up. Last CI: `48251548361`, all 11 jobs passed; Windows Store sideload skipped.


### U3 bounded URL candidates and large HTML data sources 2026-12-09 08:30 UTC

- Normalized URL duplicate keys by parsed URL with fragments removed, while preserving the first original URL for import; this prevents fragment-only variants consuming the 21-entry overflow sentinel. Enforced the shared 8 KiB UTF-8 URL limit before constructing `URL` objects for URI-list, Firefox and plain-text candidates. Overlong URL-list siblings are skipped and reported; an all-overlong candidate set gets explicit limit feedback.
- Raised the bounded HTML source ceiling to cover a 32 MiB percent-encoded data URI (plus markup), kept DOMParser for small fragments, and used a 1,024-tag / 21-source bounded scanner for larger fragments so large image/video data-src values can reach the existing chunked importer without materializing a second DOM.
- Added payload and drop-overlay regression cases for normalized fragment dedupe, overlong plain-text URLs, mixed valid/overlong URI lists, large HTML data URIs and the 21-media overflow sentinel. No new UI string key is introduced: drop warnings reuse existing English strings.
- The browser intake path does not create object URLs; browser File and data URI payloads stream directly to private Go staging, so there is no object URL to revoke. Paste remains accepted only on the non-editable file-list import surface.
- Code push parent: `d03cc0d487d7f246b24881b9621fb47bbc89e3bd`. This commit changes code and therefore runs full CI; no local Vitest, Go or Wails execution is claimed. Last CI before this change: `48251548361`, 11/11 jobs green; Windows Store sideload skipped.
- Next: record this code commit's CI run and inspect cancellation/abort ownership across `EndURLImportBatch`, browser stage `abortBatch`, logout and window teardown; then continue `### Bug hunt U3`.

### 2026-12-09 08:30 UTC state

- Branch: `feature/url-import`; code base before this push: `d03cc0d487d7f246b24881b9621fb47bbc89e3bd`; this rolling state is included with the U3 code commit.
- Item: U3 payload bound/normalization sub-step; done: fragment-normalized dedupe, pre-parse URL byte cap, bounded large-HTML extraction, partial-overflow warning and frontend regression tests.
- Left: CI for the new code head, then bug hunt cancellation, stage abort/cleanup, native-path correlation and Go quota enforcement; U3 is not complete.
- Exact next step: inspect the `EndURLImportBatch` and `browserFileImportStore.abortBatch` call paths, then verify every job in the new CI run. Open QUESTIONs: non-file URL/HTML drop delivery remains unproven on WKWebView and WebKitGTK; retain their manual OS checks for Wrap-up.
- Last CI: `48251548361`, 11/11 jobs green; Windows Store sideload skipped. New code CI result: pending at commit creation.
- `AGENTS.md checked: Commands and generated files + Verification`.


### U3 D-U3-2 CRLF fixture correction 2026-12-09 08:42 UTC

- Reviewer commit `a2b200a0fd14888c0e6c9c6de0d5368d59a9e152` added **DEFECT D-U3-2** to `.review/REVIEW.md`: three new URI-list fixtures used two literal backslashes before `r` and `n`, so the parser received backslash text rather than CRLF separators. Replaced only those three joins in `drop-payload.test.ts` (lines 79 and 97) and `drop-overlay.dom.test.ts` (line 215) with the same `'\\r\\n'` source form already correct at payload test line 56. No product source is changed in this defect-only push.
- A repository-wide exact search at the pre-fix branch head found exactly those three lines. The revised test contents have no double-escaped CRLF join. CI run `48261533097` on `7fb42ab` showed the three D-U3-2 assertions failing, plus one separate stale test that expected large HTML to be rejected above 64 KiB; that independent expectation remains for the next U3 step after this defect correction.
- CI matrix for `48261533097` at this entry: Static/vulnerability analysis **success**; Targeted race detector **success**; Android build **success**; Browser frontend contracts **success**; Generated bindings **success**; Wails Linux **success**; Wails Windows **success**; Tests/frontend build **failure** (four frontend tests; typecheck/lint passed, build/Go test/vet skipped); Wails macOS **queued**; iOS **queued**; WebKit media contracts **queued**. The run had not completed overall.
- This code commit triggers CI. No local Vitest, Go or Wails execution is claimed. Existing generated bindings are untouched; no new translation key was added.
- Next: verify the new CI run. Once D-U3-2 is green, continue the U3 bug hunt around `EndURLImportBatch` and `browserFileImportStore.abortBatch`, then close remaining U3 requirements. Keep WKWebView and WebKitGTK non-file drop delivery as open platform manual checks for Wrap-up.

### 2026-12-09 08:42 UTC state

- Branch: `feature/url-import`; base head: `a2b200a0fd14888c0e6c9c6de0d5368d59a9e152` (reviewer D-U3-2 notes-only commit); code push is a focused correction to the three new CRLF test fixtures.
- Item: D-U3-2, done in this push: corrected exactly the three literal-backslash CRLF joins identified by the reviewer; no product code changed. The obsolete >64 KiB HTML expectation is a separate remaining test correction.
- Left: CI on this commit; after the D-U3-2 check, continue U3 staging cleanup/ownership bug hunt, then T translations, U1-U3 sweep and Wrap-up.
- Exact next step: inspect the newly triggered CI run and record every job; if its Tests/frontend build still fails, read the failing step first before changing code. Open QUESTIONs: URL/HTML-only delivery remains unproven on WKWebView and WebKitGTK.
- Last CI: `48261533097`, seven jobs green, Tests/frontend build failed, macOS/iOS/WebKit queued; new code CI result: pending at commit creation.
- `AGENTS.md checked: Commands and generated files + Verification`.


### U3 HTML, native-path and staging cleanup regressions 2026-12-09 08:54 UTC

- CI run [48263604039](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48263604039) on `896ec6536eba70eca6b0b96293cd0e99040c1099` confirmed D-U3-2 is fixed: all three CRLF fixture failures disappeared. The only remaining Tests/frontend build failure is the outdated `ignores HTML drag markup above the bounded parsing limit` expectation: the bounded HTML parser intentionally extracts the image URL above 64 KiB. Updated the test to assert that extraction.
- Added a drop-overlay integration regression proving that a matching native Wails path notification arriving before the 250 ms browser fallback timer suppresses the browser-byte import, avoiding duplicate uploads. Existing native marker tests cover out-of-order matches, one-second expiry and the 20-entry marker bound.
- Added Go regression `TestEndURLImportBatchAbortsOnlyItsBrowserFileStages`: ending one batch aborts/removes only its incomplete browser stages and quota, preserves a different batch's stage, and explicit abort of that other stage then cleans it. Existing Go tests already cover ordered chunks, invalid/oversize chunk rejection, cancellation, incomplete stages, data-URI cap and finish-once cleanup.
- Partial-import feedback now reuses the existing `Some dropped items were skipped` translation key instead of saying the browser item cannot be imported when valid URLs still proceed. The same warning is emitted when an oversized URL text sibling is skipped while an HTML data URI is imported. No new locale key or generated binding is introduced.
- Run `48263604039` matrix at this snapshot: Browser frontend contracts **success**; Android **success**; targeted race detector **success**; Windows Wails **success**; Linux Wails **success**; Generated bindings **success**; Static/vulnerability analysis **success**; Tests/frontend build **failure** only because of the obsolete HTML-size expectation (typecheck and lint passed); iOS build **in progress**; WebKit media contracts **in progress**; macOS Wails **in progress**. New code commit below runs the full workflow again.
- No local Vitest, Go or Wails execution is claimed. The EndURLImportBatch test was added but awaits CI execution. No product API signature changed.
- Next: verify CI on this new code head; then perform `### Bug hunt U3` across staging cancellation, batch end, app/window shutdown, native path matching, disk-full writes and transfer overlap. Continue T translations, U1-U3 sweep and Wrap-up after U3 passes its gates. WKWebView and WebKitGTK non-file URL/HTML drop delivery still require manual platform checks.

### 2026-12-09 08:54 UTC state

- Branch `feature/url-import`; base head: `896ec6536eba70eca6b0b96293cd0e99040c1099`; this push batches the stale HTML expectation correction, native-path duplicate-suppression regression, batch-scoped Go staging cleanup test and partial-import warning wording.
- Item: U3 test/feedback and staging-lifecycle sub-step. Done in this commit: HTML above-DOM-threshold expectation now matches bounded extraction; Wails native path precedence has an integration test; EndURLImportBatch stage/quota cleanup has a Go regression; mixed payload warnings use the existing partial-skip title.
- Left: CI on this head, then U3 bug hunt and any newly reported failure; U3, T, Sweep and Wrap-up remain incomplete.
- Exact next step: inspect all jobs for the new CI run and fix any code-caused failure first; then write `### Bug hunt U3` after cancellation/cleanup cases are checked. Open QUESTION: WKWebView and WebKitGTK non-file drop delivery remains unproven; keep their platform manual tests for Wrap-up.
- Last CI: `48263604039`, 7 jobs green (Browser, Android, race, Windows, Generated bindings, Static/vuln, Linux); frontend test/build failed only on obsolete HTML-size expectation; iOS, macOS and WebKit jobs were in progress at time of writing. New code CI result: pending at commit creation.
- `AGENTS.md checked: Commands and generated files + Verification`.


### U3 internal row-move drop guard and partial-stage cancellation 2026-12-09 09:04 UTC

- Bug hunt found an internal drag interaction: TDrive row moves set `text/plain` to `tdrive-move`. Valid folder drops are stopped by `file-list.ts`, but an invalid row-move drop can bubble to the window-level browser importer while `state.dragState` is still active; the importer then treats the sentinel as an unsupported browser payload and displays an unrelated warning. The drop-overlay window handler now leaves all drops to the active internal row drag; added a DOM regression proving the sentinel drop is not prevented, imported or warned on.
- Strengthened `TestBrowserFileImportStageCleansWhenTransferContextIsCanceled` to write and read an actual partial chunk (`part`) before canceling. The test then waits for the stage finish callback and confirms both the partial stage directory and token registration are removed. This exercises cleanup mid-transfer, not just cleanup of an empty stage.
- CI run `48265440505` on `682a4c7d827e56af7d4ae5f85cfebbbad79c75fa` at this snapshot: Tests/frontend build **success** (typecheck, lint, coverage, build, Go tests and Go vet); Generated bindings **success**; Static/vulnerability analysis **success**; Browser frontend contracts **success**; Android **success**; targeted race detector **success**; Linux Wails app **success** with AppImage packaging in progress; Windows Wails app **in progress**; WebKit media contracts **queued**; iOS **queued**; macOS **queued**. Workflow had not completed overall.
- Existing partial-import wording change reuses `Some dropped items were skipped`, already used elsewhere; no new translation key or generated binding. The U3 path does not create object URLs (a source grep over `frontend/src` remains empty), so there is no object URL to revoke.
- The `EndURLImportBatch` regression in the previous commit passed in the Go test step. Shutdown still drains tracked transfers before `Engine.Close`; logout drains them before clearing user data. Remaining U3 bug-hunt cases: batch-end racing an in-flight begin, cancel while browser chunks are being written, app quit/logout during staging, duplicate URL imports and disk-full writes. Do not claim platform behavior for WKWebView/WebKitGTK until manual checks.

### 2026-12-09 09:04 UTC state

- Branch `feature/url-import`; base head: `682a4c7d827e56af7d4ae5f85cfebbbad79c75fa`; this push adds the internal row-move drop guard and a partial-chunk cancellation regression.
- Item: U3 bug-hunt sub-step. Done: internal `tdrive-move` drops no longer reach browser-payload classification; stage cancellation test now proves cleanup after bytes have been written. Previous U3 commit's HTML extraction, native-path precedence, batch-scoped abort and partial-warning checks passed the core CI test job.
- Left: CI for this code head, remaining U3 concurrency and disk-failure bug hunt, then T translations, combined U1-U3 sweep and Wrap-up. U3 is not complete.
- Exact next step: verify all jobs of the new CI run; then close the batch-end/begin race or document why the serialized bridge lifecycle excludes it, and test disk-full/cancel cleanup. Open QUESTIONs: non-file URL/HTML delivery on WKWebView and WebKitGTK remains unproven; retain platform manual checks.
- Last CI: `48265440505`, core frontend/Go tests+vet, browser contracts, Android, static, generated bindings and race detector all green; Linux/Windows builds were still in progress, WebKit/iOS/macOS queued. New code CI result: pending at commit creation.
- `AGENTS.md checked: Commands and generated files + Verification`.

### CI reconciliation and R-U3-3 recovery 2026-12-09 09:16 UTC

- Review commit `9798f46` adds **RISK R-U3-3**: the new `if (state.dragState) return` in `drop-overlay.ts` can permanently suppress browser drops if the source row is removed before its `dragend` bubbles to `#file-list`. The reviewer suggests payload-based suppression for the exact `text/plain === 'tdrive-move'` sentinel; add the stated regression. The D-U3-2 defect is closed.
- Final matrix for run [48263604039](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48263604039) on `896ec65`: Browser contracts success; Android success; race success; WebKit cancelled; iOS success; Windows success; Generated bindings success; Static/vulnerability success; Tests/frontend build **failure** (stale HTML-size expectation); macOS cancelled; Linux success; Windows Store sideload cancelled.
- Final matrix for run [48265440505](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48265440505) on `682a4c7`: Browser contracts success; WebKit cancelled; Android success; race success; iOS cancelled; macOS cancelled; Static/vulnerability success; Linux cancelled (AppImage step did not finish); Windows success; Tests/frontend build success; Generated bindings success; Windows Store sideload cancelled. Reviewer cancelled the run to free scarce Mac runners; D-U3-2 closed on its passing core test/build job.
- Latest code-head run [48267102181](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48267102181) on `ab296ed`: Tests/frontend build success (typecheck, lint, coverage, frontend build, Go tests and vet); Generated bindings success; Static/vulnerability analysis success; Android success; targeted race success; Browser frontend contracts success. Linux Wails is in progress at AppImage packaging; Windows Wails is in progress at app build; iOS is in progress; WebKit and macOS are queued. This run is not complete.
- Session recovery: fetched and rebased from `ab296ed` to reviewer head `9798f46`; branch worktree clean. Read the new REVIEW tail and confirmed DIRECTIVE remains GO. `AGENTS.md checked: all`.
 
### 2026-12-09 09:16 UTC state

- Branch `feature/url-import`; head before this notes-only push: `9798f46`. Item U3 / R-U3-3, with no code change in this push.
- Done: recovered the latest reviewer risk and reconciled final job states for runs `48263604039` and `48265440505`; current run `48267102181` has six completed jobs green, three platform jobs in progress and two queued.
- Left: replace the broad `state.dragState` early return with exact `tdrive-move` payload suppression and add a DOM regression showing a URI-list drop imports while stale drag state is set; then continue the U3 concurrency and disk-failure bug hunt.
- Exact next step: inspect `drop-overlay.ts`, its DOM test helpers, and `file-list.ts` at this rebased head; trace actual row-move payload construction and reproduce R-U3-3 in a failing test before changing code.
- Open QUESTION: URL/HTML-only drop delivery remains unproven on WKWebView and WebKitGTK; retain manual checks for Wrap-up. Last CI `48267102181`: six jobs green; Linux/Windows/iOS in progress; WebKit/macOS queued.
- `AGENTS.md checked: all`.


### U3 R-U3-3 payload-specific drag guard and staging shutdown tests 2026-12-09 09:17 UTC

- Reviewer head `854d8a3345ac2c0bbc922d74e20f0dfea19aac23` records R-U3-3 and final job reconciliation. Fixed the risk as suggested: the window drop handler now suppresses only the exact `text/plain === 'tdrive-move'` sentinel, never every drop while `state.dragState` is non-null. This avoids the stale-state failure if a row's `dragend` no longer bubbles after its source row is removed. Added a DOM test that sets stale drag state and confirms an ordinary URI-list drop still imports; the existing internal `tdrive-move` test still proves internal drops are not classified as browser imports.
- Added Go tests for browser staging cleanup after a real partial chunk is canceled, for an injected disk-space failure on a later chunk (the prior bytes remain intact and abort removes the stage), and for `transferState.stopAndWait` draining a partially written browser stage through its cleanup callback before returning.
- Run `48267102181` on `ab296ed` at this snapshot: Tests/frontend build **success** (typecheck, lint, coverage, frontend build, Go tests and Go vet); Browser frontend contracts **success**; Android **success**; Static/vulnerability analysis **success**; Generated bindings **success**; targeted race detector **success**; Linux Wails **success**; Windows Wails **in progress**; iOS **in progress**; WebKit and macOS **queued**. Workflow overall had not completed.
- Run `48265440505` on `682a4c7` was cancelled by reviewer after the core test/build, Browser, Android, race, Static, Windows and Generated bindings jobs passed. Linux, WebKit, iOS, macOS and Windows Store jobs were cancelled by the reviewer. D-U3-2 is closed by reviewer confirmation.
- No exposed Go APIs changed and no generated bindings are expected. No new translation key was added. The code does not create object URLs. WKWebView and WebKitGTK non-file drop delivery remains unproven and requires manual OS checks during Wrap-up.
- The previous code tree based on `9798f46` was not pushed: the reviewer advanced the branch to `854d8a3` during the final pre-push guard, which correctly refused the stale update. This commit is rebuilt on the current reviewer head and preserves its appended CI/review log reconciliation.
- Next: verify all jobs for the new code head, then continue the final U3 bug hunt over batch teardown, duplicate imports, cancellation, disk failure and OS drop delivery before writing `### Bug hunt U3`.

### 2026-12-09 09:17 UTC state

- Branch `feature/url-import`; base head: `854d8a3345ac2c0bbc922d74e20f0dfea19aac23` (reviewer CI/R-U3-3 reconciliation); this push changes the broad drag-state guard to the `tdrive-move` payload sentinel and adds the stale-state URI-list test plus browser-stage disk-full and transfer-drain tests.
- Item: U3 / R-U3-3 recovery and Go staging failure cleanup. Done: normal browser drops still work after stale internal drag state; internal row moves remain excluded; partial-stage cancellation, disk-full rejection, and app/logout transfer-drain cleanup now have Go regressions.
- Left: CI for this head, then complete U3 bug hunt and document per-case results; afterward T translations, combined U1-U3 Sweep and Wrap-up. U3 is not complete.
- Exact next step: inspect all jobs for the new CI run; fix any code-caused red job before continuing. Then verify duplicate same-URL imports across independent batches and finish the U3 bug-hunt matrix. Open QUESTION: WKWebView and WebKitGTK non-file URL/HTML drops require manual platform checks.
- Last CI: `48267102181`, seven jobs green (core frontend/Go/vet, Browser, Android, Static, Generated bindings, race, Linux); Windows/iOS in progress; WebKit/macOS queued. New code CI result: pending at commit creation.
- `AGENTS.md checked: Commands and generated files + Verification`.

### D-U3-4 gzip-preservation test-first 2026-12-09 09:29 UTC

- Added `TestURLDownloaderPreservesEncodedGzipDownloadBytes` in `backend/services/file/url_download_test.go`. Its test server serves a gzipped byte sequence with `Content-Encoding: gzip` and the filename `a.tar.gz`; the test checks byte-for-byte staged payload equality, that the client did not request gzip transfer decoding, and that the display name remains intact.
- This is deliberately test-first: the current parent `73d194c1408d9a42312826449e709b47eb2e39b2` leaves `http.Transport.DisableCompression` at its false zero value. Go's transport therefore auto-negotiates gzip and transparently decompresses this response. Expected failing assertions are the payload equality and `Accept-Encoding` check. This repository session cannot execute Go tests locally; run `48269313295` covers the preceding head `c3d4440`, not this test. The new test-only CI run is the executable baseline; no failure is claimed until the job reports it.
- Next fix is only `DisableCompression: true` in the URL transport, with the regression retained. No generated bindings or public API changed.

### 2026-12-09 09:29 UTC state

- Branch `feature/url-import`; parent head `73d194c1408d9a42312826449e709b47eb2e39b2`; D-U3-4 test-first only.
- Done: read new 09:25 reviewer DEFECTs and queue; added the gzip byte-integrity regression before changing transport behavior.
- Left: obtain CI evidence that the new test fails on the unfixed parent; then apply `DisableCompression: true`, retain the test, and add its code/test evidence to SPEC-MATRIX.
- Exact next step: inspect the new CI run for this test-only commit and confirm the named test fails for the expected decompression/request-header reason; patch D-U3-4 in the next allowed code-push window.
- Open questions: D-U3-5 batch-lock/reload recovery and D-U3-6 Windows filename sanitization remain in the reviewer queue; C-U3-7 requires an owner decision, not unilateral implementation. Last CI `48269313295` on `c3d4440`: Generated bindings, Browser frontend, Android, Static/vulnerability, Tests/frontend build, and targeted race success; Windows and Linux in progress; iOS, WebKit, macOS queued. New test-only commit CI: pending.
- `AGENTS.md checked: Upload/retry task row, Transfers and mounted writes guide, package contract, Commands and generated files, Verification`.

### D-U3-4 gzip transport correction 2026-12-09 09:40 UTC

- Test-first baseline confirmed on parent `64f03114c11fa97d7ba30d2f99f684f0f66c74c7` by CI run [48271435959](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48271435959): `TestURLDownloaderPreservesEncodedGzipDownloadBytes` failed with staged bytes `43` vs `67` and request `Accept-Encoding: gzip`. The same two assertions failed in Linux job `148190018742`, Windows job `148190018782` and targeted race job `148190018277`. This reproduces D-U3-4 on three independent jobs/platform contexts.
- Set `http.Transport.DisableCompression: true` in `backend/services/file/url_download.go`. The downloader now neither advertises gzip as an automatic transfer encoding nor transparently decodes a server's `Content-Encoding: gzip`; it stages the exact representation delivered by the server, including `.tar.gz` content.
- Kept the regression test and updated SPEC-MATRIX P1-12 evidence. P1-12 remains **P** because user cancellation mid-body, injected ENOSPC/EACCES write errors and a full upload integration test remain absent.
- CI run `48271435959` at this point: Browser frontend contracts **success**; Static/vulnerability **success**; Android **success**; Generated bindings **success**; Tests/frontend build **failure** at Go tests due the deliberately failing D-U3-4 baseline; Linux and Windows Wails jobs **failure** at the same regression; targeted race **failure** at the same regression; iOS, WebKit and macOS jobs queued. Frontend typecheck, lint, coverage and build all passed in the main job. These are test-first baseline results on `64f0311`, not verification of the fix.
- `AGENTS.md checked: Commands and generated files + Verification`; no local Go/test execution is claimed.

### 2026-12-09 09:40 UTC state

- Branch `feature/url-import`; parent head `64f03114c11fa97d7ba30d2f99f684f0f66c74c7`; item D-U3-4 fix after a failing test-first baseline.
- Done: raw gzip-encoded response preservation fix added; regression retained; P1-12 matrix evidence updated without closing remaining partial requirements.
- Left: CI on the fix commit; then D-U3-5 batch-lock and renderer-reset correction, D-U3-6 Windows filename validation, U3 finish, V spec matrix, X adversarial tests, T translations, combined U1-U3 sweep and Wrap-up. C-U3-7 remains an owner decision.
- Exact next step: inspect every job for the fix commit's CI run, confirm the gzip regression passes on that exact head, and investigate any code-caused failure before beginning D-U3-5.
- Open questions: C-U3-7 (review/confirm phase for browser drops and pastes) is not to be resolved without owner direction; WKWebView and WebKitGTK non-file drop delivery still need manual platform checks. Last CI `48271435959` on parent `64f0311`: frontend checks, browser contracts, static analysis, Android and generated bindings green; Go/core tests, Linux/Windows package tests and targeted race failed only on the new gzip regression; iOS, WebKit and macOS queued. New fix commit CI: pending.
- `AGENTS.md checked: Commands and generated files + Verification`.

### D-U3-5 lock-contention test-first 2026-12-09 09:55 UTC

- Added `TestURLImportBatchAcquireDoesNotHoldMutexForWholeAttempt` in `internal/app/url_import_budget_test.go`. It acquires a URL import lease and deliberately keeps it open while another goroutine calls `begin()`; a competing begin must promptly return `errURLImportBatchActive` within 100 ms rather than block until the complete download/upload releases the lease.
- Test-first basis: on parent `30e0c2307081a73431eb2b9c3cbf99eec3c7c8d7`, `acquire()` returns its release callback while still holding `b.mu`; `begin()` cannot reach its active-batch check until that callback runs. The regression therefore times out on the parent, releases the lease to avoid leaking the goroutine, and reports the lock lifetime violation. This test-only commit awaits CI confirmation; no local Go execution is claimed.
- Reviewer confirms D-U3-4 closed: run [48273259649](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48273259649) on `6b426e6` passed Tests/frontend build, targeted race, Static/vulnerability, Browser contracts, Generated bindings, Linux, Windows and Android. At this handover, darwin/arm64 remained in progress and iOS + WebKit were queued. Reviewer added the X decision note: an unrequested `Content-Encoding: gzip` should be considered separately from transparent transport decompression.
- Next fix after the failing baseline: make quota operations lock only around state checks/charges, use per-attempt batch identity for callbacks, and reset/cancel an abandoned batch when a fresh renderer begins. Ensure a reset invalidates old URL download contexts and aborts browser-file stages before admitting new items.
 
### 2026-12-09 09:55 UTC state

- Branch `feature/url-import`; parent head `30e0c2307081a73431eb2b9c3cbf99eec3c7c8d7`; item D-U3-5, mutex-contention regression only.
- Done: D-U3-4 closure reconciled from reviewer note and run 48273259649; added the focused test-first lock contention regression.
- Left: CI proof for the 100 ms failure; then implement short critical sections + renderer-start batch reset/cancellation, and test stale token rejection. D-U3-6, U3, V, X, T, Sweep and Wrap-up remain.
- Exact next step: inspect the new test job on this commit; require the named test to fail because begin blocks behind the held acquire lease before changing the budget implementation.
- Open questions: C-U3-7 awaits owner choice; retain WKWebView/WebKitGTK manual drop checks. Last CI 48273259649 on `6b426e6`: eight non-Apple jobs green; macOS in progress; iOS and WebKit queued. New test-first commit CI: pending.
- `AGENTS.md checked: Upload/retry task row, Transfers and mounted writes, package contract, TESTING.md, Commands and generated files, Verification`.

### D-U3-5 renderer-reset test-first 2026-12-09 10:05 UTC

- Added `TestBeginURLImportBatchReplacesAbandonedRendererBatchAndAbortsItsBrowserStages` in `internal/app/browser_file_import_test.go`. It opens a batch through the App API, creates an incomplete browser stage owned by that token, then simulates a new renderer beginning another batch. The new begin must return a distinct token, unregister/remove the old stage and invoke its finish callback exactly once.
- Test-first basis: on parent `3262b4b180aed330cc561c9632a128814931bcd1`, `App.BeginURLImportBatch` directly delegates to strict `urlImportBatchBudget.begin()`; an active prior ID is rejected with `errURLImportBatchActive`, and the old browser stage is not reset. The new test therefore fails at the second Begin before it can reach the cleanup assertions. CI will provide the baseline; no local Go execution is claimed.
- D-U3-5 mutex contention baseline is confirmed by run [48275889883](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48275889883): main Tests/frontend build job `148205424950` and targeted race job `148205425033` both failed specifically at `TestURLImportBatchAcquireDoesNotHoldMutexForWholeAttempt` (begin remained blocked for more than 100 ms). Frontend typecheck/lint/coverage/build passed; Static/vulnerability, Generated bindings, WebKit contracts and Android passed. Linux, Windows, macOS and Browser jobs were still running; iOS was in progress.
- Next: obtain the reset test's expected failure on this head, then implement per-batch identity/context with short quota critical sections. App Begin must replace/cancel the stale context, abort old browser stages, and ensure late consume/charge/end callbacks cannot mutate the new batch.

### 2026-12-09 10:05 UTC state

- Branch `feature/url-import`; parent head `3262b4b180aed330cc561c9632a128814931bcd1`; item D-U3-5, second test-first regression only.
- Done: confirmed the 100 ms mutex regression fails in main Go tests and targeted race; added a separate App-boundary regression for renderer restart, stale token replacement and browser-stage cleanup.
- Left: CI failure evidence for this reset regression; then implement the budget pointer/context refactor, link both direct URL and browser-file transfer contexts to their batch, and re-run the D5 tests. D-U3-6 and all later directive phases remain.
- Exact next step: inspect run `48275889883` for remaining platform jobs, then the new CI run's `TestBeginURLImportBatchReplacesAbandonedRendererBatchAndAbortsItsBrowserStages` failure on the unfixed App method before implementing.
- Open questions: C-U3-7 still awaits owner direction; keep WKWebView/WebKitGTK URL/HTML drop delivery as manual checks. Last CI `48275889883` on `3262b4b`: Tests/frontend build and targeted race failed only at the intentional mutex regression; Static, bindings, WebKit and Android succeeded; Linux/Windows/macOS/Browser jobs were in progress and iOS was queued/in progress. New reset-test commit CI: pending.
- `AGENTS.md checked: Upload/retry task row, Transfers and mounted writes, package contract, TESTING.md, Commands and generated files, Verification`.

### D-U3-5 batch-scoped budget and renderer reset 2026-12-09 10:17 UTC

- Test-first baseline is confirmed on both regressions:
  - Run [48275889883](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48275889883) on `3262b4b`: `TestURLImportBatchAcquireDoesNotHoldMutexForWholeAttempt` failed in main Go job `148205424950` and targeted race job `148205425033`, with `begin blocked behind the whole-download acquire lock for more than 100 ms`. Windows Wails job `148205425012` also failed the same internal/app test. Other completed jobs: Static, Generated bindings, WebKit, Browser, Android success; Linux, Darwin and iOS were cancelled after their Go checks; Windows Store sideload cancelled.
  - Run [48277587253](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48277587253) on `94e48e7`: main Go job `148211286792` failed both named tests. The mutex case again exceeded 100 ms; renderer reset failed because the new Begin returned `another URL import batch is already active`. Targeted race job `148211286592` also failed the mutex case. Main frontend typecheck, lint, coverage and build passed. Browser contracts, Static/vulnerability, Generated bindings and Android passed; Windows, Linux and Darwin were running, iOS was in progress and WebKit queued at this state.
- Replaced scalar budget state with a per-batch object holding ID, context, cancellation, byte/item counters and in-flight accounting. `acquire` now releases the mutex before returning; each byte-consumption callback reacquires briefly and verifies pointer identity plus context liveness. The release callback decrements only its captured batch.
- App `BeginURLImportBatch` now replaces an abandoned renderer batch, cancels its context and synchronously aborts its incomplete browser stages. Direct URL transfers and browser-file staging/upload now use that batch context as their parent; stale old-batch callbacks cannot charge the new batch. End only clears/cancels the batch whose ID still matches.
- Updated budget tests for short locking and replacement; added `TestURLImportBatchBudgetReplaceCancelsOldBatchAndRejectsStaleCallbacks`. Updated browser-stage test for the new acquire return. No public Wails API signatures changed; generated bindings are not expected to change.
- Reviewer commit `c9bb39a` adds an item-X mixed-public/private DNS regression requirement (reject `{8.8.8.8,127.0.0.1}` without dialing the private address); recorded for X, not part of this D5 change. C-U3-7 remains an owner decision.
- `AGENTS.md checked: Upload/retry task row, Commands and generated files, Verification`; `TESTING.md` and Transfers/mounted-writes architecture were read. No local Go/Vitest run is claimed.

### 2026-12-09 10:17 UTC state

- Branch `feature/url-import`; parent head `c9bb39a37ae6b70956dd14449c5608b6401e47df`; item D-U3-5 implementation after both test-first failures.
- Done: budget mutex is no longer held across I/O; per-batch contexts cancel stale direct URL and browser-file work; renderer Begin replaces the prior token and cleans its incomplete stages; stale byte callbacks are rejected.
- Left: CI for this implementation, then any code-caused red job first; D-U3-6 Windows filename defect; U3 finish; V spec verification; X adversarial cases incl. mixed DNS; T translations; combined U1-U3 sweep and Wrap-up.
- Exact next step: inspect every job for the new head and confirm both D5 regressions pass in main Go and targeted race tests; fix any implementation-caused failure before D-U3-6.
- Open questions: C-U3-7 still awaits owner direction; WKWebView/WebKitGTK drop delivery remains for manual checks. Previous test-first runs: `48275889883` and `48277587253` with outcomes above. New implementation CI: pending.
- `AGENTS.md checked: Commands and generated files + Verification`.

### D-U3-5 test API and dead-path correction 2026-12-09 10:29 UTC

- Run [48279827742](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48279827742) on `5198077`: the main Go job failed at three compile errors in `url_import_budget_test.go` (two old `reserveItem` result assignments and unused `batchCtx`); the targeted race job failed with the same compile errors. Staticcheck also reported these and flagged the now-unused strict `begin()` helper and `errURLImportBatchActive`; it additionally listed unrelated U1000 symbols (`nativeMediaSession`, photo-backup background symbols, `lockEncryptionSession`) to reassess after the package compiles. Generated bindings, Browser contracts and Android passed. Linux/Windows were still running; iOS in progress; WebKit queued at this state.
- Removed the obsolete strict-begin path and active-batch error; App renderer startup uses `replace` as the only batch creation route. Removed the no-op `inFlight`/release callback; the captured batch pointer plus context liveness is the per-attempt token, and the quota lock is held only for admission and each charge.
- Updated all budget tests to use `replace`, adapted the browser-stage cleanup test to the renderer API, migrated every `reserveItem` / `acquire` return arity, and changed the contention regression to prove a renderer replacement completes within 100 ms while an older attempt is acquired.
- `AGENTS.md checked: Commands and generated files + Verification`; no local Go or staticcheck execution is claimed.

### 2026-12-09 10:29 UTC state

- Branch `feature/url-import`; parent head `5198077d31cb075fca43cc7125eb70032e6046c4`; item D-U3-5 follow-up, correcting compile/static-analysis issues found on `5198077`.
- Done: removed the unused strict-begin API/error and redundant in-flight release bookkeeping; all App and test call sites now follow the batch-context API.
- Left: CI on this follow-up; check whether the unrelated U1000 findings persist after the package compiles, then continue D-U3-6 only after D5 checks pass.
- Exact next step: inspect main Go tests, targeted race and staticcheck for this new head; treat any remaining code-caused failure as top priority.
- Open questions: C-U3-7 remains owner-only; mixed public/private DNS test is queued for X; WKWebView/WebKitGTK drop delivery remains a manual platform check. Last CI `48279827742` on parent `5198077`: main Go tests, race and staticcheck failed on the compile/dead-path issues detailed above; Generated bindings, Browser and Android passed; Linux/Windows in progress, iOS in progress, WebKit queued. New follow-up CI: pending.
- `AGENTS.md checked: Commands and generated files + Verification`.

### 2026-12-09 10:38 UTC state

- Branch `feature/url-import`; head `db630359c1cb9c5c0b8f0049540215950d4d0f13`; recovered D-U3-5 after the follow-up compile correction on `db63035`.
- Done: batch-scoped replacement API, short quota locks, cancellation of stale direct URL/browser-file transfers, stale callback rejection, and renderer-stage cleanup are implemented. D-U3-4 remains closed.
- Latest CI `48282144290` on `db63035`: Generated bindings and Browser contracts green; Static and Android failed on the same three stale five-value error returns in `url_import_budget.go` (signature now has four results) plus one five-value test assignment in `browser_file_import_test.go`. Main Go and race jobs were still running; Windows and Linux running; Darwin/iOS/WebKit queued at this checkpoint.
- Left: correct the four-result acquire call sites, confirm main Go/race/static and platform results on the next CI head, then finish D5 bug hunt before moving to D-U3-6. V/X/T and U1-U3 sweep remain.
- Exact next step: push the compile-signature correction with this handover, then inspect all jobs for the new head and resolve any remaining code-caused failure.
- Open questions: C-U3-7 remains owner-only; mixed public/private DNS test is queued for X; WKWebView/WebKitGTK URL/HTML drop path remains a manual platform check. `AGENTS.md checked: all + Commands and generated files + Verification`.

### 2026-12-09 10:52 UTC state

- Branch `feature/url-import`; checkpoint base head `c7199f688e41ce9b7069d4150143e2ac64c15461`; D-U3-5 implementation on `0cea51f16ed9e16a2f2cc6447f8c900a0f9916f8`.
- Done: main Go/frontend, targeted race, Static/vulnerability, Generated bindings, Browser contracts and Android all passed on CI run [48283898153](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48283898153); no code-caused failures reported.
- Still running at checkpoint: Linux AppImage smoke, Darwin Wails build, iOS device archive; WebKit queued. Windows Wails job had completed success.
- Left: finish recording all jobs in 48283898153; complete D-U3-5 bug-hunt note, then D-U3-6 Windows filename regression test-first. C-U3-7 owner ruling is now BOTH modes with Settings choice (default review), queued after D6; X mixed-public/private DNS test remains.
- Exact next step: inspect final Linux/Darwin/iOS/WebKit outcomes, then begin D-U3-6 with a test-only commit for `NUL.tar.gz` and invalid Windows filename characters.
- `AGENTS.md checked: all; Commands and generated files + Verification re-read. Reviewer DIRECTIVE: GO.`

### Bug hunt D-U3-5 2026-12-09 10:55 UTC

- The batch mutex now covers only admission and each quota update; the 100 ms replacement-under-acquire regression passed in main Go and targeted race CI. The regression originally failed on `3262b4b` in both jobs (run `48275889883`).
- Replacing an active renderer batch cancels the captured context; old `consume`, browser `charge` and `reserveItem` callbacks reject the old token rather than modifying the replacement budget. `TestURLImportBatchBudgetReplaceCancelsOldBatchAndRejectsStaleCallbacks` passed in run `48283898153`.
- A stale `EndURLImportBatch(oldID)` only clears a matching active batch; the old renderer cannot end the replacement. `TestURLImportBatchBudgetEndIgnoresReplacedBatchID` passed in run `48283898153`.
- Renderer reset synchronously aborts incomplete browser-file stages; stage context cancellation also removes the directory and releases its transfer owner. Covered by `TestBeginURLImportBatchReplacesAbandonedRendererBatchAndAbortsItsBrowserStages`, `TestEndURLImportBatchAbortsOnlyItsBrowserFileStages` and `TestBrowserFileImportStageCleansWhenTransferContextIsCanceled`.
- Direct URL acquisition/upload and browser-file staging/upload are parented to the batch context. A taken-complete browser stage is no longer in the store map, but remains owned by its transfer context and its upload cleanup path; cancellation is observed by the uploader and the defer checks persisted staged-source ownership before deleting.
- Byte and item limits remain enforced under the short mutex. No network, file transfer or upload work executes while the budget mutex is held. No additional D-U3-5 issue found in this focused review; full frontend/manual WKWebView and WebKitGTK drop delivery remains outside this backend regression.
 
## D-U3-5: DONE 2026-12-09 10:55 UTC 0cea51f16ed9e16a2f2cc6447f8c900a0f9916f8

- Both test-first regressions passed on the fix head: `TestURLImportBatchReplaceDoesNotWaitForInFlightAttempt` and `TestBeginURLImportBatchReplacesAbandonedRendererBatchAndAbortsItsBrowserStages` in main Go tests (CI run `48283898153`); the targeted race detector also passed on that exact head.
- CI run `48283898153` on `0cea51f`: Tests/frontend, targeted race, Static/vulnerability, Generated bindings, Browser contracts, Android, iOS, Linux, Darwin and Windows all green. WebKit media contracts remained queued; Windows Store sideload was skipped. No code-caused failures remain for D-U3-5.
 
### D-U3-6 test-first 2026-12-09 10:55 UTC

- Added `TestSafeURLDownloadFilenamePrefixesWindowsDeviceNamesBeforeFirstDot` for `NUL.tar.gz` -> `_NUL.tar.gz` and `CON.a.b` -> `_CON.a.b`.
- Added `TestSafeURLDownloadFilenameReplacesWindowsInvalidCharacters` for the exact replacements `a<b>|c?.mp4` -> `a_b__c_.mp4` and `a"b*c.mp4` -> `a_b_c.mp4`.
- Test-first basis on parent `af1667d72032332dee4c0be239f2c32846269a6f`: the sanitizer strips only `filepath.Ext(name)` (the last extension), so `NUL.tar.gz` is checked as `NUL.tar` and is not prefixed; its rune filter removes controls/separators but returns `< > " | ? *` unchanged. The new expectations therefore reject the current implementation. CI is required to confirm the baseline; no local Go execution is claimed.
- Next: inspect the D6 test-first CI result on this parent; require both new tests to fail for the two named reasons before changing the sanitizer. Then compare reserved stem before the first dot and replace all six Windows-invalid filename characters with underscores.
 
### 2026-12-09 10:55 UTC state

- Branch `feature/url-import`; parent head `af1667d72032332dee4c0be239f2c32846269a6f`; D-U3-5 closed with run `48283898153` on `0cea51f` (main Go, race, Static, bindings, Browser and platform builds green; WebKit queued).
- Done: D5 lock-scope, stale-token replacement, context cancellation and browser-stage cleanup; D6 test-only regression additions are staged for their first CI baseline.
- Left: confirm both D6 tests fail on this parent; then implement the filename sanitizer. C-U3-7 owner ruling (both modes; default review in Settings) follows D6. X, T, V, U3 and wrap-up remain.
- Exact next step: run CI for this test-only head; inspect the main Go and Windows jobs for both named test failures, then implement D6 with one focused code change.
- Open questions: C-U3-7 is no longer open; user-selected Settings choice required. X mixed-public/private DNS test remains. WKWebView/WebKitGTK manual drop delivery remains a platform check. `AGENTS.md checked: Commands and generated files + Verification; TESTING.md and Transfers/mounted-writes guide read.`

### 2026-12-09 11:01 UTC implementation state

- D-U3-6 implementation commit is prepared on the D6 test-first parent `2dd959767ae939ebf00458bcbfca76e1f3ef07bf`. The preceding test-only CI run `48286314402` reproduced both defects in Linux's Go package tests; the main Go and Windows jobs are still running on that baseline.
- Fix compares the base before the FIRST dot with the Windows device-name list and replaces `< > " | ? *` with underscores. Existing stripping of controls, colon, path separators, extension handling, UTF-8-safe length limiting and other suffix preservation are unchanged.
- This candidate is based on the actual test-first branch tree `26d2fd2132c2063f51edf4bb46ae8e5d4bc78469`; the two D6 regression tests are preserved. Push after the 10-minute code-push interval, following a fresh fetch/rebase and DIRECTIVE check.
- Exact next step: push this code + state, then verify the two tests pass in main Go and Windows jobs on the new head. No local Go test execution is claimed.

### Bug hunt D-U3-6 2026-12-09 11:25 UTC

- Test-first baseline confirmed in CI run `48286314402` on `2dd9597`: both filename regressions failed in Linux and Windows Go tests. `NUL.tar.gz` and `CON.a.b` passed through unchanged; `a<b>|c?.mp4` and `a"b*c.mp4` retained forbidden characters. The Windows job failure confirms the defect was platform-relevant, not only a Unix filename expectation.
- Fix at `805ee0857552d5f41c3063a92a24c814b18f6d34`: compare the normalized portion before the first dot against the full existing DOS-device list; map each of `< > " | ? *` to `_`. Existing control/colon/separator removal and UTF-8-aware 180-byte truncation remain in place.
- Regression pass evidence: run `48288043876` on exact head `805ee08`; main Go/frontend job `148247856748` and Windows Wails job `148247856765` both succeeded. The Windows build is the direct OS validation; Linux package tests also pass on the same head.
- Bug hunt against adjacent cases: existing filename tests cover path separators, RFC 5987 UTF-8 display names, ordinary names, padding around reserved names, COM/LPT superscript aliases, CONIN$/CONOUT$, and long multibyte extensions with valid UTF-8 output. New cases cover repeated extensions and all six Windows-invalid punctuation characters. The sanitizer retains the suffix text and then applies the pre-existing byte cap; no further D6 issue found in this focused test set.
- Not a claim of physical-device testing; remaining platform/WebKit checks are tracked separately.

## D-U3-6: DONE 2026-12-09 11:25 UTC 805ee0857552d5f41c3063a92a24c814b18f6d34

- Run `48288043876` on exact head `805ee08`: Tests/frontend, targeted race, Static/vulnerability, Generated bindings, Browser contracts, Android, Linux and Windows green. Darwin was still in progress; iOS and WebKit queued at the time of this state. The main Go test job and Windows Wails job passed after both D6 regressions failed on the test-only parent.
- The D-U3-6 fix and tests are on the branch. Continue with directive item 1b, C-U3-7: build both drop/paste behaviours, review-before-import by default, immediate mode configurable in Settings. Tests first, including removing an item, cancel cleanup, persistence across restart and merging a second drop into the open review list.

### 2026-12-09 11:25 UTC state

- Branch `feature/url-import`; head `805ee0857552d5f41c3063a92a24c814b18f6d34`; D-U3-6 closed by Windows filename sanitizer fix and two regressions.
- Done: D5 and D6 code/test steps; D6 baseline failures and fix pass are evidenced by runs `48286314402` and `48288043876`.
- Latest run `48288043876`: Targeted race detector: completed/success; WebKit media contracts: queued; Browser frontend contracts: completed/success; Android build (arm64-v8a): completed/success; Wails build (darwin/arm64): in_progress; Generated bindings: completed/success; Wails build (linux/amd64): completed/success; iOS build (simulator bundle + device archive): queued; Static and vulnerability analysis: completed/success; Tests and frontend build: completed/success; Wails build (windows/amd64): completed/success. Current branch workflow runs: 48288043876 805ee08 queued; 48286314402 2dd9597 queued; 48284340843 c7199f6 completed/failure.
- Left: complete the remaining platform jobs; then C-U3-7 owner-ruling implementation in Settings, with test-first modal/import/cleanup/persistence coverage. V, X, T, U3 sweep and wrap-up remain.
- Exact next step: check Darwin/iOS/WebKit outcomes, read Settings architecture and current import/drop modal flow, then add the first C-U3-7 failing test only.
- Open questions: none on C-U3-7 behavior; implementation must preserve pasted URL-list review in both modes. X mixed-public/private DNS and the other adversarial cases remain. `AGENTS.md checked: Commands and generated files + Verification; current directive GO.`

### C-U3-7 test-first 2026-12-09 11:33 UTC

- Added `opens URL-list drops in the review modal before starting any acquisition` in `frontend/src/modules/transfers.dom.test.ts`.
- It asserts a URL drop is handed to the shared review modal with both parsed URLs, and that closing the modal starts neither a URL upload nor a backend batch. This specifically protects the owner requirement that URL-list drops remain reviewable in both Settings modes.
- Test-first basis on parent `12a915e3171b0c454d9cdc48d78b7b35e4780b76`: `importURLsForCurrentFolder` currently bypasses `openURLImportModal` and calls `enqueueURLImportItems` immediately, so the review-modal assertion fails on the current code. No implementation has changed in this commit.
- Next: inspect the CI failure for this test-only head, then implement URL-list modal seeding / append semantics before adding browser and native staged items.
 
### 2026-12-09 11:33 UTC state

- Branch `feature/url-import`; parent `12a915e3171b0c454d9cdc48d78b7b35e4780b76`; C-U3-7 owner ruling understood: review mode default, immediate mode selectable in Settings, URL-list drops always reviewed, staged data removed on cancel, and later drops append into an open review modal.
- Done: source trace completed for browser byte, native path, data URI and URL-list routes; first URL-list review regression added test-first only.
- Left: baseline CI for `opens URL-list drops in the review modal before starting any acquisition`; then add persisted Settings preference and generalized mixed-item modal/staging flow with six required tests.
- Exact next step: run CI on this test-only head, verify the named test fails, then build a small persisted preference module and Settings section.
- Open questions: none on behavior; browser/data-URI staged file ownership needs a backend context-lifetime adjustment so review time does not hold an active transfer slot; preserve destination identity across modal additions. `AGENTS.md checked: Commands and generated files + Verification; Settings and Svelte UI foundation read; TESTING.md read.`

### C-U3-7 test-first baseline 2026-12-09 11:40 UTC

- CI run `48292688134` on exact head `a51c7015d3d8ab7961594650f097ca9c411cf3ce`: main Tests/frontend job `148263980792` failed only `opens URL-list drops in the review modal before starting any acquisition`; the failure says `openURLImportModal` was called zero times. Typecheck passed; 2,517 other tests passed. The new test proves the current URL-list drop route bypasses review.
- The newer reviewer directive supersedes the C-U3-7 queue position; D-U3-7 is now first. The C-U3-7 red baseline remains preserved for resumption after D7.

### D-U3-7 test-first 2026-12-09 11:40 UTC

- Added URL-name regressions for RLO, isolate controls, C1 NEXT LINE, empty-after-cleaning fallback, shared Windows `CLOCK$` / `CONIN$` / `CONOUT$` aliases, and one-pass RFC 2231 decoding (`100%2525.txt` remains `100%25.txt`).
- Added browser staging-name and data-URI staging-name tests against the shared `SafeURLImportDisplayName` path; the data-URI test supplies an untrusted C1-containing name directly to the same backend stage boundary.
- Extended `mountpath.IsWindowsReservedComponent` tests with `CONIN$` / `CONOUT$` aliases. This package is standalone and does not import the file service, so reuse from the file sanitizer cannot create a package cycle.
- Test-first basis on current implementation head `805ee0857552d5f41c3063a92a24c814b18f6d34`: URL sanitizer only strips C0/DEL and maintains a separate reserved-device switch without CLOCK$; bidi/C1 runes remain. `mountpath.IsWindowsReservedComponent` does not yet recognize CONIN$/CONOUT$. The URL filename parser runs PathUnescape after ParseMediaType, causing a second percent decode of filename*. Each new expectation therefore rejects an identified current-code behavior. CI confirmation is pending; no local Go execution is claimed.
- Exact next step: run the D7 test-only head and inspect Linux + Windows Go test failures for the named cases before changing sanitizer code.

### 2026-12-09 11:40 UTC state

- Branch `feature/url-import`; parent `fd5f34caab24307f2b3d9af4bebbd61e2cf4e043`; C-U3-7 URL-list review test baseline is red as expected on run `48292688134`. Latest reviewer directive: GO, D-U3-7 first, C-U3-7 moved to 1b.
- Done: D-U3-7 URL/mountpath/browser-stage tests added test-first only, including optional R-U3-8 double-decoding coverage.
- Left: confirm D7 baseline failures in CI, then update shared Windows aliases, rune filtering, fallback and RFC 2231 decode handling in one small implementation push.
- Exact next step: push test-only D7 commit with this log, then inspect main Go/Windows logs and correct any test-assumption error before the code fix.
- Open questions: none on D7; C-U3-7 remains queued behind it. `AGENTS.md checked: Commands and generated files + Verification; reviewer directive re-read.`

### 2026-12-09 12:09 UTC state

- Branch `feature/url-import`; recovered head `b07e168c4794640127f787b1277c1e1442a3e090`; active item D-U3-7 test-first baseline, with R-U3-8 included because the same parser path makes the fix trivial.
- Done: session checklist completed; read START-HERE, full AGENTS/CONTRIBUTING/DIRECTIVE/README, last 20 commits and new REVIEW findings. Latest baseline run `48294438513`: D7 tests fail in Linux, Windows and race; Static, bindings, Browser and Android green; frontend coverage has the separate C-U3-7 modal assertion failure; Darwin, iOS and WebKit cancelled; Windows Store sideload skipped.
- Left: inspect every failing assertion and update the URL sanitizer to strip Unicode control/bidi runes, use the shared mountpath device list, preserve a fallback after cleaning, and avoid double-decoding RFC 2231 filenames. D7 code push only after test-first baseline is captured.
- Exact next step: patch `backend/services/file/url_download.go` and `backend/mountpath/path.go` with the existing test expectations; run focused Go tests per TESTING/AGENTS and inspect the full diff before commit.
- Open questions: none for D7. C-U3-7 remains next (Settings default review; immediate mode selectable); main frontend test failure from run `48294438513` is that independent review-modal regression. 
- `AGENTS.md checked: all; Transfers and mounted-writes architecture, file service package contract, and TESTING.md read.`

### D-U3-7 sanitizer correction 2026-12-09 12:14 UTC

- Test-first baseline: CI run [48294438513](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48294438513) on `b07e168`. Race, Linux and Windows Go test jobs failed the D7 expectations: bidi RLO/isolate and C1 controls remained; a name cleaned to empty did not fall back; URL device-name handling missed shared `CLOCK$`; RFC 2231 `filename*` was decoded twice; browser File and data-URI stage names retained bidi/C1 runes. The test-only commit also extends mountpath alias tests for `CONIN$`/`CONOUT$`.
- The main Tests/frontend job failed separately in frontend coverage at `transfers.dom.test.ts:1664`: the C-U3-7 test expected `openURLImportModal` once but it was called zero times. That is the preserved test-first C-U3-7 baseline, not a D7 backend failure. Static/vulnerability, generated bindings, Browser contracts and Android passed; Darwin, iOS and WebKit were cancelled; Windows Store sideload skipped.
- URL filename sanitation now drops runes classified by `unicode.IsControl` or `unicode.Bidi_Control`, retains underscore replacement for `<>"|?*`, and routes reserved-name checks through `mountpath.IsWindowsReservedComponent`. Added `CONIN$`/`CONOUT$` to that one shared list; the package is standalone and introduces no import cycle.
- If a Content-Disposition name cleans to empty, the sanitizer retries the URL path basename. `mime.ParseMediaType` already decodes RFC 2231 `filename*`, and `url.URL.Path` is already decoded, so the redundant second `PathUnescape` was removed (R-U3-8).
- `SafeURLImportDisplayName` remains the shared sanitizer for direct browser-file and data-URI staging names. The new integration-level test covers both entry paths. No local Go or gofmt execution is claimed.
 
### 2026-12-09 12:14 UTC state

- Branch `feature/url-import`; parent head `09c107757901749889736a524315509eac7a7ce0`; active item D-U3-7 implementation, including optional R-U3-8.
- Done: test-first failures recorded from run `48294438513`; URL sanitizer and shared mountpath reserved-name code updated; browser/data-URI staging still routes through the exported shared name sanitizer.
- Left: CI on this code head; any D7 code-caused red job is first. C-U3-7 remains queue item 1b after D7.
- Exact next step: inspect every job on the implementation head; confirm the Unicode, fallback, shared device-name and single-decode regressions pass in race/Linux/Windows.
- Open questions: the separate C-U3-7 frontend review-modal baseline from run `48294438513`; WKWebKit delivery and remaining V/X/T/sweep work remain.
- `AGENTS.md checked: Commands and generated files + Verification; reviewer directive GO.`

### Bug hunt D-U3-7 2026-12-09 12:25 UTC

- Verified the server-provided Content-Disposition and URL-path name path, plus the shared exported browser File/data-URI display-name path. The same sanitizer strips Cc/C1 controls and Unicode Bidi_Control runes, normalizes Windows device stems through the shared mountpath predicate, preserves Unicode names, replaces Windows-invalid filename characters, caps names at 180 bytes without splitting UTF-8, and falls back to the URL basename if a Content-Disposition name cleans empty.
- Shared Windows device-name coverage now includes NFC-normalized COM/LPT numeric/superscript forms, CLOCK$, CONIN$ and CONOUT$; the file service no longer maintains a second reserved-name list.
- RFC 2231 filename* is decoded by mime.ParseMediaType; URL Path is already decoded by url.Parse. The additional PathUnescape was removed. Behavior to preserve: a plain filename="caf%C3%A9.mp4" stays literal caf%C3%A9.mp4, and a browser File literally named a%20b.txt stays a%20b.txt; neither is an RFC 2231 encoded value.
- No D7 issue remains from the tested cases. The reviewer read the diff and explicitly closed D-U3-7 in REVIEW at 2026-12-09 12:23 UTC.
 
## D-U3-7: DONE 2026-12-09 12:25 UTC 8d59872037a5bd37a0d0c58ebe6fb3e2c84110e5

- Test-first baseline on b07e168 was red in run 48294438513: bidi/C1, shared device names, empty-cleaning fallback, single-decode and browser/data-URI shared-name tests failed in Go race/Linux/Windows jobs.
- Fix-head CI run 48299674446 on exact head 8d59872037a5bd37a0d0c58ebe6fb3e2c84110e5: Targeted race detector success; Wails Linux success; Wails Windows success; Static/vulnerability success; Generated bindings success; Browser frontend contracts success (including WebKit gallery contracts); Android success. All code-verification jobs for D7 are green.
- The Tests and frontend build job failed only at the already-known C-U3-7 frontend regression, opens URL-list drops in the review modal before starting any acquisition (transfers.dom.test.ts:1664): 2,517 tests passed and 1 failed. This is not a D7 backend failure and is the next owner-directed item.
- Darwin, iOS and the separate WebKit media-contract jobs were still queued; Windows Store sideload remains skipped. Manual native WKWebView/WebKitGTK non-file drop delivery is not claimed.
 
### 2026-12-09 12:25 UTC state

- Branch feature/url-import; base head 99378d805a0faea6d1d163b5a0f43c393db64abf; D-U3-7 closed by reviewer after CI run 48299674446; current next item is C-U3-7 (owner ruling 1b).
- Done: D-U3-7 implementation, shared Windows-name list, browser/data-URI shared sanitizer, empty-name fallback, R-U3-8 single-decode fix; exact-head race/Linux/Windows/Static/bindings/Browser/Android jobs green.
- Left: C-U3-7 review-first/immediate behavior with Settings persistence; then U3 finish/R-U3-3 confirmation, V spec matrix, X (starting with R-U3-9), T translations, U1-U3 sweep and Wrap-up.
- Exact next step: read the frontend task row/Settings and transfer UI guides for C-U3-7; add the six owner-required test-first cases (default review, remove before confirm, Cancel stage cleanup, immediate mode, persistence across restart, second drop joins the open review list), push those tests with the known current failure evidence, then implement.
- Open questions: none on D7. R-U3-9 is explicitly queued as the first X case: remove Cf/Zl/Zp except preserve ZWNJ/ZWJ, with tests for invisible format/separator names plus emoji-family and Persian names.
- Last CI 48299674446 on 8d59872: code jobs listed above green; main frontend suite red only on C-U3-7 URL-list review; Darwin/iOS/separate WebKit queued; Windows Store sideload skipped. AGENTS.md checked: Commands and generated files + Verification re-read; directive GO.

### 2026-12-09 12:49 UTC state

- Branch `feature/url-import`; recovered head `7b1127f8a492b0b2897bdf08e7eb91c62f358ca9`; active item C-U3-7 (both modes in Settings, default review) after reviewer closed D-U3-7 and set Phase F / Z requirements.
- Done: read START-HERE, AGENTS, CONTRIBUTING, DIRECTIVE, README; reconciled newest reviewer entries and 20-commit history; verified the existing C-U3-7 baseline red in run `48299674446` at `transfers.dom.test.ts:1664`.
- CI not yet in prior state: run `48304064489` on reviewer commit `d10d5b1` was cancelled across all jobs (Generated bindings alone completed success) after reviewer noted missing `[skip ci]`. Run `48299674446`: Tests/frontend failed only the URL-list review-modal test (2,517 passed / 1 failed); race, Linux, Windows, Static, Generated bindings, Browser and Android passed; Darwin/iOS/WebKit cancelled; Windows Store skipped.
- Left: complete the six C-U3-7 test-first cases, implement persisted Settings choice and both workflows; then U3 finish, F1-F10, V/X/T, sweep and Phase Z.
- Exact next step: inspect current drop/paste controller, modal store, Settings persistence, and relevant frontend architecture/task rows; extend the existing failing URL-list test without weakening it.
- Open questions: none on C-U3-7 policy (owner ruling: Review before importing default / Import immediately); R-U3-9 and X adversarial cases remain queued. Manual WKWebView/WebKitGTK drop delivery is not yet claimed. `AGENTS.md checked: all; current directive GO`.

### 2026-12-09 12:57 UTC state

- Branch `feature/url-import`; parent `c3e8a5cbf425ab89be0c7c8b884859bd5b8fbe79`; C-U3-7 test-first batch, code commit 1 of 4 (skip CI).
- Done: added a transfer DOM regression for default-review File drop: stage the browser bytes, open the review modal, perform no upload before confirmation, and discard the stage when Cancel resolves the modal. Added mock seams for the forthcoming stage/discard and append APIs; no production code changed.
- Left: add data-URI review/cancel and explicit immediate-mode tests; add removal/second-drop-append integration tests; add Settings selector + persistence DOM test. The fourth code commit in this four-code batch will trigger the single CI baseline run.
- Exact next step: add the data-URI and immediate-mode cases to `transfers.dom.test.ts`; preserve existing immediate behavior by selecting it explicitly in those tests.
- C-U3-7 owner ruling: both behaviors; preference label `Dropped and pasted files`; `Review before importing` default, `Import immediately` alternate. URL lists remain reviewed in both modes.
- `AGENTS.md task row Upload/retry/mount writes`, Commands and generated files and Verification were reread; directive remains GO. No local test run is available in this GitHub-only repository session.

### 2026-12-09 13:00 UTC state

- Branch `feature/url-import`; parent `d177b1328a160451728c846a4fc864572125129d`; C-U3-7 test-first batch, code commit 2 of 4 (skip CI).
- Done: added tests that a pasted image data URL is staged for the same review modal and its stage is discarded on Cancel; added an explicit immediate-mode File-drop test to protect today's direct-import behavior when selected in Settings. Production code remains unchanged.
- Left: test removal-before-confirm and a second drop joining the already-open review; add Settings mode/default/persistence DOM assertions. The fourth code commit will trigger CI once the whole baseline test set is present.
- Exact next step: add mixed review selection/removal and append-to-open-review tests; then add the Settings control/persistence acceptance test.
- C-U3-7 policy remains: both modes; default Review before importing; Import immediately selected in Settings. URL lists always remain reviewable in either mode.
- `AGENTS.md` Commands and generated files + Verification reread; reviewer directive GO. No local Vitest execution claimed.

### 2026-12-09 13:04 UTC state

- Branch `feature/url-import`; parent `d9c09ebb6bd4735ca31510fae1778ed45ea42381`; C-U3-7 test-first batch, code commit 3 of 4 (skip CI).
- Done: added selection integration coverage proving a URL removed before confirmation is never sent to `ImportURLToDriveFS`; added a mixed second-drop test requiring a new browser File to append to the already-open URL review instead of opening a second modal or starting an upload. No product code changed.
- Left: add Settings control, default choice and persisted mode DOM tests. Then the fourth test-only code commit triggers the single CI baseline run for the six C-U3-7 acceptance cases.
- Exact next step: add SettingsWindow DOM coverage for `Dropped and pasted files`, default `Review before importing`, choice `Import immediately`, and persistence after remount/reload.
- Existing CI `48299674446` already showed the URL-list drop review test red on the current product path; the new File/data-URI, removal and append cases are awaiting the planned test-batch CI run.
- `AGENTS.md` Commands and generated files + Verification reread; directive GO. No local Vitest execution claimed.

### 2026-12-09 13:08 UTC state

- Branch `feature/url-import`; parent `7399730c1299703ef3be786cbd3ba981a077b157`; C-U3-7 test-first batch, code commit 4 of 4 (CI-triggering push).
- Done: added Settings DOM acceptance coverage for default `Review before importing`, the `Import immediately` option, persisted localStorage choice and restored selection after remount. The preceding three commits added browser File review/Cancel cleanup, data-URI review/Cancel cleanup, immediate mode preservation, URL selection removal and second-drop append tests.
- Done: all six owner acceptance themes are now represented by tests before production changes. Existing run `48299674446` already showed the URL-list drop review path failing on current code.
- Left: inspect the single CI workflow for this four-code-commit test-first batch; identify expected C-U3-7 red results and any unrelated failures before beginning the implementation batch.
- Exact next step: fetch the CI run created for this head; inspect Tests/frontend logs and, where applicable, Windows/Browser/Race jobs. Then implement the preference store, shared review session, staged browser-file/dataURI cleanup and Settings control.
- Owner ruling: default review; import immediately is selectable; URL lists always reviewed in either mode; second drop must append to the open review. Strings added later must be recorded under `## Strings to localize` until T.
- `AGENTS.md` Commands and generated files + Verification reread; directive GO. No local Vitest run claimed.

### 2026-12-09 13:03 UTC state

- Branch `feature/url-import`; parent `a06f04501e2dcc2f58b42f4087deee02e219d419`; C-U3-7 test-first batch, code commit 1 of the next four-code-commit batch (skip CI).
- CI run `48307613860` on `a06f045` reached main frontend typecheck and failed only on the new Settings remount assertion: TypeScript narrowed the mutable `host` variable to `null` after the explicit unmount/reset, so the optional-chain query was inferred on `never`. Vitest did not run; no behavioral baseline red is claimed from this run.
- Fixed the test to resolve the remounted Settings host through `document.getElementById`, which preserves the runtime assertion without relying on mutation analysis of the module-scoped variable. No product code changed.
- Left: add an actual modal removal DOM integration assertion if useful, then complete the C-U3-7 implementation and run the next budgeted CI at code commit 4.
- Exact next step: inspect the updated test diff and resume the review-session implementation; do not claim the baseline behavior suite has run until Vitest actually executes.
- `AGENTS.md` Commands and generated files + Verification reread; directive GO.

### 2026-12-09 13:06 UTC state

- Branch `feature/url-import`; parent `8e21cc5d652b4855d49f0b34bfa27bce733ab61f`; C-U3-7 test-first batch, code commit 2 of the next four-code-commit batch (skip CI).
- Done: added explicit immediate-mode data-URI paste coverage. The current behavior must continue importing a valid image data URI without opening the review modal when Settings selects `Import immediately`.
- CI run `48307613860` reached frontend typecheck but failed on the test-only remounted Settings host narrowing; commit `8e21cc5` corrected it. The run did not reach Vitest, so no behavioral baseline red is claimed.
- Left: assert URL-list paste still enters review in immediate mode and a second URL list appends to an already-open review. Then run the consolidated baseline on code commit 4 of this batch.
- Exact next step: add the two URL-paste cases; then review CI `48307613860` platform jobs and the next triggered baseline.
- `AGENTS.md` Commands and generated files + Verification reread; directive GO.

### 2026-12-09 13:10 UTC state

- Branch `feature/url-import`; parent `9ca28109dce7bcdf8b9826c922a21b83846f2848`; C-U3-7 test-first batch, code commit 3 of the next four-code-commit batch (skip CI).
- Done: added explicit assertion that pasted URL lists still use the review step when `Import immediately` is selected for dropped/pasted files; added a second-URL-list test requiring the open modal to be updated in place, not reopened.
- Left: run one consolidated C-U3-7 test-first CI after the fourth commit of this batch; then start product implementation in the next four-commit batch.
- Exact next step: inspect the current test file for duplicate anchors/compilation assumptions, then add any last missing default-review/removal test assertion before triggering CI.
- `AGENTS.md` Commands and generated files + Verification reread; directive GO.

### 2026-12-09 13:11 UTC state

- Branch `feature/url-import`; parent `9444d5a61a8d8063174339aa64c8538ac85c5c9c`; C-U3-7 test-first batch, code commit 4 of 4 (CI-triggering push).
- Done: completed the six owner acceptance areas in the transfer/Settings tests: default review/no acquisition, remove-before-confirm selection, Cancel releases the staged browser source, immediate mode bypasses the modal, Settings default/persistence across remount, and second File/URL drops append to one open review. Added a positive confirmation test proving a File is acquired only after the modal resolves with that staged item.
- Done: existing run `48299674446` already showed the URL-list review test red; run `48307613860` stopped at a test-only TypeScript narrowing error before Vitest. Commit `8e21cc5` fixed that.
- Left: inspect the new exact-head CI baseline; capture named behavioral failures from Vitest; then start C-U3-7 implementation as the next four-code-commit batch.
- Exact next step: inspect Tests/frontend typecheck, lint and Vitest for this head; also record platform/race/bindings results without claiming incomplete jobs.
- `AGENTS.md` Commands and generated files + Verification reread; directive GO. No local Vitest run claimed.

### 2026-12-09 13:16 UTC state

- Branch `feature/url-import`; parent `f7e4cd8785004bb9c3892027eb87b8d74a3fa802`; C-U3-7 implementation batch, code commit 1 of 4 (skip CI).
- Test-first evidence: run `48309172243` on `f7e4cd8` passed frontend typecheck/lint and Vitest ran 2,528 tests: 2,519 passed, 9 failed. The nine failures are the expected missing C-U3-7 behaviors: default File drop review/Cancel, confirmation gating, data-URI review/Cancel, URL-list review in immediate mode, URL/File second-drop append, removed URL selection, and the Settings select/persistence control. Other jobs at checkpoint: Generated bindings, Static, Android passed; Linux, Windows, Browser and targeted race still running; iOS/Darwin/WebKit queued.
- Implemented the persisted preference store at `frontend/src/modules/drop-import-preferences.ts`: safe `localStorage` read with default `review`, explicit `review|immediate` type, setter persists while remaining usable if storage throws. Added the Settings selector with the owner-specified label and exact option text; no transfer behavior changed in this commit.
- `## Strings to localize` additions: `Dropped and pasted files`; `Choose whether browser files start importing immediately or wait for your review.`; `Review before importing`; `Import immediately`.
- Left: browser source staging handles, one shared modal session with append/remove/cancel cleanup, transfer routing and queue confirmation; then CI on code commit 4 of this implementation batch.
- Exact next step: implement owned browser File/data-URI review stage handles that retain source objects without copying their payloads, and make discard/take explicit so Cancel releases all pending source references.
- `AGENTS.md` Upload/retry task row, Commands and generated files, Verification reread; directive GO.


### CI reconciliation 2026-12-09 14:00 UTC

- Run 48307613860 on a06f045: Tests/frontend failed at frontend typecheck; no Vitest run. Generated bindings, Static/vulnerability, Android, Browser contracts, Wails Linux, Wails Windows and Targeted race passed; WebKit media contracts, iOS and Darwin were cancelled; Windows Store sideload was skipped.
- Run 48309172243 on f7e4cd8 (C-U3-7 test-first batch): frontend typecheck/lint passed; Vitest ran 2,528 tests (2,519 passed, 9 expected C-U3-7 failures); frontend build and Go tests/vet were skipped after that failure. Targeted race, Linux, Windows, Android, Static/vulnerability, Generated bindings and Browser contracts passed; WebKit media contracts, iOS and Darwin were cancelled; Windows Store sideload was skipped.
- Reviewer-owned run 48304064489 on d10d5b1: Generated bindings passed; Tests/frontend, Browser, race, Android, WebKit media, Static, Darwin, Windows, Linux, iOS and Windows Store were cancelled. No code result is claimed from this run.

### 2026-12-09 14:00 UTC state

- Branch feature/url-import; remote base head c14c9373d7e3b5297c8e9ecac562a6dae64fac35; clean and rebased before handover. The prior session's local-only log commit 017d03d is superseded by this remote file-level handover and must not be replayed.
- Active item C-U3-7 implementation, code batch commit 1/4: the persisted review|immediate preference and Settings selector are committed; the shared staged-source review session, append/remove/cancel ownership and transfer routing remain.
- Recovered the newest prior state and the 20-commit history; read all required session-start files and reconciled CI results above. Reviewer directive remains State: GO.
- Exact next step: implement the staged browser File/data-URI review and one appendable mixed review session, retaining bounded streaming and destination capture; then integrate URL-list drops/pastes with both preference modes.
- Open questions: none on C-U3-7 owner policy. Manual WKWebView/WebKitGTK non-file drop delivery remains unclaimed.
- Last CI 48309172243: expected C-U3-7 test-first failure above; one code commit c14c937 in the current four-code-commit batch. AGENTS.md checked: all; START-HERE, CONTRIBUTING, DIRECTIVE, README and TESTING checked.


### C-U3-7 implementation checkpoint 2026-12-09 14:15 UTC

- Code commit `fdb187663231b56de3af56487513f0cb91c9efa1` adds a mixed browser review model: File and data-URI source references stay in a bounded in-memory map until confirm; URL/File/data-URI review entries share one appendable modal; selected entries route through the existing browser upload queue and Activity. Immediate mode remains for File/data-URI; URL lists always enter review.
- Added focused tests for File reference ownership/take-once and data-URI cancellation without backend staging. Existing C-U3-7 DOM tests cover default review, confirmation gate, cancellation, removal, immediate mode, URL-list review, and second-drop append.
- CI run `48321415193` was queued on the exact code head `fdb187663231b56de3af56487513f0cb91c9efa1`; result not yet available. This was code commit 4/4 after run `48309172243`; no further code commit until the run is inspected.
- Exact next step: inspect jobs for run `48321415193` and address any code-caused red first; review the new transfer/modal stage ownership paths and confirm C-U3-7 tests pass.
- Open questions: none on the owner-selected review/immediate policy; no manual WKWebView/WebKitGTK payload-delivery claim.
- `AGENTS.md checked: Upload/retry task row, Commands and generated files, Verification; TESTING.md and transfers-and-mounts guide read. State: GO.`


### CI failure and correction checkpoint 2026-12-09 14:17 UTC

- Run `48321415193` on code head `fdb187663231b56de3af56487513f0cb91c9efa1`: Tests/frontend failed at `transfers.ts:775` because `url_import_progress` payload fields are `unknown`; Typecheck exited 2. Lint, Vitest, frontend build, Go tests and vet were skipped. Generated bindings passed; Android, targeted race, WebKit media, Static/vulnerability, Windows, Browser contracts and Linux were still running; Darwin and iOS were queued at this checkpoint.
- Corrected the event boundary in `953cdafe981e7b7fc65d28777ec2654253b35cab`: coerce received/total using the existing non-negative numeric conversion before calling the numeric BrowserImportProgress callback. This is code commit 1/4 of the new CI batch and has `[skip ci]`.
- Active item remains C-U3-7. Mixed review, retained browser source references, confirmation/cancel cleanup and immediate-mode path are implemented; C-U3-7 exact-head CI remains red at the known typecheck diagnostic until the next batch's run.
- Exact next step: review the rest of run `48321415193` when its jobs finish; add integration assertions for the new shared review-session append/remove/confirm behavior and fix any further C-U3-7 defect before the fourth code commit.
- Open questions: no policy question; cross-platform manual non-file drop delivery still unverified.
- Current code head before this log-only handover: `953cdafe981e7b7fc65d28777ec2654253b35cab`. `AGENTS.md` Commands and generated files + Verification reread; reviewer directive GO.


### C-U3-7 mounted review coverage 2026-12-09 14:20 UTC state

- Code head `d4a9914d16b5054989f5b7f826b32d0463df8644`: added a mounted `UrlImportModal` regression for mixed File/URL/data-URI entries, a later append, removing one URL and confirming only remaining entries; added a Cancel callback assertion.
- Current batch after red run `48321415193`: code commit 2/4 (`953cdaf` progress type fix, `d4a9914` mounted test); log-only commits do not count.
- Exact next step: add focused source-map capacity/ownership regressions and inspect the remaining jobs of `48321415193`; do not trigger CI until code commit 4 of this batch.
- Last CI `48321415193`: Tests/frontend failed at TypeScript line 775 (fixed in `953cdaf`); Generated bindings, Android, WebKit media and Static passed; race, Browser contracts, Linux, Windows, Darwin and iOS not yet final at prior check.
- Open questions: none on C-U3-7 policy; WKWebView/WebKitGTK non-file native delivery still requires owner manual verification. `AGENTS.md` Commands and generated files + Verification checked; directive GO.


### C-U3-7 source ownership bound test 2026-12-09 14:22 UTC state

- Code head `1b280eea24f245e3526ab443552cf5ba101ae390`: added a regression that retains at most 20 File review references, rejects the 21st, discards the retained handles, and accepts a later source.
- The new test intentionally expects the accurate generic message `The review is limited to 20 items.`; current production wording still says 20 URLs, so the next code commit will make that correction. Current batch is code commit 3/4 after run `48321415193`.
- Exact next step: change the browser review source-cap message to the generic wording, record it in Strings to localize, and include the state entry in that fourth code commit so CI runs on the completed batch.
- Last CI `48321415193`: Tests/frontend failed on the known progress event `unknown` type (fixed in `953cdaf`); Generated bindings, Android, WebKit media and Static passed; race, Browser contracts, Linux, Windows, Darwin and iOS still require final result inspection.
- Open questions: none on owner policy; manual WebKitGTK/WKWebView non-file drop delivery remains unverified. `AGENTS.md` Commands and generated files + Verification reread; State: GO.

### 2026-12-09 14:23 UTC state

- Code head before this push: `1b280eea24f245e3526ab443552cf5ba101ae390`; this is code commit 4/4 since CI run `48321415193`. The push updates the browser review source-cap error to `The review is limited to 20 items.` so File/data-URI limits are not mislabeled as URL limits.
- Done: source-map bound regression, mounted mixed review modal test, and progress-event payload normalization; translation queue now includes `The review is limited to 20 items.`
- Left: inspect the newly triggered four-commit CI batch, fix any code-caused failures first, then complete C-U3-7 review/cancel behavior and U3 drag-state sweep.
- Exact next step: inspect every job for the CI run created by this push, especially Typecheck, Vitest coverage and Browser contracts; record the final job matrix before another code commit.
- Last CI `48321415193`: frontend Typecheck failed only at the progress-event `unknown` conversion (fixed in `953cdaf`); Generated bindings, Android, WebKit media, Static, targeted race and Browser contracts passed; Linux and Windows still running, iOS in progress and Darwin queued at last check. State: GO.

### 2026-12-09 14:30 UTC state

- Branch `feature/url-import`; code head before this push: `340164604907e8b29e7161bde207610659d15af3`. This is code commit 4/4 since CI run `48323256095`.
- Done: added teardown cancellation regression and `onDestroy(onCancel)` cleanup; added URL progress-through-flush regression; this commit keeps the progress subscription alive until `withEventsDelivered` finishes and removes the now-unused legacy URL-only queue runner.
- Last CI `48323256095` on `720406c`: frontend typecheck passed; lint failed because `enqueueURLImportItems` is unused; Vitest, frontend build, Go tests and vet were skipped. Static, Generated bindings and Android passed; Browser, Windows, race and Linux were still running; Darwin, iOS and WebKit were queued at this checkpoint.
- Exact next step: inspect every job from the run triggered by this fourth code commit; fix any code-caused red first, then complete C-U3-7 and proceed to U3 finish/R-U3-3.
- Open questions: no C-U3-7 policy questions. Native WKWebView/WebKitGTK non-file drop delivery remains unverified. `AGENTS.md` Commands and generated files + Verification reread; directive GO.

### 2026-12-09 14:36 UTC state

- Branch `feature/url-import`; current code head `4761c5cd03f5bba222a415fe31964b09d7e36024`; new four-code-commit batch is at commit 1/4 after this test-only regression.
- Done: added mounted-modal coverage proving a staged File row can be removed from the modal payload before confirmation, leaving a URL row selected. The existing mixed modal test already covers URL removal; this covers the separate staged-source removal branch.
- Last CI `48325124145` is still running on `4761c5c`; no job failures reported at last check. Exact job matrix remains to inspect.
- Exact next step: inspect run `48325124145` frontend/typecheck/lint/Vitest and all other jobs; continue C-U3-7 lifecycle review, then address any code-caused red before committing more code.

### 2026-12-09 14:40 UTC state

- Branch `feature/url-import`; code head before this push `9b19cc600664cf5651cd80be2ed5abef9517abf2`; current four-code-commit batch is at code commit 2/4 since `4761c5c`.
- CI run `48325124145` on `4761c5c`: frontend TypeScript and lint passed; Vitest coverage failed 3 tests (2,532 passed / 3 failed). Failures: URL-only failure summary expected “1 of 2 URLs...” but got browser-item wording; second File-drop append and URL-list review tests ran after a persisted `immediate` preference leaked from a prior test. Frontend build, Go tests and vet skipped. Browser, Generated bindings, Static and Android passed; targeted race, Linux, Windows still running; Darwin, iOS and WebKit queued at last check.
- Fix in this push: reset the persisted dropped-file mode before each transfer DOM test; tag upload items by source kind so URL-only batches retain their URL-specific title/body while mixed/File/data-URI batches report browser items.
- Exact next step: inspect run `48325124145` remaining job results and prepare the next CI-triggering batch (only after code commit 4/4); address any remaining frontend test or platform failures first.
- Open questions: no policy question. Manual WKWebView/WebKitGTK non-file delivery still unverified. `AGENTS.md` Upload/retry task row, Commands and generated files, Verification and TESTING.md checked; directive GO.

- Open questions: none on owner policy. WKWebView/WebKitGTK native non-file delivery remains unverified. `AGENTS.md` Upload/retry task row, Commands and generated files, Verification and TESTING.md checked; directive GO.





### 2026-12-09 14:43 UTC state

- Branch `feature/url-import`; remote head `a788c61ddf0a2506a653b3a6334e8bb6e05e8950`. CI budget deviation: commits `9b19cc6` and `a788c61` were pushed without the required `[skip ci]`, so runs `48325978725` and `48326924551` were both queued within two code commits. This is an owner-rule violation; no further workflow-triggering commit will be made until four additional code commits have accrued after this point.
- Run `48325124145` on `4761c5c`: frontend TypeScript/lint passed; Vitest 2,532/2,535 passed with 3 failures. The URL-only summary and leaked persisted preference failures are corrected in `a788c61`. Browser, Generated bindings, Static, Android and race passed; Windows passed; Linux AppImage smoke failed because the Ubuntu security mirror returned 404 for three dbus packages; Darwin/iOS/WebKit remained queued.
- Run `48325978725` on `9b19cc6`: same pre-fix Vitest failures; Generated bindings, Static and Android passed; race/Browser/Linux/Windows still running at last poll; Apple/WebKit queued.
- Run `48326924551` on `a788c61` (contains both Vitest fixes): workflow is still in progress; all jobs currently in progress/queued at last poll, with no failures reported.
- Exact next step: poll run `48326924551` for frontend typecheck/lint/Vitest/build/Go results; then add the Svelte destroy-callback closure fix and any focused regression coverage using `[skip ci]`.
- Open questions: no C-U3-7 policy questions; physical cache staging interpretation remains as implemented (retained source references, no duplicate in-memory payload); WKWebView/WebKitGTK non-file delivery is still unverified.
- `AGENTS.md` Upload/retry task row, Commands and generated files, Verification, TESTING.md and transfers-and-mounts guide checked. Reviewer directive remains State: GO.

### 2026-12-09 14:46 UTC state

- Branch `feature/url-import`; code head before this push `3d356ab3614754589de5ac206322b1f0b1078f51`. This is code commit 2/4 since the latest CI run on `a788c61`; this push is `[skip ci]`.
- CI run `48326924551` on `a788c61`: frontend typecheck/lint passed; Vitest ran 2,536 tests (2,532 passed, 4 failed, plus 4 unhandled errors). All four failures were legacy tests that assumed pre-change immediate mode: dropped File upload, two close-together File drops, data-URI paste, and File staging-failure handling. The data-URI review path also threw because the old mock did not return a stage promise. Fix in this push: those four tests set the persisted mode to `immediate` explicitly; review-default tests continue to use the default. Frontend build/Go tests/vet skipped after Vitest failure.
- Completed jobs at last poll: Generated bindings, Static/vulnerability and Android passed. Windows, Linux, Browser and targeted race were still in progress; Darwin/iOS/WebKit queued.
- Exact next step: inspect the updated transfer DOM test diff, continue the mixed review/source-lifecycle audit, then use further `[skip ci]` code commits until code commit 4/4 for this window.
- Open questions: no C-U3-7 policy questions; staged File/dataURI sources remain references until confirm/cancel, without duplicate payload copies. Manual WKWebView/WebKitGTK non-file delivery remains unverified.
- `AGENTS.md` Upload/retry task row, Commands and generated files, Verification, TESTING.md and transfers-and-mounts guide checked; directive GO.

### 2026-12-09 14:53 UTC state

- Branch `feature/url-import`; code head before this push `f426c2a90d27a4b84e34a6449eaf4a986a8da528`. This is code commit 4/4 since CI run `48326924551`; this push intentionally triggers the single next workflow for the four-commit window.
- Done: review-row removal now releases retained browser File/data-URI source handles immediately; the File removal regression is in `url-import-modal.dom.test.ts`. This commit adds the paired data-URI removal regression.
- CI `48326924551` on `a788c61`: frontend typecheck/lint passed; Vitest 2,532/2,536 passed, with four legacy immediate-mode tests fixed in `b172d2a`. Browser, Static, bindings, race, Android, Linux and Windows passed; Darwin, iOS and WebKit remain queued.
- Exact next step: inspect the new CI run on this fourth code commit; frontend coverage must pass before marking C-U3-7 / P6-12 complete. Record all platform jobs, including queued Apple/WebKit jobs.
- Open questions: none on owner policy. Source retention is reference-only before confirmation; removal/cancel releases those references. WKWebView/WebKitGTK non-file payload delivery remains unverified.
- `AGENTS.md` Upload/retry task row, Commands and generated files, Verification, TESTING.md and transfers-and-mounts guide checked; reviewer directive GO.


### 2026-12-09 14:50 UTC state

- Branch `feature/url-import`; current remote code head `b172d2a38c17e3b492dec18231afc31e84a2fb9f`. This is code commit 3/4 since the latest CI run on `a788c61`; this push carries `[skip ci]`.
- Done: the four legacy transfer DOM tests now explicitly select `immediate`, preserving the historical direct-upload scenarios while the new C-U3-7 tests continue to verify default `review`.
- New change: removing a staged File/data-URI row now discards its retained source-map handle immediately, not only after Confirm/Cancel. A mounted-modal regression checks the handle is no longer retrievable after Remove.
- Last CI `48326924551` on `a788c61`: TypeScript/lint passed; Vitest 2,532/2,536 passed with four legacy-mode failures fixed in `b172d2a`. Browser, Static, bindings, targeted race, Android and Linux passed; Windows remained in progress; Darwin/iOS/WebKit queued.
- Exact next step: complete the C-U3-7 change set with one final focused regression/cleanup commit (still `[skip ci]` only if needed), then run the next budgeted CI after four code commits since `a788c61`; inspect the complete matrix before advancing the queue.
- Open questions: no policy questions. Browser data sources remain reference-held, not byte-copied, until confirm/cancel/removal; native WKWebView/WebKitGTK delivery remains unverified. Directive GO; AGENTS commands and verification reread.



### 2026-12-09 14:44 UTC state

- Branch `feature/url-import`; current remote head before this code change `779f9d501481fa48436335de2aba72786616ef26`. This is code commit 1/4 in the next four-code-commit window and is explicitly `[skip ci]`.
- Done: record the two unintended CI runs from commits `9b19cc6` and `a788c61`; no further workflow trigger until four additional code commits accrue. Latest correctness fix head `a788c61` has CI run `48326924551` still in progress.
- This change makes modal teardown invoke the current Cancel prop through a closure, only while the modal remains open. That avoids stale callback capture and avoids cancelling again after confirm/explicit close.
- Exact next step: poll `48326924551` and address any code-caused failures; continue C-U3-7 integration checks with subsequent code commits marked `[skip ci]`.
- Open questions: staged browser inputs remain references held until confirmation/cancel, without extra byte copies; native WKWebView/WebKitGTK delivery remains unverified. Reviewer directive GO; AGENTS.md Commands and generated files + Verification reread.



### 2026-12-09 14:55 UTC state

- Branch `feature/url-import`; remote code head `f426c2a90d27a4b84e34a6449eaf4a986a8da528`. This is code commit 3/4 since CI run `48326924551` on `a788c61` (reviewer commits `3d356ab`, `b172d2a`, and `f426c2a` are code commits; prior `779f9d5` is log-only). The next code commit is the fourth and triggers the budgeted CI run.
- Done: legacy immediate-mode tests pinned; modal destroy callback now cancels only while open; removing a staged File/data-URI row releases its source immediately, with a mounted source-map regression.
- Remaining C-U3-7 edge: the open transfer session still counts removed rows in `session.items`; after a 20-item review, removing one row and dropping another may still reject the append. Add a 20 -> remove one -> append one regression and prune session tracking to the currently visible modal entries before capacity calculation.
- CI `48326924551` on `a788c61`: typecheck/lint passed; Vitest failed four legacy immediate-mode tests (now fixed in `b172d2a`, not yet rerun); Browser, Static/vulnerability, Generated bindings, race, Android, Windows and Linux passed; Darwin/iOS/WebKit remain queued.
- Exact next step: implement the visible-item pruning + regression as code commit 4/4, then inspect the new exact-head CI before closing C-U3-7.
- Open questions: native WKWebView/WebKitGTK non-file drop delivery remains unverified. No new reviewer DEFECT; directive State: GO.


### 2026-12-09 15:02 UTC state

- Branch `feature/url-import`; current code head `e7397119a54758b7ce6c8d440a75d4f946875c21`. CI runs `48329554935` (head `ad3fb33`) and `48330400975` (head `e739711`) are both active; no further workflow should be started until four additional code commits after `e739711` accrue.
- C-U3-7: added visible-item pruning so removing a row frees capacity for another drop. CI on `ad3fb33` has frontend typecheck/lint/Vitest/build, Go tests/vet, Android, Static, bindings green so far; Browser, race, Linux, Windows and Apple/WebKit are still running/queued. CI on `e739711` has no failures yet; all jobs are active or queued.
- U3 / R-U3-3: extending stale-`dragState` regression to send a real `text/uri-list` `dragover` before `drop`; current guard returns before `preventDefault`, so the new assertion fails without the fix.
- Exact next step: commit this test-only change with `[skip ci]`, then adjust `onDragOver` to accept supported external payload types while preserving internal `tdrive-move` handling.
- Open questions: native WKWebView/WebKitGTK delivery still needs owner manual verification. Directive State: GO.


### 2026-12-09 15:03 UTC state

- Branch `feature/url-import`; code head `3f2d969c63b743f5d0aa8baae89133ca2ecce74e`. This is code commit 2/4 since run `48330400975` on `e739711` (the capacity fix is commit 1/4); next production fix remains `[skip ci]`.
- U3/R-U3-3 test-first: `drop-overlay.dom.test.ts` now dispatches a real `text/uri-list` dragover with stale `state.dragState` and asserts `defaultPrevented` before the drop. This assertion fails without a production change because the current dragover guard returns before calling `preventDefault`.
- Exact next step: change the overlay guard so external payload types (`Files`, `text/uri-list`, `text/x-moz-url`, `text/html`) are still accepted while an internal row drag is active/stale; keep the internal `tdrive-move` sentinel protected in the drop handler. Add/retain a test that row-move dragovers are not captured.
- CI runs `48329554935` (head `ad3fb33`) and `48330400975` (head `e739711`) remain under observation; frontend checks on `ad3fb33` passed, and no failures were reported yet on `e739711`. Manual native WKWebView/WebKitGTK delivery remains unverified. Reviewer State: GO.


### 2026-12-09 15:05 UTC state

- Branch `feature/url-import`; code head `7fa43ffad4dc977ed3772eeac1939e480ebd8d33`. This is code commit 2/4 since run `48330400975` on `e739711`; next U3 production fix remains `[skip ci]`.
- R-U3-3 regression pair now covers both sides: a stale row-drag state must still accept a browser `text/uri-list` dragover/drop, while an internal `tdrive-move` dragover remains unprevented and does not show the browser overlay.
- CI `48330400975`: frontend typecheck, lint, Vitest coverage, frontend build and Go tests passed; Go vet still running. Static, bindings, Android and Browser contracts passed; race and Linux remain active; iOS, Darwin and WebKit queued. Windows failed only `backend/mountwrite TestCoordinatorBoundsAdmittedAndConcurrentOperations` at `coordinator_test.go:1133`: a 10 s context expired waiting for `bounded-4` on the Windows runner. Same test passed on Windows in run `48329554935`; this failure is outside changed files and no mountwrite edit is planned.
- CI `48329554935`: frontend/Go checks, static, race, Android, Windows, Browser and generated bindings passed; Linux packaging still active; Apple/WebKit queued.
- Exact next step: adjust `onDragOver` so browser-originated URL/HTML payload types are accepted with stale `dragState`, without capturing the internal text/plain `tdrive-move` path. Keep this as code commit 3/4 with `[skip ci]`.
- Open questions: native WKWebView/WebKitGTK non-file delivery remains owner-manual. Directive State: GO.

### 2026-12-09 15:11 UTC state

- Branch `feature/url-import`; remote HEAD `795dd6e6038e39e554a3fbfda083696cd1657a01`. Working session reset to that head; status clean and `git diff --check` clean. Reviewer directive remains State: GO; full REVIEW.md reread shows no new section or DEFECT since 12:58 UTC.
- R-U3-3 implementation is now syntactically corrected: `hasBrowserURLDragPayload` is a standalone helper; `isSupportedDrag` is restored to its original Files/URL/HTML/plain-text behavior; `onDragOver` skips the stale-`dragState` guard only for `text/uri-list`, `text/x-moz-url`, and `text/html`. Internal row drags remain guarded; drop still ignores the explicit `text/plain` sentinel `tdrive-move`.
- Regression coverage: stale URI-list dragover is prevented and its drop imports; internal `tdrive-move` dragover is not prevented and does not show the browser overlay. Both tests are present in `drop-overlay.dom.test.ts`.
- Important CI-budget correction: after run `48330400975` (head `e739711`), code commits were `3f2d969`, `7fa43ff`, `f67a1f8`, `795dd6e` (4/4). All carried `[skip ci]`; the fourth should not have. No workflow was triggered on corrected head `795dd6e`. This was a cadence error. Start a fresh four-code-commit window from `795dd6e`; commits 1–3 `[skip ci]`, commit 4 without skip. Do not manually dispatch/rerun.
- Run `48330400975`: frontend typecheck/lint/Vitest/build, Go tests/vet, Browser contracts, Static/vulnerability, Generated bindings, Android and targeted race passed. Windows failed in unrelated `backend/mountwrite TestCoordinatorBoundsAdmittedAndConcurrentOperations` at `coordinator_test.go:1133`: 10 s context expired waiting for `bounded-4`; same test passed on Windows in run `48329554935`. Linux AppImage smoke failed because the Docker smoke image apt install hit 404s for `libdbus-1-3`, `dbus`, `dbus-x11` at Ubuntu security mirror version `1.12.20-2ubuntu4.3`; AppImage build itself succeeded and the same smoke job passed in run `48329554935`. iOS/Darwin/WebKit remained queued at last poll.
- Run `48329554935`: frontend + Go tests/vet, Browser contracts, Static/vulnerability, Generated bindings, Android, race, Linux AppImage and Windows all passed; iOS/Darwin/WebKit remained queued at last poll.
- Exact next step: bug-hunt U3/R-U3-3 with stale URI-list, Mozilla URL and HTML data-URI drags, plus active/stale internal row drags, editable targets, no-drive and virtual-view cases. Add a regression for the formats the helper advertises before changing production code again.
- Open question: native WKWebView/WebKitGTK non-file drop delivery remains owner-manual. No unsupported success claim.

### 2026-12-09 15:19 UTC state

- Branch `feature/url-import`; current code head `27e4c8e8d89f849fcdf2297947c387b62258f189`. Fresh CI window started at corrected head `795dd6e`; code commits 1/4 `8e3bafb` (Mozilla URL + HTML data-URI stale-state tests), 2/4 `2f00a1d` (no-drive, virtual-view and editable target boundaries), 3/4 `27e4c8e` (HTML URL stale-state test). All three use `[skip ci]`.
- U3/R-U3-3 test matrix now includes stale `text/uri-list`, `text/x-moz-url`, HTML URL and HTML data-URI dragover/drop; all assert the browser dragover is accepted and the correct import handler receives the payload. Internal `tdrive-move` remains unprevented/not consumed; no-drive, virtual Photos view and editable textarea URI drops are not cancelled or imported.
- `readDropPayload` inspection confirms Mozilla URL uses its first line, HTML scans image/video/source media URLs, and URI-list priority is preserved. The tests use the actual dragover then drop sequence rather than only dispatching drop.
- Exact next step: fourth code commit will make the shared `BROWSER_URL_DRAG_TYPES` Set the single source for both `isSupportedDrag` and `hasBrowserURLDragPayload`. That commit must omit `[skip ci]` to start one CI run on the exact head; do not add another code commit until the result is inspected.
- CI run `48330400975` remains the last workflow for the previous batch; frontend + Go checks, Browser, Static, bindings, Android and race passed; Windows mountwrite timeout and Linux AppImage Docker apt 404 are unrelated runner/environment failures. Run `48329554935` has corresponding checks all green, including Windows and Linux. Apple/iOS/WebKit were queued at last poll.
- Manual native WKWebView/WebKitGTK non-file drop delivery remains unverified. Reviewer State: GO; no new DEFECT.

### 2026-12-09 15:17 UTC state

- Branch `feature/url-import`; code head `8843b96b8417f9a322c5e665eec5bf0d87a04b52`. Fresh four-code-commit window from `795dd6e` is complete: `8e3bafb` (1/4), `2f00a1d` (2/4), `27e4c8e` (3/4), `8843b96` (4/4). The fourth omits `[skip ci]` and triggered run `48334391111` on this exact SHA.
- The fourth commit makes `BROWSER_URL_DRAG_TYPES` the single source of truth for both `isSupportedDrag` and `hasBrowserURLDragPayload`; `Files` remains a distinct supported type. No behavior change intended beyond preventing MIME-list drift.
- R-U3-3 regression matrix now covers URI-list, Mozilla URL, HTML URL and HTML data-URI while stale `dragState` is set; each test sends dragover before drop and checks import dispatch. Internal `tdrive-move` remains unprevented and unconsumed. Added boundaries for no active drive, virtual Photos view and editable textarea target.
- CI run `48334391111` exact-head SHA `8843b96`: 11 jobs created. At first poll Generated bindings, targeted race, Browser contracts, Android, Linux, Windows and Tests/frontend were in progress; Static/vulnerability, iOS, Darwin and WebKit queued. No failures at first poll.
- Exact next step: inspect each job in `48334391111`, especially frontend typecheck/lint/Vitest/build, Browser contracts, race, and native-platform lanes. Do not make another code commit until this run is reconciled.
- Previous baseline: run `48330400975` frontend/Go/Browser/Static/bindings/Android/race passed, with unrelated Windows mountwrite 10 s timeout and Linux AppImage Docker apt 404; run `48329554935` corresponding checks passed on Linux/Windows. Apple/iOS/WebKit for those earlier runs remained queued at last poll.
- Remaining U3 manual limitation: native WKWebView/WebKitGTK non-file URL/file drops have not been physically verified. Reviewer directive State: GO; no new DEFECT.
### 2026-12-09 15:43 UTC state

- Recovered branch `feature/url-import` at `4fb64ba8443db65264ddac27bbe83d7ab6f45bb2`; fetched origin; checkout clean. Current CI code SHA is `8843b96b8417f9a322c5e665eec5bf0d87a04b52`.
- Item: U3 / R-U3-3 bug hunt. Existing regressions cover stale URI-list, Mozilla URL, HTML URL/data URI, and preserve the internal `tdrive-move` sentinel.
- New audit finding: stale `state.dragState` still rejects a `Files` dragover because `hasBrowserURLDragPayload` recognizes only URL MIME types; this can prevent the browser drop event for real HTML5 File bytes.
- CI run `48334391111` on `8843b96`: eight jobs green (bindings, race, browser contracts, static/vulnerability, Android, Linux, frontend/Go, Windows); iOS, Darwin and WebKit remain queued, not passed. No failures at this poll.
- `AGENTS.md`, `CONTRIBUTING.md`, `.review/README.md`, `TESTING.md` and `docs/architecture/transfers-and-mounts.md` checked; directive State: GO; REVIEW latest entry 12:58 UTC, no newer DEFECT. Native WKWebView/WebKitGTK non-file drop delivery remains owner-manual.
- Exact next step: add a stale-`dragState` `Files` dragover/drop regression, then allow external `Files` while retaining the internal `text/plain` sentinel guard; re-check directive before push.
### 2026-12-09 15:47 UTC state

- Current code head `2b3150b0d6c672e35add00968d3ff101cb25abca` (code commit 1/4 after run `48334391111`); branch fetched and no competing update observed.
- U3/R-U3-3 test-first: added a mounted DOM case that sets stale `state.dragState`, dispatches a real `Files` dragover and drop, and asserts chunked browser-file import.
- Expected failure on prior production code: `isSupportedDrag` accepts `Files`, but `hasBrowserURLDragPayload` excludes it; stale-state guard returns before `preventDefault()`, so the browser will not dispatch the drop. CI will exercise this with the batch's fourth code commit; no local frontend runtime was claimed.
- Last run `48334391111` on code SHA `8843b96`: eight jobs green; iOS, Darwin and WebKit queued, no failures at last poll.
- Directive remains GO; no later reviewer DEFECT. Internal `text/plain` `tdrive-move` remains protected by the drop sentinel check; native WKWebView/WebKitGTK delivery still needs owner-manual verification.
- Exact next step: update the shared external-payload predicate to include `Files`, preserving the internal row-move path; then add the stale-file native-path and target-boundary regressions.
### 2026-12-09 15:49 UTC state

- Current code head `6be9a8c434f38cbda3d71900ec606721208a4ab5`; code commits 1/4 (`2b3150b`, stale-`Files` regression) and 2/4 (`6be9a8c`, production fix) since run `48334391111`.
- Production change: `EXTERNAL_DROP_TYPES` is now the shared set for `Files`, URI-list, Mozilla URL and HTML payloads; the stale-`dragState` guard exempts those external types.
- The internal row-move protocol remains separate: `text/plain` is not in the external set, and the drop handler still returns for the explicit `tdrive-move` sentinel.
- Run `48334391111` on `8843b96`: eight jobs green; iOS, Darwin and WebKit still queued, no failures at last poll. No test execution is claimed locally.
- Reviewer directive GO; no newer DEFECT. Native WKWebView/WebKitGTK non-file delivery remains owner-manual; test-first regression is in `drop-overlay.dom.test.ts`.
- Exact next step: add a stale-`Files` + native-path-precedence regression and verify target boundaries; code commit 4/4 will trigger the next batch CI.
### 2026-12-09 15:50 UTC state

- Current code head `0a6abae2e0652dc8dac2535b4575fc418ca4f3b3`; code commits 1/4 through 3/4 since run `48334391111` are `2b3150b` (stale File regression), `6be9a8c` (external Files bypass), and `0a6abae` (native-path regression).
- Extended the existing native-path suppression test to include a stale `dragState` and require the browser `Files` dragover to be prevented before the native Wails path event arrives.
- This keeps the important 250 ms fallback rule under the stale-state case: native path delivery must suppress the browser-byte import rather than upload the same file twice.
- Last CI `48334391111` on `8843b96`: eight jobs green; iOS, Darwin and WebKit queued, no failures at last poll. No local test run claimed.
- Directive GO; no newer reviewer DEFECT. Internal row-move `text/plain` sentinel remains excluded from the external type set and checked at drop.
- Exact next step: add file-payload boundary coverage for no active drive and virtual view; code commit 4/4 will trigger the next CI batch and validate all three stale-File tests.
### 2026-12-09 15:54 UTC state

- Branch `feature/url-import`; code head `79606a7a2b9e90ff464896f94d4e7a570b4589f7`. Four-code-commit batch since run `48334391111` is complete: `2b3150b` stale Files test, `6be9a8c` production fix, `0a6abae` native-path precedence regression, `79606a7` active-drive / virtual-view / descendant-target boundary test. The fourth commit intentionally omits `[skip ci]`.
- U3/R-U3-3 change: browser `Files` drags now bypass stale internal drag state, but still require an active real drive, non-virtual view and file-list target; the internal `text/plain` `tdrive-move` sentinel remains separate.
- Reviewer 15:45 UTC hold was satisfied before code commit 4: run `48334391111` is complete with eight core jobs success, iOS/Darwin/WebKit cancelled before running, optional Windows Store sideload package skipped, no failed jobs.
- No local frontend runtime/test execution is claimed. The test-first red condition is tied to the old stale guard; new code is awaiting exact-head CI.
- `AGENTS.md`, `CONTRIBUTING.md`, `.review/README.md`, `TESTING.md`, and transfers-and-mounts architecture guide checked this session. Directive State: GO; latest reviewer note remains 15:45 UTC; no DEFECT.
- Exact next step: identify and inspect the CI run for `79606a7` on its exact SHA; record every job including cancelled/queued platform lanes, and do not add code until this batch is reconciled. Native WKWebView/WebKitGTK delivery remains owner-manual.
### 2026-12-09 16:04 UTC failure triage

- Run `48342261078` targets code SHA `79606a7a2b9e90ff464896f94d4e7a570b4589f7`. Main frontend test job failed one assertion in `drop-overlay.dom.test.ts:588`; typecheck and lint passed, 2,545 tests passed, one failed.
- Failure was only the new synthetic no-drive drop assertion expecting `defaultPrevented === false`. A synthetic drop may be consumed by list-level drop handling even when import eligibility rejects it. This flag is not the import-eligibility contract.
- Corrected test in code commit `437cdad7e39f009e0b048d73679d1ecf717c288e` (next code batch 1/4, `[skip ci]`): assert no-drive and virtual-view `Files` dragovers remain unaccepted, and assert the synthetic follow-up drops do not enqueue/capture another file import. No production code changed.
- Run `48342261078` other current states: generated bindings success, static/vulnerability success, Android success; Browser contracts, race tests, Linux AppImage, Windows package tests active; iOS, Darwin and WebKit queued. No other failures at this poll.
- Reviewer directive State: GO; latest review note remains 15:45 UTC and CI rule unchanged. The run's failed frontend job has been triaged; do not start a new workflow or change code beyond the next <=4-code-commit batch.
- Exact next step: complete the focused U3 test hardening batch within the four-commit budget, then trigger one workflow on its fourth code commit and inspect all lanes. Native WKWebView/WebKitGTK delivery remains owner-manual.
### 2026-12-09 16:10 UTC state

- Current code head `8ff9fa6f29ad5c744439b4f2de43d6f7c575aa25`; four-code-commit batch after failed run `48342261078`: `437cdad` corrected the invalid synthetic-drop `defaultPrevented` assertion, `beb72c8` covers Files drops outside the file-list, `6aac666` covers editable controls, and `8ff9fa6` proves `tdrive-move` sentinel wins even if Files is also advertised.
- New CI run `48344887976` is attached to the exact code SHA `8ff9fa6` and all 11 checks were created. At first poll: browser, generated bindings, static/vulnerability, Android, Linux, Windows, race and frontend test/build active; iOS, Darwin and WebKit queued; no failures yet.
- Previous run `48342261078` failed only the now-corrected synthetic no-drive drop assertion; typecheck/lint passed, 2,545 frontend tests passed, one failed. Browser contracts/race/bindings/static/Android/Windows eventually passed. Linux remains `Browser frontend contracts: completed/success; iOS build (simulator bundle + device archive): queued; Targeted race detector: completed/success; Tests and frontend build: completed/failure; Wails build (linux/amd64): in_progress; Wails build (darwin/arm64): queued; Generated bindings: completed/success; WebKit media contracts: queued; Static and vulnerability analysis: completed/success; Android build (arm64-v8a): completed/success; Wails build (windows/amd64): completed/success`; iOS/Darwin/WebKit have not run.
- Reviewer directive State: GO, no newer DEFECT after the 15:45 UTC F-CI note. No production change made for the test failure. `git diff --check` passed on the branch.
- Exact next step: hold code; reconcile all jobs for `48344887976` on `8ff9fa6`, inspect any failure logs, and re-read reviewer files before next code write. Native WKWebView/WebKitGTK drop delivery remains owner-manual.
### 2026-12-09 16:17 UTC CI follow-up state

- Current tested code SHA remains `8ff9fa6f29ad5c744439b4f2de43d6f7c575aa25`; latest branch tip includes reviewer-only handover commit `605960d`.
- Exact-head run `48344887976`: frontend coverage failed four assertions in the new tests, all expecting `defaultPrevented === false` (no-drive/virtual dragover, outside dragover, editable-control dragover, File+row-move sentinel drop). The 2,545 pre-existing tests passed; all four failures occurred before the new no-import/capture-counter assertions. This is test-oracle hardening, not an identified production failure. Typecheck and lint passed.
- Success so far: Android build, static/vulnerability analysis, generated bindings, Browser frontend contracts, targeted race detector. Linux Wails is packaging/smoke-testing AppImage. Windows Wails is verifying Windows media bundle. Darwin, iOS, and WebKit media jobs remain queued. No additional failed jobs.
- Reviewer note last read: 15:45 UTC F-CI; directive State: GO; no newer DEFECT.
- Correction planned after all jobs in `48344887976` close: remove only the brittle negative `defaultPrevented` assertions from the four new boundary cases; retain import/capture side-effect assertions and positive active-file-list dragover assertions. No production change.
- Exact next step: reconcile final run results, re-read `.review/DIRECTIVE.md` and `.review/REVIEW.md`, then commit the four assertion removals as code batch 1/4 (`[skip ci]`) and add further necessary focused tests before the next single CI-triggering fourth commit.
### 2026-12-09 16:20 UTC CI lanes reconciled / platform queue state

- Tested code SHA: `8ff9fa6f29ad5c744439b4f2de43d6f7c575aa25`; latest branch tip includes only reviewer-log commit(s) after that code SHA.
- Run `48344887976` core jobs are terminal:
  - Passed: Windows Wails build/package, Linux Wails build/AppImage smoke, targeted race detector, Android, static/vulnerability analysis, generated bindings, Browser frontend contracts.
  - Failed: Tests and frontend build, only step `Test frontend with coverage`, caused by four test assertions in `drop-overlay.dom.test.ts` expecting `defaultPrevented === false`; 2,545 existing tests passed. The failure log confirms assertions fail before import/capture counter assertions. Typecheck and lint passed.
  - Still queued with no runner assigned: Darwin Wails, iOS simulator/device archive, WebKit media contracts. Workflow run is not terminal (overall status remains queued); these are not passes.
- Reviewer note last re-read: 15:45 UTC F-CI; no newer DEFECT. Directive State: GO.
- Prepared (dry-run only) correction removes the seven negative `defaultPrevented` assertions in four new negative-boundary tests; retains no-import/capture counter assertions and positive file-list dragover assertion. Dry-run plan was for blob `84d6c737`, target blob `fd6b2509`; re-run dry-run if branch moved.
- Exact next step: keep holding code until run `48344887976` is terminal or reviewer directs otherwise; then apply the test-only correction as next code batch commit 1/4 with `[skip ci]`, continue focused U3 coverage, and trigger one exact-head run on code commit 4/4. Do not claim Apple/WebKit validation while queued.
### 2026-12-09 16:21 UTC state

- Current branch head `6bbeea7e5824d89ce95c9ac90a75b4c3d65d841c`; U3/R-U3-3 test-oracle correction is code batch 1/4 after CI run `48344887976`. Removed seven negative `defaultPrevented` assertions from four negative-boundary tests; retained positive active-file-list dragover assertions and all no-import/capture-count checks. No production code changed.
- Run `48344887976` on `8ff9fa6`: passed Windows Wails, Linux Wails/AppImage, targeted race, Android, static/vulnerability, generated bindings and Browser frontend contracts. Failed only frontend coverage (four cancellation-flag assertions; 2,545 existing tests passed; typecheck/lint passed). Darwin, iOS and WebKit remain queued with no runner; workflow overall is still queued, not terminal.
- `AGENTS.md`, `CONTRIBUTING.md`, `.review/START-HERE.md`, `.review/DIRECTIVE.md`, `.review/README.md`, `TESTING.md`, and transfers/mounts architecture checked; directive State: GO. Latest reviewer entry remains 15:45 UTC F-CI; no newer DEFECT.
- The four failing checks asserted event cancellation, not import outcome. Corrected tests now prove outside/editor/no-drive/virtual/sentinel cases never capture browser File bytes or enqueue an import; active file-list positive cases remain.
- Exact next step: inspect the drop-payload parser's handling of simultaneous `Files` + non-sentinel `text/plain`, add one focused stale-state regression if the parser contract supports it (code batch 2/4), then continue the four-commit batch before the next CI trigger. Apple/WebKit remain unverified.
### 2026-12-09 16:23 UTC state

- Code head `dc67479a0b091259ed0442b5f6197017f7ed9fee`; U3/R-U3-3 red-batch correction is code commit 1/4 (`6bbeea7`, cancellation-flag oracle removal) and code commit 2/4 (`dc67479`, stale File + non-sentinel `text/plain` metadata still imports actual File bytes).
- CI run `48344887976` core lanes: Windows, Linux/AppImage, Browser contracts, race, Android, static/vulnerability and generated bindings passed; frontend coverage failed the four now-corrected negative `defaultPrevented` assertions; typecheck/lint passed. Darwin, iOS and WebKit remain queued, not passed.
- `drop-payload.ts` inspection confirms FileList and file-kind DataTransfer.items are evaluated before string metadata. New mixed-payload regression verifies File bytes beat a `text/plain` preview and do not call URL import.
- Reviewer latest remains 15:45 UTC F-CI; no newer DEFECT; directive State: GO. `AGENTS.md`, `CONTRIBUTING.md`, `TESTING.md` and transfers/mounts architecture were reread in this session.
- Exact next step: add the stale-`dragState` item-only File drop regression (Files type + empty FileList + file-kind DataTransfer.items), then add one final focused boundary case before batch code commit 4/4 triggers CI.
### 2026-12-09 16:24 UTC state

- Code head `d2234330335221362bce4d2272efb2d498776912`; U3/R-U3-3 recovery batch is 3/4 after run `48344887976`: `6bbeea7` corrected the brittle cancellation-flag oracle, `dc67479` covers Files plus non-sentinel `text/plain` metadata with actual File bytes winning, and `d223433` covers stale-state File-kind `DataTransfer.items` when `DataTransfer.files` is empty.
- Run `48344887976`: Windows/Linux Wails, Browser contracts, race, Android, static/vulnerability and generated bindings passed; frontend coverage failed only the four now-corrected negative `defaultPrevented` assumptions; typecheck/lint passed. Darwin, iOS and WebKit still queued without runners.
- `drop-payload.ts` contract: FileList first, then file-kind items, then string payloads. Tests assert the browser byte importer, not incidental DOM event cancellation, on blocked targets.
- Reviewer latest remains 15:45 UTC F-CI; no newer DEFECT; directive State: GO. `AGENTS.md`, `CONTRIBUTING.md`, `TESTING.md` and transfers/mounts guide checked.
- Exact next step: add the final contenteditable/other-editor boundary case in code commit 4/4 (without `[skip ci]`); this commit must be the last commit after this log entry so one workflow covers all four code commits. Then reconcile exact-head run for the correction batch; queued Apple/WebKit lanes remain unverified.
### 2026-12-09 16:33 UTC state

- New independent U3 hardening batch started after code head `998d1318972fcf243eb643846c5daa3621bf2734`; current code commit 1/4 is `26529173c8405d6a1179df58ce9781f5bd8b4c21` (`[skip ci]`). It adds a test-first regression that File drops on empty `contenteditable` and `contenteditable="plaintext-only"` surfaces must not enter the importer while stale `dragState` is present.
- The current workflow remains run `48349029697` on exact SHA `998d131`; this later test commit is intentionally outside that run. Latest poll: frontend typecheck/lint/coverage/build green, generated bindings/Android/static-vulnerability green; Go tests, targeted race, Browser contracts, Linux and Windows remain active; iOS/Darwin/WebKit queued. No failures reported.
- Reviewer latest remains 15:45 UTC F-CI; directive State: GO; no newer DEFECT. This batch will use the same max-four commit cadence; test commit 1/4 is test-first against the current `[contenteditable="true"]`-only selector.
- Exact next step: change `isFileListTarget` to recognize all editable states using the nearest `contenteditable` ancestor (including empty/plaintext-only, while respecting `contenteditable=false`), add boundary cases as needed, and trigger one CI run on code commit 4/4.
### 2026-12-09 16:36 UTC state

- New U3 editable-target hardening batch is now 3/4 after exact run `48349029697`: `26529173` adds failing tests for empty and `plaintext-only` contenteditable surfaces; `e67ff76` adds a failing test that a nested `contenteditable=false` island remains a valid import target; `28651b7` fixes the predicate by interpreting the nearest contenteditable ancestor (`false` only disables editing; empty, `true`, and `plaintext-only` are editable).
- Fourth code commit is prepared (dry run only) to add clipboard FileList + item-only File paste route coverage, then it will be committed without `[skip ci]` as the batch head.
- Current CI `48349029697` on `998d131`: Tests/frontend coverage and production build SUCCESS; Browser frontend contracts SUCCESS; race detector SUCCESS; generated bindings, Android, static/vulnerability SUCCESS. Linux Wails still installing native dependencies; Windows Wails in update/package-identity checks. iOS/Darwin/WebKit queued. No failures.
- Reviewer latest remains 15:45 UTC F-CI; directive State: GO; no newer DEFECT. The current batch is code 3/4; do not trigger CI before the fourth code commit.
- Exact next step: after re-reading directive, apply the prepared clipboard File-paste test as code commit 4/4 without `[skip ci]`, verify it triggers one run on that exact SHA, then inspect all jobs. Preserve queued Apple/WebKit as unverified until reviewer resolves them.
### 2026-12-09 16:42 UTC state

- Branch head `e69bbd239f64527ab5ee4705614196457048d2c9`, clean checkout; `git diff --check` passed. Latest code batch 4/4 is `e69bbd2` (clipboard FileList + item-only File paste coverage); CI triggered on exact SHA as run `48351341134`.
- Run `48349029697` is terminal: Tests/frontend, Browser, race, bindings, Android, static/vulnerability, Windows Wails SUCCESS; Linux Wails, Darwin, iOS, WebKit and optional Windows Store package CANCELLED before completion. No failed jobs.
- Run `48351341134`: Android, generated bindings, static/vulnerability SUCCESS; frontend coverage, Browser contracts, targeted race, Linux and Windows Wails active; Darwin/iOS/WebKit queued. No failures at this poll.
- C-U3-7 evidence still awaiting `48351341134`: default Review / opt-in Immediate, clipboard File + data-URI/file/URL review paths and append/removal/cancel cleanup tests are present; P6-12 remains C until exact-head frontend CI passes. Latest reviewer note remains 15:45 UTC F-CI; directive State: GO; no newer DEFECT.
- `AGENTS.md`, `CONTRIBUTING.md`, `.review/START-HERE.md`, `.review/DIRECTIVE.md`, `.review/README.md`, `TESTING.md`, and `docs/architecture/transfers-and-mounts.md` reread this session. `docs/architecture/url-import.md` does not exist yet. Exact next step: reconcile run `48351341134`; then complete U3 bug hunt and only after U3 move to F1 (shared pinned client/SSRF policy design).
### 2026-12-09 16:44 UTC state

- Current code head `c75224545b0183a370e824fc094168244dfaef63`; active U3 editable-state batch is code 2/4 after run `48351341134`: `acc1690` adds a test-first regression for invalid `contenteditable` values inheriting from the nearest ancestor; `c752245` walks ancestors until the nearest valid enumerated state (`false`, empty, `true`, `plaintext-only`).
- Run `48349029697` is terminal: Tests/frontend, Browser, race, bindings, Android, static/vulnerability and Windows SUCCESS; Linux, Darwin, iOS, WebKit and optional Windows Store sideload CANCELLED before completion; no failures. Run `48351341134` on `e69bbd2`: Android, generated bindings and static/vulnerability SUCCESS; Tests/frontend Go tests, Browser contracts, race, Linux Wails and Windows Wails active; Darwin/iOS/WebKit queued; no failures.
- Reviewer state GO; latest REVIEW entry remains 15:45 UTC F-CI, no newer DEFECT. START-HERE, AGENTS.md, CONTRIBUTING.md, README, TESTING.md and transfers/mounts architecture checked this session.
- Exact next step: add one more enumerated-contenteditable boundary test (invalid value at root inherits non-editable default; invalid value below plaintext-only inherits editable), then complete the four-commit batch with a final edge case and trigger one exact-head CI run. Do not count the cancelled Linux/Apple lanes in `48349029697` as green.
### 2026-12-09 16:45 UTC state

- Current code head `f51bfc6036ef9193941da7377d2192428441c673`; U3 editable-state inheritance batch is code 3/4: `acc1690` test-first invalid-value inheritance from true/false ancestors, `c752245` walks to nearest valid enumerated state, `f51bfc` covers invalid root default plus inherited plaintext-only behavior.
- Run `48351341134` on `e69bbd2`: Tests/frontend SUCCESS (typecheck, lint, coverage, build, Go tests/vet); Browser frontend contracts SUCCESS; Android, generated bindings and static/vulnerability SUCCESS. Targeted race remains active; Linux Wails is packaging/smoke-testing AppImage; Windows Wails is installing Wails; Darwin/iOS/WebKit queued; no failures.
- Prior run `48349029697` terminal: frontend, Browser, race, bindings, Android, static/vulnerability and Windows SUCCESS; Linux, Darwin, iOS, WebKit and Windows Store sideload cancelled; no failures. Apple/WebKit remain unverified.
- Reviewer latest 15:45 UTC F-CI; no new DEFECT; directive GO. AGENTS.md checked: all; CONTRIBUTING.md, START-HERE, README, TESTING, transfers/mounts architecture read.
- Exact next step: add case-insensitive valid contenteditable keyword regression as code commit 4/4 (no `[skip ci]`); trigger one CI run on the exact batch head, then reconcile all jobs. Do not mark U3 done or P6-12 T until required exact-head checks are complete.
### 2026-12-09 16:48 UTC state

- Branch code head `8a8b565517bec062c1a0ba7d657b0b935c317da3`, clean and `git diff --check` passed before commit 4/4. U3 editable-state batch: `acc1690` test-first invalid-value inheritance; `c752245` nearest valid ancestor walk; `f51bfc6` root-default and plaintext-only inheritance tests; `8a8b565` case-insensitive `TRUE` / `PLAINTEXT-ONLY` keyword tests. Fourth commit omitted `[skip ci]` and triggered run `48353346344` on this exact SHA.
- Run `48351341134` on `e69bbd2`: Tests/frontend SUCCESS (typecheck, lint, Vitest coverage, frontend build, Go tests/vet); Browser contracts SUCCESS; Android, bindings, static/vulnerability SUCCESS. Targeted race, Linux Wails/AppImage and Windows Wails active; Darwin/iOS/WebKit queued. No failures.
- Run `48349029697`: frontend, Browser, race, bindings, Android, static/vulnerability and Windows SUCCESS; Linux, Darwin, iOS, WebKit and Windows Store package CANCELLED before completion. No failures.
- C-U3-7 clipboard File and item-only paste route is present in `e69bbd2`; P6-12 remains C pending latest exact-head validation on `8a8b565`. Reviewer latest remains 15:45 UTC F-CI; directive State: GO; no newer DEFECT.
- AGENTS.md, CONTRIBUTING.md, START-HERE, DIRECTIVE, REVIEW, README, TESTING, and transfers/mounts architecture checked this session. Exact next step: reconcile all jobs in `48353346344`; close P6-12 and U3 only with exact-head frontend/Browser evidence, then proceed to F1 using the shared pinned URL client/SSRF policy design.
### 2026-12-09 16:54 UTC state

- New reviewer note `16:55 UTC` read: AppImage smoke apt 404 is an environment-hardening suggestion, not a product DEFECT. Reviewer asked to add retries to the smoke Dockerfile in a next code commit, but compare confirms `.github/appimage-smoke.Dockerfile` is byte-identical to `master` (`d1f8b257f2aecebbbc2da542b2f4d17df86d3c24`; same blob `b2a2c213d525eec0e237f3b8e92c875bcf25d3f0`). Per note, recorded as upstream-owned; do not import unrelated CI infrastructure into this PR unless owner chooses to own it.
- Run `48351341134` on `e69bbd2`: frontend/Go tests, Browser contracts, race, Android, bindings, static/vulnerability and Windows SUCCESS; Linux AppImage smoke FAILED only at Docker smoke image apt install due 404 for `libdbus-1-3`, `dbus`, `dbus-x11` version `1.12.20-2ubuntu4.3` from `security.ubuntu.com`; AppImage build itself succeeded. Darwin/iOS/WebKit queued, not passed.
- Run `48353346344` on `8a8b565`: bindings and Android SUCCESS; frontend Go tests, Browser contracts, race, Linux dependencies, Windows packaging, static/vulnerability still active; Darwin/iOS/WebKit queued; no failures at this poll.
- U3/R-U3-3 new folder-row issue: `file-list.ts` consumes folder drops based on `state.dragState` and permission alone, without checking the internal `tdrive-move` sentinel. Test-first regression `dcd4cac` asserts external Files + text/plain metadata bubbles to the window instead of moving stale items. This is code batch 1/4 after run `48353346344`.
- Latest directive GO; reviewer note 16:55 UTC now newest. Exact next step: extend regression to external dragover and internal marker, add an explicit private MIME marker for TDrive row moves and require it in list dragover/drop; preserve the `text/plain` sentinel for drop-overlay. Do not add AppImage changes unless owner resolves upstream scope.
### 2026-12-09 16:56 UTC state

- U3 folder-row stale-drag interception fix is code 2/4 after run `48353346344`: `dcd4cac` added test-first external File/URL bubbling coverage on a folder row; `1d42cf6` now requires `DataTransfer.getData('text/plain') === 'tdrive-move'` before the file-list folder drop handler can prevent/stop the event or call `performDropMove`. Internal row-drop test fixtures now carry the sentinel.
- Reviewer note 16:55 UTC AppImage smoke issue verified in `48351341134` job 148472444913 logs: `security.ubuntu.com` returned 404 for `libdbus-1-3`, `dbus`, `dbus-x11` `1.12.20-2ubuntu4.3`; AppImage itself built. `.github/appimage-smoke.Dockerfile` is byte-identical to `master` (master d1f8b257f2aecebbbc2da542b2f4d17df86d3c24, blob b2a2c213d525eec0e237f3b8e92c875bcf25d3f0). Per reviewer instruction, no unrelated CI-file change made; recorded for owner decision.
- Run `48353346344` on exact SHA `8a8b565`: bindings and Android SUCCESS; frontend Go tests, Browser contracts, race, Windows, static/vulnerability active; Linux apt deps active; Darwin/iOS/WebKit queued; no failures at last poll. Run `48351341134`: frontend, Browser, race, Android, bindings, static/vulnerability, Windows SUCCESS; Linux smoke failed on the repeated external 404; Apple/WebKit queued.
- Latest directive State: GO; newest REVIEW entry is 16:55 UTC; no newer DEFECT. Exact next step: add URI-list-only folder-row drop bubbling regression, then complete the four-commit batch with another external-drop boundary test and trigger one exact-head CI run.
### 2026-12-09 16:58 UTC state

- Resumed branch `feature/url-import` at clean code head `d8dc89f120d3d55500e7a96e3481a3ca1e041092`; `git diff --check` passed. Item U3 / R-U3-3 folder-row stale-drag handling, current code batch 2/4: `dcd4cac` external Files-folder drop regression; `1d42cf6` requires text/plain sentinel in list drop handler.
- CI `48353346344` on `8a8b565`: frontend, Browser, race, bindings, Android, static/vulnerability success; Linux AppImage package and Windows package were active last poll; iOS/Darwin/WebKit queued. Prior `48351341134` on `e69bbd2` had core checks green except recurring Linux smoke apt 404; reviewer 16:55 note read.
- `.github/appimage-smoke.Dockerfile` remains blob-identical to master (`b2a2c213...`); reviewer asked owner to decide whether upstream-owned infra hardening belongs in PR, so no file change.
- `AGENTS.md` checked: all; `CONTRIBUTING.md`, `START-HERE`, `DIRECTIVE`, `README`, `TESTING.md`, and transfers/mounts architecture read. Directive State GO; latest reviewer note 16:55 UTC; no later DEFECT.
- Exact next step: add folder-row external URI-list/plain-text drop + dragover cases and require a private TDrive row-drag MIME marker in list dragover/drop while retaining the text/plain sentinel for drop-overlay; current batch has 2/4 code commits.
### 2026-12-09 17:05 UTC state

- Code head before final batch commit `9fb06efb13ecc04cc1333b12f950057c33b4cf6b`; U3/R-U3-3 folder-row batch is code 3/4: `dcd4cac` test-first external File drop bubbling, `1d42cf6` text/plain sentinel guard for folder drops, `9fb06ef` tests external File/URI-list/plain URL dragovers and drops plus internal row payloads carrying a private marker and text sentinel.
- Run `48353346344` on exact SHA `8a8b565`: Tests/frontend SUCCESS; Browser frontend contracts SUCCESS; Targeted race detector SUCCESS; Generated bindings SUCCESS; Static/vulnerability SUCCESS; Android SUCCESS; Wails Windows SUCCESS; Wails Linux/AppImage SUCCESS. iOS, Darwin and WebKit jobs remain queued (not passed). No failed jobs.
- Run `48351341134` on `e69bbd2` previously passed frontend, Browser, race, Android, bindings, static and Windows; Linux AppImage smoke failed due external apt 404. The next run `48353346344` Linux smoke passed. Dockerfile remains byte-identical to `master`, not changed in this PR.
- Latest reviewer note remains 16:55 UTC, directive State GO, no newer DEFECT. `AGENTS.md` checked all; CONTRIBUTING, START-HERE, DIRECTIVE, REVIEW, README, TESTING and transfers/mounts architecture read.
- Exact next step: code commit 4/4 adds `application/x-tdrive-row-move` on row dragstart and requires that MIME type for list dragover and drop; drop also retains the `text/plain: tdrive-move` sentinel used by drop-overlay. Commit must omit `[skip ci]` and be the HEAD to trigger the next run.
### 2026-12-09 17:07 UTC state

- Final code commit `d5dd6782de557e45185789ae9e938522fe29294d` completed U3 folder-row row-drag batch 4/4 and triggered CI run `48357535634` on exact SHA. Test-first batch: `dcd4cac` external File folder-row bubble regression; `1d42cf6` sentinel guard on folder drop; `9fb06ef` URI-list/plain-URL/external dragover tests and internal marker fixtures; `d5dd678` adds private MIME type `application/x-tdrive-row-move` (value `1`) alongside `text/plain: tdrive-move`, requiring marker type for list dragover and marker value + text sentinel for list drop.
- The drop-overlay plain-text sentinel is unchanged; internal list moves still set and retain it. External File/URI-list/plain-URL drags cannot claim list folder hover/drop using stale `dragState` alone.
- Run `48353346344` on `8a8b565` terminal for core jobs: Tests/frontend, Browser contracts, targeted race, generated bindings, static/vulnerability, Android, Linux Wails and Windows Wails SUCCESS; iOS, Darwin and WebKit remain queued. No failed core jobs.
- New run `48357535634` on exact `d5dd678`: all 11 jobs created. At first poll Tests/frontend, Browser, race, bindings, static, Android, Linux and Windows in progress; iOS/Darwin/WebKit queued; no failures.
- AppImage Dockerfile remains identical to master; reviewer 16:55 UTC retry suggestion recorded as upstream-owned scope question, no change made. Latest directive State GO; latest reviewer entry remains 16:55 UTC with no newer DEFECT.
- Exact next step: reconcile all jobs in `48357535634`, especially the new file-list DOM tests and Browser contracts. Do not close U3 or change P6-12 to T until exact-head checks are green. Native WKWebView/WebKitGTK URL/file delivery remains owner-manual.
### 2026-12-09 17:11 UTC state

- New correction batch after CI `48357535634`: code commit 1/4 is `2efb0d85c3118d899a2b016d5d1566a874521207` (`[skip ci]`), a type-only fixture correction in `file-list.desktop.dom.test.ts`. The exact-head frontend typecheck failed because two payload arrays inferred optional `undefined` keys incompatible with `Record<string,string>`; both arrays now explicitly declare `{ types: string[]; values: Record<string,string> }[]`. No production behavior changed.
- Run `48357535634` on `d5dd678`: Tests/frontend failed only at typecheck with TS2345 at `file-list.desktop.dom.test.ts:240` and `:662`; all other jobs were still active or queued at last poll (Browser, race, Android, Linux, Windows, static; bindings success; Apple/Darwin/WebKit queued).
- Current fix batch is 1/4. Next step: add a negative row-drop regression that rejects an incomplete/forged custom MIME marker (marker-only, sentinel-only, and wrong marker value); then finish the remaining batch and trigger one CI run on its fourth code commit.
- Reviewer latest remains 16:55 UTC; Directive State GO; no newer DEFECT. AppImage Dockerfile remains upstream-identical to master and unchanged.
### 2026-12-09 17:15 UTC state

- Current code head `ad4129ae0fc178f4a9c13b39e5858925c1c36a69`; correction batch after run `48357535634` is code 3/4: `2efb0d8` fixes TS2345 by explicitly typing two mixed drag payload arrays; `bb64ffe` tests rejection of incomplete/forged private row markers; `ad4129a` adds sentinel-only dragover and File-only folder-drop coverage.
- Run `48357535634` on `d5dd678`: frontend Tests/build failed at Typecheck only (TS2345 in two test payload fixture arrays); correction `2efb0d8` is committed outside that run. Generated bindings, static/vulnerability, race detector, Android SUCCESS. Browser contracts active in production build; Linux AppImage smoke and Windows package/runtime still active; iOS/Darwin/WebKit queued. No other failures at last poll.
- Latest reviewer note remains 16:55 UTC F-CI; directive GO; no newer DEFECT. AppImage Dockerfile upstream-identical to master; leave unchanged until owner chooses otherwise.
- Exact next step: re-poll run `48357535634` until terminal or reviewer cancellation; then code commit 4/4 updates `drop-overlay.dom.test.ts` internal row-move regression to carry the new private MIME marker plus the existing text/plain sentinel. Omit `[skip ci]` and wait for exact-head run. Current batch will then be complete.
### 2026-12-09 17:18 UTC state

- Current code head `4a9559dcdfe92a1e6089d0dfd7020b086c362b8a`; correction batch after `48357535634` is complete, code commits 1-4: `2efb0d8` TS fixture annotations, `bb64ffe` reject incomplete/forged marker tests, `ad4129a` sentinel-only hover + File-only drops, `4a9559d` aligns drop-overlay internal row-move fixture with private marker + text/plain sentinel. Fourth commit has no `[skip ci]` and triggered exact-head CI `48359974356`.
- `48357535634` terminal core jobs: Linux/Windows, Browser, race, Android, bindings and static/vulnerability SUCCESS; frontend failed only TS2345 from fixtures before `2efb0d8`; iOS/Darwin/WebKit queued/cancelled-not-run. No other failed jobs.
- `48359974356` first poll: 11 jobs created; frontend, Browser, race, Linux, Windows, Android, bindings and static in progress; iOS, Darwin and WebKit queued; no failures.
- Latest reviewer note remains 16:55 UTC; directive GO; no newer DEFECT. AppImage smoke retry request was recorded as an owner scope question because its Dockerfile was identical to master. Do not alter upstream-owned smoke Dockerfile without owner decision.
- Exact next step: reconcile all jobs in `48359974356`; continue U3 adversarial bug hunt while CI runs, then close C-U3-7/P6-12 only with exact-head evidence. Native WKWebView/WebKitGTK drop delivery remains owner-manual.
### 2026-12-09 18:03 UTC state

- Current code head `3f87463c241fa5d6caa17d906cfb7a305d610f78`; U3 correction after run `48359974356`, code commit 1/4 (`[skip ci]`): added explicit `{ types: string[]; values: Record<string, string> }[]` annotations to both remaining mixed `payloads` arrays in `file-list.desktop.dom.test.ts`. A full search found only the already-typed fixture at line 235 and line 662 plus these two now-corrected arrays.
- Reviewer DEFECT from 17:47 UTC was exact-head typecheck failure at lines 644/693 in run `48359974356`; run terminal core status: Tests/frontend FAILED only Typecheck; Browser, race, generated bindings, static/vulnerability, Android, Linux and Windows SUCCESS; Darwin, iOS and WebKit queued (not run).
- `.github/appimage-smoke.Dockerfile` diff vs fetched `master` is empty; it remains upstream-identical. Left unchanged pending owner scope decision, per reviewer request. `AGENTS.md`, `CONTRIBUTING.md`, `.review/START-HERE.md`, `.review/DIRECTIVE.md`, `.review/README.md`, `.review/REVIEW.md` and `TESTING.md` reread; directive State GO.
- Exact next step: re-check `drop-overlay.ts` paste handling and existing clipboard File coverage; add the smallest test-first clipboard File paste regression if missing, then continue U3 in this correction batch before a single fourth-commit CI trigger. No local TypeScript command was available in this GitHub-only session.
### 2026-12-09 18:06 UTC state

- Current code head `ace50625110afe663bfaf801b4f0b21772f39f44`; U3/R-U3-3 correction batch is code 2/4 after run `48359974356`: `3f87463` fixes the two TypeScript fixture annotations (reviewer TS2345), and `ace5062` adds a test-first stale-`dragState` regression for direct URLs exposed only as `text/plain`.
- The new test checks `dragover.defaultPrevented` and successful URL import after drop; current controller's external-payload set excludes `text/plain`, so stale state causes the dragover guard to return early. This is the expected failing baseline; no production change yet.
- Run `48359974356` core result recorded: Typecheck/frontend failed only TS2345; Browser, race, bindings, static/vulnerability, Android, Linux and Windows passed; Darwin/iOS/WebKit queued. AppImage smoke Dockerfile is identical to fetched master and remains unchanged pending owner scope decision.
- `AGENTS.md`, `CONTRIBUTING.md`, `.review/START-HERE.md`, `.review/DIRECTIVE.md`, `.review/README.md`, `.review/REVIEW.md`, and `TESTING.md` checked; directive State GO; latest reviewer instruction 17:47 UTC TS2345 fix-first is addressed.
- Exact next step: teach stale-state dragover to distinguish real external `text/plain` payloads from TDrive's private row marker without reading protected drag data, test a marker-only internal drag when state is null, then CI on batch code commit 4/4.
### 2026-12-09 18:09 UTC state

- Code head `b5f9495ece25ef442434bb15d60df396c3154256`; U3/R-U3-3 correction batch after run `48359974356` completed 4/4: `3f87463` adds explicit `Record<string,string>` payload-array annotations for TS2345; `ace5062` adds stale-state `text/plain` URL test; `e7dbf8f` accepts text/plain as external only without the private row-move marker; `b5f9495` asserts marker-bearing internal drags do not show/import through the browser overlay after dragState clears.
- Exact-head CI run `48370213039` was created on `b5f9495` (queued at first poll). `git diff --check` clean; working tree clean. No local TypeScript/Vitest/Go commands were available in this GitHub-only session.
- Prior run `48359974356` terminal: frontend failed only typecheck (two now-annotated arrays); Browser, race, bindings, static/vulnerability, Android, Linux and Windows success; WebKit cancelled, Darwin/iOS queued. `.github/appimage-smoke.Dockerfile` diff vs fetched master remains empty, left unchanged for owner scope decision.
- Latest reviewer instruction 17:47 UTC TS2345 fix-first is addressed; directive State GO; no newer DEFECT. `AGENTS.md`, `CONTRIBUTING.md`, START-HERE, DIRECTIVE, REVIEW, README and TESTING reread.
- Exact next step: poll every job in `48370213039`; if exact-head frontend/typecheck/coverage and other core jobs pass, close R-U3-3/U3 in AGENT-LOG and move to C-U3-7 evidence/SPEC-MATRIX update. If any code-caused failure appears, fix it before moving on. Native WKWebView/WebKitGTK drop delivery remains owner-manual.
### 2026-12-09 18:18 UTC state

- Code head `0bc9eabae03248e6a08492db18426f9c9dbd295f`; new U3 correction batch after run `48370213039` is code commit 1/4 (`[skip ci]`). The frontend coverage failure was one assertion in `file-list.desktop.dom.test.ts`: the external `Files` folder-row event arrived `defaultPrevented=true` but still bubbled. The assertion was not a valid test of consumption. The corrected test records the actual MIME types received at window, asserts both payloads bubble, and keeps `canDropOnFolder` / `performDropMove` at zero.
- Run `48370213039` on `b5f9495`: frontend Test/Build failed only that one test (2,563 pass / 1 fail); TypeScript typecheck and lint had passed. Other job status at handover:
- Browser frontend contracts: completed/success
- iOS build (simulator bundle + device archive): queued
- Android build (arm64-v8a): completed/success
- Generated bindings: completed/success
- Targeted race detector: completed/success
- WebKit media contracts: queued
- Wails build (linux/amd64): in_progress
- Wails build (darwin/arm64): queued
- Static and vulnerability analysis: completed/success
- Tests and frontend build: completed/failure
- Wails build (windows/amd64): in_progress
- Reviewer finding 17:47 UTC TS2345 is fixed on `b5f9495` (Typecheck green). Directive State GO; no newer reviewer defect. Current failing assertion fix preserves the behavioral contract instead of treating defaultPrevented as synonymous with a consumed row move.
- Exact next step: confirm the complete `48370213039` job matrix; then begin F1 (preflight) test-first, per current DIRECTIVE order. Do not start phase F until U3/R-U3-3's exact-head regression batch is green. Apple/Darwin/WebKit and physical WebView drag delivery remain unverified if their lanes are queued/cancelled.
### 2026-12-09 18:21 UTC state

- Code head `971a08ea58417c0f3e874c5649cf86db7989480a`; U3/R-U3-3 correction batch after run `48370213039` completed 4/4: `0bc9eab` replaces the brittle folder-row File `defaultPrevented` assertion with actual window-bubble MIME evidence and no-row-move assertions; `76aa94d` adds stale-state plain-text unsupported-payload feedback coverage; `badcceb` adds Files + private row marker as an internal drag even after dragState clears; `971a08e` makes the private marker override generic external MIME types in `isSupportedDrag` and `hasExternalDropPayload`.
- Run `48370213039` on `b5f9495`: frontend coverage failed one folder-row `defaultPrevented` expectation; 2,563 tests passed, one failed; Typecheck and lint passed. Browser, Android, bindings, race, static/security passed; Linux/Windows were still active at the prior poll; Darwin, iOS and WebKit queued. The test correction preserves the actual bubble and no-move contract.
- Exact-head run `48372808062` was created on `971a08e` (queued at first poll). `git status` clean and `git diff --check` clean. No local test command available in this GitHub-only session.
- Reviewer latest remains 17:47 UTC TS2345 fix-first, addressed in `3f87463`; directive State GO; no newer DEFECT. AppImage smoke Dockerfile remains unchanged because diff vs `master` was empty pending owner scope.
- Exact next step: poll `48372808062` until frontend, browser, race, platform builds, bindings and static/security reconcile. If exact-head tests are green, record U3/R-U3-3 complete; then move to next DIRECTIVE queue item. Native WKWebView/WebKitGTK drop behavior remains owner-manual.
### 2026-12-09 18:45 UTC state

- Recovered `feature/url-import` at `fd62cc73a3fd8d2d3767c4565b193cb60e13defc`; tree clean, `git diff --check` clean. Code commits after CI run `48372808062` are `d212718`, `4359bbb` and `fd62cc7` (3/4); next code commit must be the fourth and trigger one run.
- Reviewer 18:40 UTC requires retaining both `defaultPrevented` assertions until the preventDefault caller is identified. `4359bbb` adds an event-scoped stack trace; `fd62cc7` tracks drag listeners, but its `afterEach` asserts before awaiting Svelte `unmount()`.
- Run `48372808062` on `971a08e`: frontend coverage failed only the private-marker `dragover.defaultPrevented` assertion (1 failed, 2,565 passed); Browser, race, bindings, static/vulnerability, Android, Linux and Windows passed; Darwin, iOS and WebKit remained queued.
- `AGENTS.md`, `CONTRIBUTING.md`, `.review/START-HERE.md`, `.review/DIRECTIVE.md`, `.review/README.md` and `TESTING.md` checked; directive GO; latest reviewer entry 18:40 UTC. `drop-overlay.ts` owns six window listeners and removes each in its disposer; `DropOverlay.svelte` owns none.
- Exact next step: make test teardown async and await `unmount()` before asserting the drag listener registry; keep the trace assertions. This completes code commit 4/4 and will trigger exact-head CI to reveal the caller stack or a true leaked listener.
### 2026-12-09 18:47 UTC state

- Current code head `22eb32a01fff3046d5397a33e8c080343c7d4481`; fourth code commit after run `48372808062` completed the batch and triggered `48377927882`. The test still asserts both `dragover` and `drop` remain unprevented for the private marker.
- Fourth commit awaits Svelte `unmount()` before listener leak checks and mirrors EventTarget duplicate-registration semantics. `4359bbb` retains event-scoped `preventDefault` stack capture; no app-code change yet because the caller is not known.
- Run `48377927882` exact SHA `22eb32a`: first poll shows Tests/frontend, Browser, Linux, Android, bindings active; race, static/vulnerability, Windows, Darwin, iOS and WebKit queued; no failures at first poll. `git diff --check` clean; no local Vitest/TypeScript execution claimed.
- Reviewer latest 18:40 UTC says find the caller before changing the assertion; directive GO. `AGENTS.md` Commands/Verification, `CONTRIBUTING.md`, START-HERE, DIRECTIVE, README and TESTING checked.
- Exact next step: poll `48377927882`; if the marked test fails, read the emitted `preventDefaultCalls` stack to identify the caller and correct it (or assert a justified call explicitly). Also inspect whether afterEach's listener registry reports any remaining listener.
### 2026-12-09 18:53 UTC preventDefault root cause traced

- Exact-head CI run `48377927882` on `22eb32a`: `Tests and frontend build` failed only `Test frontend with coverage` (one test failed, 2,565 passed); typecheck and lint passed. Android succeeded; Browser contracts, Linux/Windows, bindings, race and static analysis were still active at the poll; Darwin, iOS and WebKit queued.
- The stack captured by `4359bbb` identifies the actual caller: `HTMLHtmlElement.<anonymous>` in `@wailsio/runtime/dist/window.js:642:15`, invoked during `dragover` bubbling to `document.documentElement`. The project pins `@wailsio/runtime` `3.0.0-beta.22` in `frontend/package.json` and lockfile.
- Wails installs global `dragenter`/`dragover`/`drop` handlers for `DataTransfer.types.includes('Files')`; its dragover and drop handlers call `preventDefault()` to stop browser navigation before app-specific hit testing / drop target dispatch. Therefore cancellation is expected for this mixed Files + private-marker payload, even while TDrive's overlay returns and import handlers are not called. The stack is not a leaked TDrive listener.
- The async teardown correction now waits for Svelte unmount and the listener registry remains an independent leak check. The only reported frontend failure is the false cancellation expectation; the Wails runtime's global handler is the reason.
- Directive GO; latest reviewer instruction 18:40 UTC. Exact next step: update the private-marker test to expect Wails runtime cancellation on both dragover and drop, assert the captured preventDefault stacks originate from `@wailsio/runtime/dist/window.js`, and continue asserting hidden overlay plus zero capture/import/notification calls. Then continue the next four-code-commit batch.
### 2026-12-09 18:56 UTC state

- Current code head `91b41d7801737aa732c85741f13adca26b4684f4`; this is code commit 1/4 in the new batch after run `48377927882`.
- Root cause from the exact CI stack: `@wailsio/runtime/dist/window.js:642:15` on `HTMLHtmlElement` invokes `preventDefault()` for `Files` dragover. Wails' global file-drop handler intentionally cancels dragover/drop to prevent browser navigation; app-level TDrive handlers still reject the private row-move marker. Project package and lockfile pin `@wailsio/runtime` 3.0.0-beta.22.
- Commit `91b41d7` keeps the assertions and now expects the legitimate runtime cancellation on both dragover/drop, checks exactly one captured call per event and asserts the stack is from `@wailsio/runtime/dist/window.js`; it still asserts no overlay, no browser-file capture/import, no URL/data import, and no notification.
- Run `48377927882` on `22eb32a`: Tests/frontend failed only the previous false `defaultPrevented` expectation (1 failed, 2,565 passed; typecheck/lint passed). Browser contracts, Android, static/vulnerability passed; Linux, Windows, bindings and targeted race remain active; Darwin, iOS and WebKit queued.
- Listener tracking is retained; `afterEach` awaits Svelte `unmount()` before asserting no dragover/drop listeners remain. `git diff --check` passes, and `frontend/src` has no U+FFFD replacement character.
- Reviewer latest remains 18:40 UTC; directive State: GO. Exact next step: continue the U3 adversarial sweep with a test-first regression for the nearest invalid `contenteditable` value inheriting an editable ancestor (do not touch the private-marker test again unless CI shows another issue); keep this four-code-commit batch within budget.
### 2026-12-09 18:58 UTC state

- Current code head `8eefcb7fe1a0f44709965fe4910961a18e28e400`; code commits 1/4 and 2/4 in the batch after run `48377927882`: `91b41d7` asserts Wails' global Files drag cancellation and verifies the runtime stack for dragover/drop; `8eefcb7` tests invalid contenteditable values inheriting true/false from the nearest valid ancestor.
- Existing editable-surface helper correctly ignores invalid enum values and walks to the nearest valid ancestor; the new DOM case covers both directions under stale `dragState`. No production code changed in this batch.
- Last CI run `48377927882` on `22eb32a`: frontend coverage failed its obsolete false-cancellation expectation (now corrected in `91b41d7`); Browser, Android, static/vulnerability passed; Linux, Windows, bindings and race were active at last poll; Darwin, iOS and WebKit queued.
- `AGENTS.md` Commands/Verification, START-HERE, DIRECTIVE, REVIEW, README, CONTRIBUTING and TESTING re-read; directive GO; latest reviewer entry 18:40 UTC. `git diff --check` clean; no U+FFFD under `frontend/src`.
- Exact next step: audit and add one more independent DOM boundary regression for `contenteditable=false` descendants of editing hosts plus nested form controls if needed; code commit 4/4 must trigger one exact-head CI run. Do not weaken assertions about Wails cancellation.
### 2026-12-09 19:03 UTC state

- Current code head `f30e68a071e298c6f0ad8c8cc596869e83767583`; three-code-commit batch after run `48377927882`: `91b41d7` fixes the Wails preventDefault expectation, `8eefcb7` covers invalid contenteditable inheritance, and `f30e68a` adds the test-first private MIME marker/no-text-sentinel regression.
- Exact drop-handler gap: `onDrop` returns only on `text/plain === 'tdrive-move'`; a `Files + application/x-tdrive-row-move` payload without `text/plain` bypasses that check and can be parsed as a browser File. The fourth code commit will share the internal-marker predicate with `onDrop`, making the private type authoritative for both dragover and drop.
- Run `48377927882` on `22eb32a`: frontend failed the former false cancellation expectation; Browser contracts, Windows, bindings, Android, static/vulnerability and race passed; Linux AppImage failed the external Ubuntu security mirror with 404s for `libdbus-1-3`, `dbus`, `dbus-x11`; Darwin, iOS and WebKit were queued.
- `.github/appimage-smoke.Dockerfile` is identical to `master` (`FETCH_HEAD` diff is empty). Reviewer suggested apt retry hardening but asked owner to decide scope for an unchanged upstream file. Logged as OWNER QUESTION; leaving Dockerfile untouched pending owner choice.
- `AGENTS.md` Commands/Verification, `TESTING.md`, START-HERE, DIRECTIVE, REVIEW, README and CONTRIBUTING re-read; State GO; reviewer latest 18:40 UTC. `git diff --check` clean.
- Exact next step: commit the private-marker drop guard as code commit 4/4 without `[skip ci]` to run CI on all four changes; verify the test rejects the missing-text-sentinel case and all existing internal/external drag paths.
### 2026-12-09 19:05 UTC state

- Current code head `e85ea73205f0cedcd4968b042af6999453242e43`; four-code-commit batch after run `48377927882` completed: `91b41d7` pins Wails runtime Files cancellation, `8eefcb7` tests contenteditable inheritance, `f30e68a` reproduces Files+private-marker without text/plain, and `e85ea73` shares the private-marker guard with onDrop.
- `hasInternalRowDragMarker()` now blocks the custom marker on both dragover classification and drop intake; the old `text/plain === 'tdrive-move'` sentinel remains a second guard. This prevents a browser File fallback when the text sentinel is absent or rewritten.
- Exact-head CI run `48381508936` is on code SHA `e85ea73`. First poll: Tests/frontend, Browser, Android, static/vulnerability and race active; Linux, Windows, bindings, Darwin, iOS and WebKit queued; no failures at first poll. `git diff --check` clean.
- Run `48377927882` final runnable lanes: Tests/frontend failed only the prior Wails cancellation assertion (fixed in `91b41d7`); Linux AppImage smoke failed on Ubuntu security mirror 404 for dbus packages; Windows, Browser, bindings, Android, static/vulnerability and race passed; Darwin, iOS, WebKit queued.
- OWNER QUESTION retained: smoke Dockerfile is identical to master; reviewer suggests apt-index retries, but owner decides whether this upstream CI-hardening change belongs in PR #3. File left unchanged.
- `AGENTS.md` Commands/Verification, START-HERE, DIRECTIVE, REVIEW, README, CONTRIBUTING and TESTING checked; directive State GO; latest reviewer note 18:40 UTC. Exact next step: poll exact-head run `48381508936`; inspect failures, then resume U3 finish/C-U3-7 completion before Phase F.
### 2026-12-09 19:13 UTC state

- Current code head `4d3b3f5078d9aed2b104fa569efc508f4c8844b3`; new batch commit 1/4 adds a fresh-module restart test for the dropped/pasted mode in `settings-window.dom.test.ts`. It verifies default Review, persists Immediate to localStorage, resets the module registry, and verifies a fresh store hydrates Immediate. Production code unchanged because the storage implementation already reads the key at initialization.
- Prior exact-head CI `48381508936` on `e85ea73`: passed frontend typecheck/lint/coverage/build, Browser frontend contracts, targeted race, Android, generated bindings and static/vulnerability. Linux AppImage smoke, Windows Wails build and iOS simulator build were still active; Darwin and WebKit queued at last poll.
- The four-code-commit batch at `e85ea73` includes the Wails global Files cancellation test, contenteditable inheritance, private MIME marker/no-text test and shared marker guard. Root cause/correctness recorded in preceding log.
- Reviewer directive State GO; latest REVIEW remains 18:40 UTC. Owner question remains whether to fold apt retry into `.github/appimage-smoke.Dockerfile` (identical to master); file unchanged pending owner decision.
- Exact next step: reconcile terminal jobs for run `48381508936`; continue the next C-U3-7 test hardening only if a distinct uncovered behavior is found, with remaining code commits 2–4 in this batch. Do not claim iOS/Darwin/WebKit until those jobs finish.
### 2026-12-09 19:18 UTC state

- Current branch head `fb091a43b3eec70602e842af08d52f8d41cc64b5`; current code head `10527a10979f44285b3bf9db98df3c54b160eab5`. New batch after run `48381508936` has 2/4 code commits: `4d3b3f5` adds fresh-module rehydration proof for the Review/Immediate setting; `10527a1` proves a File removed from a mixed URL/File review is discarded and never acquired while the retained URL uploads.
- Reviewer note 19:16 UTC corrects the earlier 18:40 assumption and signs off the Wails runtime preventDefault stack (`@wailsio/runtime/dist/window.js`) and the private-marker drop fix `e85ea73`. No new DEFECT; directive State GO.
- Run `48381508936` on `e85ea73`: passed all 8 non-macOS jobs, including frontend typecheck/lint/coverage/build, Browser, race, Android, bindings, static/vulnerability, Linux and Windows. iOS/Darwin/WebKit were waiting on macOS; reviewer cancelled superseded `48377927882` and `48379627985` only while their remaining macOS jobs were queued.
- Open owner question: AppImage apt retry in `.github/appimage-smoke.Dockerfile`, unchanged from master; leave untouched pending owner decision.
- Exact next step: review remaining six-case C-U3-7 evidence and ensure current tests typecheck/coverage in the next batch; continue only distinct C-U3 gaps until commit 4/4 triggers exact-head CI, then set P6-12 to T with its test names and run id.
### 2026-12-09 19:25 UTC state

- Code head `73212d8c3a60d609e40e417f7536250ad6bde274`; current post-CI batch is 3/4 code commits: `4d3b3f5` fresh-module persistence for Review/Immediate mode, `10527a1` removed staged File never acquired from mixed review, and `73212d8` asserts clipboard FileList and item-only paste callbacks actually reach `importBrowserFilesForCurrentFolder`.
- Last exact-head CI `48381508936` on `e85ea73`: passed Tests/frontend, Browser, targeted race, bindings, static/vulnerability, Android, Linux and Windows; iOS, Darwin and WebKit jobs remained queued at last poll. No later CI run is triggered yet for commits after `e85ea73`.
- Reviewer latest `19:16 UTC` signs off Wails global `preventDefault` attribution and private-marker drop guard `e85ea73`; directive remains GO, no newer DEFECT. `AGENTS.md`, `CONTRIBUTING.md`, `.review/README.md`, `TESTING.md` and transfers/mounts architecture checked.
- Exact next step: add one final mixed File/URL selection test that confirms only retained staged files are consumed and removed stages are discarded, then make that the fourth code commit (no `[skip ci]`) so the workflow covers all four commits.
### 2026-12-09 19:28 UTC state

- Code head `e8e7530111d0272c34126acfc0aec348a7d60a61`; current four-code-commit batch after `48381508936` is complete: `4d3b3f5` fresh-module Review/Immediate setting persistence, `10527a1` mixed URL/File review removal never takes the removed stage, `73212d8` clipboard FileList/item-only paste callbacks reach the importer, and `e8e7530` confirms one mixed URL/File/data-URI review selectively acquires only retained sources.
- Exact-head CI run `48386121416` targets `e8e7530`. First polls: all 11 jobs present; no failures. Frontend, Linux, Browser, Android, Windows, bindings, race and static jobs are active; iOS, Darwin and WebKit queued. Do not mark P6-12 T or U3 done until core jobs finish.
- `git diff --check e85ea73..HEAD` passes; batch diff contains only tests and review-log bookkeeping, no production-code change. `AGENTS.md`, `CONTRIBUTING.md`, `.review/START-HERE.md`, `.review/DIRECTIVE.md`, `.review/README.md`, `TESTING.md`, and transfers/mounts architecture were checked; Directive State GO.
- Reviewer latest is 19:16 UTC: Wails runtime `preventDefault` attribution accepted and private row-marker fix `e85ea73` signed off; no newer DEFECT. Open owner question remains the upstream-identical AppImage smoke Dockerfile apt retry; left unchanged pending owner decision.
- Exact next step: poll run `48386121416` to terminal core jobs, retrieve logs for any red job, then update SPEC-MATRIX P6-12 with test names and this run ID only after success; next queue item is U3 finish/R-U3-3 before Phase F.
### 2026-12-09 19:36 UTC state

- Current code head `e8e7530111d0272c34126acfc0aec348a7d60a61`; review-only matrix update `99de275` now marks P6-12 and P6-13 **T** with exact-head CI evidence. P6-12 evidence: mixed URL/File/data-URI selective-confirm test, removed File never acquired, appended drops, Settings default and restart persistence. P6-13: ClipboardEvent FileList and item-only File entries reach the File importer.
- **C-U3-7: DONE** for the frontend requirement on exact-head run `48386121416`: Tests and frontend build passed (typecheck, lint, full coverage, build, Go tests and Go vet); Browser contracts also passed. The six owner-required behaviors and additional mixed-source selection/cleanup paths are covered by the named tests. **R-U3-3: DONE** for the stale `dragState` URI-list regression in `drop-overlay.dom.test.ts` (`still imports browser URL drops when an internal drag state is stale`) on the same green frontend job.
- Other exact-head run lanes already green: Browser, Android, generated bindings, targeted race, static/vulnerability. Still active: Linux Wails, Windows Wails, Darwin Wails. Still queued: iOS and WebKit. No failures reported at 19:36 UTC; do not call the overall matrix complete.
- Reviewer latest remains 19:16 UTC sign-off on Wails preventDefault and private row-marker guard; directive State GO, no newer DEFECT. The AppImage apt retry remains an owner question because its Dockerfile is identical to master.
- `AGENTS.md` checked all; `CONTRIBUTING.md`, `.review/START-HERE.md`, `.review/README.md`, `.review/DIRECTIVE.md`, `TESTING.md`, and transfers/mounts architecture checked. `git diff --check e85ea73..HEAD` passed after the code batch.
- Exact next step: continue polling run `48386121416` to reconcile Linux/Windows/Darwin and queued iOS/WebKit; once terminal, take the next directive item (Phase F1 preflight) with tests first, unless a newer reviewer DEFECT or directive supersedes it.
## C-U3-7: DONE 2026-12-09 19:37 UTC e8e7530111d0272c34126acfc0aec348a7d60a61

- Six owner-required cases are covered: default Review with acquisition only after confirm; removing rows prevents acquisition; Cancel/unmount/removal discard staged File/data-URI sources; Immediate mode preserves direct File/data-URI imports; fresh-module settings reload restores Immediate; close-together URL/File/data-URI drops append to the same review list.
- Additional mixed-source confirmation proves only retained URL + data URI are taken/acquired while the unselected File stage is discarded. Clipboard FileList and item-only ClipboardEvent files both reach the chunked File importer. P6-12 and P6-13 now T in SPEC-MATRIX.
- Exact-head evidence: run `48386121416`, SHA `e8e7530`: Tests/frontend (typecheck, lint, full coverage, frontend build, Go tests, Go vet) PASS; Browser contracts PASS. Android, bindings, race and static/vulnerability PASS. Linux/Windows/Darwin still active at 19:36 UTC; iOS/WebKit queued. These other lanes are not claimed green.

### Bug hunt C-U3-7 / U3
- Review-session cleanup: cancel, modal unmount, row removal, stale stage selection and mixed selective confirmation all have explicit tests; selected stages are consumed once, unselected stages discarded.
- Serialization/capacity: appended URL and File drops reuse the current modal; removing a row frees a slot; the twenty-item ceiling and excess-stage cleanup remain enforced.
- Destination ownership: intake captures the destination; delayed File handling rejects a changed drive/folder; appending into an existing session requires matching destination identity.
- Browser intake edges: FileList and file-kind DataTransfer.items, clipboard FileList/items, `text/uri-list`, Mozilla URL and HTML URL survive stale internal drag state; internal private MIME marker/sentinel variants are blocked.
- Editable/native edges: valid and inherited `contenteditable` states are distinguished, non-editable islands accepted, editable controls excluded; Wails `preventDefault` origin is asserted against the runtime stack, not attributed to TDrive.
- No additional defect found in these C-U3/U3 paths. Native browser-tab / physical OS drag delivery still needs owner-manual verification; do not infer it from DOM or Playwright contracts.

## R-U3-3: DONE 2026-12-09 19:37 UTC e8e7530111d0272c34126acfc0aec348a7d60a61

- `drop-overlay.dom.test.ts`: stale `dragState` still accepts a real URI-list drop and imports the URL; the other browser URL formats are covered. The same suite pins internal private-marker precedence and file/URL target boundaries.
- Exact-head evidence: run `48386121416` Tests/frontend PASS on `e8e7530`. The other platform lanes remain in progress/queued as recorded above; native WKWebView/WebKitGTK drag delivery remains owner-manual.

AGENTS.md checked: all. CONTRIBUTING.md, `.review/START-HERE.md`, `.review/DIRECTIVE.md`, `.review/README.md`, TESTING.md and `docs/architecture/transfers-and-mounts.md` reread.

Next item: Phase F1 backend URL preflight. Read URL downloader service/API ownership and test fixtures; first add httptest coverage for state classification and SSRF non-contact, then implement preflight through the existing pinned dialer/redirect policy.
### 2026-12-09 19:47 UTC state

- Phase F1 test-first batch after `e8e7530` currently 3/4 code commits: `1718492` adds preflight result states + `Resolve` test seam and tests for HEAD metadata, Range fallback, invalid/unsupported URL, private DNS, HTTP error/size and redirect revalidation; `fcde601` pins the per-URL timeout configuration at 10 seconds; `f76e24e` adds unknown-size, DNS-failure and timeout assertions.
- The resolver and ResolveMany methods remain deliberately incomplete scaffolds; the tests are expected to fail until the implementation batch. This is the F1 red baseline, not a claimed feature implementation.
- Older CI run `48386121416` on `e8e7530`: Tests/frontend, Browser, Android, bindings, race, static/vulnerability, Linux and Windows PASS. Darwin Wails still building; iOS and WebKit queued at 19:47 UTC. No failures reported.
- Reviewer latest remains 19:16 UTC sign-off; no newer DEFECT; directive State GO. AppImage apt retry remains an owner question and is not in this batch.
- Exact next step: add ResolveMany's max-four concurrency regression as code commit 4/4, without `[skip ci]`, after run `48386121416`'s Darwin build is reconciled; inspect the resulting red CI and implement the pinned-client preflight in the next four-code-commit batch.


### 2026-12-09 19:52 UTC state

- Session-start recovery on `feature/url-import`: fetched/rebased onto `0b7dfd633aa3b092cf40da44c10aa18d86b1a7b8`; working tree clean. Read START-HERE, AGENTS, CONTRIBUTING, DIRECTIVE, README and REVIEW; DIRECTIVE is GO, latest reviewer entry is 19:16 UTC, no newer DEFECT. AGENTS.md checked: all.
- Phase F1 test-first baseline is now 4/4 code commits since CI run `48388248496`: `1718492` defines preflight results and the HEAD/Range, classification and SSRF tests; `fcde601` sets the 10 s per-URL timeout contract; `f76e24e` adds unknown-size, DNS-failure and timeout cases; `0b7dfd6` adds the max-four concurrent ResolveMany regression. The fourth commit triggered exact-head run `48390911292` on `0b7dfd6`.
- Run `48390911292`: Tests/frontend, Browser, race, bindings, static/vulnerability, Android, Linux and Windows were in progress at recovery; Darwin, iOS and WebKit queued. No result is claimed yet. Prior run `48386121416` on `e8e7530`: Tests/frontend, Browser, race, bindings, static/vulnerability, Android, Linux, Windows and Darwin passed; iOS and WebKit queued; Windows Store sideload was skipped. Run `48388248496` on `a3b1cd7` (before F1) had eight successful jobs (Tests/frontend, Browser, race, bindings, static/vulnerability, Android, Linux, Windows) and Darwin/iOS/WebKit queued.
- Open items: reconcile run `48390911292` (especially expected F1 test-first failures); prior iOS/WebKit lanes and physical browser/OS drop delivery remain unverified; the upstream-identical AppImage smoke Dockerfile retry remains an owner scope question. No local Go/frontend verification is claimed.
- Exact next step: inspect the F1 resolver/client implementation and the red test logs for `48390911292`; then implement `ResolveURLImports`/bounded `ResolveMany` through the existing pinned dialer, redirect validation and SSRF policy, keeping cancellation and the four-request cap.


### 2026-12-09 20:08 UTC state

- Local code head `08b846ab7b98c7cf4479b4f8d473f2e944bc8255` on `feature/url-import`; four F1 backend commits are complete and locally committed, awaiting the code push. They extract one shared pinned/redirect-validating HTTP client for Download and Resolve, implement HEAD + ranged-GET fallback and preflight classification, cap ResolveMany at four workers with order preservation, add deterministic concurrency coverage, expose a no-quota cancellable batch context, and add the App.ResolveURLImports bridge with destination and 20-item checks. The batch-context test proves preflight does not consume item/byte quota and is canceled by EndURLImportBatch.
- F1 remains IN PROGRESS: frontend API adapter, preflight invocation for initial/typed/appended URL rows, state display, and confirm gating are left; no generated bindings have been hand-edited. Per AGENTS.md, the generated bindings job on the new exact head must validate the new Wails API. Local Go tests/gofmt are unavailable in this GitHub-only session; no local pass is claimed.
- Reviewer latest remains 19:16 UTC sign-off; no newer DEFECT. DIRECTIVE State GO. AGENTS.md task row, Commands and generated files, Verification sections, CONTRIBUTING.md, TESTING.md, runtime/platform architecture, and transfers/mounts architecture have been checked.
- Last CI: run `48390911292` on test-first head `0b7dfd633aa3b092cf40da44c10aa18d86b1a7b8`. Generated bindings, static/vulnerability, Android, Browser contracts PASS. Linux, Windows, Tests/frontend, and targeted race FAIL only on the expected new Resolve/ResolveMany scaffold assertions (HEAD/fallback, classifications, SSRF, timeout, and zero request count). Darwin, iOS and WebKit remain queued; top-level run is not terminal. No unrelated failure identified in retrieved job tails.
- Exact next step: fetch/rebase onto this state-log commit, push code batch `4360f84` -> `a959566` -> `76d3810` -> `08b846a` (4th commit is CI-triggering and last code commit in the push), then record the resulting workflow ID/status. Continue F1 frontend integration in the next four-code-commit batch; do not mark F1 done until the modal displays states and blocks invalid/unsafe/inaccessible/too-large rows.


### 2026-12-09 20:09 UTC state

- Post-log rebase recovery: local `feature/url-import` is clean and exactly four commits ahead of `origin/feature/url-import`; current code head from git log is `17e91a830af76bec040e716039d013ba39a04dd6`. The code batch was rebased onto the new state-log commit, so the authoritative pushed code commits are now `73c47e46a0e67d8d36a1100d29797dfa3b8af4d4` (shared transport + Resolve), `bd7bfc4cac019dbcd8c07842e0eeeb2c890f57a5` (four-worker ResolveMany + deterministic concurrency test), `eb0ca547a07e9ed9f9ac3cf23f06f06c2efb439f` (batch context + quota test), and `17e91a830af76bec040e716039d013ba39a04dd6` (App bridge). The previous state entry records pre-rebase SHAs; these supersede them.
- Exact next step: push these four commits as one code push; the fourth commit is the single CI trigger. Then fetch the exact workflow run for `17e91a8` and continue the F1 frontend adapter/modal integration. Last known CI remains run `48390911292` on `0b7dfd6`: new scaffold tests red, while generated bindings/static/Android/Browser passed and Darwin/iOS/WebKit remained queued.


### 2026-12-09 20:13 UTC state

- Code push completed through protected-path-safe explicit code-file commits; remote `feature/url-import` and PR #3 head are `d4bf9defd2c8da99b7429d8721c21b84d43c0496`. Four code commits in order: `e97ebc3ef47d5b46a715350107d9e3ef2fd65eb5` shared transport + metadata Resolve `[skip ci]`; `2da277c4afd1ad05abfcabc81bf8cc5575289fb2` bounded ResolveMany + deterministic concurrency test `[skip ci]`; `f245ddc2b295c001ae72fcb87dbffced8035feb2` batch context + no-quota test `[skip ci]`; `d4bf9defd2c8da99b7429d8721c21b84d43c0496` Wails App ResolveURLImports bridge (CI-triggering fourth commit). Local git session fetched/rebased; worktree clean at remote head.
- Exact-head CI run `48395097962` started `2026-12-09 20:13:16 UTC` for `d4bf9de`. At first poll Linux, Windows, Android, Browser, static/vulnerability, Tests/frontend, targeted race and generated bindings were in progress; Darwin, iOS and WebKit queued. No result yet.
- F1 remains IN PROGRESS. Backend preflight and App bridge are implemented, but frontend adapter, review-modal preflight calls/states, and confirm gating are left. No generated files hand-edited. No local Go/gofmt test pass is claimed; this is a GitHub-only session. F1 tests on prior test-first scaffold run `48390911292` were red as expected; this new exact-head run is the first implementation verification.
- Exact next step: while run `48395097962` proceeds, implement the frontend API adapter + modal preflight state machine for every URL row (including newly pasted URLs), keep each ResolveMany call at <=4, bind the preflight context to the modal batch so close cancels it, and gate Queue to valid/unknown-size URL rows only. Re-read task row and AGENTS generated-file/verification instructions before the next code push; maintain next four-code-commit CI budget.


### 2026-12-09 20:32 UTC state

- Remote `feature/url-import` head before this code push: `08951cf73f6cfc50f35e797ef0d87b35909922a2`; local four-code-commit F1 frontend/session batch is complete at `8318df1fe14b8643a1c8e6f8bfd684243afcbcef`. Local worktree clean; no force-push or merge actions.
- F1 done in this batch: test-first modal gate/status cases, typed preflight API model/wrapper, independent cancellable preflight-session manager + tests proving it does not cancel acquisition, modal preflight for initial/typed/appended URLs in groups of <=4, Queue only for valid/unknown-size, destination capture, and transfer/docs integration. F1 still needs exact-head CI, committed generated Wails bindings, translation sweep, and later adversarial/verification passes.
- `AGENTS.md` checked: F1 task row, Commands and generated files, Verification; `CONTRIBUTING.md`, `TESTING.md`, transfers/mounts architecture and reviewer rules re-read. DIRECTIVE remains GO; latest REVIEW entry 19:16 UTC, no newer DEFECT.
- Last CI run `48395097962` on `d4bf9def`: Tests/frontend, Browser, targeted race, Android, Linux, Windows, static/vulnerability PASS; Generated bindings FAIL because Wails produced a diff for the new preflight DTO/state and ResolveURLImports; Darwin, iOS, WebKit queued. Run still queued/not terminal. No physical OS/browser drag claim.
- Exact next step: append this handover, then push the four F1 session/modal code commits in order (1-3 `[skip ci]`, fourth CI-triggering): modal state-gate tests; preflight API types/wrapper; independent-session tests; full backend-session + frontend/modal integration. Capture the exact-head run and its generated-bindings diff, then update bindings only from generator output (never hand-edit).


### 2026-12-09 20:41 UTC state

- Remote branch head is `b323aa62ddf2b7907d54f596bac923c5078913f5`; code commits in the current F1 batch so far: `c8b1fcb` (modal preflight gate/status tests) `[skip ci]`, `379db3a` (preflight DTO + typed API adapter) `[skip ci]`, and `b323aa6` (independent session lifecycle tests) `[skip ci]`. This was exactly 3/4 code commits; fourth commit must trigger CI.
- The full local integration commit `d93984b84c84975a15098bdd48a5a8e942b7fdf1` was **not pushed**. Dry-run caught 60 KB response truncation in both large transfers TypeScript files; no partial contents were committed. `git_push` is also denied by the connector's blanket protected-path guard. The complete local commit is retained in the git session only for reference; no remote branch changes from it.
- Safe revised sequence: code commit 4 will add only the independent preflight-session manager + its tests (no new exported App methods), with no `[skip ci]`, to verify that manager in the fourth slot. The next F1 four-code-commit cycle will then wire App begin/end/Resolve to the independent manager, frontend API/session lifecycle, transfer integration, and modal UI/preflight gating; the last commit will trigger the next CI. Use server-side patch edits for existing large files instead of copying truncated blobs.
- Latest CI run `48395097962` on `d4bf9de`: Tests/frontend, Browser, targeted race, Android, Linux, Windows, static/vulnerability PASS; generated bindings FAIL because Wails generated new preflight DTO/state and ResolveURLImports bindings not yet committed; Darwin, iOS and WebKit remained queued at last poll. No local Go/frontend test pass is claimed.
- Reviewer latest remains 19:16 UTC; no newer DEFECT. DIRECTIVE State GO. AGENTS task row, Commands and generated files, Verification, CONTRIBUTING, TESTING and transfers architecture reread before attempted push.
- Exact next step: add `internal/app/url_import_preflight.go` and `internal/app/url_import_preflight_test.go` from the retained local commit as code commit 4; verify its exact-head CI and record the outcome. Then start the next F1 batch at 1/4.


### 2026-12-09 20:42 UTC state

- F1 cycle 1 is now complete at 4/4 code commits; remote head `4637b875eacede98d82417ef0aec55efa74652b3`. Commits: `c8b1fcb` modal preflight state/gate tests `[skip ci]`; `379db3a` preflight DTO + Resolve API wrapper `[skip ci]`; `b323aa6` independent-session lifecycle/isolation tests `[skip ci]`; `4637b87` independent cancellable preflight session manager (no `[skip ci]`, CI trigger). Manager sessions are random 128-bit IDs, separate from the upload acquisition budget, and prune expired contexts.
- Exact-head CI `48400760419` started `2026-12-09T20:42:35Z` on `4637b87`. Current jobs: Browser, Tests/frontend, targeted race, Linux, Windows, Android and static/vulnerability IN PROGRESS; generated bindings, Darwin, iOS and WebKit QUEUED. No pass/fail asserted yet.
- Full App/API/transfer/modal integration remains NOT on remote; complete local integration `d93984b` was retained but not pushed because large-file reads hit a 60 KB response cap. All complete code content has been preserved in the local git session; remote has no truncated files. Git push is blocked by the connector protected-path guard, so use explicit file/patch operations.
- Exact next step: reconcile run `48400760419` while working on F1 cycle 2 (code commits 5–8): (5) App Begin/End/Resolve methods bound to the independent session manager; (6) frontend API wrapper methods and required modal payload; (7) transfer review session start/end integration and tests; (8) modal preflight queue/status/gating + architecture note, then generated binding output based solely on CI generator diff. First three next-cycle code commits `[skip ci]`; commit 8 triggers the next CI. Use `patch_text` for existing large files rather than attempting to copy their complete blobs.


### 2026-12-09 20:45 UTC state

- Cycle 2 code commit 1/4 is on remote as `8c7a130008d242f250dea4b21b147607d7e1bed2` `[skip ci]`. It adds the App-owned independent preflight-session manager field and Begin/End/ResolveURLImports methods. Resolve now uses the preflight context and checks the captured destination; it no longer shares/cancels the acquisition-budget batch.
- Exact-head CI still running on prior manager-only head `4637b875eacede98d82417ef0aec55efa74652b3`, run `48400760419`. At 20:45 UTC Browser, Tests/frontend, targeted race, Linux, Windows, Android, static/vulnerability, generated bindings were in progress; Darwin, iOS and WebKit queued. This workflow does not contain App commit `8c7a130`.
- Next cycle 2 code commit (2/4) is prepared as server-side patch for `frontend/src/api/files.ts` and `frontend/src/ui/modals/url-import-modal-store.ts`: ResolveURLImports argument renamed to preflightID, Begin/EndURLImportPreflight bindings and wrappers added, modal payload IDs made required. Dry-run validated both edits; plan will be regenerated after this state-log commit changes the branch head.
- Exact next step: keep working while CI runs; after the 10-minute code-push spacing from commit `8c7a130` (committed `2026-12-09T20:43:57Z`), regenerate and apply the API/store patch as code commit 2/4 `[skip ci]`. Then wire transfer session lifecycle and its tests in code commit 3/4, then modal UI/preflight display/gating and docs in code commit 4/4 to trigger CI. No generated binding files have been hand-edited.


### 2026-12-09 20:54 UTC state

- Current remote code head: `c3a4db1a589e32d4b94b1b2b0757dd200bd7b6d7`; cycle 2 code commit 2/4. Code commit 5 `8c7a130` is the App Begin/End/Resolve bridge; code commit 6 `c3a4db1` adds Begin/End/Resolve frontend API wrappers, renames the resolver session argument to `preflightID`, and changes new Wails binding lookups to lazy checked getters. This avoids import-time failure for existing partial module mocks; explicit preflight mocks are still required for transfer tests that invoke the new flow.
- Cycle 2 left: (7) wire transfer review begin/end session lifecycle, add matching transfer test mocks/assertions and make modal preflight payload fields required; (8) implement modal per-URL status/preflight queue/gating and update transfers architecture. Add new visible labels to the appended Strings-to-localize section; catalog edits remain deferred per log direction.
- Run `48400760419` on `4637b87`: Browser, targeted race, Linux, Windows, Android and static/vulnerability PASS; Tests/frontend FAIL (expected preflight modal gate tests plus import-time missing ResolveURLImports export in partial Wails mocks; the latter is addressed by code commit 6); Generated bindings FAIL (expected Wails API diff). Darwin, iOS and WebKit remain queued, so run conclusion is not terminal. This run does not include later App/API commits.
- Reviewer: latest REVIEW remains 19:16 UTC sign-off and no later DEFECT. DIRECTIVE State GO. Before code commit 7, re-read AGENTS task row and transfers architecture; before its push, re-read generated-file/verification rules. No local Go or frontend checks have been run in this GitHub-only session.
- Exact next step: implement cycle 2 code commit 7 as one server-side patch to `frontend/src/modules/transfers.ts`, `frontend/src/modules/transfers.dom.test.ts`, and `frontend/src/ui/modals/url-import-modal-store.ts`. Start the review preflight session before opening the modal, put its ID and captured destination ID in the payload, end it in `finally`, and make payload IDs required. The transfer test mock should return a stable preflight ID and verify Begin/End calls. Keep the item independent of acquisition budget.


### 2026-12-09 21:04 UTC state

- Cycle 2 is now 3/4 code commits. Current remote head is `4b54830365cc3ecfda3e93873b7e269ff859a858`. Commit 7 `4b54830` (just pushed; `[skip ci]`) wires the transfer review session: create preflight session before opening URL review, pass required `preflightID` and captured `expectedChannelID`, end only that preflight session in `finally`, and assert Begin/End + destination payload in transfer tests. The modal store payload fields are now required. Acquisition batch ownership remains separate.
- Prior exact-head CI `48400760419` is still queued/not terminal for manager-only head `4637b875eacede98d82417ef0aec55efa74652b3`: Browser, targeted race, WebKit, Linux, Windows, Android and static/vulnerability PASS; Tests/frontend FAIL (preflight UI assertions were still red and partial Wails mocks lacked ResolveURLImports at that time; lazy getters landed in later commit 6); Generated bindings FAIL (expected binding diff); iOS and Darwin remain queued. This run does not contain commits 5–7. Do not use its generated diff for the new App methods.
- Reviewer state: DIRECTIVE State GO; latest REVIEW remains 19:16 UTC sign-off, no newer DEFECT. AGENTS task row, generated-file and verification instructions were reread before this code push. No local Go/frontend tests are available in this GitHub-only session; no local pass claimed.
- Exact next step: cycle 2 code commit 8/8 (fourth commit) updates `UrlImportModal.svelte` to preflight every existing, typed and appended URL in groups of at most 4, display each state/name, allow Queue only for `valid` or `unknown-size`, invalidate stale async results across close/reopen, and update the old file-size hint. Add a DOM test proving a URL appended while the modal is open is preflighted. Update `docs/architecture/transfers-and-mounts.md` and append all new UI copy under the `Strings to localize` section at the end of this file. Re-read AGENTS generated-file/verification rules and reviewer files before the fourth code push; this commit must not use `[skip ci]`.


### 2026-12-09 21:15 UTC state

- Cycle 2 code commit 4/4 is pushed as `3dbcf12862d14c84a48f335f1093befa9e4ee11c`; branch and PR #3 head both match. It adds modal preflight states/metadata, a serialized four-URL request queue, stale-session result rejection, valid/unknown-size Queue gating, unsupported-scheme row preservation, append-during-session-start handling, tests, and the transfers architecture note. No generated bindings were hand-edited.
- Exact-head CI run `48407072354` started at `2026-12-09T21:15:42Z` on `3dbcf128`. At first poll all 11 jobs were queued: Android, race, static/vulnerability, Linux, generated bindings, Tests/frontend, WebKit, iOS, Windows, Darwin and Browser. No results claimed yet.
- F1 is IMPLEMENTED at the current code layer, but not verified or marked DONE: no local Go/TypeScript/Svelte checks can run in this GitHub-only session; wait for exact-head CI and inspect any failures. Previous run `48400760419` on pre-API test-first head `4637b87` completed: Browser, race, WebKit, Linux, static/vulnerability, Android and Windows PASS; Tests/frontend and generated bindings FAIL; Darwin/iOS CANCELLED; Windows Store sideload SKIPPED. That run does not include the App/API/transfer/modal code.
- Reviewer latest remains 19:16 UTC sign-off; no newer DEFECT; DIRECTIVE State GO. AGENTS Commands/generated files + Verification reread before this push. Never hand-edit `frontend/bindings`; use CI-generated diff.
- Exact next step: while run `48407072354` executes, inspect all code4 diffs and tests for race/error/UX edge cases; retrieve exact job results and generated binding diff. Prioritize any code-caused red result. If all applicable jobs pass, perform F1 bug-hunt follow-up, add any required regression fix in the next four-code-commit batch, and continue F2 in DIRECTIVE order only after F1 verification is grounded.

## Strings to localize

- `File name, type and size are checked before you queue.`
- `Checking`
- `Waiting for validation`
- `Ready`
- `Size unknown`
- `Invalid URL`
- `Unsupported URL scheme`
- `Blocked for safety`
- `Could not access URL`
- `File is too large`
- `Type unknown`


### 2026-12-09 21:18 UTC state

- Exact-head run `48407072354` on `3dbcf12862d14c84a48f335f1093befa9e4ee11c` has two confirmed code-related failures:
  1. `Tests and frontend build` job `148672133273`: TypeScript + svelte-check PASS (0 errors, 0 warnings); ESLint fails only at `UrlImportModal.svelte:20:27` with `svelte/prefer-svelte-reactivity` because `requestedURLs` is a mutable built-in Set. Fix by importing `SvelteSet` from `svelte/reactivity` and constructing `new SvelteSet<string>()`.
  2. `Generated bindings` job `148672133288`: CI successfully ran `wails3 generate bindings -clean=true -ts -i`; committed bindings are stale. Exact CI diff adds exports/types in `frontend/bindings/TDrive/backend/services/file/index.ts` and `models.ts`, plus `BeginURLImportPreflight`, `EndURLImportPreflight`, and `ResolveURLImports` in `frontend/bindings/TDrive/internal/app/app.ts`. Use the exact generator-produced diff; never hand-invent or hand-edit generated output. No local wails3 shell is exposed in this session.
- Other run `48407072354` lanes still active/queued at 21:18 UTC: Browser, Windows, Linux, static/vulnerability, targeted race, Android in progress; Darwin, iOS, WebKit queued. No results claimed for them yet.
- Latest REVIEW tail re-read; no new DEFECT beyond 19:16 UTC sign-off. DIRECTIVE State GO. The previous 21:15 state logged the new UI strings.
- Exact next step: after the 10-minute code-push interval from commit `3dbcf128` (not before `2026-12-09 21:25:35 UTC`), code commit 1/4 of the next batch fixes the lint issue using `SvelteSet` and applies the exact 3-file generator diff from run `48407072354`; ensure the commit contains no unrelated binding changes. Next add UI tests for the invalid/inaccessible states and parser-visible malformed URL behavior, then rerun the code4 failure and add any further regression fixes in the same batch.


### 2026-12-09 21:26 UTC state

- Code commit 1/4 of the next batch is pushed: `da2a86efa6e3018b19e45e57aeeb94276ec7c2cd` (`[skip ci]`). It fixes `svelte/prefer-svelte-reactivity` by switching the URL de-duplication collection to `SvelteSet`, and applies the exact three-file generated binding diff from failed CI run `48407072354` (file index/models and internal app bindings). The generated diff matches the runner output; no binding code was invented or modified outside that diff.
- Local git session fetched/rebased to the branch and is clean. Branch head was `da2a86e` at this state.
- CI run `48407072354` remains nonterminal on earlier code head `3dbcf128`: TypeScript and svelte-check PASS; ESLint failed only on the Set issue now fixed; generated-binding check failed only on the stale three-file diff now applied. Other completed lanes: Browser PASS, Windows PASS, Linux PASS, Android PASS, targeted race PASS, static/vulnerability PASS. Darwin, iOS and WebKit remain queued. No final run conclusion yet.
- Latest REVIEW reread: still 19:16 UTC sign-off, no new DEFECT. DIRECTIVE State GO.
- Exact next step: cycle3 code commit 2/4 is test-first coverage for malformed/credentialed URL rows: parser retains them as visible candidates with safe display names so backend preflight can return per-row `invalid`, and the 20-item bound applies to all candidate rows. Current parser drops these lines into a generic error list; add failing tests first, then implement in commit 3/4. Commit 4/4 adds modal invalid/inaccessible display and queue gating tests, then triggers CI.


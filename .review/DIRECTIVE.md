# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-08 12:17 UTC (supersedes 12:04; adds REVIEW.md "Check 12:17" F1-F4 below)

## From REVIEW.md "Check 12:17 UTC" (do these first, then go on to U1)
- F1: append a correction for the two `13:00 UTC` entries (real push time 12:15 UTC); real clock times from now on.
- F3: browser drag-and-drop must save an image/video from a web page: the 5-step payload order in REVIEW.md, plus `### Drop delivery <UTC>` (does WebView2 / WKWebView / WebKitGTK still get HTML5 `drop` events with `EnableFileDrop: true`, with file:line from Wails beta.22). This changes U3's design; U1 can start meanwhile.
- F2: `### Research delta <UTC>` after reading the research files directly (not code search). Not a blocker for U1.
- F4: item ID first in every commit message.

Read `.review/README.md` first: the rules there (workflow, CI budget, heartbeat, no status words in commit messages, owner-only merge) apply to every item below.

## Feature (owner: Deepesh)
Add files to TDrive **without saving them to a folder first**:
1. **Import from URL:** paste one or more links to files or videos (example: `https://video.twimg.com/amplify_video/2124577617148030976/vid/avc1/720x898/TAYkfCibgRm7FmDJ.mp4`); TDrive downloads each to private staging and uploads it through the existing upload pipeline.
2. **Browser drag-and-drop:** dragging an image or video from a web browser onto TDrive saves it to TDrive. If the drag carries file bytes, stage them; if it carries only a link, treat it as a URL import (item 1).
3. **Paste:** Ctrl+V / Cmd+V of a copied image or file on the import surface.

Research to start from (rough, explicitly needs revision; checked against upstream `fc01ebf3` on 2026-11-24, not this branch): `silicon-valley-mafia/public-shed-1`, folder `jeetrex17/TDrive/Issues/Proposals/URL-Import/` (00-master-proposal, 01-architecture, 02-workflow, 03-research-and-codebase-baseline, 04-security-and-reliability, 05-roadmap, 06-decisions, 07-verification-matrix, `phase-issues/01`, `02` and `06-browser-file-intake-drag-drop-clipboard`) and `jeetrex17/TDrive/Issues/Community-2026-11-24/01-url-import.md`.

**In scope for this PR:** research phases 1 (one direct HTTP/HTTPS URL), 2 (several URLs + queue) and 06 (browser drag-and-drop + paste).
**Not in this PR:** yt-dlp / X / YouTube page resolution (phase 3), aria2c and resumable acquisition (phase 4), FFmpeg and format picking (phase 5), cookies or logins, Telegram-channel link monitoring, browser extensions.

## Queue (in order)
0. **Baseline (no code).** This branch starts at master `d1f8b257`, not the research's `fc01ebf3`. In AGENT-LOG `### Baseline <UTC>`, re-check every path the research names (upload service, upload failures, app.go, transfers.ts, upload-queue.ts, files.ts, transfers-and-mounts.md, updater/download.go, upload-queue e2e) with file:line, and list what changed or moved.
1. **D - design (no code).** `### Design <UTC>` in AGENT-LOG, then continue with U1 without waiting unless something below is a QUESTION. Cover, with file:line for every hook point:
   - Entry points in the UI (where Import from URL lives; where the drop zone is; how it looks while dragging).
   - Data flow: resolve -> acquire (to private staging) -> existing upload API. Which existing upload call takes a staged path; who deletes the staged file and when (success, failure, cancel, app quit, crash -> startup sweep).
   - Staging location: use the app's existing temp/scratch area on master (name it). PR #2 may later move it; don't depend on PR #2.
   - **What the Wails runtime on this branch actually delivers for a drop:** native OS file-drop paths, HTML5 `DataTransfer.files`, `text/uri-list`, or several. Find it in the Wails version pinned in go.mod and in existing frontend drop code, with file:line. Browser-to-app drags differ by OS and browser (a Chrome image may arrive as a file, a URL, or both; a `blob:` URL can't be fetched from the backend). List each case and what TDrive will do.
   - How File/Blob bytes cross from the webview to Go without one big base64 string: chunked bridge calls with a fixed chunk size, or a native file path when the OS gives one.
   - Security: http/https only; block loopback, private, link-local, CGNAT, multicast and cloud-metadata addresses, checked at **dial time** on the resolved IP (DNS rebinding) and again on every redirect; at most 5 redirects; connect / header / idle timeouts; byte cap from Content-Length and while streaming; filename from Content-Disposition or the URL path, sanitised (no path parts, reserved Windows names, length cap); MIME and names are hints only; never log full signed URLs (strip query strings in logs).
   - Limits with numbers: max URLs per batch, max items per drop, per-file and per-batch byte caps, concurrent downloads (global and per host), staging disk headroom (refuse when free space is too low).
   - Memory: fixed buffer sizes for download and the bridge; nothing holds a whole file in RAM.
   - Activity states: resolving, downloading, ready to upload, uploading, done, failed, cancelled; how cancel works in each.
2. **U1 - one direct URL, end to end:** Go HTTP fetcher with the security rules above, streaming to staging, then the existing upload path with the chosen destination and encryption; Activity progress; cancel; cleanup; clear errors (not found, too large, blocked address, not a file, timeout). Tests: an httptest server for success, redirect chains (allowed + into a blocked address), oversize by header and by stream, slow server timeout, Content-Disposition names incl. hostile ones, and a dial-time block test with a fake resolver.
3. **U2 - several URLs:** paste many (one per line), a review list (name, size if known, remove item), then the queue; global + per-host concurrency limits; duplicates; partial failure leaves the others running. Tests for each.
4. **U3 - browser drag-and-drop + paste:** drop zone with drag-active and "can't import this" feedback; file bytes -> staged via the chunked bridge or native path; link-only drops -> U1/U2; paste handled only on the focused import surface (ordinary text paste elsewhere unchanged); limits enforced in Go, not just in the UI; object URLs revoked. Tests: Vitest for payload classification (files, uri-list, plain text URL, plain text non-URL, blob: URL, empty, too many items) and Go tests for the chunked staging (order, cancel mid-transfer, size cap, cleanup).
5. **T - translations:** everything on `## Strings to localize`, in every catalog the repo has, same keys everywhere, UTF-8-safe; English fallback where unknown, listed as `untranslated`.
6. **Sweep:** bug-hunt across U1-U3 together (cancel during staging, app quit mid-download, two imports of the same URL, logout during import, disk full).
7. **Wrap-up:** `docs/architecture/url-import.md` (what shipped, limits, what is not supported), manual test steps per OS (PASS / FAIL / BLOCKED), proposed PR-body text in AGENT-LOG. Then `## READY FOR REVIEWER <UTC> <SHA>` and heartbeat-only.

## Merge and status words: owner only
- Never merge, squash, close, approve, retarget or mark this or any PR ready for review. Merging is Deepesh's decision alone.
- Your commit messages stay factual; status words go in AGENT-LOG only.

Standing gates: see README. Not now: phases 3, 4 and 5 of the research.

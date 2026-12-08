# Recovered append records for .review/AGENT-LOG.md

This companion file preserves the post-checkpoint records appended after the complete .review/AGENT-LOG.md snapshot at commit 5394bfb7fc7a6338c43797e0842ed123ba7ebf6. The main log is restored byte-for-byte from that complete blob; these later entries were recovered from their original commit diffs.

## Telegram multipart upload buffer admission — 2026-12-08 20:19 UTC

- Added an up-front reservation in `Gotd.sendFileWithThumbnail` before constructing or starting gotd's uploader. The reservation remains held through document upload and any optional thumbnail upload, and is released on every return path.
- Based on pinned `github.com/gotd/td v0.145.1`, the conservative big/unknown-size estimate is 13 MiB per upload (8 threads, 512 KiB maximum parts, worker/queue/producer buffers, ResetN scratch and per-RPC serialization); small uploads use 1.5 MiB. Concurrent sends contend on the shared process budget; the existing part semaphore remains an independent RPC concurrency cap.
- Tests added: `TestUploadPartWorkingSetBytesAccountsForGotdBuffers`, `TestSendFileRejectsBeforeUploaderWhenPartWorkingSetCannotFit`, `TestSendFileWaitsForPartWorkingSetAndCancelsWithoutLeak`, and `TestReserveUploadPartWorkingSetReleasesAfterUse`. Authored but not locally executed because the available Go toolchain was 1.23.2; the repo requires Go 1.26.11. Commit `ee31e72`, code commit 2 after run 311.

## Run 311 closeout and macOS ImageIO preview correction

- Run [48142270317](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48142270317), head `eb6d3d9260caed52b71a2c49c0a614205b373792`, concluded failure. Tests/frontend, targeted race, static analysis, generated bindings, browser contracts, Android, Wails Linux, Wails Windows and iOS succeeded. Wails Darwin failed; WebKit was cancelled; Windows Store was skipped.
- Darwin failure: `TestOpenImageSamples50MegapixelJPEG` reached `thumbnail.GenerateLocal` and was refused with `ErrMemoryBudgetExceeded`; ImageIO samples JPEG/HEIC/HEIF during decode, while the Go estimate reserved the full 50 MP RGBA surface (201,326,592 bytes).
- Commit `1ab758c7` (`fix: account for ImageIO sampled decode working set`) passes sampled-format metadata into `GenerateLocal`. The bounded estimate is three 1200x1600 RGBA surfaces plus 16 MiB encoder/copy allowance = 39,817,216 bytes, fitting the 64 MiB regression-test budget. Other codecs retain full-raster admission. Added `TestSampledNativePixelReservationUsesBoundedImageIOSurfaces` and Apple-only `TestNativeImageDimensionsReportsJPEGDecodeSampling`; the existing 50 MP test remains unchanged. Validation was pending CI; no local test/gofmt pass was claimed.

## CI regression fix: upload error redeclaration — 2026-12-08T20:54:21.561Z

- Run `48157775420` found `err` redeclared in `backend/tgclient/gotd.go:333` after the reservation call already introduced it.
- Commit `0a9574837946841f8b8dd71fc92855b70558aef4` removed only the redundant `var err error`; the function-scoped variable is reused. No behavior or reservation lifetime changed. The run tested the parent and does not verify the fix; no local Go tests were run.

## Linux GVFS mount-path display regression: DONE 2026-12-08T21:09:46.145Z

- Run `48159078979` exposed `TestAppMountDrivePinsResolvedActiveDrive`: ordinary `/safe/mount` was replaced with its label by broad Linux absolute-path redaction.
- Narrowed masking to GVFS roots; ordinary absolute paths remain visible. Cache validation still reads the raw controller status. Existing `TestAppMountDrivePinsResolvedActiveDrive` and `TestMountViewKeepsLinuxGVFSPathInternal` remain unchanged; new tests cover canonical/legacy roots, Unicode descendants, siblings, relative paths and traversal.
- Code commits: `18ea66c3` (initial narrow fix), `6d47ea18` (import correction), `dd163ae4` (formatting), `56d6749b` (boundary tests). The first three used `[skip ci]`; the fourth triggered run 318.
- Run 316 passed Android, browser contracts, Windows, generated bindings, static analysis and Linux Wails; Tests/frontend and targeted race failed on the mount-path regression; Darwin, iOS, WebKit and Windows Store were cancelled/not run.
- Bug hunt covered empty/relative paths, normal `/safe/mount`, non-GVFS `/run/user` paths, numeric UID boundaries, siblings, legacy `.gvfs`, Unicode/long descendants, traversal, OS gating and cache-validator callers. No further finding in that focused sweep.

## Run 318 final outcome — 2026-12-08T21:19:50.153Z

- Run `48161838268` on head `56d6749b2703721e33d418634eb1580f23c165b9` ended cancelled after branch advancement. Generated bindings succeeded; Tests/frontend, static analysis, Linux Wails, browser contracts, Windows Wails, targeted race, Android, Darwin, iOS, WebKit and Windows Store were cancelled/not run. It did not verify the GVFS fix.
- The earlier run-268 queue item is already recorded in the complete log: iOS and WebKit were cancelled; executed jobs succeeded; Windows Store was skipped. Phase B translations are complete and must not be repeated.

## Owner cadence instruction — 2026-12-08 22:00 UTC

- Commit at least once every 10 minutes while GO. At most one CI-triggering code commit per 10-minute window; batch fixes. Never hide code changes under `[skip ci]`. Reviewer communication remains exclusively through append-only Markdown files in the PR.

# PR #3 spec verification matrix (reviewer-owned; agent updates the Status/Evidence columns)

Spec: `silicon-valley-mafia/public-shed-1` -> `jeetrex17/TDrive/Issues/Proposals/URL-Import/`. In scope for this PR: `phase-issues/01-direct-http-url-import.md`, `phase-issues/02-multiple-urls-and-queue-integration.md`, `phase-issues/06-browser-file-intake-drag-drop-clipboard.md`, `04-security-and-reliability.md`, `07-verification-matrix.md`, and the phase 1/2/6 parts of `00`, `01`, `02`, `06`. Out of scope: phases 3/4/5, cookies/logins, `retry-recovery/`.

Audit: reviewer, 2026-12-09 09:20 UTC, code pinned at `ab296ed`. Read the spec files yourself before closing a row - this table quotes them in short form only.

**Status:** T = implemented + tested (a test that FAILS without the code) | U = implemented, no test | P = partial | M = missing | C = contradicts the spec | D = owner decision recorded (write the decision + date in AGENT-LOG and here).

**Rule for this PR:** before `## READY FOR REVIEWER`, every row must be **T** or **D**. U/P/M/C rows are work items. When you close a row, change Status and put the code `file:line` + test name in Evidence, in the same commit as the code.

File keys: UD = `backend/services/file/url_download.go`, UDT = its `_test.go`, APP = `internal/app/app.go`, BFI = `internal/app/browser_file_import.go`, BUD = `internal/app/url_import_budget.go`, TR = `frontend/src/modules/transfers.ts`, TRT = `transfers.dom.test.ts`, DO = `drop-overlay.ts`, DP = `drop-payload.ts`.

## Requirements

| ID | Requirement (short) | Spec | Status | Evidence | Gap / what closes it |
|---|---|---|---|---|---|
| P1-01 | one direct URL imports without manual download | ph01 | T | APP:368-439; `TestURLDownloaderStreamsAndSanitizesFilename` | full ImportURLToDriveFS path untested (P1-05) |
| P1-02 | validate + resolve filename/type/size before confirm | ph01 | M | modal: "File size appears as each download starts" | add a backend resolve/preflight (HEAD or ranged GET, same SSRF policy) shown before confirm, or D |
| P1-03 | user confirms destination + encryption | ph01 | P | TR:1232-1240 | modal does not show destination folder or encryption state |
| P1-04 | private temporary seekable storage | ph01 | T | UD:210-227 | - |
| P1-05 | no second Telegram uploader | ph01 | U | APP:437 | Go test: fake file service, assert UploadWithFailuresNamed gets stage path / parent / encrypt / name |
| P1-06 | Activity separates acquisition vs upload outcomes | ph01 | P | TR:1046-1073 | no Resolving/Staged/Ready states; final status generic `failed` |
| P1-07 | unsafe schemes rejected | ph01 | T | UD:336-347; `TestURLDownloaderRejectsInvalidURLs` | - |
| P1-08 | missing/false Content-Length cannot bypass cap | ph01 | T | UD:178,249-251,279 | add the VM-07 mismatch test (short body vs larger Content-Length) |
| P1-09 | streamed to disk, not memory | ph01 | U | UD:239-277 | test with a 64 MiB body and a reader that counts max buffered bytes |
| P1-10 | existing encryption path | ph01 | U | APP:437 | Go test asserting encrypt=true reaches the uploader |
| P1-11 | cancel/failure cleans or retains partials by rule | ph01 | T | UD:229-237; APP:421-435 | retain branch (`StagedSourceReferenced`) untested |
| P1-12 | tests: valid, redirects/SSRF, cancellation, disk failure, upload integration | ph01 | P | UDT: `TestURLDownloaderPreservesEncodedGzipDownloadBytes` (D-U3-4, CI run 48271435959) | missing: user cancel MID-BODY, write ENOSPC/EACCES, upload integration |
| P1-13 | Telegram outcome-unknown / projection-pending kept | ph01 | T | `url-import-outcomes.test.ts` | - |
| P2-01 | multiline / multiple URL input | ph02 | T | url-import-model.ts:59-119 | - |
| P2-02 | stable ID per URL, never keyed by filename | ph02 | P | url-import-model.ts:113 `url-${n}` | ID = position, renumbered on edit/remove; use a random/monotonic ID kept through queue + Activity |
| P2-03 | independent per-item validation + metadata | ph02 | P | syntax only | see P1-02 |
| P2-04 | review, remove AND deselect entries | ph02 | P | UrlImportModal.svelte:24-27,82-89 | deselect missing |
| P2-05 | destination + encryption captured at confirm | ph02 | T | TR:1150-1157; TRT:1517 | - |
| P2-06 | queued in the existing queue | ph02 | T | TR:1157 | - |
| P2-07 | per-item acquisition/upload progress + errors | ph02 | T | TR:1046-1098 | - |
| P2-08 | per-item and batch cancellation | ph02 | T | TR:678-705 | - |
| P2-09 | one failure does not abort others | ph02 | T | TRT "continues after one URL fails" | - |
| P2-10 | respect queue capacity, drive pause, source release | ph02 | P | APP:369 | drive switch mid-batch ends remaining items `not_sent` instead of pausing; no test |
| P2-11 | duplicate filenames stay distinct | ph02 | U | UD:210 | test: two URLs both named `a.mp4` -> two separate Activity rows + two uploads |
| P2-12 | queue-full not silently dropped | ph02 | T | TRT:1353 | - |
| P2-13 | cancel releases only that item's resources | ph02 | T | TRT:1414 | - |
| P2-14 | E2E: partial failure, duplicate names, queue capacity, active batch, drive switch | ph02 | M | no `frontend/e2e` URL spec | add `frontend/e2e/url-import.spec.ts` (Playwright, mocked backend like the other e2e specs) |
| P2-15 | batch count/size limits enforced in Go | 04 | T | BUD:12-13,84-87; UD:25,100 | - |
| P6-01 | drop target with active + unsupported feedback | ph06 | T | DO:206-222,105-121 | DO:212 title literal English (I18N-01) |
| P6-02 | `DataTransfer.files`, multiple files | ph06 | T | DP:18-30 | - |
| P6-03 | `items`, `text/uri-list`, `text/plain` | ph06 | T | DP:221-275 | - |
| P6-04 | paste only on the import surface | ph06 | T | DO:56-62,281 | - |
| P6-05 | URL text -> URL candidate; other text is not a file | ph06 | T | DP:59-86 | - |
| P6-06 | normalized item: stable ID, source kind, safe name, MIME/size hints, preview, validation state | ph06 | P | TR:728-738 | only name + size |
| P6-07 | bounded streaming/chunked bridge, not one base64 data URL | ph06 | T | BFI:118-168 | - |
| P6-08 | count / per-file / aggregate / disk limits + cancellation + staging owned by backend | ph06 | T | APP:443-498; BFI:51-109 | data-URI 32 MiB cap + image/video rule trust the renderer's `dataURI` flag (B-6) |
| P6-09 | filename/MIME untrusted; validate actual content | ph06 | P | BFI:64 | no content/signature check in Go |
| P6-10 | URL-only drops go through backend resolver + SSRF | ph06 | T | DO:102 -> TR:1172-1202 -> APP:368 | - |
| P6-11 | reuse destination, encryption, queue, Activity, uploader, source release | ph06 | T | APP:502-534 | - |
| P6-12 | user reviews the mixed batch, removes unwanted, confirms | 02-wf/00 | **T** | TR:803-829; url-import.ts:44-53; TRT: `never acquires a staged File removed from a mixed review selection`, `confirms one mixed URL, File, and data-URI review with only selected sources acquired`, `appends a second dropped File`; Settings DOM: default/restart persistence; CI 48386121416 Tests/frontend green on `e8e7530` | - |
| P6-13 | clipboard image + exposed file paste | ph06 | T | drop-overlay.dom.test.ts:167-180; `routes clipboard File bytes and item-only File pastes`; CI 48386121416 Tests/frontend green on `e8e7530` | - |
| P6-14 | plain-text paste elsewhere unaffected | ph06 | T | DO:57-62 | - |
| P6-15 | empty / denied / unsupported clipboard graceful | ph06 | T | DP:20-49,88-94 | - |
| P6-16 | MIME spoofing, malicious names, oversize, too many items | ph06 | P | size/count/name ok | MIME spoofing not handled in Go |
| P6-17 | cancel, cleanup, duplicate names, object URL revoke, source release | ph06 | P | BFI:213-259 | duplicate names untested; object URLs: N/A (record as D with grep evidence) |
| P6-18 | E2E drag/drop, clipboard, URL-only drop, regressions | ph06 | M | none | Playwright: DataTransfer drop of files + uri-list; ClipboardEvent PNG paste |
| P6-19 | no background clipboard polling | 06-dec | U | DO:289 paste events only | one test asserting no `navigator.clipboard.read*` call |
| P6-20 | no unbounded renderer memory | ph06 | U | file.slice 128 KiB | a data URI is still one string up to ~96 MB in the renderer |
| SEC-01 | HTTP/HTTPS only | 04 | T | UD:337,150 | - |
| SEC-02 | reject user-info | 04 | T | UD:337 | - |
| SEC-03 | validate host, port, resolved addresses | 04 | P | UD:341-345,118-130 | any port 1-65535 allowed on public IPs (e.g. :25, :6379); decide allow-list or D |
| SEC-04 | block loopback/private/link-local/multicast/reserved/mapped/metadata | 04 | T | UD:349-423; `TestPublicInternetIPPolicy` | - |
| SEC-05 | pin resolved IP, keep TLS hostname check | 04 | T | UD:117-142 | no TLS test (httptest.NewTLSServer) |
| SEC-06 | revalidate per connection + every redirect | 04 | T | UD:113,148-155 | - |
| SEC-07 | bound redirects; strip sensitive headers cross-origin | 04 | T | UD:149,438-456 | https->http downgrade allowed: refuse or D |
| SEC-08 | never log signed query URLs | 04 | T | UD:166 | - |
| SEC-09 | resolver/connect/header/idle/total timeouts | 04 | T | UD:27-31,93-97 | fixed 30 min total + 2 GB cap = links under ~1.1 MB/s can never finish 2 GB (B-2) |
| SEC-10 | enforce bytes written; disk-full + permission errors | 04 | P | UD:198-269 | no ENOSPC/EACCES/MkdirTemp-failure test |
| SEC-11 | strip separators, traversal, control chars, reserved names | 04/VM | P | UD:462-512 | `NUL.tar.gz` passes; `<>"\|?*` kept (B-4) |
| SEC-12 | app-generated storage names | 04 | T | UD:216 | - |
| SEC-13 | don't trust MIME; inspect signatures | 04 | P | UD:194,425-436 | HTML sniff only (spec open question 13 - answer it or D) |
| SEC-14 | never execute downloaded content | 04 | U | no exec path | data URIs accept `image/svg+xml` - decide |
| SEC-15 | private temp root, random dirs | 04 | T | UD:210-227; BFI:74-91 | - |
| SEC-16 | unique .part + atomic completion | 04/01 | P | writes `payload-*` directly | add .part -> rename on success, or D (failure already deletes) |
| SEC-17 | final path stays under owned dir | 04 | U | by construction | one test |
| SEC-18 | no delete while uploader holds a handle | 04 | U | APP:421-435,517-527 | test the retain branch |
| SEC-19 | cleanup on success/cancel/failure/expiry/shutdown | 04 | P | datadir.go:112 | abandoned stages stay until batch end/logout/restart (B-7) |
| SEC-20 | acquisition retry never re-sends Telegram unsafely | 04 | T | `url-import-outcomes.test.ts` | - |
| SEC-21 | persist safe display metadata only | 04 | U | displayName only | one test |
| SEC-22 | session-only; clean orphans | 04 | T | datadir_test.go:131 | - |
| ARC-01 | status checked; error HTML never uploaded | 01/VM | T | UD:169-196 | - |
| ARC-02 | classify network/source/policy/limit/disk/tool/cancel errors | 01 | U | UD:36-43 | test that each sentinel reaches the UI as the right message |
| ARC-03 | active drive + expected channel checks | 01 | U | APP:369,444,507 | Go test |
| WF-01 | before confirm UI shows valid/invalid/unsupported/unsafe/inaccessible | 02-wf | P | syntax-invalid only | see P1-02 |
| WF-02 | per-item failure + safe retry options in Activity | 02-wf | P | TR:1074 `retryable:true` | no retry action for URL items: remove the flag or add the action (B-9) |
| WF-03 | acquisition cancel is not a Telegram upload failure | 02-wf | T | `normalizeURLImportFailures` | - |
| I18N-01 | new UI strings localized | implied | P | `desktopText` | DO:212 literal English; covered by queue item T |

## Verification matrix (07-verification-matrix.md)

| VM | Scenario | Status | Row |
|---|---|---|---|
| VM-01 | valid HTTPS | U | P1-01 (no TLS test) |
| VM-02 | unsupported scheme | T | SEC-01 |
| VM-03 | redirect to public host | T | `TestURLDownloaderFollowsAllowedRedirectChain` |
| VM-04 | redirect to private host | T | SEC-06 |
| VM-05 | DNS rebinding | T | SEC-04/05 |
| VM-06 | missing Content-Length | T | P1-08 |
| VM-07 | false Content-Length | U | P1-08 |
| VM-08 | error HTML | T | ARC-01 |
| VM-09 | malicious Content-Disposition | P | SEC-11 |
| VM-10 | disk full / permission | P | SEC-10 |
| VM-11 | cancel during download | U | P1-12 |
| VM-12 | upload integration | U | P1-05 |
| VM-13 | unknown Telegram outcome | T | SEC-20 |
| VM-14 | stable IDs | P | P2-02 |
| VM-15 | invalid among valid | T | - |
| VM-16 | duplicate filenames | U | P2-11 |
| VM-17 | queue full | T | P2-12 |
| VM-18 | drive switch | P | P2-10 |
| VM-19 | one acquisition fails | T | P2-09 |
| VM-20 | cancel one / whole batch | T | P2-08 |
| VM-21 | partial success | T | P2-07 |
| VM-22 | drop files | T | P6-02 |
| VM-23 | image drag exposing a File | T | - |
| VM-24 | URL-only drag | T | P6-10 |
| VM-25 | paste image/file | U | P6-13 |
| VM-26 | paste URL text | T | P6-05 |
| VM-27 | paste elsewhere | T | P6-14 |
| VM-28 | empty/denied clipboard | T | P6-15 |
| VM-29 | large browser file | T | P6-07 |
| VM-30 | spoofed MIME / malicious name | P | P6-09, SEC-11 |
| VM-31 | cancel + preview cleanup | P | P6-17 |
| VM-32 | upload integration | T | P6-11 (renderer level) |

Counts at audit: 77 requirements = T 40, U 13, P 20, M 3, C 1. VM 32 = T 20, U 6, P 6.

## Phase F - feature build-out (owner 2026-12-09 18:05 IST; reviewer 12:55 UTC)

Pointer rows: an F row is T when every row it lists is T (or D).

| F | Feature | Closes rows | Status |
|---|---|---|---|
| F1 | preflight before confirm (same SSRF path) | P1-02, P2-03, WF-01 | M |
| F2 | review modal: destination + encryption, deselect | P1-03, P2-04 | M |
| F3 | stable item IDs + normalized item | P2-02, P6-06, VM-14 | M |
| F4 | Activity states + per-half failure messages | P1-06, WF-03, ARC-02 | M |
| F5 | real Retry for URL items | WF-02 | M |
| F6 | drive switch pauses, never silent not_sent | P2-10, VM-18 | M |
| F7 | .part + rename, 24 h expiry sweep | SEC-16, SEC-18, SEC-19 | M |
| F8 | content sniffing, warn on mismatch, SVG never rendered | SEC-13, SEC-14, P6-09, P6-16, VM-30 | M |
| F9 | bad-ports list, no https->http, idle timeout | SEC-03, SEC-07, SEC-09 | M |
| F10 | Playwright E2E | P2-11, P2-14, P6-13, P6-18 | M |

## Phase Z - rigorous final testing

| ID | Check | Status | Evidence |
|---|---|---|---|
| Z-01 | fuzz: filename sanitizers (invariants) | M | - |
| Z-02 | fuzz: Content-Disposition parsing | M | - |
| Z-03 | fuzz: URL validation | M | - |
| Z-04 | fuzz/property: IP policy incl. mapped/6to4/NAT64 | M | - |
| Z-05 | Vitest property tests: drop payload + URL list IDs | M | - |
| Z-06 | mutation check: 10 lines named, >=5 proven on mut/ branches | M | - |
| Z-07 | 3 consecutive full CI runs green on the final head | M | - |
| Z-08 | race -count=3 + manual steps per OS | M | - |
| Z-09 | reviewer's independent long fuzz + live-URL smoke run (reviewer fills in) | M | - |

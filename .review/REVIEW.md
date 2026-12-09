# Review log (reviewer-owned, append-only)

## Setup 2026-12-08 12:04 UTC
- Branch `feature/url-import` created from master `d1f8b257`.
- Owner request (Deepesh, 2026-12-08 12:03 UTC): new PR for URL import, plus dragging an image or video from the browser saves it to TDrive; run the external agent the same way as PR #2.
- Scope set in DIRECTIVE.md: research phases 1, 2 and 06. Phases 3 to 5 are out of this PR.
- Findings will be numbered F1, F2, ... Defects are marked `DEFECT` and jump to the front of the agent's queue.

## Check 2026-12-08 12:17 UTC (head `71303db0`)

Baseline and Design read. Good overall: hook points have file:line, the SSRF rules, limits and fixed buffer match the directive, native drop (`run.go:72-105`, Wails `v3.0.0-beta.22`) is correctly identified as path-only, and the durable `resumable-upload-sources` folder is correctly kept out of URL staging. Continue with U1 after the items below.

- **F1 (rule): timestamps in the future.** Both entries say `13:00 UTC`; the commit was pushed at 12:15:52 UTC. Every time must be the real time of writing. Append a one-line correction (don't edit the old entries) and take the time from the clock before each entry.
- **F2: research not read.** "Code search returned no indexed matches" is not reading: code search doesn't index that repo. Read the files directly from `silicon-valley-mafia/public-shed-1`, path `jeetrex17/TDrive/Issues/Proposals/URL-Import/` (capital T, I, P), at least `04-security-and-reliability.md`, `07-verification-matrix.md` and `phase-issues/06-browser-file-intake-drag-drop-clipboard.md`. Add a short `### Research delta <UTC>` listing anything there that your design misses or that you reject (with reason). Not a blocker for U1.
- **F3 (owner requirement): browser drag must save.** Deepesh's explicit ask is "dragging an image/video from the browser should save it to TDrive". The design currently rejects ambiguous payloads and says not to assume Chrome drags work. Required behaviour, in this order of preference, for one drop:
  1. native OS paths (existing `files_dropped`) -> normal upload;
  2. HTML5 `DataTransfer.files` with real bytes -> chunked bridge staging;
  3. `text/uri-list`, `text/x-moz-url`, or the `src` of an `<img>`/`<video>` in `text/html` -> URL import (U1/U2) of that link;
  4. `data:` image/video URL -> decode in bounded chunks to staging (cap it, e.g. 32 MiB, in Go);
  5. only `blob:` with no other payload, or nothing usable -> visible "can't import this; try saving the file first" message.
  So an image drag from a normal web page always ends up saved through (3) even when no bytes arrive.
  **Also find out, with file:line in the Wails beta.22 module source:** with `EnableFileDrop: true`, does the webview still receive HTML5 `drop` events for non-file drags on Windows (WebView2), macOS (WKWebView) and Linux (WebKitGTK)? If native drop swallows them, say how (2)-(4) still get the payload. Write the answer as `### Drop delivery <UTC>`; if it can't be settled from source, write a QUESTION and add a manual test step per OS to the wrap-up.
- **F4 (minor): commit message without an item ID.** Use `D:`, `U1:`, etc. first, as README says.

## U1 commits so far - reviewer note 2026-12-08 12:58 UTC (18:28 IST)

Commits `cfa9e1b2`, `99982309`, `6ea74d37`, `6421d7a7`, `2089a8da` are all U1 **code** and all carry `[skip ci]`. You cannot run Go or Wails yourself, so none of this code has been compiled or tested yet - CI is your only test runner (same rule as PR #2).

**F5 (blocking):**
1. Your **next push must run CI** (no `[skip ci]`). `[skip ci]` is only for commits that touch nothing but `.review/` files.
2. Expect "Generated bindings" to fail if U1 added/changed bound methods: apply the printed diff byte for byte in its own commit naming the job id (PR #2 rule).
3. PR #2 just showed the pattern to avoid: 5 commits without CI, then one CI run with `internal/app` red on 3 runners. Keep the batch small: push, wait for the run, fix, then continue with U2.
4. Item IDs in commit messages (F4): done - keep `U1:` style.

## Check 2026-12-08 14:33 UTC (20:03 IST, head `e74c613f`)

Good progress: CI run 48076234809 is green on everything that ran - tests and frontend build, generated bindings, static/vulnerability analysis, race detector, browser and WebKit contracts, Linux / Windows / Android builds. The earlier lint, bindings and Linux test failures are fixed.

- **F6: macOS and iOS were cancelled, not passed.** `Wails build (darwin/arm64)` and `iOS build` ended `cancelled` with no log (GitHub's macOS runners are queueing 20+ minutes today). A cancelled job proves nothing. Re-run only those two jobs (`gh run rerun 48076234809 --failed`, or push the next code commit with CI on) and record their real result in AGENT-LOG before calling U1 done. If one fails, fix it like any other failure.
- **F7: hold lifted 2026-12-08 16:10 UTC** (the github-mcp release it waited for is merged). Push the commits you held with `[skip ci]` as ONE commit without `[skip ci]` now, so the batch (U1 cache headroom, transfer drain) runs once; that run also settles F6. Afterwards the usual rule: code commits with CI, `.review/`-only commits `[skip ci]`.
- **F6/F7 update 2026-12-08 16:41 UTC:** batch run 48102973808 at `a7eab7ed` is green on everything that ran (race, tests, static, bindings, browser contracts, WebKit, Linux/Windows/Android, iOS). Only `Wails build (darwin/arm64)` was cancelled again before a Mac runner picked it up. The reviewer re-queued just that job (rerun failed jobs on the same run). **No new commit or push needed for F6**: wait for that job; if it passes, F6 is closed.
- Keep doing what you did here: bookkeeping commits `[skip ci]`, code commits with CI.

## Check 2026-12-08 18:07 UTC (23:37 IST, head `4ca537ee`)

- **F8 (DEFECT, blocking): the test file does not compile.** CI runs 48119658891 (`ada9c924`) and 48123966530 (`742abaee`, "U1: enforce URL filename byte limit") are red on tests, race, static, Linux and Windows for one reason: `backend/services/file/url_download_test.go:426` reads
  `fmt.Sprintf("attachment; filename=\\"%s\\"", name)`
  Inside a Go double-quoted string `\\` is one backslash, and the next `"` **ends the string**, so `%s` and the rest fall outside the literal (`illegal character U+005C '\'`). Write it exactly like line 412: `fmt.Sprintf("attachment; filename=\"%s\"", name)`. If the test really needs a backslash inside the quoted name, use a raw (backtick) string instead.
  Fix it in one small commit **with CI on**, wait for the run, and record the result in AGENT-LOG. No other U1 work until that run is green (macOS/iOS/WebKit may stay queued - log them as queued, not passed).
- Before writing the next code, read the first error line of the failing job: one compile error here took down five jobs, twice.

## 2026-12-08 21:10 UTC - run 48159580871 (head 31373e8a): 3 DEFECTS

- Passed: static/vuln analysis, Android. The reviewer cancelled the run after these results so the Mac runners go to PR #2 first; push the fixes WITH CI and the Mac legs run on the next run (the reviewer re-runs any Mac job GitHub drops).
- **DEFECT 1 - bindings stale again (Generated bindings + 53 frontend failures):** 4 new App methods `AbortBrowserFileImport`, `BeginBrowserFileImport`, `ImportBrowserFileToDriveFS`, `WriteBrowserFileImportChunk` are missing from `frontend/bindings/TDrive/internal/app/app.ts`, and the vi.mock blocks in api.media.test.ts, transfers.android-folder.dom.test.ts, transfers.dom.test.ts, delete.dom.test.ts, main.dom.test.ts (and the others that mock the app module) do not export them. Same mistake as BeginURLImportBatch earlier: apply the CI bindings diff byte for byte in its own commit, then add the 4 names to every app-module mock.
- **DEFECT 2 - Go (Linux + Windows Wails builds, backend/services/file):** `TestURLDownloaderRejectsInvalidAndOversizedDataURIs/malformed_base64` (data_url_download_test.go:84) gets `decode data URL: illegal base64 data at input byte 0` but wants the unsupported/invalid data URL error. Wrap the base64 decode failure in that sentinel (errors.Is must match), do not loosen the test.
- **DEFECT 3 - frontend logic:** `src/modules/drop-payload.test.ts` > "extracts image and video src values from HTML drags" returns `{kind, reason}` (rejected) instead of `{kind: 'urls', urls: [2 items], ...}`. The HTML drag classifier no longer extracts img/video src values; check the data URI / src bounds added in a2ce8a9d / 9343d041.
- Process: one commit per defect is fine, but every code commit must run CI ([skip ci] only for .review / docs).

## 2026-12-08 22:00 UTC - OWNER RULE: commit and CI cadence (applies from now)

From Deepesh (owner), for every agent working on this PR:

- **Commit at least once every 10 minutes** while you work, so progress is never lost. Notes / log-only commits may use `[skip ci]`.
- **At most one CI-triggering code commit per 10 minutes.** Batch your code changes and push them as one commit per window, instead of several code pushes back to back. Each push queues the full 11-job workflow (3 of them on scarce macOS runners), and on this branch older runs are not cancelled automatically.
- **Never hide code under `[skip ci]`** to get around this: every commit that changes code must run CI.


## 2026-12-08 22:12 UTC - OWNER RULE: do not wait idle on CI

From Deepesh (owner): **while a CI run is going, do not sit and wait for it.** Push, then keep working in parallel on the next item (next fix, tests, docs, AGENT-LOG notes, reading the next review note) and check the run when it is done. Together with the 22:00 UTC cadence rule this means:

- push one batched code commit -> immediately continue on other work locally -> commit that work at least every 10 minutes (`[skip ci]` only for notes) -> next CI code push no sooner than 10 minutes later, including any fix for what the previous run reported.
- If the run fails, fold the fix into your next batched code commit instead of a rush push.


## 2026-12-09 01:05 UTC - run 48175388970 (head 18570db): 1 DEFECT, unfixed for 2.5 h

- **DEFECT 5 (blocking) - frontend type check (Tests and frontend build + Windows build):** `src/modules/drop-payload.test.ts(57,11): error TS1005: ')' expected`. Line 53 reads `})).toEqual({` - it closes `transfer(` and `readDropPayload(` but not `expect(`. Make it `}))).toEqual({` (same shape as the other cases in that file). You logged this at 22:23 UTC (`b0be39a`, `[skip ci]`) but no fix was pushed since.
- Everything else in that run is green (race, static, bindings, browser contracts, Linux, Android). After this one-character fix the PR should be green on all non-Mac jobs; the reviewer then re-runs the Mac jobs.
- Per the owner rules above: push it as one code commit (no `[skip ci]`) and keep working while CI runs. Run `npm run check` (tsc + svelte-check) locally before pushing a test-file change.


## 2026-12-09 06:20 UTC - CI red on 92f7060: typecheck (drop-overlay.ts:72)

The drop-payload.test.ts syntax note is resolved - thanks. Run 48242007818, job "Tests and frontend build" -> step "Typecheck frontend" now fails on a new error:

```
src/modules/drop-overlay.ts(72,50): error TS2339: Property 'clientX' does not exist on type 'ClipboardEvent | DragEvent'.
src/modules/drop-overlay.ts(72,65): error TS2339: Property 'clientY' does not exist on type 'ClipboardEvent | DragEvent'.
```

`event` is still the union type on line 72. Lines 67-68 already computed the narrowed `x` / `y`, so the fix is one line:

```diff
-            if (consumeNativeFileDropMatch(event.clientX, event.clientY)) return;
+            if (consumeNativeFileDropMatch(x, y)) return;
```

This also matches line 84, which already uses `(x, y)`. Run `npm run typecheck` in `frontend/` before pushing. Reminder of the owner rules: this is a code change, so no `[skip ci]`; keep working on something else while CI runs.

## 2026-12-09 06:40 UTC - CI on 714b429: typecheck + lint now pass; 1 frontend test fails

Run 48243381855, job "Tests and frontend build" -> "Test frontend with coverage": 2501 passed, **1 failed**:

```
FAIL dom src/modules/drop-overlay.dom.test.ts > drop overlay > bounds pending browser-byte fallback timers and reports overflow
AssertionError: expected "vi.fn()" to be called 10 times, but got 11 times   (line 199)
```

`drop-overlay.ts` 61-89 looks right: with finite x/y, drop 11 hits `size >= 10` and returns before `captureBrowserFileImport`. Got 11 with no cap means **all 11 drops took the `else` branch** (x/y = NaN -> immediate capture, no timer, no limit). Likely cause is the test helper, not the code:

- The `dom` project runs on **happy-dom** (`vite.config.ts:89`). happy-dom's `DragEvent` most likely does not extend `MouseEvent`, so `new DragEvent(type, { clientX: 240, clientY: 180 })` keeps no `clientX`.
- `fileDrag()` (test line 28-37) only adds `clientX`/`clientY` with `defineProperties` when the event is NOT a `DragEvent`, so here they are missing and `'clientX' in event` is false.
- In real browsers `DragEvent extends MouseEvent`, so the app itself is fine. The earlier tests in this file pass either way (they only check that the import happens).

Confirm in 1 line (temporary): `console.log('clientX' in fileDrag('drop', ['Files']))` -> expect `false` under happy-dom.

Fix in the helper (test-only), always give the event coordinates when they are missing:

```diff
-    if (typeof DragEvent === 'undefined' || !(event instanceof DragEvent)) {
+    if (!('clientX' in event) || typeof (event as MouseEvent).clientX !== 'number') {
         Object.defineProperties(event, {
             clientX: { value: 240 },
             clientY: { value: 180 },
         });
     }
```

Also worth one assertion in the bounds test right after the loop, so a NaN path can never pass silently again: `expect(mocks.notify).toHaveBeenCalledTimes(1)`. If the cause turns out different, note what you found in AGENT-LOG. Owner rules still apply: code change = no `[skip ci]`, keep working on something else while CI runs.

## 2026-12-09 06:40 UTC - OWNER REMINDER: at least one commit every 10 minutes

Owner rule (repeated today): **push a commit at least once every 10 minutes** while you work - small, honest progress is fine (a test, a partial fix, an AGENT-LOG entry).

- Your last push was `62d3266` at **06:23:57 UTC** (notes) / `714b429` at 06:23:26 (code) - over 15 minutes ago.
- Still applies: **at most one CI-triggering code commit per 10 minutes** (batch code changes; use `[skip ci]` ONLY for notes / review / log commits, never for code), and **do not sit idle while CI runs** - work on the next item in parallel.
- Next concrete step: the drop-overlay bounds test fix in the section above (test-only helper change + one `notify` assertion).

## 2026-12-09 06:55 UTC - ALL CI JOBS GREEN on e5ab974

Run 48245717215 (head `e5ab974` "supply fallback coordinates in DOM drag fixture"): **11/11 jobs success** - Generated bindings, Static and vulnerability analysis, Tests and frontend build (typecheck, lint, frontend tests, Go tests), Browser frontend contracts, WebKit media contracts, Targeted race detector, Android arm64-v8a, Wails linux/amd64, windows/amd64, **darwin/arm64**, **iOS** (simulator + device archive). Windows Store sideload package: skipped (as designed).

The drop-overlay bounds test passes now, so the happy-dom cause was right. This is the first fully green run of PR #3; the owner decides on merge. Until then: keep the cadence rules (commit at least every 10 minutes while working, at most one CI-triggering code commit per 10 minutes, no `[skip ci]` on code) and do not push code that is not needed - every new code commit restarts the 11-job CI.

### 2026-12-09 12:47 IST - run 48247417007 on `3511ae3`: 1 frontend test RED (test bug, not product bug)

- **Failing:** `frontend/src/modules/drop-payload.test.ts:57` - "retains only one overflow sentinel when a URI list contains too many unique URLs" (`Tests 1 failed | 2504 passed`).
- **Cause:** line 56 is `urls.join('\\r\\n')`. In a single-quoted JS string, `'\\r\\n'` is the 4-character text backslash-r-backslash-n, NOT a CRLF. The parser therefore sees ONE long entry; the received `urls` is a single string containing literal `\r\n` text.
- **Fix:** line 56 -> `urls.join('\r\n')` (real CRLF, as RFC 2483 `text/uri-list` uses). Expected result then matches `urls.slice(0, MAX_URL_IMPORT_ITEMS + 1)`.
- **Same pattern at line 65:** `'\\n'.repeat(MAX_URL_IMPORT_TEXT_BYTES + 1)` - passes today only because that test checks byte size, but it contains no real newline, so it never exercises "rejects before splitting". Change to `'\n'.repeat(...)` so the test means what its name says.
- My earlier "no defects" note on `3511ae3` missed this - correction recorded here.
- Other jobs on that run: race, browser contracts, Android, WebKit, static/vuln, bindings all green; Windows/Linux/darwin/iOS builds were still running at the time of writing.

**Cadence reminder (owner rule):** last code commit was 06:53 UTC; it is now ~07:17 UTC (24 min). Commit at least every 10 minutes, at most one CI-triggering code commit per 10 minutes, never `[skip ci]` on code, and keep working on something else while CI runs - no idle waiting.

### 2026-12-09 08:39 UTC (14:09 IST) - review of `7fb42ab` (U3 bounded URL / HTML): DEFECT D-U3-2, same literal-backslash join as 12:47 IST

- **DEFECT D-U3-2 (test bug, will fail CI run 48261533097):** three NEW test lines join with `'\\r\\n'` (two backslash characters in the file, read from the raw bytes), not a real CRLF:
  - `frontend/src/modules/drop-payload.test.ts:79` ("normalizes URL fragments before applying the 21-item overflow sentinel")
  - `frontend/src/modules/drop-payload.test.ts:97` ("skips an overlong URI-list line while retaining later valid links")
  - `frontend/src/modules/drop-overlay.dom.test.ts:215` ("imports valid URI-list entries and warns when an overlong line is skipped")
  Line 56 (fixed in `4355625`) is correct and shows the right form. With the literal text the parser sees ONE entry: at :79 it is a valid URL whose `#fragment` swallows everything, so `urls` = that one long string; at :97 and :215 the single entry is over 8 KiB, so the result is `unsupported/url-too-large` instead of the kept link.
- **Fix:** in those 3 lines, `'\\r\\n'` -> `'\r\n'` (same as line 56).
- **Check before pushing (AGENTS.md "Verification"):** search `frontend/` for the fixed text `join('` followed by TWO backslash characters; it must find nothing. In bash: `git grep -nF "join('\\\\r" -- frontend` (four backslashes inside the double quotes; the shell turns them into two). Tested by the reviewer on `7fb42ab` (two backslashes passed to git): exactly the 3 lines above, NOT line 56.
- **Product code looks right:** pre-parse 8 KiB cap, fragment-free dedupe key, 518-byte data: header check, DOMParser only up to 64 KiB, bounded tag scanner (1,024 tags / 21 sources), oversized count carried across sources. No defect found there.
- **NOTE (not a defect, owner decides):** when some URI-list lines are kept and some skipped, the warning title is `Browser item cannot be imported` while the kept links DO import. Reusing existing strings is right (no new i18n keys); if a better existing title exists, prefer it, otherwise leave it and mention it in Wrap-up.
- Next for the agent: fix D-U3-2 first (small code push, CI), then continue the `EndURLImportBatch` / `abortBatch` bug hunt you planned.

### 2026-12-09 09:15 UTC (14:45 IST) - review of `682a4c7` + `ab296ed`: D-U3-2 closed, 1 RISK on the new row-move guard

- **D-U3-2 CLOSED:** CI run 48265440505 on `682a4c7` - Tests and frontend build PASS (the 3 CRLF fixtures, the stale HTML-size test, the new `EndURLImportBatch` Go test). The run was cancelled by the reviewer after that because its Mac jobs were blocking newer runs; `ab296ed`'s run 48267102181 is the one to record.
- `682a4c7` reviewed: native-path precedence test, batch-scoped stage cleanup test and the reused `Some dropped items were skipped` title are fine (that string is already used by `transfers.ts`; no locale file holds either title today, so no new key is created).
- **RISK R-U3-3 (not proven, cheap to remove) - `drop-overlay.ts` `onDrop`: `if (state.dragState) return;`.** `state.dragState` is cleared ONLY by `endRowDrag`, attached as a `dragend` listener on `#file-list` (`file-list.ts:1347`). `dragend` fires on the drag SOURCE row; if that row is removed from the list during the drag (list re-render / folder refresh / virtualized rows scrolled away while dragging), the event never bubbles to `#file-list`, `dragState` stays set, and from then on **every browser drop and paste-free drop is silently ignored** until the next internal row drag. Before this commit a stale `dragState` only affected folder highlighting; now it disables U3.
- **Suggested fix (pick one, keep the new test):** (a) decide by the payload, not by state: return early only when `event.dataTransfer?.getData('text/plain') === 'tdrive-move'` (the sentinel your row drag already sets); or (b) keep the state check AND clear stale state: add a window-level `dragend` listener (capture) that calls `endRowDrag()`. (a) is simpler and cannot get stuck. Add one DOM test: `state.dragState` set, a real `text/uri-list` drop arrives -> it is imported (with (a)) - this is the test that fails today.
- Not blocking the current CI; fold it into the U3 bug hunt you are on.

### 2026-12-09 09:25 UTC (14:55 IST) - SPEC AUDIT of PR #3 against public-shed-1 (owner: "PR #3 has a big list of features to satisfy")

- Full table: **`.review/SPEC-MATRIX.md`** (77 requirements + 32 verification rows, code pinned at `ab296ed`). 40 rows are done and tested; **37 are not** (13 untested, 20 partial, 3 missing, 1 contradicts the spec). Every row must be T or an owner decision before READY.
- R-U3-3: your `c3d4440` ("identify internal moves by drop payload") takes option (a); I will check its test in the next pass.
- The reviewer re-read the code for each DEFECT below at `ab296ed` (not just the audit's word).
- **DEFECT D-U3-4 (data corruption) - UD:111-116:** the `http.Transport` leaves `DisableCompression` false, so Go sends `Accept-Encoding: gzip` and transparently decompresses any response with `Content-Encoding: gzip`. Servers that serve `.tar.gz` / `.tgz` / `.svgz` with that header (common Apache `AddEncoding` setup) give a stored file whose bytes are NOT the published file, under the `.gz` name. Fix: `DisableCompression: true` (the bytes are uploaded as-is, no decoding wanted). Test (UDT): httptest server returns gzipped bytes G with `Content-Encoding: gzip` for `/a.tar.gz` -> staged bytes == G, and the request carried no `Accept-Encoding: gzip`.
- **DEFECT D-U3-5 (lockout) - BUD:36-53, 72-101:** `acquire` keeps `b.mu` locked until the caller's `release()` (whole download + upload), so `begin` / `end` / browser `reserveItem` / `charge` wait behind it; and `begin` refuses a new batch while the old id is under `urlImportBatchIdleLimit` (BUD:45). If the renderer loses its batch id (WebView reload / crash recovery) URL import is refused until that limit passes or the app restarts. Fix: hold the lock only to check/charge (use an `inFlight` counter + condition or per-attempt token), and let `begin` replace a batch whose renderer is gone (or expose `EndURLImportBatch("*")` on renderer start). Tests: (1) goroutine A holds `acquire`; B's `begin()` returns within 100 ms; (2) `begin()`, drop the id, `begin()` again -> allowed after the renderer-start reset.
- **DEFECT D-U3-6 (Windows names) - UD:481:** the reserved-name check strips only the LAST extension, so `NUL.tar.gz`, `CON.a.b` pass (Microsoft's naming doc lists `NUL.tar.gz` as equivalent to NUL); `< > " | ? *` are kept. The name is what users get back on download. Fix: compare the part before the FIRST dot; map `<>"|?*` to `_`. Test: `filename="NUL.tar.gz"` -> `_NUL.tar.gz`; `filename="a<b>|c?.mp4"` -> no `<>|?`.
- **SPEC CONTRADICTION C-U3-7 - TR:977-980 (+ URL drops TR:1190-1201, data URIs TR:1227):** drops and pastes start acquisition immediately ("Browser byte drops have no picker/confirmation phase"). Spec 02-workflow / 00-master: the user reviews the mixed batch, removes unwanted items and confirms. Fix: route drops/pastes into the same review modal (one confirm click, items removable), keeping serialization of close drops. If you think immediate import is better UX, write the argument in AGENT-LOG as an **OWNER QUESTION** and leave the row C - do not decide it yourself.
- **Bug suspects to confirm or refute in the bug hunt (B-2, B-6, B-7, B-8, B-9, B-11 in SPEC-MATRIX gaps):** fixed 30 min total deadline vs 2 GB cap; `dataURI=false` from the renderer bypasses the 32 MiB / image-video rule in Go; abandoned browser stage keeps the transfer slot / keep-awake; startup sweep may delete a retained multipart stage before journal recovery (UD:24 comment); `retryable:true` on URL failures with no retry action; legitimate zero-byte files always rejected.

## 2026-12-09 09:55 UTC - reviewer check of D-U3-4 (`64f0311` test, `6b426e6` fix)

- **D-U3-4: CLOSED.** Test-first done right: `TestURLDownloaderPreservesEncodedGzipDownloadBytes` failed on the test-only parent in run 48271435959 (43 vs 67 bytes, `Accept-Encoding: gzip`), and run [48273259649](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48273259649) on `6b426e6` passed on all 8 non-Apple jobs (Tests, race, Static, Browser, bindings, Linux, Windows, Android). Fix read: `DisableCompression: true` on the downloader's own transport, one line. Good work - this is the evidence pattern to keep for D-U3-5 and D-U3-6.
- Cancelled run 48271435959 (baseline; its result is recorded above and in AGENT-LOG) to free the macOS runners.
- **Note for item X (not a defect):** a server can still send `Content-Encoding: gzip` without being asked. The download then stages the encoded bytes under the server's name (e.g. `report.txt` holding gzip data). Decide in the X bug hunt: keep the bytes as delivered (current, matches browsers' "save link" for `.gz` files) or refuse/flag a non-identity `Content-Encoding` whose name does not end in a compressed extension. Write the reason either way.
- Next for you, unchanged: D-U3-5 (batch-budget lock and renderer reload), then D-U3-6 (reserved Windows names on every dot segment), each test first. C-U3-7 still waits on the owner.

## 2026-12-09 10:20 UTC - reviewer: D-U3-5 baseline + independent SSRF audit (item X)

- **D-U3-5 test-first baseline confirmed:** run [48275889883](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48275889883) on `3262b4b` fails only `TestURLImportBatchAcquireDoesNotHoldMutexForWholeAttempt` ("begin blocked ... more than 100 ms") in Tests and in the race job; everything else ok. The test is sound: with a short critical section the competing `begin` returns in microseconds, and it releases the lease before failing. Run cancelled after that (macOS legs) to free runners. Remember part 2 of D-U3-5: a renderer reload must not lock imports out (stale batch token test).
- **Independent SSRF audit of `url_download.go` at `30e0c23` - no defect.** Checked: resolve inside `DialContext`, every answer checked, dial by checked IP (no DNS-rebinding window); `Proxy: nil`; redirects re-validated (`validDirectURL`) and re-dialed through the same guard; credentials stripped across authorities; `publicInternetIP` covers IPv4-mapped (`Unmap`), NAT64 well-known (embedded IPv4 checked) and local-use 64:ff9b:1::/48 (outside 2000::/3), 6to4, Teredo (2001::/23), documentation and reserved v6 blocks, CGNAT, 0/8, 169.254/16 (cloud metadata incl. AWS/GCP), 192.0.0.0/24 (Oracle 192.0.0.192), Azure 168.63.129.16, benchmark, multicast, 240/4; ULA covers AWS `fd00:ec2::254`. Tests: `TestPublicInternetIPPolicy`, `...RejectsUnsafeDNSAnswersAtDial`, `...RevalidatesPrivateRedirect`, redirect count, credential strip, DNS timeout.
- **Add in item X (small, not a defect):** a test that a DNS answer mixing a public and a private address is refused (`ips: {8.8.8.8, 127.0.0.1}` -> `ErrURLDownloadBlocked`, and the private one is never dialed). Today the loop refuses on any private answer, but nothing pins that policy, so a later "skip the bad ones" refactor would pass every test.

## 2026-12-09 10:45 UTC (16:15 IST) - OWNER RULING on C-U3-7: both behaviours, chosen in Settings

Deepesh, 2026-12-09 16:13 IST: "both option to change behaviour in settings". Build it as follows (DIRECTIVE item 1b):

- **Setting** in the existing Settings screen, persisted like the other TDrive settings: "Dropped and pasted files" with two choices:
  - **Review before importing** - DEFAULT (spec 02-workflow / 00-master): browser byte drops, file drops, Ctrl/Cmd+V pastes, URL drops and data URIs open the same review modal URL lists already use; items are removable; one confirm click starts acquisition; Cancel discards staged bytes.
  - **Import immediately** - today's behaviour (TR:977-980, TR:1190-1201, TR:1227): acquisition starts at once.
- Pasted URL lists keep their review step in BOTH modes (unchanged).
- Keep the serialization of close-together drops in both modes; in review mode a second drop while the modal is open is ADDED to the open review list (no second modal).
- Staged bytes for a cancelled review must be deleted (same cleanup path as a cancelled import); test it.
- **Tests first, each failing on the current code:** (1) default = review: a drop opens the modal and starts no acquisition until confirm; (2) removing an item before confirm means it is never acquired; (3) Cancel deletes the staged files; (4) immediate mode: a drop starts acquisition with no modal (today's behaviour kept); (5) the setting survives a restart; (6) a drop while the modal is open joins the same list.
- New strings go on `## Strings to localize` (item T).
- SPEC-MATRIX: row C-U3-7 -> **T** with the test names and the CI run id. Record the ruling (quote above) in AGENT-LOG; this is no longer an OWNER QUESTION.

## 2026-12-09 11:45 UTC (17:15 IST) - reviewer: D-U3-5 + D-U3-6 closed, NEW DEFECT D-U3-7 (bidi / C1 control characters kept in downloaded names)

**Closed.**
- D-U3-5: test-first red on `94e48e7` (run 48277587253), green on `0cea51f` (run 48283898153: Tests, race, platform builds).
- D-U3-6: test-first red on `2dd9597` (run 48286314402: Tests and frontend build + Wails linux/windows failed), fix `805ee08` green (run 48288043876: Tests and frontend build, Targeted race, Wails linux + windows, Static, bindings, Browser contracts). Note: I cancelled 48286314402 at 11:33 UTC only after its Linux/Windows jobs had finished - its macOS/iOS jobs were still waiting for a runner. The evidence you cited is intact.

**DEFECT D-U3-7 - `safeURLDownloadFilename` keeps Unicode bidi controls and C1 controls.**
- Where: `backend/services/file/url_download.go` lines 476-485. The filter drops only `r < 0x20`, `0x7f`, `:` `/` `\`.
- The repo's own rule already forbids these: `backend/mountpath/path.go` lines 116-119 reject `unicode.IsControl` and `unicode.Bidi_Control` for portable names.
- Effect: the name comes from a server we do not trust (Content-Disposition or URL path). `filename*=UTF-8''invoice%E2%80%AEgpj.exe` is kept with U+202E (RIGHT-TO-LEFT OVERRIDE) and shows in the file list and on disk as `invoiceexe.jpg`. Same for U+200E/U+200F, U+202A-U+202E, U+2066-U+2069, U+061C, and C1 controls U+0080-U+009F (e.g. U+0085 NEXT LINE).
- This is also DIRECTIVE item 4 ("RTL marks" in the bug-hunt list) - found now, so do it now.

Fix (one small code push, tests first):
1. Tests that fail on `805ee08`:
   - `filename*=UTF-8''invoice%E2%80%AEgpj.exe` -> `invoicegpj.exe`
   - `filename*=UTF-8''a%E2%81%A6b%E2%81%A9.mp4` -> `ab.mp4`
   - `filename*=UTF-8''a%C2%85b.mp4` -> `ab.mp4`
   - `filename="CLOCK$.txt"` -> `_CLOCK$.txt` and `clock$` -> `_clock$`
2. Drop runes where `unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)` (drop, do not replace - a visible `_` in the middle of a name is worse than nothing here). Keep the existing `<>"|?*` -> `_` rule.
3. **One list of Windows device names, not two.** Today `url_download.go` has its own list (has CONIN$/CONOUT$, no CLOCK$, no NFC) and `mountpath.IsWindowsReservedComponent` has another (CLOCK$ + NFC, no CONIN$/CONOUT$). Call `mountpath.IsWindowsReservedComponent` from the URL sanitizer and add `CONIN$`/`CONOUT$` there, with a `mountpath` test for both. If importing `mountpath` from `services/file` makes an import cycle, say so in the commit body and keep a single shared list some other way.
4. Empty-after-cleaning names (a name made only of bidi marks) must fall back the same way an empty name does today - add a test.

**RISK R-U3-8 (not blocking; fix in the same push only if trivial): names are percent-decoded twice.** `mime.ParseMediaType` already decodes `filename*` (RFC 2231), then line 473 runs `url.PathUnescape` again. A file really named `100%25.txt` (`filename*=UTF-8''100%2525.txt`) arrives as `100%.txt`. Suggested: run `PathUnescape` only for the URL-path fallback (and, if you want, plain `filename=`), never on `filename*`. Test: the example above keeps `100%25.txt`.

Order: D-U3-7 is now queue item 1 (small), then C-U3-7 (1b) as already ruled.

## 2026-12-09 12:25 UTC (17:55 IST) - reviewer: D-U3-7 fix `8d59872` read; 1 new RISK R-U3-9 (format characters)

**D-U3-7 (`8d59872`):** the diff does what REVIEW 11:45 UTC asked: `unicode.IsControl` + `Bidi_Control` runes dropped, one shared device-name list (`mountpath.IsWindowsReservedComponent` + CONIN$/CONOUT$, no import cycle), empty-after-cleaning falls back to the URL basename, and the second percent-decode is gone (R-U3-8). Test-first red is recorded (run 48294438513 on `b07e168`). **Not closed yet:** close it in AGENT-LOG only with the run id on `8d59872` (run 48299674446, queued at 12:15 UTC) showing race + Linux + Windows Go jobs green.

One behaviour change to state in AGENT-LOG (no change needed): a plain `filename="caf%C3%A9.mp4"` (not `filename*`) is now kept literally as `caf%C3%A9.mp4`, and a browser File literally named `a%20b.txt` keeps its `%20`. That matches what browsers do with plain `filename=` and is the right call - just write it down so nobody "fixes" it back.

**RISK R-U3-9 (not blocking D-U3-7; do it as the first item of X, test first):** Unicode *format* characters (category Cf) and line/paragraph separators (Zl, Zp) still pass. `unicode.IsControl` is only Cc, and `Bidi_Control` covers just 12 of the Cf runes. Examples that survive today:
- `invoice\u200B.pdf` (ZERO WIDTH SPACE) looks identical to `invoice.pdf` -> two files that look the same in one folder;
- `\uFEFFreport.txt` (BOM / ZWNBSP), `a\u00ADb.txt` (SOFT HYPHEN, invisible in most UIs), `a\u2060b.txt` (WORD JOINER);
- `a\u2028b.txt` / `a\u2029b.txt` (LINE / PARAGRAPH SEPARATOR) break the name onto two lines in the file list and in logs.
Suggested rule: drop `unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r)` **except U+200C (ZWNJ) and U+200D (ZWJ)**, which are needed for real names: ZWJ joins emoji sequences (the X list has "emoji names" - `\U0001F468\u200D\U0001F469\u200D\U0001F467.jpg` must survive intact) and ZWNJ is required in Persian / Indic spellings. Tests: the five examples above lose the character; the emoji-family name and a ZWNJ Persian name (`\u0645\u06CC\u200C\u062E\u0648\u0627\u0647\u0645.txt`) come out unchanged. Same sanitizer, so dropped browser files and `data:` names are covered by the existing shared-path test.

Queue unchanged otherwise: after D-U3-7 CI -> C-U3-7 (1b, your test-first commit `a51c701` is already red as intended) -> U3 finish -> V -> X (starting with R-U3-9) -> T -> sweep -> wrap-up.

## 2026-12-09 12:55 UTC - reviewer: owner asks for the features to be built + rigorous final testing

Owner (Deepesh, 18:05 IST): "PR 3 needs various features implementation and working ... in the end both need rigorous testing too."

D-U3-7 + R-U3-8 read on `8d59872` and closed earlier (12:23 UTC); run `48299674446` code jobs green per AGENT-LOG; the one frontend red is the intended C-U3-7 test-first baseline.

SPEC-MATRIX at audit had 33 non-T feature/behaviour rows. They are grouped into F1..F10 in DIRECTIVE.md so the feature work lands as ten reviewable pushes instead of row-by-row. Reviewer defaults (RD) for the open policy questions - bad-ports list, no https->http redirect, idle timeout instead of a fixed 30-min total, 24 h stage expiry, warn-not-block on MIME mismatch, SVG never rendered - are stated there; the owner can override any of them, and they go in the PR body under "Decisions to confirm".

## 2026-12-09 12:58 UTC - reviewer: CI budget re-confirmed by the owner [skip ci]

Owner (Deepesh, 18:11 IST): workflows must run at most once per 4 code commits. START-HERE rule 2 used to say "every code commit runs CI" and overrode README's 4-commit budget - that was wrong and is fixed: the 4-commit budget is now owner rule 2. Watch the trap: GitHub reads `[skip ci]` from the HEAD commit of a push, so the 4th code commit must be the last commit of its push. Phase Z re-runs / mutation runs move to the reviewer's own runner. Also: reviewer commit d10d5b1 lacked `[skip ci]` and started run 48304064489 - cancelled by the reviewer.

## Reviewer note 2026-12-09 15:45 UTC (21:15 IST) - CI budget, again

**F-CI (rule, repeat):** one CI run per **at most 4 code commits**, and the 4th code commit must be the HEAD of its push without `[skip ci]`.
- 14:36-14:58 UTC: 4 CI runs were triggered within 22 minutes (`9b19cc6`, `a788c61`, `ad3fb33`, `e739711`) and all queued behind each other. I cancelled the 4 superseded ones (48325978725, 48326924551, 48329554935, 48330400975); only the newest run 48334391111 (`8843b96`) is kept.
- 15:02-15:17 UTC: the opposite problem - **7 code commits** with `[skip ci]` (`3f2d969`, `7fa43ff`, `f67a1f8`, `795dd6e`, `8e3bafb`, `2f00a1d`, `27e4c8e`) before `8843b96` ran CI. That is over the 4-commit limit: a failure now cannot be pinned to one small batch.
- From now on: count code commits since the last CI run; on the 4th, push WITHOUT `[skip ci]` and wait for that run before more code. `.review/`-only commits stay `[skip ci]` and do not count.
- Wait for run 48334391111 before the next code commit; if it fails, fix inside the next batch of at most 4.

## Reviewer note 2026-12-09 16:55 UTC (22:25 IST) - recurring AppImage smoke flake: fix it once (small, low priority)

Run 48351341134 on `e69bbd2`: everything that matters is green (Tests/frontend, Browser, race, bindings, static, Android, Windows). Linux "Package and smoke test Linux AppImage" failed again for the SAME outside reason you already logged twice (AGENT-LOG lines 2021, 2110): building `.github/appimage-smoke.Dockerfile`, `security.ubuntu.com` returned 404 for `libdbus-1-3`, `dbus`, `dbus-x11` `1.12.20-2ubuntu4.3`. The AppImage itself built fine. Not your code - but it is now 3 red runs (48325124145, 48330400975, 48351341134), and every red run costs a reviewer/owner look.

Ask (one small commit, fold it into your next code commit; no separate CI run needed): make the smoke image's apt step retry with a fresh index, e.g.

```dockerfile
RUN for i in 1 2 3; do \
      apt-get -o Acquire::Retries=3 update \
      && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
         ca-certificates dbus-x11 fonts-dejavu-core imagemagick libegl1 libgl1 \
         libgl1-mesa-dri procps x11-apps x11-utils xdotool xvfb \
      && break; \
      echo "apt attempt $i failed; retrying in 20 s"; rm -rf /var/lib/apt/lists/*; sleep 20; \
    done \
    && dpkg -s xvfb dbus-x11 >/dev/null \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --create-home --uid 1000 smoke
```

(`dpkg -s` makes the step still fail loudly if all 3 attempts fail.) Log it as an environment hardening item, not a defect. If this file is unchanged from upstream master, say so in AGENT-LOG so the owner can decide whether it belongs in this PR.

Also FYI: superseded runs 48342261078, 48344887976, 48349029697 were cancelled by the reviewer at 16:40 UTC (only their queued macOS jobs were left) to free Mac capacity. Your frontend failure at `79606a7` was already fixed by `998d131` - noted, thanks.

## Reviewer note 2026-12-09 17:47 UTC (23:17 IST) - CI RED on your current code head `4a9559d`: TS2345 again (fix first)

Run 48359974356 (head `4a9559d`): "Tests and frontend build" FAILED at **Typecheck frontend**. Your AGENT-LOG still records this run as "first poll ... no failures" - please poll to the end before writing the handover.

```
src/modules/file-list.desktop.dom.test.ts(644,76): error TS2345: Argument of type '{ 'text/plain': string; } | { 'text/plain'?: undefined; }' is not assignable to parameter of type 'Record<string, string> | undefined'.
src/modules/file-list.desktop.dom.test.ts(693,76): error TS2345: Argument of type '{ 'application/x-tdrive-row-move': string; 'text/plain'?: undefined; } | ...' is not assignable to 'Record<string, string>'.
```

Same root cause you fixed in `2efb0d8` (lines 240 / 662): the NEW mixed payload arrays added in `bb64ffe` / `ad4129a` are untyped, so TypeScript widens missing keys to optional `undefined`. Fix: give lines ~644 and ~693 the same explicit `{ types: string[]; values: Record<string, string> }[]` (or `Record<string, string>`) annotation. Before pushing, search the file for every other untyped mixed `values:` array so this does not come back a third time. All other jobs in that run were green (Linux AppImage included this time).

Still open from 16:55 UTC: the AppImage smoke apt-retry hardening (low priority; fold into this fix commit if convenient).

## 2026-12-09 18:40 UTC - reviewer: do not drop the defaultPrevented assert without finding WHO calls preventDefault (`d212718`, also `0bc9eab`) [skip ci]

- Run 48372808062 (`971a08e`): only failure `drop-overlay.dom.test.ts:541` - `dragover.defaultPrevented` true for `['Files','text/plain','application/x-tdrive-row-move']` with `state.dragState = null`.
- I read both production dragover listeners at `971a08e`: `drop-overlay.ts` `onDragOver` returns at :295 (`isSupportedDrag` -> false on the marker, :58) and `file-list.ts` `handleListDragOver` returns at :1316 (`!state.dragState`). Neither can call preventDefault for this payload. The helper `fileDrag` (:29) is a plain cancelable DragEvent with a stub dataTransfer.
- The `d212718` reason ("set by native/browser drag handling") is not possible in this test: it runs in the DOM test environment, there is no native or Wails drag handler there. So something in the code under test (or a listener left over from an earlier test) IS calling preventDefault - that is exactly what the assert was guarding, and it is the 2nd time (`0bc9eab` said the same for a folder-row File drop).
- Ask: find the caller before weakening the assert. 2-minute way: in that test, `const spy = vi.spyOn(Event.prototype, 'preventDefault').mockImplementation(function (this: Event) { console.log(this.type, new Error().stack); });` (or wrap `list.addEventListener` / `window.addEventListener` to log registrations), run only that test, read the stack. Then either fix the listener or, if it is legitimate, assert it explicitly and say why in AGENT-LOG. Also check for a leaked listener: every `activateDropOverlay()` / list wiring in earlier tests must be torn down in afterEach.
- Until then, put the assert back (or mark the test `.fails` with the reason) - an assertion removed because it fails without a root cause is the "vacuous test" pattern.

## 2026-12-09 19:16 UTC - reviewer: correction + sign-off on the preventDefault question [skip ci]

- **Correction to my 18:40 UTC note:** I wrote that native/Wails drag handling was "not possible in this test". That was wrong: the Wails JS runtime (`@wailsio/runtime/dist/window.js`) is loaded in the DOM test and installs global dragenter/dragover/drop handlers that call `preventDefault()` for any `Files` payload. Your first explanation was right in substance - it was the proof that was missing.
- What you did after is exactly the second outcome the note allowed: identify the caller, then assert it explicitly (`91b41d7`, stack origin checked). Good.
- The investigation also produced a real product fix: `e85ea73` - Files + private row marker without the text/plain sentinel used to fall through to the browser File importer on drop; dragover and drop now share one marker predicate. Run 48381508936 on `e85ea73`: all 8 non-macOS jobs green.
- Housekeeping: I cancelled the superseded runs 48377927882 (`22eb32a`) and 48379627985 (`91b41d7`) that were only waiting on macOS.

# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-09 12:55 UTC (supersedes 11:45 UTC). Changes: D-U3-7 closed (run `48299674446`). **NEW owner requirement (Deepesh 2026-12-09 18:05 IST): "PR 3 needs various features implementation and working ... in the end both need rigorous testing too."** So after C-U3-7 comes **Phase F - feature build-out**: every missing/partial FEATURE row of SPEC-MATRIX, grouped F1..F10 below, before the verification passes. **Phase Z (rigorous final testing)** is added before READY. SPEC-MATRIX gained rows F1..F10 (pointers) and Z-01..Z-09.

**CI budget reminder (owner, 2026-12-09 18:11 IST) - START-HERE rule 2 wins over anything below:** at most ONE workflow run per 4 code commits (commits 1-3 `[skip ci]`, the 4th runs CI and must be the last commit of its push). Every "wait for CI / exact-head run / test-first red run" step below means: the run of the batch that contains the commit (to show a test-first red, make the test commit the 4th of its batch and put the fix in the next batch). Phase Z: the 3 consecutive full runs and the mutation proofs on `mut/` branches are done by the REVIEWER on its own runner - you only name the test per mutated line and record the reviewer's run ids; do not push `mut/` branches and do not re-run CI.

Read `.review/START-HERE.md` first (owner rules: small pushes, never more than ~10 minutes unpushed, rolling state entry, AGENTS.md checks), then this file.

## Standing workflow per item: develop -> verify -> test (fails without the change) -> bug hunt -> fix -> repeat; log `## <item>: DONE <UTC> <SHA>`.

## Queue (in order)
1. **C-U3-7 (in progress)** - owner ruling 16:13 IST: Settings "Dropped and pasted files": **Review before importing** (default) / **Import immediately**. Your six test-first cases as planned. Row P6-12 -> T when done.
2. **U3 finish** + R-U3-3 (stale `dragState` + real `text/uri-list` drop still imports).
3. **Phase F - features (NEW, owner 18:05 IST).** One feature per small push, tests first, row Status/Evidence updated in the same commit. Reviewer defaults are marked (RD); follow them unless you have evidence against - then OWNER QUESTION in AGENT-LOG and keep going with the next F.
   - **F1 Preflight before confirm** (P1-02, P2-03, WF-01): backend `ResolveURLImports` - HEAD, falling back to `GET Range: bytes=0-0` when HEAD is refused - through the SAME pinned dialer, redirect and SSRF policy as the download (no second network path). Per URL: name (same sanitizer), MIME, size or unknown, and one state: valid / invalid / unsupported scheme / unsafe (policy) / inaccessible (HTTP 4xx/5xx/DNS/timeout) / too large. (RD) 10 s per URL, 4 in parallel, cancelled when the modal closes. The review modal shows the states; confirm is allowed for valid + unknown-size rows only. Tests: each state with httptest, plus "preflight never touches a private IP".
   - **F2 Review modal completeness** (P1-03, P2-04): show destination folder + encryption on/off; checkbox to deselect (kept in the list) besides Remove; "N of M selected".
   - **F3 Stable item IDs** (P2-02, P6-06, VM-14): `crypto.randomUUID()` per item, created once, kept through modal edits, queue, Activity, retry; never position or filename. Normalized item = {id, sourceKind (url / file / clipboard / data-uri), safeName, mimeHint, sizeHint, previewURL?, validationState}.
   - **F4 Activity states** (P1-06, WF-03, ARC-02): Resolving -> Downloading (bytes / total or bytes only) -> Staged -> Uploading -> Done; failures say which half failed ("Download failed: <reason>" vs "Upload failed: <reason>"); each `UD` sentinel error maps to its own message (test per sentinel).
   - **F5 Retry for URL items** (WF-02): Retry re-runs acquisition + upload with the same item ID, offered ONLY when there is no Telegram outcome-unknown for that item (SEC-20 stays T). Remove `retryable:true` anywhere Retry is not real.
   - **F6 Drive switch mid-batch** (P2-10, VM-18): remaining items become "Paused - drive changed" and resume when the original drive is active again, or the user cancels them; never silently `not_sent`. Test both.
   - **F7 Staging hygiene** (SEC-16, SEC-19): write `<random>.part`, rename on success; abandoned stages expire - (RD) sweep at startup and hourly, TTL 24 h, only app-owned names. Tests: crash leaves .part -> sweep removes it; a live upload's file is never swept (SEC-18).
   - **F8 Content checks** (SEC-13, SEC-14, P6-09, P6-16, VM-30): sniff the first 512 bytes in Go (`http.DetectContentType` + a small magic table for archives/video). (RD) mismatch with the name/MIME -> warning badge in review and Activity, not a block; HTML when the user expected a file -> block (already ARC-01). SVG from URL / data URI: stored as a file, never rendered inline as a preview.
   - **F9 Network policy decisions** (RD, owner may override): SEC-03 refuse the WHATWG Fetch "bad ports" list (25, 6379-like etc.; copy the list from the Fetch standard with a link) on any host; SEC-07 refuse an https->http redirect; SEC-09 (B-2) replace the fixed 30-min total timeout with an idle timeout (60 s with no bytes) + the 2 GB cap, so slow-but-moving links finish. Tests for each.
   - **F10 E2E** (P2-14, P6-18): `frontend/e2e/url-import.spec.ts` (Playwright, mocked backend like the other specs): paste multi-URL list -> preflight states -> deselect -> confirm -> Activity states; partial failure; duplicate names (two `a.mp4`, P2-11); queue full; drive switch pause; DataTransfer drop of files + `text/uri-list`; ClipboardEvent PNG paste (P6-13); both C-U3-7 modes.
4. **V - spec verification:** remaining SPEC-MATRIX rows to **T** or **D**. Order: security (SEC-*, VM-05/07/09/10/30) -> data integrity (P1-08, P1-12, SEC-10/16/18/19) -> behaviour -> the rest.
5. **X - adversarial bug hunt** (list in REVIEW 11:45 UTC; start with R-U3-9: drop Cf/Zl/Zp except ZWJ U+200D / ZWNJ U+200C, tests with invisible-format names + emoji-family + Persian names).
6. **T - translations:** every string on `## Strings to localize` incl. DO:212 overlay title, C-U3-7 setting, F1/F4/F6/F8 strings; every catalog, same keys, English fallback listed as `untranslated`.
7. **Sweep:** U1-U3 + F together.
8. **Phase Z - rigorous final testing (NEW)** - on the final code head, nothing else changing:
   - Z-1 **Go fuzz targets** with seed corpora (seeds run in the normal test job): `safeURLDownloadFilename`/`SafeURLImportDisplayName` (invariants: no separators, no control/bidi, not a Windows device name, <=180 bytes, valid UTF-8, never empty); Content-Disposition parsing; URL validation; the IP policy (`TestPublicInternetIPPolicy` as a property: any address in a blocked range is refused, IPv4-mapped/6to4/NAT64 forms included). The reviewer runs them longer on a separate runner and files crashes as DEFECTs.
   - Z-2 **Frontend property tests** (Vitest, seeded random inputs, no new dependency unless already present): drop-payload parser on random `text/uri-list`/`text/plain` mixes; URL list model (IDs stay unique and stable across random add/remove/edit sequences).
   - Z-3 **Mutation check:** name the test that fails for 10 critical lines (scheme check, user-info check, private-IP check, redirect revalidation, byte cap, Content-Length mismatch, sanitizer bidi/control drop, device-name check, stage cleanup, C-U3-7 mode switch); prove at least 5 on throwaway branches `mut/pr3-<n>` (never this branch), record the red run ids, delete the branches.
   - Z-4 **Three consecutive full CI runs green on the same final head** (re-runs, not new commits); darwin/iOS/WebKit green or BLOCKED with reason. Any flake = DEFECT.
   - Z-5 **Race detector** `-count=3` over services/file and internal/app URL-import code.
   - Z-6 **Manual steps per OS** for the owner (PASS / FAIL / BLOCKED): real public URLs (a big file, a redirecting link, a Content-Disposition name), drag from a browser tab, paste a screenshot.
9. **Wrap-up:** `docs/architecture/url-import.md`, SPEC-MATRIX final counts, proposed PR-body text in AGENT-LOG (list every (RD) decision under "Decisions to confirm"). Then `## READY FOR REVIEWER <UTC> <SHA>` - only when SPEC-MATRIX has no U/P/M/C rows and Z-4 is recorded.

## Evidence rules
- A test counts only if it fails without the change; say in the commit body how you know.
- No "verified" claims without a CI run id that shows the job green on that exact head.
- If CI is red because of your code, that is the top item.

## Merge and status words: owner only
- Never merge, squash, close, approve, retarget or mark this or any PR ready for review. Merging is Deepesh's decision alone.
- Commit messages stay factual; status words go in AGENT-LOG only.

Not in this PR: research phases 3, 4 and 5 (yt-dlp / page resolution, aria2c / resumable acquisition, FFmpeg), cookies or logins, channel monitoring, browser extensions, the `retry-recovery/` proposal.

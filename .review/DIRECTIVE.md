# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-09 11:45 UTC (supersedes 10:45 UTC). Changes: **D-U3-5 and D-U3-6 closed; NEW DEFECT D-U3-7 (bidi/C1 control characters in downloaded names + one shared Windows device-name list) is queue item 1.** C-U3-7 owner ruling (1b) unchanged. Everything else unchanged: much more aggressive testing, bug hunting and verification; PR #3 must satisfy the public-shed-1 spec.

Read `.review/START-HERE.md` first (owner rules: small pushes, never more than ~10 minutes unpushed, rolling state entry, AGENTS.md checks), then this file.

## Queue (in order)
1. **DEFECT D-U3-7 (REVIEW.md 11:45 UTC):** `safeURLDownloadFilename` keeps Unicode bidi controls (U+202E etc.) and C1 controls; use one Windows device-name list (`mountpath.IsWindowsReservedComponent` + CONIN$/CONOUT$). Tests first (named in REVIEW), one small code push. R-U3-8 (double percent-decoding) in the same push only if trivial. D-U3-4, D-U3-5, D-U3-6 are closed.
1b. **C-U3-7 - OWNER RULING 2026-12-09 16:13 IST: build BOTH behaviours, chosen in Settings** (details in REVIEW.md 10:45 UTC). Setting "Dropped and pasted files": **Review before importing** (default, matches spec 02-workflow / 00-master) or **Import immediately** (today's behaviour). Tests first for both modes. SPEC-MATRIX row C-U3-7 -> T when done.
2. **U3 finish** (as before) and confirm R-U3-3 with a test where a stale `dragState` + a real `text/uri-list` drop still imports.
3. **V - spec verification (the big one):** work through `.review/SPEC-MATRIX.md` row by row until every row is **T** or **D**. Order: security rows (SEC-*, VM-05/07/09/10/30) -> data-integrity rows (P1-08, P1-12, SEC-10/16/18/19) -> behaviour rows (P1-02, P2-02/04/10/11, P6-06/09/12/13/16/17) -> E2E (P2-14, P6-18) -> the rest. For each row: read the spec text, write the test FIRST and confirm it fails on the current code (say so in the commit body), then fix. Update the row's Status/Evidence in the same commit. Anything you think should not be built: OWNER QUESTION in AGENT-LOG, row stays open.
4. **X - adversarial bug hunt:** for each case write a test or a written reason it cannot happen, in `### Bug hunt X` in AGENT-LOG: slow server (1 byte/s) and stalled body; server that lies about Content-Length both ways; redirect loop; redirect to `localhost` via a public DNS name; IPv6 literal + zone id; IDN / punycode host; URL with 8 KiB-1 / 8 KiB+1 bytes; 21 URLs; same URL twice in one batch; two batches back-to-back; cancel at 0%, 50%, 100% of download and during upload; logout and app quit during staging; disk full mid-write; staging dir deleted mid-download; file names with emoji, RTL marks (now D-U3-7), 255-byte names, trailing dots/spaces; zero-byte file; HTML error page with 200 status; drop of 1,000 files; paste of a 100 MB image; a drop while another drop is still staging; a DNS answer mixing a public and a private address (REVIEW 10:20 UTC). Also: the same name rules must apply to dropped browser files and `data:` URLs (check they go through the same sanitizer; test one bidi name on each path).
5. **T - translations:** everything on `## Strings to localize` (include the DO:212 overlay title and the new C-U3-7 setting strings), every catalog, same keys, English fallback listed as `untranslated`.
6. **Sweep:** U1-U3 together (as before).
7. **Wrap-up:** `docs/architecture/url-import.md`, manual test steps per OS (PASS / FAIL / BLOCKED), SPEC-MATRIX final counts, proposed PR-body text in AGENT-LOG. Then `## READY FOR REVIEWER <UTC> <SHA>` - only when SPEC-MATRIX has no U/P/M/C rows.

## Evidence rules (stricter from now)
- A test counts only if it fails without the change. For each new test say in the commit body how you know (reverted the line / ran on the parent / reason).
- No "verified" claims without a CI run id that shows the job green on that exact head.
- If CI is red because of your code, that is the top item, before anything else.

## Merge and status words: owner only
- Never merge, squash, close, approve, retarget or mark this or any PR ready for review. Merging is Deepesh's decision alone.
- Commit messages stay factual; status words go in AGENT-LOG only.

Not in this PR: research phases 3, 4 and 5 (yt-dlp / page resolution, aria2c / resumable acquisition, FFmpeg), cookies or logins, channel monitoring, browser extensions, the `retry-recovery/` proposal.

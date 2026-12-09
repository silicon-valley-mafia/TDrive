# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-09 07:25 UTC (supersedes 2026-12-08 12:17 UTC). Changes: new `.review/START-HERE.md` (read it first, every session) whose OWNER RULES replace README's CI budget; D1 recorded; queue trimmed to what is left.

Read `.review/START-HERE.md` first, then `.review/README.md` (workflow + gates). Where they differ on CI or pace, START-HERE wins.

## Queue (in order)
0. **D1 (DEFECT, REVIEW.md 2026-12-09 "run 48247417007"):** fixed by your `4355625` ("U3: correct URI-list test separators"). Its run 48251548361 was in progress at 07:25 UTC. When it finishes, record every job in AGENT-LOG. If anything is red because of code, that is your top item. Meanwhile go on with item 1 (rule 3: never idle while CI runs).
1. **Fix the AGENT-LOG time error:** append one correction line for the entries dated `2026-12-09 18:52 UTC` (`### Baseline` / `### Design`) giving their real push times from `git log`.
2. **U3 - browser drag-and-drop + paste: finish** what is left (drop zone feedback, chunked bridge / native path staging, link-only drops -> U1/U2, paste only on the focused import surface, Go-side limits, object URLs revoked). Tests: Vitest payload classification (files, uri-list, plain-text URL, plain-text non-URL, `blob:` URL, empty, too many items) and Go chunked-staging tests (order, cancel mid-transfer, size cap, cleanup). Then `### Bug hunt U3`.
3. **T - translations:** everything on `## Strings to localize`, in every catalog the repo has, same keys everywhere, UTF-8-safe; English fallback where unknown, listed as `untranslated`.
4. **Sweep:** bug-hunt U1-U3 together (cancel during staging, app quit mid-download, two imports of the same URL, logout during import, disk full).
5. **Wrap-up:** `docs/architecture/url-import.md` (what shipped, limits, what is not supported), manual test steps per OS (PASS / FAIL / BLOCKED), proposed PR-body text in AGENT-LOG. Then `## READY FOR REVIEWER <UTC> <SHA>` and heartbeat-only.

## Merge and status words: owner only
- Never merge, squash, close, approve, retarget or mark this or any PR ready for review. Merging is Deepesh's decision alone.
- Commit messages stay factual; status words go in AGENT-LOG only.

Not in this PR: research phases 3, 4 and 5 (yt-dlp / page resolution, aria2c / resumable acquisition, FFmpeg), cookies or logins, channel monitoring, browser extensions.

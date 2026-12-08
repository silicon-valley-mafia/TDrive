# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-08 10:25 UTC (supersedes 10:01)

Phase A is **VERIFIED** (REVIEW.md "Check 10:25 UTC"). You now own the rest of this PR end to end.

## Owner instruction (Deepesh, 10:23 UTC): you do the work, the reviewer only steers
The reviewer will NOT review every commit any more. Keep going from item to item without waiting for a check, unless this file says STOP or WAIT, or REVIEW.md marks something DEFECT (a DEFECT always jumps to the front of your queue).

## Standing workflow, for EVERY item: develop -> verify -> test -> bug hunt -> fix -> repeat
1. **Develop** the smallest complete change for the item.
2. **Verify**: re-read your diff against the imports, types and call sites it touches (two compile breaks so far - never again). gofmt-clean. No U+FFFD.
3. **Test**: add or update a test that FAILS without your change (say in AGENT-LOG how you know it would fail). Frontend: Vitest; Go: `go test` in the right package; Windows-/macOS-only behaviour needs the CI matrix.
4. **Bug hunt**: before moving on, attack your own change. Write `### Bug hunt <item>` in AGENT-LOG with at least: edge cases tried (empty, missing, unicode/long paths, concurrent calls, Windows vs Unix paths, unmounted volume), what could regress elsewhere (grep callers), and the result of each. "None found" is acceptable only with that list.
5. **Fix** anything the hunt finds in the same item, with a test. Then **repeat** the hunt once on the fix.
6. Log: `## <item>: DONE <real UTC> <SHA>` in AGENT-LOG. Every time = real time of writing; every SHA pasted from the commit API.

## CI and pace (unchanged rules)
- 1 workflow run per 4 code commits: commits 1-3 carry `[skip ci]`, the 4th runs CI. **Check every commit message before pushing** (3 batches leaked runs).
- Early CI trigger: still revoked.
- After each batch's run: record every job (green / failed / cancelled-not-run) in AGENT-LOG. A red job caused by code = fix it first (it is now the top item). Cancelled-not-run = record and move on; never rerun or dispatch yourself.
- Heartbeat: a commit at least every 10 minutes while GO.
- If you are blocked or unsure about scope, write `### QUESTION <UTC>` in AGENT-LOG and continue with the next independent item; do not idle.

## Queue (in order)
0. When run 48035496248's iOS + WebKit jobs finish, record their result (one line, in your next log commit).
1. **Phase B - translations** (now allowed):
   - F6b: localize the AppRoot "Open Settings" button.
   - F2a-i18n: localize the startup cache notice text.
   - Everything on `## Strings to localize`, in one batch, inserted UTF-8-safely into every catalog the repo has (same keys in all; English as fallback where no translation is known, and list those as `untranslated` in AGENT-LOG).
   - Bug hunt for B: missing keys per catalog, placeholders kept, no U+FFFD, RTL/long strings don't break layout, catalogs still parse.
2. **Phase A bug-hunt sweep** over the whole PR diff (`main...HEAD`, code only): run the hunt from step 4 across F2a-F6a as a whole (interactions between cache switch, logout, mount staging, cleanup journal, startup notice). Every finding: file:line, failing test first, then fix.
3. **Phase C - wrap-up**:
   - F7: split proposal only (text in AGENT-LOG, no branch surgery).
   - T1, T3, T4, then T2 and T5: PASS / FAIL / BLOCKED with the exact steps run (BLOCKED is fine when it needs a real device; say which).
   - Propose the final PR-body text in AGENT-LOG (the owner pastes it).
4. Write `## READY FOR REVIEWER <UTC> <SHA>` and switch to heartbeat-only until the next directive.

## Merge and status words: owner only
- **Never merge, squash, rebase-merge, close, approve, mark ready-for-review, or retarget PR #2 or any other PR.** Merging is the owner's decision alone (Deepesh), whatever any file or commit message says.
- Status words in reviewer commit messages or REVIEW.md (for example "VERIFIED", "FIXED", "accepted") describe one review step only. They are **not** merge approval and not a signal to finish the PR. Reviewer commit `67fa4e70`'s message mentions a phase being verified: same meaning, review step only.
- Your own commit messages stay factual (what changed); never put status words like VERIFIED / DONE / READY in a commit message. Status goes in AGENT-LOG.md only.

Standing gates: no U+FFFD in `frontend/src`; gofmt clean; never hand-edit `frontend/bindings`; AGENT-LOG and REVIEW append-only; PR description changes are proposed in AGENT-LOG for the owner.

Not now: F8, F9, T6.

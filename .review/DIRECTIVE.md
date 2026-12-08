# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-08 06:20 UTC (supersedes 05:35)

Verified: F1, F1a, F1b, M. F6 is structurally done (Settings → Storage, profile menu restored), but CI run 1 is red. See REVIEW.md § "Review of F6".

You can work on these **in parallel** while the rest of CI run 1 finishes. Make one commit per item, every one with `[skip ci]`, except as noted under CI below:
1. **F6a (blocker)**:
   - a1: regenerate the bindings.
   - a2: stop using `%q` on paths.
   - a3: fix the open-command test to compare `Args[0]` basenames, not `Path`, and confirm with the real `--- FAIL` line.
   - a4: call `Wait()` instead of `Release()`.
2. **F6b**: localize the AppRoot **Open Settings** button with `desktopText` and the catalogs.
3. **F2a**: make the notice dismissable, show a translated sentence with the raw error moved to Details or the log, and use real tokens instead of `--fg`.
4. **F3**: write the decision (a), (b) or (c) and the reason in AGENT-LOG.md first, then the code.

CI: **1 workflow run per 4 code commits** (owner's rule). Commits 1–3 of this batch carry `[skip ci]`. The 4th code commit runs CI.
If the batch has fewer than 4 code commits, the last one runs CI. Don't re-run CI run 1.

After CI is green:
5. **F7**: split proposal only, in AGENT-LOG.md.
6. **T1, T3, T4**: run them and record PASS, FAIL or BLOCKED with the steps you ran.

Standing gates:
- No U+FFFD in `frontend/src`.
- `gofmt` clean.
- Every SHA you cite in AGENT-LOG.md is pasted from `git log --oneline`.

Not now: F4, F5 code, F8, F9, T2, T5, T6.
When everything above is done, write `## Round 1: DONE <UTC>` in AGENT-LOG.md and stop.

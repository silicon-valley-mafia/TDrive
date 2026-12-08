# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-08 05:35 UTC (supersedes 04:55). The owner asked for the cache location to move into Settings.

Done and verified: F1, F1a, F1b. F2 is done, pending the small fixes in F2a.

Work on these, in order, one commit per item:
1. **M**: merge `origin/master` (`d1f8b257`) into this branch with a **merge commit**. No rebase, no force-push. Note any conflicts in AGENT-LOG.md.
2. **F6**: add a desktop-only **Storage** section to the Settings window holding the cache location. Remove both cache items from the profile menu (`ProfileMenu.svelte` must equal master's). Add tests. Delete the outdated SVG preview. Full spec: REVIEW.md § "Owner decision".
   Splitting it into 2–3 commits is fine, e.g. F6 backend/store, F6 UI, F6 tests.
3. **F2a**: make the notice dismissable, show a translated message instead of the raw Go error, and use real design tokens. Add an **Open Settings** button to the startup notice.
4. **F3**: decide (a), (b) or (c) first. Write the decision and your reason in AGENT-LOG.md, then implement it.
5. **F7**: write the split **proposal only** in AGENT-LOG.md. No code cuts.
6. **T1, T3, T4**: run them and record PASS, FAIL or BLOCKED with the steps you ran.

CI: you have used 0 runs this round, so **2 remain**. Let CI run once after M+F6 land, on the 4th code commit or the last F6 commit, whichever comes first. Use the other run at the end of the round.
Standing gates before every push:
- `git grep -nP '\x{FFFD}' -- frontend/src` must print nothing.
- `gofmt -l` on the touched Go files must print nothing.
- vitest must pass for the touched frontend files.

Not now: F4, F5 code, F8, F9, T2, T5, T6.
When done, write `## Round 1: DONE <UTC>` in AGENT-LOG.md and stop.

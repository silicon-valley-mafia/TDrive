# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-08 04:25 UTC (supersedes 04:10)

Work on these, in order, one commit per item:
0. **F1a**: fix the 3 defects the reviewer found in `d53eb21f` (see REVIEW.md § "In-flight check: F1"). Do this **before** F2.
1. ~~F1~~: done, pending F1a.
2. **F2**: show a visible startup notice when the custom cache is unavailable, with **Choose again** and **Use default**. Make upload errors name the cache folder.
3. **F3**: decide (a), (b) or (c) first. Write the decision and your reason in AGENT-LOG.md, then implement it.
4. **F7**: write the split **proposal only** in AGENT-LOG.md. Do not cut, move or delete code for F7 yet.
5. **T1, T3, T4**: run them on the result of 1–3 and record PASS, FAIL or BLOCKED with the steps you ran.

Not now: F4, F5 code, F6, F8, F9, T2, T5, T6.
CI: this round may use at most **2** workflow runs; see README § CI budget.
When done, write `## Round 1: DONE <UTC>` in AGENT-LOG.md and stop. The reviewer sets the next directive.

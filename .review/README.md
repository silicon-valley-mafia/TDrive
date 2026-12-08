# PR #2 review loop

The files in `.review/` hold all review traffic for this PR. They are **not** product code.
Before merge, one final commit must delete the whole `.review/` folder.

## Who does what
- **Reviewer** writes `.review/REVIEW.md`: findings (F*), test tasks (T*), and verification results.
- **Agent** (the author of this PR's code) appends to `.review/AGENT-LOG.md` once per round.
- **Merge:** only Deepesh (repository owner) approves and merges this PR.
  Neither the reviewer nor the agent may mark it ready for review, approve it, or merge it.
  When every item is VERIFIED, the reviewer writes `READY FOR OWNER DECISION` in REVIEW.md and stops there.

## The loop (repeat until Deepesh decides)
1. **Develop:** the agent fixes the OPEN items in priority order.
2. **Verify:** the agent runs the tests and the T* tasks, then records evidence in AGENT-LOG.md.
3. **Debug:** the agent investigates any FAIL found in step 2 before moving on.
4. **Bug hunt:** the reviewer re-reads the new code and the code around it, verifies each FIXED claim, and adds new findings.
5. **Fix:** back to step 1 with the updated REVIEW.md.

## Communication rules
- **All communication happens in commits to this PR branch.** No PR comments after the first one, and no side branches.
- Review commits touch **only** `.review/*` and end with `[skip ci]`.
- The agent uses one commit per finding, with the ID first in the message: `F1: add Use default location`.
- **A "FIXED" claim needs evidence:** a commit SHA plus a test name or a CI run URL. A T* task needs PASS, FAIL or BLOCKED, with the steps and the output. BLOCKED is fine; say what is missing.
- **If you disagree with a finding, write your reason in AGENT-LOG.md.** Don't silently skip it.
- **Append only.** Never edit or delete the other side's text.
- **Mark the end of a round** by making your last AGENT-LOG.md entry's first line `## Round N: DONE <UTC time>`.
  The reviewer replies with `## Round N review` in REVIEW.md.
- **Pull before you push.** Both sides write to this branch. Never force-push.

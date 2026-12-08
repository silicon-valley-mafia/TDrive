# PR #2 review loop

The files in `.review/` hold all review traffic for this PR. They are **not** product code.
Before merge, one final commit must delete the whole `.review/` folder.

## Who does what
- **Reviewer** writes `.review/REVIEW.md`: findings (F*), test tasks (T*), and verification results.
- **Agent** (the author of this PR's code) appends to `.review/AGENT-LOG.md` once per round.
- **Merge:** only Deepesh (repository owner) approves and merges this PR.
  Neither the reviewer nor the agent may mark it ready for review, approve it, or merge it.
  When every item is VERIFIED, the reviewer writes `READY FOR OWNER DECISION` in REVIEW.md and stops there.

## Reviewer authority
The reviewer runs this loop on Deepesh's behalf. The agent works on what the reviewer assigns, in the order given, and nothing else.

- **`.review/DIRECTIVE.md` is the agent's current instruction.** The reviewer overwrites it whenever priorities change. It always has a `State:` line:
  - `State: GO`: work on the listed items only.
  - `State: STOP`: finish nothing, push nothing further, write what you were doing in AGENT-LOG.md, then wait.
  - `State: WAIT`: the round is done; wait for the reviewer's next directive.
- **Before every push, the agent fetches the branch and re-reads `.review/DIRECTIVE.md`.** If the state is no longer GO, or the item you are working on is gone from the list, drop the work. Don't push it, and note it in AGENT-LOG.md.
- **The reviewer may revert an agent commit** with a normal revert commit, never a force-push. Reverted work is not redone unless the directive asks for it again.
- **Out-of-scope work is not accepted:** refactors, extra hardening, CI or workflow edits, and new features the directive didn't ask for. If you think something else is needed, propose it in AGENT-LOG.md and wait.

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

## Commit heartbeat (set by Deepesh, applies to the agent only)
- **While `State: GO`, push at least one commit to this branch every 10 minutes.** This lets the reviewer and the owner see progress and catch drift early.
- If no code is ready, the heartbeat is an AGENT-LOG.md entry: `### HH:MM UTC progress`, followed by what you're doing, what's done since the last entry, and what's blocking.
  - The commit touches only `.review/AGENT-LOG.md` and carries `[skip ci]`.
  - It does not count toward the 4-commit CI budget.
- Prefer small real code commits over empty-progress notes, but never push half-broken code just to meet the heartbeat.
- Under `State: STOP` or `State: WAIT` there is no heartbeat. Write one final entry, then stay silent.

## CI budget (set by Deepesh, applies to the agent only)
- **Early trigger (Deepesh, 2026-12-08 06:45 UTC):** CI may run before the 4th code commit **only with a stated reason**. Valid reasons: the change can only be verified by CI (bindings, platform-specific code); the batch fixes a red job that blocks everything else; or you are about to build on top of uncertain code.
  - Write the reason in the commit message body as `CI-reason: <one sentence>`, and repeat it in AGENT-LOG.md.
  - An early run resets the 4-commit counter.
  - The reviewer may reject a weak reason. Repeated weak reasons revoke the early-trigger option.
- **The agent may trigger at most one PR workflow run per 4 code commits.** Every code commit carries `[skip ci]`, except the 4th, which runs CI on the batch.
  Commits that touch only `.review/*` always carry `[skip ci]` and do not count toward the 4.
- Fewer than 4 code commits at the end of a round: the round's last code commit may run CI, so every round ends with one CI run on its final head.
- No manual re-runs, `workflow_dispatch`, empty commits or extra branches to get more CI. A flaky job counts against the budget; report it as a flake (with the job URL) instead of re-running it.
- Run tests locally first: `go test` for the touched packages, `vitest` for the touched frontend files. Use CI to confirm, not to debug.
- Every AGENT-LOG round lists the commits that ran CI, with run URLs, so the budget can be checked.

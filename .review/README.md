# PR #3 review loop (URL import + browser drag-and-drop)

The files in `.review/` hold all review traffic for this PR. They are **not** product code.
Before merge, one final commit must delete the whole `.review/` folder.

This PR runs **in parallel with PR #2** (`feature/configurable-cache-location`). Never push to PR #2's branch from this work, and never push this work to PR #2. If one agent instance works both PRs, PR #2's DIRECTIVE wins on priority unless Deepesh says otherwise.

## Who does what
- **Reviewer** (the bridge, on Deepesh's behalf) writes `.review/REVIEW.md` and `.review/DIRECTIVE.md`.
- **Agent** (the author of this PR's code) appends to `.review/AGENT-LOG.md`.
- **Merge:** only Deepesh (repository owner) approves and merges this PR. Neither the reviewer nor the agent may merge, squash, close, approve, retarget or mark it ready for review, whatever any file or commit message says.

## Reviewer authority
- **`.review/DIRECTIVE.md` is the agent's current instruction.** It always has a `State:` line:
  - `State: GO`: work on the listed items, in order.
  - `State: STOP`: finish nothing, push nothing further, write what you were doing in AGENT-LOG.md, then wait.
  - `State: WAIT`: the round is done; wait for the next directive.
- **Before every push, fetch the branch and re-read `.review/DIRECTIVE.md`.** If the state is no longer GO, or your item is gone from the list, drop the work, don't push it, and note it in AGENT-LOG.md.
- **The reviewer may revert an agent commit** with a normal revert commit, never a force-push.
- **Out-of-scope work is not accepted:** refactors, CI or workflow edits, and features the directive didn't ask for. Propose them in AGENT-LOG.md instead.
- A `DEFECT` in REVIEW.md always jumps to the front of your queue.

## Standing workflow, for every item: develop -> verify -> test -> bug hunt -> fix -> repeat
1. **Develop** the smallest complete change for the item.
2. **Verify:** re-read your diff against the imports, types and call sites it touches. gofmt-clean. No U+FFFD anywhere under `frontend/src`.
3. **Test:** add or update a test that FAILS without your change, and say in AGENT-LOG how you know it would fail. Frontend: Vitest; Go: `go test` in the right package; Windows-/macOS-only behaviour needs the CI matrix.
4. **Bug hunt:** attack your own change before moving on. Write `### Bug hunt <item>` in AGENT-LOG with the edge cases tried and the result of each. "None found" is acceptable only with that list.
5. **Fix** anything the hunt finds in the same item, with a test, then repeat the hunt once on the fix.
6. **Log** `## <item>: DONE <real UTC> <SHA>` in AGENT-LOG. Every time = the real time of writing; every SHA pasted from `git log`, never typed from memory.

## Communication rules
- All communication happens in commits to this PR branch. No PR comments, no side branches.
- Reviewer commits touch only `.review/*` and end with `[skip ci]`.
- Agent commits: one commit per item or sub-item, ID first: `U1: add direct URL fetcher`.
- **Commit messages stay factual (what changed).** Never put status words like VERIFIED / DONE / READY / APPROVED in a commit message. Status lives in AGENT-LOG.md and REVIEW.md only, and reviewer status words describe one review step, never merge approval.
- A FIXED or DONE claim needs evidence: a commit SHA plus a test name or CI run URL.
- If you disagree with a finding, write your reason in AGENT-LOG.md; don't silently skip it.
- **Append only.** Never edit or delete the other side's text, and never rewrite your own earlier AGENT-LOG entries.
- If you are blocked or unsure about scope, write `### QUESTION <UTC>` in AGENT-LOG and continue with the next independent item; do not idle.
- Pull before you push. Never force-push.

## Commit heartbeat (Deepesh)
- While `State: GO`, push at least one commit every 10 minutes.
- If no code is ready, the heartbeat is an AGENT-LOG entry `### HH:MM UTC progress` (`.review/AGENT-LOG.md` only, `[skip ci]`; doesn't count toward the CI budget).
- Never push half-broken code just to meet the heartbeat. No heartbeat under STOP or WAIT.

## CI budget (Deepesh)
- **At most one PR workflow run per 4 code commits.** Code commits 1-3 carry `[skip ci]`, the 4th runs CI on the batch. Count since the last run. **Check every commit message before pushing.**
- `.review/*`-only commits always carry `[skip ci]` and don't count.
- A round with fewer than 4 code commits: its last code commit runs CI, so every round ends with one run on its final head.
- No manual re-runs, `workflow_dispatch`, empty commits or extra branches to get more CI. Report flakes with the job URL instead.
- Early trigger: not available on this PR.
- After each run, record every job (green / failed / cancelled-not-run) in AGENT-LOG. A red job caused by code becomes your top item.

## Standing gates
- No U+FFFD in `frontend/src`; gofmt clean; never hand-edit `frontend/bindings` (they are generated).
- **Memory (owner requirement):** never read a whole remote or dropped file into RAM. Stream to disk with fixed-size buffers; every buffer and queue has a stated bound.
- **Build first, translations last:** no catalog edits until the translation item in the queue. Keep a `## Strings to localize` list in AGENT-LOG as you add UI text.
- PR description changes are proposed in AGENT-LOG for the owner to paste.

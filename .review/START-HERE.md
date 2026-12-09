# START HERE - every session, before any other file (PR #3, branch `feature/url-import`)

Written by the reviewer for the owner (Deepesh), 2026-12-09 07:25 UTC. Reviewer-owned: the reviewer updates it, the agent only reads it.
It exists so that NO instruction is lost between sessions. If you only remember one file, remember this one.

**Precedence (highest first):** this file's OWNER RULES -> `.review/DIRECTIVE.md` (current queue) -> `.review/README.md` (workflow + gates).
Where README.md or an older DIRECTIVE says something different about CI or pace (e.g. "1 run per 4 code commits", `[skip ci]` on code commits 1-3), **the OWNER RULES below replace it.**

## Files in `.review/`
| File | Owner | What it is |
|---|---|---|
| `START-HERE.md` | reviewer | this file: standing rules + session checklists |
| `PROMPT.md` | reviewer | the copy-paste prompt that starts each agent session |
| `DIRECTIVE.md` | reviewer | `State: GO / STOP / WAIT` + the queue, in order (overwritten each time) |
| `README.md` | reviewer | the develop -> verify -> test -> bug hunt -> fix workflow, communication rules, standing gates |
| `REVIEW.md` | reviewer | findings, DEFECTs, CI results (append-only) |
| `AGENT-LOG.md` | agent | your log: progress, bug hunts, QUESTIONs, CI job results, handovers (append-only) |

## OWNER RULES (Deepesh) - current, never skip
1. **Heartbeat:** while `State: GO`, push a commit **at least every 10 minutes** (real clock). If no code is ready, push an AGENT-LOG entry `### HH:MM UTC progress` with `[skip ci]`.
2. **CI pace:** **every code commit runs CI** - never put `[skip ci]` on a commit that changes code. **At most ONE code push per 10 minutes.** If more code is ready sooner, keep committing locally and push the batch at the next 10-minute slot; heartbeat in between with log-only `[skip ci]` commits.
3. **Never idle while CI runs.** Start the next independent item locally (or its tests / bug hunt / research) and log progress. When the run finishes, record every job (green / failed / skipped) in AGENT-LOG; a code-caused red job becomes your top item.
4. **Real times and SHAs only:** every time from `date -u +"%Y-%m-%d %H:%M UTC"` at the moment of writing; every SHA pasted from `git log`. Never estimate. (AGENT-LOG has entries dated `2026-12-09 18:52 UTC`, which was in the future when written - append a correction line for them.)
5. **A DEFECT in REVIEW.md jumps to the front of the queue**, before anything in DIRECTIVE.md.
6. **Merge is the owner's alone.** Never merge, squash, close, approve, retarget or mark any PR ready for review.
7. **Commit messages:** item ID first (`U3: ...`), factual, no status words (VERIFIED / DONE / READY / APPROVED). Status goes in AGENT-LOG only.
8. `git pull --rebase` before every push; never force-push; AGENT-LOG and REVIEW are append-only.
9. Work only on `feature/url-import`. Never push to PR #2's branch (`feature/configurable-cache-location`).
10. No CI re-runs, `workflow_dispatch`, empty commits or extra branches. The reviewer re-runs dropped macOS jobs.

## Session START checklist
1. `git fetch origin && git checkout feature/url-import && git pull --rebase`
2. Read this file, then `.review/DIRECTIVE.md`, then `.review/README.md`.
3. `git log --format='%h %cI %s' -15 -- .review/REVIEW.md` and read every REVIEW.md entry newer than your last AGENT-LOG entry - DEFECTs first.
4. Read the last ~80 lines of `.review/AGENT-LOG.md`, especially your last `next-session handover`.
5. Open https://github.com/silicon-valley-mafia/TDrive/actions?query=branch%3Afeature%2Furl-import and record any job results not yet in AGENT-LOG.
6. Append `### <UTC> session start` to AGENT-LOG: head SHA, open DEFECTs, the item you start now. Push it with `[skip ci]` - this is your first heartbeat; the 10-minute clock starts here.

## Session END checklist (also before any long pause)
- Nothing uncommitted: commit and push it (code commits obey rule 2), or describe it precisely in the handover.
- Append `## <UTC> next-session handover`: head SHA, last CI run + result, item in progress and exactly what is left, open QUESTIONs, the next 3 steps.
- Push with `[skip ci]`.

## Current state (reviewer snapshot 2026-12-09 07:25 UTC - DIRECTIVE.md is authoritative)
- Run 48247417007 on `3511ae3` had 1 frontend test RED (`drop-payload.test.ts:57`: `'\\r\\n'` was literal backslash text, not CRLF). Your `4355625` fixes it; its run 48251548361 was in progress at 07:25 UTC.
- The last fully green run before that: `e5ab974`, run 48245717215, 11/11 incl. darwin/arm64 + iOS.
- Queue left: record run 48251548361 -> AGENT-LOG time correction -> rest of U3 -> T (translations) -> Sweep -> Wrap-up (DIRECTIVE.md).

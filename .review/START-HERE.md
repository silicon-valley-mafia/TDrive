# START HERE - every session, before any other file (PR #2, branch `feature/configurable-cache-location`)

Written by the reviewer for the owner (Deepesh), 2026-12-09 07:27 UTC. Reviewer-owned: the reviewer updates it, the agent only reads it.
It exists so that NO instruction is lost between sessions. If you only remember one file, remember this one.

**Precedence (highest first):** this file's OWNER RULES -> `.review/DIRECTIVE.md` (current queue) -> `.review/README.md` (workflow + gates).
Where README.md or an older DIRECTIVE says something different about CI or pace (e.g. "1 run per 4 code commits", `[skip ci]` on code commits 1-3), **the OWNER RULES below replace it.**

## Files in `.review/`
| File | Owner | What it is |
|---|---|---|
| `START-HERE.md` | reviewer | this file: standing rules + session checklists |
| `PROMPT.md` | reviewer | the copy-paste prompt that starts each agent session |
| `DIRECTIVE.md` | reviewer | `State: GO / STOP / WAIT` + the queue, in order (overwritten each time) |
| `README.md` | reviewer | workflow, communication rules, standing gates |
| `REVIEW.md` | reviewer | findings, DEFECTs, CI results (append-only) |
| `AGENT-LOG.md` | agent | your log: progress, bug hunts, QUESTIONs, CI job results, handovers (append-only) |
| `AGENT-LOG-RECOVERED.md` | agent | recovered older log text (read-only history) |

## OWNER RULES (Deepesh) - current, never skip
1. **Heartbeat:** while `State: GO`, push a commit **at least every 10 minutes** (real clock). If no code is ready, push an AGENT-LOG entry `### HH:MM UTC progress` with `[skip ci]`.
2. **CI pace:** **every code commit runs CI** - never put `[skip ci]` on a commit that changes code. **At most ONE code push per 10 minutes.** If more code is ready sooner, keep committing locally and push the batch at the next 10-minute slot; heartbeat in between with log-only `[skip ci]` commits.
3. **Never idle while CI runs.** Start the next independent item locally (or its tests / bug hunt / research) and log progress. When the run finishes, record every job (green / failed / skipped) in AGENT-LOG; a code-caused red job becomes your top item.
4. **Real times and SHAs only:** every time from `date -u +"%Y-%m-%d %H:%M UTC"` at the moment of writing; every SHA pasted from `git log`. Never estimate.
5. **A DEFECT in REVIEW.md jumps to the front of the queue**, before anything in DIRECTIVE.md.
6. **Merge is the owner's alone.** Never merge, squash, rebase-merge, close, approve, retarget or mark any PR ready for review. Reviewer words like VERIFIED / FIXED / accepted describe one review step only - never merge approval.
7. **Commit messages:** item ID first (`R2: ...`), factual, no status words (VERIFIED / DONE / READY / APPROVED). Status goes in AGENT-LOG only.
8. `git pull --rebase` before every push; never force-push; AGENT-LOG and REVIEW are append-only.
9. Work only on `feature/configurable-cache-location`. Never push to PR #3's branch (`feature/url-import`). If one agent instance works both PRs, this PR's DIRECTIVE wins on priority unless Deepesh says otherwise.
10. No CI re-runs, `workflow_dispatch`, empty commits or extra branches. The reviewer re-runs dropped macOS jobs.

## Session START checklist
1. `git fetch origin && git checkout feature/configurable-cache-location && git pull --rebase`
2. Read this file, then `.review/DIRECTIVE.md`, then `.review/README.md`.
3. `git log --format='%h %cI %s' -15 -- .review/REVIEW.md` and read every REVIEW.md entry newer than your last AGENT-LOG entry - DEFECTs first.
4. Read the last ~80 lines of `.review/AGENT-LOG.md`, especially your last `next-session handover`.
5. Open https://github.com/silicon-valley-mafia/TDrive/actions?query=branch%3Afeature%2Fconfigurable-cache-location and record any job results not yet in AGENT-LOG.
6. Append `### <UTC> session start` to AGENT-LOG: head SHA, open DEFECTs, the item you start now. Push it with `[skip ci]` - this is your first heartbeat; the 10-minute clock starts here.

## Session END checklist (also before any long pause)
- Nothing uncommitted: commit and push it (code commits obey rule 2), or describe it precisely in the handover.
- Append `## <UTC> next-session handover`: head SHA, last CI run + result, item in progress and exactly what is left, open QUESTIONs, the next 3 steps.
- Push with `[skip ci]`.

## Current state (reviewer snapshot 2026-12-09 07:27 UTC - DIRECTIVE.md is authoritative)
- Head `c830f92` ("fix: budget concurrent staging and preview buffers", 06:53 UTC). Its run 48247400632: **ALL GREEN, 11/11** incl. darwin/arm64 + iOS (Windows Store sideload skipped by design). Not yet recorded in AGENT-LOG.
- Earlier: `bc5c503`, run 48176650493, also all green (REVIEW `0cf88cf`).
- Done so far: Phase A, Phase B (localization). In progress: Phase R. Left: finish R -> Phase A sweep -> Phase C wrap-up (DIRECTIVE.md).
- Last log entry `## Mandatory next-session handover 2026-12-08T13:04:48.047Z`; nothing logged since, although code was pushed at 06:53 UTC - write a session-start entry with R status first.

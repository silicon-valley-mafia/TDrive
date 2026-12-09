# START HERE - every session (PR #2, branch `feature/configurable-cache-location`)

Reviewer-owned (written for the owner, Deepesh); the agent only reads it. Updated 2026-12-09 08:00 UTC.
It exists so that NO instruction is lost between sessions.

**Your sessions end abruptly, without warning, at any moment.** There is no "end of session" step you can rely on.
So: (a) anything not pushed is lost - commit and push small; (b) **every push carries its own handover** (rule 3);
(c) every session starts by assuming the previous one died mid-item (START checklist).

**Precedence:** OWNER RULES below (process: CI, pace, merge) -> `AGENTS.md` (project rules: code, architecture,
data safety, verification) -> `.review/DIRECTIVE.md` (current queue) -> `.review/README.md` (review workflow).
Where README.md or an older DIRECTIVE differs on CI or pace, the OWNER RULES win. The 4-code-commit CI budget IS an owner rule (rule 2, re-confirmed by Deepesh 2026-12-09 18:11 IST).

## Files
| File | Owner | What it is |
|---|---|---|
| `AGENTS.md` (repo root) | project | TDrive's own agent guide: read-by-task table, working scope, where code belongs, architecture + data safety, conventions, commands + generated files, verification |
| `CONTRIBUTING.md` | project | commit message, PR title and PR body format (AGENTS.md requires reading it) |
| `.review/START-HERE.md` | reviewer | this file |
| `.review/PROMPT.md` | reviewer | the fixed prompt that starts each of your sessions |
| `.review/DIRECTIVE.md` | reviewer | `State: GO / STOP / WAIT` + the queue, in order (incl. the Phase R rulings) |
| `.review/README.md` | reviewer | workflow, communication rules, gates |
| `.review/REVIEW.md` | reviewer | findings, DEFECTs, CI results (append-only) |
| `.review/AGENT-LOG.md` | you | your log, incl. the rolling `state` entries (append-only) |
| `.review/AGENT-LOG-RECOVERED.md` | you | recovered older log text (history only) |

## OWNER RULES (Deepesh) - never skip
1. **Heartbeat:** while `State: GO`, push **at least every 10 minutes** (real clock). No code ready -> push a log-only `### <UTC> state` entry with `[skip ci]`.
2. **CI budget (Deepesh, re-confirmed 2026-12-09 18:11 IST): at most ONE workflow run per 4 code commits.** Code commits 1-3 of a batch end with `[skip ci]`; the 4th code commit runs CI for the whole batch. `.review/*`-only commits always end with `[skip ci]` and never count. GitHub decides from the HEAD commit of a push: the CI commit must be the LAST commit of its push (put that push's state lines inside it, or push the log commit first) - a `[skip ci]` log commit on top silently drops the batch's run. Keep pushing every ~10 minutes; `[skip ci]` code commits are pushed too, they just do not run CI. Waiting for evidence with fewer than 4 code commits: continue with the next item's commits (`[skip ci]`) until the batch is full; never add a run to get evidence sooner. You cannot compile locally, so re-check imports, types and call sites before every commit; a red batch is your top item and its fix starts the next batch.
3. **Rolling handover - in EVERY push** (code or log): append to AGENT-LOG a `### <UTC> state` entry of 3-6 lines: head SHA after this push, item + sub-step, what is done / what is left, the exact next step, open QUESTIONs, last CI run id + result. It goes in the same push (code commit + log commit pushed together, or the log lines inside the code commit). The next session can then start from the newest `state` entry even if this one dies a second later.
4. **Push small:** commit every complete, compiling step (one function + its test, one fix). Never hold more than ~10 minutes of unpushed work. Half-done but compiling is fine if the state entry says what is missing; never push code that breaks the build.
5. **Never idle while CI runs:** start the next independent step locally and keep pushing heartbeats; record every job of each finished run (green / failed / skipped) in the next state entry. A code-caused red job becomes your top item.
6. **AGENTS.md is binding** (owner, 2026-12-09 08:00 UTC) - see "When to re-read AGENTS.md" below.
7. **Real times and SHAs only:** time from `date -u +"%Y-%m-%d %H:%M UTC"` at the moment of writing; SHAs pasted from `git log`.
8. **A DEFECT in REVIEW.md jumps to the front of the queue.**
9. **Merge is the owner's alone.** Never merge, squash, rebase-merge, close, approve, retarget or mark any PR ready for review. Reviewer words like VERIFIED / FIXED describe one review step only.
10. **Commits:** item ID first (`R2: ...`), factual, no status words (VERIFIED / DONE / READY / APPROVED); also follow CONTRIBUTING.md. Pull with rebase before every push; never force-push; AGENT-LOG and REVIEW append-only.
11. Work only on `feature/configurable-cache-location`; never push to PR #3's branch (`feature/url-import`). If one agent works both PRs, this PR's DIRECTIVE wins on priority unless Deepesh says otherwise. No CI re-runs, `workflow_dispatch`, empty commits or extra branches (the reviewer re-runs dropped macOS jobs).

## When to re-read AGENTS.md (rule 6)
- **Every session start** (START checklist step 2): the whole file + CONTRIBUTING.md.
- **Before starting each new item** (DIRECTIVE.md queue entry): its "Read by task" row -> read the linked `docs/architecture/...` guide for that subsystem (memory budget work touches transfers, media streaming, encryption and runtime), plus "Where code belongs" and "Architecture and data safety".
- **Before every code push:** re-check "Commands and generated files" (never hand-edit generated bindings; regenerate as it says) and "Verification" (run what it lists for the files you touched).
- **Every 6th heartbeat (~1 hour) in a long session:** skim the whole file again.
- Write `AGENTS.md checked: <sections>` as one line in the state entry whenever you did one of the above.
- If AGENTS.md conflicts with DIRECTIVE.md on code or architecture, follow AGENTS.md and write a `### QUESTION <UTC>` in AGENT-LOG.

## Session START checklist (assume the last session died mid-item)
1. Fetch, check out `feature/configurable-cache-location`, pull with rebase. A fresh clone has no local leftovers: the pushed branch is the truth.
2. Read: this file, `AGENTS.md`, `CONTRIBUTING.md`, `.review/DIRECTIVE.md`, `.review/README.md`.
3. Look at the last ~20 commits (`git log --format='%h %cI %s' -20`) and read every REVIEW.md entry newer than your newest AGENT-LOG entry - DEFECTs first.
4. Find your newest `### ... state` entry in AGENT-LOG (if older sessions left none, the newest entry of any kind). Code commits pushed after it are the dead session's last work: read their diffs and decide whether that step is finished.
5. Open https://github.com/silicon-valley-mafia/TDrive/actions?query=branch%3Afeature%2Fconfigurable-cache-location and note every finished run whose jobs are not yet in AGENT-LOG.
6. Push `### <UTC> state` (session start): head SHA, recovered item + step, CI results from step 5, `AGENTS.md checked: all`, the next step. `[skip ci]`. The 10-minute clock starts here.

## Current state (reviewer snapshot 2026-12-09 08:00 UTC - DIRECTIVE.md is authoritative)
- Your session is active: `5750859` session start (07:37 UTC), `5400736` R3 deterministic budget stress (code; run 48255519885 queued at 08:00 UTC), `2502de6` audit log.
- Before that: `c830f92`, run 48247400632, ALL GREEN 11/11 incl. darwin/arm64 + iOS.
- Queue: finish Phase R -> Phase A sweep -> Phase C wrap-up (DIRECTIVE.md).

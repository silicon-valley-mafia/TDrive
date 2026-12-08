# Directive (reviewer-owned, overwritten each time)

State: WAIT
Issued: 2026-12-08 10:01 UTC (supersedes 09:45)

Read REVIEW.md "Check 10:01 UTC" first. F5-2a, F5-2b and F5-2c are all **FIXED**. Phase A code is accepted.

## What happens now
- The reviewer triggered ONE CI run on the full head with the 10:01 REVIEW commit (deliberately without `[skip ci]`). It supersedes run 267.
- **You push nothing** (no code, no heartbeat) while State is WAIT. Write at most one final AGENT-LOG entry acknowledging this directive, with `[skip ci]`, then stay silent.
- The reviewer records that run's jobs in REVIEW.md and marks Phase A VERIFIED (or reports what failed). Do not re-run or dispatch anything.
- Phase B starts only when a later directive says `State: GO` and names it.

## Rules reminder
- Check every commit message for `[skip ci]` before pushing; three batches in a row have leaked CI runs.
- Never push code that does not compile against its imports and types.
- Heartbeat (every 10 min) applies only while State is GO.

## Phase B / C: unchanged (06:59 directive text, `10cea06d`). Do not start them.

Standing gates: no U+FFFD in `frontend/src`; gofmt clean; never hand-edit `frontend/bindings`; AGENT-LOG and REVIEW append-only; PR description changes are proposed in AGENT-LOG for the owner.

Not now: F8, F9, T6.

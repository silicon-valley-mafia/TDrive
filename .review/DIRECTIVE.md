# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-08 06:59 UTC (supersedes 06:38)

## Owner rule (Deepesh, 06:34 UTC): build first, translations last
Finish and stabilise all functional work before touching translation catalogs.
- Until Phase B, add **no** strings to `frontend/src/ui/i18n/catalogs/**`.
- New UI text goes in as plain English literals. If the surrounding code already wraps text in `desktopText(...)`/`translate(...)`, keep the call but don't add catalog entries.
- Keep a running list of every new or changed user-facing string in AGENT-LOG.md under `## Strings to localize`, with file and line, so Phase B is mechanical.

## Phase A: build (now)
Done in this batch: #1 `87c5d21d` F6a, #2 `d0b690e1` F2a (reviewed 06:59 UTC, see REVIEW.md: FIXED, awaiting CI run 2).
Do these in order, one commit per item:
1. **F2a follow-ups**, inside your next code commit (no separate CI): F2a-1, a Go test pinning `cacheLocationUnavailableError` output + the stale fixture at `internal/app/cache_location_test.go:677`; F2a-2, `vi.waitFor` around the last assertion of the new "keeps the raw startup error behind Details" test.
2. **AGENT-LOG is append-only for you too.** Fix earlier text with a `### Correction <UTC>` entry, never by editing it.
3. **F3**: write the decision (a), (b) or (c) and the reason in AGENT-LOG.md first, then the code.
4. **F4**: route mount write staging (`backend/mountcontroller/writer.go:82`) through the cache location, or write down why not. List every other disk-heavy path and where it lands.
5. **F5**: logout must complete best-effort when the cache volume is missing. Clean the previous cache location at full logout or on switch.

CI: 1 workflow run per 4 code commits (owner's rule). `87c5d21d` is #1 of this batch, so the 4th code commit runs CI and the others carry `[skip ci]`.
An early run is allowed only with a `CI-reason:` line (README § CI budget). Finishing F6a qualifies, since the bindings can only be verified by CI.
Heartbeat: at least one commit every 10 minutes while GO (README § Commit heartbeat).

## Phase B: translations (only after Phase A is green and the reviewer has marked it VERIFIED)
- **F6b**: localize the AppRoot "Open Settings" button.
- **F2a-i18n**: localize the notice text.
- Everything on the `## Strings to localize` list, in one batch, inserted UTF-8-safely.

## Phase C: wrap-up
- **F7**: split proposal only.
- **T1, T3, T4**, then T2 and T5: record PASS, FAIL or BLOCKED with the steps you ran.

Standing gates:
- No U+FFFD in `frontend/src`.
- `gofmt` clean.
- Every SHA you cite is pasted from `git log --oneline`.
- Never hand-edit `frontend/bindings`.

Not now: F8, F9, T6.
When Phase A is done, write `## Phase A: DONE <UTC>` in AGENT-LOG.md and wait for the reviewer.

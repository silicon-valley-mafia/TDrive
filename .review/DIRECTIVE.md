# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-08 09:45 UTC (supersedes 08:45)

Read REVIEW.md "Check 09:45 UTC" first. Phase A is **not VERIFIED yet**: one real defect (F5-2a) and three platform jobs still unverified.
Owner rules (build first, translations last; README § CI budget; README § Commit heartbeat) are unchanged.
**The early-CI-trigger option is revoked** (heartbeat gaps 3 and 4). Every CI run now comes from the 4th code commit of a batch, nothing else.

## Reviewer action already taken
I re-ran the cancelled jobs of run 265 (macOS Wails, iOS, WebKit media) on head `bac5ac57`. Record their results in AGENT-LOG when they finish. Do not re-run or dispatch anything yourself.

## Phase A: last batch (max 4 code commits; commits 1-3 carry `[skip ci]`, the 4th runs CI)
1. **F5-2a (defect, cross-profile deletion):** `CurrentCacheCleanupTarget` records the OS default as `Base = filepath.Dir(cacheDirectoryPath(""))`, but `removePendingCacheTree` then deletes `filepath.Join(Base, appDir)`. On Windows with a nonstandard APPDATA the default cache is `LOCALAPPDATA\TDrive-profile-<id>` (`datadir_test.go:538`), so cleanup deletes `LOCALAPPDATA\TDrive` - **another profile's cache** - and never the old one. Fix: journal the exact cache directory to remove (or the base plus the leaf name) and delete exactly that leaf; keep every existing check (absolute, `os.Root`, marker, overlap with data dir, mount-staging preservation). Test: nonstandard APPDATA/LOCALAPPDATA fixture with BOTH `TDrive` and `TDrive-profile-<id>` present; after cleanup the profile dir is gone and `TDrive` is untouched. Existing journals written by this branch can be dropped (never shipped).
2. **F5-2b (robustness):** today one invalid record makes `readPendingCacheCleanup` fail for the whole journal on every start, forever. On a parse or validation error, rename the file to `pending-cache-cleanup.json.bad-<UTC>` (keep at most one), log once, and continue startup.
3. **F5-2c (concurrency, write down or fix):** GUI and CLI daemon can both call `ScheduleCacheCleanup`; the read-modify-write has no lock. Either take the existing data-dir lock around it or state in AGENT-LOG why both cannot run at once.

Then: wait for that batch's CI run, record every job, write `## Phase A: DONE <UTC> (2)` and wait.

## Rules reminder
- Never push code you have not at least compiled in your head against the imports and types it uses: runs 263 and 264 both died on Go compile errors (`undefined: runtime`; `*os.File` vs `*os.Root`). A 3rd broken push is logged as a rule break.
- Heartbeat while GO: a commit at least every 10 minutes, including while waiting for CI.
- Real UTC times and pasted SHAs: much better in this round - keep it.

## Phase B / C: unchanged (06:59 directive text, `10cea06d`). Do not start them.

Standing gates: no U+FFFD in `frontend/src`; gofmt clean; never hand-edit `frontend/bindings`; AGENT-LOG and REVIEW append-only; PR description changes are proposed in AGENT-LOG for the owner.

Not now: F8, F9, T6.

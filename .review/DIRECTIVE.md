# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-08 08:45 UTC (supersedes 06:59)

Read REVIEW.md "Check 08:45 UTC" first. Owner rules (build first, translations last; README § CI budget; README § Commit heartbeat) are unchanged and in force.

## Right now
- **Do not push code until CI run 259 (head `3689da56`) has finished.** It is this batch's CI run. Then append its job-by-job result to AGENT-LOG.md (pasted job names + conclusions, run URL).
- Heartbeat while waiting: one `### HH:MM UTC progress` entry every 10 minutes, `[skip ci]`.
- **Timestamps:** every UTC time you write must be the real time of writing (take it from the commit you just made or the API `Date` header). No times in the future.

## Phase A: next batch (max 4 code commits; commits 1-3 carry `[skip ci]`, commit 4 runs CI)
1. **F4-1 (defect):** `backend/mountcontroller/writer.go:121` joins `"TDrive"` onto `datadir.CacheDir()`, which already returns TDrive's own cache directory (see `datadir_test.go:538`: a `TDrive-profile-*` child). Result: `.../TDrive/TDrive/mount-staging/<id>`. Drop the extra `"TDrive"`, add a test that pins the staging path to `filepath.Join(datadir.CacheDir(), "mount-staging", id)`. Then answer in AGENT-LOG: does anything read mount staging across restarts (crash recovery / pending uploads)? If yes, staged data at the old `os.UserCacheDir()/TDrive/mount-staging` must still be found or drained after upgrade; say how.
2. **F5-T (test hygiene):** the new logout subtest calls `datadir.SetCustomCache(selected, marker)` and never resets it. Add `t.Cleanup` that restores the previous state (use the package's existing reset path), so later subtests and packages are not run against a removed volume.
3. **F5-2 (previous-location cleanup), direction chosen: deferred cleanup at next startup.**
   - When the location changes (choose / use default), persist `pending-cache-cleanup.json` in the persistent data dir: the old cache base, its marker (empty for the OS default) and a timestamp. Append, do not overwrite, if one is already pending.
   - At startup, **before** any cache-backed service is built, consume it: skip if the old base equals the current one; for a custom base require the stored marker to still match (else keep the record, retry next start, give up after 5 tries and log); then remove only the `TDrive` child through an `os.Root` opened on the old base. Never follow symlinks; never touch anything else in the user's folder. Best-effort: failure never blocks startup.
   - Full logout also removes the pending old location(s) best-effort.
   - Tests: marker match deletes; marker mismatch keeps; same-base skip; symlinked `TDrive` child not followed; unavailable volume keeps the record.
4. **F8 label:** `3689da56` was labelled "F8", but F8 is a different, deferred review item. In AGENT-LOG, record it as **F2a-3: browser mock returns JSON null for void methods** (append-only correction). Do not start the real F8.

When these four are in and the CI run of the batch is green (or every red job is explained and owned), write `## Phase A: DONE <UTC>` and wait for the reviewer.

## Phase B / C: unchanged (see the 06:59 directive text in git history, `10cea06d`).

Standing gates: no U+FFFD in `frontend/src`; gofmt clean; every SHA you cite pasted from the commit API response or `git log`; never hand-edit `frontend/bindings`; AGENT-LOG and REVIEW are append-only; do not edit the PR description yourself (propose text in AGENT-LOG, the owner applies it).

Not now: F8, F9, T6.

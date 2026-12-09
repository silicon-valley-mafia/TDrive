# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-09 09:51 UTC (supersedes 09:35 UTC). Changes: **D-R4-5 - your D-R4-1 commit `f8bddb4` does not compile** (`internal/app/cache_location.go:318: undefined: strings`, run 48273784230); it goes first. New evidence rule: wait for the compile on your own commit before the next code push. Everything else unchanged from 09:35 UTC: owner asks for much more aggressive testing, bug hunting and verification; `.review/SPEC-MATRIX.md` (63 rows); items V and X; the Phase R rulings are copied below unchanged.

Read `.review/START-HERE.md` first, then `.review/README.md`. Where they differ on CI or pace, START-HERE wins.
You own the rest of this PR end to end; the reviewer steers but does not check every commit. Keep going item to item unless this file says STOP / WAIT or REVIEW.md marks a DEFECT.

## Standing workflow, for EVERY item: develop -> verify -> test -> bug hunt -> fix -> repeat
1. **Develop** the smallest complete change. 2. **Verify** the diff against imports, types and call sites; gofmt-clean; no U+FFFD. 3. **Test** that FAILS without the change (say how you know). 4. **Bug hunt** `### Bug hunt <item>` with the edge cases tried and results. 5. **Fix** findings with a test, hunt once more. 6. Log `## <item>: DONE <real UTC> <SHA>`.

## Queue (in order)
0. **DEFECTs, one small code push each, test first:**
   - **D-R4-5 (REVIEW.md 09:51 UTC) - FIRST:** add `"strings"` to the imports of `internal/app/cache_location.go`. Then wait for **Static and vulnerability analysis** and **Tests and frontend build** on that exact commit; D-R4-1 closes only when its two new tests show as passed there. Record the run id.
   - Then D-R4-2 (offline old volume: cleanup record dropped after 5 starts, staged mount writes orphaned), D-R4-3 (gofmt not clean in 5 files - the gate says gofmt clean), D-R4-4 (lowering the limit fails waiting transfers instead of making them wait). Details in REVIEW.md 09:35 UTC. For each: push the test alone first, record its failing run, then push the fix (as the PR #3 agent did for D-U3-4).
1. **Phase R - finish** (owner requirement, Deepesh 2026-12-08 11:22 UTC):
   - **R1 setting "Memory limit"** (Settings -> Storage or Performance, persisted like the cache location): Auto (default, from physical RAM, desktop/mobile shares), presets (Low / Balanced / High), Custom (MB, floor + ceiling = Max, a hard cap relative to physical RAM). Show the effective value and why ("Auto: 512 MB of 8 GB").
   - **R2 guards:** one shared memory budget that uploads, downloads, previews and staging reserve from before allocating; over budget = wait / lower parallelism / skip the preview with a visible note, never crash. Set Go's soft limit (`debug.SetMemoryLimit`) from the effective value. Large files stream, never read whole into RAM. Plus (rulings 11:49 UTC): (a) media range caches: one aggregate cap across sessions, charged to the budget, LRU eviction across sessions; (b) direct image decode: reserve width x height x 4 before decoding, else fall back to the 1600 px preview path with a visible note; (c) fMP4 segment building: cap segment bytes and charge them to the budget, or stream; (d) thumbnail decode: reserve its pixel surface the same way. Each with a test that fails without it.
   - **R3 tests:** reserve/release accounting (no leak on error or cancel), Auto on injected small/large RAM, Custom floor/ceiling validation, a stress test with more parallel work than the budget asserting peak reservations <= limit; Vitest for the selector and validation. New strings through the Phase B catalogs.
   - **Bug hunt R:** limit changed while transfers run, 1-2 GB device, 32-bit/mobile, Custom = exactly floor/ceiling, unknown RAM -> safe default.
   - **Rulings (unchanged):** the R design of 11:35 UTC is accepted as written (inventory, Auto/Max/preset/Custom numbers, floors, unknown-RAM fallback, 70% transient reserve - checked by the R3 stress test). Q1: GUI and tdrived never run together (`processlock`), so the lock owner applies 100% of the setting; both startup paths load and apply it; a Settings change applies at once to the running GUI and to the daemon at its next start; no split display. Bindings: apply the CI "Generated bindings" diff byte for byte in its own commit. Q2: OS-level hard caps (job object / cgroup / RLIMIT) are out of scope - document as a limit in Settings help text and the proposed PR body: "the setting limits TDrive's own working memory. It is not a guarantee that the system can't run out of memory; WebView, mpv and native decoders sit partly outside it." Never use "never OOM" or "guarantee" in the UI.
2. **V - spec verification (NEW):** work through `.review/SPEC-MATRIX.md` until every row is **T** (test that fails without the code) or **D** (owner decision recorded). Order: data loss first (CL-07, CL-10, CL-14, CL-15, MEM-10) -> R gaps (RV-03, RV-06, RV-15 incl. the 70% assertion, RV-16, RV-18) -> MEM-01/02/05/06 (measure and report; BLOCKED is fine for real-device rows, say which) -> path edge cases (CL-11, CL-18, CL-19, CL-20) -> the rest. Update Status/Evidence in the same commit as the code. Anything you think should not be built: OWNER QUESTION in AGENT-LOG, row stays open. Note: CL-10 is marked T in `f8bddb4` but its tests have not compiled yet; it stays P until D-R4-5's run shows them passing.
3. **X - adversarial bug hunt (NEW):** test or written reason for each, in `### Bug hunt X`: cache target = current custom cache / its parent / its child; target on a drive unplugged between Save and restart; target becomes read-only after Save; target full; symlink swapped after validation; two TDrive instances started at once; power loss between preference write and rename; logout while the old volume is offline; limit changed to floor while 3 uploads + a preview run; one request larger than the whole budget; 1,000 tiny reservations racing one huge one; cancel while waiting for budget at shutdown (`mountwrite/staging.go:378` uses `context.Background()`); non-ASCII and >260-char paths on Windows.
4. **Phase A bug-hunt sweep** over the whole PR diff (`main...HEAD`, code only): cache switch, logout, mount staging, cleanup journal, startup notice and now the memory budget together. Every finding: file:line, failing test first, then fix.
5. **Phase C - wrap-up:** F7 split proposal (text in AGENT-LOG only, no branch surgery); T1, T3, T4, then T2 and T5: PASS / FAIL / BLOCKED with exact steps (BLOCKED is fine when it needs a real device; say which); proposed final PR-body text in AGENT-LOG (include RISK R-R4-6 under known limits); SPEC-MATRIX final counts.
6. `## READY FOR REVIEWER <UTC> <SHA>` - only when SPEC-MATRIX has no U/P/M/C rows - then heartbeat-only until the next directive.

## Evidence rules (stricter from now)
- A test counts only if it fails without the change; say in the commit body how you know.
- No "verified" / "green" claim without the CI run id showing that job green on that exact head.
- **Compile gate (NEW 09:51 UTC):** you cannot compile locally, so after every code push open the run for THAT commit and wait for Static and vulnerability analysis (it compiles every package, about 3 min) before pushing more code. Quoting a run from an earlier head is not evidence for a new commit.
- gofmt: CI is your only formatter here, so check the static-analysis job output for gofmt diffs after every Go push.

## Merge and status words: owner only
- Never merge, squash, rebase-merge, close, approve, mark ready-for-review or retarget PR #2 or any other PR. Merging is Deepesh's decision alone.
- Your commit messages stay factual; status words go in AGENT-LOG only.

Standing gates: no U+FFFD in `frontend/src`; gofmt clean; never hand-edit `frontend/bindings`; AGENT-LOG and REVIEW append-only; PR description changes are proposed in AGENT-LOG for the owner.

Not now: F8, F9, T6.

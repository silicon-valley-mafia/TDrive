# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-09 07:27 UTC (supersedes 2026-12-08 12:21 UTC). Changes: new `.review/START-HERE.md` (read it first, every session) whose OWNER RULES replace the old "1 run per 4 code commits" CI rules; the old "CI order" block is obsolete (CI has run on every head since); done items removed. The Phase R rulings are copied below unchanged.

Read `.review/START-HERE.md` first, then `.review/README.md`. Where they differ on CI or pace, START-HERE wins.
You own the rest of this PR end to end; the reviewer steers but does not check every commit. Keep going item to item unless this file says STOP / WAIT or REVIEW.md marks a DEFECT.

## Standing workflow, for EVERY item: develop -> verify -> test -> bug hunt -> fix -> repeat
1. **Develop** the smallest complete change. 2. **Verify** the diff against imports, types and call sites; gofmt-clean; no U+FFFD. 3. **Test** that FAILS without the change (say how you know). 4. **Bug hunt** `### Bug hunt <item>` with the edge cases tried and results. 5. **Fix** findings with a test, hunt once more. 6. Log `## <item>: DONE <real UTC> <SHA>`.

## Queue (in order)
0. **Record run 48247400632** (head `c830f92`: all 11 jobs green, Windows Store sideload skipped) in AGENT-LOG, and write `### R status <UTC>`: which of R1, R2 (a)-(d), R3 and Bug hunt R are done, each with its SHA, and what is left.
1. **Phase R - finish** (owner requirement, Deepesh 2026-12-08 11:22 UTC):
   - **R1 setting "Memory limit"** (Settings -> Storage or Performance, persisted like the cache location): Auto (default, from physical RAM, desktop/mobile shares), presets (Low / Balanced / High), Custom (MB, floor + ceiling = Max, a hard cap relative to physical RAM). Show the effective value and why ("Auto: 512 MB of 8 GB").
   - **R2 guards:** one shared memory budget that uploads, downloads, previews and staging reserve from before allocating; over budget = wait / lower parallelism / skip the preview with a visible note, never crash. Set Go's soft limit (`debug.SetMemoryLimit`) from the effective value. Large files stream, never read whole into RAM. Plus (rulings 11:49 UTC): (a) media range caches: one aggregate cap across sessions, charged to the budget, LRU eviction across sessions; (b) direct image decode: reserve width x height x 4 before decoding, else fall back to the 1600 px preview path with a visible note; (c) fMP4 segment building: cap segment bytes and charge them to the budget, or stream; (d) thumbnail decode: reserve its pixel surface the same way. Each with a test that fails without it.
   - **R3 tests:** reserve/release accounting (no leak on error or cancel), Auto on injected small/large RAM, Custom floor/ceiling validation, a stress test with more parallel work than the budget asserting peak reservations <= limit; Vitest for the selector and validation. New strings through the Phase B catalogs.
   - **Bug hunt R:** limit changed while transfers run, 1-2 GB device, 32-bit/mobile, Custom = exactly floor/ceiling, unknown RAM -> safe default.
   - **Rulings (unchanged):** the R design of 11:35 UTC is accepted as written (inventory, Auto/Max/preset/Custom numbers, floors, unknown-RAM fallback, 70% transient reserve - checked by the R3 stress test). Q1: GUI and tdrived never run together (`processlock`), so the lock owner applies 100% of the setting; both startup paths load and apply it; a Settings change applies at once to the running GUI and to the daemon at its next start; no split display. Bindings: apply the CI "Generated bindings" diff byte for byte in its own commit. Q2: OS-level hard caps (job object / cgroup / RLIMIT) are out of scope - document as a limit in Settings help text and the proposed PR body: "the setting limits TDrive's own working memory. It is not a guarantee that the system can't run out of memory; WebView, mpv and native decoders sit partly outside it." Never use "never OOM" or "guarantee" in the UI.
2. **Phase A bug-hunt sweep** over the whole PR diff (`main...HEAD`, code only): cache switch, logout, mount staging, cleanup journal, startup notice and now the memory budget together. Every finding: file:line, failing test first, then fix.
3. **Phase C - wrap-up:** F7 split proposal (text in AGENT-LOG only, no branch surgery); T1, T3, T4, then T2 and T5: PASS / FAIL / BLOCKED with exact steps (BLOCKED is fine when it needs a real device; say which); proposed final PR-body text in AGENT-LOG.
4. `## READY FOR REVIEWER <UTC> <SHA>`, then heartbeat-only until the next directive.

## Merge and status words: owner only
- Never merge, squash, rebase-merge, close, approve, mark ready-for-review or retarget PR #2 or any other PR. Merging is Deepesh's decision alone.
- Your commit messages stay factual; status words go in AGENT-LOG only.

Standing gates: no U+FFFD in `frontend/src`; gofmt clean; never hand-edit `frontend/bindings`; AGENT-LOG and REVIEW append-only; PR description changes are proposed in AGENT-LOG for the owner.

Not now: F8, F9, T6.

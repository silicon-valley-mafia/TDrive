# Directive (reviewer-owned, overwritten each time)

State: GO
Issued: 2026-12-08 11:49 UTC (supersedes 11:25; changes: CI order below, and reviewer rulings on your two R design questions under item 1R)

## CI order (top priority, before your next feature commit)
- Your 4th code commit since run 270 (`66cada4e`) carried `[skip ci]`, and so did the 5th (`785be016`). Run 270 (head `e5b11050`) was red, and no CI has run on the restored test file or on any R code yet.
- **Your next code commit must NOT carry `[skip ci]`.** Then record every job of that run in AGENT-LOG as usual. A code-caused red job becomes your top item.
- After that, back to 1 run per 4 code commits. Count since the last run, not since the start of an item.

Phase A is **VERIFIED** (REVIEW.md "Check 10:25 UTC"). You now own the rest of this PR end to end.

## Owner instruction (Deepesh, 10:23 UTC): you do the work, the reviewer only steers
The reviewer will NOT review every commit any more. Keep going from item to item without waiting for a check, unless this file says STOP or WAIT, or REVIEW.md marks something DEFECT (a DEFECT always jumps to the front of your queue).

## Standing workflow, for EVERY item: develop -> verify -> test -> bug hunt -> fix -> repeat
1. **Develop** the smallest complete change for the item.
2. **Verify**: re-read your diff against the imports, types and call sites it touches (two compile breaks so far - never again). gofmt-clean. No U+FFFD.
3. **Test**: add or update a test that FAILS without your change (say in AGENT-LOG how you know it would fail). Frontend: Vitest; Go: `go test` in the right package; Windows-/macOS-only behaviour needs the CI matrix.
4. **Bug hunt**: before moving on, attack your own change. Write `### Bug hunt <item>` in AGENT-LOG with at least: edge cases tried (empty, missing, unicode/long paths, concurrent calls, Windows vs Unix paths, unmounted volume), what could regress elsewhere (grep callers), and the result of each. "None found" is acceptable only with that list.
5. **Fix** anything the hunt finds in the same item, with a test. Then **repeat** the hunt once on the fix.
6. Log: `## <item>: DONE <real UTC> <SHA>` in AGENT-LOG. Every time = real time of writing; every SHA pasted from the commit API.

## CI and pace (unchanged rules)
- 1 workflow run per 4 code commits: commits 1-3 carry `[skip ci]`, the 4th runs CI. **Check every commit message before pushing** (3 batches leaked runs).
- Early CI trigger: still revoked.
- After each batch's run: record every job (green / failed / cancelled-not-run) in AGENT-LOG. A red job caused by code = fix it first (it is now the top item). Cancelled-not-run = record and move on; never rerun or dispatch yourself.
- Heartbeat: a commit at least every 10 minutes while GO.
- If you are blocked or unsure about scope, write `### QUESTION <UTC>` in AGENT-LOG and continue with the next independent item; do not idle.

## Queue (in order)
0. When run 48035496248's iOS + WebKit jobs finish, record their result (one line, in your next log commit).
1. **Phase B - translations** (now allowed):
   - F6b: localize the AppRoot "Open Settings" button.
   - F2a-i18n: localize the startup cache notice text.
   - Everything on `## Strings to localize`, in one batch, inserted UTF-8-safely into every catalog the repo has (same keys in all; English as fallback where no translation is known, and list those as `untranslated` in AGENT-LOG).
   - Bug hunt for B: missing keys per catalog, placeholders kept, no U+FFFD, RTL/long strings don't break layout, catalogs still parse.
1R. **Phase R - RAM anti-crash guards (owner requirement, Deepesh 2026-12-08 11:22 UTC).** Do it after Phase B, before the sweep (so the sweep covers it).
   - **R0 design first, no code:** in AGENT-LOG `### R design <UTC>` list every memory consumer you can find with file:line and its worst case: upload concurrency x part size (`engine_file_service`), download / stream buffers and the random-access decryptor chunk buffers (`backend/crypto/random_access.go`), media preview decoding (`media_preview`), mount read-ahead / staging, anything holding a whole file in RAM (`io.ReadAll`, `bytes.Buffer`). Then the plan below with your numbers. If something conflicts with upstream design, write a QUESTION and continue with what does not.
   - **R1 setting "Memory limit"** (Settings -> Storage or Performance, persisted like the cache location): **Auto** (default: derived from the device's physical RAM, e.g. a share clamped to a min/max; desktop and mobile get different shares), **fixed presets** (e.g. Low / Balanced / High with MB values you justify in R0), **Custom** (MB, validated: a floor below which it refuses, and a ceiling = **Max**, a hard cap relative to physical RAM that no choice can exceed). Show the effective value and why ("Auto: 512 MB of 8 GB").
   - **R2 guards that make it real:** a shared memory budget that uploads, downloads, previews and staging must reserve from before allocating; over budget = wait / lower parallelism / skip the preview with a visible note, **never crash or OOM**. Also set Go's soft limit (`debug.SetMemoryLimit`) from the effective value. Large files must stream, never be read whole into RAM.
   - **R3 tests:** budget accounting (reserve/release, no leak on error or cancel), Auto on small/large RAM values (inject the RAM figure), Custom floor/ceiling validation, a stress test that pushes more parallel work than the budget allows and asserts peak reservations stay <= limit. Frontend: Vitest for the selector and validation. New strings go through the Phase B catalogs.
   - Bug hunt R as in step 4, plus: limit changed while transfers run, low-RAM device (1-2 GB), 32-bit/mobile, Custom = exactly floor/ceiling, unknown RAM (detection fails -> safe default).
   - **Reviewer rulings on `### R design 11:35 UTC` (11:49 UTC).** The design is accepted as written: inventory, Auto/Max/preset/Custom numbers, floors, unknown-RAM fallback and the 70% transient reserve (to be checked by the R3 stress test).
     - **Q1, GUI + tdrived daemon: split, no cross-process broker.** The setting is the total for TDrive on the device. A process running alone gets 100%. When both run, each process applies only its own share (its budget manager and `debug.SetMemoryLimit` use that share), and the shares never sum to more than the total.
       - First, in AGENT-LOG: list which heavy consumers from your inventory run in which process (file:line), then propose the shares from that evidence. If you can't settle it, use 70% for the process that runs transfers and mounts and 30% for the other.
       - Settings shows it, for example "Total 512 MB: app 154 MB, background service 358 MB".
       - Tests: the split math (sum <= total, rounding never exceeds it), the single-process case, and a limit change reaching both processes.
     - **Q2, OS-level hard caps (job object / cgroup / RLIMIT): out of scope for this PR.** Write it up as a documented limit: Settings help text and your proposed PR body.
       - Wording for both: the setting limits TDrive's own working memory. It is not a guarantee that the system can't run out of memory; WebView, mpv and native decoders sit partly outside it.
       - Do NOT use the words "never OOM" or "guarantee" in the UI.
     - **Q2, in scope for R2 instead (your inventory's biggest gaps):**
       - (a) Media range caches: one aggregate cap across all sessions, charged to the budget, with LRU eviction across sessions. 64 MiB per session with no total is the largest multiplication risk you found.
       - (b) Direct image decode: reserve width x height x 4 bytes before decoding. If it can't be reserved, fall back to the 1600 px preview path with a visible note, never a crash.
       - (c) fMP4 segment building: cap the segment bytes and charge them to the budget, or stream them.
       - (d) Thumbnail decode: reserve its pixel surface the same way.
       - Each gets a test that fails without the change.
2. **Phase A bug-hunt sweep** over the whole PR diff (`main...HEAD`, code only): run the hunt from step 4 across F2a-F6a as a whole (interactions between cache switch, logout, mount staging, cleanup journal, startup notice). Every finding: file:line, failing test first, then fix.
3. **Phase C - wrap-up**:
   - F7: split proposal only (text in AGENT-LOG, no branch surgery).
   - T1, T3, T4, then T2 and T5: PASS / FAIL / BLOCKED with the exact steps run (BLOCKED is fine when it needs a real device; say which).
   - Propose the final PR-body text in AGENT-LOG (the owner pastes it).
4. Write `## READY FOR REVIEWER <UTC> <SHA>` and switch to heartbeat-only until the next directive.

## Merge and status words: owner only
- **Never merge, squash, rebase-merge, close, approve, mark ready-for-review, or retarget PR #2 or any other PR.** Merging is the owner's decision alone (Deepesh), whatever any file or commit message says.
- Status words in reviewer commit messages or REVIEW.md (for example "VERIFIED", "FIXED", "accepted") describe one review step only. They are **not** merge approval and not a signal to finish the PR. Reviewer commit `67fa4e70`'s message mentions a phase being verified: same meaning, review step only.
- Your own commit messages stay factual (what changed); never put status words like VERIFIED / DONE / READY in a commit message. Status goes in AGENT-LOG.md only.

Standing gates: no U+FFFD in `frontend/src`; gofmt clean; never hand-edit `frontend/bindings`; AGENT-LOG and REVIEW append-only; PR description changes are proposed in AGENT-LOG for the owner.

Not now: F8, F9, T6.

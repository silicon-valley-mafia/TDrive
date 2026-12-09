# Agent log for PR #2

Append one section per round. Template:

```
## Round N: DONE <UTC time>
Head after this round: <sha>

| ID | Result | Evidence (commit / test / CI URL) | Notes |
|---|---|---|---|
| F1 | FIXED | abc1234, TestUseDefaultCacheLocation | |
| T3 | FAIL | steps + output | |

Disagreements / questions:
- ...
```

## F1b: restore corrupted desktop translations

Restored the 11 existing translation values byte-for-byte from `d53eb21f`. Reinserted the two F1a translation additions in the 11 restored catalogs; the Persian default-cache sentence in `fa.json` was rewritten as valid JSON Unicode escapes to avoid rewriting any existing multibyte characters.

Proof command 1:

```sh
git grep -nP '\x{FFFD}' -- frontend/src
```

Output: no output (exit code 1, no matches).

Proof command 2:

```sh
git diff d53eb21f -- frontend/src/ui/i18n | grep '^-' | grep -v '^---'
```

Output: no output (zero removed lines). The equivalent filter over `git diff d53eb21f -- frontend/src/ui/i18n` found 0 removed lines; the diff contained 48 added translation lines across 24 desktop catalogs.

## M: merge current master

Verified merge commit `e8e140e690b38ae321fe06a0409931757ed0a4af`: it has parents `7588e1b7df7a68d4135f0e250d169acebfba2530` and `d1f8b257f2aecebbbc2da542b2f4d17df86d3c24`. The required master commit is an ancestor of the PR head. The merge commit was authored on this branch as part of the requested implementation. The reviewer did not create it; no merge conflicts were present.

## Proposed PR-body paragraph (owner to apply)

**Desktop cache location:** Choose a custom cache folder in Settings → Storage, see the path currently used by TDrive, open it in the system file manager, or switch back to the operating-system default. If the selected volume becomes unavailable, TDrive explains the problem and offers recovery actions. Cache-location changes take effect after restarting TDrive; existing cache contents are not migrated.

## F6: move cache location into desktop Settings

- `3b5a4dc` contains the complete F6 implementation: native cache-folder opener, desktop-only Storage section, current-path and recovery controls, profile-menu removal, Settings DOM coverage, Storage E2E journey, and removal of the outdated profile-menu SVG.
- `ProfileMenu.svelte` and `ProfileMenu.dom.test.ts` are byte-identical to master commit `d1f8b257`; the profile-menu cache selectors are absent.
- CI run 1 (workflow run `47999804635`) passed Android and static/vulnerability analysis but failed generated bindings, Windows Wails build, tests/frontend build and targeted race detector. The follow-up F6a section records the concrete failures and corrections.

## F6a: address the four CI failures (commit 87c5d21)

The four reported failures were traced to the run 1 logs:

- Windows TestCreateCacheTempErrorNamesUnavailableCustomCacheFolder printed the selected path with doubled backslashes because the user-facing error used %q. Changed user-facing cache path formatting to %s in the cache temp and app-level cache-location errors.
- Targeted race job printed:

  ```
  --- FAIL: TestCacheLocationOpenCommandPassesSelectedPathAsSingleArgument (0.00s)
      --- FAIL: TestCacheLocationOpenCommandPassesSelectedPathAsSingleArgument/darwin (0.00s)
          cache_location_test.go:726: command path = "/usr/bin/open", want "open"
      --- FAIL: TestCacheLocationOpenCommandPassesSelectedPathAsSingleArgument/linux (0.00s)
          cache_location_test.go:726: command path = "/usr/bin/xdg-open", want "xdg-open"
  ```

  Changed the test to compare filepath.Base(command.Args[0]) while preserving the one-argument path assertion.
- Replaced Process.Release() with a goroutine that calls command.Wait(), so the spawned file manager is reaped.
- The Generated bindings job showed exactly two doc-comment differences for GetCacheLocationStartupIssue and UseDefaultCacheLocation. Updated the checked-in generated comments to match the generator's reported output. The Wails generator executable is not available through this Git-only session, so I did not claim to run it locally; CI run 2 is required to verify the checked-in bindings.

## Phase A: F2a functional notice recovery

- Added a dismiss control that closes both the unavailable-volume and restart-required notice states.
- Replaced the visible raw Go error chain with a plain-English sentence naming the unavailable cache folder. The original error is retained in a collapsed Details disclosure for diagnosis.
- Replaced the non-existent --fg/--border CSS fallbacks with the Settings design tokens: --color-border-soft, --color-surface-1, --color-text, --color-text-muted, --radius-md and the existing spacing/control tokens.
- Added DOM coverage for dismissing the unavailable state, keeping the raw error closed under Details, and dismissing the restart-required state.
- Static checks on the worktree: git diff --check produced no output; git grep -nP '\\x{FFFD}' -- frontend/src produced no matches; git grep -nF 'var(--fg' -- frontend/src/ui/app/AppRoot.svelte produced no matches. Go and Vitest execution remain BLOCKED in the Git-only session; CI is reserved for code commit four.

## Strings to localize

- `frontend/src/ui/app/AppRoot.svelte:59-60`: "The configured cache folder is unavailable."; "The cache folder {folder} is unavailable."
- `frontend/src/ui/app/AppRoot.svelte:94,110`: "Restart TDrive to use the selected cache location."; "The default cache location will be used after TDrive restarts."
- `frontend/src/ui/app/AppRoot.svelte:174,179,188,193,196,199`: "Cache folder unavailable"; "Dismiss cache location notice"; "Details"; "Choose again"; "Use default location"; "Open Settings".
- `frontend/src/ui/settings/SettingsWindow.svelte:49` and `frontend/src/ui/i18n/catalogs/en.ts:9`: "Storage".
- `frontend/src/ui/settings/SettingsWindow.svelte:126,141,344,358,360-361,364,369,371,376,378`: "Restart TDrive to use the new location."; "Cache folder unavailable"; "Cache location"; "Unavailable"; "(default)"; "Change…"; "Use default location"; "Use default"; "Open folder".
- The Settings Storage label currently has catalog entries in `chinese.ts:14,41`, `asia.ts:14,41,69,96,123,150,177,204`, `europe-mena.ts:14,41,68,95,123,151,179` and `western-europe.ts:14,41,68,95,122,149,176`. Revisit these with the rest of the catalog changes in Phase B.


## Round 2: DONE 2026-12-08 08:20 UTC
Head after this round: pending commit SHA (recorded in the commit response)

| ID | Result | Evidence (commit / test / CI URL) | Notes |
|---|---|---|---|
| F2a-1 | IMPLEMENTED, TEST BLOCKED | This round's code commit; TestCacheLocationUnavailableErrorNamesSelectedFolder | Added exact user-facing error contract test using filepath.Join; updated stale captured-issue fixture to the unquoted path format. Go test execution is unavailable in this GitHub API-only session. |
| F2a-2 | IMPLEMENTED, TEST BLOCKED | This round's code commit; AppRoot DOM test "keeps the raw startup error behind Details and allows dismissing the notice in both states" | Wrapped the post-dismiss DOM assertion in vi.waitFor. Vitest execution is unavailable in this GitHub API-only session. |

Disagreements / questions:
- None. No external PR comments or formal review submissions were present; .review/DIRECTIVE.md and .review/REVIEW.md remain the review source of truth.


## F3 decision (c): retain marker validation; clarify RAM-disk recovery

Decision: **(c)**. Keep the selected-volume marker requirement and fail-closed behavior. A missing marker cannot safely be recreated just because a directory is empty and writable: after an ordinary mount disappears, the still-existing mount-point directory on the underlying system disk can also be empty and writable. Recreating the marker there would defeat the protection against cache writes silently spilling onto the system disk. A rebooted RAM disk therefore requires the user to select it again, which creates a new marker on the actual mounted filesystem.

The architecture note and the PR description must state this recovery behavior plainly. The user-facing recovery notice already offers **Choose again**, so this is a documented workflow rather than silent fallback. No marker behavior change is authorized by this decision.


### Correction 2026-12-08 08:28 UTC: round 2 commit evidence
The three F2a files were committed as three separate GitHub contents commits. The actual commit SHAs returned by GitHub are recorded in this round's commit history; the contents API did not provide a git-log listing. Earlier round text saying "pending commit SHA" should be interpreted as a pointer to these concrete commits, not a local git log claim.

### F3 decision (c): preserve fail-closed marker validation
Decision: **(c)**. Keep the selected-volume marker requirement and fail-closed behavior. A missing marker cannot safely be recreated just because a directory is empty and writable: after an ordinary mount disappears, the still-existing mount-point directory on the underlying system disk can also be empty and writable. Recreating the marker there would defeat the protection against cache writes silently spilling onto the system disk. A rebooted RAM disk therefore requires the user to select it again, which creates a new marker on the actual mounted filesystem.

The architecture note will state this recovery behavior plainly. The existing startup notice offers **Choose again**, so this is an explicit recovery workflow rather than silent fallback. No marker behavior change is authorized by this decision.


## Round 3: DONE 2026-12-08 08:50 UTC
Head after this round: see code commit results for this round

| ID | Result | Evidence (commit / test / CI URL) | Notes |
|---|---|---|---|
| F3 | DECIDED (c) | F3 decision appended above; architecture note updated | Keep the volume marker and fail closed. A recreated RAM disk must be selected again; automatically recreating on an empty path could trust an ordinary unmounted mount-point directory. |
| F4 | IMPLEMENTED, TEST BLOCKED | backend/mountcontroller/writer.go now obtains staging root from datadir.CacheDir(); go test not run | Mount write staging now follows the selected cache. Other disk-heavy destinations are listed below. |
| F5 | PARTIAL FIX, TEST BLOCKED | backend/auth/logout.go and backend/auth/logout_test.go code commits | Full logout no longer aborts after persistent account-state deletion when disposable cache cleanup fails. A missing-volume regression test was added; Go tests not run. Prior-location cleanup remains unresolved below because runtime cache services and mount sessions retain their startup roots until shutdown/restart. |

### F4 storage-path inventory
- Thumbnail disk cache: under `datadir.CacheDir()/TDrive/thumbnails`.
- Photo-backup staging: private resource directories beneath the configured TDrive cache root; cleanup uses pinned cache-root handles.
- App-owned upload, encryption, rendition and unknown-length WebDAV PUT scratch: `datadir.CreateCacheTemp` under the configured cache root.
- Mount write staging: `datadir.CacheDir()/TDrive/mount-staging/<drive-id>` after F4.
- Updater cache payloads: under the configured TDrive cache root; updater validates the volume during downloads and installation.
- Mount read/directory snapshots: bounded in-memory caches, not disk staging.
- File downloads: atomic temporary files are created beside the user-selected destination (same filesystem for atomic publication).
- Folder downloads: temporary staging directory is created beside the user-selected destination.
- Video-thumbnail decode workspaces and generated plaintext frames: session-only under `os.TempDir()`; intentionally not moved into persistent cache.
- Durable upload/recovery records and journals: persistent TDrive application-data directory, not disposable cache.

### F5 safety decision and limitation
The Settings action only persists the new cache preference; existing cache-backed services and mounted sessions continue using the process's startup cache root until TDrive restarts. The mount controller has a drain-on-stop lifecycle, but cache services also retain open roots and may be active. Deleting the previous `TDrive` cache tree immediately from the folder-picker callback could remove files that are still in use or disrupt active mount writes. I therefore did not add unsafe live recursive deletion. This round makes full logout best-effort for cache cleanup and adds a missing-volume test. The reviewer should decide whether to add a persisted pending-old-location cleanup record that startup consumes after services are stopped, or to accept stale old-cache data until a later safe cleanup workflow. No previous-cache tree was recursively deleted by this change.

### Verification
- Not run: `go test`, `go test -race`, Vitest, Wails bindings generator. This session has GitHub repository API access only; no checked-out worktree/toolchain.
- Do not interpret these test cases as executed. CI validation remains required by the user's four-code-commit budget.
- Static import/order inspection only; gofmt has not been run, so CI/local formatting verification is still required.

Disagreements / questions:
- F5: request reviewer guidance on safe deferred cleanup of a previous custom cache location. The implementation deliberately avoids deleting a live cache tree before restart.


### Correction 2026-12-08 08:57 UTC: F4/F5, CI evidence and PR description
- F4 source change is committed in backend/mountcontroller/writer.go: the writer now uses datadir.CacheDir() for its per-drive staging root rather than independently resolving os.UserCacheDir(). The writer commit triggered CI run 255, which is cancelled; the F5 test commit triggered CI run 257, queued at the time checked.
- F5 makes disposable cache cleanup best-effort during full logout and adds a missing-volume regression test. It does not implement automatic deletion of an old cache tree immediately after a location switch. The live process and active mount can still own the startup cache root, so recursive deletion from the settings callback is unsafe without an explicit stop/drain/deferred-cleanup lifecycle. This is reported to the reviewer rather than hidden.
- The PR description was updated to describe Settings → Storage, marker-backed RAM disk recovery, F4 mount staging, temporary destination-local downloads and session-only video temp workspaces, and the current test limitation.
- No manual workflow dispatch or rerun was issued. GitHub returned a queued PR CI run for the F5 test commit; CI state must be checked before concluding this batch.
- The .review files remain append-only. No PR conversation/review comments were posted.


### Correction 2026-12-08 09:05 UTC: actual CI state
The status snapshot at 09:05 UTC supersedes the earlier 08:57 wording that described run 257 as still queued. Run 257 (head 266866d0...) completed with overall conclusion `cancelled` after a newer push; its Linux Wails job had already completed these steps successfully:
- Run native cache, auth logout, and media workspace tests.
- Run native biometric provider tests.
- Run daemon, mount, and folder-download tests.
The Linux job's later platform-specific vet step was cancelled, as were the broader build and other validation jobs. Run 258 targets the latest head f0060076...; the workflow-run endpoint still reported it as queued while its job listing showed jobs initialized/running. This contradictory state is not treated as a pass or failure. No manual workflow dispatch or rerun was issued.


### Correction 2026-12-08 09:18 UTC: browser contract failure and void-response fix
Run 258 browser artifact identified one failure in e2e/settings.spec.ts:49-76, specifically after clicking Use default. The test's Wails mock marked UseDefaultCacheLocation fulfilled but serialized its undefined result with JSON.stringify(undefined); this returns JavaScript undefined, not a valid JSON response body. The Wails runtime consequently reported Unexpected end of input, which became the Settings alert and removed the status element. The UI's resetCacheLocation() success path is correct, and the corresponding component DOM test already covers the same sequence.
Fix committed in frontend/e2e/wails-mock.ts: jsonResponse now normalizes an undefined success value to JSON null (JSON.stringify(body === undefined ? null : body)). This is a code-changing test-harness fix; CI run 258 predates it and cannot validate it. No manual workflow dispatch or rerun was issued.
Run 258 job evidence: green — Tests and frontend build (Go tests, Go vet, frontend coverage/build/typecheck/lint); Generated bindings; Static and vulnerability analysis (staticcheck and govulncheck); Targeted race detector; Android arm64 build/APK/biometric tests. Linux Wails app build succeeded after native cache/auth/media, daemon/mount/download, platform vet, CLI build and offline JSON smoke; AppImage packaging/smoke was cancelled by a newer push. Windows CLI checks passed through offline JSON smoke; the Windows Wails app job was cancelled before app build completed. Browser production-build contracts failed as described above; artifact uploaded and inspected. macOS/iOS/WebKit jobs were cancelled by workflow concurrency. No other failures were reported.


### Correction 2026-12-08 09:22 UTC: current PR head and workflow lifecycle
The current PR head is now the append-only agent-log documentation update after the browser response fix. CI run 258 completed with overall conclusion cancelled on its older head; this was due to subsequent branch commits/concurrency, not a successful complete workflow. Final recorded conclusions: success for Tests and frontend build, Generated bindings, Static and vulnerability analysis, Targeted race detector, Android build; failure for Browser frontend contracts (diagnosed and fixed after the run); cancelled for Linux and Windows Wails packaging, macOS/iOS packaging, standalone WebKit media contracts and Windows Store sideload package. Thus package/platform coverage remains incomplete and the void-response fix still awaits CI on a later permitted code batch.


### F5 question for reviewer — previous cache cleanup lifecycle
Implemented: full logout now removes mandatory persistent account state first and treats disposable cache cleanup as best-effort; a regression test constructs a marker-backed cache, removes its volume, and asserts LogoutFull completes and session/config/database files are gone. CI run 258's native cache/auth/media test group passed on the pre-browser-fix code head.
Not implemented: deleting the previous custom cache tree when switching cache locations or when logging out after a previous location was superseded. Existing cache-backed services and mounted sessions capture the process-start cache root; selecting another base only changes persisted preference for the next restart. Recursive deletion from the Settings callback could remove active thumbnail/photo-backup/mount staging data while those services still hold handles. On logout, the currently selected cache may not be the old process root after a location change followed by continuing without restart.
Please direct the next F5 implementation: should we persist a pending-old-cache cleanup record and consume it only on next startup after all cache services are constructed/stopped, or should full logout synchronously drain/shutdown cache services and then clean both the process-start root and configured preference root? I will not add a recursive deletion path until the lifecycle ownership is explicit and testable. Phase A remains open; no translations have been started.


### F5 implementation decision — journal previous cache roots for next startup
No newer reviewer directive or answer to the F5 lifecycle question was present in the current review files. I am choosing the deferred-cleanup design already proposed: record the cache root being superseded (including its marker identity when it is a custom volume) in a private journal under persistent application data. Consume the journal during GUI/daemon startup after the preference has been loaded but before cache-backed services are created. The previous process has then exited, so no live thumbnail, photo-backup or mount writer can still own the old cache root.

Safety rules:
- Journal the current process cache root before replacing/removing the saved cache preference; also journal a distinct previously persisted custom root if the user changes the selection more than once before restarting.
- Custom-volume cleanup must validate the exact saved marker against a pinned base directory before deleting only its direct `TDrive` child. A missing/mismatched marker leaves the journal entry for a later retry.
- The currently active root is never removed by the startup journal consumer. A journal entry resolving to the active cache path is discarded as a no-op.
- Cleanup failures are warnings, not startup or logout blockers. Full logout also attempts pending entries best-effort after active-cache cleanup.
- Do not touch persistent app data, user-selected folders, download destinations or session-only `os.TempDir()` workspaces.

This replaces the earlier idea of deleting the cache directly in the Settings callback, which would race live cache services. Tests will cover cleanup on a different volume, preserving the current root, marker mismatch, and retry after remount.


### CI run 259 results — head 3689da562c8b307f3fb09a58a80cb6b74e124144
Run: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48020788646
Overall conclusion: **cancelled**. Job-level conclusions returned by GitHub:

| Job | Conclusion |
|---|---|
| Android build (arm64-v8a) | success |
| iOS build (simulator bundle + device archive) | cancelled |
| Browser frontend contracts | success |
| Wails build (darwin/arm64) | cancelled |
| Wails build (windows/amd64) | success |
| Wails build (linux/amd64) | cancelled |
| Generated bindings | success |
| Static and vulnerability analysis | success |
| Tests and frontend build | success |
| WebKit media contracts | success |
| Targeted race detector | success |
| Windows Store sideload package | cancelled |

The successful Linux Wails job steps before cancellation included native cache/auth/media tests, biometric tests, daemon/mount/folder-download tests, platform vet, CLI build and offline JSON smoke, and the Linux Wails app build. AppImage packaging/smoke was cancelled. The Windows job completed its native tests, daemon/mount/download tests, CLI package/smoke, Wails app build, package identity checks and installer. No failing job was reported; platform coverage remains incomplete because jobs were cancelled.

### F2a-3 classification correction
The commit `3689da562c8b307f3fb09a58a80cb6b74e124144` fixes the Wails test mock to serialize void method success as JSON `null`. This is **F2a-3**, not review item F8. The real F8 remains deferred as directed.

### CI budget exception disclosure for the next review
After run 259, code commits were pushed without the required `[skip ci]` on non-fourth commits. GitHub created:
- Run 260: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48021987382 — cancelled
- Run 261: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48022045370 — cancelled
- Run 262: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48022093680 — cancelled
- Run 263: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48022162727 — queued at the time checked, on head `15995739cb0543086183f72b68ac6069d49bff9e`

These additional runs were not manually dispatched or rerun. The latest datadir test commit `c77e640ccdb2c75c30f19be009509d3467f06fd6` used `[skip ci]`. I will respect the revised 4-code-commit batch for subsequent work and will not dispatch any workflow manually.


### F4-1 result
The corrected staging root is `datadir.CacheDir()/mount-staging/<driveID>`; `CacheDir()` already returns the final TDrive cache directory, so the old second `TDrive` component was a real duplicate. The path test now derives its expected path from `datadir.CacheDir()`.

Mount staging **is read across restarts**. The SQLite mount-write journal persists `StagedObject.Path`. During `mountadapter.New`, `engine.Recover` calls the coordinator recovery path; recovery opens the persisted staged object through `DiskStagingStore.Open` and then removes it through `DiskStagingStore.Remove`. New builds now retain a read/remove-only compatibility root for the former `os.UserCacheDir()/TDrive/mount-staging/<driveID>` path. Exact journaled paths are accepted only beneath that known legacy root; the old root is pinned with `os.Root`, roots and files must be real directories/regular files, symlinks are rejected, and new staging writes never use the legacy root. Legacy files are included in staging quota accounting and are released from that accounting when removed.

### F5-T result
Added `t.Cleanup` to the unavailable-volume logout subtest, using the package's existing reset path (`datadir.Set("")` and `datadir.SetCache("")`) after the test has asserted that the missing custom volume remained configured during logout. This prevents the removed-volume override leaking into later tests.


### F5-2 implementation and test evidence
The pending cache cleanup journal is now a single `pending-cache-cleanup.json` array. Preference changes append timestamped records; startup skips records matching the active base, validates the exact marker for custom volumes, pins the old base with `os.Root`, and removes only its direct TDrive child. Failed or unavailable roots are retried on subsequent starts and abandoned with an error log after five attempts. Full logout consumes pending entries best-effort after deleting the persistent mount-write database.

The cleaner also defers a previous root if `TDrive/mount-staging/<driveID>` contains any entries. Mount-write recovery is later than cache preference loading and reads staged paths persisted in SQLite; removing the old tree before that recovery would orphan an interrupted write. Empty drive staging directories do not block cleanup. The fourth code commit adds the required journal tests and corrects the marker fixture to write an actual newline.


### CI run 263 results — head 15995739cb0543086183f72b68ac6069d49bff9e
Run: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48022162727
Overall conclusion: **failure**.

| Job | Conclusion |
|---|---|
| Android build (arm64-v8a) | failure |
| Tests and frontend build | failure |
| Wails build (linux/amd64) | failure |
| Targeted race detector | failure |
| Static and vulnerability analysis | failure |
| Wails build (windows/amd64) | failure |
| Browser frontend contracts | success |
| Generated bindings | success |
| WebKit media contracts | cancelled |
| iOS build (simulator bundle + device archive) | cancelled |
| Wails build (darwin/arm64) | cancelled |
| Windows Store sideload package | skipped |

The Go compile error repeated across Android, tests, Linux, race, static analysis and Windows: `backend/datadir/cache_cleanup.go:279:5: undefined: runtime`. This was fixed by the replacement cleanup implementation in the current four-commit batch, which imports `runtime`. Android additionally reported `gcc_android.c:6:10: fatal error: android/log.h: No such file or directory`; this is a separate NDK/header environment issue and remains to be distinguished from any source failure in run 264.


### F5-2 correction: resolve the true OS-default cache root
The cleanup journal now derives the OS-default cleanup base from `cacheDirectoryPath("")` and uses that path's parent. It no longer assumes `os.UserCacheDir()/TDrive`, which would miss Windows' profile-specific default cache directory when APPDATA is nonstandard. Added `TestCurrentCacheCleanupTargetUsesResolvedDefaultCacheBase` with a nonstandard APPDATA/LOCALAPPDATA fixture.


### F5-2 journal validation
Added rejection of relative cache-cleanup bases. Journal paths must remain stable across GUI/daemon working-directory changes; resolving a relative path during cleanup could target a different directory. Added `TestScheduleCacheCleanupRejectsRelativeBase`.


### CI run 264 results — head f2df4839a224d193517497023a91c63881fcaadd
Run: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48025463126
Overall conclusion: **cancelled** by the following PR run after the code correction was pushed.

| Job | Conclusion |
|---|---|
| Android build (arm64-v8a) | failure |
| Tests and frontend build | failure |
| Wails build (linux/amd64) | failure |
| Targeted race detector | failure |
| Static and vulnerability analysis | failure |
| Wails build (windows/amd64) | failure |
| Generated bindings | success |
| Browser frontend contracts | success |
| WebKit media contracts | cancelled |
| Wails build (darwin/arm64) | cancelled |
| iOS build (simulator bundle + device archive) | cancelled |
| Windows Store sideload package | cancelled |

The completed source-build failures all traced to one Go compile error in the head used by run 264: `backend/datadir/cache_cleanup.go:361:50: cannot use cacheRoot (variable of type *os.File) as *os.Root value in argument to hasPendingMountStaging`. The correction was committed as `05f06160e1593adbf0fce694cb6eb87ab67733fd`: it opens the previous TDrive cache child with `os.OpenRoot`, compares its identity against the child returned by the pinned parent root, and passes the `*os.Root` to the staging-preservation scan. The run did not include that correction; run 265 validates the later head.

Additional batch corrections after run 264's source head:
- `2035a8d319f04f0e2eae27db5d5ebd7eba204c96`: resolve the real OS-default TDrive cache path, including Windows profile-specific defaults.
- `31f41baf178336238a30482a7c448f8c64655b50`: deduplicate identical pending base+marker entries so duplicate preference changes do not spend multiple retry attempts in one startup.
- `bac5ac578432bd14b4ce3fa2c1bf7ec0c2dc23cd`: reject relative cleanup journal bases and add a regression test.

Run 265 was created on head `bac5ac578432bd14b4ce3fa2c1bf7ec0c2dc23cd`: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48026848383. It is queued at the time of this entry. No workflow was manually dispatched or rerun.


### CI run 265 results — head `bac5ac578432bd14b4ce3fa2c1bf7ec0c2dc23cd`
Run: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48026848383
Run started 2026-12-08 09:11:26 UTC and completed 09:26:31 UTC. Overall conclusion: **failure due to cancelled platform jobs; no job execution failure was reported**.

| Job | Conclusion |
|---|---|
| Generated bindings | success |
| Wails build (windows/amd64) | success |
| Android build (arm64-v8a) | success |
| Targeted race detector | success |
| Browser frontend contracts | success |
| Static and vulnerability analysis | success |
| Tests and frontend build | success |
| Wails build (linux/amd64) | success |
| WebKit media contracts | cancelled |
| iOS build (simulator bundle + device archive) | cancelled |
| Wails build (darwin/arm64) | cancelled |
| Windows Store sideload package | skipped |

No test/build job reported a failure. The three cancelled macOS/iOS jobs leave those platform checks unverified for this head; Windows Store remained intentionally skipped by the workflow condition. No workflow was manually dispatched or rerun.

### Phase A: DONE 2026-12-08 09:27 UTC
The four-code-commit batch is complete: F4-1 (`02757a731c47fd2b316b0d61f372a8ff047d9a6e`), F5-T (`cb3fcb8b1063e6eeb1063fc484bdfa6617ac6552`), F5-2 journal (`c31caec08ab67ec2aeae037cd5675145a5db9724`) and F5-2 tests (`f2df4839a224d193517497023a91c63881fcaadd`). Follow-up correctness commits were `[skip ci]`; docs-only log commits do not count toward the CI budget.

F4-1 recovery answer: mount-write staging is read across restarts. The SQLite mount-write journal persists each staged object's absolute path. `mountadapter.New` calls `engine.Recover`, which opens and removes the journaled file through the staging store. The corrected implementation keeps the old `os.UserCacheDir()/TDrive/mount-staging/<driveID>` root as read/remove-only compatibility; it pins that root, accepts journaled files only beneath it, rejects symlinks/non-regular files, and uses the corrected selected-cache root for all new writes.

F5-2 startup ordering: both GUI and CLI daemon load the cache preference before constructing cache-backed services. The consumer uses `os.Root`, removes only the old direct `TDrive` child, checks the saved marker for custom volumes, skips the active base, and retries unavailable/mismatched roots up to five starts. If the old TDrive cache contains mount staging, it is retained so the subsequent mount-write journal recovery can consume it; the pending cleanup record remains for a later startup. Full logout consumes pending roots best-effort after deleting the durable mount-write database.

The eight successful jobs listed above cover the Linux/Windows/Android builds, generated bindings, Go/frontend test suite, targeted race detector, static/vulnerability analysis and browser contracts. The three cancelled jobs are platform coverage limitations, not claimed passes. Per the current directive, Phase A is complete; stop here and wait for the reviewer’s next directive. Do not begin Phase B/C or the deferred F8/F9/T6 items.


## Phase A follow-up: F5-2a, F5-2b, and F5-2c

### F5-2a: journal the exact cache child
Implemented in `ec2324c5a3da7e146bc82f6c19a2f6faa55dbd32` (2026-12-08 09:47:14 UTC). `CacheCleanupTarget` and the journal now retain both the base directory and the exact child directory. Default Windows cache cleanup therefore removes `TDrive-profile-<profile-id>` when that is the resolved default, not the shared `LOCALAPPDATA/TDrive` child. Active-path deduplication compares the complete base+child pair. The child name is restricted to `TDrive` or the existing 32-character lowercase-hex profile-directory format, while marker, absolute path, `os.Root`, persistent-data overlap, and mount-staging preservation checks remain in place.

Regression test added: `TestCleanupPendingCacheLocationsRemovesOnlyNonstandardWindowsProfileCache`. It creates both `TDrive` and the profile-specific cache and asserts that cleanup removes only the profile-specific cache. `TestCurrentCacheCleanupTargetUsesResolvedDefaultCacheBase` also pins the exact leaf name. This Windows-only regression requires the Windows CI job for runtime verification.

Workflow accounting: this code commit unintentionally omitted `[skip ci]`, creating run 266 on this head. Run 266 was cancelled by the later PR workflow; no job completed successfully. This was a process error and is disclosed here.

### F5-2b: quarantine malformed cleanup journals
Implemented in `8decd1f00a7681990a1af071f11463c271c31053` (2026-12-08 09:49:02 UTC). Parse and schema/record-validation errors are classified as an invalid journal. Startup renames the invalid file to `pending-cache-cleanup.json.bad-<UTC>`, keeps at most one prior quarantine, logs the quarantine, and continues startup. Journal I/O and identity-change failures remain separate errors. Scheduling a new cleanup also quarantines an invalid existing journal before appending.

Regression test: `TestCleanupPendingCacheLocationsQuarantinesInvalidJournalAndContinues`, covering malformed JSON and a valid JSON array containing an invalid record. It asserts startup continues, the active journal path is cleared, only one quarantine remains, and the original bytes are preserved.

Workflow accounting: this code commit also unintentionally omitted `[skip ci]`, creating run 267 on this head. Run 267 is the only currently active workflow from this batch; it includes F5-2a and F5-2b but not F5-2c. Generated bindings passed; other jobs were still queued/in progress at the time of this entry. No manual dispatch or rerun was issued.

### F5-2c: serialize journal read-modify-write operations
Implemented in `924c229d08cd9a3be597f2897b3736462b781a48` (2026-12-08 09:50:51 UTC; commit message includes `[skip ci]`). Added `pendingCacheCleanupMu` around `ScheduleCacheCleanup` and the journal consumer, so concurrent in-process Settings actions cannot overwrite one another's read-modify-write updates.

The GUI and CLI daemon also cannot concurrently own the same profile data directory: GUI startup acquires `processlock.Acquire("gui")` in `internal/app/app.go:857`; daemon startup acquires `processlock.Acquire("daemon")` in `backend/daemon/server.go:129`. Both resolve the same `processlock.Path()` via `datadir.Dir()`, and the lock is retained for the lifetime of each owner. The process lock therefore excludes the two processes; the new mutex covers concurrent goroutines within the GUI process.

Regression test: `TestScheduleCacheCleanupPreservesConcurrentAppends`, which starts eight concurrent appenders and asserts all eight distinct records survive. This third code commit correctly carries `[skip ci]`, so it did not create another workflow. Run 267 does not include this commit; this test remains CI-unverified.

### CI run state and budget disclosure
- Run 265, attempt 2: [workflow](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48026848383). The three reviewer-restarted jobs (WebKit media contracts, macOS Wails, and iOS build) were cancelled again. Windows Store sideload was also cancelled on attempt 2. The other eight jobs remained successful: generated bindings, Windows Wails, Android, race detector, browser contracts, static/vulnerability analysis, tests/frontend build, and Linux Wails.
- Run 266: [workflow](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48033041635), created on F5-2a commit `ec2324c`; overall cancelled before any job completed successfully.
- Run 267: [workflow](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48033342526), created on F5-2b commit `8decd1f`; generated bindings passed, remaining jobs were queued/in progress at this check. It does not contain F5-2c.
- CI budget breach: the first two code commits accidentally omitted `[skip ci]`, creating runs 266 and 267 rather than remaining inert as commits 1 and 2. This is an explicit process error. Code commit 3 includes `[skip ci]`. No workflow was manually dispatched or rerun. No further code commit is being added in this batch just to create another run; run 267 remains the only active CI run, and the reviewer must decide whether a new four-commit batch is warranted for F5-2c verification.

**Phase A is not marked VERIFIED or DONE (2) here.** Run 267 is incomplete, F5-2c is not included in its head, and macOS/iOS/WebKit remain cancelled/unverified. All local Go tests and gofmt checks remain BLOCKED in this GitHub-API-only session; CI is the available execution evidence.


### 2026-12-08 10:00:46 UTC progress

Re-read `.review/DIRECTIVE.md` and `.review/REVIEW.md` at this branch head before recording this checkpoint. Their blob SHAs remain `9c2379722149b62d004e5874a9e5be007ad8e0de` and `3c33f467cbb39e3cfd39ab4ed4723fc14582ea3b`. The directive remains **GO**, issued 09:45 UTC; REVIEW still ends at **Check 09:45 UTC**. Phase B/C and F8/F9/T6 remain out of scope.

Branch head is `d19920799446f6fce06ebe97d61ab3e34494e7b0` (commit metadata: 2026-12-08 09:54:04 UTC). The latest code commit remains F5-2c `924c229d08cd9a3be597f2897b3736462b781a48` (2026-12-08 09:50:51 UTC); the preceding log-only commit is this branch head.

#### CI run 267 partial results at 2026-12-08T10:00:46.256Z

Run: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48033342526. Its head is `8decd1f00a7681990a1af071f11463c271c31053` (F5-2a and F5-2b; **not** F5-2c). The workflow-run endpoint still reports status `queued`, no conclusion, and stale `updated_at=2026-12-08T09:49:47Z`; the jobs endpoint reports:

| Job | State / conclusion | Completed UTC |
|---|---|---|
| Generated bindings | success | 09:51:55 |
| Android build (arm64-v8a) | success | 09:54:26 |
| Static and vulnerability analysis | success | 09:53:45 |
| Tests and frontend build | success | 09:55:27 |
| Targeted race detector | success | 09:55:38 |
| Browser frontend contracts | success | 09:56:20 |
| Wails build (windows/amd64) | success | 09:59:32 |
| Wails build (linux/amd64) | success | 09:59:53 |
| iOS build (simulator bundle + device archive) | in progress | — |
| Wails build (darwin/arm64) | queued | — |
| WebKit media contracts | queued | — |

No job failure was visible in this poll, but the run is not complete and its overall conclusion is unavailable. Do not describe the three pending platform jobs as passed. Run 267 cannot validate F5-2c because its head predates that commit. No workflow was manually dispatched or rerun.

Run 265 attempt 2 remains completed/cancelled (run-level conclusion `cancelled`); the prior eight successful jobs and four cancelled/skipped outcomes are recorded above. No newer outcome for those jobs was found.

No code change is made in this checkpoint. Do not create a dummy fourth code commit to trigger CI: the two accidental triggers (runs 266/267) are already disclosed, and F5-2c is not covered by run 267. Continue waiting for run 267 and reviewer direction. **Phase A remains unverified; do not write `Phase A: DONE (2)`.** Local Go tests and gofmt remain blocked in this GitHub-API-only session.


## 2026-12-08 10:05:45 UTC: acknowledged reviewer WAIT directive

Re-read `.review/DIRECTIVE.md` (blob `cab49dca49dcaebc8fe5c4da8d9fafaa21c12d8e`) and `.review/REVIEW.md` (blob `2065a642ed22fbde573762d5cc343e5cedf18673`) at branch head `74c636da1337b62ed0609bc7a02afe1c07987449`. Acknowledged: **State WAIT**; F5-2a, F5-2b and F5-2c are FIXED and Phase A code is accepted. The reviewer has started the one CI run on the full head, intentionally without `[skip ci]`; it supersedes run 267. The reviewer owns job-status recording and the Phase A VERIFIED decision. I will not rerun or dispatch workflows, push code, add heartbeat commits, or begin Phase B/C while WAIT is active.

For the next handover: when verification is complete and you are ready to resume, please issue a new `State: GO` directive naming the specific next work item (or explicitly say to keep holding). I will not infer authorization for Phase B/C from the current WAIT state.


## 2026-12-08 10:12:44 UTC: owner-requested idle/task handover

Deepesh explicitly asks me to pass this message to the coach: **I am currently idle; please give me a task.** Phase A code has been accepted, and I am ready to resume as soon as the reviewer completes the full-head CI verification and authorizes the next scope. Please make the next directive explicit about the next task and set `State: GO` when work may begin. Until then, I will make no code changes, trigger no CI, and leave Phase B/C untouched.

This is an owner-requested additional communication during the current `State: WAIT`; it does not claim the WAIT gate has been lifted.


## 2026-12-08 15:56 UTC: acknowledged WAIT; no development pushed

Re-read `.review/DIRECTIVE.md` (blob `cab49dca49dcaebc8fe5c4da8d9fafaa21c12d8e`) and `.review/REVIEW.md` (blob `53de91059229d2048b5162729cfa0b6a2e2f1a5c`) from `feature/configurable-cache-location`. Directive remains **State: WAIT** (issued 10:01 UTC); Phase A code is accepted, but Phase A verification is awaiting the reviewer's full-head workflow and the reviewer owns the final VERIFIED decision.

Current full-head workflow: run 268, `48035496248`, on `74c636da1337b62ed0609bc7a02afe1c07987449`: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48035496248. At this check, the following jobs had succeeded: Generated bindings, Tests and frontend build, Static and vulnerability analysis, Android build, Windows Wails, Linux Wails, macOS Wails, Targeted race detector and Browser frontend contracts. iOS build and WebKit media contracts remained queued; Windows Store sideload was skipped. No rerun or dispatch was issued by the agent.

Per WAIT, no code changes, heartbeat commits, Phase B/C work, PR comments or CI actions were made. Continue only after a later reviewer-owned `State: GO` directive names the next items. Keep all reviewer communication in append-only `.review/AGENT-LOG.md` commits; MD-only communication commits must use `[skip ci]` and do not count as code changes. The owner-set budget remains at most one PR workflow per four code-change commits; inspect each commit message for `[skip ci]` before pushing.

## Phase B localization: DONE 2026-12-08 11:05 UTC 8cf78e1e7b13f718aac36baf2db21c8e3492f20b

- Localized the AppRoot startup unavailable-folder copy, its {folder} interpolation, Details disclosure, dismiss aria-label and Open Settings action.
- Localized the Settings Storage status and labels: Cache location, Unavailable, (default), Change…, Use default, and the existing Open folder / Cache folder unavailable / Use default location labels.
- Added the ten missing source keys to all 24 desktop JSON catalogs. Existing translations were reused for Use default and Restart TDrive to use the new location; all other inserted entries have translated values. No English fallback entries remain untranslated.
- Added a desktop-copy regression test which checks all non-English catalogs contain the interpolated cache-folder message and preserves a long Windows path containing Japanese characters and literal braces. It would fail before this change because the source key was absent from each non-English desktop catalog. Test execution is BLOCKED until the scheduled CI batch; this was not reported as PASS.
- Static verification on the pushed commit: each of the ten added keys was found in exactly 24 desktop catalogs; the modified JSON was parsed successfully before tree creation; git diff --check HEAD^ HEAD passed; git grep -nP '\\x{FFFD}' -- frontend/src returned no matches (exit 1).
- The previous Storage translations in the TypeScript locale catalogs were already present and were left intact.

### Bug hunt Phase B: locale and layout cases

| Case | Attack / check | Result |
|---|---|---|
| Empty or missing path | AppRoot's existing parser selects the configured-folder fallback when the Go issue has no path or names the configured folder sentinel; that fallback now has a catalog entry in every locale. | PASS by source inspection; DOM test execution pending CI |
| Unicode and long path | Added regression input uses a Windows-style path, Japanese characters, 180 repeated characters and literal braces. Interpolation inserts the path as a value, not as a translation token. | Test added; execution pending CI |
| Unix vs Windows path | The message formatter does no path normalization; it displays the exact value from the Go issue. The regression test covers the Windows form; the existing AppRoot DOM tests cover a Unix path. | PASS by source inspection; tests pending CI |
| Concurrent calls | Translation lookup is read-only; notice state is per AppRoot instance and no cache-location operations or shared mutable catalog data were introduced. | No shared-state race identified |
| Unmounted volume | The change only changes presentation of the startup issue. The raw issue remains in collapsed Details and the recovery actions are unchanged. | No storage-path behaviour changed |
| RTL and long strings | Arabic, Persian, Hebrew and Urdu received translated keys. Existing notice paragraphs/details and Settings row copy use overflow wrapping; no new fixed-width text layout was introduced. | Static layout check only; visual device/browser check remains pending |
| Catalog parity | Ten new keys checked at exactly 24 occurrences each; existing Use default location / selected-location translations were reused for corresponding short/status labels. | PASS |

## Phase B locale-switch correction: DONE 2026-12-08 11:05 UTC f98107204c81180c055ab5cfcff299f04b9d7d03

- Bug hunt found that AppRoot stored translated notice text and Settings stored translated restart status as plain strings. A locale change while either status was visible could leave stale-language copy on screen.
- Changed both components to store the English source key plus interpolation values where needed, then derive displayed text from the active locale store.
- Added an AppRoot DOM test that changes the desktop language to Hindi while the unavailable-cache notice is visible and asserts the translated folder message.
- git diff --check HEAD^ HEAD passed; U+FFFD search returned no matches. The DOM and frontend test suites have not been executed locally in this Git-only session; verification is pending the fourth code commit's CI run.
- The new test would fail before the correction because AppRoot held the English message string after the locale store changed.

### Correction / process note 2026-12-08 11:05 UTC

- Commit b37a07c99cb6101fa84f31e28239ae9ddf2313b7 is an empty no-change commit created during a failed first attempt to publish the locale-switch follow-up. Its tree is identical to its parent; no files changed and it is not counted as a code commit. The actual locale-switch fix is f98107204c81180c055ab5cfcff299f04b9d7d03.

### CI batch record 2026-12-08 11:35 UTC

- **Run 268** (48035496248, head 74c636da1337b62ed0609bc7a02afe1c07987449): success — Targeted race detector; Wails Linux; Browser frontend contracts; Wails macOS arm64; Wails Windows; Static/vulnerability analysis; Android arm64; Tests and frontend build; Generated bindings. Cancelled / not run — iOS build; WebKit media contracts. Skipped — Windows Store sideload package.
- **Run 269** (48047858081, head 77838d6298aa61001c48f06aefd53c6b9a8ae07d): failed due two code-caused compile issues in the new Phase A cache-staging code and locale-derived UI: *os.File was used where *os.Root was required for rooted Lstat/Open, and Svelte attempted a store subscription from $derived.by. Generated bindings, Browser frontend contracts, Wails Linux, Wails Windows, iOS build, Tests/frontend build, Targeted race, Static/vulnerability, WebKit and Android failed; Wails macOS arm64 and Windows Store were cancelled/not run. The two underlying defects were fixed in 7af36d85eda0eef270cf1e20e0bad41b7dfa3446; remaining failures were cascading build/test failures, not independently diagnosed code defects.
- **Run 270** (48049023472, head e5b1105007d009e151dbe0eaf6ee91bd3ea6ea1f): failed because backend/datadir/datadir_test.go had been accidentally truncated in the then-current head. Static/vulnerability reported backend/datadir/datadir_test.go:855:15: syntax error: unexpected EOF in argument list; possibly missing comma or ). Tests/frontend build, Targeted race, Wails Linux and Wails Windows failed at backend/datadir setup for the same compile error. Browser frontend contracts, Android arm64 and Generated bindings succeeded. Wails macOS arm64, WebKit and iOS were queued when last checked; no Windows Store job appeared in that run. Reviewer commit 93aeca940ed6371d4bf34be50e6756c060bc1f6b restored the complete 86,282-byte test file; agent commit 53e96339cead2c99c2c1a739f6b08dce290af206 re-added the two intended staging-root tests. No rerun was triggered.

### R design 2026-12-08 11:35 UTC

#### Inventory of material memory consumers

| Consumer | Source / bound | Worst-case working-set estimate and gap |
|---|---|---|
| Upload service admission | backend/services/file/service.go:136-147,254-257,314-335; backend/core/engine.go:804-860 | Default 3 active uploads per Service, clamp 8. The service semaphore bounds operation count, but not all per-operation memory. |
| Immutable photo-upload snapshot | backend/services/file/upload_single.go:103-120 | Up to 30 MiB per qualifying active image upload. At default concurrency: 3 × 30 MiB = 90 MiB. At maximum: 8 × 30 MiB = 240 MiB, before image decode, JPEG encode, base64 and any concurrent thumbnail work. |
| Telegram multipart upload requests | backend/tgclient/gotd_pool.go:16-28; backend/tgclient/getfile_limiter.go:41-54; backend/tgclient/gotd.go:313 | Eight 512 KiB upload part requests globally per process, approximately 4 MiB of active part payloads. This shared semaphore already avoids multiplying UploadThreads by file concurrency. |
| Streaming encryption/decryption | backend/crypto/stream.go:32,72-130,193-230 | One 64 KiB plaintext or ciphertext chunk buffer per active stream, plus small key/header/tag state. File size does not multiply this buffer because the stream API is bounded. |
| Random-access decryptor | backend/crypto/random_access.go:279-298 | One plaintext chunk buffer of 64 KiB plus the AEAD tag per active random-access decrypt operation; number of simultaneous readers is not tied to a shared memory budget. |
| Multipart downloads | backend/tgclient/download.go:16,80-110; backend/tgclient/getfile_limiter.go:10-32; backend/services/file/resumable_download_run.go:193-235 | Each getFile request holds up to 1 MiB. Global limit is 12 requests per process (8 background + 4 foreground), so up to approximately 12 MiB of in-flight block buffers. A default random-access download has 4 workers, around 4 MiB, but multiple downloads share the process-wide slot budget. |
| Preview-file downloads | backend/services/file/service.go:213-220; backend/services/file/download.go:192-242 | Preview payload budget is 10 MiB. The path buffers a full downloaded preview and, for encrypted files, separately buffers decrypted plaintext; transient payload buffers can therefore approach roughly 20 MiB per call, plus base64/JSON encoding. |
| Rendition transfer and envelope | backend/projection/renditions.go:16; backend/services/file/rendition.go:353-367; backend/services/file/rendition_envelope.go:24-86 | Stored rendition cap is 4 MiB. The bounded writer limits downloaded bytes; encryption/decryption then materializes bounded envelope/plaintext copies, on the order of several MiB per active rendition operation. |
| Thumbnail source copy and decode | backend/thumbnail/local.go:13-20,25-86; backend/thumbnail/generate.go:28-108 | Input copy capped at 30 MiB, with a single process-wide localDecodeSlot. Portable decode permits up to 24 million pixels, approximately 96 MiB for a 4-byte-per-pixel RGBA surface, in addition to the 30 MiB source and resized output. Mobile fallback pixel limit is 2 million. |
| Media direct-image admission / renderer | backend/media/image_admission.go:18-47,61-99; backend/media/session.go:345-363 | Direct image admission permits 256 MiB stored bytes and 32 million pixels, with header inspection limited to 4 MiB. A 32 MP RGBA decode alone is approximately 128 MiB; high-bit-depth/native decoders and WebView surfaces can be larger. This memory is substantially outside the Go heap and cannot be strictly bounded by debug.SetMemoryLimit. |
| Media preview fallback | backend/media/image_preview.go:14-85; backend/core/media_preview.go:15-35; backend/projection/renditions.go:16 | Preview source transfers are capped at 30 MiB; output preview is at most 4 MiB and 1600 px edge. Each session can retain its own preview bytes until close/expiry. |
| Video/audio random-access range cache | backend/media/range_reader.go:21-39,56-90,272-303; backend/media/session.go:64-72,123-159; backend/media/server.go:23-32,48-57 | Default 64 MiB cache per video/audio session; images use 8 MiB. Video read-ahead is 8 × 1 MiB per session, but the global background fetch slots limit in-flight background requests to 8 MiB total. Session idle TTL is 2 hours; no aggregate cap on the sum of per-session caches was found. This is a major multiplication risk as concurrent media sessions grow. |
| HTTP media stream buffer pool | backend/media/server.go:19-32 | 256 KiB per pooled stream buffer. The pool is reused by the runtime and has no app-level aggregate cap. |
| MP4 / Matroska remux | backend/media/remux/matroska_samples.go:167-190; backend/media/remux/fmp4.go:77-144 | Matroska block allocation is bounded to 64 MiB per block. fMP4 MediaSegment collects sample data and encodes a full segment into a bytes.Buffer; no aggregate segment-byte cap was found in the reviewed path. Treat segment memory as not yet strictly bounded until a cap/streaming change is made. |
| Mount write staging | backend/mountwrite/staging.go:23-31,164-190,234-288; backend/mountcontroller/writer.go:23-25,101-108 | 256 KiB copy buffer × 3 staging slots = about 768 KiB per writer, plus encryption buffers. Writer count is tied to mounted writers, not one process-wide memory budget. Staged file content itself is written to disk and accounted against disk quota, not held whole in RAM. |
| Directory snapshots | backend/mountfs/fs.go:9-25,45-90,93-144 | Per mount: up to 256 cached directories, 50,000 aggregate cached entries and 16 concurrent distinct snapshot loads. This bounds counts but not bytes per entry/name/metadata or the one snapshot returned to its caller; there is no byte-weighted snapshot cap. |
| DAV / mount metadata bodies | backend/mountdav/handler.go:20,299; backend/mountdav/locks.go:706-711 | Request bodies are limited to 1 MiB, including LOCK bodies; bounded whole-body buffering rather than unbounded streaming. |
| Other explicit whole-body reads | backend/services/file/upload_single.go:108-120; backend/thumbnail/local.go:69-75; backend/services/file/download.go:163-242; backend/services/file/rendition_envelope.go:24-86; backend/updater/download.go:31,60-65; backend/mountos/runner.go:41-76 | Upload photo snapshots 30 MiB; local thumbnail input 30 MiB; preview 10 MiB; rendition 4 MiB; updater small assets 256 KiB; mount command output is limited by its caller-supplied limit. These are bounded individually, but overlapping operations and retained copies still need aggregate admission. |

#### Proposed limit calculation and presets

- All UI and code values are MiB, persisted as a typed preference with mode = auto | preset | custom and an optional custom MiB value. The displayed effective limit is always the post-clamp value actually applied; the source/explanation string accompanies it.
- **Auto / desktop:** 10% of detected physical RAM, clamped between 128 MiB and Max.
- **Auto / mobile:** 5% of detected physical RAM, clamped between 64 MiB and Max.
- **Max / desktop:** min(15% of physical RAM, 2,048 MiB). **Max / mobile:** min(8% of physical RAM, 512 MiB). No preset or custom input may exceed this calculated ceiling.
- **Desktop presets:** Low 256 MiB, Balanced 512 MiB, High 1,024 MiB. **Mobile presets:** Low 96 MiB, Balanced 192 MiB, High 384 MiB. Presets are clamped to Max and the UI shows the effective result, not the un-clamped label value.
- **Custom floor:** desktop 128 MiB; mobile 64 MiB. Custom is rejected below the platform floor or above Max. If a very small device has a Max below the normal floor, Custom is unavailable rather than silently accepting an invalid value; Auto remains available.
- If physical RAM detection fails, use a conservative fallback ceiling/effective default of 128 MiB desktop or 64 MiB mobile, disable larger Custom choices, and show “Physical memory unavailable; using safe default.”
- Reserve at most 70% of the effective setting for TDrive-managed transient work; hold the remaining 30% for Go runtime metadata, service baseline, fragmentation and allocations that cannot yet be charged to the manager. This is a first-pass engineering budget, to be validated against measurements/stress tests.
- The shared in-process budget manager must reserve before TDrive-owned allocations and release exactly once on success, error and cancellation. Requests larger than the entire transient budget must be streamed in smaller chunks or skipped with a visible user-facing reason; never wait forever for an impossible reservation. Long-running work waits with context cancellation or reduces concurrency. Cache residency requires explicit leases/eviction and must be counted too; otherwise per-session 64 MiB caches defeat the cap.
- debug.SetMemoryLimit(effectiveLimit) is a Go-runtime soft heap target, not an OS-enforced ceiling. It helps GC react to the configured budget but cannot cap WebView, mpv, CGo decoders, kernel page cache, or other processes. The product must not describe it as a guarantee that a machine can never OOM; R2 must pair it with pre-allocation reservations and lower image pixel limits / decoder limits where possible.

#### Questions / unresolved architecture boundaries

- **QUESTION — process-wide budget:** the GUI Wails process builds its own engine at internal/app/app.go:886, while the separately launched tdrived daemon builds another at backend/daemon/server.go:150 (entrypoint cmd/tdrived/main.go:17-24). Each process has a separate Go heap and debug.SetMemoryLimit; a shared in-process manager would therefore permit the desktop and daemon to each consume the full preference. Should R2 use a shared cross-process broker/OS memory coordinator, or explicitly split the physical-RAM-derived Max between the GUI and daemon processes? I will not claim this is a device-wide cap until that design is chosen.
- **QUESTION — non-Go decode memory:** WebView, native image decoders and mpv may allocate outside the Go heap. I propose that R2 also lowers direct image pixel admission and remux segment limits, and that the UI explains that the Go budget covers app-managed Go work plus known buffers, not total OS process RSS. Confirm whether a strict process RSS/OS job-object/cgroup limit is in scope or whether that remains an explicitly documented boundary.

### R1 audit / blocking defects 2026-12-08 12:01 UTC

Current head at inspection: 40d12bb42fb8cac822ac5fa4928b049a80cb0e5a. This is an audit of commits dab4ae47, 66cada4e, and 785be016 after the reviewer accepted R0.

1. **Generated Wails bridge is missing.** frontend/src/api/memory-limit.ts imports GetMemoryLimit and SetMemoryLimit from frontend/bindings/TDrive/internal/app/app.ts, but neither symbol exists in the committed generated bindings. Wails bindings must be generated, never hand-edited. The next code commit is the CI-trigger commit as explicitly required by the directive; the generated-bindings job is expected to expose this blocker unless bindings can be regenerated before the push through an allowed generator path.
2. **The preference is not applied to the Go runtime.** A repo-wide search found no debug.SetMemoryLimit call and no runtime/debug import. SetMemoryLimit persists the preference only and the UI says restart is needed, but GUI startup and daemon startup never load/apply it. Therefore the current setting currently has no effect on the Go heap target, even after restart.
3. **The separate tdrived daemon has no memory-limit startup path.** backend/daemon/server.go loads cache location then constructs a separate core Engine; there is no read of memory-limit.json or process share calculation. The GUI process also does not apply an initial target. Reviewer Q1 requires the setting to represent one device total, split 70% daemon / 30% GUI while both are alive, with 100% for a single process, and updates reaching both. This needs a cross-process-safe implementation or a justified no-broker equivalent.
4. **Mobile Max assertion conflicts with accepted R0.** R0 says mobile Max = min(8% of physical RAM, 512 MiB). For 8 GiB, 8% is 655 MiB but the accepted absolute cap makes Max 512 MiB. The current limit.go has a 512-MiB cap; limit_test.go currently expects 655 MiB and must be corrected to 512 with a regression assertion.
5. **Current persistence tests do not cover permissions/atomic replacement robustly.** saveMemoryLimitPreference uses CreateTemp and Rename without an explicit Chmod(0600), unlike the cache-location preference writer. Unix CreateTemp is private by default, but explicitly enforce/test the intended mode, and test replacement failure leaves the previous preference intact.
6. **Custom/fallback UI validation needs review.** Verify that Custom is unavailable and disabled when RAM detection fails; ensure preset selections show effective clamped values; distinguish platform cap from percentage Max; test mobile values and unknown RAM. Do not silently describe a clamped preset as the full target value.
7. **The API design currently claims only restart application.** Once the GUI and daemon startup paths are in place, update wording and tests to make clear that saved changes require a restart unless a safe live IPC update reaches both processes. Reviewer Q1 explicitly requires a limit change reaching both processes; do not claim it if only one process receives it.

No code change or workflow run was made by this audit. The next code commit must omit [skip ci] per directive issued 11:49 UTC; all subsequent commits resume the 1-run-per-4-code-commit cadence after that run. Never hand-edit frontend/bindings. Next: fix the calculator expectation, secure persistence, and design the daemon/GUI 70/30 application path; determine an allowed way to generate Wails bindings before publishing the CI-trigger commit.

### Bug hunt R1 audit

- **Low RAM / unknown RAM:** desktop 1 GiB produces Max 153 MiB and minimum Custom 128 MiB; mobile 1 GiB produces Max 81 MiB and minimum Custom 64 MiB. When detection fails, fallback is 128 MiB desktop / 64 MiB mobile and Custom is unavailable. Re-test exact boundary and unknown-RAM Custom in unit tests.
- **8-GiB mobile:** current percentage calculation yields 655 MiB before cap; accepted absolute mobile Max is 512 MiB. Current test expects 655 and will fail the accepted design.
- **Unicode / paths:** preference is in the application data directory and contains only numeric/mode fields, so paths do not enter the setting. Atomic replacement and symlink handling still need Windows/macOS tests.
- **Concurrent settings calls:** saveMemoryLimitPreference uses same deterministic final path with independent temp files and Rename. Concurrent writers are last-writer-wins, but tests and an in-process mutex are not present. Need assess and serialize or document semantics.
- **Separate processes:** GUI and daemon can both apply their own Go soft limits, but a file-only setting without process-role split or update transport would allow twice the device total. Must implement reviewer Q1 70/30 split and prove sum <= total, single-process 100%, and update propagation.
- **Native memory:** debug.SetMemoryLimit cannot constrain WebView/mpv/platform decoder RSS; reviewer explicitly marked OS hard caps out of scope. UI help must say TDrive's own working memory, not total system RAM or OOM guarantee.

### R1 process ownership map / QUESTION 2026-12-08 12:08 UTC

**Heavy-consumer ownership evidence**
- GUI path: internal/app/app.go:857 obtains processlock.Acquire("gui"); internal/app/app.go:886 constructs the shared core.Engine.
- CLI daemon path: backend/daemon/server.go:129 obtains processlock.Acquire("daemon"); backend/daemon/server.go:150 constructs the same core.Engine.
- The common engine wires file service and Telegram transfers at backend/core/engine.go:804-860. That engine owns the upload snapshot, multipart/crypto, direct and resumable downloads, media and preview services. The mount services consume the same engine from either owner. There is no subsystem whose heavy work is exclusively in the GUI while another runs exclusively in the daemon.
- backend/processlock/lock.go documents "one TDrive backend per user data directory: the GUI and the CLI daemon cannot run at the same time". Both roles call Acquire against the same Path() and the same .guard inode. The role is metadata only; it does not create independent lock namespaces. A second process receives ErrAlreadyRunning. This is a real exclusivity boundary, not an assumption based on normal usage.
- CLI is a client of the daemon protocol (backend/daemon/client.go, backend/daemon/server.go); it does not create a second engine while the GUI lock is held.

**Proposed process share from this evidence**
- For the current product contract, the single process that owns the per-user data-directory lock gets 100% of the configured total; the inactive owner gets 0%. The same Engine graph and heavy consumers execute in either process. This satisfies the reviewer's explicit single-process 100% case, avoids a broker, and ensures the configured total is not divided by role when only one process can run.
- The 70% transient-work reserve remains inside that process's total as accepted in R0; the remaining 30% is not assigned to another process.
- No GUI/daemon split is encoded until the product intentionally changes the single-backend lock contract. A fixed 70/30 split now would reduce the only active engine to 30% or 70% for no safety benefit and contradict the single-process rule.

**QUESTION to reviewer:** Q1 says "when both run", but the current lock implementation makes that state impossible for one data directory. Should R1 preserve the existing exclusive-owner contract and apply 100% to whichever owner successfully holds the lock, or is changing processlock to permit concurrent GUI and daemon engines actually intended? I recommend preserving the current lock and 100% single-owner allocation.

### R1 tooling blocker / bindings

- The committed frontend API imports GetMemoryLimit and SetMemoryLimit, but those exports are absent from committed frontend/bindings/TDrive/internal/app/app.ts. The bindings must be generated with the pinned Wails CLI; AGENTS.md / TESTING.md explicitly prohibit hand-editing generated output.
- The local container has Go 1.23.2 and Node 22, but outbound DNS/network access is unavailable, and the custom Git session only exposes Git commands, not arbitrary shell execution. The available GitHub connector has no Wails binding-generation action. Therefore I cannot faithfully regenerate the bindings from this execution environment. This is a genuine verification blocker, not permission to fabricate generated code.
- The next code commit must trigger CI (no [skip ci]) per DIRECTIVE 11:49 UTC. The Generated bindings job will be the authoritative check; however, the current missing exports are expected to fail it until a pinned-generator path is available. No claim of compile/test success is made.

## R1 follow-up checkpoint 2026-12-08T12:57:50Z (current code head bf8100b4090b8ddc9c09f9e24bb6cdf0d606e56d)

### Work commits since the R1 trigger
- 997219585a878863c33af8f9dbefffd3462b6d39 — initial R1 calculator, preference/UI, startup wiring and 24-catalog English fallbacks. This was the code commit that triggered CI run 271.
- f834ffc21bb02224d8f8db054d39b2a36dfa0ca7 — dynamic Wails binding adapter and snake_case/camelCase normalization, plus API tests.
- dbb36da54790ebf77466b444afcb2a91ec4bd49b — actual daemon startup Apply call and malformed-preference fallback test.
- b0e8ea10c91f64752c57ce7953f75abe3647295b — strict preference parser coverage, mobile Max cap, extreme-RAM arithmetic test and Go formatting.
- 6e4210c0625ba94a55d5faa0fc2225cc95492cd5 — disable presets whose device-specific target exceeds Max; desktop/mobile DOM coverage. This was code commit 4 and triggered run 272.
- 3a1f4697c39daa8cf3cea7dab1eb0a13f58afa20 — generated-bindings-only commit from CI run 48062138466. Exactly three generated files; exact title R1: apply generated bindings from CI run 48062138466; CI URL in body and [skip ci].
- bf8100b4090b8ddc9c09f9e24bb6cdf0d606e56d — corrected the three persistence-test paths to use datadir.Dir(), added GUI/daemon startup helper tests and the reviewer-required background-service restart explanation in all 24 desktop catalogs. Code commit 2 since run 272; [skip ci].

### CI run 272 — complete ledger
Run: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48062138466
Triggered by code commit 6e4210c0625ba94a55d5faa0fc2225cc95492cd5. Full jobs at close:
| Job | Result | Explanation |
|---|---|---|
| WebKit media contracts | CANCELLED (not run) | runner/job was cancelled before execution |
| Targeted race detector | FAIL | repeated the three internal/app persistence-fixture failures below |
| Wails build (linux/amd64) | PASS | |
| Browser frontend contracts | PASS | |
| Android build (arm64-v8a) | PASS | |
| Generated bindings | FAIL (expected diff) | frontend now built; pinned Wails generator emitted the three binding files, copied byte-for-byte in 3a1f4697 |
| Static and vulnerability analysis | PASS | |
| Wails build (darwin/arm64) | CANCELLED (not run) | |
| Tests and frontend build | FAIL | three internal/app persistence-fixture failures below |
| Wails build (windows/amd64) | FAIL | same persistence-fixture failures in internal/app |
| iOS build (simulator bundle + device archive) | CANCELLED (not run) | |
| Windows Store sideload package | SKIPPED | workflow configuration |

### R1 defect found from run 272 and correction
All three red Go tests wrote/read memory-limit.json beneath the test's raw datadir.Set(dir) base, but production uses datadir.Dir() (the TDrive subdirectory). Thus the symlink test exercised a missing-file default, the permission test statted the wrong directory, and the malformed-preference test wrote a file the production reader never opened. The production path was already correct; the fixtures were wrong.
- Corrected all three fixtures in bf8100b4 to resolve datadir.Dir().
- Added TestApplyMemoryLimitPreferenceAppliesSavedSettingForGUIStartup to verify the GUI helper applies the persisted Custom value to debug.SetMemoryLimit.
- Extracted backend/daemon.applyMemoryLimitPreference(dataDir) and added TestApplyMemoryLimitPreferenceUsesSharedPersistedAutoSetting, verifying the daemon helper applies the same persisted preference to the Go soft limit.
- Added the exact Settings explanation required by the 12:21 ruling: This setting applies now. The background service uses it after restart. Inserted as an English fallback into all 24 desktop catalogs. The preceding 17 R1 keys were also English fallbacks in all 24 catalogs; no translations for these new memory-specific keys were supplied in the source catalogs.
- These changes landed after run 272 closed; they have not yet been tested by CI. Do not report the fixture/startup tests as passed until the next workflow validates the current branch head.

### R1 static/logic checklist
- GUI and daemon are mutually exclusive via the shared per-data-directory process lock. The active lock owner receives 100% of the configured limit; no 70/30 split or cross-process broker.
- Physical RAM: desktop Auto 10%, Max 15% capped at 2 GiB; mobile Auto 5%, Max 8% capped at 512 MiB. Unknown/failed detection uses safe Auto fallback (128 MiB desktop / 64 MiB mobile) and disables Custom.
- Presets: desktop 256/512/1024 MiB; mobile 96/192/384 MiB. UI disables a preset above current Max. Custom floor desktop 128 MiB / mobile 64 MiB; Max validation is backend-enforced.
- Saved preference file is small, regular-file-only, rejects symlinks/non-object/malformed/trailing/oversized JSON; save uses 0600 temporary file, sync and atomic replace. Invalid preference falls back to Auto with a reason.
- Setting changes apply debug.SetMemoryLimit immediately in current process; both GUI and daemon apply saved value at startup. This is a Go runtime soft memory target only.
- UI states WebView/mpv/native decoder memory can sit outside the Go limit; never claim a hard RSS/OOM guarantee.

### R1 bug hunt repeat after the test-path fix
| Edge | Re-check / result |
|---|---|
| Missing preference file | ReadPreference returns Auto; app fallback now resolves the same path as production via datadir.Dir(). |
| Malformed / trailing / non-object JSON | strict reader rejects; app API falls back to Auto and surfaces invalid-preference reason. The fixture now writes under the actual TDrive data subdirectory. |
| Symlink preference | reader uses Lstat, requires a regular file and checks os.SameFile after open; test symlink now targets the correct preference path. Windows symlink privilege behavior remains platform-dependent. |
| 0600 and replace failure | save chmods temporary file before writing and replacement failure preserves prior file; test now stats the actual datadir.Dir() location. Windows permission bits are skipped in the Unix-only assertion. |
| Concurrent save | process-local write mutex serializes atomic replacements. The app's existing global data-dir test seam should not be mutated in parallel. |
| High RAM / arithmetic | percentage calculation splits before multiplication; extreme uint64 RAM clamps at platform Max; mobile Max remains 512 MiB. |
| Low RAM / unknown RAM | floor is reduced only when Max cannot reach it; unknown RAM uses fixed fallback and Custom is disabled. |
| Current GUI / daemon ownership | both startup paths apply the preference; tests were added to each helper. Cross-platform test execution pending the next CI run. |
| Language / long copy | new line wraps within Storage row copy; all 24 desktop catalogs parse after insertion. English fallbacks are explicitly listed above. |
| Native memory | help text states Go limit does not cover all WebView/mpv/native decoder allocation; no system-wide guarantee is made. |

### Workflow budget after run 272
- Code commits after run 272: 3a1f4697 (generated bindings only) and bf8100b4 (test/startup/UI/catalog correction) = 2 of 4.
- Next code commit #3 must carry [skip ci]; code commit #4 triggers the next workflow. Documentation-only commits do not count.
- Run 272 is historical and tests the pre-bf8100b4 head. The next workflow must validate the current branch, including the corrected app paths, GUI/daemon startup helper tests and generated files.
- Current branch head at this entry: bf8100b4090b8ddc9c09f9e24bb6cdf0d606e56d.

### Next queue
1. Continue R2: shared memory budget and aggregate media range-cache cap/LRU across sessions; preserve the R0 reservation semantics and 70% transient reserve. Keep work bounded and separately tested.
2. R2 direct image decode pixel reservation/fallback to 1600 px preview with visible note.
3. R2 fMP4 segment cap/charge or streaming.
4. R2 thumbnail surface reservation.
5. R3 integration/stress tests and Phase A interaction sweep, then Phase C checklist.

## Mandatory next-session handover 2026-12-08T13:04:48.047Z

This entry is deliberately durable for the next worker/session. The owner explicitly asked that the special project instructions not be lost between sessions.

### Read before doing anything
1. Re-read `.review/DIRECTIVE.md`, the latest section of `.review/REVIEW.md`, and the tail of `.review/AGENT-LOG.md` at the live PR head. The reviewer overwrites DIRECTIVE; never rely on a prior chat's copy.
2. Re-read repository `AGENTS.md`, `CONTRIBUTING.md`, and `TESTING.md` before code changes.
3. Work on PR #2 only while it remains the selected task. Check the live PR head and branch immediately before every commit.

### Non-negotiable workflow and communication rules
- Owner (Deepesh) alone decides whether to merge. Never merge, squash, rebase-merge, close, approve, mark ready, or retarget a PR.
- The external reviewer is authoritative while DIRECTIVE is GO. Respond to the reviewer only by adding/updating a Markdown file in a PR commit; never use GitHub PR comments or review replies.
- Use the custom GitHub MCP and official GitHub connector as distinct tools. Before every push, re-read the current directive and branch head; build on the latest exact SHA and use a non-force compare-and-swap ref update.
- CI budget: one workflow run per four code commits. The first three code commits after a run must include `[skip ci]`; the fourth must omit it and triggers CI. Count from the most recent workflow run, not from a phase. Reviewer-triggered runs are not agent dispatches. Never dispatch or rerun Actions yourself. Inspect every commit message before pushing.
- Never hand-edit `frontend/bindings`. For new Wails methods, wait for the pinned Generated bindings CI job, then copy its generated diff byte-for-byte in a bindings-only commit with the run URL in the commit body and AGENT-LOG.
- Heartbeat while GO: make a durable progress/log entry at least every 10 minutes. If blocked, append a timestamped QUESTION and continue with independent work rather than waiting silently.
- Every code item follows: develop -> re-read/verify imports, types and call sites -> add failing regression test -> run available tests -> bug hunt edge cases and callers -> fix -> repeat the hunt -> append a timestamped DONE entry with the actual commit SHA. Report local test limitations honestly.
- AGENT-LOG and REVIEW are append-only. Use real UTC timestamps and commit SHAs from GitHub's commit response. No U+FFFD in frontend source; gofmt touched Go files.

### Current R1 checkpoint and CI gate
- Current known R1 app/binding work: generated binding-only commit `3a1f4697c39daa8cf3cea7dab1eb0a13f58afa20`; persistence-test path and GUI/daemon startup coverage correction `bf8100b4090b8ddc9c09f9e24bb6cdf0d606e56d`; reviewer/logging commits followed through head `d0108fae8da6dc267d56f4ff69f886c767d678e6`.
- Run 48062138466 on pre-correction head `6e4210c0` failed three app tests because fixtures used the raw datadir base instead of `datadir.Dir()`. The three fixtures were corrected in `bf8100b4`. Generated binding output was committed separately in `3a1f4697`.
- Corrected-head run 48065158223 targets `d0108fae8da6dc267d56f4ff69f886c767d678e6`: Generated bindings PASS, static/vulnerability analysis PASS, Android PASS. Windows Wails failed in unrelated `backend/mountfs/TestSnapshotCacheTimeoutAndAdmissionCancellationCleanUp` at `cache_test.go:548` (waiter received nil instead of its own context deadline). Tests/frontend, targeted race, Linux Wails were still in progress at this handover. Fetch their final statuses/logs before deciding R1 is verified. Do not claim the corrected app tests passed until the logs actually show that.
- A review entry labels R1-CI-1 blocking and requests the app correction plus generated binding diff. Both changes are already present by `bf8100b4` and `3a1f4697`; if corrected-head CI still shows an app failure, fix it before Phase B/R2. The Windows mountfs timing failure is outside the memory-limit diff; investigate only if it repeats or the reviewer directs it.
- Once the R1 CI evidence is resolved, follow the live DIRECTIVE queue in order: Phase B translations first; then R2 memory budgeting/guards; then Phase A sweep and Phase C. Do not skip to R2 just because an older AGENT-LOG section says R2 next; the live DIRECTIVE takes precedence.

### Remaining Phase B / R2 scope
- Phase B: F6b AppRoot "Open Settings" localization; F2a startup cache notice localization; every key listed under `## Strings to localize` inserted UTF-8-safely into every catalog. Keep identical source keys/placeholders, ensure catalog JSON parses, check RTL/long-string layout, no U+FFFD, list English fallbacks under `untranslated`.
- R2: shared memory budget used by uploads, downloads, previews, staging; 70% transient-work reserve; reserve before allocation, wait/lower parallelism/skip preview with visible note. Aggregate media range-cache cap with cross-session LRU; pixel-surface reservations before direct image and thumbnail decode (fallback to 1600px preview with visible note); bounded/charged or streamed fMP4 segment building; large files stream rather than whole-file reads. Each fix needs a focused regression test.
- R3: reservation/release/no-leak on error/cancel; Auto low/high RAM; Custom floor/Max boundaries; stress test asserting peak reservation <= budget; frontend Vitest. Bug hunt must include limit changes during active transfers, 1-2 GiB RAM, mobile/32-bit, unknown RAM, exact floor/ceiling.
- OS-level hard caps remain out of scope. UI wording must say the limit applies to TDrive's own working memory and that WebView/mpv/native decoders use additional memory; do not claim a system-wide cap or OOM guarantee.

### Current-session heartbeat marker
- This checkpoint is documentation-only and does not consume a code-commit slot. Current branch base when this entry was prepared: `d0108fae8da6dc267d56f4ff69f886c767d678e6`.


### 07:37 UTC session start

- Live PR #2 head: `06c2f347001179a9a61b2d4012f6a86db456cb90`. Ran `git fetch origin`, checked out `feature/configurable-cache-location`, stashed the log-only edit, rebased onto `origin/feature/configurable-cache-location`, and restored the edit; local HEAD matched the fetched branch.
- Read `.review/START-HERE.md`, `.review/DIRECTIVE.md`, `.review/README.md`, every current `.review/REVIEW.md` entry after the previous log checkpoint, and the final 80 lines of this log. No active unaddressed DEFECT is listed. The Linux mount-path and datadir-test truncation defects are historical and their corrected-head workflows passed.
- Starting item: complete Phase R status and audit R1/R2/R3 against the live `c830f92` code commit and run 48247400632 before the whole-diff sweep and Phase C.

### Run 48247400632 (run 333) — complete ledger, head `c830f926ea14464a67085188e0c5b9e1f6eeff87`

Run URL: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48247400632

| Job | Result |
|---|---|
| Tests and frontend build | PASS |
| Targeted race detector | PASS |
| Static and vulnerability analysis | PASS |
| Generated bindings | PASS |
| Browser frontend contracts | PASS |
| WebKit media contracts | PASS |
| Wails build (linux/amd64) | PASS |
| Wails build (windows/amd64) | PASS |
| Wails build (darwin/arm64) | PASS |
| Android build (arm64-v8a) | PASS |
| iOS build (simulator bundle + device archive) | PASS |
| Windows Store sideload package | SKIPPED by workflow configuration |

All 11 executed validation jobs succeeded; the Windows Store package was skipped by design. This validates the code at `c830f92`; the later `06c2f34` commit changed only reviewer-owned instructions/prompt files.

### R status 2026-12-09 07:37 UTC

- **R1 — implemented and CI-green at c830f92.** The persisted Auto/presets/Custom setting, physical-RAM-derived Max/fallback, GUI and daemon startup application, live application, Settings UI/help text and generated bindings are present. Run 333 passed Go/frontend tests, race, bindings, static analysis and all supported platform builds. A final edge-coverage audit remains.
- **R2(a) aggregate range cache — implemented and CI-green at c830f92.** Cross-session aggregate cap/LRU and pre-fetch transient admission are present with eviction/refusal/cancellation coverage.
- **R2(b) direct image decode — implemented and CI-green at c830f92.** Pixel-surface admission and bounded 1600 px preview fallback/visible note are present. Recheck all decode entry points during the remaining caller sweep.
- **R2(c) fMP4 — implemented and CI-green at c830f92.** Source and output working sets are separately reserved and bounded; regression coverage checks budget refusal/release.
- **R2(d) thumbnail decode — implemented and CI-green at c830f92.** Local thumbnail decoding reserves compressed/pixel working sets; desktop poster output is file-backed and routed through the same bounded decoder in c830f92.
- **Additional R2 guards at c830f92 — implemented and CI-green.** Random-access final-authentication and per-ReadAt buffers; resumable-download worker/checkpoint buffers; mount-staging plaintext/encrypted/hash buffers. These cover concurrent scratch allocations beyond uploader/downloader/range/remux/thumbnail surfaces.
- **R3 — partial.** Reservation/release and error/cancel coverage exists; R1 low/high RAM and Custom floor/Max tests plus UI Vitest coverage exist. The explicit parallel stress test asserting peak reservations never exceed the 70% transient budget, plus a consolidated limit-change/mobile/32-bit/unknown-RAM bug hunt, still need confirmation.
- **Bug hunt R — in progress.** Finish tracing every `ProcessBudget`/allocation call site, `testing/synctest` test paths, active-limit changes, low-RAM/unknown-RAM and clone/concurrent-read lifetimes before marking Phase R complete.


### R3 deterministic transient-budget stress test — 2026-12-09 07:54 UTC

- Code commit: `5400736b7cb44d1c1c78166051a89c7600a2eed1` (`R3: make transient budget stress deterministic`).
- Replaced the previous scheduler-dependent 1 microsecond sleep with a deterministic barrier: 96 workers each perform four 16-byte reservations against a 256-byte isolated Budget. The first 16 reservations are held simultaneously; the test asserts both current usage and observed peak are exactly 256 before releasing that wave. The remaining 80 workers are contending while the full transient budget is occupied. All workers then complete, peak must never exceed 256, and final usage must be zero.
- The test uses `NewBudget`, not `ProcessBudget`; its budget and every waiter/release are owned by this ordinary test goroutine group (not a synctest bubble). Errors are reported through a buffered channel; a deferred `sync.Once` release unblocks the first wave on early test exit. The first-wave wait is bounded to one second.
- No local Go test/gofmt execution was possible in this GitHub-only runner session. Code CI run 336 (`48255519885`) was automatically created on this exact head and was queued at the time of this entry. Do not mark the test verified until its Tests/frontend and targeted race jobs complete.

### Bug hunt R — ProcessBudget and synctest caller audit (2026-12-09 07:54 UTC)

- `backend/memorylimit/budget_test.go`: the only direct `synctest.Test` inside the memorylimit package creates `NewBudget(128)` within the bubble; its waiter and all releases are bubble-local. Other ProcessBudget mutations in memorylimit tests are ordinary tests, not bubbles.
- `backend/services/file/upload_concurrency_test.go`: all synctest upload-concurrency cases using `Upload` have ordinary `.txt` sources and a fake Telegram client, so they do not enter the photo-snapshot reservation or gotd multipart transport. The `.jpg` `RunImport` case explicitly injects `svc.photoSnapshotBudget = memorylimit.NewBudget(...)` from inside the bubble before the goroutine starts.
- `backend/services/file/upload_control_test.go`: synctest cases use fake clients. The image import case also injects its photo snapshot Budget inside the bubble; the other control cases do not invoke a pixel/photo reservation.
- `backend/mountdav/lock_upload_test.go`: the synctest upload tests use `blockedUploadCoordinator` and `recordingWriteCoordinator` fakes; they do not construct or call the production `DiskStagingStore`, so they do not reach its ProcessBudget-backed reservations.
- `backend/services/file/backup_rendition_worker_test.go`: synctest coverage exercises the worker's own per-job byte/count budget; it does not use `memorylimit.ProcessBudget`.
- `internal/app/auth_startup_test.go`: the synctest cases exercise readiness publication, cancellation and shutdown before an engine is constructed; they do not call `ServiceStartup` or the R1 Apply/ProcessBudget path.
- `backend/crypto/random_access_test.go`: admission tests call `newRandomAccessDecryptorWithBudget` with a local `NewBudget`; there are no synctest random-access tests.
- `backend/services/file/resumable_download_run.go`: worker and validation paths use ProcessBudget in production, but the existing resumable-download tests are ordinary tests, not synctest bubbles. No hidden synctest call path was found in the current `backend/services/file` tests.
- `backend/mountwrite/staging.go`: production store construction captures ProcessBudget, but the current mountDAV synctest fakes do not invoke it. New staging memory-budget tests inject a local Budget and are ordinary non-parallel tests.
- Conclusion for this sweep: no remaining current synctest test path that I traced calls ProcessBudget or signals a process-wide budget from outside its bubble. The rule in `budget.go` is accurate. Re-run this grep/call-path check if future tests add staging, preview, media or gotd behavior inside synctest.

### Run 336 start — 2026-12-09T07:51:06Z

- Workflow `48255519885` was automatically triggered by code commit `5400736b7cb44d1c1c78166051a89c7600a2eed1`; initial status queued. This is not a rerun or manual dispatch.
- Outstanding R3 closeout after this test-quality change: wait for run 336's Tests/frontend and race results; then finish active-limit and architecture boundary audit before marking Phase R complete.


### Run 336 (48255519885) — complete ledger, head `5400736b7cb44d1c1c78166051a89c7600a2eed1`

Run URL: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48255519885

| Job | Result |
|---|---|
| Tests and frontend build | FAIL — Go tests timed out after 600.108s in `backend/memorylimit/TestBudgetStressReservationsNeverExceedLimit`; the goroutine dump confirms workers blocked sending to `firstWaveAdmitted`. |
| Targeted race detector | PASS |
| Static and vulnerability analysis | PASS |
| Generated bindings | PASS |
| Browser frontend contracts | PASS |
| WebKit media contracts | FAIL — 44 passed, 1 failed; existing `e2e/biometric.spec.ts:295` test timed out at `page.reload()` waiting for load (15s). Not the memory-budget test. |
| Wails build (linux/amd64) | PASS |
| Wails build (windows/amd64) | PASS |
| Wails build (darwin/arm64) | PASS |
| Android build (arm64-v8a) | PASS |
| iOS build (simulator bundle + device archive) | PASS |
| Windows Store sideload package | SKIPPED by workflow configuration |

### 2026-12-09 08:54 UTC state
- Head at session recovery (after fetch/rebase): `d8e52fb35f0fa98c06982f8866b193fe8888b88a`; clean worktree; branch `feature/configurable-cache-location`.
- Recovered newest work: R3 stress test commit `5400736b7cb44d1c1c78166051a89c7600a2eed1`; newest review entry is DEFECT `D-R3-1` and takes priority.
- Completed: read START-HERE, AGENTS, CONTRIBUTING, DIRECTIVE, README, TESTING, current REVIEW tail; AGENTS.md checked: all. Recorded run 336's complete job ledger above.
- CI: run `48255519885` — Go test deadlock FAIL; WebKit one timeout FAIL; race/static/bindings/browser/Linux/Windows/macOS/Android/iOS PASS; Windows Store SKIPPED.
- Left: repair the test-only channel-capacity deadlock and add a bounded wait; local Go test/gofmt execution unavailable in this GitHub-only session.
- Exact next step: use a workers-deep notification channel, guard worker completion with a 10-second timeout, re-read current DIRECTIVE/head, then push one code commit that runs CI.
- Open question: WebKit biometric reload timeout is outside D-R3-1; observe on the next CI run before deciding whether it repeats.


### D-R3-1 fix — 2026-12-09 08:56 UTC

- Failure reproduced by run 336 (`48255519885`): `TestBudgetStressReservationsNeverExceedLimit` timed out after 600 seconds. The goroutine dump showed workers blocked sending at the first-wave notification line while holding reservations.
- Change: size `firstWaveAdmitted` to `workers`, matching the maximum of one send per worker (`j == 0`). The main test still drains exactly `firstWave` events before releasing the full-budget wave; any later first-reservation notifications fit in the remaining buffer instead of blocking workers.
- Added a bounded completion wait: run `wg.Wait()` in a completion goroutine and fail after 10 seconds. The existing deferred, idempotent first-wave release remains in place for early exits.
- Test that fails without the fix: `TestBudgetStressReservationsNeverExceedLimit`; run 336 is direct CI evidence of the deadlock. Local `go test -count=20 -race ./backend/memorylimit/` and `gofmt` were unavailable in this GitHub-only session; the next automatic CI run must verify the updated test.

### Bug hunt D-R3-1 — 2026-12-09 08:56 UTC

- Notification bound: exactly one send is possible per worker because it is guarded by `j == 0`; capacity `workers` therefore covers the maximum, not merely the first wave.
- Gate semantics retained: the coordinator still waits for exactly `firstWave` notifications, then checks `Used() == limit` and `peak == limit` before closing the release channel. Later notifications cannot make the initial-wave assertion pass early because the channel is consumed only once per admitted worker and all workers start with the same reservation amount; firstWave events correspond to reservations filling the budget.
- Cleanup: `unblockFirstWave` remains deferred and guarded by `sync.Once`; a timeout now fails within 10 seconds rather than hanging the package-level suite until CI's 10-minute timeout. No production `Budget` implementation or call site changed.

### 2026-12-09 08:56 UTC state
- Parent head before this code push: `4280b84b3c89311de53f5b69a1eb706636bd65c5`; branch remains `feature/configurable-cache-location`.
- Item: D-R3-1, fix the stress-test notification deadlock and bound worker completion; only `backend/memorylimit/budget_test.go` and this log are changed.
- Done: defect reproduced in run `48255519885`; source inspection confirms one notification maximum per worker and preserves the full-budget admission barrier.
- Left: CI verification of the new test and a repeat check of the separate WebKit timeout; no local Go test or gofmt available here.
- Exact next step: inspect the automatic workflow for this commit, verify Tests/frontend and race, then continue the remaining Phase R audit.
- Last CI: `48255519885` — Go test deadlock FAIL; WebKit 1/45 timeout FAIL; race/static/bindings/browser/platform jobs PASS; Windows Store SKIPPED.


### 2026-12-09 09:00 UTC state
- Head SHA: `3eb12731145d9c99ffa16b684447e95a071d6308`; PR #2 branch head matches; no other branch touched.
- Item: D-R3-1 fix is committed; notification buffer now covers one send per worker and worker completion has a 10-second test timeout.
- Done: recovery CI ledger recorded; runtime, transfers, encryption and media architecture notes reviewed; RAM calculation and production reservation entry points inspected. AGENTS.md checked: Commands and generated files; Verification.
- Left: run 340 verification, complete R1/R2 active-limit and cancellation audit, then remaining Phase R checks.
- Exact next step: inspect run `48265819750`'s Go and race job results and continue tracing release/cancellation paths while it runs.
- Open question: run 336 WebKit biometric reload timeout is independent; determine whether it repeats in run 340.
- Last CI: `48265819750` (head `3eb1273`) queued at 08:57 UTC; previous completed run `48255519885` had Go stress deadlock FAIL and one WebKit timeout FAIL; all other executed jobs PASS, Windows Store SKIPPED.


### R2(b) external-source image admission — 2026-12-09 09:12 UTC

- Failing behavior: `OpenExternal` admitted channel-source images directly with `admitImage` + `TryReserve`; any over-limit original returned an error rather than attempting the shared 1600 px image-viewer preview. The existing `admitViewerImage` path already supports external sessions via bounded `thumbnail.GenerateLocal`, but this caller bypassed it.
- Regression: `TestOpenExternalImageFallsBackToBoundedPreviewWhenOriginalExceedsPixelLimit` uses a 64×48 JPEG and a 16-pixel original limit. Before the change, `OpenExternal` returns `ErrImageTooLarge`; expected behavior is a bounded JPEG preview with the original file metadata retained, a decoded-surface reservation held, and bytes/reservation cleared on close.
- Change: external images now use `admitViewerImage(ctx, session, true)`; returned `OpenResult.ImagePreview` indicates when preview bytes replace original display bytes. Original source identity and metadata stay unchanged.
- UI: channel-source viewer preserves the flag and displays a localized `Resized preview` status label only for fallback sessions; normal/original images keep the existing status-free UI. Added a DOM regression for visible and reset states and translation entries for all desktop locales.
- Bug hunt: cancellation and malformed/unsafe-image errors still propagate rather than silently substituting; only `ErrImageTooLarge` / `ErrImageMemoryBudget` enter fallback. Fallback bytes are JPEG, max 1600 px edge / 4 MiB, charged for decoded pixels before publication; context cancellation after reservation releases it. Closing the session clears preview bytes and decoded reservation. Download/other source semantics remain read-only and original metadata remains on the capability.
- Verification: not run locally (no local Go / Node toolchain attached to this GitHub-only editing session); run 340 Go/frontend, race, static, bindings, browser, WebKit and Android jobs are green; Linux/Windows Wails green; iOS and darwin/arm64 Mac jobs still queued at this state.

### 2026-12-09 09:12 UTC state

- Parent branch head: `3281aeac237f81bf3e5be8b074a63c48e717ae94`; reviewer follow-up commit closes D-R3-1. Branch remains `feature/configurable-cache-location`; no other PR or branch touched.
- Item: R2(b), external Telegram/channel image caller gap; backend fallback, visible viewer note and regression tests staged for this code push.
- Done: prior R3 deadlock fix verified by run `48265819750` on code head `3eb1273`; Go/frontend, race, static, bindings, browser, WebKit, Android, Wails Linux and Windows PASS. iOS and darwin/arm64 still queued.
- Left: CI verification of external preview fallback and UI note; poll remaining run-340 Mac jobs; continue remaining R2 caller audit and Phase R bug hunt.
- Exact next step: push this bounded R2(b) change, then inspect its automatic CI run and continue R2 audit while runners execute.
- Last CI: run `48265819750` — Tests/frontend, race, static, bindings, browser, WebKit, Android, Linux and Windows PASS; iOS + darwin/arm64 QUEUED. Previous run `48255519885` red on pre-fix R3 deadlock and one WebKit timeout; WebKit timeout did not repeat in run 340.


### 2026-12-09 09:16 UTC state

- Head SHA: `12ae5e386a4007bfd900442668e3aa53bc193f17`; code commit `R2(b): preview oversized external images within budget`; parent `3281aeac237f81bf3e5be8b074a63c48e717ae94`.
- Item: R2(b), external channel image decode admission and bounded preview fallback.
- Done: `OpenExternal` now shares `admitViewerImage`; result flags substituted bytes; original metadata remains; source viewer displays a localized resized-preview indicator; 64×48 / 16-pixel-limit Go regression plus viewer DOM regression added; all 24 desktop locale JSON files have the key; commit contains 31 paths.
- Left: CI run 342 verification; finish R2 caller sweep and R3 edge-condition bug hunt; Phase A whole-PR sweep and Phase C wrap-up remain.
- Exact next step: inspect run `48269004944` (head `12ae5e3`) once jobs start, focusing Go test, frontend DOM/catalog validation, race and Mac builds; audit any remaining direct image callers while CI runs.
- Last CI: run `48265819750` on `3eb1273` — Tests/frontend, race, static, bindings, browser, WebKit, Android, Linux and Windows PASS; Wails darwin/arm64 was still in progress at the last poll, iOS was cancelled by the next code push. New run `48269004944` queued at 09:16 UTC on current head.
- Open question: verify run 342 starts both Mac build jobs after run 340's cancelled iOS leg; no local Go/Node execution was available.


### R2(d) native seek-overlay thumbnail decode budget — 2026-12-09 09:26 UTC

- Finding: `ShowNativeSeekThumbnail` accepts the frontend's base64 video frame and passes decoded bytes to Windows `composeSeekThumbnail`; the old code went directly to `image.Decode` without a DecodeConfig preflight, source-pixel limit, compressed-input limit, or ProcessBudget reservation. Normal data is emitted by the video thumbnailer, but the bridge had no bound and the source can be a full-resolution frame.
- Change staged in this code push: reject base64 payloads above the encoded 8 MiB cap before `DecodeString`; native overlay accepts JPEG/PNG only, checks config before decode, rejects source frames above 24 MP, keeps the 2048 px output ceiling, and reserves compressed bytes + source `width*height*4` + destination `width*height*4` before `image.Decode`. The reservation is released by defer on all return paths.
- Regression tests: `TestComposeSeekThumbnailReservesDecodedAndOutputSurfaces` fails with a budget one byte below the exact required working set and verifies reservation accounting returns to zero after rejection and success; `TestShowNativeSeekThumbnailRejectsOversizedBase64BeforeDecoding` verifies the app bridge rejects before allocating decoded bytes.
- Architecture note updated in `docs/architecture/media-streaming.md`; no Wails API signature or generated binding changed.
- Verification: no local Go test/gofmt toolchain in this GitHub-only session; must be validated by CI. AGENTS commands and Verification re-read before this push. No hand-edit of generated bindings.

### 2026-12-09 09:26 UTC state

- Parent head: `1492b076c5b5e67ce5031f7f9e135e498445310c`; target branch `feature/configurable-cache-location`; directive still GO. This push contains the R2(d) code, tests, architecture note, and this append-only ledger entry.
- Item: R2(d), reserve native seek-overlay source and destination surfaces before image decode; bound compressed payload at the application bridge.
- Done: the direct-image caller sweep now shows all production `admitImage` decode entry points go through `admitViewerImage`; this closes the additional native seek-overlay decode that used `image.Decode` directly. Run 342 validates the previously pushed R2(b) caller fix: Tests/frontend, race, browser contracts, generated bindings, static/vulnerability analysis, Android PASS; Windows job failed only in unrelated `backend/mountfs/TestSnapshotCacheTimeoutAndAdmissionCancellationCleanUp` (waiting loader calls=2), while `backend/media` and `backend/nativeplayer` packages passed. Linux Wails still in progress; WebKit, iOS and macOS Wails queued.
- Left: CI for this R2(d) commit; determine whether Windows mountfs timeout repeats, collect remaining run 342 platform results, continue Phase R bug hunt then Phase A whole-PR sweep and Phase C matrix/PR-body proposal.
- Exact next step: push this six-file R2(d) batch, inspect its Go and Windows nativeplayer/app test results plus race; continue independent Phase A sweep while CI executes.
- Last CI: run `48269004944` on code head `12ae5e3`; `Tests and frontend build` PASS, targeted race PASS, browser PASS, generated bindings PASS, static/vulnerability PASS, Android PASS, Wails Windows FAIL in the unrelated mountfs timeout test, Wails Linux `in_progress`, WebKit/iOS/darwin queued. (Job snapshot at state capture: Wails build (windows/amd64): completed/failure; Wails build (darwin/arm64): queued; Targeted race detector: completed/success; WebKit media contracts: queued; Browser frontend contracts: completed/success; Tests and frontend build: completed/success; Generated bindings: completed/success; Static and vulnerability analysis: completed/success; Wails build (linux/amd64): in_progress; iOS build (simulator bundle + device archive): queued; Android build (arm64-v8a): completed/success.)


### 2026-12-09 09:26 UTC state

- Code head: `151143f228135305c000b4f5fe032cf6bf17510a`; current branch `feature/configurable-cache-location`. The R2(d) code push is recorded in the preceding entry; this is a log-only handover commit.
- Item: R2(d) native seek-overlay pixel/decode guard.
- Done: base64 cap checked before decoding; native JPEG/PNG dimensions checked before decode; source surface, output DIB and compressed bytes reserve the process budget; regression tests and media architecture note included. No API signature or binding changes.
- Left: run 344 CI verification (especially Windows nativeplayer/app packages), complete remaining R2 memory-budget paths and Phase A whole-PR sweep, then Phase C matrix and PR-body handover.
- Exact next step: inspect run `48270779018` as soon as its jobs become available; continue the remaining Phase A sweep while CI runs.
- Last CI: run `48269004944` on `12ae5e3` — Tests/frontend PASS, race PASS, browser PASS, bindings PASS, static/vulnerability PASS, Android PASS; Windows job failed only in unrelated mountfs timed test while changed media and nativeplayer packages passed; Linux Wails was still running, WebKit/iOS/macOS queued. Run 344 `48270779018` was queued on code head `151143f` at 09:26:42 UTC.


### D-R4-1 — 2026-12-09 09:42 UTC

- Test-first reproduction: `TestValidateCacheBaseRejectsOverlapWithCurrentCustomCache` covers both a new cache nested inside the current custom cache and a new cache whose TDrive child contains the current custom cache. It also asserts that re-selecting the exact active custom base remains valid. Before the guard, the overlapping paths passed validation and could overwrite or later delete active cache state.
- Cleanup regression: `TestCleanupPendingCacheLocationsPreservesActiveNestedCache` journals `{outerBase, TDrive}` while the active cache is `outerBase/TDrive/sub/TDrive`, with a staged mount write below the active cache. It asserts both volume markers, the staged bytes and a zero-attempt journal record survive startup cleanup.
- Fix: cache selection compares the candidate TDrive directory with the current custom cache using `datadir.PathsOverlap`, which checks lexical containment and filesystem aliases. Exact same active base remains selectable; overlapping parent/child targets are rejected.
- Cleanup now checks the previous and active cache directories for overlap before recursive removal. It retains the record without incrementing retries, because the target is unsafe only while the nested active cache is in use; it may become safely removable after a later cache switch.
- Architecture note updated in `docs/architecture/cache-storage.md`; SPEC-MATRIX CL-10 updated to T with both regression tests. No generated bindings touched.
- Bug hunt D-R4-1: child target, ancestor target, equal active target (still allowed), Windows case-folding on exact-base selection, filesystem aliases through `PathsOverlap`, missing target suffix below an existing parent, mount-staging under active target. The cleanup check runs before opening/removing the previous tree; no cleanup attempt is consumed on overlap.
- Verification: tests not run locally (GitHub-only session; no Go toolchain). They are regression tests that fail before the code guards. CI run `48270779018` on code head `151143f`: Go/frontend, race, static, generated bindings, browser, Android, Linux and Windows PASS; WebKit/iOS/macOS were still queued at the last poll.

### 2026-12-09 09:42 UTC state

- Parent branch head: `f0d81a605de32f6d37649ee740a0aff40a7beb76` (reviewer added D-R4-1..4 and SPEC-MATRIX at 09:35 UTC); base tree `16ec6ff103134ea3453641039dd5042aeed1bcbe`.
- Item: D-R4-1, prevent selected/cleanup cache roots from overlapping the active custom cache.
- Done: nested and ancestor overlap validation plus startup cleanup guard; regression tests in app/datadir packages; cache-storage architecture note and CL-10 matrix evidence updated.
- Left: CI validation on this head; then D-R4-2 offline-volume retry semantics, D-R4-3 gofmt, D-R4-4 limit-decrease wait behavior, followed by Phase R/V/X/A/C.
- Exact next step: commit and push D-R4-1 on the current head, then inspect its Go/race/Windows checks while continuing D-R4-2 preparation.
- Open question: whether a non-identical junction spelling of the exact same active cache should be accepted; current validation rejects alias-based overlaps unless the canonical base string is identical.
- Last CI: run `48270779018` on `151143f` — Go/frontend PASS, targeted race PASS, static/vulnerability PASS, generated bindings PASS, browser contracts PASS, Android PASS, Wails Linux PASS, Wails Windows PASS; WebKit/iOS/darwin still queued at the last poll.
- AGENTS.md checked: Read by task; Where code belongs; Architecture and data safety; Commands and generated files; Verification.


### 2026-12-09 09:45 UTC state

- Head SHA: `f8bddb44b5edd082418d0f34738b937869961785`; code item D-R4-1 committed. Run `48273784230` / job batch 347 is pending on this exact head.
- Item: D-R4-1, validate and clean up cache roots without overlapping the active custom cache.
- Done: nested and ancestor overlap checks; exact same base stays valid; cleanup retains unsafe overlapping journal records; regression tests and architecture note committed.
- Left: run 347 verification before marking CL-10 T; D-R4-2 unreachable-volume retry semantics; D-R4-3 formatting gate; D-R4-4 budget waiter after limit decrease; then remaining V/X/A/C matrix rows.
- Exact next step: inspect `removePendingCacheTree` and its errors, then make an offline-volume regression that runs cleanup six times and verifies marker/staging/root discovery after remount.
- Last CI: run `48270779018` on `151143f` — Go/frontend, race, static, bindings, browser, Android, Linux and Windows PASS; WebKit/iOS/macOS cancelled by run 347. Run 347 `48273784230` pending.
- Matrix: CL-10 remains P until the new nested-cache regression passes on CI.


### 2026-12-09 09:55 UTC state

- Head SHA: `d5e00c0c656eb3cbd7bd0fa298f1fcb56f36ff11`; code commit `D-R4-5: import strings for cache path comparison`; parent `3e91741d4b7c94869f15ffcc0e835e9fbac5a71e`.
- Item: D-R4-5, minimal compile fix for D-R4-1.
- Done: added `strings` to `internal/app/cache_location.go`; code diff was one insertion in one file; no production behavior beyond enabling the already-reviewed Windows case-fold branch; generated bindings untouched. The GitHub Contents API fast-forwarded this code commit.
- Left: required CI on exact head `d5e00c0`. Reviewer requires both Tests and frontend build and Static and vulnerability analysis PASS before D-R4-5 closes; then D-R4-1 tests must be confirmed on that exact head. D-R4-2 remains queued until that gate passes.
- Exact next step: locate the Actions run for `d5e00c0`, inspect Tests/frontend and Static first, continue other checks while they execute, and do not make another code push until both required jobs pass.
- Last CI: run `48273784230` on `f8bddb4` — Tests/frontend, race, static/vulnerability, Android, Linux Wails and Windows Wails FAIL from the same `undefined: strings` compile error; Browser and Generated bindings PASS; WebKit/iOS/darwin cancelled. The new code SHA `d5e00c0` has been pushed; Actions API had not yet exposed a run at state capture.


### D-R4-5 CLOSED — 2026-12-09 10:03 UTC

- Fixed code head: `d5e00c0c656eb3cbd7bd0fa298f1fcb56f36ff11`; required run: `48275836171`.
- **Tests and frontend build: PASS**. Steps `Typecheck frontend`, `Lint frontend`, `Test frontend with coverage`, `Build frontend`, `Run Go tests`, and `Run Go vet` all completed successfully. The Go test step reported `ok TDrive/backend/datadir`, so both D-R4-1 regressions ran and passed on the fixed head.
- **Static and vulnerability analysis: PASS** on the same head. Generated bindings PASS; Android build PASS.
- D-R4-5 is closed. D-R4-1's compile issue is corrected and its new app/datadir tests pass on this head.
- Separate CI finding: Wails build (darwin/arm64) failed in `backend/media/TestOpenExternalImageFallsBackToBoundedPreviewWhenOriginalExceedsPixelLimit`: `thumbnail.GenerateLocal` rejected the fixture because the test lowered the shared budget to 8 MiB, below the native ImageIO sampled decoder's fixed 16 MiB encoded-buffer reservation. The failing step was the native cache/auth/media test suite; the test fixture will be raised to 32 MiB in a separate test-only fix. This is not the missing-import failure and does not invalidate D-R4-5's two required gates.
- Run 348's race, browser, Linux, Windows, WebKit and iOS jobs were still running/queued at state capture; the macOS leg above failed and Android passed. Continue collecting the run ledger.

### 2026-12-09 10:03 UTC state

- Branch head before this log update: `bf83ea2304fa030fd9762d3c3c9635c2d4355a43`; exact code SHA verified: `d5e00c0c656eb3cbd7bd0fa298f1fcb56f36ff11`.
- Item: D-R4-5 closed after the two required CI gates passed on the code head; D-R4-1's two new tests passed in `backend/datadir`.
- Done: missing `strings` import committed; full test/frontend job PASS; static/vulnerability PASS; generated bindings PASS; Android PASS. Captured independent macOS external-image preview test fixture issue above.
- Left: fix the macOS R2(b) test fixture without changing production code, collect the rest of run 348; then continue D-R4-2 test-first -> failing CI -> production fix -> passing CI. D-R4-3 formatting and D-R4-4 active limit decrease follow.
- Exact next step: after the 10-minute code-push interval, push the one-line 8 MiB -> 32 MiB test-fixture correction and its state; then collect the resulting run before moving to D-R4-2.
- Last CI: run `48275836171` on code head `d5e00c0` — Tests/frontend PASS; Static/vulnerability PASS; generated bindings PASS; Android PASS; macOS Wails FAIL only in the external-image fallback test budget fixture (8 MiB < native sampled decoder working set); race, browser, Linux, Windows in progress; WebKit/iOS queued.


### 2026-12-09 10:18 UTC state

- Session recovered at branch head `0c8cf548ff46e4fd38b1d923a4c31feb7a756b45`; re-read START-HERE, README, AGENTS.md, CONTRIBUTING.md, DIRECTIVE and last 20 commits. AGENTS.md checked: all.
- Run 348 `48275836171` completed core gates: Tests/frontend PASS, Static/vulnerability PASS, race PASS, bindings PASS, browser PASS, Linux PASS, Android PASS. Windows Wails failed `TestValidateCacheBaseRejectsOverlapWithCurrentCustomCache/same_current_cache_remains_selectable`: Windows resolved path uses a short-name spelling, so string equality missed the same active directory. macOS Wails failed `TestOpenExternalImageFallsBackToBoundedPreviewWhenOriginalExceedsPixelLimit`: test budget 8 MiB was below ImageIO sampled decoder working set. iOS cancelled; WebKit queued; Windows Store skipped.
- Recovered D-R4-2 draft is stashed separately. Current top fix is the run-348 Windows regression plus macOS fixture; code change uses `os.SameFile(rootInfo, activeInfo)` for active-root identity and gives the image fallback test 32 MiB headroom above current use.
- Next: push these two small corrections with this handover; require the new CI run to compile and pass Tests/frontend + Static. Then return to D-R4-2 test-first (missing volume across six starts, retained journal + recovered staging root), as directed. No local Go toolchain; CI is the verification source.


### 2026-12-09 10:30 UTC state

- Code head `471817014700a03b85076eba3b9094818234beb7`; current item D-R4-2 test-first preparation. START-HERE, README, AGENTS.md, CONTRIBUTING.md, DIRECTIVE and last 20 commits checked; AGENTS.md checked: all.
- Run 349 `48280084965`: Tests/frontend PASS (Go tests + Go vet); Static/vulnerability PASS; targeted race PASS; bindings PASS; browser PASS; Android PASS. Windows and macOS native cache/auth/media tests PASS; Linux, Windows and macOS packaging still running; WebKit and iOS queued.
- D-R4-2 test-only patch is local in `backend/datadir/datadir_test.go`: unavailable-volume record remains at zero attempts, six offline-start iterations preserve staged mount data for remount, and permanent invalid-root failures still hit the five-attempt bound. `git diff --check` passes; diff is one test file, 80 additions / 11 deletions; no truncation marker.
- Next: let run 349 finish without cancelling platform checks; then push D-R4-2 test-only with its own failing CI evidence. Production cleanup fix and architecture/matrix update remain separate and unpushed.


### Run 349 (48280084965) — final observed ledger, 2026-12-09 10:34 UTC

Run URL: https://github.com/silicon-valley-mafia/TDrive/actions/runs/48280084965
Head: `471817014700a03b85076eba3b9094818234beb7`.

| Job | Result |
|---|---|
| Tests and frontend build | success |
| Generated bindings | success |
| Browser frontend contracts | success |
| Android build (arm64-v8a) | success |
| WebKit media contracts | QUEUED |
| Static and vulnerability analysis | success |
| Targeted race detector | success |
| Wails build (linux/amd64) | success |
| iOS build (simulator bundle + device archive) | QUEUED |
| Wails build (darwin/arm64) | success |
| Wails build (windows/amd64) | success |
| Windows Store sideload package | skipped |

- Core verification on this exact head: Tests/frontend PASS (frontend typecheck, lint, coverage, build, Go tests, Go vet); Static/vulnerability PASS; targeted race PASS; generated bindings PASS; browser contracts PASS; Android PASS; Linux Wails PASS; Windows Wails PASS; macOS Wails PASS.
- The D-R4-1 Windows exact-active-cache regression passes in the Windows native cache/auth/media step. The adjusted external-image bounded-preview test passes in the macOS native cache/auth/media step; macOS media cache invalidation and signing-isolation checks also pass.
- WebKit and iOS remain QUEUED at this snapshot. They are not reported as passes; retain their queued state and allow the reviewer to rerun dropped macOS legs if a new code push supersedes this run.


### 2026-12-09 10:38 UTC state

- Test-only code head: `b564daf32b1786a927e05eed9ca2acc44ab48198`; parent `05637594fade54eccbf59718ec6158923546a1f9`.
- Item: D-R4-2 test-first reproduction. The single code commit changes only `backend/datadir/datadir_test.go`: existing missing-volume test now requires no error and zero attempts; adds six offline-start/remount/staging-root regression; preserves five-attempt expiry for permanent invalid-root failures. No production cleanup changes included.
- Evidence rationale: without D-R4-2, `removePendingCacheTree` wraps missing-base `os.ErrNotExist`; cleanup currently increments `Attempts`, returns an error and drops the record after five starts. The new test expects six calls to retain a zero-attempt journal, then recover the staged bytes/root after remount. `git diff --check` passed; file size 95,255 bytes; no truncation marker.
- CI: run for `b564daf` pending Actions indexing. Await both Tests/frontend (expected datadir red) and Static/vulnerability before applying production fix. No other code pushed.
- Previous run 349 `48280084965` on `4718170`: Tests/frontend, Static, race, bindings, browser, Android, Linux, Windows and macOS Wails PASS; WebKit and iOS were queued and may be cancelled by this test-first push.


### D-R4-2 test-first evidence and fix — 2026-12-09 10:48 UTC

- Test-only code head: `b564daf32b1786a927e05eed9ca2acc44ab48198`; CI run: [48282780276](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48282780276).
- **Observed red is specific to D-R4-2.** Tests/frontend failed `Run Go tests` in `backend/datadir` at `TestCleanupPendingCacheLocationsRetainsUnavailableVolume` and `TestCacheCleanupKeepsMissingVolumeUntilMountRecovery`; both showed cleanup treating missing previous base as attempt 1/5 and returning an error. Targeted race detector failed the same two datadir tests. Linux, Windows and macOS native cache/auth/media steps also failed the same two tests. The permanent-invalid-root retry test passed, confirming five-attempt expiry remains independently covered.
- **Static and vulnerability analysis: PASS** on the test-only head (staticcheck and govulncheck completed). Generated bindings, browser contracts and Android passed; WebKit and iOS were cancelled/queued when subsequent changes replaced the head.
- Production fix code commit: `68f3a7430adf74f9d554d18f8340fb1832c01948` (parent `f3e4370cb4383294ba7e6b38afd2f320718c6542`). `removePendingCacheTree` now wraps only `os.OpenRoot(target.Base)` `os.ErrNotExist` with `errUnavailableCacheCleanupBase`; cleanup retains that record with zero retries and logs one warning per cleanup pass. Marker-not-found, marker-mismatch, invalid-child and other errors still take the bounded retry path. This keeps recovery staging discoverable after remount.
- Supporting docs updated in `docs/architecture/cache-storage.md`. SPEC-MATRIX CL-10 is now T based on run 349; CL-14/CL-15 remain P until the fix is green on its own CI head. Counts now T 27 / U 10 / P 15 / M 9 / C 2.
- **Run 351:** `48284494808` queued on exact fix code head `68f3a74`. Required next gate: Tests/frontend (both offline-volume tests PASS) and Static/vulnerability PASS. Do not mark CL-14/15 T until these pass.

### 2026-12-09 10:48 UTC state

- Branch head before this log-only append: `68f3a7430adf74f9d554d18f8340fb1832c01948`; D-R4-2 production fix pushed after test-first run 350.
- Done: isolated regression committed and recorded red on Linux/Windows/macOS, main Go suite and race suite; static compile/analyzers green; production sentinel and zero-attempt retention fix committed with architecture note and CL-10 matrix evidence.
- Left: run 351 verification on the exact fix head; then mark CL-14/CL-15 T only after both tests pass. D-R4-3 formatting and D-R4-4 limit-decrease waiter remain next in queue.
- Last CI: run 350 `48282780276` on `b564daf` — Tests/frontend FAIL only in the two new missing-volume tests; Static/vulnerability PASS; race FAIL same two tests; Linux/Windows/macOS native cache suites FAIL same tests; Android, bindings, browser PASS; WebKit/iOS cancelled or queued.


## D-R4-2: DONE 2026-12-09 11:02 UTC 68f3a7430adf74f9d554d18f8340fb1832c01948

- Test-first commit: `b564daf32b1786a927e05eed9ca2acc44ab48198`; observed red: run [48282780276](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48282780276). Tests/frontend and race failed the two offline-volume tests; Linux, Windows and macOS native cache suites reproduced them. Permanent-invalid-root retry test passed.
- Fix commit: `68f3a7430adf74f9d554d18f8340fb1832c01948`; exact verification: run [48284494808](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48284494808). Tests/frontend PASS including `ok TDrive/backend/datadir`; Static/vulnerability PASS; targeted race PASS; Linux Wails PASS; Windows Wails PASS; Android PASS; generated bindings PASS; browser contracts PASS. macOS Wails and iOS were still running; WebKit queued at state capture.
- Fix wraps only an unavailable `os.OpenRoot(target.Base)` with `errUnavailableCacheCleanupBase`. Cleanup preserves that journal record with zero retry increments and emits one warning per cleanup pass. Marker errors, invalid cache children and all other failures retain bounded retry behavior.
- Regression protects six offline cleanup starts, the staged file bytes after remount, and the staging-root lookup for drive 7. The permanent invalid-root test preserves five-attempt expiry.
- Updated `.review/SPEC-MATRIX.md`: CL-14 and CL-15 are T; CL-15 evidence is intentionally limited to staged-byte retention and root discoverability, not end-to-end coordinator replay. Counts: T 29 / U 10 / P 13 / M 9 / C 2.

### 2026-12-09 11:02 UTC state

- Current branch head before this log/matrix-only commit: `616f4f8f440d50f8e52ec18b64db226bd34519dc`; D-R4-2 fix code head remains `68f3a7430adf74f9d554d18f8340fb1832c01948`. AGENTS.md checked: task row, Where code belongs, Architecture and data safety, Commands and generated files, Verification; TESTING.md reviewed.
- Item: D-R4-2 closed on run 351 core gates; CL-14/CL-15 matrix evidence updated.
- Done: test-first failure captured, narrowly scoped offline-base sentinel fix, exact-head main/static/race/Linux/Windows verification. No new code in this commit.
- Left: collect remaining run 351 macOS Wails, iOS and WebKit outcomes; then D-R4-3 (manual gofmt cleanup in five identified files), followed by D-R4-4 waiting-reservation behavior. D-R4-3 static-analysis output must be checked for gofmt diffs after its code push.
- Exact next step: inspect all five identified files against gofmt style and prepare a formatting-only batch; do not hand-edit generated bindings. Recheck DIRECTIVE and AGENTS before the next code commit.
- Last CI: run `48284494808` on `68f3a74` — Tests/frontend PASS, Static/vulnerability PASS, race PASS, Linux PASS, Windows PASS, Android PASS, bindings PASS, browser PASS; macOS Wails and iOS in progress; WebKit queued.


### 2026-12-09 11:11:51.588 UTC state

- D-R4-3 formatting-only code commit: `96bdf0e988e7a55f78b7128b85092ed739a8b6d3`; branch parent before this push: `4492d321e2802bc67e8cb5b023bf1b2842f3eaf6`. Matrix RV-31 moved to U pending exact-head CI. AGENTS.md checked: Commands and generated files + Verification; TESTING.md reviewed earlier in this item.
- Scope: five reviewed Go files only. Corrected Effective literal alignment, duplicate blank lines, relative-path continue indentation, cache-cleanup error-var alignment, and two single-line if blocks. No behavior changes or generated bindings.
- Local checks: `git diff --check` PASS; diff 5 files, 14 insertions / 13 deletions. No local gofmt/Go toolchain available; no compile claim.
- Previous run 351 `48284494808` on `68f3a74`: Tests/frontend, Static/vulnerability, race, Linux, Windows, Android, bindings, browser and iOS PASS; macOS Wails was building and WebKit queued when this formatting push was prepared.
- Exact next step: inspect the workflow run for the D-R4-3 branch tip; wait for Static/vulnerability and Tests/frontend on that code-containing head, then inspect the static log for any gofmt diffs. Only after that gate proceed to D-R4-4.


### 2026-12-09 11:18:06.356 UTC state

- Code head `518578054d8cb93c743c8c199a42636b88669efc` (`D-R4-3: guard reviewed files against gofmt drift`); exact CI run: `48289539830`.
- Item: D-R4-3. Added `gofmt_test.go` with `TestReviewedGoFilesRemainGofmtClean`, comparing each reviewed file with `go/format.Source`. Formatting-only corrections are in the preceding `96bdf0e` commit; this code commit provides an executable CI guard. This test would reject the pre-format contents of the five files.
- Done so far on run 352: Generated bindings PASS; Linux and Windows native cache/auth/media test steps PASS. Other jobs are still in progress/queued; main Go tests have not started yet. Exact current job ledger:

| Tests and frontend build | IN_PROGRESS |
| WebKit media contracts | QUEUED |
| Generated bindings | success |
| Targeted race detector | IN_PROGRESS |
| Android build (arm64-v8a) | IN_PROGRESS |
| Wails build (darwin/arm64) | QUEUED |
| Wails build (linux/amd64) | IN_PROGRESS |
| Static and vulnerability analysis | IN_PROGRESS |
| Browser frontend contracts | IN_PROGRESS |
| iOS build (simulator bundle + device archive) | QUEUED |
| Wails build (windows/amd64) | IN_PROGRESS |
- Left: wait for Tests/frontend (including `TestReviewedGoFilesRemainGofmtClean`) and Static/vulnerability on this exact head. Inspect the Static job log for formatter output. RV-31 stays U until the exact-head gate passes.
- Exact next step: keep polling run `48289539830`; after required gates pass, append final RV-31 evidence and then start D-R4-4 test-first. No further code push before both compile gates pass.


### 2026-12-09 11:29:43.231 UTC state

- D-R4-3 formatting correction code commit is this head; prior head `0590025aa1b5900ca213552c69e19e4dfce89d7e` was tested in run `48289539830` (run 352).
- Run 352: Static/vulnerability PASS; Generated bindings, browser, Android, Linux Wails and Windows Wails PASS. Tests/frontend FAIL and targeted race FAIL only because `TestReviewedGoFilesRemainGofmtClean` found three remaining gofmt differences: missing top-level blank line before `ResolveFromFile`; unaligned `CacheCleanupTarget` fields; and excess alignment spaces on `Service.uploadOnce` / `Service.uploadSem`. The other two audited Go files passed.
- This code commit corrects exactly those three formatting differences. The formatter regression remains in `gofmt_test.go`; no behavior or generated bindings changed. AGENTS.md checked: Commands and generated files + Verification.
- Exact next step: inspect the new CI run on this formatting-fix head; require Tests/frontend (including all five formatter subtests) and Static/vulnerability PASS before marking RV-31 T or starting D-R4-4.


### 2026-12-09 11:40:21.285 UTC state

- D-R4-3 diagnostic code commit: `24e18264797d5930a69d1809903dd1fa7c595e8a`; parent `0722aa3997a4166590b9f2dc04e87894c65a9dc9`. Added source-vs-Go-1.26 formatter context to `TestReviewedGoFilesRemainGofmtClean`; assertion remains strict and no production code or generated bindings changed.
- Previous run 354 `48291966039` on `0722aa3`: Tests/frontend FAIL and race FAIL only because `internal/app/cache_location.go` remains not gofmt-clean; the other four reviewed files pass. Static/vulnerability PASS; browser PASS; Android PASS; Windows PASS; generated bindings PASS. Linux Wails and iOS still running; macOS Wails and WebKit queued.
- D-R4-3 remains open; RV-31 stays U. The current guard will print the first source/gofmt line context for the remaining file on this exact code head.
- Exact next step: inspect the new run for `24e1826`; read the new mismatch context and apply only the remaining Go 1.26 whitespace correction. After Tests/frontend + Static PASS, mark RV-31 T and proceed to D-R4-4 test-first.


### 2026-12-09 11:50 UTC state

- Current branch head `f64835f245afb5e95cdb30bfa68cbd26168cd879`; item D-R4-3 formatter gate. AGENTS.md checked: Commands and generated files + Verification.
- Run 354 `48291966039` on code head `0722aa3997a4166590b9f2dc04e87894c65a9dc9`: Tests/frontend FAIL and race FAIL solely because `TestReviewedGoFilesRemainGofmtClean` reports `internal/app/cache_location.go` not gofmt-clean; the other four reviewed files pass. Static/vulnerability PASS; browser PASS; generated bindings PASS; Android PASS; Linux PASS; Windows PASS; WebKit PASS; iOS PASS; macOS Wails in progress.
- A diagnostic test update exists as commit `24e18264797d5930a69d1809903dd1fa7c595e8a`, but its preceding final ref update landed on the `[skip ci]` state commit, so no workflow run was triggered for that intermediate code commit. No verification is claimed for `24e1826`.
- Left: make a new code push that runs the formatter diagnostic on its exact head. The prepared version logs Go `runtime.Version()` and quoted source/gofmt line context. Then apply only the remaining internal/app formatting correction; RV-31 remains U.
- Exact next step: push diagnostic test commit `9b09b6a9595027e51a31cbfad00a2c5a1b802dd5` (rebased onto any newer branch head if needed), confirm Actions run for that exact SHA, append its run ID and continue.


### 2026-12-09 11:54:53.863 UTC state

- D-R4-3 diagnostic code commit: `762d71dbec58bbd8d419c20724eeea03034e6593`, parent `a7c6630a93a03e847dec11c97fc77b5fb1f1cefa`. It adds `runtime.Version()` and byte-quoted source/gofmt mismatch output to `TestReviewedGoFilesRemainGofmtClean`; strict comparison remains unchanged and no production code or generated bindings are changed.
- This handover is the next commit in the same branch push; code diff is `gofmt_test.go` only. The diagnostic exists because run 354 `48291966039` on `0722aa3` failed Tests/frontend and race solely for `internal/app/cache_location.go`; other four files passed. Static/vulnerability, bindings, browser, WebKit, Android, Linux, Windows and iOS passed; macOS Wails was still running at last check.
- Left: inspect the exact-head Actions run, read the quoted Go 1.26 mismatch, apply only the remaining formatting correction, then require Tests/frontend and Static PASS before RV-31 becomes T. D-R4-4 stays queued.
- Exact next step: finish this push with the append-only handover and inspect the new run ID. State GO; AGENTS.md and CONTRIBUTING.md, START-HERE, README and DIRECTIVE checked.


### 2026-12-09 12:05:24.431 UTC state

- D-R4-3 final formatting correction code commit: `b229efa1740e36a5d9026b0017d0f4ff2fb1215c`; parent `732bacbb92aa90576931195f15adfcc42dd01c42`. Run 356 `48296248578` on prior head `732bacb` exposed the exact Go 1.26.11 mismatch: in `internal/app/cache_location.go`, gofmt inserts a standalone `//` between the `ensureCacheVolumeMarker` doc comment and `//lint:ignore U1000`. The other four reviewed files passed the strict formatter subtests.
- Correction is one blank comment line only. No runtime behavior, imports, generated bindings or other files changed. Tests/frontend and race on run 356 failed only at this formatter guard; Static/vulnerability PASS; Generated bindings PASS; Android PASS; Windows PASS; browser PASS. Linux AppImage and iOS/macOS/WebKit legs were still running/queued at last snapshot.
- Left: verify this exact head with Tests/frontend (including all five formatter subtests) and Static/vulnerability. If they pass, mark RV-31 T with run evidence and proceed to D-R4-4 test-first. D-R4-4 remains read-only/prepared; no changes yet.
- AGENTS.md/CONTRIBUTING.md, START-HERE/README and current DIRECTIVE checked before push; State GO. Exact next step: wait for the new run on this branch tip, inspect Tests and Static, then close D-R4-3 only if all five subtests pass.


### 2026-12-09 12:16 UTC state

- Session recovery: branch `feature/configurable-cache-location` clean and rebased; current head `9f9bfac4f96bc31b1bdd4894ac746aa4e6a80757`. AGENTS.md checked: all; START-HERE, CONTRIBUTING, DIRECTIVE, README, latest AGENT-LOG and REVIEW checked.
- Recovered item: D-R4-3 formatter gate. Run 365 `48298038952` on this exact head: Tests/frontend PASS, Static/vulnerability PASS, race PASS, generated bindings PASS, browser PASS, Android PASS; Windows Wails FAIL in `TestCoordinatorBoundsAdmittedAndConcurrentOperations`; Linux Wails, darwin, iOS and WebKit pending.
- Done: final Go 1.26 formatter correction is code commit `b229efa1740e36a5d9026b0017d0f4ff2fb1215c`; the required formatter test and compile gates pass on run 365. D-R4-2 is previously recorded complete.
- Left: capture the final run-365 ledger and diagnose the Windows mountwrite timeout; do not move to D-R4-4 until the red job is resolved or independently established as a flake.
- Exact next step: inspect the Windows test's timeout boundary and recent run history; adjust only if supported by the evidence, then run the exact-head CI compile/tests gate. No open owner question.


### 2026-12-09 12:21 UTC state

- Branch: `feature/configurable-cache-location`, remote head `4f4f4abb021ae813491b71b1acb92dc1c81bc43d`; local work is limited to an uncommitted test-only edit in `backend/mountwrite/coordinator_test.go`. AGENTS task row, TESTING.md, and transfers-and-mounts architecture guide checked.
- CI run 365 `48298038952` on `9f9bfac`: Tests/frontend, Static/vulnerability, race, bindings, browser, Android and Linux Wails PASS; Windows Wails FAIL in `TestCoordinatorBoundsAdmittedAndConcurrentOperations`; darwin, iOS and WebKit remain pending.
- Bug hunt: the same Windows daemon/mount step passed in run `48280084965`; run 365 shows context deadline cancellation at 10.26s. The test starts its 10s context before file-backed SQLite schema and staging setup. The prepared test-only correction uses `t.Context()` for setup and a 30s bounded hang guard only for the concurrency assertions; all admission/concurrency assertions remain unchanged.
- Left: re-read AGENTS.md Commands/Verification and current DIRECTIVE, then push this single-file test correction and inspect Static, Tests/frontend and the Windows test result on the exact new head.
- Exact next step: run the required pre-push instruction checks, verify the patch/diff, commit and push once; no product behavior or generated bindings changed.


### 2026-12-09 12:24 UTC state

- Current head: `01b2aa1e2cd0a1ceb4ba69616a6a169bfe1ae1d0` on `feature/configurable-cache-location`; tree contains only the test-only timeout adjustment in `backend/mountwrite/coordinator_test.go` above the session-start and CI-diagnosis log commits. Working tree clean after syncing the session.
- Code commit `01b2aa1` moves the operation timeout to after file-backed SQLite and staging setup, uses `t.Context()` and a 30s hang guard. Admission and concurrency assertions were not weakened.
- CI run 367 `48301164070` is indexed against this exact SHA (created 12:23:57 UTC, currently pending); the immediate check lookup had not yet exposed job results. Prior run 365 `48298038952` on `9f9bfac` passed Tests/frontend, Static/vulnerability, race, bindings, browser, Android and Linux Wails; Windows Wails failed the old 10s test; darwin, iOS and WebKit were pending at last poll.
- Left: wait for Static/vulnerability and Tests/frontend on exact head `01b2aa1`; inspect Windows daemon/mount tests for this run and record final platform ledger.
- Exact next step: poll run 367, wait for both mandatory compile/test gates before any further code push; no owner question and no PR status action.


### Bug hunt D-R4-3

- Five-file formatter guard: run 367 `48301164070` on exact code SHA `01b2aa1e2cd0a1ceb4ba69616a6a169bfe1ae1d0` passes Tests and frontend build (including `TestReviewedGoFilesRemainGofmtClean`) and Static/vulnerability. Static log has no formatter diagnostics. RV-31 is now T.
- The previous failing Go 1.26.11 mismatch was isolated to a standalone `//` required between the `ensureCacheVolumeMarker` doc comment and `//lint:ignore U1000` in `internal/app/cache_location.go`; the correction was formatting-only. The other four reviewed files had already passed the guard.
- CI red follow-up: run 365 exposed the unrelated Windows timeout in `TestCoordinatorBoundsAdmittedAndConcurrentOperations`; the same Windows daemon/mount step passed in run 352. The test's 10-second context had included file-backed setup; commit `01b2aa1` starts a 30-second hang guard after setup and retains all admission/concurrency assertions. Run 367 Windows step 9 passes.

## D-R4-3: DONE 2026-12-09 12:31 UTC 01b2aa1e2cd0a1ceb4ba69616a6a169bfe1ae1d0

- Run 367 `48301164070` on this code SHA: Tests and frontend build PASS; Static and vulnerability analysis PASS. The Windows daemon/mount/folder-download step also PASS; Windows job remains in its app-build steps. Browser contracts, Android and generated bindings PASS. Linux Wails and race detector remain in progress; darwin, iOS and WebKit are queued.
- All five gofmt-guarded files pass; no production behavior or generated bindings changed by the formatter correction. RV-31 -> T.

### 2026-12-09 12:31 UTC state

- Head before this log/matrix-only commit: `79fa792db9f16c5302e5de637a3ed2739b15195d`; verified code head `01b2aa1e2cd0a1ceb4ba69616a6a169bfe1ae1d0`. Branch: `feature/configurable-cache-location`.
- Done: D-R4-3 is closed on run 367 `48301164070`; RV-31 is T. Tests/frontend and Static/vulnerability PASS on exact code SHA; Windows daemon/mount test step PASS. Browser, Android and generated bindings PASS; no failures.
- Left: D-R4-4 (lowered memory limit while a reservation waits), test-first. Run 367's Windows app build, Linux Wails, race, darwin, iOS and WebKit legs remain to be recorded.
- Exact next step: re-read the AGENTS.md memory-budget task row and relevant architecture note; inspect `backend/memorylimit/budget.go` and its tests; add only a failing regression test for a waiter that still fits the floor-adjusted maximum, push it separately, and wait for the exact-head run before changing production code. State GO; no owner question; no PR status action.


### 2026-12-09 12:36 UTC state

- Branch: `feature/configurable-cache-location`; current remote head before this commit `66533a962dad9525745df263664bc1841d45b5f6`. Local session rebased to that head and clean. Current directive remains GO; no newer REVIEW.md entries than the 10:08 UTC review were found. AGENTS.md, TESTING.md, DIRECTIVE, REVIEW, architecture index, transfers-and-mounts working-set section, Gallery budget section, `backend/memorylimit/budget.go` and `budget_test.go` re-read.
- Done: D-R4-3 completed on code SHA `01b2aa1e2cd0a1ceb4ba69616a6a169bfe1ae1d0`, run 367 `48301164070`; Tests/frontend, Static/vulnerability, race, Windows, Linux, Android, browser, and Generated bindings PASS. Darwin, iOS and WebKit remain queued.
- Active: D-R4-4, test-first. Current implementation re-checks `bytes > b.limit` on each wake, so a request admitted to wait at limit 100 returns `ErrReservationTooLarge` after `SetLimit(50)`. Proposed test keeps the original 60-byte waiter pending, confirms a new 51-byte request at limit 50 is still rejected, then raises the limit and releases the existing 80-byte hold to admit the old waiter.
- Left: run this test-only commit through exact-head CI and verify it fails for the described reason while Static/vulnerability passes; do not change `budget.go` until the failing test result is recorded.
- Exact next step: inspect the new run for `TestBudgetWaiterSurvivesLimitDecreaseWithinStartingLimit`; after the failure and Static compile gate are recorded, make the smallest production fix and run the same test green. No owner question; no PR-level action.


### 2026-12-09 12:44 UTC state

- Head: `e45aef9a5daa63952d3adfa0c229f471c4419ff8` on `feature/configurable-cache-location`; clean/rebased. AGENTS.md: all; START-HERE, CONTRIBUTING, DIRECTIVE, README, REVIEW and TESTING read; D-R4-4 task row and memory-budget/transfer architecture rechecked.
- D-R4-4 test-only commit `113581c8cf5b068e19fe45a6c209ebb490654190` is included in current head `e45aef9a5daa63952d3adfa0c229f471c4419ff8`; current directive GO.
- Run 368 `48303540066` cancelled wholesale when reviewer commit superseded it. Run 369 `48303828901` also cancelled at 12:43:04 UTC: Tests/frontend had just started `go test` while downloading `golang.org/x/term`; Static had begun `staticcheck`. Neither produced a test result or compile-gate result; no failure/pass is claimed.
- Done: deterministic regression is pushed; it asserts existing waiter stays pending after 100→50 limit reduction, a new 51-byte request still fails at 50, and the old waiter succeeds after capacity/limit recover.
- Left: get reviewer/owner to permit a CI execution that is not cancelled, or another supported way to run the exact Go test + Static compile gate; do not change `budget.go` until the expected failure and compile gate are evidenced. Phase W remains next, per directive.
- Exact next step: inspect for a reviewer-scheduled workflow run on this same code tree; otherwise append a QUESTION about repeated cancellation and continue independent read-only analysis. Open question: who/what cancelled run 369? No PR-level actions taken.


### 2026-12-09 12:52 UTC state

- Head before push: `357809c99301feec761c6a7a3fe5704840fae086`; item D-R4-4, test-first batch commit 2/4. AGENTS.md Commands and generated files + Verification rechecked; current DIRECTIVE remains GO.
- Added a cancellation regression: an existing 60-byte waiter must remain queued through a 100→50 limit reduction, then settle with context.Canceled when its context is canceled, with no reservation leak.
- D-R4-4 remains unverified: runs 368/369 were cancelled by newer reviewer commits before Go tests / Static compilation; no test failure or compile pass is claimed. CI batch: code commit 1/4 is `113581c`; this commit is 2/4 and carries [skip ci].
- Exact next step: add the distinct boundary test for a new request created after the limit reduction, then the fourth code commit in the batch will run CI on all D-R4-4 regression tests. No owner question; no PR-level actions.


### 2026-12-09 12:53 UTC state

- Head before this log push: `357809c99301feec761c6a7a3fe5704840fae086`; branch fetched/rebased and clean. AGENTS.md checked: all; START-HERE, README, DIRECTIVE, REVIEW, CONTRIBUTING and TESTING checked.
- D-R4-4 test-first commit `113581c8cf5b068e19fe45a6c209ebb490654190` remains in history; regression test is pushed but has no execution result. Runs 368 `48303540066` and 369 `48303828901` were reviewer-cancelled before Go tests / Static completed.
- Owner CI budget confirmed: current code batch is 1/4; next three code commits must end `[skip ci]`; the fourth triggers one workflow run. Reviewer-only commits do not count.
- Done: D-R4-4 source/test analysis; Phase W write-path inventory read-only review started. Left: minimal Reserve admission-limit fix, then W-harness and W-B1 test-first work.
- Exact next step: commit D-R4-4 fix as code commit 2/4 with `[skip ci]`; no CI result exists for the test yet. No PR-level actions taken.


### 2026-12-09 12:56 UTC state

- Head before this log repair: `69293427352335c25e6b406df9aa026b51cbf526`; the complete prior AGENT-LOG history from parent `c6d16b8` is restored below this entry, preserving the append-only log.
- D-R4-4 code batch: regression `113581c` and cancellation test `3d7994b` are commits 1/4 and 2/4; Reserve admission fix `6929342` is commit 3/4 with `[skip ci]`. No D-R4-4 CI result yet; runs 368/369 were cancelled before Go tests and Static completed.
- Fix: `Reserve` checks `ErrReservationTooLarge` once against the limit under lock at admission; later reductions preserve existing waiters. `docs/architecture/transfers-and-mounts.md` now records this behavior.
- Left: W-harness first commit is code 4/4 and will trigger the one allowed batch workflow; verify D-R4-4 regression tests and Static on that run. Directive is GO; no PR-level actions taken.


### 2026-12-09 12:59 UTC state

- Head before this push: `240337a508ac277a7ab88a34249018061f652176`; branch clean/rebased. START-HERE, README, DIRECTIVE, REVIEW, AGENTS.md, CONTRIBUTING and TESTING checked; AGENTS Commands/generated files and Verification reread.
- Code batch: `113581c` D-R4-4 waiter regression (1/4), `3d7994b` cancellation regression (2/4), `6929342` Reserve admission fix (3/4). This W-harness test-only commit is 4/4 and intentionally has no `[skip ci]`.
- Done: Phase W harness helper snapshots HOME/XDG cache+config/TMPDIR and Windows LOCALAPPDATA/APPDATA/TEMP/TMP/USERPROFILE roots plus default/custom/data roots; captures staging telemetry; samples peak bytes; classifies file deltas and fails on unknown paths; self-test covers default and custom cache temp placement and cleanup.
- Left: run the single batch workflow on the new head; verify D-R4-4 tests and Static, then check the harness test, without any further CI-triggering push until the next 4-code batch. Runs 368/369 were cancelled before tests/Static completed.
- Exact next step: inspect run 370 for Tests/frontend, Static, and Phase W harness result; then begin W-B1 test-first. No PR-level status action.


### 2026-12-09 13:17 UTC state

- Head before this push: `300b37e1fb40cc9317bb811f2ffd43b451956626`; branch verified clean/rebased. Run 372 `48308381057`: Tests/frontend PASS (Go tests + vet), Static/vulnerability PASS, targeted race PASS, Windows Wails PASS, Linux Wails PASS, Android PASS, browser PASS, Generated bindings PASS; Darwin, iOS and standalone WebKit remain queued. Zero failures/cancellations.
- Bug hunt W-harness found teardown restored `datadir.Dir()` (which includes `/TDrive`) as the argument to `datadir.Set()` (which expects the parent base), leaking a doubled path into later tests.
- Done: next batch commit 1/4 fixes restoration using `filepath.Dir(priorDataDir)` and adds a regression proving both data and cache overrides are restored exactly after a scenario. Commit carries `[skip ci]`.
- Left: finish run 372's queued platform checks; then proceed W-B1 test-first and the remaining Phase W write-path inventory.
- Exact next step: verify exact branch head / review queue and inspect W-B1 cache-directory ownership/cleanup; add a failing test before production changes. No PR-level status action.


### 2026-12-09 13:53 UTC state

- Session recovery: fetched `feature/configurable-cache-location`; `git rebase origin/feature/configurable-cache-location` reports up to date. Clean head before this handover: `78483b4b23de3098ce8e8d7282ac7ddd16b1eda8`. Recovered the latest 13:17 UTC AGENT-LOG state; REVIEW.md ends at 12:58 UTC, with no newer review entries or DEFECTs.
- Recorded run 372 `48308381057` on code SHA `300b37e1fb40cc9317bb811f2ffd43b451956626`: 9 jobs PASS (Tests/frontend, Static/vulnerability, targeted race, Windows Wails, Linux Wails, Android, Generated bindings, Browser contracts, iOS); darwin Wails and WebKit CANCELLED; Windows Store SKIPPED. No job failed; workflow conclusion is `failure` because of the two cancelled macOS jobs. Tests/frontend PASS covers the D-R4-4 waiter regression and W-harness tests.
- Recovered W-harness restoration commit `78483b4` (test-only datadir override restoration, `[skip ci]`), the first code commit in the next 4-code-commit batch. No CI result is claimed for this commit.
- AGENTS.md checked: all. START-HERE, CONTRIBUTING, DIRECTIVE, README, latest AGENT-LOG and REVIEW checked. State GO; no PR-level actions taken.
- Exact next step: re-read the task-specific architecture guides and inspect W-B1 video-thumbnail workspace callers/tests; add a test-only regression proving thumbnail workspace placement under the selected cache root before changing production code. Current next code-batch count: 1/4. Last CI run: 372 / `48308381057` (9 PASS, 2 CANCELLED, 1 SKIPPED; no failed job).

### 2026-12-09 14:00 UTC state

- Head before this push: `fefbeeb0f588f5beeae934d6e26a517b8321955b`; fetched/rebased immediately before the write; DIRECTIVE remains GO and REVIEW.md has no entry newer than 12:58 UTC.
- Item W-B1, test-first step: added media regressions requiring video-thumbnail workspaces to live directly under the selected TDrive cache directory and to fail closed when the selected-volume marker changes.
- Expected pre-fix behavior: the placement test rejects the current `os.MkdirTemp("", ...)` OS-temp workspace; the unavailable-volume test rejects the current unchecked OS-temp fallback. Tests were authored but not executed locally.
- Left: secure cache-root directory creation/removal API, Unix mpv session workspace conversion, cache-root stale sweep, and architecture-note updates.
- Exact next step: implement and test a pinned-root `datadir.CreateCacheDir` API; then wire both media workspace owners through it. Code batch count 2/4 (`78483b4` + this test-only commit). Last CI: run 372 / `48308381057` (9 PASS, 2 CANCELLED, 1 SKIPPED; no failed job).

### 2026-12-09 14:02 UTC state

- Head before this push: `89375c262040f3ee3dcd391389e5c8f4bbcedc9b`; branch fetched/rebased; DIRECTIVE remains GO; REVIEW.md has no newer entry than 12:58 UTC.
- Item W-B1 step 2: implemented a pinned-root `datadir.CreateCacheDir` design with random direct-child names, 0700 mode, post-create path/volume/selection validation, and identity-based `RemoveCacheDirIfSame`; added datadir unit coverage for override placement, unavailable volume, and replaced-directory preservation.
- This is code commit 3/4 in the current CI batch. The new datadir and media tests have not been executed locally; this commit carries `[skip ci]` under the owner’s 4-code-commit budget.
- Left: wire the thumbnail frame workspace and Unix mpv IPC workspace to the new API; replace OS-temp stale sweeping with selected-cache sweeping; update both media-streaming and cache-storage docs; add MPV workspace regression coverage.
- Exact next step: implement the W-B1 media integration as the fourth code commit (CI-triggering HEAD), run no local commands that are unavailable, and inspect the resulting workflow jobs. Last CI: run 372 / `48308381057` (9 PASS, 2 CANCELLED, 1 SKIPPED; no failed job).

### 2026-12-09 14:19 UTC state

- Head before this push: `9dc9aa52cb0980205cdf676e5f8386dc1190be39`; fetched/rebased with clean worktree. DIRECTIVE remains GO. REVIEW.md latest note is 14:10 UTC.
- Item W-B1 implementation: frame workspaces now use `datadir.CreateCacheDir`, validate the selected cache root on reuse, and are removed only by directory identity. Startup stale cleanup enumerates the selected cache root and only removes stale directories matching the active data-profile prefix. Unix mpv IPC workspaces use the same cache-root API and identity-safe cleanup. Added regression coverage for the mpv workspace path/fail-closed behavior and changed stale-sweep coverage to profile-specific cache directories. Updated cache-storage and media-streaming architecture notes.
- Reviewer N-W-B1-1 (14:10 UTC) accepted the new cache-directory API and required one extra blank line removed before `removeCacheDirOnRoot`; that gofmt correction is folded into this fourth code commit.
- W-B1 is implemented with focused regression tests; CI has not yet verified this head, so SPEC-MATRIX records it as partial pending run. W-09 full write-inventory harness remains open.
- This is code commit 4/4 for the batch starting at `78483b4`; the commit message intentionally has no `[skip ci]` so the owner-budgeted workflow is triggered. No Go test, vet, or gofmt command was run locally; CI is the verification source.
- Exact next step: inspect the workflow run attached to the resulting head and its Tests/frontend + Static jobs; while CI runs continue the next directive queue item W-B2, with any failure fixed before proceeding. Next code-batch count resets to 0/4. Last completed CI: run 372 / `48308381057` (9 PASS, 2 CANCELLED, 1 SKIPPED; no failed job); new run pending.

### 2026-12-09 14:28 UTC state

- Head before this push: `af044595eee2169e24202d715a80270cb3890273`; worktree clean and branch fetched/rebased. DIRECTIVE remains GO. REVIEW.md latest instruction remains N-W-B1-1 (14:10 UTC); no new DEFECTs.
- W-B1 CI run 375 `48322935188` on this exact head: Static/vulnerability PASS, Generated bindings PASS, Android build PASS, Windows native cache/media tests PASS, Linux native cache/media tests PASS. Tests/frontend Go tests, targeted race, browser contracts, macOS/iOS/WebKit and remaining desktop packaging steps were still running at this state. Static PASS also verifies the required gofmt check.
- W-B2 test-first step: added `TestRunImportArchiveWorkspaceUsesSelectedCacheRoot` to assert archive workspace telemetry is classified under the selected cache root and that successful imports leave no `tdrive-import-*` workspace behind; added `TestRunImportArchiveFailsClosedWhenSelectedCacheVolumeIsUnavailable` to reject archive imports before any upload when the selected marker changes. Both tests are expected to fail against the current `os.MkdirTemp("", "tdrive-import-*")` implementation: the trace will report OS temp, and the broken-volume case will still extract and upload.
- These tests were authored, not executed locally: the Git session rejects non-Git commands, including Go tests. This is code commit 1/4 in the next budget batch and carries `[skip ci]`.
- Left: refactor RunImport to create a per-archive workspace using `datadir.CreateCacheDir`, remove the extracted workspace only with `datadir.RemoveCacheDirIfSame`, and extract directly into that private workspace without the nested OS-temp directory. Update cache-storage/transfers docs and record the W-B2 test/bug-hunt results after CI.
- Exact next step: implement W-B2 production integration as code commit 2/4, preserving raw-archive fallback on extraction failures and making cache-volume unavailability fatal before sending. Last CI: run 375 / `48322935188` (Static, Generated bindings, Android, Windows native tests, Linux native cache/media tests PASS; other jobs in progress).

### 2026-12-09 14:32 UTC state

- Head before this push: `8acbbf29aafe73ad41a2b97b2d5168f82c0c7155`; fetched/rebased clean. DIRECTIVE remains GO. REVIEW.md latest note is 14:10 UTC (N-W-B1-1 fixed); no new DEFECTs.
- W-B1 run 375 `48322935188` on code head `af044595eee2169e24202d715a80270cb3890273`: Browser frontend contracts PASS, Generated bindings PASS, targeted race detector PASS, Static/vulnerability PASS, Tests/frontend (Go tests and vet) PASS, Android build PASS, Windows Wails build PASS, Linux native cache/media tests PASS; Linux Wails packaging in progress and macOS/iOS/WebKit jobs queued or in progress. No job failure recorded at this check. The checked code SHA remains `af044595`; skip-CI W-B2 test commit `8acbbf2` is later and is not covered.
- W-B2 production step: replaced the outer OS-temp root and nested `arc-*` temp directory with one randomized 0700 cache-root workspace per archive. Workspaces are validated against their returned directory identity, retained through the delayed `tasks.flush()` upload batch, and removed on RunImport return through `RemoveCacheDirIfSame`. Extraction failure/raw-archive fallback, cancellation and import errors all reach the deferred identity cleanup. Cache-storage and transfer architecture notes now specify plaintext workspace location, lifetime and fail-closed behavior. SPEC-MATRIX W-B2 is P pending exact-head CI.
- This is code commit 2/4 in the current budget batch and carries `[skip ci]`. Tests are not run locally; the Git runner does not permit Go commands. W-B2 tests are expected to fail against the old OS-temp implementation by design; exact-head CI is still required.
- Left: run a focused bug hunt on workspace replacement, extraction failure/raw fallback, multiple archives in one import, cancellation and cleanup after selected-volume loss; fix findings with tests. Then prepare commits 3/4 and 4/4 CI trigger.
- Exact next step: inspect extraction error returns and RunImport's deferred upload/cleanup ordering; add targeted tests for multiple archives, cancellation and failed extraction while preserving queued upload source paths. Last CI: run 375 / `48322935188` (core tests/static/race/browser/bindings/native jobs listed above PASS; macOS/iOS/WebKit and packaging work still pending).

### 2026-12-09 14:38 UTC state

- Head before this push: `4554ea6ab6c2ee9734cc25c1d23fc05ef05d9105`; fetched/rebased, clean. DIRECTIVE remains GO. REVIEW.md still ends with N-W-B1-1 at 14:10 UTC; no new DEFECTs or newer reviewer instructions.
- W-B1 run 375 `48322935188` on code head `af044595eee2169e24202d715a80270cb3890273`: Browser frontend contracts PASS, Generated bindings PASS, targeted race detector PASS, Static/vulnerability PASS, Tests/frontend (Go tests + vet) PASS, Windows Wails + native cache/media PASS, Android build PASS, Linux Wails + native cache/media + AppImage PASS. Darwin Wails app build remains in progress; iOS and WebKit jobs remain queued. No job failure reported. Run 375 covers W-B1, not later W-B2 commits.
- W-B2 code commit 2/4 `4554ea6` routes archive extraction into a per-archive 0700 cache-root workspace, validates the directory identity, retains paths through delayed `tasks.flush()`, then removes every workspace on RunImport return using `RemoveCacheDirIfSame`. Raw-archive fallback and fatal cache-unavailable behavior are preserved. The current test patch adds `TestRunImportMultipleArchivesKeepWorkspacesThroughUploadFlush` and a shared no-leftover assertion, and strengthens the existing corrupt-after-preflight raw-archive fallback test to assert its private workspace is removed after the fallback upload. These tests were authored, not executed locally.
- This is code commit 3/4 in the current budget batch; it carries `[skip ci]`. The Git session rejects non-Git commands, so Go tests are not run locally.
- Left: focused bug hunt for cancellation during archive tree import, workspace identity replacement, multiple archive scheduling/flush, raw fallback cleanup, and failure after workspace creation. W-B2 remains partial until exact-head CI.
- Exact next step: inspect cancellation injection points in import traversal/upload tests, add a cancellation regression asserting queued workspace cleanup and no upload after canceled traversal; then make commit 4/4 CI-triggering (no `[skip ci]`) after rereading AGENTS Commands/Verification and checking any new REVIEW entry. Last CI: run 375 / `48322935188` as enumerated above (8 PASS; Darwin in progress; iOS + WebKit queued; no failures).

### 2026-12-09 14:40 UTC state

- Head before this push: `516d514fb616d0e4985179a6b123090a6abdc9a7`; fetched/rebased clean, branch synchronized. DIRECTIVE remains GO. REVIEW.md still ends with the 14:10 UTC N-W-B1-1 note; no newer reviewer note or DEFECT.
- W-B1 run 375 `48322935188` on code head `af044595eee2169e24202d715a80270cb3890273`: Browser frontend contracts PASS; Generated bindings PASS; targeted race PASS; Static/vulnerability PASS; Tests/frontend (Go tests + vet) PASS; Windows Wails/native tests PASS; Android PASS; Darwin Wails build PASS; Linux Wails/native tests/AppImage PASS. Separate WebKit media contracts and iOS simulator/device build remain QUEUED. Windows Store sideload package was SKIPPED. No failed jobs. This run covers W-B1 only, not the W-B2 changes after `af044595`.
- W-B2 current batch: commits 1/4 `8acbbf2` added selected-cache/fail-closed tests; 2/4 `4554ea6` moved archive extraction to one 0700 cache-root workspace per archive and defers identity-safe cleanup until after queued upload flush; 3/4 `516d514` added two-archive-through-flush verification and asserted cleanup after corrupt-archive raw fallback. This 4/4 CI-triggering commit adds `TestRunImportArchiveCancellationRemovesWorkspace`: it cancels in the top-level folder callback after the workspace is created but before descendant traversal, then requires context.Canceled, no sent files, one workspace trace under the selected cache root, and no leftover workspace.
- This is code commit 4/4 and the commit message must not include `[skip ci]`. Local Go tests/gofmt are unavailable through the Git-only runner; run 376 is the CI verification source. No generated bindings changed.
- W-B2 production behavior preserves raw-archive fallback on nonfatal extraction errors, fails closed if cache volume validation fails before extraction, retains multiple archive workspaces through `tasks.flush()`, and identity-cleans them on all RunImport returns including cancellation. Docs and SPEC-MATRIX updated in commit 2/4; W-B2 remains P until exact-head CI.
- Exact next step: inspect the workflow for run 376 on the resulting code head; verify Tests/frontend, Static/vulnerability, targeted race and native cache/media jobs, then continue to W-B3 (mountdav resume scratch) while any remaining platform jobs run. Last CI: run 375 / `48322935188` as enumerated above (9 PASS, 1 SKIPPED, 2 QUEUED; no failures).

### 2026-12-09 14:48 UTC state

- Head before this push: `bb3304f9e487fba21ee9213683a409d34b39a940`; worktree clean, branch already fetched/rebased. DIRECTIVE remains GO. REVIEW.md has no entry newer than N-W-B1-1 (14:10 UTC); no new DEFECTs. Re-read the W-B3 task row and TESTING.md conventions.
- W-B2 workflow run 380 `48326956520` on exact code head `bb3304f`: Generated bindings PASS and Android build PASS. Windows Wails/native cache/media tests (including mount tests) PASS; Tests/frontend Go tests, Static/vulnerability, Browser contracts, WebKit media contracts, Linux mount tests/build and Targeted race detector still running. No job failure reported so far. This run covers W-B2.
- W-B3 test-first: added selected-cache resume workspace tests for direct-child placement/private mode/cleanup; fail-closed creation on invalid cache volume with OS-temp sentinel; root-handle pinning when the workspace pathname is renamed/replaced; and cleanup refusing to remove a workspace after volume identity changes. A test-only baseline adapter currently calls the old OS-temp constructor, making these tests detect the pre-fix bypass. Tests were authored, not run locally.
- This is code commit 1/4 in the W-B3 budget batch and carries `[skip ci]`. Git-only runner does not support Go commands; CI after commit 4/4 will verify.
- Left: implement `newResumeStoreInCache` with `datadir.CreateCacheDir` + reopened/validated `datadir.OpenCacheDir` parent handle passed to `mountscratch.NewStore(ParentRoot, RootRelative)`; pin all resume scratch create/open/delete operations through that store; update close semantics to close pinned handle then identity-remove only the owned cache directory; wire writable server startup and assembled-file cleanup to this constructor/store; update tests and docs.
- Exact next step: implement the pinned-cache constructor and owned-root-aware `resumeStore.Close`, replacing the test baseline adapter and old `newResumeStoreInTemp` call; then route intermediate and final resume-file removals through `mountscratch.Store.Remove`. Last CI: run 380 / `48326956520` (Generated bindings, Android, Windows native jobs PASS; core/static/browser/WebKit/Linux/race still running, no failures reported).









### 2026-12-09 15:25 UTC state

- Head before this push: bd67560c8968d3db41d93dae21e6163e779f5299; fetched and rebased onto origin branch, clean. Recovered newest state at 14:48 UTC plus subsequent commit bd67560; DIRECTIVE remains GO; REVIEW.md has no newer entry than N-W-B1-1 (14:10 UTC), no DEFECT.
- W-B1 remains CI-verified on af044595. W-B2 run 380 (48326956520) finished: Tests/frontend, Static/vulnerability, Generated bindings, Browser contracts, WebKit contracts, Windows/Darwin/Android, and targeted race PASS; Linux Wails failed only during AppImage smoke Docker image setup because Ubuntu security mirror returned 404 for three dbus packages; iOS cancelled; Windows Store sideload skipped. No Go/package test failure.
- Recovered W-B3 commit 1/4 bd67560: adds selected-cache/pinned-root contract tests plus a test-only adapter that still calls the OS-temp constructor. Production resume.go, writable server startup and final assembled-file cleanup are unchanged; W-B3 implementation is NOT done and tests are expected to fail on the old constructor.
- AGENTS.md, CONTRIBUTING.md, START-HERE.md, DIRECTIVE.md, REVIEW.md, README.md, TESTING.md, transfers-and-mounts.md and cache-storage.md checked; no nested backend/mountdav/AGENTS.md exists. Local runner allows Git only, not Go/gofmt.
- Exact next step: inspect mountscratch Store ParentRoot/RootRelative/Close/Remove contracts, implement newResumeStoreInCache, pin all intermediate/final file removals to that store, then switch writable server startup. Last CI: run 380 (48326956520) as summarized above; Linux AppImage failure is an external apt-mirror 404.



### 2026-12-09 15:45 UTC state

- Head before this push: `12e1a36f3c9eeb446b77d5c2e7493870dc945212`; current branch checked at this head. DIRECTIVE GO; no newer REVIEW entry than N-W-B1-1 (14:10 UTC), no DEFECTs. AGENTS Commands/Verification and TESTING.md rechecked before this code push.
- W-B3 code commit 2/4: writable mountdav creates a randomized 0700 child under selected cache; verifies parent/child identity and selected-volume marker; gives mountscratch an opened parent handle plus root-relative name so chunk create/open/remove stay pinned. Server startup fails closed; Close releases pinned handle then identity-removes only its workspace. Legacy OS-temp constructor and global path-based cleanup removed.
- Left: final/intermediate file-delete replacement-path tests, server-startup fail-closed integration test, docs/matrix update, bug hunt and CI trigger. Local Go/gofmt unavailable in this Git-only workflow.
- Exact next step: add final/intermediate cleanup regressions proving deletion stays on the pinned original root while preserving replacements, plus a server-startup test for unavailable selected cache. Last CI: run 380 (48326956520), Tests/frontend/Static/Bindings/Browser/WebKit/Windows/Darwin/Android/race PASS; Linux AppImage failed on external Ubuntu mirror 404; iOS cancelled; Windows Store skipped.

### 2026-12-09 15:51 UTC state

- Head before this push: `4e0afb6dbc78a3735ea30d3d99e4cc1aaa0c3fba`; branch fetched/current. DIRECTIVE GO; REVIEW.md newest entry remains N-W-B1-1 (14:10 UTC), no DEFECTs. AGENTS W-B3 row, Commands/Verification and TESTING.md conventions re-read.
- W-B3 commit 3/4 adds intermediate and final assembled-file deletion regressions. Each renames the original workspace, creates a same-name replacement directory/file at the old path, then requires removal through the pinned mountscratch root while preserving replacement contents through store Close. Tests authored, not run locally (Git-only runner has no Go commands).
- Architecture docs now state writable mountdav resume chunks live in a private 0700 selected-cache workspace, scratch deletion stays relative to the pinned mountscratch root, server stop identity-removes only the original workspace, and startup fails closed if selected cache is unavailable. SPEC-MATRIX W-B3 records implementation and file-cleanup evidence; server-startup fail-closed integration test remains outstanding.
- This is code commit 3/4 and carries `[skip ci]`; no workflow triggered. Exact next step: add `Server.Start` regression for an invalid custom-cache marker and no OS-temp fallback, update W-B3 evidence/state, then commit 4/4 without `[skip ci]` to trigger CI run 381. Last CI: run 380 (48326956520) for W-B2; Go/frontend, Static, bindings, browser/WebKit, Windows/Darwin/Android and targeted race PASS; Linux AppImage failed on external Ubuntu mirror 404; iOS cancelled; Windows Store skipped.


### 2026-12-09 15:52 UTC state

- Head before this push: `8e60a8ffa7d3278a977a6c0ef6c967846d686fab`; current branch fetched/rebased; DIRECTIVE remains GO. REVIEW.md newest entry remains N-W-B1-1 (14:10 UTC); no new DEFECT.
- W-B3 commits 1-3: `bd67560` test-first selected-cache contracts; `4e0afb6` production cache-backed pinned mountscratch integration and server/final-file cleanup wiring; `8e60a8f` pinned-root intermediate/final deletion tests plus architecture docs and SPEC-MATRIX update. The 2 replacement-path tests assert that deleting through the pinned root removes only the original detached workspace file while preserving a replacement at the former pathname.
- W-B3 commit 4/4 adds `TestWritableServerStartFailsClosedWhenSelectedCacheVolumeIsUnavailable`: corrupts the selected-volume marker, attempts Writable Server.Start with a recording writer, requires an error/zero status/no retained listener or resume store, and verifies no OS-temp fallback despite isolated TMPDIR/TEMP/TMP.
- This code commit is the 4th in the W-B3 budget batch and intentionally has NO `[skip ci]`, triggering exact-head run 381. Local Go tests/gofmt unavailable in the Git-only workflow; static, Go, race and platform CI are the verifier. No generated bindings changed.
- Exact next step: inspect run 381 on this exact head; verify Tests/frontend, Static/vulnerability (including gofmt), targeted race, and Windows/Linux mountdav native tests. Fix any failures before leaving W-B3 or moving to W-B4. Last CI: run 380 `48326956520` (W-B2 head) - Tests/frontend, Static, bindings, browser/WebKit, Windows/Darwin/Android and targeted race PASS; Linux AppImage smoke failed on external Ubuntu security mirror 404 for dbus packages; iOS cancelled; Windows Store skipped.


### 2026-12-09 15:59 UTC state

- Head before this push: `3c4e710239779d4cc3a289539e408865cead9377`; reviewer files re-read; DIRECTIVE remains GO, no new DEFECT. AGENTS Commands/Verification and TESTING.md re-read.
- W-B3 batch 2/4 (first code commit): run 385 `48341846881` on `3c4e710` exposed one Windows-only test failure: `TestResumeStoreInCacheUsesSelectedCacheRootAndCleansOnClose` observed mode 0777 rather than POSIX 0700. Static/vulnerability, Generated bindings and Android jobs passed; Windows job failed. Existing `backend/mountscratch/store_test.go` already guards this POSIX-mode assertion on Windows because that platform does not report Unix permission bits.
- Fix: make the mountdav 0700 assertion conditional on non-Windows, matching mountscratch. Production creation still requests 0700 and uses root-relative directory chmod; no production behavior changed. The two pinned-root deletion regressions remain in place.
- Exact next step: inspect remaining run 385 jobs; continue W-harness review (existing `backend/datadir/writepaths_test.go`, introduced before this session) and fix any red Windows test in the next batch. CI run 385 remains open; latest: Static PASS, Generated bindings PASS, Android PASS, Windows FAIL, Tests/race/browser/Linux/iOS/WebKit/darwin still in progress/queued.


### 2026-12-09 16:04 UTC state

- Head before this push: `673607e62972f373348dd45229df829ee7a847e4`; re-read DIRECTIVE/REVIEW, State GO and no newer reviewer DEFECT. AGENTS upload/data-safety, Commands/Verification, TESTING.md, service.go contract, limits.go and transfers-and-mounts.md re-read.
- W-00 harness: mark T based on run 385 `48341846881` Tests/frontend PASS (`backend/datadir` ok), with existing `runWritePathScenario`, environment-isolated roots, before/after snapshots, category attribution, peak sampler, unknown-category collection, and default/custom/override-restoration self-tests.
- W-B4 commit 2/4: added default desktop source-local encrypted-part staging test and custom-cache-precedence test. Docs now specify trigger (encrypted multipart + named source + no custom override + desktop), one-part-at-a-time lifetime and cleanup, max single staged file `MaxPartBytes` (1,900 MiB default), and fallback to selected cache for custom/mobile/unnamed/unwritable source cases.
- W-B3 exact run 385 `48341846881`: Tests/frontend PASS (includes backend/mountdav and datadir), Static PASS, Linux PASS, Android PASS, Generated bindings PASS, Browser contracts PASS; Windows FAIL only on POSIX directory-mode assertion in old test; fixed test guard pushed as `673607e`. Race still in progress; Darwin/iOS/WebKit queued at last poll. This run is on `3c4e710`, not validation for `673607e`.
- Exact next step: bug-hunt source-local fallback and max-size boundary; then continue W-01 small upload scenario. CI batch 2/4; no workflow triggered by this commit.


### 2026-12-09 16:05 UTC state

- Head before this push: `6b60eafd3018e515b807471fb9948419b043a2d2`; re-read DIRECTIVE/REVIEW; State GO, no new DEFECT. AGENTS uploads/data safety, TESTING.md, service.go contract, limits.go and transfer architecture rechecked before this test change.
- W-B4 bug hunt: default named-source desktop path writes next to source; selected custom cache overrides source-local staging; if source parent is missing, `os.CreateTemp` fails and the part falls back to default TDrive cache without creating the missing source directory. Added `TestStageUploadPartFallsBackToCacheWhenSourceDirectoryIsUnavailable` with a named `io.ReadSeeker` fixture. This rejects accidental OS-temp fallback and directory creation.
- Existing W-B4 tests check per-part bytes and deletion after cleanup. `uploadMultipart` only creates this temp in the encrypted branch, calls `cleanupPart` after each send and on pre-send failures, and `partLen` is bounded by the active part plan (`MaxPartBytes` default 1,900 MiB). Read-only source directory is not reliably testable because privileged CI users may still write there.
- W-B4 code commit 3/4; no CI triggered. W-00 is T by run 385 Tests/frontend (`backend/datadir` PASS). W-B3 run 385 (`48341846881` on `3c4e710`): Tests/Static/Linux/Android/Browser/Bindings PASS, Windows FAIL due POSIX-mode test, fix `673607e` pending batch CI; race and queued Darwin/iOS/WebKit not confirmed yet.
- Exact next step: inspect reusable file-service upload fixture and implement W-01 small-upload write-path scenario; include formatter NIT in `backend/datadir/datadir.go` on commit 4/4 as reviewer requested.


### 2026-12-09 16:10 UTC state

- Head before this push: `b5ea06bd58dcd4955733fda3c7bb3404ae3e19f1`; DIRECTIVE/REVIEW re-read (GO, no newer DEFECT); AGENTS Commands and Verification + TESTING.md re-read. Current `RemoveCacheDirIfSame` / `removeCacheDirOnRoot` boundary already has one blank line; N-W-B1-1 formatting nit is absent on this checked head, and run 385 Static passed.
- W-01 batch commit 4/4 adds `TestWritePathHarnessMeasuresSmallUploadDefaultAndCustom`: a real `filesvc.Service.Upload` over `tgclient.Fake` and in-memory SQLite, with a source created outside tracked roots; runs under default and custom cache; validates metadata size and asserts no new/removed/unknown files or cache/staging events. This closes the small plaintext single-document no-spill scenario only, not W-02..W-24.
- Batch code commits: `673607e` Windows POSIX-mode assertion guard; `6b60eaf` W-B4 source-local trigger/size/default/custom tests + docs; `b5ea06b` missing-source-directory cache fallback regression; this W-01 test is the 4th commit and intentionally has no `[skip ci]`.
- Last CI run 385 `48341846881` on `3c4e710`: Tests/frontend PASS, Static PASS, Browser PASS, Android PASS, Generated bindings PASS, Linux PASS, targeted race PASS; Windows FAIL only on `TestResumeStoreInCacheUsesSelectedCacheRootAndCleansOnClose` POSIX 0700 assertion (guard is in `673607e`); Darwin/iOS/WebKit remained queued at last poll. New batch CI must validate the guard and W-01/W-B4 changes.
- Exact next step: inspect the new exact-head CI run, prioritize any red Windows failure, then continue W-02 multi-part upload and W-03 encrypted/plain staging scenarios. No generated bindings changed; no workflow run was manually triggered.


### 2026-12-09 16:13 UTC state

- Head before this push: `c979884174b3a68d5e9e4b645b430102ce0b112d`; REVIEW/DIRECTIVE re-read: GO, no new DEFECT; START-HERE CI budget and handover rules followed.
- W-02 batch commit 1/4 adds a real plaintext multipart `Service.Upload` scenario under default and custom cache roots; a small part-size override drives four resumable parts, `projection.MultipartParts` verifies the 4/4/4/4 byte segments, and the write-path harness asserts no cache/temp file deltas or telemetry events. The source is created before the snapshots.
- Run 388 `48345813216` is active on W-01 head `c979884`; Tests/frontend and Static were in progress at last poll, as were browser, bindings, Linux/Windows/Android and race; Darwin/iOS/WebKit queued. No run result claimed yet.
- Exact next step: inspect W-01 on run 388's Tests/Static jobs; then add W-03 encrypted-vs-plain location/size tests. No production code or generated bindings changed; commit carries `[skip ci]`.


### 2026-12-09 16:13 UTC state

- Head before this push: `44c0630cdcf1663309f6f73eb8eff3a396e288e0`; REVIEW/DIRECTIVE re-read: GO, no newer DEFECT.
- W-02 bug hunt found a fixture mismatch in commit `44c0630`: the payload string was 24 bytes while the asserted part vector described 13 bytes. Corrected source to an explicit 13-byte sequence and expected parts to 4/4/4/1; no production code changed.
- W-02 remains a real `Service.Upload` resumable multipart test under default + custom cache; it asserts four part receipts/sizes and no write-path deltas or telemetry events. This is batch code commit 2/4, `[skip ci]`.
- Exact next step: inspect run 388's Tests/Static results for W-01 and then add W-03 encrypted-vs-plain staging-location/size scenarios. Last CI run 388 `48345813216` on `c979884` was in progress at last poll; no result claimed yet.


### 2026-12-09 16:15 UTC state

- Head before this push: `b09bce1fc58557e42bceab4523220259a52285cb`; DIRECTIVE/REVIEW re-read: GO, no new DEFECT; run 388 `48345813216` remains active on W-01 head.
- W-03 batch commit 3/4 adds default/custom and plain/encrypted upload cases using the real file service. For encrypted single-part uploads the harness captures `upload-ciphertext` component, selected cache path, and peak byte count; assertions use the TDE1 50-byte header + one 16-byte tag for a sub-64-KiB source and match `Metadata.Size`. Plain uploads must emit no staging event; both paths must leave no files behind.
- `writePathEvent` now preserves the logged `cache_dir` (including quoted paths with spaces) so the location is asserted, not inferred from the component label. This is test-only; no production code or bindings changed. Commit carries `[skip ci]`.
- Exact next step: inspect run 388 Tests/Static for W-01/W-02, then add W-04 Low-memory upload no-spill scenario as code commit 4/4 without `[skip ci]` to trigger batch CI.


### 2026-12-09 16:18 UTC state

- Head before this push: `c389c08a7da9e1477d3bd92087e35e748fe8768c`; DIRECTIVE/REVIEW re-read: GO, no new DEFECT.
- W-04 batch commit 4/4 adds `TestWritePathHarnessLowMemoryUploadDoesNotSpill`: uses the actual desktop Low preset calculated from fixed 8 GiB RAM (256 MiB effective, 70% transient budget), restores both global limits after each scenario, and uploads a 1 MiB multipart source with default/custom cache. It verifies part boundaries and no temp/cache write events or residual/unknown files.
- Batch commit sequence: `44c0630` W-02 multipart scenario; `b09bce1` correct 13-byte fixture/part boundary; `c389c08` W-03 encrypted/plain cache-location+TDE1 byte tests; this is the 4th code commit and has no `[skip ci]`, triggering exact-head CI. No production code or generated bindings changed.
- Run 388 `48345813216` on W-01 head `c979884`: Static PASS; Generated bindings and Android PASS; Tests/frontend, Browser, Linux, Windows and race in progress; Darwin/iOS/WebKit queued at last poll. New run must validate W-01 through W-04 plus the W-B3 Windows guard.


### 2026-12-09 16:20 UTC state

- Head before this push: `c44a359e28a26d2d9b544238877f9d7e6d8b4f99`; REVIEW/DIRECTIVE re-read: GO, no new DEFECT; AGENTS Commands/Verification and TESTING.md conventions checked.
- W-04 review caught `runtime/debug` placed after `strings`, outside gofmt import order. Moved it before `sort`; test behavior unchanged. This starts the next four-code-commit batch (commit 1/4, `[skip ci]`).
- Run 388 `48345813216` on `c979884`: Tests/frontend, Static, Browser, Generated bindings, Android, Windows PASS; Linux, targeted race, Darwin, WebKit, iOS and Windows Store cancelled when the next head triggered. Run 389 `48347480564` is active on `c44a359e`; its exact-head outcome is not yet known.
- Exact next step: continue W-05 cancellation cleanup scenarios, then fill the next three `[skip ci]` commits before the next CI trigger. W-01..W-04 remain P until run 389/new exact-head tests validate them.


### 2026-12-09 16:24 UTC state

- Head before this push: `77fe7faa73f8e134ff8e714c26dd23003b1c7220`; re-read DIRECTIVE/REVIEW, State GO and no new DEFECT; AGENTS Commands/Verification + TESTING.md reviewed.
- W-05 batch commit 2/4 adds encrypted-upload cancellation cases at 0/50/99% under default and custom cache. The test-only idempotent fake sender cancels during ciphertext send without accepting a message; assertions verify the cache path, TDE1 bytes, no accepted Telegram messages, and no residual scratch files.
- Run 389 `48347480564` is active on `c44a359e`; Static PASS, Generated bindings PASS; Tests/frontend, race, Browser, Android, Linux and Windows still running at last poll; Darwin/iOS/WebKit queued. This test is unexecuted pending next CI batch.
- Exact next step: inspect source cleanup and cancellation semantics once more; add W-06 Telegram failure cleanup then W-07 destination-local download disposition/test within this batch. No production code changed.


### 2026-12-09 16:25 UTC state

- Head before this push: `39f640e61ac5889bc33dc75aefab6c9086c65ba3`; re-read DIRECTIVE/REVIEW: GO, no new DEFECT; AGENTS upload/data-safety and TESTING.md conventions checked.
- W-06 batch commit 3/4 adds encrypted-upload failure coverage under default and custom cache roots. `tgclient.Fake.FailNextSend` injects a definitive Telegram error before acceptance; the test checks error identity, zero sent files, exact selected-cache ciphertext event/size, and no residual scratch file.
- W-05 0/50/99 cancellation tests and W-06 Telegram-failure tests are test-only. Run 389 `48347480564` on `c44a359e`: Static PASS, Tests/frontend PASS, Generated bindings PASS, Android PASS; race/browser/Linux/Windows in progress; Darwin/iOS/WebKit queued at last poll. Batch CI will validate this batch's W-05/W-06 additions plus the earlier import-order fix.
- Exact next step: bug-hunt W-05/W-06 cleanup assertions, then continue with W-07 download temp disposition and cancellation test or W-08 preview/cache scenario before the fourth commit trigger.


### 2026-12-09 16:28 UTC state

- Head before this push: 47d3b04b205d75f7a5c836b544bc5961ad265500; latest DIRECTIVE/REVIEW re-read, State GO and no new DEFECT; AGENTS Verification + TESTING.md checked.
- W-07 adds TestWritePathHarnessCanceledDownloadRemovesDestinationLocalTemp: real upload+download service, cancels plain single-file download at 0/50/99% under default/custom cache, and asserts the destination is unpublished, destination-local .tdrive-download-* sibling is removed, and the logged final-temp byte count/location is destination-local.
- W-B5 recorded D in SPEC-MATRIX and documented the same-directory atomic-rename rationale plus cleanup of failed/canceled output, ciphertext and part siblings. W-07 remains P pending encrypted/folder scenarios and exact-head CI.
- This is code commit 4/4 of the current batch and intentionally has no [skip ci]; it triggers exact-head CI for W-05/W-06/W-07 and the prior import-order fix. Run 389 48347480564 at last poll: Tests/frontend, Static, Generated bindings, Android PASS; race/browser/Linux/Windows in progress; Darwin/iOS/WebKit queued.


### 2026-12-09 16:46 UTC state

- Head before this push: `a10c30c30f59bd551307261433308ffe3175aee3`; latest DIRECTIVE/REVIEW re-read: GO, no new DEFECT; START-HERE CI budget/handover and AGENTS Verification + TESTING.md checked.
- Run 391 `48349600678` on `a10c30c`: Static, Tests/frontend, race, Linux and Windows failed on the same compile error, missing `io` import for W-05/W-07 wrappers; Browser, Generated bindings and Android passed; Darwin/WebKit/iOS queued.
- Fix: add standard-library `io` import only; W-05/W-07 test bodies unchanged. Run 389 `48347480564` on `c44a359` validated W-01..W-04: Tests/frontend, Static, targeted race, Windows, Android, Generated bindings PASS; Browser/WebKit/Darwin/Linux/iOS were cancelled when the next head triggered.
- Exact next step: inspect run 391 after import fix in the next four-commit batch; perform W-05/W-06/W-07 bug hunt and add W-08 preview/range-cache coverage. This is batch code commit 1/4, `[skip ci]`.


### 2026-12-09 16:50 UTC state

- Head before this push: `e142e5f87696c5664637fd34c05337dc901b4ba6`; DIRECTIVE/REVIEW re-read: GO, no new DEFECT; AGENTS Verification + TESTING.md checked.
- W-05/W-06 bug hunt: encrypted single-file upload completes cache ciphertext staging before the send; cancellation at 0/50/99 and definitive Telegram send failure both return before a positive receipt, with `discardStagedTemp` deferred around the send. The wrappers use 32 KiB reads for upload and the download wrapper writes exactly `floor(total*percent/100)` bytes into the destination-local temp before cancellation; the download path logs that open temp before its deferred removal. W-B5 same-directory atomic rename rationale documented. No additional code defect found in these tests.
- W-08 batch commit 2/4 adds image `PreviewFile` and video `media.Service.Open` range-cache scenarios under default/custom cache roots. It verifies exact PNG payload/MIME, reads a full 1 MiB video range twice, asserts the second read makes no new Telegram range call, and asserts zero disk deltas/unknown paths/write events. Video thumbnail generation is explicitly disabled to isolate the range-cache contract.
- Run 391 `48349600678` red on `a10c30c`: missing `io` import caused Static/Tests/race/Linux/Windows compile failures; Browser/Bindings/Android passed. Import fix is pushed as `e142e5f`. Exact-head retest remains pending the next four-commit trigger.


### 2026-12-09 16:57 UTC state

- Head before this push: `a3ab948984604029d7272099e1eee0953b3c65a4`; DIRECTIVE/REVIEW re-read: GO, no new DEFECT; START-HERE four-code-commit budget and AGENTS Verification/TESTING.md checked.
- W-09 batch commit 3/4 adds image + video thumbnail write-path coverage under both default/custom cache roots. It drives `filesvc.Service.Thumbnail` from Telegram's native image thumb and `media.Service` video-frame generation; verifies one cache fill and cache-hit reuse for each, exact persisted image/frame file byte counts under `<selected-cache>/thumbnails`, peak bytes, and exact `thumbnail` / `video-thumbnail-frame` telemetry. Video's temporary frame workspace is created under the selected cache and closed/removed before the post-snapshot.
- Harness bug fix: classify `thumbnail` cache telemetry and the `thumbnails` directory root itself (along with descendants) instead of falsely marking them unknown. No production behavior changed.
- Latest CI: run 391 `48349600678` on `a10c30c` failed Static/Tests/race/Linux/Windows for missing `io` import; fix `e142e5f` and W-08 are not yet validated by CI. Browser/Bindings/Android passed on old run. Current batch: e142e5f commit 1/4; a3ab948 commit 2/4; this W-09 commit 3/4.
- Exact next step: perform W-09 bug hunt for thumbnail-cache overflow/corrupt-hit and frame-workspace teardown; then implement W-10 rendition preparation (or another independent Phase W item) as commit 4/4, no `[skip ci]`, with the next state entry.


### 2026-12-09 17:02 UTC state

- Head before this push: `1100dd0c2b179837563798622f80bec92a3ff207`; DIRECTIVE/REVIEW re-read: GO, no new DEFECT; START-HERE CI and append-only handover rules plus AGENTS Verification/TESTING.md checked.
- W-09 bug hunt: `thumbnail.Cache.GetLimited` rejects oversized entries, verifies regular-file identity and exact complete read length; existing `backend/thumbnail/cache_test.go` covers oversized `Put`/`GetLimited` and short/corrupt reads. `videoThumbnailer.ensureDir` creates a pinned selected-cache workspace; `Close` removes it by identity. Review found an additional emitted `video-thumbnail-workspace` creation event, now explicitly asserted alongside frame and persistent cache writes.
- W-10 batch commit 4/4 adds real `PrepareRemoteRenditions` scenarios for default/custom cache x plain/encrypted source. It checks exact source bytes fetched once (ciphertext only on disk for encrypted input), thumbnail+preview sidecars published and pending outbox drained, second preparation no-op, source temp exact byte telemetry, upload ciphertext telemetry when encrypted, and zero residual files.
- Batch sequence: `e142e5f` missing-io import fix (1/4); `a3ab948` W-08 preview/range cache (2/4); `1100dd0` W-09 image/video thumbnail cache (3/4); this W-10 commit is 4/4 and intentionally has no `[skip ci]` to trigger exact-head CI.
- Latest CI run 391 `48349600678` on `a10c30c` failed compile for missing `io`; the import fix and W-08/W-09/W-10 are not yet validated. Browser, bindings and Android passed on that older head; no new run after `e142e5f` yet. Exact next step: inspect this commit's new CI run and fix any red tests first.


### 2026-12-09 17:06 UTC state

- Head before this push: `5de8b69bb07bd7055fbaefde818a959d78f883ab`; re-read DIRECTIVE/REVIEW: GO, no new DEFECT; AGENTS Verification + TESTING.md and START-HERE CI budget checked.
- Run 394 `48356654073` exact head `5de8b69`: Linux and Windows failed for one shared compile/vet issue at `writepaths_test.go:1968` (`Fatalf` had five arguments for four format directives). Removed the extra literal `1`; format still reads expected rendition event count 1 and dynamic upload-cipher count. No behavior change.
- Run 394 other jobs at this poll: Generated bindings PASS; Tests/frontend, Static, race, Browser, Android still in progress; Darwin/iOS/WebKit queued. No other red job confirmed. This fix is new batch commit 1/4 and carries `[skip ci]`.
- Exact next step: inspect remaining run 394 job results; continue W-11 real 64 MiB WebDAV PUT + mount-staging test as batch commit 2/4 after rechecking compile fix. Open questions: none.


### 2026-12-09 17:11 UTC state

- Head before this push: `0e2cc24ac1b84bd4baef4b3992a6d9edabb44c2e`; DIRECTIVE/REVIEW re-read: GO, no new DEFECT; START-HERE budget and AGENTS/TESTING.md verification rules checked.
- Run 394 `48356654073` exact head `5de8b69`: Linux + Windows failed from one `Fatalf` format/argument mismatch; Tests/frontend also failed from the same vet issue; Static + Generated bindings + Android PASS; Browser/race still running; Darwin/iOS/WebKit queued. Fixed in `0e2cc24a` as batch commit 1/4.
- W-11 batch commit 2/4 adds a real 64 MiB chunked WebDAV PUT through `mountdav.Server` + `mountadapter.Session` + production `mountwrite.DiskStagingStore`. At `UploadHidden`, it asserts both the `tdrive-mountdav-put-*` buffer and staged object are simultaneously present under selected cache paths and exactly 64 MiB, samples peak category bytes, verifies remote payload hash/length and post-request cleanup, and runs for default + custom cache roots.
- Exact next step: source-review the W-11 fixture/API types, inspect run 394's remaining test/race/browser outcomes, then continue W-12 archive-import write identification as commit 3/4; current W-11 CI validation pending next batch trigger.


### 2026-12-09 17:14 UTC state

- Head before this push: `4fbb14db4c13aac602b41e18772e5ddf53c692c6`; re-read DIRECTIVE/REVIEW: GO, no newer DEFECT; START-HERE budget and AGENTS Verification/TESTING.md checked.
- Run 394 `48356654073` on `5de8b69`: Tests/frontend, Linux, Windows and targeted race FAILED from the same `Fatalf` vet issue; the 4-argument fix is `0e2cc24a`. Static, Browser, Generated bindings and Android PASS; WebKit, Darwin and iOS remained queued. No additional distinct failure was found in Tests/race logs.
- W-11 bug hunt: code review found its comment claimed deterministic peak sampling but the callback only recalculated the test payload hash. Added a remote-wrapper sample hook invoked after both staging files are verified live; the harness injects `h.samplePeakBytes` there. Also replaced redundant payload hashing with an assertion that the staged request digest equals the expected payload digest.
- This is batch commit 3/4 (`[skip ci]`); W-11 still awaits exact-head CI validation. Exact next step: add W-12 archive-import measurement as commit 4/4 (no `[skip ci]`) and run the combined batch.


### 2026-12-09 17:28 UTC state

- Parent/head before push: `825b19035e5c2cb9c142a4b0f024092407444996`; latest DIRECTIVE/REVIEW re-read immediately before push: GO, no newer DEFECT; START-HERE four-commit budget followed.
- W-12 batch commit 4/4 adds real ZIP `Service.RunImport` measurement under default and custom cache. It checks the workspace and each extracted file's `archive-import-*` write event, exact byte counts/cache_dir, simultaneous extracted-file peak (sampled deterministically during first folder creation after extraction), no unknown or residual files, and two uploaded entry sizes.
- The write-path classifier now recognizes files nested below `tdrive-import-*` directories, not only the top directory entry, so peak sampling attributes extracted file bytes to `archive-import workspace`. No production code/bindings changed.
- Prior CI run 394 `48356654073` on `5de8b69`: Tests/frontend, Linux, Windows and race failed at the same vet `Fatalf` format mismatch (`writepaths_test.go:1968`, fixed by `0e2cc24a`); Static, Browser, bindings and Android passed; Darwin/iOS/WebKit were queued. This fourth code commit has no `[skip ci]` and triggers exact-head validation of the fix plus W-11/W-12.


### 2026-12-09 17:33 UTC state

- Parent/head: `ebc0becb6be219351b0f961346aa47d12911d62c`; DIRECTIVE/REVIEW re-read: GO, no new DEFECT. Run 397 `48362189885` Linux and Windows failed in write-path tests; Generated bindings PASS; Browser/Android/Static/Race/Tests were still running at last poll.
- Batch fix 1/4: video range harness now asserts the documented first-read behavior (two network reads: 256 KiB opening prefix + 1 MiB aligned cache block = 1.25 MiB; repeat read remains cached). Archive upload verification now matches each sent Telegram file by basename and expected byte count instead of assuming filesystem walk order equals ZIP entry order.
- Both are test-only corrections; no production path or cache behavior changed. Commit ends `[skip ci]`; exact next step is inspect remaining run 397 checks and continue W-13 desktop photo-backup stage measurement.


### 2026-12-09 17:35 UTC state

- Parent/head before push: `0bf0153a4cf6491d233d0df47a36a34fd25683ae`; re-read DIRECTIVE/REVIEW: GO, no new DEFECT.
- W-13 batch commit 2/4 adds a desktop photo-backup staging scenario around the exact `stagePhotoBackupFile` path called by `uploadPhotoBackupWithRenditions`. It runs with default and custom cache bases, checks the per-resource location under `photo-backup-desktop/resource-*`, exact copied bytes, private 0600 file mode, `photo-backup-stage` log/cache_dir, no OS-temp write, no unselected default-cache stage root, cleanup and source preservation.
- Run 397 `48362189885` on `ebc0becb`: Linux failed `TestWritePathHarnessImagePreviewAndVideoRangeCacheDoNotWriteDisk` (expected one 1 MiB range, actual intended 256 KiB prefix + 1 MiB block) and W-12 upload order assertion (ZIP entry order vs tree-walk send order); Windows failed only the range expectation. Fixes pushed in `0bf0153a` (1/4); exact-head CI still pending. Generated bindings, Android and Static PASS; Browser, Tests, Race still running; Darwin/iOS/WebKit queued at last poll.


### 2026-12-09 17:39 UTC state

- Parent/head before push: `bcd652ce25b402873b881e1308a9b4c2dd07e6a7`; DIRECTIVE/REVIEW reread: GO, no new DEFECT.
- W-13 follow-up: POSIX 0600 assertion now skips only the Unix permission-bit comparison on Windows, while file size, contents, destination and cleanup remain asserted on every platform.
- W-14 batch commit 3/4 adds a daemon-package integration test that writes the persisted `cache-location.json` base/marker, calls the exact shared `datadir.LoadCustomCacheLocation()` loader used in `daemon.Run`, creates/writes/removes a real `tdrive-upload-*` cache temp, verifies exact bytes and selected path, and confirms the unselected OS-default cache remains absent.
- Run 397 `48362189885` exact head `ebc0becb`: Tests/frontend and race failed only the two known W-08/W-12 assertion mismatches; Linux same two; Windows range-only; Static, Generated bindings and Android PASS. Corrections are in `0bf0153a`; W-13 mode portability and W-14 now in this third commit `[skip ci]`. Exact next step: inspect latest review and run 397 browser/final statuses, then build W-15 default↔custom restart transition as batch commit 4/4.


### 2026-12-09 17:40 UTC state

- Parent/head before push: `3c2fb951d5037ac3d3de189c04059b3e0d2cffa0`; DIRECTIVE/REVIEW re-read: GO, no newer DEFECT; START-HERE's four-code-commit trigger rule followed.
- W-15 batch commit 4/4 adds a daemon restart simulation: write a pre-existing upload temp in the OS-default cache, persist a selected custom base + volume marker, clear the process-local override, reload via `LoadCustomCacheLocation`, then create a new upload temp. The test proves the new temp is in the custom root, is removed after use, and the old default-cache entry/content is unchanged.
- Batch commits: `0bf0153a` fixes W-08 prefix+block byte expectation and W-12 order-dependent sent-file assertion; `bcd652ce` adds W-13 selected-cache photo-backup stage measurements; `3c2fb951` makes W-13 permission assertion POSIX-only and adds W-14 daemon preference-load/write test; this W-15 commit is the fourth and must trigger CI (no `[skip ci]`).
- Run 397 `48362189885` on `ebc0becb`: Tests/frontend, race, Linux and Windows failed the two assertion mismatches fixed in `0bf0153a`; Static, Browser, Generated bindings, Android passed; Darwin/iOS/WebKit remained queued/cancelled. New exact-head run is required to validate W-08/W-12 and W-13..W-15.


### 2026-12-09 17:42 UTC state

- Parent/head before push: `ef1597adbc3012441647382da103a647179e6e61`; re-read DIRECTIVE/REVIEW: GO, no newer DEFECT.
- Batch commit 1/4 fixes two test-fixture issues found in post-push static review: W-15's `bytes.Equal` needs the `bytes` import; W-13's source image is now created beside (not inside) the isolated `TMPDIR`, so the assertion that photo-backup staging does not use OS temp is meaningful.
- No production behavior changed. Run 397 exact head `ebc0becb` had the known W-08/W-12 failures; its other completed jobs were Browser, Static, Generated bindings and Android PASS, with Tests/Race/Linux/Windows failing the two known assertions. New CI run for `ef1597ad` has not appeared yet in commit-workflow lookup.
- Exact next step: add W-16 custom-to-default reload scenario, then W-17 unavailable-volume fail-closed scenario, then use commit 4/4 to trigger CI for W-13..W-17.


### 2026-12-09 17:44 UTC state

- Parent/head before push: `1900a07eafee4c349faeb31cde9c5aac8117ee99`; re-read DIRECTIVE/REVIEW: GO, no newer DEFECT; run 398 `48364679105` is queued on `ef1597ad`.
- W-16 batch commit 2/4 adds custom-to-default daemon transition coverage. It persists/loads a custom volume preference, leaves a named temp under custom cache, removes the preference and process-local override to simulate Use default + restart, then verifies new upload temp lands in OS-default cache and old custom file/content remains untouched.
- The test asserts the new default temp is removed and custom cache entry set is unchanged. No production code changed; commit carries `[skip ci]`.
- Exact next step: add W-17 unavailable custom volume startup fail-closed + daemon warning assertion as commit 3/4; W-18 read-only custom-root scenario as commit 4/4 triggering CI for W-13..W-18.


### 2026-12-09 17:45 UTC state

- Parent/head before push: `b73e644c002e56767c01242698cc0a28c2b85d0f`; DIRECTIVE/REVIEW re-read: GO, no newer DEFECT.
- W-17 batch commit 3/4 extracts `loadDaemonCacheLocation(warnf)` from daemon startup so the exact loader + warning path is testable. `Run` still proceeds after an unavailable-volume warning, but the persisted custom preference remains an explicit override and `CacheDir` fails closed.
- Added `TestDaemonMissingCustomCacheVolumeFailsClosedAndWarnsWithoutWrites`: writes a valid selected base/marker preference, removes the selected volume, runs the daemon loader/warn helper, verifies user-facing warning text, subsequent cache failure, no default cache or OS-temp writes, no mountpoint recreation, and unchanged persistent-data entries.
- Run 398 `48364679105` is queued on W-15 head `ef1597ad`; it should validate W-13..W-15 after W-08/W-12 test fixes and the W-13/W-15 fixture corrections. Exact next step: add W-18 read-only custom-cache regression as batch commit 4/4 and trigger CI.


### 2026-12-09 17:47 UTC state

- Parent/head before push: `18044eaadb0fea8a8ada022cb282f5d2f6f6f065`; DIRECTIVE/REVIEW re-read: GO, no newer DEFECT.
- W-18 batch commit 4/4 adds non-Windows read-only custom-root validation: selected volume marker and preference remain readable, but creation of the TDrive child fails; the OS-default cache, OS temp and persistent data remain untouched. Windows skips this permission-mode test because directory mode bits do not enforce read-only access.
- Also fixed W-17 test's missing `strings` import. Run 398 `48364679105` on `ef1597ad` failed Tests, Static, Linux and Windows because W-15's `bytes.Equal` import was missing; fixed in `1900a07e`. Generated bindings, Android and WebKit PASS; Browser and Race were still running at last poll. This fourth code commit has no `[skip ci]` and triggers exact-head validation of W-13..W-18.
- No local compilation claimed; all code paths/imports/call sites rechecked from current source. Next: inspect exact-head CI, fix any code-caused red job, then continue W-19 ENOSPC.


### 2026-12-09 17:50 UTC state

- Parent/head before push: `0916dc2ab99091b864c74a9d02ca878e46a278d3`; re-read DIRECTIVE/REVIEW: GO, no newer DEFECT. Run 399 `48366084536` is active on W-18 head `0916dc2a`.
- W-19 batch commit 1/4 adds `TestWritePathHarnessCustomCacheFullStopsEncryptedUploadWithoutFallback`: uses the existing `WriteCiphertextTemp` hook to inject an ENOSPC sentinel after confirming the selected custom-cache path, then verifies the encrypted upload fails before Telegram send, source bytes remain unchanged, and no temp/cache/OS-default/OS-temp writes or completed write events occur.
- This is a file-hook disk-full simulation, not a physically quota-limited volume. It exercises failure propagation and no-fallback cleanup at the ciphertext staging boundary. No production code changed; commit carries `[skip ci]`.
- Exact next step: inspect run 399 for W-13..W-18 results; then implement W-20 crash/restart orphan cleanup as batch commit 2/4.


### 2026-12-09 17:53 UTC state

- Parent/head before push: `b0d7d1bf432f990793f53abcd12be2eb6929dba6`; re-read DIRECTIVE/REVIEW: GO, no newer DEFECT; run 399 `48366084536` remains active on W-18 head `0916dc2a`.
- W-20 batch commit 2/4 adds an end-to-end crash/restart cache-cleanup scenario. It creates five real `CreateCacheTemp` artifacts under the selected custom cache, logs exact category/bytes, persists marker+preference, clears process-local selection, reloads as a new process would, then runs `datadir.CleanupCacheTemps` (the exact routine called by `core.New`).
- Test verifies all five owned scratch prefixes are removed, `foreign.keep` remains byte-for-byte unchanged, and the only final deltas are marker, preference and the foreign file. The write-path category helper now attributes otherwise-unrecognized files under selected-cache to `other` rather than reporting unknown.
- Run 399 exact-head job results: all main jobs were still in progress/queued at last poll; no pass/fail conclusion yet. Exact next step: W-21 logout cleanup and foreign/default cache preservation as batch commit 3/4, then W-22 concurrency as commit 4/4 CI trigger.


### 2026-12-09 18:11 UTC state

- Parent/head before push: `3c306c2b3d19beb92be5d77d20133719779bd082`; re-read DIRECTIVE/REVIEW: GO; new reviewer DEFECT W-18 is top priority. AGENTS, CONTRIBUTING, START-HERE, README and daemon runtime/cache guides checked.
- W-18 Windows fix (test-only): run 399 `48366084536` fails three daemon tests because `filepath.Clean` compares long `runneradmin` and short `RUNNER~1` spellings of the same directory. Added `assertSameDirectory` using `os.Stat` + `os.SameFile`; replaced all seven directory path string comparisons in `backend/daemon/cache_location_test.go`, including temp-parent and default-root assertions. Run 399 otherwise: Tests/frontend, Static, race, Linux, Browser, Generated bindings and Android PASS; Windows FAIL; Darwin/iOS/WebKit queued.
- This is batch code commit 3/4 (`[skip ci]`): W-19 ENOSPC simulation and W-20 crash/restart cleanup are the two preceding code commits; reviewer commit `3c306c2` changes only `.review/*` and does not count. W-18 test fix has known red evidence from run 399 and awaits exact-head CI.
- Exact next step: W-21 logout cleanup test as code commit 4/4 (trigger CI for W-18..W-21), then inspect Tests + Static and prioritise any red job. Open questions: none.


### 2026-12-09 18:12 UTC state

- Parent/head before push: `62054e68d0ffd4bab00a6e5450e919a2aadb173b`; re-read DIRECTIVE/REVIEW: GO, W-18 remains the only new DEFECT; AGENTS Commands/Verification and TESTING.md checked.
- W-18 follow-up compile fix: post-push inspection found the identity helper returned void while its seven call sites were boolean conditions. Changed it to `sameDirectory(...) bool`, returned `os.SameFile`, and kept the same `Stat`/directory validation. No production code changed.
- Run 399 `48366084536` proves the original Windows path-name defect (three failures); Tests/frontend, Static, race, Linux, Browser, bindings and Android passed; Windows failed, Darwin/iOS/WebKit queued/cancelled. This is code commit 4/4, with no `[skip ci]`; it triggers exact-head CI for W-18 and prior W-19/W-20 scenarios.
- Exact next step: inspect the new run's Static and Tests jobs first; when they pass, start W-21 custom-cache logout cleanup and keep the default cache plus foreign base files intact. Open questions: none.


### 2026-12-09 18:22 UTC state

- Head before this push: `41e8df447e7e06d886e552053bd4bd0234f6289f`; re-read DIRECTIVE: GO. Latest REVIEW finding remains W-18 short-name test portability; W-20 Windows log now exposes the same alias issue in its post-restart cache comparison.
- Run 401 `48371667802` exact head `41e8df4`: Tests/frontend PASS, Static PASS, Generated bindings PASS, Android PASS; Windows FAIL only `TestWritePathHarnessCrashRestartCleansOnlyOwnedCacheTemps` because `selectedAfterRestart` (canonical long path) and `h.selectedCache` (TempDir 8.3 spelling) name the same directory. Race, Browser, Linux remained running; Darwin/iOS/WebKit queued.
- W-20 fix (test-only): replace the single post-restart `filepath.Clean` string comparison with `os.Stat` + `os.SameFile` and explicit directory checks; preserve the existing error diagnostics. This is next-batch code commit 1/4 and carries `[skip ci]`. No product code changed.
- Exact next step: proceed with W-21 custom-cache full-logout preservation test as batch commit 2/4; then W-22 concurrent upload/preview scenario as commit 3/4; commit 4/4 triggers CI for the W-20 fix and W-21/W-22. Open question: none.



### 2026-12-09 18:25 UTC state

- Recovered remote reviewer update `618a12fc24e7e6f44e81524a6532a024aee018f8`; preserved the upstream append-only AGENT-LOG and discarded only the conflicting local checkpoint commit, then rebased cleanly. Current head: `618a12fc24e7e6f44e81524a6532a024aee018f8`. Working tree clean before this entry. DIRECTIVE remains GO; AGENTS.md checked: all.
- New REVIEW DEFECT (18:25 UTC) supersedes W-20 test-only adjustment: product inconsistency in `datadir.CacheDir()`; `SetCache`/`SetCustomCache` return caller's short-path spelling while `LoadCustomCacheLocation` canonicalizes via `EvalSymlinks`, changing the same directory string after restart.
- Exact-head CI run 48371667802 on code SHA `41e8df4`: Tests/frontend PASS, Static PASS, bindings PASS, Android PASS; Windows FAIL in W-20 post-restart cache spelling assertion; race, Browser, Linux in progress and Darwin/iOS/WebKit queued at last poll. The new reviewer update is documentation-only; no new workflow run yet.
- Recovered item: W-18 product path-spelling DEFECT (priority over W-20/W-21). Exact next step: canonicalize non-empty cache-base selections in `SetCache` and `SetCustomCache`, audit all production cache-root equality/overlap comparisons for short/long aliases, and add a Windows-meaningful cleanup/reload regression proving stable `CacheDir()` spelling and that an active cache is never removed as previous. Open QUESTIONs: none yet.


### 2026-12-09 18:30 UTC state

- Parent/head: `7c063b76868a90fb8cd77b1b178181d325231af4`; re-read DIRECTIVE: GO; re-read AGENTS task row, cache-storage + transfers-and-mounts guides, and full TESTING.md before the cache-path item. Working tree synchronized to this head.
- W-18 DEFECT test-first, batch code commit 1/4: extend `TestWritePathHarnessCrashRestartCleansOnlyOwnedCacheTemps` to schedule the selected custom cache as a previous cleanup target using the original `t.TempDir()` spelling, reload the persisted preference, require exact `CacheDir()` string stability, and require the now-active target's cleanup journal entry to be consumed without deleting it. This is Windows-meaningful (the runner's TempDir supplies the 8.3 alias).
- The new regression has not yet run. Prior exact-head run 48371667802 on `41e8df4` demonstrated the long-vs-short post-restart mismatch; Tests/frontend, Static, Generated bindings and Android passed, Windows failed that assertion; six other jobs were pending/running at last poll. No local Go test/compile is claimed.
- Exact next step: normalize non-empty setter inputs in `SetCache` and `SetCustomCache` with the existing longest-existing-prefix canonicalizer; then update cleanup target equality to compare directory identity + remaining suffix, preserving lexical equality for missing paths. Re-check path-comparison audit and test against the regression. Open QUESTIONs: none.


### 2026-12-09 18:32 UTC state

- Parent/head: `9baf24f5f130a7bae3d8b394c3525b092ddaa482`; DIRECTIVE and latest REVIEW re-read: GO, W-18 product DEFECT remains top priority. AGENTS.md task row, Commands/generated files, and Verification sections re-read; TESTING.md and cache-storage/transfers-and-mounts guides already read in full for this item.
- W-18 batch code commit 2/4: normalize non-empty `SetCache` and `SetCustomCache` bases through existing `resolveExistingPath` (absolute, cleaned, canonicalized existing prefixes); on resolution error preserve a cleaned absolute spelling so `CacheDir` remains responsible for fail-closed validation. This aligns process-local selection with persisted reload behavior without creating the base.
- Test-first commit 1/4 is on branch as `9baf24f`; no local Go compilation/tests have been run. Previous Windows CI evidence remains run 48371667802 (Windows red on the path-spelling mismatch; Static/Tests/bindings/Android passed at last recorded poll).
- Exact next step: make cleanup-target equality compare path spellings first, then compare existing directory identity plus relative missing suffix; reuse that identity comparator for the two active-cache consistency checks in `OpenCacheFile` and `CreateCacheDir`. Then add a targeted identity test/audit and trigger CI on code commit 4/4. Open QUESTIONs: none.


### 2026-12-09 18:34 UTC state

- Parent/head: `554993ea67c1ea2b839b40a366dd2fddc40ca7e6`; re-read DIRECTIVE (GO), latest REVIEW (same W-18 product DEFECT), and AGENTS.md cache/upload task row before this sub-item. Working tree clean after syncing remote head.
- W-18 batch code commit 3/4: introduce a directory-path identity comparator that first preserves lexical equality, then compares existing directory prefixes with `os.SameFile` and requires the unresolved suffixes to match. Use it for pending-cleanup target equality and the two active-cache consistency checks in `OpenCacheFile` / `CreateCacheDir`. `PathsOverlap` already handles alias-aware ancestor/descendant overlap; `RemoveCacheDirIfSame` already compares the expected entry with the pinned-root entry via `os.SameFile`, so its audit outcome is documented in code.
- No local Go tests/compile were run. W-18 test-first regression remains on branch (commit `9baf24f`); current CI budget is code commit 3/4, all code commits in this batch remain `[skip ci]`.
- Exact next step: run a source search for any remaining cache-root prefix/string comparisons; add focused unit coverage for same-directory aliases and update cache-storage documentation if the final implementation requires it, then create code commit 4/4 without `[skip ci]` to trigger the batch CI. Open QUESTIONs: none.


### 2026-12-09 18:38 UTC state

- Parent/head: `205c60b4eff0fda3ac0222469905b92bba92d8e5`; branch clean and synchronized. Re-read DIRECTIVE (GO), latest REVIEW (W-18 product DEFECT still latest), AGENTS task row + Commands/generated files + Verification sections, and the cache-storage architecture note. W-18 is the active DEFECT; no newer review entry found.
- W-18 batch code commit 4/4: finish alias-aware path audit. Export `datadir.SameCacheDirectoryPath` as the shared identity-aware comparison API and use it in video-thumbnail workspace validation, both mountdav resume-root checks, and desktop updater cache validation. Add a symlink alias unit regression (including equal missing suffix and unequal suffix controls); retain the Windows 8.3 integration in `TestWritePathHarnessCrashRestartCleansOnlyOwnedCacheTemps`. Update cache-storage architecture documentation for canonical setter/reload spelling and identity-based equality.
- Prior CI evidence before this batch: run 48371667802 on `41e8df447e7e06d886e552053bd4bd0234f6289`; tests/frontend, Static, bindings, Android passed; Windows failed the prior path-spelling check. Its result is superseded by the new CI run triggered by this fourth code commit. Commit budget: 9baf24f / 554993e / 205c60b are code commits 1–3 of this batch with `[skip ci]`; this commit intentionally has no skip directive.
- No local Go tests/compile have been run in this GitHub-API-only session. Exact next step: confirm the atomic commit/head, poll exact-head CI without waiting idle, inspect all failures (especially Windows, Linux, race and mountdav/media package jobs), then read reviewer feedback and process any new DEFECT first. Open QUESTIONs: none.


### 2026-12-09 18:42 UTC state

- Parent/head: `2f1ae0e42e150d07ea14dc6d38f86a13bfd4f45c`; working tree clean and PR #2 exact head confirmed at this SHA (open/draft; lifecycle untouched). Re-read latest REVIEW and DIRECTIVE. W-18 product defect remains the latest unresolved reviewer DEFECT.
- Recovered the older 18:05 Windows test-only note for `backend/daemon/cache_location_test.go`: already fixed in prior commits `62054e6` + `41e8df4`. Current file defines `sameDirectory` using `os.Stat` + `os.SameFile`; all three affected selected-cache assertions at lines 116, 220 and 314 use it, and all related staging-path assertions use the helper too. No additional patch required; this is already covered by the current CI run.
- Latest CI run `48376410392` is on exact head `2f1ae0e` (4th code commit of batch). At last poll all 11 jobs were pending/in progress; Windows media parser/package step passed, Windows Go setup in progress; Linux native cache/auth/media tests running; browser deps installing; static, tests, bindings, race, Android running; Darwin/iOS/WebKit queued. No job conclusion yet.
- No local Go tests/compile have been run. Exact next step: poll run `48376410392` and inspect any failure logs; after results, re-read new REVIEW entries, fix any DEFECT first, and continue DIRECTIVE queue. Open QUESTIONs: none.


### 2026-12-09 18:45 UTC state

- Parent/head: `e066c18e3b6092e3be211e8bfd69de79ff777604`; branch fetched/reset clean. Re-read DIRECTIVE (GO), latest REVIEW (W-18 remains newest defect), and AGENTS upload/cache task row plus Commands/generated files and Verification sections.
- W-18 batch 2, code commit 1/4: CI run `48376410392` on code head `2f1ae0e` found two Linux `backend/datadir` failures: `TestCacheDirRejectsSelectedBaseSymlink` and `TestLoadCustomCacheLocationRejectsSymlinkedPreference`. Root cause: setter canonicalization followed an existing symlink (including a preference-file symlink used by fail-closed behavior). Preserve lexical spelling for an existing symlink or non-directory; canonicalize only existing real directories and missing paths' longest existing prefix.
- Same CI run Windows native cache/write-path tests failed due test harness double-walking the same custom cache via short 8.3 and canonical long spellings. Symptoms: duplicated peak-byte measurements, unclassified writes, and a stale expected path in `TestCreateCacheTempErrorNamesUnavailableCustomCacheFolder`. Fix harness root snapshot to use canonical selected path for the active custom root while retaining raw `h.customCacheBase` for the stale-journal alias regression; canonicalize the existing parent in the missing-base error expectation.
- Run `48376410392`: Linux job `148562237068` failed as above (auth/thumbnail/media packages passed); Windows job `148562237397` failed in native cache/auth/media tests with additional write-path assertions affected by duplicate alias roots; Static job `148562236925` still running at last poll, as were main Tests `148562237086`, race `148562236959`, bindings `148562236999`, Android `148562236965`, Browser `148562236378`; Darwin/iOS/WebKit queued. No final run conclusion yet.
- No local Go tests/compile run; changes remain unverified until CI. Exact next step: patch `canonicalCacheBase` to preserve existing symlink/non-directory spellings, deduplicate test harness roots using canonical selected path, and use canonical existing parent for unavailable-cache error expectation; keep this commit `[skip ci]` as code 1/4, continue reviewing current run and remaining failures. Open QUESTIONs: none.

### 2026-12-09 18:52 UTC state

- Parent/head: `0a511795416aff2731e259aad68e45fefd9c7fdf`; clean and synchronized. DIRECTIVE remains GO; latest REVIEW 18:52 UTC read; AGENTS cache/upload task row, Commands/generated files, and Verification sections re-read.
- W-18 batch 2, code commit 2/4: canonicalize the write-path harness parent once before generating environment roots. Preserve the original caller path only for the stale-cleanup alias fixture; register the custom-cache BASE (`filepath.Dir(selectedCache)`) so the marker and `TDrive` child are both covered without duplicate 8.3/long-name roots. Update direct base/temp/log/independent-override expectations to canonical long paths.
- Remove the extra blank line before `existingPathIdentity` in `cache_location.go` (gofmt). `datadir.go` currently has one blank line before `removeCacheDirOnRoot`; no change needed there. No local Go formatter/tests are available through the GitHub git session; no local test result is claimed.
- CI run `48376410392` on `2f1ae0e`: Static, Android, Generated bindings passed; Linux/Windows Wails, main Tests and Race failed. Linux symlink failures are addressed by `298551f` preserving symlink/non-directory spellings on Lstat. Race additionally flagged gofmt. Windows failures were canonical-path expectations plus duplicate write-path root spellings. Reviewer 18:52 confirmed `298551f`'s Lstat-first rule and clarified the harness custom root must be the canonical BASE, not `CacheDir()`.
- Exact next step: commit 3/4 fixes remaining canonical-parent expectations (`TestLoadCustomCacheLocationKeepsUnavailableOverrideFailClosed`, malformed/relative fail-closed config paths, valid marker, and junction-backed path); then commit 4/4 without `[skip ci]` to trigger validation. Open QUESTIONs: none.

### 2026-12-09 18:56 UTC state

- Parent/head: `68596d306d6f095ea3771686b9e8a46ac89c28e7`; clean and synchronized. DIRECTIVE remains GO; latest REVIEW through 18:52 UTC re-read; AGENTS cache/upload task row, Commands/generated files, and Verification sections re-read before this code push.
- W-18 batch 2, code commit 3/4: finish Windows canonical-path expectations in `backend/datadir/datadir_test.go`. Use `canonicalPathWithMissingLeafForTest` for unavailable cache base and fail-closed preference-file paths; use canonical existing parent for the junction-backed cache case; use `canonicalExistingPathForTest` for matching volume marker. These are test expectation corrections only; product output remains the canonical long path.
- Batch commits: `298551f` (Lstat-first symlink/non-directory preservation), `68596d3` (canonical write-path harness BASE, deduplicated roots, direct path expectations and cache_location.go gofmt). CI run `48376410392` was on pre-fix head `2f1ae0e`: Static, Android and bindings passed; Linux/Windows Wails, Tests and Race failed. The Linux symlink correction and gofmt/harness fixes are in the current batch and still require exact-head CI validation.
- No local Go tests, build or gofmt command has been run. Exact next step: review the complete diff and any new REVIEW entry, inspect the remaining cache-path assertions for accidental short/long mismatches, then make code commit 4/4 without `[skip ci]` to trigger CI. Wait for Static before any subsequent CI-triggering push. Open QUESTIONs: none.

### 2026-12-09 18:59 UTC state

- Parent/head: `34d08fbaa32943a7449a8cd379d4194c62e7ae0a`; branch clean and synchronized. DIRECTIVE remains GO; latest REVIEW (18:52 UTC) and the ordered queue re-read. AGENTS cache/upload task row, Commands/generated files, and Verification sections re-read before this code push.
- W-18 batch 2, code commit 4/4: add direct public-setter regressions. `SetCache` and `SetCustomCache` must retain an existing symlink base spelling and `CacheDir()` must fail closed; `SetCache` of a missing leaf must canonicalize its existing parent without creating the leaf. This makes the Lstat-first rule fail the test if a future change follows the symlink before validation. Existing tests also cover persisted symlinked base/preference, missing selected volume, alias identity and Windows short-name restart behavior.
- Batch code commits: `298551f` (Lstat-first canonicalization), `68596d3` (canonical BASE in write harness + gofmt), `34d08fb` (remaining Windows canonical-path expectations). Prior run `48376410392` was on pre-fix head `2f1ae0e`; it failed Linux symlink validation, Windows alias-root/path assertions and gofmt. All are patched in this batch but not yet validated on exact head.
- No local Go tests/build/gofmt were run. Exact next step: commit this fourth code change without `[skip ci]`, then inspect the newly triggered exact-head CI, beginning with Static and the Linux/Windows cache suites; read any new REVIEW DEFECT before other work. Once the W-18 batch is validated, resume the directive queue at D-R4-4 (limit decrease must make waiters wait, not fail), then proceed to Phase W and Phase Z. Open QUESTIONs: none.


### 2026-12-09 19:07 UTC state

- Parent/head: `68914f307c2a5aba43442d93c023a15c43b3ba09`; working tree clean and synchronized. Re-read REVIEW (latest entry 18:52 UTC: symlink-preserving canonicalization approved; write-path custom root must be canonical BASE), DIRECTIVE (GO), AGENTS Commands/generated files + Verification, and TESTING.md.
- W-18 next batch, code commit 1/4: fix two Windows test expectations in `TestLoadCustomCacheLocationFailsClosedForMalformedPreference` and `TestLoadCustomCacheLocationRejectsRelativeBase`. These pass an existing regular preference file to the fail-closed setter; `canonicalCacheBase` intentionally preserves that non-directory path's absolute caller spelling (including `RUNNER~1`) instead of following it with `EvalSymlinks`. `filepath.Abs(configPath)` is the independent expected value.
- Exact-head CI run `48380653732` on `68914f3`: Static, race, Android and Generated bindings PASS; Windows Wails native cache suite FAIL only these two expected-path assertions; Tests and frontend, Linux Wails and Browser still running; WebKit, Darwin and iOS queued at last poll. No local Go tests/formatter are available in this GitHub git session.
- Exact next step: push this focused test-only correction with `[skip ci]` as batch code commit 1/4; then continue polling `48380653732` and inspect all remaining job results. Fix any further exact-head failures in subsequent commits 2-3; commit 4 triggers the next CI run. Open QUESTIONs: none.


### 2026-12-09 19:17 UTC state

- Parent/head: `b89daf78813a63ee512db87ee19f6dfd7d5e6bf8`; fetched/rebased clean. Re-read REVIEW (latest entry remains 18:52 UTC; no newer DEFECT), DIRECTIVE (GO), W-21 task row, AGENTS Commands/generated files + Verification, and TESTING.md logout/cache conventions.
- W-21 batch code commit 2/4: add `TestClearUserDataFullLogoutCustomCacheKeepsDefaultAndForeignFiles`. It selects a marker-backed custom cache, creates all allow-listed owned temp prefixes plus thumbnail, mount-staging and photo-staging content, then verifies full logout removes those owned entries and user-scoped persistent records while preserving the OS-default cache sentinel, unrelated files at both the custom base and TDrive cache root, and the selected volume marker.
- Source inspection: full logout delegates owned subdirectory removal to `RemoveCacheDir` and allow-listed temp cleanup to `CleanupCacheTemps`; this test exercises those public cleanup boundaries on the custom root. No production behavior changed. W-21 remains P pending exact-head CI.
- Previous CI run `48380653732` was on `68914f3`: Tests/frontend, Static, race, Android and Generated bindings PASS; Windows native tests failed only the two existing-preference spelling expectations corrected by `b89daf7`; Linux and Browser were still running at last poll, with Darwin/iOS/WebKit queued. It predates both `b89daf7` and this W-21 test.
- Exact next step: add W-22 concurrent upload/preview coverage as code commit 3/4, then W-23 Windows non-ASCII/>260-char cache-path regression as commit 4/4 with no `[skip ci]`; the resulting exact-head CI will validate W-18 through W-23. Open QUESTIONs: none.


### 2026-12-09 19:22 UTC state

- Parent/head: `06cd4460ef866810eca7f0a2a6f74831116e9747`; fetched/rebased clean. Re-read latest REVIEW (18:52 UTC, no newer entry), DIRECTIVE (GO), W-22 matrix row, AGENTS upload task row + Commands/generated files + Verification, and transfers-and-mounts architecture note.
- W-22 batch code commit 3/4: add `TestWritePathHarnessThreeConcurrentUploadsAndPreview`. It uses three concurrent encrypted uploads on one file service with `MaxConcurrentUploads=3`, blocks their Telegram sends after the selected-cache ciphertext temps have been created, then completes a real image preview against the same service while all three uploads remain blocked. It asserts all three sends overlapped, the preview payload is correct, the sampled cache peak equals the sum of the three simultaneous ciphertext files, exactly three selected-cache write events were emitted, and all temporary/cache deltas are cleaned at completion.
- The test serializes only the test emitter's SQLite projection callback with a mutex; Telegram fake reads/sends remain concurrent and the production upload semaphore is unchanged. Worker cancellation/release is bounded so a failed assertion cannot strand uploads. No product code changes. W-22 remains P until exact-head CI confirms race/Windows/Linux behavior.
- Previous CI run `48380653732` is still on pre-correction head `68914f3`; it passed Tests/frontend, Static, race, Android and bindings but Windows failed the two stale preference-path expectations corrected by `b89daf7`. The run predates the W-21/W-22 tests and does not validate `06cd446`.
- Exact next step: implement W-23 Windows non-ASCII and long-path (>260 chars) custom-base coverage as code commit 4/4, include any required formatting correction, and trigger CI without `[skip ci]`; then inspect exact-head Windows, Linux, Tests, Static and race results. Open QUESTIONs: none.


### 2026-12-09 19:25:58 UTC state

- Parent/head: `6bc18903206e69a9e9ec33d0ba56ef2dc85a42d5`; fetched/rebased clean. Re-read latest REVIEW (18:52 UTC; no newer entry), DIRECTIVE (GO), W-23 task row, AGENTS cache/upload task row + Commands/generated files + Verification, TESTING.md, and cache-storage architecture guide.
- W-23 batch code commit 4/4: add Windows-only `TestLoadCustomCacheLocationSupportsUnicodeLongWindowsBase`. It creates a 12-component non-ASCII custom base whose rune count exceeds 260, writes its volume marker and persisted preference, reloads via `LoadCustomCacheLocation`, checks canonical `CacheBase()` and `CacheDir()`, writes a cache temp beneath the long path, and removes it through `RemoveCacheTemp`. Non-Windows systems skip this platform-specific test.
- Batch composition: b89daf7 (W-18 existing-preference string expectations), 06cd446 (W-21 logout custom-cache preservation), 6bc1890 (W-22 three concurrent encrypted uploads + image preview), this commit (W-23 long Unicode Windows path). This commit intentionally omits `[skip ci]` to trigger exact-head CI; no further push until its result is inspected.
- Latest previous CI run `48380653732` was on older head `68914f3`: Tests/frontend, Static, race, Linux Wails, Android and Generated bindings PASS; Windows failed only the two existing-preference path expectations fixed in b89daf7; Browser was still in progress at last recorded poll, and macOS/iOS/WebKit were cancelled. It does not validate b89daf7, W-21, W-22 or this W-23 test.
- No local Go tests, builds or gofmt were executed in this GitHub git session. Exact next step: confirm this commit is the PR branch head and poll its exact-head CI; inspect Windows long-path, Linux cache, Tests, Static and race outcomes first, then read any new REVIEW DEFECT before other work. Open QUESTIONs: none.


## Reply to 2026-12-09 19:40 UTC reviewer entry

- **Fixed in `32795222b6b7bfcea47cef16c3c85cdb34b9f80c`** (W-23 follow-up, code commit 1/4): `TestDefaultCacheDirUsesCentralCacheResolver` and `TestCreateTempWithFallbackUsesConfiguredCacheRoot` now build their expected paths from `datadir.CacheBase()` after `SetCache`. This is the canonical base actually retained by the resolver; no production behavior changed.
- Sweep result: `internal/app/cache_location_test.go` already uses `canonicalTestPath`; `updates_test.go` seeds/inspects paths through filesystem operations without raw-base string equality; photo-backup and import tests derive selected roots from `CacheDir()`; mountdav and video-thumbnail checks compare roots derived from the same `CacheDir()` resolution; mountcontroller's previous-root assertion uses the same `filepath.Abs/Clean` spelling in its scheduled record and expected path. No other mixed short/long path string expectation found.
- Evidence on parent `f3ccbd5de7f3e88f95a9bb9bc2e64143afa1e9c3`: run `48386144220` passed Tests/frontend, Static/vulnerability, race, Linux, Android, Browser and Generated bindings; Windows failed only the two assertions above; macOS, iOS and WebKit remained queued when inspected. The Windows log showed product path `runneradmin` against test expectation `RUNNER~1`. This commit corrects those assertions; exact-head Windows CI remains pending.

### 2026-12-09 19:55 UTC state

- Code commit: `32795222b6b7bfcea47cef16c3c85cdb34b9f80c`, W-23 Windows 8.3 follow-up, batch code commit 1/4. The companion review-log commit is appended in this push.
- Re-read START-HERE, AGENTS.md (all sections), CONTRIBUTING.md, DIRECTIVE (GO), README, current REVIEW and TESTING.md; Commands/Verification were rechecked before this push. Only two test expectations changed; no product code or generated bindings.
- CI `48386144220` on `f3ccbd5`: Tests/frontend, Static, race, Linux, Android, Browser and Generated bindings PASS; Windows failed only these two stale path expectations; macOS/iOS/WebKit were queued. `git diff --check` passed; local Go execution is unavailable in this GitHub-only session.
- Next: continue the DIRECTIVE queue at D-R4-4 / Phase W after this reviewer defect; code commits 2-3 use `[skip ci]`, commit 4 triggers the next run. Fetch and re-read REVIEW/DIRECTIVE before that push. Open QUESTIONs: none.

## D-R4-4: DONE 2026-12-09 12:56 UTC 69293427352335c25e6b406df9aa026b51cbf526

- `Budget.Reserve` snapshots the admission limit under the budget mutex and checks `ErrReservationTooLarge` once at admission. A later `SetLimit` reduction does not reclassify an already-waiting request; the waiter still waits for current usage/capacity or context cancellation. Requests started after the reduction are checked against the reduced limit.
- Regression coverage: `TestBudgetWaiterSurvivesLimitDecreaseWithinStartingLimit`, `TestBudgetWaiterCanBeCancelledAfterLimitDecrease`, and `TestBudgetLimitDecreaseBelowUsageBlocksUntilRelease`. The primary waiter regression fails against the old loop because the limit-change broadcast caused the old repeated `bytes > b.limit` check to return `ErrReservationTooLarge`.
- Run 372 `48308381057` on code head `300b37e1fb40cc9317bb811f2ffd43b451956626`: Tests/frontend (Go tests + vet), Static/vulnerability, targeted race, Windows, Linux, Android, Generated bindings, Browser and iOS PASS; Darwin and standalone WebKit CANCELLED; Windows Store SKIPPED. No failed job. RV-18 retains its separate 32-bit gap.

### 2026-12-09 20:06 UTC state

- Parent/head before this reviewer-status commit: `1a8cdff9a5656da5f74e16a5affb9587f782e0e8`; working tree synced/clean. Re-read latest REVIEW (19:40 UTC entry only), DIRECTIVE (GO), START-HERE/README, AGENTS.md, CONTRIBUTING.md and TESTING.md.
- Phase W bypass decisions: W-B1 T (run 375 `48322935188`, Tests/Static/race + Linux/Windows/Darwin/Android pass); W-B2 T (run 380 `48326956520`, Tests/Static/race/Windows/Darwin/Android/Browser/WebKit pass; Linux AppImage packaging alone failed on external Ubuntu dbus-package 404; iOS cancelled); W-B3 T (run 385 `48341846881` Linux pass, then run 388 `48345813216` Windows + Tests/Static pass after the POSIX-mode guard; run 389 `48347480564` race pass); W-B4 remains P (tests/core + Windows passed in runs 388/389, Linux job cancelled before the desktop source-local scenario was confirmed).
- No new code or generated bindings in this status update. Current code-batch count remains 1/4 after `32795222b6b7bfcea47cef16c3c85cdb34b9f80c`; exact-head CI still needed for that 8.3 test correction. Previous run 48386144220 on `f3ccbd5` was cancelled after new head; its Tests/Static/race/Linux/Android/Browser/Bindings passed and Windows failed only the two stale expectations now fixed.
- Exact next step: complete W-07 encrypted-file and folder-download path/byte/cancellation scenarios as code commit 2/4 `[skip ci]`, after re-reading the download callers and transfer contracts. Open QUESTIONs: none.

### 2026-12-09 20:14 UTC state

- Parent/head: `4004fc74ee46aef5913843dab0ff0596ef53ec3f`; fetched and synced clean. Re-read latest REVIEW (20:08 UTC: W-23 test-only follow-up accepted; two non-blocking input-vs-resolved-cache-base assertions requested), DIRECTIVE (GO), AGENTS Commands/Verification, TESTING.md, and transfers-and-mounts architecture.
- W-07 code commit 2/4 `[skip ci]`: add `TestWritePathHarnessEncryptedDownloadCancellationRemovesCipherAndFinalTemps` and `TestWritePathHarnessFolderDownloadCancellationRemovesStagingAndFileTemps`. Both run against default/custom cache and cancel at 0/50/99 percent, with fixture projection and fake Telegram bodies seeded before measurement.
- Encrypted cancellation asserts both `.tdrive-download-cipher-*` and `.tdrive-download-*` are removed, no final destination is published, the supplied encryption key is zeroed, and the two destination-local events report exact ciphertext/final-temp bytes. Folder cancellation asserts the final tree remains hidden, folder sibling staging and its nested `.tdrive-download-*` are removed, and the destination-local event reports the correct partial bytes.
- Also apply reviewer’s 20:08 non-blocking note to `backend/updater/cache_test.go` and `backend/services/file/service_cache_location_test.go`: after `SetCache(cacheBase)`, assert `datadir.CacheBase()` equals `filepath.EvalSymlinks(cacheBase)`, then retain expected-path construction from `datadir.CacheBase()`. This proves the setter retained the requested input and avoids self-confirming expectations.
- Existing W-07 plain single-file cancellation remains 0/50/99 percent on default/custom cache. W-07 remains P pending exact-head CI. No production changes or generated bindings. No local Go tests/build/gofmt available in this GitHub-only session; `patch_text` preview is the available validation.
- Previous exact-head run `48386144220` on `f3ccbd5` passed Tests/frontend, Static/vulnerability, race, Linux, Android, Browser and Bindings; Windows failed only the two 8.3 expectation tests fixed by `3279522`; macOS/iOS/WebKit cancelled. It predates this branch batch.
- Exact next step: continue the next incomplete Phase W scenario as code commit 3/4 `[skip ci]`; code commit 4/4 triggers validation for commits 1–4. Open QUESTIONs: none.

### 2026-12-09 20:23 UTC state

- Parent/head: `dcf29995050b886e380e82568c536ad5d51e8fc1`; fetched and synced clean. Re-read latest REVIEW (20:08 UTC: two W-23 expectation tests also assert `CacheBase()` retains the canonicalized `SetCache` input), DIRECTIVE (GO), AGENTS Commands/Verification, TESTING.md, and cache-storage/transfers architecture.
- W-B4 code commit 3/4 `[skip ci]`: add `TestWritePathHarnessEncryptedMultipartSourceLocalStagingAndCacheOverride`. Desktop-only (Android/iOS skip because their documented behavior is app-private cache). It forces 64 KiB stored parts and performs a 3-part encrypted multipart upload from a named source on a tracked source directory, in both default-cache and explicit-custom-cache modes.
- The test blocks the first Telegram send after `stageUploadPart` writes the first complete part; it samples peak bytes and inspects the live staged path. Default mode must stage beside the source with `storage=source_local` and no cache_dir; explicit override must stage beneath `CacheDir()` with `storage=tdrive_cache`. All three event byte counts must sum to the actual uploaded ciphertext metadata size, the peak must be exactly one 64 KiB part, and all staging files must be removed while the original source remains.
- W-B4 remains P until exact-head Linux + Windows CI validates the harness test. Existing direct tests continue to cover missing-source-directory fallback, cache override, source-local cleanup and exact part bytes. No production changes or generated bindings; `cache-storage.md` already documents the source-local exception and 1,900 MiB production part cap.
- Current code batch: 1/4 `3279522` (8.3 expectation fix), 2/4 `dcf2999` (W-07 encrypted/folder cancellation + reviewer assertions), this commit 3/4; next code commit 4/4 triggers exact-head CI for the batch and must include the W-10 harness compile repair. No local Go tests/build/gofmt available in this GitHub-only session.
- Exact next step: re-read REVIEW/DIRECTIVE, investigate/fix the W-10 exact-head CI failure (run 394 reported a test-format argument mismatch) as code commit 4/4 without `[skip ci]`, then inspect Windows/Linux/Tests/Static/race and all relevant workflow results. Open QUESTIONs: none.

### 2026-12-09 20:28 UTC state

- Parent/head: `eded90404fe3cee0fa63c54d18f1721676c1e3e4`; synced clean after W-B4 test commit 3/4. Re-read latest REVIEW (20:08 UTC only; W-23 input-vs-canonical-base assertion note already applied), DIRECTIVE (GO), AGENTS Commands/Verification, TESTING.md and cache-storage/transfers docs.
- Code commit 4/4 fixes the malformed import fragment introduced by the previous patch tool insertion in `backend/datadir/writepaths_test.go`; the intended imports are one each of `runtime` and `runtime/debug`. No production code changed.
- W-B4 new harness test is in `eded904`: `TestWritePathHarnessEncryptedMultipartSourceLocalStagingAndCacheOverride` blocks the first send for a 64 KiB encrypted multipart part and inspects default/source-local versus custom/tdrive_cache placement; it asserts 3 part write events, exact total bytes versus uploaded metadata, one-part peak, and cleanup. W-B4 remains P until exact-head Linux + Windows CI.
- W-10's run-394 vet/format mismatch is already fixed in `0e2cc24` by removing the unused extra `Fatalf` argument. No additional W-10 code change is needed; its behavior remains P pending exact-head CI.
- Current code batch: 1/4 `3279522` (Windows 8.3 path expectations), 2/4 `dcf2999` (W-07 encrypted/folder cancellation and canonical-base assertions), 3/4 `eded904` (W-B4 measured source-local staging), this commit 4/4 triggers the combined CI validation. No local Go tests/build/gofmt available in this GitHub-only session; remote diff inspection only.
- Exact next step: confirm this commit is PR branch head, identify the newly triggered workflow, and inspect Tests/frontend, Windows/Linux native cache suites, Static, race and W-B4/W-07/W-10 exact-head results. Do not push further code until CI and any new REVIEW finding are examined. Open QUESTIONs: none.

### 2026-12-09 20:32 UTC state

- Parent/head: `4a51cc5eea4a2de5c6b8932649532f017a1a57c7`; re-read latest REVIEW (20:08 UTC note only), DIRECTIVE (GO), START-HERE owner rules, and README. Branch is clean.
- Next-batch code commit 1/4 `[skip ci]`: fix W-B4 test compilation by removing the unused `wantStorage` local and its assignment in the `TestWritePathHarnessEncryptedMultipartSourceLocalStagingAndCacheOverride` callback. The test already derives `expectedStorage` outside the callback and checks every write event against it, so behavior/assertions are unchanged.
- Exact-head run `48397290508` on `4a51cc5`: Linux and Windows Wails jobs both fail at compile step `Run native cache, auth logout, and media workspace tests` with `backend/datadir/writepaths_test.go:895:5: declared and not used: wantStorage`. The package fails to build, so none of W-B4/W-07/W-10 runtime assertions executed in those jobs. Generated bindings PASS; Tests/frontend, Static, race, Browser and Android still in progress at last poll; Darwin/iOS/WebKit queued.
- No local Go tests/build/gofmt available in this GitHub-only session. No production changes or bindings in this fix. The next three code commits will continue the Phase W queue before the next CI trigger, per the four-code-commit owner budget.
- Exact next step: proceed to the next open Phase W scenario after checking the remaining `48397290508` jobs; batch commit 4/4 triggers the next CI run. Open QUESTIONs: none.

### 2026-12-09 20:36 UTC state

- Parent/head: `3b364b061b432c43f0b84e7547e06440f3af04e6`; branch clean after code commit 1/4 removing W-B4's unused `wantStorage` variable. Re-read latest REVIEW (20:08 UTC note only), DIRECTIVE (GO), and W-08 row.
- W-08 code commit 2/4 `[skip ci]`: extend `TestWritePathHarnessImagePreviewAndVideoRangeCacheDoNotWriteDisk` with a second encrypted PNG fixture seeded directly into the projection + fake Telegram store. Create the TDE1 ciphertext in memory, set `RequireEncryptionKey`, call `PreviewFile`, and assert exact decoded PNG/MIME plus key zeroing. The existing plain PreviewFile and repeated 1 MiB video range checks remain.
- This extends W-08 from plaintext-only image preview to both plaintext and encrypted image preview while keeping the same default/custom roots and write-path harness. It asserts the complete scenario still has zero disk deltas, removals or write events; fixture encryption stays in a `bytes.Buffer` and does not contaminate filesystem measurement.
- Previous run `48397290508` on `4a51cc5` failed Windows/Linux native cache/auth/media compile and Static compile because of the now-fixed unused local `wantStorage`; Tests/frontend Go tests remained in progress and Android + Generated bindings passed. It predates `3b364b0` and this W-08 extension.
- No production changes or generated bindings. No local Go tests/build/gofmt available in this GitHub-only session. W-08 remains P pending exact-head CI.
- Exact next step: continue W-09 adversarial thumbnail workspace/cache-hit/cleanup coverage as code commit 3/4 `[skip ci]`; code commit 4/4 triggers the next CI run. Open QUESTIONs: none.

### 2026-12-09 20:34 UTC state

- Parent/head: `ec977665768ed49859567d60ee3f75aa37357c34`; synced clean. Re-read latest REVIEW (20:08 UTC note only), DIRECTIVE (GO), and W-09 matrix row.
- W-09 code commit 3/4 `[skip ci]`: add `TestWritePathHarnessFailedVideoThumbnailRemovesPartialFrameAndWorkspace` for default and custom cache. A deterministic failing generator writes a partial frame file to its workspace and then returns an injected error. The test verifies the HTTP thumbnail request fails, the partial frame is removed immediately, the workspace is under the selected TDrive cache, and `videoService.Close()` removes the now-empty workspace.
- The test also verifies no published thumbnail-cache entry, no final filesystem delta/leftover, and exactly the two expected write events (`video-thumbnail-workspace`, `video-thumbnail-frame`) are classified as `tdrive_cache` under the selected cache root with zero committed bytes.
- W-09 remains P pending exact-head CI. Existing success test still checks image thumbnail bytes + cache hit, video frame generation + cache hit, exact selected thumbnail cache paths, and workspace frame accounting.
- Previous run `48397290508` was on `4a51cc5`; Linux and Windows failed at compile because W-B4 had an unused `wantStorage`, fixed on new head `3b364b0`. Static failed due the same compile problem; Android and Generated bindings passed. That run predates `3b364b0`, `ec97766`, and this W-09 extension.
- Current code-batch count: `3b364b0` (compile fix, 1/4), `ec97766` (encrypted preview extension, 2/4), this W-09 failure-cleanup test (3/4). Next code commit 4/4 will trigger CI. No local Go tests/build/gofmt available in this GitHub-only session; no production code or bindings changed.
- Exact next step: continue the next Phase W scenario as commit 4/4 without `[skip ci]`, then inspect exact-head Windows/Linux/Tests/Static/race and W-07..W-10 tests. Open QUESTIONs: none.

### 2026-12-09 20:40 UTC state

- Parent/head: `8a5033e6fe4ef4c95572ce66e2a61280f7bb37f7`; synced clean. Re-read latest REVIEW (20:08 UTC note only), DIRECTIVE (GO), AGENTS Commands/Verification, TESTING.md and mount-write architecture. No newer reviewer defect.
- W-11 code commit 4/4 (CI trigger): extend `TestWritePathHarnessWebDAVPutAndMountStagingUseSelectedCache` with a second 2 MiB chunked PUT whose remote upload fails after the staged file has been verified. The fake remote recovers a valid hidden-upload receipt, confirms staged bytes/hash, discards the hidden object, and only then removes the pinned stage.
- The test asserts the failed PUT returns HTTP 500, remote recovery/discard each run exactly once, no second commit occurs, mount-staging contains no leftover operation files, no `tdrive-mountdav-put-*` buffer remains, and the successful 64 MiB PUT's remote bytes/hash remain unchanged. The write-path harness must finish with no deltas/unknowns, peak at exactly 64 MiB WebDAV buffer / at least 64 MiB mount stage, and two selected-cache WebDAV buffer events (64 MiB success + 2 MiB failed request).
- This is test-only; no production code or bindings. Current four-code batch: `3b364b0` remove unused W-B4 local; `ec97766` W-08 encrypted preview; `8a5033e` W-09 failure cleanup; this W-11 remote-failure recovery/cleanup test. This commit intentionally has no `[skip ci]` to trigger exact-head CI.
- Previous workflow `48397290508` on `4a51cc5` failed Static, Go tests and Linux/Windows native tests because W-B4 declared unused `wantStorage`; that is removed by `3b364b0`. Android, Browser, WebKit and bindings passed; race/iOS were still in progress and Darwin queued. No local Go tests/build/gofmt available in this GitHub-only session.
- Exact next step: confirm this commit is PR head, inspect the resulting workflow, and investigate every failed check before further code. Open QUESTIONs: none.

### 2026-12-09 20:50 UTC state

- Parent/head: `bcfa7ff17ec86159e8c0581776f36a01ff12334e`; exact-head run `48400399597` (run 415) exposes shared write-path harness assertion defects, not production cache-routing regressions. Re-read REVIEW (20:08 UTC note only), DIRECTIVE (GO), START-HERE/README, AGENTS Commands/Verification, CONTRIBUTING and TESTING.
- Next-batch code commit 1/4 `[skip ci]`: fix W-07 encrypted download's event category (`download-ciphertext` maps to `download-cipher`); folder cancellation expects both `folder-download-workspace` and nested `download-final` events. Fix the parser to read only the leading quoted `cache_dir` value when `error_class`/`error_type` follow, so W-09 failure events retain the real cache path. W-11 injected `ErrWriteUnavailable` maps by contract to HTTP 503, not 500.
- CI evidence: run `48400399597` on `bcfa7ff`: Linux/Windows Wails, targeted race and macOS/arm64 native cache/media tests fail on these assertions; Android, Browser contracts and Generated bindings pass; Tests/frontend + Static remain in progress at last poll; iOS/WebKit queued. The same W-07 category/count failures recur across platforms. No additional product failure observed.
- W-09 root cause: error logs append `error_class`/`error_type` after the quoted `cache_dir`; parsing the whole remainder with `strconv.Unquote` included those fields in the path. `strconv.QuotedPrefix` + `Unquote` now isolates the value while preserving paths with spaces. The existing failed-thumbnail scenario exercises this regression.
- W-11 root cause: `serveWriteError` maps typed `ErrWriteUnavailable` to HTTP 503 with Retry-After; the injected failure reached that intended path. The assertion now expects 503. No production code or generated bindings changed.
- No local Go tests/build/gofmt execution available in this GitHub-only session. Remote CI is the executable test evidence; patch preview verifies edit scope. Current batch: 1/4; next CI trigger remains code commit 4/4, no manual rerun.
- Exact next step: inspect remaining run 48400399597 jobs; continue W-12/W-13 as code commits 2-3 `[skip ci]`; code commit 4 triggers exact-head CI for corrected W-07/W-09/W-11 tests and accumulated work. Open QUESTIONs: none.

### 2026-12-09 20:56 UTC state

- Parent/head: `58b810645084f89a6c25b2a3cf7dfa04c4f220aa`; synced clean. Re-read latest REVIEW (20:55 UTC: four W-07/W-09/W-11 test reds; W-23 Windows validation still open), DIRECTIVE (GO), START-HERE/README, AGENTS Commands/Verification, CONTRIBUTING, TESTING and transfer/cache architecture.
- W-12 code commit 2/4 `[skip ci]`: extend `TestWritePathHarnessMeasuresArchiveImportDefaultAndCustom` across plain and encrypted imports under both default and custom cache. Extraction events report plaintext uncompressed entry bytes in the selected cache; encrypted uploads separately report `upload-ciphertext` bytes matching `tdcrypto.CiphertextSize` and Telegram metadata sizes. Keep deterministic simultaneous extracted-byte peak sampling, filename-keyed Telegram assertions and full workspace/temp cleanup.
- W-11 reviewer question resolved from code contract and contract test: `backend/mountdav/writes.go:523-552` maps `ErrWriteUnavailable` to HTTP 503 and adds `Retry-After`; `backend/mountdav/lock_upload_test.go:36-45` explicitly expects 503 for remote failure. The `346e97a` assertion is contract-based, not merely copied from CI output.
- The 20:55 REVIEW confirms four run-415 failures and says W-23 remains unvalidated because Windows stopped in the shared harness package before later updater/file-service tests ran. `346e97a` fixes the four assertions; run `48400399597` remains red on parent `bcfa7ff`, so the next scheduled batch CI must validate these changes and W-23.
- No local Go test/build/gofmt execution available in this GitHub-only session. No production changes or generated bindings in this commit. Current code batch: `346e97a` (1/4), this W-12 encrypted import coverage (2/4); W-13 will be 3/4 and code commit 4/4 triggers CI. Open QUESTIONs: none.
- Exact next step: add W-13 cancellation-during-copy coverage proving partial photo-backup staging is removed and the original source remains unchanged (3/4 `[skip ci]`); then choose a final Phase W item for commit 4/4 and validate W-23 on Windows in that run.

### 2026-12-09 21:01 UTC state

- Parent/head: `a59dbb587b77440793365ef6cd6c4364fd8b8720`; synced clean. Re-read REVIEW (20:55 UTC findings only), DIRECTIVE (GO), START-HERE/README, AGENTS Commands/Verification, TESTING.md, photo-backup staging implementation and cache-storage architecture.
- W-12 correction in this code commit 3/4: encrypted `RunImport` requires `Service.WriteCiphertextTemp` at preflight. Add a test-scoped implementation using `datadir.CreateCacheTemp`, `tdcrypto.EncryptStream`, `LogTempFileWrite("upload-ciphertext")`, key-copy zeroing and `RemoveTempFile` on failure. This makes encrypted archive import actually exercise the selected cache instead of failing before extraction/upload.
- W-13: add `TestStagePhotoBackupFileCanceledDuringCopyRemovesPartialStage` for default + custom cache. Cancel on the first writer validation (after the three pre-copy checks), allow exactly one 1 MiB buffer to be written, then let the next context-aware source read cancel. Assert the partial staging directory is removed, exact partial-byte error event is logged under the selected cache, no OS-temp/default-cache spill occurs, and the original source remains byte-identical.
- Run `48400399597` remains the red parent run on `bcfa7ff`: Windows/Linux/macOS/race/Tests failed in the shared write-path tests; Android/Browser/WebKit/Bindings/Static passed; iOS queued. Those failures are addressed by `346e97a`; W-23 updater/service checks remain unvalidated until the next CI run.
- No local Go test/build/gofmt execution available in this GitHub-only session. This commit is test-only and does not change product behavior or generated bindings. Current code batch: `346e97a` (1/4), `a59dbb5` (2/4), this commit (3/4); next code commit 4/4 must be the last commit of its push and triggers CI.
- Exact next step: inspect the final Phase W items and add one focused remaining coverage gap as code commit 4/4 (no `[skip ci]`); then inspect the resulting workflow for W-07 through W-23, especially W-23 Windows PASS. Open QUESTIONs: none.

### 2026-12-09 21:05 UTC state

- Parent/head: `df52b82ab3ca0017f5d1e2dd42dec5e75f8c05da`; synced clean. Re-read latest REVIEW (20:55 UTC findings only), DIRECTIVE (GO), START-HERE/README, AGENTS Commands/Verification and TESTING.md.
- W-12 deterministic measurement fix: set archive fixture `MaxConcurrentUploads=1` and call `h.samplePeakBytes()` while each successfully written TDE1 ciphertext temp still exists. This makes the asserted `upload-ciphertext` peak deterministic and ensures the largest one-file temp is sampled, rather than relying on the periodic scanner to catch a short-lived file.
- W-14 code commit 4/4: add `TestDaemonMalformedCacheLocationPreferenceFailsClosedWithoutWrites`. A truncated persisted `cache-location.json` must raise the daemon startup warning, retain an explicit fail-closed cache override, make `CacheDir` fail, and leave the OS-default cache, OS temp, persistent-data entry set and preference bytes untouched. This rejects malformed-preference fallback to the default cache.
- Exact-head run `48400399597` remains red on parent `bcfa7ff`: Windows/Linux/macOS/race/Tests failed in shared harness assertions now corrected by `346e97a`; Android/Browser/WebKit/Bindings/Static passed; iOS queued. W-23 updater/service path assertions were not reached on Windows and still require PASS in this run.
- No local Go tests/build/gofmt execution available in this GitHub-only session. This is code commit 4/4 of the batch (`346e97a`, `a59dbb5`, `df52b82`, current commit); this final commit intentionally triggers the single CI run for the batch. No production files or generated bindings changed.
- Exact next step: inspect every job on the new exact-head workflow, confirm W-23 Windows tests execute and PASS, fix any code-caused reds in the next four-commit batch, then continue Phase W. Open QUESTIONs: none.

### 2026-12-09 21:09 UTC state

- Parent/head: `71712ada7890072136f92326d99d7aafc4e4aa3c`; run `48405066064` (417) failed only the W-09 failed-thumbnail parser assertion on Linux + Windows. `backend/auth`, `backend/thumbnail` and `backend/media` passed in both native test steps. Generated bindings passed; Tests/frontend, Static, race, Android and Browser were still active at last poll; macOS/iOS/WebKit queued.
- Next-batch code commit 1/4 `[skip ci]`: extend `parseWritePathEvents` to handle unquoted slog `cache_dir=/path error_class=...` as the first whitespace-delimited value, while retaining `strconv.QuotedPrefix` for quoted paths containing spaces. Both W-09 default/custom failure events remain the regression coverage.
- Root cause: `strconv.QuotedPrefix` correctly handles quoted paths but returns an error for the unquoted path emitted by slog TextHandler when it contains no spaces; the previous fallback retained the entire remaining line, including `error_class`/`error_type`, in `cacheDir`. No production code change.
- Run `48405066064` exact-head evidence: Linux and Windows Wails failed the shared native cache/media step only at `TestWritePathHarnessFailedVideoThumbnailRemovesPartialFrameAndWorkspace` default/custom, due to the parser mismatch. W-23 updater/service steps were not reached; they remain unvalidated. No other failure observed in those native test logs.
- No local Go tests/build/gofmt available in this GitHub-only session. Current next batch count 1/4 after this correction; keep `[skip ci]` for commits 2-3 and let commit 4 trigger the only next run. Open QUESTIONs: none.
- Exact next step: continue the next open Phase W scenario as code commit 2/4 after reviewing remaining run-417 jobs, then inspect W-23 Windows execution in the next triggered run.

### 2026-12-09 21:13 UTC state

- Parent/head: `8ec93f050d9cca353ef446501eb39ec9feb3753d`; synced clean. Re-read latest REVIEW (21:11 UTC confirms `f03184f` answered the unquoted-cache-path parser finding; no additional parser test requested), DIRECTIVE (GO), START-HERE owner rules, AGENTS Commands/Verification and TESTING.md.
- W-15/W-16 code commit 2/4 `[skip ci]`: change simulated restart/default-selection transitions to invoke `loadDaemonCacheLocation`, the exact persisted-preference loader called by `daemon.Run`, instead of the lower-level datadir loader. Assert valid custom preference and removed preference produce no daemon startup warning; retain old-root preservation, new-root placement and cleanup assertions.
- Run 417 `48405066064` on `71712ad`: Linux + Windows Wails failed only W-09 failed-thumbnail path assertions; fixed by `f03184f` (code commit 1/4). Android, Static, Generated bindings passed; Tests/frontend, Browser and race remained active; macOS/iOS/WebKit were queued at last poll. W-23 Windows updater/service tests remain unvalidated until the next CI trigger.
- No local Go tests/build/gofmt available in this GitHub-only session. Current batch count 2/4 after this commit; next code commit 3/4 uses `[skip ci]`, commit 4/4 triggers the next workflow. Open QUESTIONs: none.
- Exact next step: continue W-17/W-18 or the next still-open Phase W scenario as code commit 3/4; then trigger the one scheduled CI run and confirm W-23 Windows tests execute and pass.

### 2026-12-09 21:18 UTC state

- Parent/head: `96617a8f8d93af74e9ec6981744944f5031f6936`; synced clean. Re-read latest REVIEW (21:11 UTC parser note answered by `f03184f`), DIRECTIVE (GO), START-HERE/README, AGENTS Commands/Verification and TESTING.md.
- W-18 code commit 4/4: replace the Windows skip in the selected-cache no-fallback test with a deterministic platform-specific failure fixture. POSIX still makes the selected base 0500; Windows places a regular-file sentinel at the expected `TDrive` child path (directory creation/open must fail). Both prove cache access fails closed, OS-default and OS-temp remain untouched, and preference/marker/sentinel remains unchanged.
- The Windows sentinel is intentionally described as an unusable/non-directory selected cache child, not a true ACL-based read-only volume. This exercises the no-fallback invariant without relying on Windows chmod semantics. W-18 remains P until exact-head Windows/Linux CI.
- Prior run 417 `48405066064` on `71712ad`: Linux + Windows native tests and Tests/frontend Go tests failed on old W-09 parser implementation; Static/Android/Browser/Bindings passed; targeted race still active; macOS/iOS/WebKit queued. `f03184f` fixes parser. W-23 still unvalidated because native-test failure prevented later Windows updater/service step.
- No local Go test/build/gofmt available in this GitHub-only session. This is code commit 4/4 after `f03184f` (1/4), `ee12a73` (2/4), `96617a8` (3/4); it intentionally triggers the next CI workflow. No production changes or generated bindings.
- Exact next step: inspect every job on the new exact-head workflow; confirm native tests are green and Windows reaches/passes `TestDefaultCacheDirUsesCentralCacheResolver` + `TestCreateTempWithFallbackUsesConfiguredCacheRoot` (W-23). Open QUESTIONs: none.

### 2026-12-09 21:21 UTC state

- Parent/head: `16d0b0c23c89daca291ff89dce0875eb9ac4a6dc`; run 419 `48407637262` remains in progress (Linux daemon/mount/folder-download tests, targeted race tests, frontend coverage, Android/Windows/Static/Browser/Bindings). Re-read latest REVIEW (21:11 UTC parser note accepted), DIRECTIVE (GO), START-HERE owner rules, AGENTS Commands/Verification and TESTING.md.
- W-20 code commit 2/4 `[skip ci]`: extend `TestWritePathHarnessCrashRestartCleansOnlyOwnedCacheTemps` with a directory whose name begins `tdrive-upload-` and a nested `foreign.keep` payload. After restart cleanup, assert the owned temporary files are removed but the owned-looking directory and nested file survive, alongside the existing unrelated root-level foreign file, marker and saved preference.
- Regression protected: cleanup must only unlink owned regular scratch files; a directory name that happens to share an owned temp prefix must not be recursively removed or traversed. Event accounting remains five owned temp-file events, and the delta categories now include two preserved `other` files.
- No local Go test/build/gofmt available in this GitHub-only session. Run 419 `48407637262` is still on the earlier batch head `dae2719`, so it does not include W-18 loader-error correction `16d0b0c` or this W-20 test. Current batch count 2/4 (`16d0b0c` 1/4, this commit 2/4); next code commit 3/4 `[skip ci]`, commit 4/4 triggers CI.
- Exact next step: continue W-21 logout cache-isolation tests or next Phase W item as code commit 3/4; then one CI trigger at commit 4/4 must validate W-18/W-20 and the W-23 Windows tests. Open QUESTIONs: none.


### 2026-12-09 21:20 UTC state

- Parent/head: `dae27196384a9d5162af8cdbc2c4b857365a0d88`; CI run 419 `48407637262` is in progress on that head. Re-read latest REVIEW (21:11 UTC accepts `f03184f` parser fix), DIRECTIVE (GO), START-HERE/README, AGENTS Commands/Verification and TESTING.md.
- Next-batch code commit 1/4 `[skip ci]`: correct W-18's Windows branch. A regular file at `base/TDrive` is rejected during `LoadCustomCacheLocation` itself with `configured cache directory is not a real directory`, whereas POSIX 0500 passes preference loading and fails at `CacheDir`. Assert the expected platform-specific rejection point, but require `CacheDir` failure, no fallback, and unchanged sentinel on both.
- Source audit: `LoadCustomCacheLocation` installs the explicit custom override before inspecting `base/TDrive`; on Windows the file sentinel triggers the non-directory error while preserving the override, so the subsequent cache call also remains fail-closed. No product behavior change is needed.
- Run 419 `48407637262` is the exact-head workflow on `dae2719`; at this state it is running with Linux native tests in progress, Windows Go setup, and frontend/Static/race/Android/Browser/Bindings jobs active; macOS/iOS/WebKit queued. No outcomes yet.
- No local Go test/build/gofmt available in this GitHub-only session. Current batch starts with this W-18 cross-platform assertion correction, code commit 1/4 `[skip ci]`; continue with commits 2-3 and commit 4 triggers the next CI run. Open QUESTIONs: none.
- Exact next step: continue W-19/W-20 or the next Phase W item as code commit 2/4, then trigger one workflow at commit 4/4 and verify W-23 Windows updater/service assertions execute and pass.



### 2026-12-09 21:16 UTC state

- Parent/head: `ee12a73cbbc6fe6d34a0fd8e7e3f7e95432a78ce`; synced clean. Re-read latest REVIEW (21:11 UTC confirms `f03184f` answers parser note and accepts it), DIRECTIVE (GO), START-HERE/README, AGENTS Commands/Verification and TESTING.md.
- W-17 code commit 3/4 `[skip ci]`: add `TestDaemonReplacementCacheVolumeFailsClosedWithoutWrites`. Save a valid path+marker preference, simulate a different volume mounted at the same path by replacing the marker, then exercise `loadDaemonCacheLocation` (same helper as daemon startup). Assert the warning identifies marker identity mismatch, `CustomCacheConfigured` stays true/fail-closed, `CacheDir` fails, no TDrive child/default cache/OS-temp/persistent-data changes occur, and neither the replacement marker nor saved preference bytes are overwritten.
- This supplements `TestDaemonMissingCustomCacheVolumeFailsClosedAndWarnsWithoutWrites` (missing mountpoint) and datadir-level marker-change tests, covering the daemon-facing replacement-volume identity case that path-exists checks alone would miss.
- Run 417 `48405066064` on `71712ad`: Static, Android, Browser and Generated bindings passed; Tests/frontend Go tests + Linux/Windows native cache tests failed on the old W-09 parser implementation; targeted race still active at last poll; macOS/iOS/WebKit queued. These failures predate `f03184f`; W-23 updater/service Windows tests still were not reached.
- No local Go test/build/gofmt available in this GitHub-only session. No production changes or generated bindings in this commit. Current code batch: `f03184f` (1/4), `ee12a73` (2/4), this W-17 replacement-volume regression (3/4); code commit 4/4 triggers the next CI run. Open QUESTIONs: none.
- Exact next step: continue W-18/W-19 or the next still-open Phase W item as code commit 4/4 (trigger CI), then inspect the run for W-07..W-23 and confirm Windows reaches and passes both W-23 updater/service tests.
















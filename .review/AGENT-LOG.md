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
- debug.SetMemoryLimit(effectiveLimit) is a Go-runtime soft heap target, not an OS-enforced ceiling. It 
...[29398 more characters cut]

## R1-CI correction submitted: 2026-12-08 16:12 UTC

Code commit: `0eb76fa594fe5f7a663f4b0612d7152d827d5449` (`fix: apply memory limits after backend initialization`).

Files changed:
- `internal/app/app.go`: moved the memory-limit application from before `core.New` to after successful engine construction. This prevents the configured Go soft limit from constraining database/core bootstrap.
- `backend/daemon/server.go`: applied the shared preference after successful `core.New`, consistent with GUI startup.
- `internal/app/auth_startup_test.go`: added `preserveGoMemoryLimit` to restore process-global runtime state after startup tests. A successful startup asserts that the limit is applied; a failed core construction asserts the limit remains unchanged.
- `frontend/src/ui/i18n/desktop-copy.test.ts`: reads the locale catalog through `Readonly<Record<string, string>>` to fix TS7053 at the memory-setting source-key lookup.

### Diagnosis and evidence

Run 48097039728 (head `a1da1cfc`) showed TypeScript TS7053 at line 68. It also showed a bare `FAIL TDrive/internal/app` in the race and Windows jobs, without a `--- FAIL` assertion or panic. The same verbose output includes the startup scenario `TestBackendConstructionFailureReleasesReadinessAndLock` logging an SQLite initialization failure, `unable to open database file: out of memory (14)`, after the GUI startup path had already applied the host-derived Go soft limit before `core.New`.

The CI output does not expose a definitive failing-test marker for the bare package failure, so I am not claiming that the log conclusively names the last failing test. The correction moves the process-wide cap beyond the bootstrap path and adds an assertion to the construction-failure test that the cap remains unchanged. The successful-startup test also asserts that the limit is applied. Both test paths restore the prior runtime limit at cleanup, avoiding cross-test leakage.

### Verification state at this checkpoint

Run 48102388719, triggered by code commit `0eb76fa594fe5f7a663f4b0612d7152d827d5449`: pending/in progress.
- Typecheck frontend: **success**.
- Lint frontend: **success**.
- Frontend coverage, Go tests, targeted race, generated bindings, browser contracts, static analysis, Android and desktop builds: still running or queued at this checkpoint; no PASS claimed.
- Local Go/Vitest/gofmt execution: BLOCKED in this GitHub-API-only session.
- No workflow was manually dispatched or rerun.

### Bug hunt R1-CI correction

| Case | Result |
|---|---|
| Missing memory preference | The loader still resolves Auto; startup application remains best-effort if the preference directory cannot be read. |
| Malformed preference | Existing Auto fallback and explanatory reason remain unchanged. |
| Successful GUI startup | Memory limit is applied after `core.New` succeeds; regression assertion checks a positive applied limit. |
| Failed GUI core initialization | Regression assertion checks the previous Go memory limit remains unchanged. |
| Successful daemon startup path | Source inspection confirms application is now after successful `core.New`; existing daemon helper test covers persistence/application, but full daemon lifecycle execution remains CI-dependent. |
| Runtime-state cleanup | Startup test helper captures and restores the prior Go memory limit. No startup test in this change runs in parallel. |
| Windows vs Unix | Only common startup ordering/test code changed; OS atomic preference replacement remains platform-specific and unchanged. Windows execution is covered by the pending CI matrix. |
| Long/Unicode paths and unmounted volumes | These cases are unaffected by the memory-setting relocation; Phase B cache notice tests and cache marker tests remain in the full suite. |

Repeat hunt after CI completes. If any job reports a code-caused failure, it becomes the next blocking item before further R1/R2 work.


## R1-CI follow-up batch: 2026-12-08 16:19 UTC

### Run 48102388719 results (head `0eb76fa594fe5f7a663f4b0612d7152d827d5449`)

Run was cancelled after later commits superseded this head. Completed job results:
- Tests and frontend build: **FAIL**. Typecheck and lint succeeded. Vitest had two failures:
  - `desktop-copy.test.ts`: German still used the English fallback for `Maximum: {maximum} MiB`.
  - `AppRoot.dom.test.ts`: the startup cache notice's Open Settings action did not update to the selected Hindi translation.
- Static and vulnerability analysis: **FAIL** because `internal/app/memory_limit.go:20` contained an unused `randomMemoryPreferenceSuffix` helper after the reviewer restored `os.CreateTemp`.
- Wails Windows: **FAIL** at `TestBackendConstructionFailureReleasesReadinessAndLock`.
- Browser frontend contracts: **success**.
- Android build: **success**.
- Generated bindings: **success**.
- Targeted race detector: **cancelled** by later workflow; its log had reached the same Go assertion failure before cancellation.
- Wails Linux, Wails macOS, WebKit media contracts, iOS and Windows Store: **cancelled** / not fully verified.

### Root cause and correction

The exact Go failing test is `TestBackendConstructionFailureReleasesReadinessAndLock`. The product startup change was not the cause of this assertion: the test's use of `debug.SetMemoryLimit(-1)` incorrectly expected the call to return `-1`. The API sets the runtime limit to the maximum when passed a negative value and returns the previous limit; the test fixture therefore sees `9223372036854775807` (MaxInt64) as the prior limit. The SQLite text `out of memory (14)` is the expected failed-open result for the fixture that deliberately creates a directory at the SQLite database path; it is not evidence that the memory cap was applied before `core.New`.

Corrections committed:
- `fd2cbf8b70d3f97af09777c7a6d4cabaec40abe9`: removed the unused memory-preference temp-name helper and its imports, resolving staticcheck U1000.
- `ec6214bbdc65f87e855b150acc1eefe6e8cc2c4f`: translated the maximum label as `Obergrenze: {maximum} MiB` (German) and `Bovengrens: {maximum} MiB` (Dutch). All 18 memory-limit source strings were scanned across the 24 JSON locale catalogs; those were the only two English fallback values found.
- `a885dac5acef2ef8503e65169097ceccfa07cab2`: made all cache-notice labels part of one `$derived.by` value keyed by `$desktopLocale`. The unavailable-folder message was already derived; direct `desktopText()` calls in buttons/headings were not reactive when the locale changed. The DOM test now checks the notice labels change with it.
- `3f4be8b80689c6fee06f1c1bd0078d0eed1b2104`: corrected the test to expect the MaxInt64 baseline after calling `debug.SetMemoryLimit(-1)`; narrowed the dismiss/Open Settings selectors to buttons inside `.cache-location-notice`.

### Workflow accounting and current validation

- Code commits after run 481023: `fd2cbf8` and `ec6214b` carried `[skip ci]`; `a885dac` accidentally omitted it and created run **48103826567**, which was cancelled when the corrected head triggered run **48104272784** on `3f4be8b`. This excess trigger is disclosed as a workflow-budget process error.
- Run 48104272784 is the current validation run. At 16:19 UTC it was pending/in progress: Tests/frontend, targeted race, static/vulnerability, generated bindings, Browser, Android and platform builds had started; WebKit, macOS Wails and iOS were queued. No result is claimed until job completion.
- No workflow was manually dispatched or rerun.
- Local Go/Vitest/gofmt execution remains BLOCKED in this GitHub-API-only session.

### Bug-hunt follow-up

| Case | Result |
|---|---|
| Locale change while notice is visible | All title/details/action/dismiss labels now derive from the active desktop locale, not a one-time string. The DOM test checks each label; execution pending run 48104272784. |
| Missing notice / no configured path | The notice rendering branch and Go fallback are unchanged; existing tests still cover normal no-notice startup. |
| Long or Unicode paths | Only labels were made reactive; the folder path remains an interpolation value and the Phase B path test remains in place. |
| Concurrent locale updates | The label object is a pure derived value from one locale snapshot; no mutable shared catalog state was added. |
| Windows vs Unix | The Go test correction changes only the runtime-limit assertion; the frontend fix is platform-independent. Run 48104272784's matrix is pending. |
| Unmounted volume | Recovery controls and marker validation behavior are untouched. |
| Repeat hunt | Pending completion of run 48104272784; fix any new code-caused failure before starting another R1/R2 item.


## R1-CI-2 interim checkpoint — 2026-12-08 16:29 UTC

Run **48104272784** is running on code head `3f4be8b80689c6fee06f1c1bd0078d0eed1b2104` (`test: assert restored runtime limit and scoped notice actions`). Completed jobs:
- Tests and frontend build: **success** (frontend typecheck, lint, coverage tests, frontend build, Go tests and `go vet` all passed).
- Targeted race detector: **success**; its log ends `ok TDrive/internal/app 48.459s`. The silent app-package exit did not reproduce on this head, but the run was not verbose and therefore does not identify the last test name.
- Wails Windows: **success**.
- Android build: **success**.
- Browser frontend contracts: **success**.
- Static and vulnerability analysis: **success**.
- Generated bindings: **success**.
- Linux Wails: in progress.
- macOS Wails, iOS, WebKit media contracts: queued.

No full-run conclusion is claimed yet. No workflow was manually dispatched or rerun.

### R1-CI-2 follow-up still required

The reviewer asked for two additional test-quality fixes:
1. Make `preserveGoMemoryLimit(t)` return the original runtime limit and restore it immediately after reading it; the successful-startup assertion must require the applied limit to be positive and lower than the captured value, and the failed-startup assertion must compare with that captured value (not hard-coded MaxInt64). This also allows the test to respect a pre-existing `GOMEMLIMIT`.
2. Local `go test -race -v -count=1 ./internal/app` cannot be run in this GitHub-API-only session. Therefore the next race workflow should expand `./internal/...` excluding `TDrive/internal/app`, run the remaining race packages normally, then run `go test -race -v -count=1 ./internal/app` separately for one diagnostic cycle.

The code scan across internal/app tests found no call to `Logout` or the direct `a.wails.Quit()` path. The only direct Wails quit remains in `internal/app/logout.go`; `App.quit()` in `services.go` checks for a nil Wails handle. The changed startup tests invoke `ServiceShutdown` and the nil-safe `a.quit()` path only. No source-level cause for the previously silent race exit is established; keep the verbose run to identify the final test if it recurs.

### Workflow accounting

The prior run 481042 is the one four-code-commit batch trigger on head `3f4be8b`; the intervening `4aa12456` and this checkpoint are Markdown-only log commits and do not count as code commits. Resume the four-code-commit budget from this run. Do not cancel the active run with a code push.

## R1-CI-2 follow-up implementation checkpoint — 2026-12-08 16:34 UTC

Code commits after run 481042:
- `cb651825c2be7e480db074165cebda068231ca0c`: `preserveGoMemoryLimit(t)` now returns the prior Go runtime limit and immediately restores it after reading; successful startup asserts `0 < applied < previous`; failed startup asserts the runtime limit equals the captured previous value. Added `TestPreserveGoMemoryLimitReturnsAndRestoresPreviousValue` for an existing 256 MiB setting. This avoids a MaxInt64 assumption and respects `GOMEMLIMIT`.
- `94a661daa5debbcd275f73194099b8395aa2d7a9`: race workflow now expands `./internal/...` excluding `TDrive/internal/app`, runs the remaining packages normally, then runs `go test -race -v -count=1 ./internal/app` once. This preserves the full package coverage while making a future silent process exit identify its final test. Local race execution is blocked because this session has GitHub API access only.

Workflow count since run 481042: two code-change commits; both carry `[skip ci]`. No workflow was triggered by them. The next code commit is number 3 and must carry `[skip ci]`; code commit 4 triggers one validation run.

### Run 48104272784 at this checkpoint

Head `3f4be8b80689c6fee06f1c1bd0078d0eed1b2104`. Green: Tests and frontend build (Go tests, go vet, frontend typecheck/lint/coverage/build), targeted race detector (including `TDrive/internal/app` = 48.459 s), Wails Linux, Wails Windows, Android, browser contracts, static/vulnerability analysis and generated bindings. Queued/not run: WebKit media contracts, Wails macOS, iOS. These three queued jobs are still open in GitHub; no overall run conclusion is claimed. No manual dispatch/rerun.

### R2 design checkpoint: aggregate media range cache

Source evidence:
- `backend/media/session.go`: `newSession` creates a new `blockCache` for every media session; video/audio use 64 MiB, images 8 MiB. Playback and the session thumbnail reader share that one per-session cache.
- `backend/media/cache.go`: existing block cache already has a mutex-protected LRU and a byte cap, but the cap is instance-local.
- `backend/media/service.go`: the Service owns the session server; every `Open` reaches `newSession`, while `Close` closes the whole server and every session. This is the natural single-account/process ownership boundary for an aggregate cache.
- Plan: give the Service one shared LRU cache with a single aggregate byte limit across every session; pass it via `SessionOptions` to playback and thumbnail RangeReaders. Keep the image session's no-read-ahead behavior. Avoid clearing a shared cache from an individual `Session.Close`; the Service/server shutdown owns its lifetime. Tests must open multiple sessions, force more bytes than the aggregate limit, verify LRU eviction across sessions, and confirm playback/thumb still share the same entry. The 64 MiB cap must also be accounted for in the memory budget in the next R2 integration step; do not claim that a per-service cap alone proves a whole-process memory budget.

### Bug-hunt cases prepared for the shared cache

- Session A/Session B concurrent cache puts and gets: cache's own mutex serializes residency changes; verify with `-race`.
- Session close while another session is using the shared cache: do not purge or invalidate the shared cache on individual close.
- Service close: all Sessions are closed before the shared cache is discarded with the Service.
- Video/audio and image sessions: one aggregate cap; image ReadAhead remains zero.
- Encrypted and protected sessions: reuse only immutable stored blocks; encrypted reads continue using their existing decryptors, and protected session restrictions remain unchanged.
- Long-lived/idle sessions: server idle sweep/CloseSession removes their session but does not need per-session cache deletion because aggregate LRU evicts by byte demand.
- Cross-account scope: Service is created per core engine/account, so caches are not shared across independent Service instances.
- Oversized single entry: retain existing `blockCache.put` rejection; a block larger than cap must not displace valid entries.
## R2 range-cache integration submitted — 2026-12-08 16:42 UTC

Code commit: `d682179c583f28a657a54661be5377cea55ba74f` (`feat: share and budget media range cache`). It is the fourth code-change commit since run 48104272784 and has triggered CI run **48108843535**.

### Changes
- `backend/memorylimit.Apply` now updates the process-wide budget to 70% of the effective memory limit as well as updating `debug.SetMemoryLimit`.
- Added `Budget.Reserve(ctx, bytes)`, `TryReserve`, `SetLimit`, `Limit`, `Used`, and idempotent `Reservation.Release`. Requests larger than the current limit fail immediately; waiting reservations wake on release or limit changes.
- Added tests for successful admission, release-once behavior, cancellation, impossible requests, limit increase/decrease, and concurrent peak usage / leak-free stress.
- `blockCache` can now use the process budget. Each resident block owns a reservation; LRU eviction, replacement, and service shutdown release it. A closed cache rejects late writes after shutdown.
- `Media Service` creates one 64 MiB aggregate LRU backed by `memorylimit.ProcessBudget`, passes it into every normal and raw-drive session, and clears it after closing the session server. Sessions still use their private 64/8 MiB cache when no shared cache is supplied (direct construction/tests). Image sessions keep read-ahead disabled.
- Added tests for cross-session LRU order, transient-work displacement, reservation release on clear, and sessions reusing one supplied cache.
- Hardened `Budget.TryReserve` / `Reserve` against unsigned underflow when the limit is lowered below current reservations. Added a regression test for blocking until usage falls under the new limit.
- Extended `TestApplySetsValidatedGoSoftMemoryLimit` to verify the 70% process budget tracks the effective setting and zero settings do not mutate either limit.

### Source audit / bug hunt
| Case | Result |
|---|---|
| Cross-session residency | One Service-owned `blockCache` is passed to normal and raw-drive `newSession`; 64 MiB cap and LRU now apply across sessions, not per session. |
| Playback + video thumbnails | Both readers still point at the Session's same RangeCache; no change to thumbnail reader semantics. |
| Image sessions | The image no-read-ahead setting remains 0; standalone Sessions without a Service cache retain the 8 MiB local cap. Service-owned sessions share the aggregate cap. |
| Budget pressure | Cache tries `TryReserve`; on denial it evicts its own LRU before retrying; if transient work still consumes capacity it declines to retain the block rather than exceeding the budget. |
| Lowered memory limit | Existing reservations may temporarily exceed the new limit; new `TryReserve` fails and waiters remain blocked until release. The explicit underflow test covers this. |
| Close / concurrent range reads | Server closes Sessions first; `clear` marks the shared cache closed and releases residents. Late cache puts after shutdown are rejected. `-race` is pending CI. |
| Cross-account scope | The cache is owned by a Media Service / Core engine, not package-global; the package-global object is only the process budget. |
| Oversized block | The existing oversize-before-lock guard remains, so an oversized replacement cannot evict a valid cached entry. Existing regression test remains. |
| Lock order | Cache operations may enter the budget lock while holding the cache lock. The budget has no callback or path back into the cache, so no reverse lock acquisition was introduced. |

Local Go/gofmt tests are not available in this GitHub-API-only session. Do not claim execution outside CI.

### Run 48108843535 at 16:42 UTC
- Head: `d682179c583f28a657a54661be5377cea55ba74f`.
- Jobs currently in progress: Generated bindings, Android, targeted race, static/vulnerability analysis, Windows Wails, Tests/frontend, Linux Wails, Browser contracts.
- Queued: macOS Wails, iOS, WebKit media contracts.
- No completed failure reported at this poll; no job is counted PASS until it finishes. No manual dispatch or rerun.

### Workflow accounting
- Code commits since run 481042: #1 `cb651825`, #2 `94a661da`, #3 `2a0f03c1`, #4 `d682179c` (triggered run 48108843535). Markdown-only agent-log commits do not count.
- No PR comments were posted; reviewer communication remains in this append-only file.

## CI closeout and R2 thumbnail admission — 2026-12-08 17:09 UTC

### Run 48111887705 (tested head `b458d1c9cab80fa6ca95e105155890758414f074`) — completed cancelled

| Job | Conclusion | Verified detail |
|---|---|---|
| Tests and frontend build (147639050222) | **failure** | `backend/media/remux/stream.go` treated `Plan.Bytes` as an integer, but it is a `Range` struct. It also reported missing `errors` import in `fmp4_test.go`. |
| Static and vulnerability analysis (147639050190) | **failure** | Same compile errors, including the fMP4 test import. |
| Targeted race detector (147639050246) | **failure** | Same `Plan.Bytes` compile errors; this was not the earlier silent app-package exit. |
| Wails Linux (147639050041) | **failure** | Same `Plan.Bytes` compile errors. |
| Wails Windows (147639050323) | **failure** | Same `Plan.Bytes` compile errors. |
| Android (147639050632) | **failure** | Also reported NDK `runtime/cgo/gcc_android.c: android/log.h: No such file or directory`; no evidence yet whether this is runner NDK setup or a reproducible source/toolchain issue. |
| Browser contracts, WebKit, Generated bindings, iOS, macOS Wails, Windows Store | **cancelled** | No PASS claimed. The run was superseded by subsequent commits. |

Compile corrections landed after the tested head:
- `a2456eb34bcdac563e79118864da41b2fbeb2cda`: introduced checked `segmentRangeBytes(Range)` handling rather than comparing/converting a `Range` struct directly.
- `8df0de20924b9f0652018dc649734f7e5ca9e266`: added the missing `errors` test import in `fmp4_test.go`.
- `9853ad821d5f1a8b95b5b909720cbf6552af9f25`: added the missing `errors` test import in `stream_test.go`.

### Run 48113402929 (head `f4bd3117a84c8126f5497ba2404372dd9ba884ac`) — cancelled

This short follow-up added a process-budget reservation for Telegram download buffers plus tests. It was superseded by the next CI-triggering code head; no job result from this run is counted as PASS.

### New R2 thumbnail admission commit

Code commit `0d0b824c9f0fedbe3338f692518670d465c660e8` (`feat: reserve memory before native and portable thumbnail decoding`) triggered run **48114686186**.

Changes:
- `thumbnail.Generate` now shares `reservePixelSurface` and retains a reservation through decode/render/encode. A private `generateDecoded` helper is used by callers that already own that reservation, preventing double-accounting.
- `GenerateLocal` now reserves the compressed source snapshot (including a possible JNI-owned copy) before `ReadAll`, and validates that the source length stayed stable during the read.
- Native file and byte paths probe dimensions before allocation. Apple uses ImageIO metadata only; Android uses `BitmapFactory.Options.inJustDecodeBounds` through a new JNI `dimensions` method. Both then reserve the estimated RGBA surface before the sampled native decode. Unsupported native probes fall back to Go `DecodeConfig`; non-native/!cgo builds have stubs.
- Portable decoding retains its platform-specific pixel ceiling and uses `generateDecoded` under the caller-owned reservation.
- Added tests for refusal when the pixel budget cannot fit and for the existing 25 MP Apple sampled path under an explicit budget.

Source audit:
- Successful named-file native sampling holds only the pixel reservation; it does not copy the compressed file into Go memory.
- Reader-backed and native-byte paths hold a reservation for two compressed copies before reading or JNI copying, plus a separate pixel reservation before decoder entry.
- Reservations are deferred/released on all successful and error returns; the original reader position is restored.
- Android JNI-not-ready return code falls back to Go metadata/decode rather than treating the source as malformed.
- No native bitmap is allocated by the metadata probe itself.
- Local Go/gofmt/Android/Apple builds remain unavailable in this GitHub-API-only session; run 48114686186 is the validation source.

### Current CI state — run 48114686186

Triggered by code head `0d0b824c9f0fedbe3338f692518670d465c660e8`. At 17:09 UTC:
- In progress: Tests/frontend, Browser contracts, Static/vulnerability analysis, Android, Targeted race, Linux Wails, Windows Wails, Generated bindings.
- Queued: WebKit media contracts, macOS Wails, iOS.
- No completed result is claimed yet. Do not push another code change until this run completes unless a confirmed code-caused failure requires correction.

## R1-CI-3 synctest audit and current CI blocker — 2026-12-08T17:28:22.337Z

### Current tested head and CI

Run 48117569582 is testing code head `267fbdfc7881be2948e453be853e6e6387c19d4f` (`fix: isolate memory budgets used by synctest tests`).
- Generated bindings: **success**.
- Static and vulnerability analysis: **failure**. Exact analyzer finding: `backend/services/file/upload_single.go:166:6: func reservePhotoSnapshot is unused (U1000)`. `uploadSingleWithObserver` now calls the injected `reservePhotoSnapshotWithBudget` path through `photoSnapshotBudgetForUploads`; the old process-budget wrapper has no production or test callers. Remove only that dead wrapper as the R1-CI-3 correction.
- At this poll the following were still in progress: Tests/frontend, targeted race, Wails Linux, Wails Windows, Android, Browser contracts.
- Queued: macOS Wails, iOS and WebKit. No conclusion is claimed for jobs that have not finished.

### Synctest isolation audit (reviewer request)

I scanned the `_test.go` files under `internal/app` and `backend/services/file` for `synctest.Test`, `ProcessBudget()`, `SetLimit()` and `NewBudget()`, then inspected the matching tests and their code paths.

- `internal/app/auth_startup_test.go`: its four synctest tests are only readiness publication/failure/cancel/shutdown tests. None calls `ServiceStartup`, `applyMemoryLimitPreference` or a path which reserves from `ProcessBudget`. The three startup/memory preference tests that call `ServiceStartup` are outside synctest.
- `backend/services/file/upload_concurrency_test.go`: all five synctest tests upload `.txt` files (and one `hidden.txt` body); they do not enter the optional photo snapshot branch.
- `backend/services/file/upload_control_test.go`: three synctest tests use text files. The one import test creates `.jpg` files and now injects `memorylimit.NewBudget(1 << 20)` from inside the synctest bubble via `svc.photoSnapshotBudget`.
- `backend/services/file/backup_rendition_worker_test.go`: its synctest test uses the worker's own local rendition-byte reservation (`w.reserve`), not `memorylimit.ProcessBudget`.
- `backend/services/file/upload_memory_budget_test.go` and `preview_memory_budget_test.go`: use standalone `memorylimit.NewBudget` instances outside synctest; neither changes the process singleton.
- The production photo snapshot path selects `s.photoSnapshotBudget` when injected, otherwise `memorylimit.ProcessBudget`. No other synctest call path found in the two required packages reaches the process singleton's blocking `Reserve`/notification path.
- `memorylimit.Budget` now uses `sync.Cond`. Its comment explicitly warns that a budget/waiter/signaller used in a synctest bubble must be created and signalled inside that same bubble; it no longer claims cross-bubble signalling is safe. The dedicated `TestBudgetWaiterWakesInsideSynctestBubble` creates its budget inside the bubble and releases it there.

The original fatal finding in run 48114686186 was `fatal error: close of synctest channel from outside bubble` in the process-budget notification path during `TestReservePhotoSnapshotWaitsForBudgetAndReleases`. The test and upload code are now isolated from `ProcessBudget`, and the current race/Go test result is still pending. Do not claim the earlier silent `internal/app` exit is fixed until this run reports its race result.

### Next corrective action

Remove the unused `reservePhotoSnapshot` wrapper only. Keep the injectable helper, its production fallback to `ProcessBudget`, and the tests. No further R2 feature work until Linux and Windows are green.
## R1-CI-3 verification and RAM-budget scope inventory — 2026-12-08T17:34:46.849Z

### Run 48117569582 (tested head `267fbdfc7881be2948e453be853e6e6387c19d4f`)

| Job | Result |
|---|---|
| Tests and frontend build | **success** — frontend typecheck, lint, coverage, build, Go tests and Go vet all passed |
| Targeted race detector | **success** — verbose `go test -race` includes `ok TDrive/internal/app 27.399s`; `TestUploadResultTracksFailedSelectionIndexes` and the subsequent tests all passed, so the former silent exit did not recur |
| Wails Linux/amd64 | **success** — AppImage package and smoke test completed |
| Wails Windows/amd64 | **success** — Wails app, Windows package and installer completed |
| Android arm64 | **success** |
| Browser frontend contracts | **success** |
| Generated bindings | **success** |
| Static and vulnerability analysis | **failure** — only reported issue was `backend/services/file/upload_single.go:166:6: func reservePhotoSnapshot is unused (U1000)` |
| macOS Wails, iOS, WebKit | **queued / not run at this poll** — no result claimed |

Code correction already on the branch: `b22ab22739da264521a31727773c7faa3af94886` removes the dead `reservePhotoSnapshot` wrapper. Production still uses `photoSnapshotBudgetForUploads()` and `reservePhotoSnapshotWithBudget`; the service falls back to `memorylimit.ProcessBudget()` unless a test injects an isolated budget. This is code commit #1 since run 48117569582 and carries `[skip ci]`; it is not yet CI-verified. Do not claim staticcheck is green until a later run includes this head.

### Budget-change inventory for the owner

| Change | What it protects against | Current scope / limitation |
|---|---|---|
| `memorylimit.Budget` + `debug.SetMemoryLimit` | Shared process-level admission for TDrive-managed work; applies a 70% transient reservation ceiling of the validated effective memory setting while setting Go's soft heap target. | Go soft limit is not an OS hard cap. WebView, mpv, native decoders and allocations that bypass admission remain outside it. |
| Per-Service 64 MiB aggregate media range LRU | Stops 64 MiB per-session caches multiplying across many playback/image/raw-drive sessions; evictions release resident-entry reservations. | The fetch path still allocates its range buffer in `fetchSpan` before `blockCache.put` attempts the reservation. In-flight range buffers are therefore not currently pre-admitted. |
| Direct image viewer / external image surface reservation | Estimates decoded surface as width × height × 4 before direct display. The ordinary image viewer falls back to the bounded 1600 px JPEG preview when direct admission fails; session close releases the reservation. | External image sessions fail closed on admission failure rather than using the image-viewer fallback. Native WebView decoder memory remains an estimate, not a hard cap. |
| Thumbnail decode reservations | Reserves source pixel surfaces before portable or native decode, and reserves compressed-source copies before `ReadAll`/JNI copies in `GenerateLocal`. | Native decoder internals are estimated from metadata; OS/native memory remains outside the Go hard-control boundary. |
| fMP4 segment size + budget reservations | Rejects invalid/oversized source ranges and caps encoded HLS segment output at 64 MiB; retains reservations through HTTP response writing. | Source and output are both live during muxing, but `mediaSegmentBudgeted` currently reserves only the difference when estimated output exceeds `sourceBytes`, rather than charging source + output. This undercounts the simultaneous working set and needs correction if this work remains. |
| Telegram download block/stream buffer reservations | Reserves each 1 MiB download buffer before allocating it; concurrent workers contend on the same budget and release after streaming. | Upload-side Telegram part buffers are not yet explicitly reserved. |
| Optional photo upload snapshot | Reserves a known-size immutable photo copy (up to 30 MiB) before `io.ReadAll`; skips the optional snapshot if it can never fit, retaining streaming upload behavior. | It only guards this optional derivative snapshot, not all upload multipart/network buffers. |
| PreviewFile overlapping working-set reservation | Admits an estimate for ciphertext, plaintext, base64 and buffer-growth overlap before downloading; optional preview fails with the existing size feedback if the reservation cannot fit. | It is deliberately non-blocking; conservative estimate can reject some otherwise valid previews. |

### Additional R2 bug-hunt findings (not patched yet)

1. **Media range fetch admission occurs after allocation.** `RangeReader.fetchSpan` creates `buf := make([]byte, limit)`; only later does `run` call `cache.put`, where the cache reservation is attempted. Each session owns a RangeReader and its own bounded flight slots, so in-flight buffers can still multiply across sessions before their bytes enter the aggregate LRU. A complete pre-allocation guard would reserve at flight start and transfer/retain the reservation through the read/copy lifetime; a refusal should stop the remote fetch before `make`.
2. **fMP4 source/output peak is under-accounted.** `Stream.SegmentBudgeted` reserves the source range before `File.Samples`; the returned frame payloads stay live while `limitedSegmentBuffer.Grow(estimatedBytes)` allocates the encoded output. `mediaSegmentBudgeted` currently reserves `max(sourceBytes, estimatedBytes)` in total, not their sum. Correct accounting must include both simultaneously-live working sets and release both after the HLS write.

Other checked edges: `segmentRangeBytes` rejects negative, empty, reversed and over-cap source ranges; cache eviction remains LRU across session-keyed blocks; cache clear rejects late writes; image fallback and session release have tests; photo-snapshot and download reservations have isolated tests. `internal/app` and the specified file-service synctest paths were inspected in the preceding audit. No memory-limit budget is passed into those bubbles except the explicitly injected `NewBudget` inside the JPEG import test. Windows/Linux paths and unmounted-drive handling were not changed by these memory-only call sites; the Windows and Linux CI jobs passed.

### Scope decision requested from the owner

The requested R1-CI-3 gate is green on Linux and Windows (and the internal/app race job passes), while staticcheck is red only on the tested parent and its one-line dead-wrapper correction is now in the branch. Before adding more RAM-guard code, the owner should decide which of the listed protections should remain in this custom-cache-location PR versus move to a dedicated memory-budget PR. If the budget work stays here, the two additional source/output accounting findings above should be fixed and tested before calling R2 complete.

## R1-CI-3 Linux/Windows closeout and budget scope inventory — 2026-12-08 17:34 UTC

### Run 48117569582 (tested head `267fbdfc7881be2948e453be853e6e6387c19d4f`)

| Job | Result | Notes |
|---|---|---|
| Tests and frontend build | **success** | Go suite, frontend checks/build and vet all completed. |
| Targeted race detector | **success** | Full configured race package set, including verbose `internal/app`, passed. This is the first green race run after the synctest fatal. |
| Wails Linux | **success** | Native tests, CLI, Wails app and AppImage smoke/package completed. |
| Wails Windows | **success** | Native tests, CLI and installer/package steps completed. |
| Android build | **success** | - |
| Browser frontend contracts | **success** | Production browser contracts and WebKit gallery tests completed. |
| Generated bindings | **success** | - |
| Static and vulnerability analysis | **failure** | Staticcheck only: `backend/services/file/upload_single.go:166:6: func reservePhotoSnapshot is unused (U1000)`. |
| Wails macOS, iOS, standalone WebKit media contracts | **queued** | No result claimed; runner availability still pending. |

### Staticcheck correction already present on current branch

Current PR head is `b22ab22739da264521a31727773c7faa3af94886`, parent `92403f8e42329c80a8a28d637977b7cb620d1dd3`. Commit `b22ab227` (`fix: remove unused photo snapshot reservation wrapper [skip ci]`) removes the exact unused wrapper. Verified current `backend/services/file/upload_single.go` no longer defines `reservePhotoSnapshot`; production retains `reservePhotoSnapshotWithBudget` and `photoSnapshotBudgetForUploads` with the ProcessBudget fallback. Thus the sole staticcheck failure in run 481175 is on an older head and the current branch has the exact fix. No new CI has yet tested that change, owing to the four-code-commit cadence; it remains the first code commit after run 481175.

### Synctest result and audit

- The original process-global notifier fatal is no longer reproduced by the run's tests/frontend, race, Linux or Windows results.
- The only upload synctest path with photo files injects a `NewBudget` created inside the bubble into the Service's `photoSnapshotBudget` test seam.
- The test-only `TestBudgetWaiterWakesInsideSynctestBubble` creates its own budget, waiter and release inside one synctest bubble.
- The remaining `internal/app` synctest tests only exercise readiness and shutdown and do not call `ServiceStartup`, memory preference application, or a backend media service.
- File-upload concurrency synctests use text sources; backup-rendition synctest uses the worker's own local rendition budget. No other synctest use of `ProcessBudget`/global `SetLimit` remains in the scanned `internal/app` and `backend/services/file` test paths.
- Keep the truthful `sync.Cond` comment: its waiters/signallers must remain inside the same synctest bubble; do not signal a bubble-owned Budget from test cleanup/outside.

### Budget/memory additions for owner decision (no new work until CI green)

These additions were made during R2 and need an owner decision on whether they remain in this custom-cache-location PR or move to a dedicated memory-management PR:

1. **Process-wide admission budget (70% of the configured effective limit):** provides blocking/cancellable reservations, non-blocking reservations, and idempotent release. It is intended to bound TDrive-managed transient working sets independently of the Go runtime soft heap target.
2. **Aggregate media range cache (64 MiB LRU per media Service):** shares block residency across sessions instead of multiplying a 64 MiB cache per video/audio session; cache entries hold budget reservations and release them on LRU eviction/service close.
3. **Direct-image / preview pixel reservation:** charges a conservative four bytes per source pixel before original decode. When a direct image cannot fit the remaining budget, the viewer may receive a bounded JPEG preview with its own decoded-surface reservation; the session releases the reservation on close.
4. **Thumbnail source and pixel reservations:** bounds compressed source snapshots (including a potential JNI copy) and the RGBA working surface before Go, ImageIO or BitmapFactory decode/sampling. Metadata-only probes preserve native HEIC/HEIF support without allocating the pixel bitmap before admission.
5. **fMP4 remux segment bound:** caps source cluster ingestion and encoded segment output, reserving source/output working memory and keeping the reservation alive through HTTP write so the muxer cannot grow unbounded buffers.
6. **Photo upload snapshot reservation:** reserves the immutable photo-byte snapshot used by upload and native derivative generation; prevents source mutation between upload and derivative creation while bounding that additional in-memory copy.
7. **Download and preview buffer reservations:** reserves bounded download/preview working sets before materialization so large file/preview transfers do not bypass the same process admission budget.

The budget additions protect against per-session cache multiplication, full-resolution image/thumbnail decode spikes, large remux buffers, photo snapshot duplication, and download/preview working-set spikes. They do not control external memory owned by WebView, mpv or native codecs; the Go runtime soft memory limit is also not a hard cap on process RSS.

### Current gate and scope

Linux, Windows, main Go/frontend tests and race are green. Do not add another feature or expand memory-management scope. The staticcheck wrapper correction is present but still needs a CI run on current head; macOS/iOS/WebKit are queued. The owner can decide whether to retain the 7 memory-budget changes here or split them after the next current-head validation.


### QUESTION — owner scope decision (2026-12-08T17:35:32.946Z)

The R1-CI-3 gate is green for Go tests/vet, the verbose internal/app race test, Linux Wails, Windows Wails, Android, bindings and browser contracts on run 48117569582; the only completed failure is staticcheck U1000 on the tested parent. The unused wrapper is removed in code commit `b22ab22739da264521a31727773c7faa3af94886`, which has not yet been validated by CI. macOS Wails, iOS and WebKit remain queued.

R2 now extends this custom-cache-location PR into a process-wide RAM-budget feature (cache, image/thumbnail decode, fMP4, download buffers, preview working sets and optional photo snapshots). The owner requested an inventory before deciding whether those changes stay here or move to a dedicated PR. Two further issues remain if R2 stays: range fetch buffers allocate before reservation, and fMP4 source/output allocations are not charged as simultaneous working sets.

**Please decide:** keep the RAM-budget work in PR #2 and let me fix those two gaps, or stop R2 here and prepare a proposal to move the budget feature to its own PR. No branch surgery or PR retargeting will be performed by the agent.


## Phase B CI closeout and R2 gap work — 2026-12-08

### Prior workflow closeout
- Run 48035496248 (head 74c636da): iOS build and standalone WebKit media contracts both completed **cancelled**; Wails macOS, Linux, Windows, race, tests/frontend, static/vulnerability, bindings, browser contracts and Android succeeded. Windows Store sideload was skipped.
- Run 48117569582 (tested head 267fbdfc): succeeded on Tests/frontend, Targeted race, Wails Linux, Wails Windows, Generated bindings, Browser frontend contracts and Android. Static/vulnerability failed only with staticcheck U1000 for the now-removed `reservePhotoSnapshot` wrapper on that tested head. Wails macOS, iOS and WebKit media contracts completed **cancelled**; Windows Store sideload was skipped.
- The removal of the unused wrapper is present after the tested head. This next code commit intentionally triggers CI as required by the current directive, validating that correction together with the R2 accounting fixes. No manual dispatch or rerun was issued.

## Phase R2: pre-admission range memory and simultaneous fMP4 working sets

- `RangeReader.fetchSpan` now reserves the complete fetch buffer before allocating it. An impossible request returns before the Telegram range call; a request blocked by transient work waits cancellably.
- The aggregate block cache now supports read leases. A cache entry evicted while a reader is copying keeps its reservation until the final lease is released. Flight waiters are pinned when the result is published; cancelled waiters release their own pin. When an entry cannot be retained, the flight keeps the reservation through all waiter copies.
- LRU cache entries are still evicted to admit active range buffers. A cancelled budget wait does not issue a remote fetch or leak a reservation.
- fMP4 remux now reserves the entire estimated encoded output separately from the source cluster reservation. Both charges remain live through segment creation and the HLS HTTP write; the existing `handleHLS` defers `EncodedSegment.Release` until after `writeHLS` returns.
- Regression tests added for impossible pre-allocation admission, LRU handoff, cancellable budget waiting, cache-entry lease lifetime, and fMP4 source-plus-output accounting. The fMP4 test rejects a budget that could fit `max(source, output)` but not their sum, then checks exact-sum success and full release.

### Bug hunt R2
| Case | Result |
|---|---|
| Empty, nil and cache-disabled configurations | Nil cache methods remain safe and intentionally skip ProcessBudget admission only when no budgeted cache was supplied; normal media Service construction supplies the aggregate budgeted cache. |
| Oversized fetch / low limit | Reservation is rejected before `make` and before `ReadDocumentRange`; a regression test asserts zero remote calls and zero leaked bytes. |
| Concurrent readers of one flight | Waiter references are counted under `RangeReader.mu`; publication pins one cache-entry read per live waiter, and each successful/cancelled waiter releases exactly one. |
| Eviction during a read | Eviction removes the entry from LRU but defers reservation release until the active read lease releases. A regression test covers clear/evict plus idempotent release. |
| Cancel while waiting | Context cancellation wakes the budget wait; no remote request is made and the pre-existing reservation remains unchanged. Regression test added. |
| LRU pressure from transient work | Range-buffer admission evicts old cache entries first. Existing cache tests for transient-work eviction are preserved by retrying reservation after each LRU eviction. |
| Fetch errors / reader shutdown | Failed network attempts release the transient reservation; uncached completed flights retain it until all live waiters release. Session cancellation propagates through the flight context. |
| fMP4 admission failure | Source reservation is released on output-reservation refusal by the existing failure defer; output buffer allocation occurs only after the separate reservation succeeds. |
| fMP4 write lifetime | `handleHLS` keeps `EncodedSegment` alive until `writeHLS` completes, then releases both charges. |
| Windows/Unix and RTL/long paths | No platform-specific path or localization code changed in this item. |

### Verification limits
- Local Go/Vitest execution remains BLOCKED: this runtime has Go 1.23.2 while the repository requires Go 1.26.11; a GitHub remote lookup also failed because DNS resolution is unavailable. I have not claimed these new tests passed.
- Static source review was performed for touched call sites and reservation ownership. CI on the pushed code commit is the required compile/test gate.


## CI closeout — run 48127747911 (HEAD f46e67662d89e85fb41e156693624a6a10ddec34)

- Tests and frontend build: **success** (Go tests, frontend checks/build, and Go vet).
- Targeted race detector: **success**. The workflow explicitly ran `go test -race -v -count=1 ./internal/app`; this reviewer-requested diagnostic passed.
- Static/vulnerability analysis, generated bindings, browser frontend contracts, Android, Linux Wails/AppImage smoke test, and Windows Wails: **success**.
- Wails macOS/arm64, iOS simulator/device, and WebKit media contracts: **cancelled — not run to completion**. Windows Store sideload: **skipped**. No executed validation job failed; overall workflow conclusion is failure because the platform jobs were cancelled. No rerun or manual dispatch was issued.

## R2 follow-up — correct range-reader regression test (validation pending)

- The prior `TestRangeReaderCancellationWhileWaitingForBudgetDoesNotFetch` cancelled the caller context before calling `ReadStoredAt`, so it only tested immediate pre-cancellation and did **not** prove cancellation of a shared fetch blocked on budget admission.
- The corrected test holds the entire aggregate budget with an external reservation, starts a reader-owned fetch with a live caller context, waits for `PeakInFlight`, proves the operation remains blocked and issues no remote range calls while capacity is unavailable, then cancels the reader context and checks that the waiter returns `context.Canceled` without a fetch or reservation leak.
- The test that observes a foreground waiter joining a background flight now retains the returned `blockLease` until after comparing its bytes. The bytes-returning `block()` helper (which released the lease before the caller finished observing the data) is removed.
- This patch is not marked DONE yet: the repository requires Go 1.26.11 while the local runtime is Go 1.23.2; this correction awaits the next scheduled CI batch under the four-code-commit cadence.


## CI closeout — run 48134016311 (HEAD 2ac18abac725c61e18b6cb1064c63bad46985b2e)

- Tests and frontend build: **success** (frontend typecheck, lint, coverage tests/build, Go tests and Go vet).
- Targeted race detector: **success**, including the explicit verbose `./internal/app` race test.
- Static/vulnerability analysis, generated bindings, browser frontend contracts, WebKit media contracts, iOS simulator/device build, Android, Wails Linux and Wails Windows: **success**.
- Wails macOS/arm64: **cancelled — not run to completion**. Windows Store sideload package: **skipped**. No executed job failed; overall workflow conclusion is failure solely because the macOS job was cancelled. No rerun or manual dispatch was issued.
- The corrected R2 range-reader cancellation and lease-lifetime regression tests in `2ac18aba` passed the Go test suite and targeted race job.
- Cadence correction: `2ac18aba` did not contain the required `[skip ci]` marker for the first code commit after run 305, so GitHub started run 307 earlier than intended. This deviation is recorded; future code commits follow the four-code-commit cadence.

## Phase A F4 — pin mounted-write staging to the selected cache volume (in progress)

- The active writer already resolves its staging path under `datadir.CacheDir()`, but `mountscratch.NewStore` previously retained only the absolute pathname. Active `CreateExclusive`, `Open`, `Lstat`, and `Remove` calls then used path-based OS operations. If a removable cache volume was unmounted after writer construction, the same mount-point path could resolve to the underlying filesystem.
- The in-progress fix adds `datadir.OpenCacheDir()`: it validates the selected volume, opens the cache directory as an `os.Root`, and rechecks that the path still identifies the opened directory. The writer borrows this parent root during adapter construction; `mountscratch.Store` opens and owns the `mount-staging/<driveID>` child root using root-relative operations.
- Active staging creation, open, stat and removal now go through the pinned child root. The returned staged path remains an absolute display/recovery path; it is not used for active I/O. Legacy staging roots retain their existing guarded compatibility path.
- `Coordinator.Close` now drains admitted writes before closing a closeable staging store. This keeps the root handle valid through staged-file operations and releases it after orderly unmount.
- Regression tests added for cache-root replacement, staging-root replacement, symlinked staging components, and coordinator close releasing its pinned staging descriptor. These tests are authored but not yet run: the local toolchain is Go 1.23.2 while the repository requires Go 1.26.11.
- This is a cache-volume path/lifecycle correction for F4, not a new RAM-budget feature. The reviewer’s RAM-budget HOLD remains in force; no budget code or call sites were added. The present commit is code commit 1 after run 307 and therefore carries `[skip ci]`.


### F4 root-path identity check follow-up (in progress)

- A second boundary exists during writer construction: the cache parent descriptor can still refer to the selected volume while the absolute staging display path has already been replaced. The pinned store now compares the newly opened child-root identity with the path used for journal/recovery metadata and refuses construction if they differ.
- Added `TestNewStoreRejectsDisplayPathReplacedDuringConstruction`; this covers the interval between opening the cache parent and opening the child staging root. The F4 tests remain pending the next scheduled CI batch.
- This is code commit 2 after run 307 and carries `[skip ci]`.

### Bug hunt F4 — pinned mounted staging root (source review; CI pending)

| Edge / interaction | Result |
|---|---|
| Empty root / invalid config | Existing TestNewStoreValidatesConfiguration covers empty config, missing root and nonpositive quota; pinned config additionally rejects missing RootRelative and a relative path escape. |
| Missing or unmounted custom volume | OpenCacheDir runs CacheDir and ValidateCacheVolume, then opens and identity-checks the cache directory. The pinned child store fails closed if its descriptor is closed; it does not fall back to the old absolute path. |
| Path replaced after cache root is opened | TestOpenCacheDirKeepsSelectedVolumeDescriptorAfterPathReplacement plus TestDiskStagingStoreKeepsWritesOnOpenedRootAfterPathReplacement; active Stage/Open/Remove remain on the original opened volume. |
| Staging path replaced during child-root construction | TestNewStoreRejectsDisplayPathReplacedDuringConstruction compares the opened child root with the visible path and rejects a mismatch. |
| Symlinked staging component | TestNewStoreRejectsSymlinkedRootComponent rejects a symlink in the relative child path before creating anything under its target. |
| Unicode / long path | TestPinnedStoreSupportsUnicodeLongPathsAndConcurrentOperations exercises a Unicode multi-component root, long repeated components, and Unicode child names. |
| Concurrent calls | The same test starts 24 independent creates against one pinned root; Root descriptor operations are protected by the Store RW lock while file handles remain independently owned by each caller. |
| Close / unmount lifecycle | TestCoordinatorCloseReleasesPinnedStagingRoot asserts the coordinator drains and closes the staging descriptor, and later store operations return mountscratch.ErrClosed. Controller Stop drains writes before detach/close; logout holds the lifecycle gate and calls the close path before cache cleanup. |
| Windows vs Unix | Root-relative operations are platform-neutral. Rename-based path-replacement tests skip Windows because rename semantics differ with open directory handles; Windows compilation and actual removable-volume behavior remain for the CI/device matrix. |
| Legacy recovery | Existing TestDiskStagingStoreRecoversAndRemovesLegacyStagedFiles and TestDiskStagingStoreRejectsSymlinkedLegacyStageFile still cover read/remove-only prior roots. Active new writes use the pinned root. |
| Other mountscratch caller | Repository-wide grep finds only backend/mountwrite/staging.go and backend/mountdav/resume.go as production constructors. The latter remains path-only under a private os.MkdirTemp root and is cleaned by Server.Stop; new optional pinning is not forced onto it. |
| Cache switch / logout interaction | Settings changes only persist the preference for next restart; they do not delete the old root while services are live. Full logout goes through runWithClosedMountForLogout, which closes/drains the mount before auth.ClearUserData; that function best-effort cleans current cache locations and pending previous roots after the persistent mount-write journal is removed. |

- TestPinnedStoreSupportsUnicodeLongPathsAndConcurrentOperations was added in the third code commit after run 307. It is authored but not locally executed: local Go is 1.23.2 while the repository requires 1.26.11.
- Source grep of all mountscratch.NewStore, scratch.CreateExclusive/Open/Lstat/Remove, OpenCacheDir, and runWithClosedMountForLogout callers found no additional production consumers that need the new close lifecycle.
- F4 test assertions are designed to fail against the old path-only implementation: after renaming the selected root, path-based create/open/remove would resolve against the replacement path rather than the original descriptor. The constructor mismatch test also fails if the visible recovery path no longer names the opened root.
- No changes to RAM-budget code, reservations, call sites or UI were made. Reviewer RAM-budget HOLD remains in force.

## F4 implementation progress — 2026-12-08

- Code commit 1: ee03d361a28b86fa405d6c3a2a8a859e4901bd10 — pin the cache directory and per-drive staging child, route active staging I/O through the child root, and close it after coordinator drain.
- Code commit 2: eeb4f5a20083a260d58dfc63eefd715f7600ca86 — reject a replaced absolute child path during staging-store construction.
- Code commit 3 is the Unicode/long-path/concurrent-call test and its log entry. All three commits in this batch use [skip ci]; the fourth code commit after run 307 must run CI.
- CI on F4 is still pending. No Go tests or platform tests are being claimed as passed.


### F4 lifecycle regression — close only after admitted writes drain

- Added TestCoordinatorCloseWaitsForActiveOperationBeforeClosingPinnedStagingRoot. It blocks an admitted Move at the remote commit, starts Coordinator.Close, proves the coordinator has stopped accepting new work while Active remains 1, and verifies the pinned staging root is still usable during that active operation.
- After the remote commit is released, the test waits for both Move and Close, then asserts further staging creates fail with mountscratch.ErrClosed. This would fail if Coordinator.Close closed the staging descriptor before Drain completed, or if the closeable staging root were never released.
- This is code commit 4 after run 307. Its commit message intentionally does not include [skip ci], so it triggers the next scheduled validation run. No workflow was manually dispatched.


## CI closeout — run 48142270317 (head eb6d3d9260caed52b71a2c49c0a614205b373792)

- **Success:** Tests and frontend build (Go tests, frontend tests/build, Go vet); Browser frontend contracts; Wails Windows/amd64; Generated bindings; Android arm64; Static and vulnerability analysis; Targeted race detector; Wails Linux/amd64.
- **Cancelled:** iOS simulator/device archive, WebKit media contracts, and Wails darwin/arm64. **Skipped:** Windows Store sideload package.
- The run's overall conclusion is `failure` because the three platform jobs were cancelled; no executed validation job failed. Treat the cancelled/skipped platform work as unvalidated, not as a pass. No manual dispatch or rerun was issued.
- F4 descriptor-backed staging code and the drain-before-close regression were included in this head and passed the executed Go and targeted-race suites. macOS/iOS/WebKit remain platform-coverage gaps; the current reviewer directive says these cancelled legs are not blockers.

## Owner decision — RAM-budget scope stays in PR #2 (2026-12-08 20:05 UTC)

- The reviewer recorded the owner's decision in `.review/REVIEW.md`: the seven process-wide RAM-budget changes and the two R2 gap fixes stay in this PR. The earlier RAM-budget HOLD is lifted.
- Continue finishing any remaining memory-budget call sites from the existing inventory, with a regression test for each. Do not split or revert the accepted budget work. Keep the inventory current for the final PR description.

## T3 cache-location validation — implementation batch after run 311 (2026-12-08 20:10 UTC)

- **Defect found:** `validateCacheBaseOnOpenDirectory` rejected persistent-data overlap, but did not reject a selected folder nested inside the OS-default TDrive cache tree or the active TDrive mount itself. The previous test suite did not cover these T3 cases.
- Added `datadir.DefaultCachePath()`, a non-creating canonical path helper. Cache selection now rejects the selected base when it is equal to or beneath that default cache directory. `cachePathIsWithin` uses `filepath.Rel`/component boundaries rather than string-prefix comparison, with tests for same path, child, parent and sibling-prefix cases.
- Cache selection now reads the active mount controller's internal status and rejects a selected base/cache child that is equal to or beneath the active mount path. Windows contributes its drive root; macOS contributes the connector's mounted directory; Linux now resolves the active DAV mount to its local GVFS FUSE path when one is exposed.
- Linux GVFS discovery matches exact `host` and `port` GMountSpec fields under `$XDG_RUNTIME_DIR/gvfs`, with `~/.gvfs` as the legacy fallback. Ambiguous or symlinked matches are ignored. When a local GVFS path is available, it remains internal to the controller; `mountView` maps it back to the pre-existing friendly mount label so it is not exposed to the webview.
- Regression tests added: `TestValidateCacheBaseRejectsDirectoryInsideDefaultCacheDirectory`, `TestValidateCacheBaseRejectsActiveTDriveMountRootAndDescendants`, `TestCachePathIsWithinUsesPathComponents`, Linux exact host/port and GVFS root/fallback/ambiguity/symlink tests, and `TestMountViewKeepsLinuxGVFSPathInternal`.
- **Validation state:** tests are authored but not locally executed. The local Go toolchain is 1.23.2 while the repository requires Go 1.26.11. The current batch's next CI is deliberately suppressed under the four-code-commit cadence; no test pass is claimed for this patch. T3 still requires the prescribed real-device checks on Windows, Linux and macOS where available.
- Linux limitation: a filesystem path is reported only when GVFS exposes the active DAV mount through its FUSE directory. In a session without a local GVFS mount path there is no ordinary POSIX directory for the native folder picker to select; the existing safe display label is retained in that case.
- This is **code commit 1 after run 311** and carries `[skip ci]`. The next three code commits in this cadence are also CI-suppressed; the fourth must run CI. The RAM-budget work remains in scope per the owner's decision above.


## Telegram multipart upload buffer admission — 2026-12-08 20:19 UTC

- Added an up-front reservation in `Gotd.sendFileWithThumbnail` before constructing/starting gotd's uploader. The reservation remains held through the document upload and any optional thumbnail upload, and is released on every return path.
- The estimate is based on the pinned `github.com/gotd/td v0.145.1` source: `Uploader.bigLoop` holds at most `2*UploadThreads+1` part buffers (workers, queue and producer); `bin.Buffer.ResetN` temporarily allocates another part-sized scratch slice; each concurrent Telegram RPC serializes the same part into its own request buffer. With `UploadThreads=8` and `MaximumPartSize=512 KiB`, the conservative big/unknown-size estimate is `(3*8+2)*512 KiB = 13 MiB` per upload. Small uploads use `3*512 KiB = 1.5 MiB`. A thumbnail above the small-file threshold selects the larger estimate because the same uploader sends it after the source file.
- The reservation is per active send operation, so concurrent upload operations add their admitted working sets to the same process budget. The existing global `uploadPartSlots` semaphore remains the independent cap on simultaneous Telegram part RPCs; it does not replace memory admission for gotd's queued and producer-side part buffers.
- Added isolated-budget tests: `TestUploadPartWorkingSetBytesAccountsForGotdBuffers`, `TestSendFileRejectsBeforeUploaderWhenPartWorkingSetCannotFit`, `TestSendFileWaitsForPartWorkingSetAndCancelsWithoutLeak`, and `TestReserveUploadPartWorkingSetReleasesAfterUse`. The refusal test proves admission occurs before the uploader/network path; cancellation and repeated release prove reservation cleanup.
- The `Gotd.uploadPartBudget` field is a package-level test seam; production defaults to `memorylimit.ProcessBudget()`. No call to the process singleton is made by these tests.
- **Validation:** tests are authored but not locally executed. The local Go toolchain is 1.23.2; this repository requires Go 1.26.11. No test pass or gofmt pass is claimed. CI is intentionally suppressed under the four-code-commit cadence.
- This is **code commit 2 after run 311** and carries `[skip ci]`. One more CI-suppressed code commit is available in the current batch; code commit 4 after run 311 must run CI. The owner-approved RAM-budget scope remains in PR #2.

### Updated budget inventory — additional upload-side protection

| Working set | Protection added | Remaining boundary |
|---|---|---|
| gotd Telegram multipart upload | A per-send reservation covers the big/small uploader's part buffers, `ResetN` scratch allocation and per-RPC serialized payloads before the first part buffer is allocated. Concurrent sends contend on the shared process budget. | The estimate covers TDrive/gotd-owned upload buffers; Telegram transport internals, kernel socket buffers and other native/runtime allocations are not an OS-level RSS cap. The existing part semaphore continues to limit simultaneous part RPCs separately. |


## Run 311 closeout and macOS ImageIO preview correction

- Run [48142270317](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48142270317), tested head `eb6d3d9260caed52b71a2c49c0a614205b373792`, completed with overall conclusion `failure`.
- Successful jobs: Tests and frontend build; Targeted race detector; Static and vulnerability analysis; Generated bindings; Browser frontend contracts; Android arm64; Wails Linux/amd64; Wails Windows/amd64; iOS simulator/device.
- Wails darwin/arm64 failed; WebKit media contracts were cancelled; Windows Store sideload was skipped. No other executed job failed.
- Darwin failure: `backend/media` `TestOpenImageSamples50MegapixelJPEG` failed because the 6144x8192 grayscale JPEG reached `thumbnail.GenerateLocal` and was refused with `ErrMemoryBudgetExceeded`; `OpenImage` consequently returned no preview. The native ImageIO path samples JPEG/HEIC/HEIF during decode, but the Go side had reserved the full 50 MP RGBA source surface (201,326,592 bytes).

### ImageIO sampled-surface admission correction (validation pending)

- The Apple metadata probe now reports whether the source type is one of ImageIO's decode-time sampled formats (JPEG, HEIC, HEIF). The flag is passed through the common `GenerateLocal` path; Android and portable builds conservatively report no sampled source.
- Sampled sources reserve three bounded RGBA thumbnail surfaces plus 16 MiB for the capped native JPEG encoder output and the Go/native copy. For the failing 6144x8192 JPEG at edge 1600, the estimate is `3 * 1200 * 1600 * 4 + 16 MiB = 39,817,216 bytes`, which fits the 64 MiB regression-test budget. Other codecs continue to reserve their full source raster.
- Added `TestSampledNativePixelReservationUsesBoundedImageIOSurfaces` to assert the exact bounded estimate, full-raster refusal and release; added the Apple-only `TestNativeImageDimensionsReportsJPEGDecodeSampling` to verify ImageIO identifies JPEG as sampled.
- The existing `TestOpenImageSamples50MegapixelJPEG` is unchanged.
- **Validation:** the tests have not been executed locally. The available local Go toolchain is 1.23.2; this repository requires Go 1.26.11. No local test or gofmt pass is claimed. This commit intentionally runs CI (no `[skip ci]`) to validate the macOS-only path and the full matrix.


## CI regression fix: upload error redeclaration — 2026-12-08T20:54:21.561Z

- CI run [48157775420](https://github.com/silicon-valley-mafia/TDrive/actions/runs/48157775420) exposed a compile failure in `backend/tgclient/gotd.go:333`: `err` was redeclared in `sendFileWithThumbnail` after the earlier reservation call at line 303 had already introduced it.
- Removed only the redundant `var err error`; the existing function-scoped `err` is reused for the upload and optional thumbnail upload. No behavior or reservation lifetime changed.
- Fix commit: `0a9574837946841f8b8dd71fc92855b70558aef4`. The CI log on run 48157775420 confirmed the compiler failure on Windows, Android and the targeted-race build; that run is not verification of this fix because it tested the parent head.
- Local Go tests were not run in this GitHub-API-only execution environment. Verification is pending a subsequent CI run or a local checkout with Go 1.26.11 and platform dependencies.
- The CI trigger cadence in the current user instruction is one run per four PR commits containing code changes; Markdown-only review communication commits do not count. This is one code-change commit in the new cadence. No workflow was manually dispatched or rerun.



## Linux GVFS mount-path display regression: DONE 2026-12-08T21:09:46.145Z 56d6749b2703721e33d418634eb1580f23c165b9

- Reviewer defect from run 48159078979 was reproduced in both the Linux Go test job and targeted race job: `TestAppMountDrivePinsResolvedActiveDrive` received the display label instead of the ordinary absolute mount path `/safe/mount`. The prior `mountView` condition replaced every absolute Linux path with `status.Label`.
- Fixed by narrowing display redaction to actual GVFS FUSE roots only: canonical `/run/user/<uid>/gvfs` paths and the legacy `$HOME/.gvfs` tree. Ordinary absolute mount paths remain unchanged. Cache-location validation in `internal/app/cache_location.go` still reads the raw `controller.Status().Location`; this display-only adjustment does not change its mount-overlap protection.
- Existing tests `TestAppMountDrivePinsResolvedActiveDrive` and `TestMountViewKeepsLinuxGVFSPathInternal` were left unchanged. Added `TestIsLinuxGVFSMountPathMatchesOnlyGVFSRoots`, with runtime/legacy roots, nested long Unicode path, empty and ordinary paths, non-numeric UID, sibling directories, paths outside GVFS, relative paths, and cleaned traversal cases.
- Code commits for this item: `18ea66c31bd146049c89e2959a6e39ae98207e8f` (narrow redaction), `6d47ea18d7396986fcfbf41c11c8628d27f492f7` (test import correction), `dd163ae49f4d85396f997739695693ec7d485cf2` (formatting cleanup), and `56d6749b2703721e33d418634eb1580f23c165b9` (boundary coverage). The first three carried `[skip ci]`; the fourth did not and created run 318.
- **Bug hunt:** (1) empty/relative values are rejected by `filepath.IsAbs`; (2) normal `/safe/mount` and non-GVFS paths under `/run/user` are not redacted; (3) runtime paths require exactly the `run/user/<numeric uid>/gvfs` components; (4) `gvfs-other` and `.gvfs-other` siblings are rejected by component boundaries; (5) legacy `.gvfs` descendants, including long Unicode names, are recognized by `filepath.Rel`; (6) cleaned `.. ` traversal out of GVFS is rejected; (7) Windows/macOS behavior is unchanged because the display check is gated on `runtime.GOOS == "linux"`; (8) the helper has no mutable shared state, and unmounted-volume behavior is unchanged because cache validation only includes mounted controller status. Grep confirmed the cache validator still consumes the unredacted controller location. No additional finding in this focused sweep.
- Formatting: normalized the added declarations to gofmt layout; a local Go 1.23.2 `gofmt` check of the helper shape produced no diff. Full-repository tests/gofmt were not claimed: local Go is 1.23.2 while the repository requires Go 1.26.11.
- Run 316 outcome (run 48159078979, head `0a957483`): Android build, browser frontend contracts, Windows Wails build, generated bindings, static/vulnerability analysis, and Linux Wails build succeeded. Tests/frontend failed on the mount-path regression; targeted race failed on the same regression. Darwin Wails, iOS, WebKit media, and Windows Store sideload jobs were cancelled before running when the branch advanced. Overall run conclusion: cancelled; it is not a green verification.
- Run 318 (run 48161838268, head `56d6749b2703721e33d418634eb1580f23c165b9`) was automatically created by the fourth code-change commit after run 316. At this log timestamp its Linux test/frontend, race, static, Linux Wails, browser contracts, bindings, Windows, and Android jobs were in progress; iOS, Darwin, and WebKit jobs were queued. Results are pending and will be logged after the run reports them. No manual dispatch or rerun was used.
- CI cadence: four PR commits containing code changes since run 316; run 318 is the single workflow for that batch. Markdown-only commits are excluded. The current next-run count starts at zero after run 318.


### Run 318 final outcome — 2026-12-08T21:19:50.153Z

- Run `48161838268` on code head `56d6749b2703721e33d418634eb1580f23c165b9` ended **cancelled** after the branch advanced to Markdown-only log commit `ade2ae9059c35b194b7f07da7982a02e4c7fb0da`.
- `Generated bindings`: **success**. Tests/frontend, static/vulnerability analysis, Linux Wails, browser contracts, Windows Wails, targeted race, Android, Darwin Wails, iOS, WebKit and Windows Store: **cancelled/not run**. The run provides no test verification of the Linux GVFS display-path fix. No manual rerun or dispatch was issued.
- The earlier run-268 queue item is already recorded above: iOS and WebKit media contracts were cancelled; every other executed job succeeded, and Windows Store sideload was skipped. Queue item 0 is therefore accounted for.
- Phase B localization is already recorded as DONE above (including AppRoot/Open Settings, cache-notice interpolation, all 24 desktop catalogs and locale-switch reactivity). Do not repeat it.

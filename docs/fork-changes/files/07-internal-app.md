# Desktop app services (internal/app)

`internal/app` is the Wails service layer that the desktop and mobile frontends call. On this branch it gains the bound methods and background loops behind the cache location and memory guard work, Import from links, Copy to, the mounted drive encryption setting, the temporary encryption password reset and failed upload retry. Most new files are thin coordinators: they validate the request against the active drive, reserve budgets or transfer slots, and then call into `backend/datadir`, `backend/memorylimit` and `backend/services/file`. Many existing files change only to thread the new cache, staging and transfer-drain rules through startup, shutdown, logout and uploads.

### `internal/app/app.go` (Modified, +468 -8)

**Reason:** Central wiring for Import from links, browser-dropped file retry (Failed upload retry), the cache location and memory guard feature, and transfer draining at shutdown. The `App` struct and startup/shutdown are the only place these services can be owned.

**Changes:**
- `App` struct: new fields `cacheLocationStartupIssue`, `cacheMaint cacheMaintenanceState`, `urlImportBatchBudget`, `urlImportPreflightSessions`, `browserFileImports browserFileImportStore`, `urlPrefetch urlImportPrefetcher`; a stale comment on `trashSweepStop` removed.
- `SelectFiles()`: a path that is a retained upload source kept for a failed pick is released instead of being returned again.
- `urlFailureName(raw)`: new; derives a short, control-character-free display name (max 160 bytes) for a failed link, with "Dropped image"/"Dropped video" for data URIs and "URL import" as fallback.
- `BeginURLImportBatch()` / `EndURLImportBatch(batchID)`: new; open or replace the per-batch byte budget and abort the previous batch's browser stages and prefetches.
- `BeginURLImportPreflight()` / `EndURLImportPreflight(id)`: new; cancellable preflight sessions.
- `ResolveURLImports(rawURLs, expectedChannelID, preflightID)`: new; caps item count, checks the drive did not change, resolves Telegram post links separately and other links through `URLDownloader.ResolveMany`, then annotates free space in the large temporary files folder.
- `ImportURLToDriveFS(...)`, `ImportURLMediaToDriveFS(...)`, `URLImportTools()`: new bound entry points for direct links, page media variants and tool status (yt-dlp, aria2c).
- `DownloadURLImportTools()`: new bound entry point; downloads the missing import helpers into TDrive's tools folder and reports them again.
- `urlImportAcquirer` type, `urlImportFailure(...)`, `importURLSourceWith(...)`, `importURLSourceWithUpload(...)`: new; shared import pipeline. Uses a finished prefetch when present, else acquires batch budget and a transfer slot, downloads into `datadir.LargeTempDir()`, throttles progress events to 200 ms, keeps workspaces of payloads above the resumable threshold, optionally extracts archives through `RunImport`, and afterwards removes the workspace only when no staged upload still references it.
- `BeginBrowserFileImport(...)`, `WriteBrowserFileImportChunk(...)`, `ImportBrowserFileToDriveFS(...)`, `AbortBrowserFileImport(token)`: new; stage browser-dropped or pasted files chunk by chunk under the batch budget and space check, then upload them, retaining the stage when an upload still references it so Retry works.
- `uploadToDriveFS(...)`: returns early on a cancelled context, resolves retained sources on retry, and settles staged sources with `settleStagedUploadSources` instead of a deferred release.
- `importPaths(...)`: returns early on a cancelled context.
- `ServiceShutdown()`: drains transfers with `transferShutdownTimeout` before closing services and stops cache maintenance.
- `ServiceStartup(...)`: loads the cache location (recording a startup issue instead of failing), loads the staging location, logs cache configuration, uses `newManagedThumbnailCache()`, applies the memory limit preference, sweeps retained import workspaces and starts cache maintenance.

**Pros:**
- One place owns budgets, sessions and staging lifetimes, so batch replacement and shutdown clean them up consistently.
- Every import entry point rechecks the active drive, which avoids uploading into a drive the user switched away from.
- Shutdown waits for in-flight transfers, so staged files are not deleted under a running upload.

**Cons / risks:**
- `app.go` grows by over 400 lines of import logic, which is a likely merge conflict hotspot with upstream.
- `importURLSourceWithUpload` has many parameters and branches (prefetch, refetch, extract), which makes it hard to follow and test in isolation.
- Startup now does more work (cache validation, workspace sweep), which can slow launch on slow or removable drives.

### `internal/app/auth_startup_test.go` (Modified, +111 -3)

**Reason:** Cache location and memory guard: startup now loads a custom cache folder and applies a Go memory limit, so the startup tests must keep the memory limit stable and cover an unavailable cache folder.

**Changes:**
- `preserveGoMemoryLimit(t)`: new helper; records the current `GOMEMLIMIT` and restores it at cleanup.
- `TestPreserveGoMemoryLimitReturnsAndRestoresPreviousValue`: checks the helper returns and restores the previous limit.
- `TestUnavailableCustomCacheDoesNotBlockBackendStartup`: new; a configured but missing cache folder still lets the backend start, and the database handle is released before temp cleanup.
- `TestBackendConstructionFailureReleasesReadinessAndLock`: rewritten to force the database open failure with a directory at the SQLite path, and now also checks a failed construction does not change the Go memory limit.
- An existing shutdown readiness test calls `preserveGoMemoryLimit`.

**Pros:**
- Guards against startup regressions when the cache drive is unplugged.
- Tests no longer leak a changed process memory limit to other tests.

**Cons / risks:**
- The failure injection relies on a directory at the database path, which is tied to the current storage layout.

### `internal/app/browser_file_import.go` (Added, +262 -0)

**Reason:** Failed upload retry and Import from links: files dropped or pasted from a browser are written to a staging file while TDrive is open, so a failed drop can be retried and large drops are not held in memory.

**Changes:**
- Constants `browserFileImportChunkMaxBytes` (128 KiB per chunk) and `browserDataImportMaxBytes` (32 MiB for data URIs).
- Errors `errBrowserFileImportUnknown`, `errBrowserFileImportOffset`, `errBrowserFileImportChunk`, `errBrowserFileImportSize`, `errBrowserFileImportDataCap`.
- `browserFileImportStage` type: token, batch, channel, sanitized name, workspace dir, payload path, size, bytes written, open file, transfer context and finish callback.
- `browserFileImportStore` type: mutex-protected map of stages by token.
- `begin(...)`: validates size and data URI cap, sanitizes the name (fallback "Browser file"), creates a tracked `tdrive-url-import-*` workspace with a random token, and aborts the stage when its context ends.
- `lookup(token)`: returns a live stage.
- `write(token, offset, encoded, charge, checkSpace)`: decodes a base64 chunk, requires in-order offsets and the size bound, charges the batch budget and checks free space before writing.
- `takeComplete(token)`: removes a fully written stage from the store and closes its file.
- `abort(token)` / `abortBatch(batchID)`: drop one stage or all stages of a batch.
- `cleanup(removeDirectory)` / `cleanupLocked(...)`: close the file, optionally remove the workspace, and call the transfer finish callback once.

**Pros:**
- Chunked staging keeps memory use flat for large browser drops.
- Strict offset and size checks reject malformed or out-of-order input from the renderer.
- Stages are tied to the transfer context, so cancel and shutdown clean them up.

**Cons / risks:**
- Base64 chunks over the Wails bridge add about 33 percent overhead and many round trips for large files.
- Staged files occupy disk in the large temporary files folder until the batch ends or a retry settles.

### `internal/app/browser_file_import_test.go` (Added, +396 -0)

**Reason:** Tests for the browser file staging used by Failed upload retry and Import from links.

**Changes:**
- `TestBrowserFileImportStoreStagesOrderedChunksAndCleans`: ordered chunks produce the exact file and cleanup removes the workspace.
- `TestBrowserFileImportStoreRejectsBadChunksAndCleansOnAbort`: bad offsets and invalid chunks are refused; abort removes the stage.
- `TestBrowserFileImportStoreRejectsIncompleteFile`: `takeComplete` refuses a partly written file.
- `canceledContextForBrowserFileTest()`: helper returning a cancelled context.
- `TestBrowserFileImportStoreEnforcesDataURLSizeCap`: data URIs above 32 MiB are refused.
- `TestBrowserFileImportStageCleansWhenTransferContextIsCanceled`: cancelling the transfer context removes the stage.
- `TestBrowserFileImportStageSanitizesBrowserAndDataURINames`: unsafe browser names and data URI names are sanitized.
- `TestEndURLImportBatchAbortsOnlyItsBrowserFileStages`: ending one batch leaves other batches' stages alone.
- `TestBrowserFileImportStoreCleansWhenSpaceCheckFailsDuringChunking`: a failed free space check removes the stage.
- `TestTransferDrainWaitsForBrowserStageCleanup`: transfer draining waits until browser stages are cleaned.
- `TestBeginURLImportBatchReplacesAbandonedRendererBatchAndAbortsItsBrowserStages`: a new batch replaces an abandoned one and aborts its stages.

**Pros:**
- Covers cleanup on every exit path (abort, cancel, space failure, batch replacement).

**Cons / risks:**
- Some tests depend on goroutine timing around context cancellation, which can be flaky on slow CI runners.

### `internal/app/cache_location.go` (Added, +796 -0)

**Reason:** Cache location and memory guard: these are the bound methods behind Settings > Storage that choose, validate, save and reset the cache folder. A move only takes effect after restart, so the old folder is scheduled for cleanup instead of being deleted while in use.

**Changes:**
- `cacheLocationConfigName` constant, `errUnsafeCacheLocation` and `errForeignCacheDirectory` errors.
- `CacheLocation` type: `Directory`, `Base`, `FreeBytes` (-1 when unknown), `Warning`, `PendingRestart`. `savedCacheLocation` type: saved `Base` and volume `Marker`.
- `GetCacheLocation()`: reports the active cache folder, free space and whether a restart is pending.
- `cacheLocationPendingRestart()` / `cacheLocationPendingRestartFor(portable)`: compare the saved preference with the folder captured at startup (portable copies compared like the OS default; Android overrides never need a restart).
- `OpenCacheLocation()` / `cacheLocationOpenCommand(goos, dir)`: open the folder in the file manager with the path passed as a single argument, not through a shell.
- `GetCacheLocationStartupIssue()`: returns the reason startup could not use the configured folder.
- `cacheLocationUnavailableError(base, err)`: error text naming `<base>/TDrive`.
- `UseDefaultCacheLocation()`: schedules cleanup of current and saved roots, then removes the preference file atomically.
- `SelectCacheLocation()`: native folder picker; opens the folder handle first, refuses overlap with an active mount, the large temporary files folder, persistent data or the default cache, checks free space, writes or reuses a volume marker, schedules cleanup and saves the preference.
- `loadCacheLocation()`: startup loader; keeps an unavailable custom folder configured so cache use fails closed instead of falling back to the system cache.
- `validateCacheBase(selected)` / `validateCacheBaseOnOpenDirectory(selected, root, mountedLocations...)`: resolve symlinks, re-check directory identity with `os.SameFile` at each step, refuse overlaps, refuse a symlinked or foreign `TDrive` folder and probe writability with a temporary file.
- `foreignCacheDirectory(base, dir)` / `isDefaultCacheDirectory(dir)`: treat a non-empty `TDrive` folder without a volume marker as foreign, except the OS default cache folder.
- `cachePathIsWithin(parent, candidate)`: component-aware containment check using `filepath.Rel` and `IsLocal`.
- `ensureCacheVolumeMarker(base)` / `ensureCacheVolumeMarkerOnOpenDirectory(base, root)`: read or create a private random volume marker, removing only a marker this call created if the folder changed underneath.
- `saveCacheLocation(base, marker)`: writes the preference through a 0600 temp file and `replaceCacheLocationFile`.
- `scheduleCacheCleanupBeforePreferenceChange(configPath)`: journals the current root and a previously saved root (marker required) for cleanup after restart.

**Pros:**
- Refusing foreign `TDrive` folders and requiring a marker before cleanup protects user files from a later move, reset or logout.
- Handle-based identity checks keep validation correct if a removable drive is unplugged or swapped mid-check.
- Atomic preference replacement means a crash never silently reverts to the default cache.

**Cons / risks:**
- Large amount of filesystem edge-case code that is hard to review and to keep in sync with `backend/datadir`.
- Behaviour differs per platform (Windows short names, case-insensitive compares), and only some paths are exercised in CI.
- A move needs a restart, which some users may find surprising.

### `internal/app/cache_location_replace_other.go` (Added, +11 -0)

**Reason:** Cache location and memory guard: the saved cache preference must be replaced atomically; on non-Windows platforms a same-directory rename does that.

**Changes:**
- `replaceCacheLocationFile(source, destination)` (build tag `!windows`): `os.Rename`.

**Pros:**
- Minimal and atomic on POSIX filesystems.

**Cons / risks:**
- None notable.

### `internal/app/cache_location_replace_windows.go` (Added, +25 -0)

**Reason:** Cache location and memory guard: on Windows the preference must be replaced without deleting the old file first, so a failed write cannot drop the user's choice.

**Changes:**
- `replaceCacheLocationFile(source, destination)` (build tag `windows`): `MoveFileEx` with `MOVEFILE_REPLACE_EXISTING | MOVEFILE_WRITE_THROUGH`.

**Pros:**
- Atomic replace that is flushed to disk before returning.

**Cons / risks:**
- Adds a direct `golang.org/x/sys/windows` dependency in this package.

### `internal/app/cache_location_test.go` (Added, +1014 -0)

**Reason:** Tests for the cache location validation, marker and preference logic of the Cache location and memory guard feature.

**Changes:**
- Helpers: `isolateCacheLocationConfig`, `saveTestCacheLocation`, `canonicalTestPath`, `canonicalMissingTestPath`, `samePathSpelling`.
- `TestValidateCacheBaseDoesNotCreateTDriveCacheDirectory`: validation does not create `<base>/TDrive`.
- `TestValidateCacheBaseRefusesAForeignTDriveFolder` / `TestValidateCacheBaseAcceptsTheDefaultTDriveFolder`: a non-empty unmarked `TDrive` folder is refused; the OS default one is accepted.
- `TestValidateCacheBasePreservesWhitespaceInPath`: paths with spaces are kept as given.
- `TestValidateCacheBaseRejectsPersistentDataOverlap` / `TestValidateCacheBaseRejectsCacheSymlinkIntoPersistentData`: overlap with app data, directly or via symlink, is refused.
- `TestThumbnailCacheDoesNotFallbackWhenConfiguredDriveIsUnavailable`, `TestThumbnailCacheDisablesDiskCacheWhenDefaultCacheRootIsUnavailable`, `TestThumbnailCacheDoesNotFallbackWhenPreferenceDirectoryIsUnavailable`: thumbnail cache fails closed instead of using another folder.
- `TestCacheLocationDirectoriesAndPreferenceArePrivate`: created folders and the preference file have private permissions.
- `TestLoadCacheLocationAppliesSavedBase`, `TestLoadCacheLocationWithLegacyPreferenceFailsClosed`: saved base is applied; a legacy preference without marker fails closed.
- `TestEnsureCacheVolumeMarkerRejectsSymlink`, `TestEnsureCacheVolumeMarkerRejectsReplacedDirectoryBeforeCreatingMarker`, `TestEnsureCacheVolumeMarkerCreatesPrivateIdentity`, `TestEnsureCacheVolumeMarkerReusesExistingIdentity`: marker safety, privacy and reuse.
- `TestLoadCacheLocationRejectsPersistentDataOverlap`, `TestLoadCacheLocationRejectsCacheSymlinkIntoPersistentData`, `TestLoadCacheLocationKeepsOverrideWhenCacheSubdirectoryIsUnwritable`, `TestLoadCacheLocationRejectsUnmarkedMountPoint`, `TestLoadCacheLocationRejectsSymlinkedBase`, `TestLoadCacheLocationRejectsDifferentVolumeMarker`, `TestLoadCacheLocationRejectsOversizedVolumeMarker`, `TestLoadCacheLocationRejectsUnavailableSavedBase`: startup loader refuses unsafe or changed volumes and keeps the override when unusable.
- `TestReplaceCacheLocationFileReplacesExistingPreference` / `TestReplaceCacheLocationFileFailurePreservesExistingPreference`: atomic replace keeps the old file on failure.
- `TestUseDefaultCacheLocationRemovesPreference`, `TestUseDefaultCacheLocationIsIdempotent`: reset removes the preference and can be repeated.
- `TestCacheLocationPendingRestartTracksSavedPreference`, `TestCacheLocationPendingRestartInPortableMode`: restart hint follows the saved preference, including portable mode.
- `TestCacheLocationUnavailableErrorNamesSelectedFolder`, `TestLoadCacheLocationErrorNamesSelectedFolder`: error text names the folder.
- `TestGetCacheLocationStartupIssueReturnsCapturedIssue`, `TestGetCacheLocationStartupIssueIsEmptyWhenNoCacheErrorOccurred`: startup issue reporting.
- `TestCacheLocationOpenCommandPassesSelectedPathAsSingleArgument`: file manager command uses one argument per platform.
- `TestValidateCacheBaseRejectsDirectoryInsideDefaultCacheDirectory`, `TestValidateCacheBaseRejectsOverlapWithCurrentCustomCache`, `TestValidateCacheBaseRejectsActiveTDriveMountRootAndDescendants`: overlap rules.
- `TestCachePathIsWithinUsesPathComponents`: containment compares path components, not string prefixes.

**Pros:**
- Broad coverage of the fail-closed and data-safety rules.

**Cons / risks:**
- Large, filesystem-heavy test file; symlink and permission cases behave differently on Windows and may be skipped there.

### `internal/app/cache_location_unavailable_reset_test.go` (Added, +55 -0)

**Reason:** Cache location and memory guard: returning to the default location must work even when the custom cache drive is unavailable.

**Changes:**
- `TestUseDefaultCacheLocationRemovesPreferenceWhenCacheIsUnavailable`: with the cache marked unavailable, reset removes the preference, and the next load uses the default and runs the marker-pinned cleanup of the old root.

**Pros:**
- Covers the recovery path for an unplugged cache drive.

**Cons / risks:**
- None notable.

### `internal/app/cache_maintenance.go` (Added, +720 -0)

**Reason:** Cache location and memory guard: Settings > Storage needs usage figures, per-category clearing, housekeeping, a folder health test, the large temporary files folder, a restart helper and diagnostics. This file provides those bound methods.

**Changes:**
- Constants `lowCacheSpaceBytes` (5 GiB warning), `minCacheSpaceBytes` (1 GiB refusal), `runtimeLowSpaceBytes` (2 GiB), `staleUpdateAge` (1 h), `maintenanceFirstRun` (2 min), `maintenanceInterval` (6 h).
- `cacheMaintenanceState` type: live thumbnail cache, last folder change in this run, stop channel and staging issue text.
- Types `CacheCategoryUsage`, `CacheUsageReport`, `CacheClearResult`, `CacheMaintenanceSettings`, `CacheHealthReport`, `StagingLocation`, `ThumbnailCopyResult`, `StorageDiagnostics`.
- `setThumbnailCache` / `thumbnailCache` / `rememberCacheSelection`: keep the live thumbnail cache and the previous and selected folders.
- `defaultThumbnailLimit()` / `effectiveThumbnailLimit()`: platform default and saved thumbnail size limit.
- `freeSpaceOrUnknown(path)`, `checkCacheBaseSpace(base)`, `formatBytes(size)`: free space helpers; refuse a folder below 1 GiB and warn below 5 GiB.
- `GetCacheUsage()`: measures the cache by category, including the large temporary files.
- `ClearCache(category)`: clears thumbnails through the live cache; temporary files and updates only lose entries old enough not to be in use.
- `updatePayloadInUse()`: protects an update payload that is downloading, waiting or installing.
- `GetCacheMaintenance()` / `SetCacheMaintenance(settings)`: read and save housekeeping preferences and apply the thumbnail limit and age cleanup immediately.
- `runCacheMaintenance()`, `startCacheMaintenance()`, `stopCacheMaintenance()`: background loop that applies the age limit and removes stale scratch files.
- `TestCacheLocation()` / `cacheHealthReport(...)`: write and read a probe file and report speed and free space ("Test folder").
- `RestartApp()` / `restartCommand(goos, pid)`: start a new TDrive that waits for this process to exit, preferring the AppImage on Linux.
- `CopyThumbnailsToSelectedLocation()`, `copyThumbnailTree(...)`, `copyRootFile(...)`: copy thumbnails into the newly chosen folder through `os.Root`, never following links or overwriting, and keeping modification times.
- `GetStagingLocation()`, `SelectStagingLocation()`, `UseDefaultStagingLocation()`, `loadStagingLocation()`: choose, reset and load the large temporary files folder (applies after restart).
- `GetStorageDiagnostics()`, `appVersion()`, `storageDiagnosticsText(d)`: storage facts for bug reports.
- `clearCacheOnSoftLogout()`: honours the "clear cache when signing out" option.

**Pros:**
- Users can see and reclaim cache space without leaving the app.
- Clearing respects in-use temporary files and update payloads.
- Thumbnail copy uses pinned roots, so links in the cache cannot redirect writes.

**Cons / risks:**
- Large surface of new bound methods that the frontend and bindings must keep in step with.
- `RestartApp` spawns a helper process per platform, which is fragile across packaging formats.
- A periodic background loop adds disk scanning work while the app runs.

### `internal/app/cache_maintenance_test.go` (Added, +124 -0)

**Reason:** Tests for the restart, thumbnail copy and diagnostics helpers of the Cache location and memory guard feature.

**Changes:**
- `TestRestartCommandWaitsForThisProcess`: the restart command waits for the current PID.
- `TestRestartCommandPrefersAppImage`: Linux restart uses `$APPIMAGE` when set.
- `TestCopyThumbnailTreeKeepsExistingAndTimes`: copy keeps existing target files and modification times.
- `TestCopyThumbnailTreeWithoutSource`: a missing source copies nothing without error.
- `TestFormatBytes`: human-readable size formatting.
- `TestStorageDiagnosticsText`: diagnostics text content.

**Pros:**
- Covers the pure helpers without needing a running app.

**Cons / risks:**
- Usage, clearing and the maintenance loop are not covered here.

### `internal/app/copy_runner.go` (Added, +147 -0)

**Reason:** Copy to: copy operations run in the background, must be cancellable, waited for at logout, and must report stranded operations so they offer Retry.

**Changes:**
- `errCopyAlreadyRunning` error.
- `copyRun` type (account id, cancel func) and `copyRefusal` type (account id, message).
- `(*sourceCopyWork).startOperation(parent, accountID, id, run, after)`: runs one copy under the app lifecycle context, refuses a duplicate run, and stops counting it as running before `after` runs.
- `isRunning(id)`: whether the operation runs or waits to run.
- `trackSave(id)`: marks a My Drive save batch as running until the returned func is called.
- `settleIdleCopyOperation(view, running)`: reports an operation with open jobs that no run will pick up as failed (or canceled when a cancel was requested), so the UI offers Retry.
- `cancelOperation(accountID, id)`: cancels a not yet recorded operation.
- `recordNotStarted` / `notStartedMessage`: keep a preflight refusal message per operation.

**Pros:**
- Copies stranded by a restart or early stop no longer look stuck in progress.
- Logout and suspend can stop copies cleanly.

**Cons / risks:**
- Running state lives only in memory, so correctness depends on the journal settling logic after restarts.

### `internal/app/copy_runner_test.go` (Added, +91 -0)

**Reason:** Tests for the Copy to background runner.

**Changes:**
- `TestSettleIdleCopyOperationOffersRetryForStrandedJobs`: idle operations with open jobs are reported as failed or canceled.
- `TestTrackSaveCountsMyDriveSavesAsRunning`: a tracked save counts as running until released.
- `TestStartOperationStopsCountingAsRunningBeforeAfterRuns`: `after` sees the operation as no longer running.

**Pros:**
- Locks in the ordering that lets the final event show the settled state.

**Cons / risks:**
- None notable.

### `internal/app/copy_to.go` (Added, +515 -0)

**Reason:** Copy to (replaces Copy to My Drive): bound `DriveService` methods to list destinations and folders, create a folder, and start, list, cancel and retry copies into My Drive or a writable shared drive with Keep, Encrypt or Decrypt.

**Changes:**
- Constants `copyEncryptionPlain`, `copyEncryptionVault`, `copyOperationChangedEvent`, refusal reasons, `copyDestinationCheckBudget` (5 s), `copyStartWait` (3 s), `copyStartPoll`, `copyRetryWait`; error `errCopyDestinationUnavailable`.
- Types `CopyDestination`, `CopyFolderPage`, `CopyRequest` (account, drive, parent, operation id, items or folder, `Encryption`, `AllowDecrypt`), `CopyStartResponse` (operation, `NotStarted`).
- `copyAccount(...)` / `copyDestination(...)`: check the expected account and accept only My Drive or a joined shared drive.
- `ListCopyDestinations(accountID)` / `copyDrivePostable(...)`: list drives with live post rights under a time budget; a failed check lists the drive as postable (rechecked at start).
- `ListCopyFolders(...)`, `CreateCopyFolder(...)`: folder browsing and creation in the destination.
- `prepareCopyRequest(request)`: validates arguments and resolves the encryption choice without touching the backend; Decrypt requires `AllowDecrypt`.
- `copyNotStarted(err)`, `StartCopy(ctx, request)`, `queuedCopyOperation(...)`, `awaitCopyStart(...)`: record the operation and run it in the background, answering with a queued placeholder if another copy holds the slot.
- `ListCopies(accountID)`, `GetCopyOperation(...)`, `copyOperationView(...)`, `emitIdleCopyOperation(...)`: list and report operations, emitting a settled view when a run leaves open jobs.
- `CancelCopy(accountID, id)`: asks a recorded operation to stop, or cancels an unrecorded start.
- `RetryCopy(ctx, accountID, id)`: re-runs open jobs and replaces failed or canceled ones in the background.

**Pros:**
- One generic copy path for every destination and encryption choice.
- Account and destination checks on every call keep copies out of drives the user left.
- Explicit consent before storing an encrypted source as plaintext.

**Cons / risks:**
- Removes the upstream Copy to My Drive entry points, so upstream frontend code calling them must move to the new API.
- Listing a drive as postable when the live check times out can let a start fail later.
- Several polling and wait constants make timing behaviour hard to reason about.

### `internal/app/copy_to_test.go` (Added, +110 -0)

**Reason:** Tests for the Copy to service methods.

**Changes:**
- `TestPrepareCopyRequestValidatesArguments`: missing or conflicting arguments and an unconfirmed Decrypt are refused.
- `TestStartCopyRejectsForeignDestinations`: a drive the account has not joined is refused.
- `TestListCopyDestinationsReportsPostRights`: destinations report post rights and reasons.

**Pros:**
- Covers the validation that protects against copying into the wrong drive.

**Cons / risks:**
- Background run, cancel and retry are covered elsewhere, not here.

### `internal/app/encryption.go` (Modified, +3 -2)

**Reason:** Mounted drive encryption setting: the comment on the mount unlock path now states that mounted writes also follow the mount-wide "encrypt new files" preference.

**Changes:**
- Doc comment near `newEncryptionService`: updated to mention the mount-wide preference. No code change.

**Pros:**
- Keeps documentation accurate for the new setting.

**Cons / risks:**
- None notable.

### `internal/app/logout.go` (Modified, +16 -0)

**Reason:** Cache location and memory guard plus Failed upload retry: logout must stop transfers before it wipes temporary cache folders, release kept upload copies and honour the clear-on-sign-out option.

**Changes:**
- `Logout(mode)`: calls `a.transfers.stopAndWait` with `transferShutdownTimeout` and fails the logout if transfers do not stop; after logout releases retained upload sources, clears the cache on a soft logout when configured, and resumes transfers.

**Pros:**
- No retry or upload can read a staged file while logout deletes it.
- Kept failure copies do not outlive the account session.

**Cons / risks:**
- Logout can now fail or wait up to the shutdown timeout when a transfer does not stop.

### `internal/app/media.go` (Modified, +31 -8)

**Reason:** Cache location and memory guard: thumbnails must use the user's size limit, be visible to Settings > Storage, and never spill into the system temp folder when the selected cache drive is missing.

**Changes:**
- `thumbnailCacheDir()`: returns an empty path (disk cache off) instead of falling back to `os.TempDir()/TDrive` on desktop.
- `newThumbnailCache()`: removed.
- `(*App).newManagedThumbnailCache()`: new; builds the cache with `effectiveThumbnailLimit()` and stores it for maintenance.
- `newThumbnailCacheWithBudget(budget)`: new; for a custom cache, adds a validator that rechecks the volume, the expected path and that the folder is a real directory before use.

**Pros:**
- Thumbnails stop being written to a shared temp folder when the cache drive is unplugged.
- The thumbnail size limit becomes user-controlled.

**Cons / risks:**
- With an unavailable cache, thumbnails are no longer cached on disk at all, which is slower.
- Validation on use adds filesystem calls on the thumbnail path.

### `internal/app/memory_limit.go` (Added, +136 -0)

**Reason:** Cache location and memory guard: the memory guard has a user preference (auto or custom) that must be saved, resolved against physical RAM and applied as the Go soft memory limit.

**Changes:**
- `memoryLimitPreferenceFilename` constant and test hook variables.
- `GetMemoryLimit()`: returns the saved preference resolved against system memory, using a safe platform fallback if RAM cannot be read.
- `SetMemoryLimit(preference)`: validates, saves atomically and applies the limit immediately.
- `memoryLimitPreferencePath()`, `loadMemoryLimitPreference()`, `saveMemoryLimitPreference(...)`: private preference file handling that refuses symlinks and trailing JSON.
- `applyMemoryLimitPreference(mobile)`: applies the saved setting at GUI startup.

**Pros:**
- Users on low-memory machines can cap TDrive's memory use.
- A malformed preference falls back to auto instead of blocking startup.

**Cons / risks:**
- A too-low custom limit can make the Go runtime collect garbage often and slow transfers.
- Sets a process-wide runtime setting, which tests must restore carefully.

### `internal/app/memory_limit_test.go` (Added, +253 -0)

**Reason:** Tests for the memory guard preference.

**Changes:**
- `withPhysicalMemory(t, bytes, err)`: helper that fakes the RAM query.
- `TestMemoryLimitPreferencePersistsAcrossAppInstances`: a saved preference is read by a new `App`.
- `TestSetMemoryLimitRejectsInvalidCustomValueWithoutReplacingPreference`: invalid values keep the previous file.
- `TestGetMemoryLimitUsesSafeFallbackWhenPhysicalRAMCannotBeRead`: fallback when RAM is unknown.
- `TestLoadMemoryLimitPreferenceRejectsSymlinkAndTrailingJSON`, `TestReadPreferenceRejectsSymlinkedPreference`: unsafe preference files are refused.
- `TestSetMemoryLimitAppliesToCurrentGoProcess`: the Go memory limit changes immediately.
- `TestSaveMemoryLimitPreferenceUsesPrivateModeAndPreservesOldFileOnReplaceFailure`: private mode and atomic replace.
- `TestGetMemoryLimitUsesAutoWhenSavedPreferenceIsMalformed`: malformed file means auto.
- `TestApplyMemoryLimitPreferenceAppliesSavedSettingForGUIStartup`: startup applies the saved setting.

**Pros:**
- Good coverage of persistence safety and fallback.

**Cons / risks:**
- Tests change a process-wide runtime limit and rely on restoring it.

### `internal/app/mount.go` (Modified, +51 -0)

**Reason:** Cache location and memory guard, and the Linux GVFS mount location fix: the controller now keeps the real GVFS FUSE path so cache validation can refuse the mounted TDrive itself, while the UI keeps showing the familiar label.

**Changes:**
- `mountView(status)`: on Linux, replaces a GVFS FUSE path with `status.Label` in the user-facing view.
- `isLinuxGVFSMountPath(location)`: new; recognises only `/run/user/<uid>/gvfs/...`, `$XDG_RUNTIME_DIR/gvfs/...` and the legacy `~/.gvfs/...` roots, using component-wise comparisons.

**Pros:**
- The cache folder can no longer be placed inside the active mount.
- Users still see the established label instead of an internal path.

**Cons / risks:**
- Depends on GVFS path conventions, which could differ on unusual desktops.

### `internal/app/mount_encryption.go` (Added, +30 -0)

**Reason:** Mounted drive encryption setting: bound methods for Settings > Mount "Encrypt new files saved to the mounted drive".

**Changes:**
- `GetMountEncryptNewFiles()`: returns true unless `PlaintextNewFiles` is saved; an unreadable preference file shows the default.
- `SetMountEncryptNewFiles(encrypt)`: saves the choice for the next mount, replacing an unreadable file.

**Pros:**
- Defaults to encrypting, and a damaged file never turns encryption off.

**Cons / risks:**
- The change only applies from the next mount, which the UI must explain.

### `internal/app/mount_encryption_test.go` (Added, +49 -0)

**Reason:** Tests for the mounted drive encryption setting.

**Changes:**
- `TestMountEncryptNewFilesDefaultsOnAndPersists`: default is on; turning it off is saved.
- `TestMountEncryptNewFilesShowsDefaultForDamagedPreference`: a damaged file shows the default and can be overwritten.

**Pros:**
- Covers the safe default.

**Cons / risks:**
- None notable.

### `internal/app/mount_test.go` (Modified, +112 -0)

**Reason:** Tests for the GVFS path handling added to `mount.go`.

**Changes:**
- `TestIsLinuxGVFSMountPathMatchesOnlyGVFSRoots`: only GVFS roots match.
- `TestIsLinuxGVFSMountPathFallsBackToLegacyHomeWithoutAbsoluteRuntimeDir`: legacy `~/.gvfs` is used when `XDG_RUNTIME_DIR` is unset or relative.
- `TestMountViewRedactsConfiguredGVFSMountPath`: the view shows the label instead of the GVFS path.
- `TestMountViewKeepsLinuxGVFSPathInternal`: the controller status still carries the real path.

**Pros:**
- Pins the boundary between internal and displayed paths.

**Cons / risks:**
- Linux-specific behaviour; tests rely on environment variable overrides.

### `internal/app/native_media.go` (Modified, +3 -0)

**Reason:** Memory guard hardening: a native seek thumbnail is refused by encoded length before decoding, so an oversized payload cannot allocate a large buffer.

**Changes:**
- `(*MediaService).ShowNativeSeekThumbnail(...)`: returns `errInvalidNativeSeekThumbnail` when the base64 length exceeds `EncodedLen(nativeplayer.MaxSeekThumbnailBytes)`.

**Pros:**
- Cheap check that bounds memory use from renderer input.

**Cons / risks:**
- None notable.

### `internal/app/native_media_test.go` (Modified, +12 -0)

**Reason:** Test for the seek thumbnail size check.

**Changes:**
- `TestShowNativeSeekThumbnailRejectsOversizedBase64BeforeDecoding`: one byte over the encoded limit is refused with a safe error.

**Pros:**
- Locks in the pre-decode bound.

**Cons / risks:**
- None notable.

### `internal/app/operation.go` (Modified, +27 -16)

**Reason:** Import from links, Copy to (shared drive encryption) and Temporary encryption password reset all need stable error codes for the frontend.

**Changes:**
- New constant `OperationCodeSharedDriveEncryptionUnavailable`; the constant block is re-aligned.
- `operationErrorCode(err)`: maps `ErrSharedDriveEncryptionUnavailable`, password reset errors (via `passwordResetErrorCode`), `ErrURLDownloadTimeout` (deadline exceeded), `ErrURLDownloadBlocked` (permission denied), `ErrURLDownloadNotFound` (not found), `ErrURLDownloadInsufficientStorage` (insufficient storage) and `ErrURLDownloadTooLarge` (file too large).

**Pros:**
- The UI can show specific, translatable messages for link and copy failures.

**Cons / risks:**
- Re-aligning the constant block touches upstream lines and may conflict on merge.

### `internal/app/operation_test.go` (Modified, +5 -0)

**Reason:** Test cases for the new link import error codes.

**Changes:**
- `TestOperationErrorCodes`: adds cases for URL timeout, blocked, too large and insufficient storage.

**Pros:**
- Keeps the mapping from regressing.

**Cons / risks:**
- None notable.

### `internal/app/password_reset.go` (Added, +169 -0)

**Reason:** Temporary encryption password reset: bound `EncryptionService` methods for the Saved Messages reset in Settings > Encryption.

**Changes:**
- Constants for reset error codes and `passwordResetCodeRequestTimeout` (30 s).
- `PasswordResetResult` type: operation result, `Mode` ("rewrap" or "new_vault"), `ExpiresAt`, `ResendAt` in Unix milliseconds.
- `passwordResetEncryptionService` interface and `passwordResetService()`: the backend contract, unavailable when the service cannot reset.
- `passwordResetErrorCode(err)`: maps reset errors to operation codes, empty for other errors.
- `unixMillisOrZero(t)`: time helper.
- `PasswordResetMode()`: reports what a reset would do now, without changes.
- `RequestPasswordResetCode()`: sends a one-time code to Saved Messages; reports `ResendAt` when rate limited.
- `ResetPasswordWithCode(code, newPassword, hint, confirmDataLoss)`: verifies the code and sets the new password; in "new_vault" mode requires `confirmDataLoss` and closes the mount before the vault key is replaced.

**Pros:**
- Users who forgot the password can regain a working vault from inside the app.
- Closing the mount before commit avoids writes with a stale key.

**Cons / risks:**
- Marked temporary; the code only proves control of the Telegram session and adds no cryptographic protection.
- "new_vault" leaves earlier encrypted files unreadable, which users may not expect despite the warning.

### `internal/app/password_reset_test.go` (Added, +314 -0)

**Reason:** Tests for the password reset service methods.

**Changes:**
- Fakes: `passwordResetMountGate` (records mount lifecycle and close order), `fakePasswordResetService`; helpers `newPasswordResetTestService`, `wantPasswordResetCode`.
- `TestRequestPasswordResetCodeMapsResetErrorsToOperationCodes`: backend errors map to codes.
- `TestRequestPasswordResetCodeReportsTimesInUnixMillis`: expiry and resend times are in ms.
- `TestRequestPasswordResetCodeRateLimitKeepsResendTime`: rate limit keeps the resend time.
- `TestPasswordResetWithoutResetCapableServiceIsUnavailable`, `TestPasswordResetWithoutBackendReportsBackendUnavailable`: missing service and backend codes.
- `TestPasswordResetModeReportsServiceMode`: mode passthrough.
- `TestResetPasswordWithCodeRewrapLeavesMountOpen`: rewrap keeps the mount.
- `TestResetPasswordWithCodeNewVaultClosesMountBeforeCommit`, `TestResetPasswordWithCodeClosesMountWhenVaultLocksAfterModeRead`: mount closes before a new vault is committed.
- `TestResetPasswordWithCodeKeepsVaultWhenMountCannotClose`: no commit when the mount cannot close.
- `TestResetPasswordWithCodeNewVaultWithoutConfirmationKeepsMount`, `TestResetPasswordWithCodeRejectedCodeKeepsMount`: refused resets change nothing.
- `TestResetPasswordWithCodeFailsWithoutMountLifecycle`: fails safely without a mount gate.

**Pros:**
- Verifies ordering of mount close and key replacement, the risky part of the flow.

**Cons / risks:**
- Uses fakes, so the real backend contract is tested only in `backend/services/encryption`.

### `internal/app/photo_backup.go` (Modified, +17 -8)

**Reason:** Cache location and memory guard: photo backup must not delete or read staging on the wrong drive when the selected cache drive is unavailable.

**Changes:**
- `initPhotoBackup()`: cleans interrupted staging through `removePhotoBackupCacheRoot`; when a custom cache volume is unavailable it logs and skips cleanup instead of failing or deleting elsewhere.
- `discoverDesktopPhotoBackup(ctx)`: skips source discovery when cache storage is unavailable.
- Removes the now unused `os` import.

**Pros:**
- An unplugged cache drive no longer blocks photo backup start or causes deletes on the fallback path.

**Cons / risks:**
- Stale staging on an unavailable drive stays until it returns.

### `internal/app/photo_backup_staging.go` (Modified, +318 -22)

**Reason:** Cache location and memory guard: desktop photo staging moves to pinned `os.Root` handles and revalidates the cache volume before every write and delete, so a swapped or unplugged drive cannot redirect file operations.

**Changes:**
- Constants `photoBackupCacheRootName` ("photo-backup-desktop") and `photoBackupStageDirAttempts` join `maxPhotoBackupResourceBytes`.
- `validatePhotoBackupFolderRoot(...)`: fails when the data or cache directory cannot be resolved instead of ignoring the error; overlap check uses `datadir.PathsOverlap`.
- New `openPhotoBackupCacheRoot`, `openPhotoBackupStagingRoot`, `ensurePhotoBackupCacheRoot`: pin the cache and staging directories with identity checks.
- New `removePhotoBackupCachePath`, `removePhotoBackupCacheRoot`: delete staging only after revalidating the volume; idempotent when absent.
- New `createPhotoBackupStageDirectory(root)`: random stage directory with bounded attempts.
- New `stagePhotoBackupFileWithValidator(ctx, path, asset, validateCache)`; `stagePhotoBackupFile` now delegates to it.
- New `photoBackupWriter.Write`: writes in 1 MiB steps and validates the volume before each write.
- `validateNativePhotoBackupPath(...)`: no longer trusts `os.UserCacheDir()/TDrivePhotoBackup` on desktop and Android; that root is iOS only.

**Pros:**
- File operations stay on the intended volume.
- Cancelled or failed staging removes its partial files.

**Cons / risks:**
- Revalidation before every 1 MiB write adds syscalls and may slow large video backups.
- Noticeably more complex staging code to maintain.

### `internal/app/photo_backup_test.go` (Modified, +483 -1)

**Reason:** Tests for the photo backup staging changes.

**Changes:**
- `TestValidateNativePhotoBackupPathDoesNotTrustDesktopCacheDirectory`: desktop cache path is not a trusted native root.
- `TestPhotoBackupWriterRejectsUnavailableCustomCacheVolume`: writes stop when the volume is gone.
- `TestRemovePhotoBackupCachePathPreservesDataWhenVolumeUnavailable`, `TestRemovePhotoBackupCacheRootPreservesDataWhenVolumeUnavailable`: no delete on an unavailable volume.
- `TestRemovePhotoBackupCacheCleanupIsIdempotentWithoutStagingRoot`: cleanup without staging root succeeds.
- `TestStagePhotoBackupFileCleansStagingDirectoryOnVolumeLoss`: staging is removed after a volume loss.
- `configurePhotoBackupWriteScenario(...)`: helper for default and custom cache setups.
- `TestStagePhotoBackupFileCanceledDuringCopyRemovesPartialStage`: cancel removes partial output.
- `TestStagePhotoBackupFileMeasuresSelectedCacheAndCleanupDefaultAndCustom`: staging lands in the selected cache and cleans up in both modes.
- An existing private-staging test is adjusted to the new layout.

**Pros:**
- Covers the destructive paths under volume loss.

**Cons / risks:**
- Simulated volume loss relies on marker manipulation, not real unmounts.

### `internal/app/run.go` (Modified, +4 -0)

**Reason:** Cache location and memory guard: portable copies keep data and cache in a `TDrive-portable` folder next to the program.

**Changes:**
- `Run(assets, version)`: calls `datadir.ApplyPortableMode()` before anything resolves paths.

**Pros:**
- Enables portable use with no extra setup.

**Cons / risks:**
- A stray `TDrive-portable` folder next to the binary changes where data is read from.

### `internal/app/share.go` (Modified, +21 -6)

**Reason:** Fix "Share only opens files from the downloads folder" (upstream code): the share sheet must not hand session, credential or database files to other apps.

**Changes:**
- `errShareOutsideDownloads` error (wraps `fs.ErrPermission`).
- `ShareFile(path)`: the allowed root is now `downloadsDir()` only, instead of the whole data directory or visible storage; links are resolved on both sides before the containment check.

**Pros:**
- Restricts Share to the downloads folder, keeping private app data private.

**Cons / risks:**
- Files outside downloads that sharing used to accept are now refused, which is a behaviour change for mobile users.

### `internal/app/share_test.go` (Modified, +31 -0)

**Reason:** Test for the Share restriction.

**Changes:**
- `TestShareFileKeepsDataFilesOutsideDownloadsPrivate`: a data directory file and a link to it placed in downloads are both refused with permission denied.

**Pros:**
- Covers the link case.

**Cons / risks:**
- Skips the link part where symlinks are unavailable (often Windows).

### `internal/app/shared_copy_test.go` (Modified, +1 -1)

**Reason:** Copy to replaces Copy to My Drive, so the test uses the new folder listing API.

**Changes:**
- `TestSharedDriveFileCopiesIntoMyDrive...`: calls `ListCopyFolders(accountID, personalID, "")` instead of `ListSourceCopyFolders(accountID, "")`.

**Pros:**
- Keeps the existing shared copy test running on the new API.

**Cons / risks:**
- None notable.

### `internal/app/source_copy.go` (Modified, +2 -117)

**Reason:** Copy to (replaces Copy to My Drive): the My Drive only folder picker, list, cancel and retry methods move to the generic `copy_to.go` API; only the My Drive save path stays here.

**Changes:**
- `SourceCopyFolderPage` type: removed.
- `ListSourceCopyFolders(...)`, `CreateSourceCopyFolder(...)`: removed (replaced by `ListCopyFolders` and `CreateCopyFolder`).
- `CancelSourceCopies(...)`, `ListSourceCopies(...)`, `ListSourceCopyBatch(...)`, `RetrySourceCopy(...)`: removed (replaced by `ListCopies`, `CancelCopy`, `RetryCopy`).
- `SaveSourceCopies(...)`: now marks its batch as running through `sourceCopies.trackSave(batchID)`, so copy lists do not settle it as stranded.
- Unused `strings` import removed.

**Pros:**
- One copy API instead of two overlapping ones.

**Cons / risks:**
- Removes bound methods that upstream frontend code may still call; the bindings and frontend must change together.

### `internal/app/source_copy_test.go` (Modified, +7 -20)

**Reason:** Follows the removal of the My Drive only picker methods in Copy to.

**Changes:**
- `TestSourceCopyPickerKeepsMyDriveIndependentOfActiveDrive` renamed to `TestSaveSourceCopiesKeepsMyDriveIndependentOfActiveDrive`; now checks that `SaveSourceCopies` into the active shared drive is not started and that My Drive saves still work.
- `TestSaveSourceCopyOpensAfterSourceDisconnect`: reads receipts through `FileService().ListSourceCopyBatch` directly.

**Pros:**
- Keeps the cross-drive guarantee covered after the API change.

**Cons / risks:**
- Picker folder listing is no longer covered in this file.

### `internal/app/source_copy_work.go` (Modified, +8 -0)

**Reason:** Copy to: the shared copy work tracker now also tracks background operations, preflight refusals and running My Drive saves.

**Changes:**
- `sourceCopyWork` struct: new fields `running map[string]copyRun`, `notStarted map[string]copyRefusal`, `saving map[string]int`.

**Pros:**
- Lets the runner tell running, queued and stranded operations apart.

**Cons / risks:**
- More shared mutable state behind one mutex.

### `internal/app/transfer_state.go` (Modified, +165 -11)

**Reason:** Cache location and memory guard and Failed upload retry: logout and shutdown must stop and wait for every transfer before deleting temporary folders, and retries of failed picks need the staged copy after the picker original is gone.

**Changes:**
- `errTransferStopping` error and `transferShutdownTimeout` constant (55 s).
- `transferRun`: new `done` channel and `finishOnce`.
- `transferState`: new `runs` set, `stopping` flag and `retainedSources` map.
- `begin(ctx, kind)` / `beginExclusive(...)`: return a cancelled context or `errTransferStopping` while stopping, and register each run.
- `canceledTransfer(parent)`: new; a pre-cancelled transfer context.
- `stopAndWait(ctx)`: new; closes admission, cancels every run, waits for owners to finish cleanup, joins an existing drain and returns a function that reopens admission.
- `waitForTransferRuns(ctx, runs)`: new helper.
- `retainUploadSource`, `retainedUploadSource`, `takeRetainedUploadSource`, `forgetRetainedUploadCopy`, `takeRetainedUploadSources`: new; map removed picker paths to staged copies for retry.

**Pros:**
- No staged file is removed while an upload still reads it.
- A timed-out drain reopens admission instead of leaving transfers blocked.

**Cons / risks:**
- Logout and quit can wait up to 55 seconds for a stuck transfer.
- Concurrency logic (joining drains, generations) is subtle.

### `internal/app/transfer_state_test.go` (Modified, +146 -0)

**Reason:** Tests for transfer draining.

**Changes:**
- `TestStopAndWaitCancelsAndDrainsEveryTransferGeneration`: every run is cancelled and waited for.
- `TestStopAndWaitJoinsAnExistingDrain`: a second caller joins the active drain.
- `TestStopAndWaitTimeoutReopensAdmission`: a timeout reopens admission.

**Pros:**
- Covers the main concurrency cases.

**Cons / risks:**
- Timing-based tests can be sensitive on loaded CI machines.

### `internal/app/trash.go` (Modified, +31 -10)

**Reason:** Fix "Trash calls take the channel id": a permanent delete or empty trash request that arrives after a drive switch must not act on the newly selected drive.

**Changes:**
- `DeleteFromTrashPermanently(channelID, objectID)`: new `channelID` parameter, checked before purging.
- `EmptyTrash(channelID)`: new `channelID` parameter, checked before purging.
- `requireTrashChannel(channelID)`: new; refuses invalid ids and ids other than the active drive.

**Pros:**
- Prevents destroying another drive's trash because of a stale UI request.

**Cons / risks:**
- Signature change of two bound methods; frontend and bindings must update together, and upstream callers break.

### `internal/app/trash_sweep.go` (Modified, +11 -6)

**Reason:** Startup now runs more work and may call start twice; the trash sweep loop must not start twice or close a nil channel.

**Changes:**
- `startTrashSweep()`: returns early when already running and passes a local stop channel to `runTrashSweeps`.
- `stopTrashSweep()`: closes the captured channel only when set.

**Pros:**
- Idempotent start avoids duplicate sweep goroutines.

**Cons / risks:**
- None notable.

### `internal/app/trash_test.go` (Modified, +22 -0)

**Reason:** Test for the channel id check on permanent trash deletion.

**Changes:**
- `TestPermanentTrashDeletionRejectsMissingOrSwitchedDrive`: invalid ids and a non-active drive are refused for both `DeleteFromTrashPermanently` and `EmptyTrash`.

**Pros:**
- Covers both destructive entry points.

**Cons / risks:**
- None notable.

### `internal/app/updates.go` (Modified, +41 -0)

**Reason:** Fix "The updater no longer runs without a cache folder" and Cache location: updates must be stored under the selected cache and never in a fallback location when it is unavailable.

**Changes:**
- `(*UpdateService).initUpdater()`: disables automatic updates when the cache folder is unavailable or empty; passes `CacheDir` (`<cache>/updates`) and, for a custom cache, a `CacheValidator` that rechecks the volume, path and directory type.

**Pros:**
- Update payloads stay on the user's chosen drive and out of shared fallback folders.

**Cons / risks:**
- Users with an unavailable cache silently stop receiving automatic updates (only a console warning).

### `internal/app/updates_test.go` (Modified, +94 -0)

**Reason:** Tests for the updater cache handling.

**Changes:**
- `TestUpdaterUsesConfiguredCacheLocation`: updates go under the configured cache.
- `TestUpdaterDoesNotFallBackWhenCustomCacheIsUnavailable`: no updater with an unavailable custom cache.
- `TestUpdaterDoesNotFallBackWhenDefaultCacheOverlapsPersistentData`: no updater when the default cache overlaps app data.

**Pros:**
- Locks in the no-fallback rule.

**Cons / risks:**
- None notable.

### `internal/app/upload_retry_test.go` (Modified, +89 -0)

**Reason:** Failed upload retry: tests for retrying a failed phone pick from the staged copy TDrive kept.

**Changes:**
- `retainFailedStagedPick(t, a, content)`: helper that stages a pick, removes the original and records the retained copy.
- `TestFailedStagedPickRetriesFromStagedCopy`: a retry reads the staged copy.
- `TestReleaseUploadSourcesRemovesRetainedStagedCopy`: releasing removes the kept copy.

**Pros:**
- Covers the retry path and its cleanup.

**Cons / risks:**
- None notable.

### `internal/app/upload_staging.go` (Modified, +128 -10)

**Reason:** Failed upload retry: on phones, picks too large for the picker's own copy retry from the copy TDrive staged, so staged copies must be kept while a retry is possible and released otherwise.

**Changes:**
- `stageMobileUploadPaths(...)`: on failure abandons staged copies through `abandonStagedUploadSources` instead of always deleting them; small files no longer delete copies early.
- `abandonStagedUploadSources(staged, origins)`: new; keeps copies whose picker original is gone.
- `resolveRetainedUploadSources(paths)`: new; points a retry at the staged copy, or drops the old copy when a new pick reused the path.
- `settleStagedUploadSources(svc, originals, selected, failures, err)`: new; keeps a copy while its input can be retried, releases the rest.
- `releaseRetainedUploadSources(paths)`: new; releases kept copies, leaving them to the startup sweep when the file service is unavailable.
- `pickerSourceGone(path)`: new helper.
- `uploadSourceCopyDir(root, path)` / `isUploadSourceCopy(path)`: new; path checks extracted from `removeUploadSourceCopy`.

**Pros:**
- Failed phone uploads can be retried even after the picker's temporary file is gone.

**Cons / risks:**
- Kept copies use phone storage until retried, released or swept.
- More states (kept, released, swept) for staged files to reason about.

### `internal/app/url_archive_import.go` (Added, +87 -0)

**Reason:** Import from links: bound methods for Internet Archive items and collections, playlist paging and the import destination folder.

**Changes:**
- `BeginURLImportBatchFor(itemCount)`: starts a batch sized for the queue; up to 20 items uses the ordinary limits, larger Internet Archive selections get up to 1000 items.
- `ListURLImportPlaylistPage(listURL, start, expectedChannelID, preflightID)`: next page of a playlist or channel for "Load more", inside the preflight session.
- `ResolveArchiveItem(identifier, expectedChannelID, preflightID)`: lists one Internet Archive item for collection review.
- `ImportArchiveFileToDriveFS(identifier, entryPath, expectedSize, expectedMD5, name, parentID, encrypt, expectedChannelID, batchID)`: imports one reviewed archive file with manifest, size and MD5 checks.
- `CreateImportFolderForDrive(name, parentID, expectedChannelID)`: creates the destination folder, using the next free name ("name (2)") when a sibling already has it.

**Pros:**
- Large collection imports run under their own, larger batch caps.
- Reviewed size and MD5 are rechecked, so a changed item is not imported silently.

**Cons / risks:**
- 1000-item batches can keep the import queue and temporary folder busy for a long time.

### `internal/app/url_import_budget.go` (Added, +228 -0)

**Reason:** Import from links: a per-batch item and byte budget bounds how much one import review can download, and each batch has its own context so replacing it cancels its work.

**Changes:**
- Constants `urlImportBatchMaxItems` (20), `urlImportBatchMaxBytes`, `archiveImportBatchMaxItems` (1000), `archiveImportBatchMaxBytes`; byte caps leave room for every item at the per-file cap twice (a restarted download).
- Errors `errURLImportBatchUnavailable`, `errURLImportBatchLimit`, `errURLImportBatchItemsLimit`.
- `urlImportBatch` type with `bytesLimitError()` / `itemsLimitError()`; `newURLImportBatch(parent)`.
- `urlImportBatchBudget` type: owned by `App`, mutex protects counters only.
- `replace(parent)` / `replaceWithLimits(parent, maxItems, maxBytes)`: start a fresh batch and cancel the previous one, returning its id.
- `activeLocked(id)`, `end(id)` (ignores a replaced id), `contextFor(id)` (context without reserving budget).
- `acquire(id)`, `acquireReserved(id)`, `acquireBytes(id, reserveItem)`: reserve an item and return the remaining bytes, a charge callback and the batch context.
- `reserveItem(id)` / `charge(id, count)`: account browser-file items and written bytes.

**Pros:**
- Stale callbacks cannot charge a newer batch, and replacing a renderer cancels the old work.
- A refetch keeps its slot, so a failed prefetch does not consume a second item.

**Cons / risks:**
- Failed writes do not refund quota, which is conservative and can end a batch early after many partial failures.

### `internal/app/url_import_budget_test.go` (Added, +316 -0)

**Reason:** Tests for the link import batch budget.

**Changes:**
- `startTestURLImportBatch(t, budget)`: helper.
- `TestURLImportBatchBudgetAccountsCumulativeBytes`: bytes add up across items.
- `TestURLImportBatchBudgetFitsEveryItemAtTheFileCap`: the cap fits every item at the file cap.
- `TestURLImportBatchBudgetRefetchKeepsTheItemSlot`: refetch does not take another slot.
- `TestURLImportBatchBudgetContextForDoesNotReserveQuota`: preflight context costs nothing.
- `TestURLImportBatchBudgetEndIgnoresReplacedBatchID`: ending an old id leaves the new batch.
- `TestURLImportBatchBudgetEnforcesItemCountAndBrowserByteCharges`, `TestURLImportBatchBudgetCountsBrowserItemsAndBytes`: browser items and bytes count.
- `TestURLImportBatchBudgetReplaceCancelsOldBatchAndRejectsStaleCallbacks`: replacement cancels and rejects stale charges.
- `TestURLImportBatchReplaceDoesNotWaitForInFlightAttempt`: replacing does not block on a running download.

**Pros:**
- Thorough coverage of the accounting rules.

**Cons / risks:**
- None notable.

### `internal/app/url_import_prefetch.go` (Added, +317 -0)

**Reason:** Import from links: queued links download ahead of their turn so uploads and downloads overlap; the later import takes the staged file.

**Changes:**
- `urlPrefetchMaxPending` (2) and `errURLPrefetchBusy`.
- `URLImportRequest` type: URL, media and variant ids, reviewed name, parent, encryption, channel, batch, archive fields.
- `urlPrefetch` type with `progress`, `setStage`, `attach` (replays the latest progress to the import that takes it).
- `urlImportPrefetcher` type and `urlPrefetchRun` func type; `start(ctx, batchID, key, run)`, `take(batchID, key)`, `dropBatch(batchID)`.
- `refetchAfterFailedPrefetch(err)`: decides whether a failed prefetch is downloaded again at its turn.
- `discardURLPrefetchStaging(result)`, `urlImportPrefetchKey(request)`, `archiveImportPrefetchKey(identifier, entryPath)`, `urlImportName(override, downloaded)` (applies a reviewed name, keeping the extension).
- `urlRequestAcquirer(request)`, `ImportURLWithOptions(request)` (routes Telegram post links to `importTelegramPost`), `PrefetchURLImport(request)`, `PrefetchArchiveFile(...)`, `archiveAcquirer(...)`, `startURLPrefetch(...)`.
- `SetURLImportSpeedLimit(bytesPerSecond)`: shared download speed cap; 0 removes it.

**Pros:**
- Faster batches by overlapping download and upload.
- Unused prefetches are cancelled and their staging removed when the batch ends.

**Cons / risks:**
- Up to two extra downloads in flight increase disk and bandwidth use.
- Handover between prefetch and import adds concurrency paths that are hard to test exhaustively.

### `internal/app/url_import_prefetch_test.go` (Added, +214 -0)

**Reason:** Tests for link import prefetching.

**Changes:**
- `TestURLImportNameKeepsExtension`: reviewed names keep the downloaded extension.
- `stagePrefetchFile(t)`: helper.
- `TestURLImportPrefetcherHandsOverOnce`: a prefetch is taken only once.
- `TestURLImportPrefetcherBoundsPendingDownloads`: no more than two run ahead.
- `TestURLImportPrefetcherDropBatchRemovesUnusedStaging`: dropped batches remove staging.
- `TestURLImportPrefetcherCancelsWithBatch`: batch cancel stops prefetches.
- `TestRefetchAfterFailedPrefetch`: which errors trigger a refetch.
- `TestDiscardURLPrefetchStagingReleasesWorkspace`: discard releases the workspace.

**Pros:**
- Covers handover and cleanup.

**Cons / risks:**
- None notable.

### `internal/app/url_import_preflight.go` (Added, +78 -0)

**Reason:** Import from links: metadata lookups during review need their own cancellation, separate from the download budget batch.

**Changes:**
- `errURLImportPreflightUnavailable` error and `urlImportPreflightSession` type.
- `urlImportPreflightSessionManager` type with `begin(parent)`, `contextFor(id)` and `end(id)`.

**Pros:**
- Closing the review cancels slow lookups without touching queued downloads.

**Cons / risks:**
- None notable.

### `internal/app/url_import_preflight_test.go` (Added, +109 -0)

**Reason:** Tests for preflight sessions.

**Changes:**
- `TestURLImportPreflightSessionsAreIndependent`: ending one session leaves others.
- `TestURLImportPreflightSessionDoesNotReplaceAcquisitionBatch`: sessions do not affect the budget batch.
- `TestURLImportPreflightSessionInheritsAppCancellation`: app shutdown cancels sessions.
- `TestURLImportPreflightSessionRejectsEmptyAndUnknownIDs`: invalid ids are refused.

**Pros:**
- Small and focused.

**Cons / risks:**
- None notable.

### `internal/app/url_import_test.go` (Added, +34 -0)

**Reason:** Tests for `urlFailureName` in `app.go`, used in Failed uploads for links.

**Changes:**
- `TestURLFailureNameDoesNotExposeSignedQuery`: query strings (such as signed tokens) are not shown.
- `TestURLFailureNameHandlesInvalidAndRootURLs`: fallback names for invalid and root URLs.
- `TestURLFailureNameBoundsUnicodeWithoutBreakingUTF8`: long names are cut on rune boundaries.

**Pros:**
- Keeps link secrets out of failure reports.

**Cons / risks:**
- None notable.

### `internal/app/url_import_workspaces.go` (Added, +79 -0)

**Reason:** Import from links: `tdrive-url-import-*` workspaces must live exactly as long as something needs them, including across a restart for resumable uploads.

**Changes:**
- `trackImportWorkspace(dir)` / `releaseImportWorkspace(dir)`: mark a workspace in use so the 24 hour cleanup skips it.
- `retainImportWorkspace(dir)`: keep a workspace whose payload an unfinished resumable upload needs.
- `(*App).sweepRetainedImportWorkspaces()`: at startup removes retained workspaces that no upload job references.

**Pros:**
- A large interrupted link upload can resume after a crash.
- Leftover workspaces are cleaned once nothing references them.

**Cons / risks:**
- Retained payloads can take significant disk space until the upload resumes or is discarded.

### `internal/app/url_telegram_post.go` (Added, +238 -0)

**Reason:** Import from links: Telegram post links (`t.me/<channel>/<post>`) copy the post's attachment into My Drive.

**Changes:**
- Errors `errTelegramPostEncrypted` and `errTelegramPostNotFound`; constant `telegramPostPageSize` (10).
- `parseTelegramPostURL(raw)`: accepts `t.me` and `telegram.me` post and `/s/` preview links; refuses private `/c/` links, invites, bare channels and ids above `math.MaxInt32`.
- `isTelegramPostURL(raw)`.
- `telegramPostTarget` type and `findTelegramPost(ctx, rawURL, connect)`: resolves the channel and, when connected, the attachment.
- `resolveTelegramPostPreflight(ctx, rawURL)`: review without side effects; an unconnected channel is only named.
- `importTelegramPost(request)`: connects the channel if needed and copies the attachment into My Drive (reviewed folder when My Drive is open, else root); refuses vault encryption up front.
- `telegramPostMessage(err)` / `telegramPostBlockMessage(reason)`: user-facing error text.

**Pros:**
- Reuses the Telegram copy path, so no download and re-upload through the PC.
- Strict link parsing avoids misreading other Telegram URLs.

**Cons / risks:**
- Importing a post adds the channel to Telegram sources, which is a visible side effect.
- Encrypted import is not available for posts.

### `internal/app/url_telegram_post_test.go` (Added, +54 -0)

**Reason:** Tests for Telegram post links.

**Changes:**
- `TestParseTelegramPostURL`: accepted and refused link forms, including large ids.
- `TestTelegramPostImportRefusesEncryptionBeforeAnyWork`: an encrypted request fails before any network work.

**Pros:**
- Covers the parsing rules.

**Cons / risks:**
- Lookup and import against Telegram are not covered here.

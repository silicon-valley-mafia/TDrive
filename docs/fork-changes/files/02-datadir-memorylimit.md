# Cache location, cleanup and memory guard (backend/datadir, backend/memorylimit)

`backend/datadir` now owns everything about where TDrive keeps its cache and large temporary files. That covers user-selected cache folders on other volumes (with a volume marker), a separate large temporary files folder, portable mode, usage measurement and cleaning, a restart-time cleanup journal for old cache locations, and a deferred logout wipe. Every delete goes through a pinned `os.Root` and re-validates the volume, so a swapped or unplugged drive makes cleanup stop instead of deleting the wrong files. `backend/memorylimit` is a new package. It detects physical RAM per platform, turns a saved preference into a Go soft memory limit, and keeps a process-wide reservation budget with reclaimers so idle caches can give memory back. Both belong to feature 1 (Cache location and memory guard). Parts of datadir also support Import from links, Failed upload retry and the mounted drive encryption setting.

### `backend/datadir/cache_cleanup.go` (Added, +701 -0)

**Reason:** Cache location and memory guard: after the user moves the cache, the old cache folder has to be removed on the next start. The removal must be fail-closed and must not orphan unsent mounted-drive writes. This file holds that journal and the removal logic.

**Changes:**
- `CacheCleanupTarget` (type): Base (folder holding `TDrive`), Directory and Marker (empty for the OS default, required for a custom volume).
- `pendingCacheCleanupRecord` (type): journal record with failure count.
- `CurrentCacheCleanupTarget()`: new, snapshots the active cache base without creating directories.
- `ScheduleCurrentCacheCleanup()` / `ScheduleCacheCleanup(target)`: new, append a record to `pending-cache-cleanup.json` in the data folder. Existing records are kept, duplicates (same base and marker) are skipped, relative bases are refused.
- `PendingCacheStagingRoots(driveID)`: new, returns mount staging folders of previous cache locations still pending cleanup so mount recovery can read their files. Paths overlapping persistent data and the active cache are skipped.
- `CleanupPendingCacheLocations()`: new, startup consumer. Skips the active cache, requires the same marker on custom volumes, keeps records for unavailable volumes, and defers while old mount staging still has files.
- `CleanupPendingCacheLocationsAfterLogout()`: new, same consumer after a full logout, without preserving mount staging.
- `cleanupPendingCacheLocations`, `normalizeCacheCleanupTarget`, `readPendingCacheCleanup`, `writePendingCacheCleanup`, `quarantineInvalidPendingCacheCleanup`, `removePendingCacheCleanupFile`, `removePendingCacheTree`, `hasPendingMountStaging`, `validCacheCleanupDirectory`, `sameCacheCleanupDirectory`, `sameCacheCleanupPath`: internal helpers. An invalid journal is quarantined and processing continues. A record is dropped after five permanent failures. Removal never follows a symlinked `TDrive` child.

**Pros:**
- Old cache folders do not pile up after a move, and a record survives several moves before a restart.
- Fail-closed: a different or missing volume is left alone and retried later.
- Unsent mounted-drive writes in an old cache are recovered before the folder goes.

**Cons / risks:**
- 700 lines of path and identity logic; hard to review and maintain.
- Old cache folders can remain on disk for a long time if a volume never returns or staging never empties.

### `backend/datadir/cache_cleanup_recovery_test.go` (Added, +77 -0)

**Reason:** Cache location and memory guard; covers the fix that a previous cache's mount staging folder is not removed before recovery.

**Changes:**
- `TestPendingMountStagingKeepsCacheCleanupRecordUntilRecovery`: the cleanup record for an old cache stays while its mount staging still holds files, and is consumed after they are gone.

**Pros:**
- Guards against losing unsent mounted-drive writes.

**Cons / risks:**
- None notable.

### `backend/datadir/cache_location.go` (Added, +396 -0)

**Reason:** Cache location and memory guard: loads the saved cache folder (`cache-location.json`) shared by the GUI and the CLI daemon, and provides path overlap checks used to refuse unsafe folders.

**Changes:**
- `CacheLocationConfigName` (const `cache-location.json`), `maxCacheLocationPreferenceBytes` (4 KiB).
- `cacheLocationPreference` (type): saved base and marker.
- `LoadCustomCacheLocation()`: new, selects the saved cache root and runs startup cleanup. An unavailable or replaced volume stays as an explicit override and fails closed instead of falling back to the OS cache.
- `LoadCustomCacheLocationWithoutCleanup()`: new, same selection without removing old cache folders or running a pending logout wipe (for CLI commands that may run beside the app).
- `loadCustomCacheLocation(cleanup)`, `runStartupCacheCleanup()`, `failClosedCacheLocationPreference(path)`: internal. A malformed, oversized, symlinked or unreadable preference disables the cache.
- `PathsOverlap(a, b)`: new, checks lexical overlap and overlap through existing aliases (symlinks, junctions, mounts).
- `SameCacheDirectoryPath(a, b)`: new, recognizes aliases such as Windows short names and junctions while keeping distinct missing suffixes distinct.
- `sameDirectoryPath`, `samePathSpelling`, `existingPathIdentity` (type), `existingPathIdentities`, `pathsOverlapLexically`, `relativePathsOverlap`, `pathIsWithin`, `relativePathByIdentity`, `cacheLocationPathsOverlap`: internal helpers.

**Pros:**
- One loader for GUI and daemon, so both use the same cache.
- Refuses cache folders that overlap persistent data, including through junctions and case differences on Windows.

**Cons / risks:**
- A broken preference disables the cache entirely until the user fixes it; safe but can surprise users.
- Alias detection depends on platform file identity behaviour and is hard to test on every OS.

### `backend/datadir/cache_maintenance.go` (Added, +495 -0)

**Reason:** Cache location and memory guard: Settings > Storage shows usage per category, can clear stale files and checks a folder before it is chosen.

**Changes:**
- Constants `CacheCategoryThumbnails`, `CacheCategoryUpdates`, `CacheCategoryTemporary`, `CacheCategoryPhotoBackup`, `CacheCategoryMount`, `CacheCategoryOther`; `cacheCategoryOrder`.
- `StaleTemporaryAge` (24 h), `maxCacheWalkEntries` (500,000), `cacheHealthProbeBytes` (8 MiB), `MaxCacheMaxAgeDays` (3650) and related limits.
- `CacheCategoryUsage`, `CacheUsage` (types): size per category.
- `CacheCategoryClearable(category)`: new, only thumbnails, updates and temporary files are clearable.
- `cacheCategoryForEntry(name)`: classifies a direct child of the cache folder.
- `MeasureCacheUsage()`: new, walks the cache without following links; adds the large temporary files folder to temporary (`addStagedTemporaryUsage`, `measureCacheRoot`).
- `RemoveStaleCacheFiles(category, cutoff)`: new, removes regular files older than cutoff through the pinned root, skipping files and workspaces this process still uses and retained URL import workspaces (`removeStaleOnRoot`).
- `CacheHealth` (type), `CheckCacheHealth()`, `CheckDirectoryHealth(dir)`, `probeRoot`, `throughput`: write, sync, read back and remove a probe file, report throughput and free space.
- `CacheMaintenanceConfigName` (`cache-maintenance.json`), `CacheMaintenance` (type) with `Normalize()`, `LoadCacheMaintenance()`, `SaveCacheMaintenance(p)`: size and clean-up preferences.
- `readSmallRegularFile(path, limit)`, `writeSmallFileAtomic(dir, name, payload)`: bounded link-refusing read and atomic write, reused by other preference files.

**Pros:**
- Users see where space goes and can clear only data that is safe to lose.
- Live scratch files are protected regardless of age.

**Cons / risks:**
- Usage walks can be slow on very large caches (bounded by the entry cap, which may under-report).
- The health probe writes 8 MiB each time it runs.

### `backend/datadir/cache_maintenance_test.go` (Added, +351 -0)

**Reason:** Cache location and memory guard; tests usage, cleaning, preferences, staging and portable mode.

**Changes:**
- `TestMeasureCacheUsageGroupsCategories`: files land in the expected categories.
- `TestRemoveStaleCacheFilesKeepsRecentFiles`: only files older than the cutoff are removed.
- `TestCacheMaintenancePreferencesRoundTrip`: save then load returns normalized preferences.
- `TestCheckCacheHealthWritesAndCleansUp`: the probe reports success and leaves no file.
- `TestStagingDirectoryReceivesCacheTemps`: `CreateCacheTemp` uses the large temporary files folder when set.
- `TestMissingStagingFolderFallsBackToCache`: a missing staging folder falls back to the cache.
- `TestStagingRejectsDataDirectoryOverlap`: a staging folder inside the data folder is refused.
- `TestStagingRejectsSavedCacheDirectoryOverlap`: overlap with the saved cache folder is refused.
- `TestStagingRejectsCacheDirectoryOverlap`: overlap with the active cache folder is refused.
- `TestMeasureCacheUsageCountsTemporaryFilesFolder`: staging files count as temporary.
- `TestFindPortableRoot`: the portable folder is found next to the executable.

**Pros:**
- Covers the user-visible storage behaviour.

**Cons / risks:**
- None notable.

### `backend/datadir/cache_rigor_test.go` (Added, +747 -0)

**Reason:** Cache location and memory guard; stress and adversarial tests for the fail-closed cleanup and preference handling.

**Changes:**
- `TestStaleCleanKeepsLiveScratchFileWhateverItsAge`: an in-use scratch file is never aged out.
- `TestStaleCleanKeepsLiveWorkspaceAndRemovesItAfterRelease`: a tracked workspace is kept until released.
- `TestStaleCleanCoversTheTemporaryFilesFolder`: stale cleaning also covers the staging folder.
- `TestCacheCleaningAndUsageNeverFollowLinks`: cleaning and usage do not follow symlinks.
- `TestRemovedVolumeMarkerFailsClosedAndRecovers`: a removed marker disables cache use until restored.
- `TestCacheBaseReplacedByLinkIsRefused`: a cache base replaced by a link is refused.
- `TestConcurrentScratchLifecycleWithSweepsLeaksNothing`: concurrent create/remove with sweeps leaves no files or live records.
- `TestSelectionSwitchingDuringWritesNeverStrandsFiles`: switching selection while writing strands nothing.
- `TestConcurrentPreferenceWritesStayValid`: parallel preference writes always leave valid JSON.
- `TestPreferenceFilesRejectLinksOversizeAndJunk`: links, oversized and malformed preference files are refused.
- `TestPrepareStagingBaseRejectsUnsafeFolders`: unsafe staging bases are refused.
- `TestStagingFolderDisappearingFallsBackToCache`: a staging folder removed at runtime falls back to the cache.
- `TestLiveRecordPrunesForgottenNames`: the live record drops names whose files are gone when full.
- `TestPortableFolderMustBeWritable`: a read-only portable folder is not used.
- `TestHealthProbeLeavesNothingBehindOnFailure`: a failed probe removes its file.

**Pros:**
- Exercises races and filesystem tricks that unit tests usually miss.

**Cons / risks:**
- Concurrency and filesystem tests can be slow or flaky on some CI runners.

### `backend/datadir/datadir.go` (Modified, +1494 -17)

**Reason:** Cache location and memory guard: the cache base can now be a user-selected folder on another volume identified by a marker, and every create, open and remove of cache files has to stay bound to that volume and fail closed. URL import workspaces and health probes are added as owned temp prefixes.

**Changes:**
- Package doc rewritten to describe custom cache and staging.
- `CacheVolumeMarkerName` (`.tdrive-cache-volume`), `CacheVolumeMarkerMaxBytes` (1024): new constants.
- `ErrPathOutsideCache`, `ErrCacheUnavailable`: new errors.
- `cacheTempPrefixes`: adds `tdrive-health-` and `tdrive-url-import-`.
- Package state: adds `cacheMarker`, `cacheMarkerRequired`, `cacheUnavailable`.
- `SetCache(dir)`: changed, canonicalizes the base (`canonicalCacheBase`) without creating it.
- `SetCustomCache(dir, marker)`, `SetCacheUnavailable()`, `CustomCacheConfigured()`, `CacheOverrideConfigured()`, `CacheBase()`: new selection and state accessors.
- `CacheTraceEnabled()`, `LogCacheConfiguration(process)`, `LogCacheWrite(...)`, `LogTempFileWrite(...)`, `LogStagingWrite(...)`, `cacheSourceLabel`, `cacheWriteErrorAttrs`: new telemetry that logs resolved roots and write outcomes without file names.
- `OpenCacheFile(path)`: new, opens a file below the cache through the pinned root; `ErrPathOutsideCache` lets callers use their normal path.
- `Dir()`: changed to use `dataDirectoryPath`.
- `DefaultCachePath()`, `cacheDirectoryPath`, `defaultCachePath`: new, default path that rejects overlap with persistent data (symlinks, junctions, case-insensitive Windows paths) and separates Windows profiles.
- `ValidateCacheVolume()`, `validateCacheVolumeOnOpenBase`, `ReadCacheVolumeMarker(r)`, `validateCacheRoot`: new marker and base checks.
- `CacheDir()`: changed, refuses a missing custom base, a missing or different marker and symlinked roots instead of recreating them.
- `OpenCacheDir()`: new, returns the cache folder pinned as `os.Root`.
- `resolveDefaultCacheDir`, `resolveExistingPath`, `canonicalExistingDirectory`, `validateCacheBaseHandle`, `ensureCacheDirOnOpenBase`, `cacheFolderDescription`, `withCacheFolderError`: internal helpers; errors name the unavailable custom folder.
- `CreateCacheTemp(pattern)`: changed, uses the staging folder when set, otherwise the pinned cache root, and records the file as live.
- `CreateCacheDir(pattern)`, `createCacheDirOnRoot`, `createCacheTempOnRoot`: new private temp directory creation.
- `RemoveCacheTemp(file)`, `RemoveTempFile(file)`, `removeTempFile`: new, remove owned scratch files only if they are still the same file on a valid volume; source-local fallback files are handled by `RemoveTempFile`.
- `RemoveCacheDir(name)`, `RemoveCacheDirIfSame(name, info)`, `removeCacheDirOnRoot`, `removeAllOnRootWithRetry`, `cacheRemoveRetryDelays`: new direct-child removal bound to the opened volume, with retries.
- `cacheLocationUntrusted`, `relativeToCacheDir`, `relativePath`, `resolveDirectory`: internal helpers.
- `CleanupCacheTemps()`: changed, works through the pinned root, re-validates the volume, checks SameFile, skips retained URL import workspaces and also cleans the staging folder.

**Pros:**
- Cache files can move to another drive without risk of deleting files on a replaced volume.
- One package controls all cache writes, so other packages get the same safety.

**Cons / risks:**
- The file grew by about 1,500 lines; upstream changes to `datadir.go` will conflict.
- Behaviour change: an unavailable custom cache disables cache use rather than falling back, so thumbnails and temp-backed features stop until the drive returns.

### `backend/datadir/datadir_test.go` (Modified, +2936 -113)

**Reason:** Cache location and memory guard; covers the new selection, marker, overlap and removal rules. The seven upstream tests are kept and adapted to the new state reset.

**Changes:**
- Kept: `TestDirDefaultsToUserConfigDir`, `TestCacheDirDefaultsToUserCacheDir`, `TestOverridesAreIndependent`, `TestOverrideResolvedAtCallTime`, `TestCreateCacheTempUsesPrivateCacheOverride`, `TestCleanupCacheTempsRemovesOnlyOwnedScratchFiles`, `TestCleanupCacheTempsKeepsGoingWhenOneCannotBeRemoved` (adapted).
- `TestSameCacheDirectoryPathRecognizesDirectoryAliases`: aliases are equal, distinct suffixes are not.
- `TestCleanupPendingCacheLocationsQuarantinesInvalidJournalAndContinues`: a broken journal is set aside.
- `TestScheduleCacheCleanupRejectsRelativeBase`: relative bases are refused.
- `TestPendingCacheStagingRootsRejectsPersistentDataOverlap`: staging roots inside data are skipped.
- `TestPendingCacheStagingRootsSkipsActiveCacheLocation`: the active cache is not listed.
- `TestCurrentCacheCleanupTargetUsesResolvedDefaultCacheBase`: the snapshot uses the resolved default.
- `TestCleanupPendingCacheLocationsRemovesOnlyNonstandardWindowsProfileCache`: only the non-default Windows profile cache is removed.
- `TestCleanupPendingCacheLocationsRemovesPreviousCustomRoot`: an old custom root is removed.
- `TestLoadCustomCacheLocationWithoutCleanupKeepsScheduledCache`: the no-cleanup loader leaves old caches.
- `TestCleanupPendingCacheLocationsPreservesActiveNestedCache`: an active cache nested in an old one survives.
- `TestCleanupPendingCacheLocationsRetainsMarkerMismatchAndRetries`: a marker mismatch keeps the record.
- `TestCleanupPendingCacheLocationsSkipsSameBase`: the same base is not removed.
- `TestCleanupPendingCacheLocationsNeverFollowsSymlinkedTDriveChild`: a symlinked `TDrive` child is not followed.
- `TestCleanupPendingCacheLocationsRetainsUnavailableVolume`: a missing volume keeps its record.
- `TestCleanupPendingCacheLocationsDefersWhileMountStagingHasPendingFiles`: pending staging defers cleanup.
- `TestScheduleCacheCleanupPreservesConcurrentAppends`: parallel schedules keep all records.
- `TestScheduleCacheCleanupDoesNotDuplicateSameBaseAndMarker`: no duplicate records.
- `TestScheduleCacheCleanupAppendsRecordsAndDropsAfterFivePermanentFailures`: records drop after five failures.
- `TestCacheCleanupKeepsMissingVolumeUntilMountRecovery`: a missing volume is kept until mount recovery.
- `TestDefaultCacheDirRejectsMissingChildBelowSymlinkIntoPersistentData`: default cache via symlink into data is refused.
- `TestDefaultCacheDirRejectsMissingChildBelowWindowsJunctionIntoPersistentData`: same via junction.
- `TestLoadCustomCacheLocationRejectsWindowsJunctionBaseIntoPersistentData`: custom base junction into data refused.
- `TestLoadCustomCacheLocationRejectsWindowsCacheChildJunctionIntoPersistentData`: cache child junction into data refused.
- `TestDefaultCacheDirRejectsPersistentDataOverlap`: default cache overlapping data is refused.
- `TestDefaultCacheDirRejectsCaseInsensitiveWindowsOverlap`: case-only overlap on Windows is refused.
- `TestLoadCustomCacheLocationAppliesSavedBase`: a saved base is applied.
- `TestLoadCustomCacheLocationKeepsUnavailableOverrideFailClosed`: an unavailable base keeps the override.
- `TestLoadCustomCacheLocationRejectsMarkerMismatchWithoutFallback`: a different marker gives no fallback.
- `TestLoadCustomCacheLocationRejectsPersistentDataOverlap`: custom base overlapping data refused.
- `TestLoadCustomCacheLocationRejectsCacheSymlinkIntoPersistentData`: cache symlink into data refused.
- `TestLoadCustomCacheLocationRejectsSymlinkedBase`: symlinked base refused.
- `TestSetCacheCanonicalizesMissingLeafWithoutCreatingIt`: `SetCache` does not create the folder.
- `TestCacheSettersPreserveSymlinkBaseForFailClosedValidation`: setters keep a symlink so validation can refuse it.
- `TestLogTempFileWriteDistinguishesCacheAndSourceLocalStaging`: telemetry labels cache vs source-local files.
- `TestLogCacheConfigurationReportsWindowsEnvironment`: Windows environment roots are logged.
- `TestRemoveCacheDirRemovesOnlyDirectCacheChildren`: only direct children are removable.
- `TestCreateCacheDirUsesPrivateCacheOverrideAndRemovesSafely`: temp dirs are private and removable.
- `TestCreateCacheDirRejectsUnavailableCustomVolume`: no temp dir on a missing volume.
- `TestRemoveCacheDirIfSamePreservesReplacementDirectory`: a replaced directory is kept.
- `TestRemoveCacheDirStaysBoundToOpenedVolumeDuringMountPathSwap`: removal stays on the opened volume.
- `TestWindowsDefaultCacheKeepsConventionalProfilePath`: Windows default path unchanged.
- `TestWindowsDefaultCacheSeparatesDifferentAPPDATAProfiles`: separate profiles get separate caches.
- `TestWindowsDefaultCacheProfileHashIgnoresPathCase`: the profile hash ignores case.
- `TestValidateCacheVolumeIsReadOnlyAndChecksMarker`: validation writes nothing and checks the marker.
- `TestCacheDirDoesNotRecreateMissingCustomBase`: a missing custom base is not recreated.
- `TestCacheDirRequiresMatchingVolumeMarker`: the marker must match.
- `TestValidateCacheVolumeRejectsReplacedBaseHandle`: a replaced base handle is refused.
- `TestRemoveCacheTempRejectsFilesOutsideConfiguredCacheDirectory`: outside files are not removed.
- `TestCacheDirRejectsReplacedBaseBeforeCreatingCacheChild`: base replacement is detected before creating `TDrive`.
- `TestOpenCacheFileKeepsSelectedVolumeDescriptorAfterPathReplacement`: open stays on the original volume.
- `TestOpenCacheFileTreatsWindowsJunctionToCacheAsCacheOwned`: junction paths count as cache.
- `TestRemoveTempFileLeavesCacheFileWhenPreferenceMarkerIsUntrusted`: untrusted marker keeps the file.
- `TestOpenCacheFileTreatsWindowsFileSymlinkToJunctionBackedCacheAsCacheOwned`: file symlink to junction cache counts as cache.
- `TestOpenCacheFileReportsOutsidePath`: outside paths return `ErrPathOutsideCache`.
- `TestCreateCacheTempReturnsAbsoluteNameAndRemovesSafely`: temp names are absolute and removable.
- `TestCreateCacheTempUsesOpenedCacheDirectoryAfterPathReplacement`: temp creation stays on the opened folder.
- `TestCacheDirRejectsOversizedVolumeMarker`: oversized markers are refused.
- `TestCacheDirRejectsCustomRootWithoutRecordedMarker`: a custom root needs a recorded marker.
- `TestCacheDirRejectsSelectedBaseSymlink`: base symlink refused.
- `TestCacheDirRejectsMarkerSymlink`: marker symlink refused.
- `TestCacheDirRejectsCacheRootSymlink`: cache root symlink refused.
- `TestLoadCustomCacheLocationSupportsUnicodeLongWindowsBase`: long Unicode Windows paths work.
- `TestCacheDirAcceptsMatchingVolumeMarker`: matching marker accepted.
- `TestCacheDirRejectsDifferentVolumeMarker`: different marker refused.
- `TestCustomCacheConfiguredDistinguishesPlatformOverrides`: mobile overrides are not custom selections.
- `TestOpenCacheFileDoesNotUseDefaultCacheWhenPreferenceIsUnavailable`: no default fallback.
- `TestRemoveTempFileLeavesFileWhenCachePreferenceIsUnavailable`: no removal when unavailable.
- `TestCacheBaseReportsConfiguredOverride`: `CacheBase` returns the override.
- `TestCleanupCacheTempsStopsWhenCustomVolumeIdentityChanges`: cleanup stops on volume change.
- `TestCreateCacheTempRejectsUnavailableCustomVolume`: no temp on a missing volume.
- `TestRemoveCacheTempRemovesFileWhenCacheVolumeIsValid`: normal removal works.
- `TestRemoveCacheTempLeavesFileWhenCacheVolumeChanges`: volume change keeps the file.
- `TestRemoveCacheTempDoesNotRemoveReplacedPath`: a replaced path is not removed.
- `TestRemoveTempFileRemovesExternalFallbackWhenCacheVolumeIsUnavailable`: source-local temps still go.
- `TestRemoveTempFilePreservesCacheTempWhenVolumeIdentityChanges`: cache temps kept on identity change.
- `TestLoadCustomCacheLocationFailsClosedForMalformedPreference`: malformed preference disables cache.
- `TestLoadCustomCacheLocationDisablesCacheWhenPreferenceDirectoryIsUnavailable`: unreadable data folder disables cache.
- `TestLoadCustomCacheLocationRejectsRelativeBase`: relative base refused.
- `TestLoadCustomCacheLocationOverridesWindowsLocalAppData`: custom base overrides LOCALAPPDATA.
- `TestLoadCustomCacheLocationKeepsDefaultWhenPreferenceIsAbsent`: no file keeps the default.
- `TestLoadCustomCacheLocationRejectsOversizedPreference`: oversized preference refused.
- `TestLoadCustomCacheLocationRejectsSymlinkedPreference`: symlinked preference refused.
- `TestRemoveTempFileCleansSourceLocalTempThroughSymlinkedDirectory`: source-local temps removed via symlinked dir.
- `TestCreateCacheTempErrorNamesUnavailableCustomCacheFolder`: the error names the folder.
- `TestOpenCacheDirKeepsSelectedVolumeDescriptorAfterPathReplacement`: `OpenCacheDir` stays on the original volume.

**Pros:**
- Broad coverage of the fail-closed rules on Linux, macOS and Windows paths.

**Cons / risks:**
- Very large test file; Windows-only tests (junctions, short names) only run on Windows CI.
- Upstream edits to the original seven tests will conflict.

### `backend/datadir/free_space_other.go` (Added, +10 -0)

**Reason:** Cache location and memory guard: low space warnings need free space per platform; this is the fallback build.

**Changes:**
- `FreeSpace(string)`: returns an "unavailable on this platform" error on platforms other than Linux, macOS and Windows.

**Pros:**
- Keeps the package building everywhere.

**Cons / risks:**
- No low space warning on those platforms.

### `backend/datadir/free_space_unix.go` (Added, +19 -0)

**Reason:** Cache location and memory guard: free space for the folder that is short, on Linux and macOS.

**Changes:**
- `FreeSpace(path)`: `statfs` Bavail times Bsize, capped at 2^62.

**Pros:**
- Reports space available to the user, not root.

**Cons / risks:**
- Relies on Go's implied tags (Android satisfies `linux`, iOS satisfies `darwin`) to cover mobile; worth knowing when editing the tag.

### `backend/datadir/free_space_windows.go` (Added, +22 -0)

**Reason:** Cache location and memory guard: free space on Windows.

**Changes:**
- `FreeSpace(path)`: `GetDiskFreeSpaceEx` available bytes, capped at 2^62.

**Pros:**
- Honours per-user quotas.

**Cons / risks:**
- None notable.

### `backend/datadir/integration_url_import_test.go` (Added, +90 -0)

**Reason:** Import from links: link import workspaces live in the large temporary files folder and crash cleanup must handle them safely.

**Changes:**
- `TestLargeTempDirPrefersTheTemporaryFilesFolder`: `LargeTempDir` returns the staging folder when usable.
- `TestCrashCleanupRemovesURLImportWorkspacesOnly`: startup cleanup removes `tdrive-url-import-*` folders and nothing else.
- `TestURLImportCleanupRespectsAMissingVolume`: cleanup does nothing when the volume is missing.

**Pros:**
- Confirms recursive removal is limited to link import workspaces.

**Cons / risks:**
- None notable.

### `backend/datadir/live_temps.go` (Added, +106 -0)

**Reason:** Cache location and memory guard: age-based cleaning must not remove scratch files or link import workspaces that a slow transfer still uses.

**Changes:**
- `maxLiveCacheEntries` (4096) and the in-process record.
- `markLiveCacheEntry`, `pruneLiveCacheEntriesLocked`, `releaseLiveCacheEntry`, `liveCacheEntry`, `liveCacheEntryCount`: internal record handling; prunes names whose files are gone when full.
- `TrackCacheWorkspace(path)` / `ReleaseCacheWorkspace(path)`: new, register and forget workspaces created by callers (URL import, browser drops).
- `ReleaseCacheTemp(file)`: new, forgets a scratch file moved elsewhere.

**Pros:**
- A day-long upload keeps its scratch file even past the 24 hour age.

**Cons / risks:**
- Per-process only; the CLI cannot see it, so `tdrive cache clear temporary` must refuse while TDrive runs.
- Callers that forget to release leave entries until pruned.

### `backend/datadir/logout_cache_wipe.go` (Added, +103 -0)

**Reason:** Cache location and memory guard: a full logout wipes old thumbnails and photo staging; if the cache drive is unplugged the wipe finishes when it returns.

**Changes:**
- `logoutWipeAreas`: `thumbnails`, `photo-backup-stage`, `photo-backup-desktop`.
- `pendingLogoutWipe` (type).
- `ScheduleLogoutCacheWipe(names)`: new, records folders a logout could not remove in the data folder; no-op for an empty list.
- `RunPendingLogoutCacheWipe()`: new, removes recorded folders; failures stay recorded.
- `readPendingLogoutWipe`, `writePendingLogoutWipe`: internal.

**Pros:**
- The previous account's cached data does not linger on a removable drive.

**Cons / risks:**
- Leftovers stay until a later start with the drive attached.

### `backend/datadir/logout_cache_wipe_test.go` (Added, +64 -0)

**Reason:** Cache location and memory guard; tests the deferred logout wipe.

**Changes:**
- `TestPendingLogoutCacheWipeRemovesLeftoversOnce`: recorded folders are removed and the record is cleared.
- `TestScheduleLogoutCacheWipeIgnoresNothingToDo`: an empty list writes no record.

**Pros:**
- Covers both paths.

**Cons / risks:**
- None notable.

### `backend/datadir/mount_preferences.go` (Added, +56 -0)

**Reason:** Mounted drive encryption setting: the GUI and the CLI daemon share the "Encrypt new files saved to the mounted drive" choice.

**Changes:**
- `MountPreferencesConfigName` (`mount-preferences.json`).
- `MountPreferences` (type): `PlaintextNewFiles bool` (zero value keeps encryption on).
- `LoadMountPreferences()`: new, defaults when missing or on error.
- `SaveMountPreferences(p)`: new, atomic write.

**Pros:**
- Safe default: errors keep mounted writes encrypted.

**Cons / risks:**
- None notable.

### `backend/datadir/mount_preferences_test.go` (Added, +35 -0)

**Reason:** Mounted drive encryption setting.

**Changes:**
- `TestMountPreferencesDefaultToEncryptionAndPersist`: defaults to encryption and round-trips a saved value.

**Pros:**
- Locks in the safe default.

**Cons / risks:**
- None notable.

### `backend/datadir/portable.go` (Added, +132 -0)

**Reason:** Cache location and memory guard: portable copies keep data and cache in a `TDrive-portable` folder next to the executable and show the same restart hint.

**Changes:**
- `PortableDirName` (`TDrive-portable`).
- `ApplyPortableMode()`: new, switches data and cache to the portable folder when present and writable.
- `preparePortableDir(dir)`: creates the folder and proves it is writable.
- `PortableRoot()`, `PortableIssue()`: new, report the active folder or why it was not used.
- `portableCandidates()`, `findPortableRoot(candidates)`: look next to the binary, `TDrive.app` or the AppImage.

**Pros:**
- Enables running from a USB stick without touching the profile.

**Cons / risks:**
- A second copy with its own data can confuse users; recovery code must not touch the installed copy's staging (handled elsewhere).

### `backend/datadir/retained_workspaces.go` (Added, +133 -0)

**Reason:** Import from links: a staged link payload above 2 GB is kept across a crash so its resumable upload can continue.

**Changes:**
- `urlImportWorkspacePrefix` (`tdrive-url-import-`), `retainedWorkspaceMarker` (`.tdrive-retained`).
- `isURLImportWorkspace(name)`, `workspaceRetainedOnRoot(root, name)`: internal checks.
- `RetainCacheWorkspace(dir)`: new, marks a link import workspace as needed; refuses other folders.
- `RetainedCacheWorkspaces()`: new, lists marked workspaces.
- `RetainedWorkspacePayloads(dir)`: new, lists payload files except the marker.
- `RemoveRetainedCacheWorkspace(dir)`: new, removes a workspace no upload needs.

**Pros:**
- Large link downloads are not repeated after a crash.

**Cons / risks:**
- Marked workspaces use disk until the app reconciles them with the upload journal.

### `backend/datadir/retained_workspaces_test.go` (Added, +119 -0)

**Reason:** Import from links; tests workspace retention.

**Changes:**
- `TestStaleCleanKeepsTrackedURLImportWorkspace`: a tracked workspace survives stale cleaning.
- `TestRetainedURLImportWorkspaceSurvivesCleanup`: a marked workspace survives startup cleanup.
- `TestRetainCacheWorkspaceRefusesOtherDirectories`: only link import workspaces can be marked.

**Pros:**
- Covers the crash-resume guarantee.

**Cons / risks:**
- None notable.

### `backend/datadir/staging.go` (Added, +296 -0)

**Reason:** Cache location and memory guard: a separate large temporary files folder can be set; it must not sit inside the current or saved cache folder.

**Changes:**
- `StagingLocationConfigName` (`staging-location.json`), `stagingDirName` (`TDrive-temp`), `stagingPreference` (type).
- `StagingDir()`, `setStagingDir`: active staging folder ("" means cache).
- `SavedStagingBase()`: new, the configured folder whether active or not.
- `LoadStagingLocation()`: new, activates the saved folder or returns why it is unavailable.
- `PrepareStagingBase(base)`: new, validates a chosen folder (no overlap with data or cache, no links) and creates the private subfolder.
- `SaveStagingLocation(base)`: new, saves the choice; applies after restart.
- `savedCacheDirectory()`, `StagingOverlapsCacheDirectory(dir)`: overlap checks with the active or saved cache.
- `openStagingRoot`, `createStagingTemp`, `stagingOwnsTemp`, `cleanupStagingTemps`: pinned creation and cleanup in the staging folder.
- `LargeTempDir()`: new, returns the staging folder when usable, otherwise the cache folder.

**Pros:**
- Big downloads can use a large scratch disk while thumbnails stay on a fast SSD.
- Falls back to the cache if the disk is missing.

**Cons / risks:**
- Another location to validate and clean; a missing disk silently moves large files to the cache drive.

### `backend/datadir/url_import_workspace_remove.go` (Added, +39 -0)

**Reason:** Import from links: workspaces are only removed after checking they really are link import workspaces.

**Changes:**
- `ErrNotURLImportWorkspace`: new error.
- `URLImportWorkspaceFor(payload)`: new, returns the `tdrive-url-import-*` folder directly holding payload; refuses empty, relative or unexpected paths.
- `RemoveURLImportWorkspaceFor(payload)`: new, removes that workspace.

**Pros:**
- Prevents removing the working directory or an unrelated folder from a bad path.

**Cons / risks:**
- None notable.

### `backend/datadir/url_import_workspace_remove_test.go` (Added, +64 -0)

**Reason:** Import from links.

**Changes:**
- `TestRemoveURLImportWorkspaceForRemovesOnlyTheWorkspace`: removes the workspace and nothing around it.
- `TestRemoveURLImportWorkspaceForRefusesUnexpectedPaths`: empty, relative and non-workspace paths are refused.

**Pros:**
- Covers the safety check.

**Cons / risks:**
- None notable.

### `backend/datadir/writepaths_test.go` (Added, +3895 -0)

**Reason:** Cache location and memory guard: a harness that measures where uploads, downloads, previews, thumbnails and mount writes put bytes on disk, with the default and a custom cache, to prove nothing escapes the selected cache and temps are cleaned.

**Changes:**
- `TestWritePathHarnessMeasuresDefaultAndCustomCacheTemp`: cache temps land in the selected cache.
- `TestWritePathHarnessRestoresDatadirOverrides`: the harness restores global state.
- `TestWritePathHarnessMeasuresSmallUploadDefaultAndCustom`: small upload write paths.
- `TestWritePathHarnessMeasuresMultipartUploadDefaultAndCustom`: multipart upload write paths.
- `TestWritePathHarnessEncryptedMultipartSourceLocalStagingAndCacheOverride`: encrypted multipart staging location.
- `TestWritePathHarnessMeasuresEncryptedAndPlainUploadDefaultAndCustom`: encrypted vs plain upload paths.
- `TestWritePathHarnessLowMemoryUploadDoesNotSpill`: low memory upload writes no extra disk.
- `TestWritePathHarnessCanceledEncryptedUploadCleansCiphertextTemp`: cancel removes ciphertext temp.
- `TestWritePathHarnessTelegramFailureCleansEncryptedCiphertextTemp`: Telegram failure removes ciphertext temp.
- `TestWritePathHarnessCanceledDownloadRemovesDestinationLocalTemp`: cancelled download cleans its temp.
- `TestWritePathHarnessEncryptedDownloadCancellationRemovesCipherAndFinalTemps`: encrypted download cancel cleans both temps.
- `TestWritePathHarnessFolderDownloadCancellationRemovesStagingAndFileTemps`: folder download cancel cleans temps.
- `TestWritePathHarnessImagePreviewAndVideoRangeCacheDoNotWriteDisk`: previews and video range cache stay in memory.
- `TestWritePathHarnessThreeConcurrentUploadsAndPreview`: concurrent uploads plus preview stay bounded.
- `TestWritePathHarnessImageAndVideoThumbnailCachesUseSelectedCache`: thumbnails go to the selected cache.
- `TestWritePathHarnessFailedVideoThumbnailRemovesPartialFrameAndWorkspace`: failed video thumbnail cleans up.
- `TestWritePathHarnessRenditionPreparationUsesSelectedCache`: renditions use the selected cache.
- `TestWritePathHarnessWebDAVPutAndMountStagingUseSelectedCache`: WebDAV PUT and mount staging use the selected cache.
- `TestWritePathHarnessMeasuresArchiveImportDefaultAndCustom`: archive import paths.
- `TestWritePathHarnessCustomCacheFullStopsEncryptedUploadWithoutFallback`: a full custom cache stops the upload instead of writing elsewhere.
- `TestWritePathHarnessCrashRestartCleansOnlyOwnedCacheTemps`: restart cleanup removes only owned temps.

**Pros:**
- End-to-end evidence that every write path honours the cache choice.

**Cons / risks:**
- Nearly 3,900 lines touching many packages; any refactor elsewhere can break it.
- Slower than unit tests.

### `backend/memorylimit/budget.go` (Added, +183 -0)

**Reason:** Cache location and memory guard: uploads, downloads, previews, mount staging and the video cache share one memory budget so their working sets are admitted before allocation instead of failing the process.

**Changes:**
- `ErrReservationTooLarge`: new error for a request larger than the whole limit.
- `Budget` (type): mutex, condition variable, limit, used bytes and reclaimer list.
- `Reservation` (type): admitted bytes; `Release()` is idempotent.
- `NewBudget(limit)`: new isolated budget (tests, package-owned budgets).
- `processBudget` / `ProcessBudget()`: process-wide singleton, starting at 70% of the 128 MiB desktop fallback.
- `(*Budget).Limit()`, `Used()`: accessors, nil-safe.
- `(*Budget).SetLimit(limit)`: changes the ceiling and wakes waiters; existing reservations stay valid when lowered.
- `(*Budget).TryReserve(bytes)`: non-blocking admission.
- `(*Budget).Reserve(ctx, bytes)`: first tries reclaimers, rejects requests above the limit, then waits until there is room or ctx is cancelled (via a `context.AfterFunc` broadcast).
- `(*Reservation).Release()`: returns bytes once; defensive reset to zero on inconsistent accounting.
- `notifyLocked`, `condLocked`: internal helpers.

**Pros:**
- Bounds TDrive-managed working memory across all transfer types.
- Cancellation-aware waiting; impossible requests fail fast.

**Cons / risks:**
- A caller that forgets `Release` leaks budget and can stall other work.
- Covers only Go allocations that reserve; WebView, mpv and native decoders are outside it.

### `backend/memorylimit/budget_test.go` (Added, +378 -0)

**Reason:** Cache location and memory guard; tests budget admission and waiting.

**Changes:**
- `TestBudgetTryReserveAndRelease`: reserve, refuse when full, release frees room.
- `TestBudgetReserveWaitsAndHonorsCancellation`: `Reserve` waits and returns on ctx cancel.
- `TestBudgetRejectsImpossibleRequestAndWakesAfterLimitChange`: too-large requests fail; waiters wake after `SetLimit`.
- `TestBudgetStressReservationsNeverExceedLimit`: concurrent reservations never exceed the limit.
- `TestBudgetLimitDecreaseBelowUsageBlocksUntilRelease`: lowering below usage blocks new reservations until release.
- `TestBudgetWaiterWakesInsideSynctestBubble`: waiters work inside a `testing/synctest` bubble.
- `TestBudgetWaiterSurvivesLimitDecreaseWithinStartingLimit`: a waiting request is not invalidated by a later decrease.
- `TestBudgetWaiterCanBeCancelledAfterLimitDecrease`: such a waiter can still be cancelled.

**Pros:**
- Covers concurrency and limit changes.

**Cons / risks:**
- Depends on `testing/synctest`, which needs a recent Go version.

### `backend/memorylimit/detect_darwin.go` (Added, +24 -0)

**Reason:** Cache location and memory guard: macOS and iOS physical RAM detection (`hw.memsize`).

**Changes:**
- `DetectPhysicalRAM()`: reads `hw.memsize` with `unix.SysctlUint64`; zero is an error. The comment explains why `unix.Sysctl` (string form) dropped a byte and always failed.

**Pros:**
- Correct 64-bit read on Apple platforms.

**Cons / risks:**
- None notable.

### `backend/memorylimit/detect_darwin_test.go` (Added, +17 -0)

**Reason:** Cache location and memory guard; guards the macOS detection.

**Changes:**
- `TestDetectPhysicalRAMReadsMemsize`: detection returns a non-zero value on macOS.

**Pros:**
- Catches a regression to the string-based sysctl.

**Cons / risks:**
- Only runs on darwin builds.

### `backend/memorylimit/detect_linux.go` (Added, +22 -0)

**Reason:** Cache location and memory guard: Linux and Android RAM detection.

**Changes:**
- `DetectPhysicalRAM()`: `unix.Sysinfo` Totalram times Unit, with zero and overflow checks.

**Pros:**
- No file parsing; works on Android.

**Cons / risks:**
- Reports host RAM, not a container cgroup limit.

### `backend/memorylimit/detect_other.go` (Added, +9 -0)

**Reason:** Cache location and memory guard: fallback for other platforms.

**Changes:**
- `DetectPhysicalRAM()`: returns an unsupported error, so `Calculate` uses the safe default.

**Pros:**
- Keeps the package building everywhere.

**Cons / risks:**
- None notable.

### `backend/memorylimit/detect_windows.go` (Added, +42 -0)

**Reason:** Cache location and memory guard: Windows RAM detection.

**Changes:**
- `memoryStatusEx` (type): mirror of `MEMORYSTATUSEX`.
- `globalMemoryStatusEx`: lazy `kernel32.dll` proc.
- `DetectPhysicalRAM()`: calls `GlobalMemoryStatusEx` and returns `totalPhys`; zero or a failed call is an error.

**Pros:**
- No cgo needed.

**Cons / risks:**
- Hand-written struct layout must match the Win32 definition.

### `backend/memorylimit/limit.go` (Added, +316 -0)

**Reason:** Cache location and memory guard: turns the saved memory preference (`memory-limit.json`) into a Go soft memory limit and the budget ceiling, with platform-aware bounds.

**Changes:**
- `MiB`, `PreferenceFileName` (`memory-limit.json`).
- `Mode` (type) with `ModeAuto`, `ModeLow`, `ModeBalanced`, `ModeHigh`, `ModeCustom`.
- `ErrInvalidMode`, `ErrCustomBelowFloor`, `ErrCustomAboveMax`, `ErrCustomUnavailable`.
- `Preference` (type): mode and `custom_mib`.
- `Effective` (type): preference, physical, effective, max and minimum custom MiB, mobile, RAM known, reason text.
- Tuning constants: desktop Auto 10% of RAM (max 15%, cap 2048 MiB, presets 256/512/1024, fallback 128); mobile Auto 5% (max 8%, cap 512 MiB, presets 96/192/384, fallback 64).
- `Calculate(pref, physicalBytes, mobile)`: new, resolves the mode against RAM; unknown RAM uses the fallback and disables Custom; percentages are computed in MiB to avoid overflow.
- `percentage`, `modeLabel`: helpers.
- `Apply(settings)`: new, calls `debug.SetMemoryLimit` and sets the process budget to 70% of the effective limit.
- `ReadPreference(path)`: new, reads through `os.Root`, refuses symlinks, files over 4 KiB, non-objects and trailing JSON; a missing file means Auto.
- `ResolveFromFile(path, mobile)`: new, falls back to Auto on a bad file or value and reports the error.
- `ApplyFromFile(path, mobile)`: new, resolve then apply.

**Pros:**
- Sensible defaults on low-RAM phones and large desktops; a corrupt file never blocks startup.
- Pure `Calculate` is easy to test.

**Cons / risks:**
- The Go soft limit can increase GC work under pressure, trading CPU for memory.
- The fixed percentages and caps may need tuning per device class.

### `backend/memorylimit/limit_test.go` (Added, +242 -0)

**Reason:** Cache location and memory guard; tests limit calculation and preference reading.

**Changes:**
- `TestCalculateAutoUsesPlatformShareAndClamp`: Auto uses the platform share and the cap.
- `TestCalculateAutoAndPresetsOnLowRAM`: Auto and presets are clamped to the max on small devices.
- `TestCalculateCustomFloorAndCeiling`: Custom below the floor or above the max is refused.
- `TestCalculateUnknownRAMUsesSafeDefault`: unknown RAM uses the fallback.
- `TestCalculateRejectsUnknownModeAndCustomUnavailable`: a bad mode and Custom without known RAM are refused.
- `TestCalculateUsesFallbackForZeroPhysicalRAM`: zero RAM means fallback.
- `TestMobileMaximumIsHardCappedAt512MiB`: the mobile max never exceeds 512 MiB.
- `TestApplySetsValidatedGoSoftMemoryLimitAndTransientBudget`: `Apply` sets the Go limit and the 70% budget.
- `TestReadPreferenceDefaultsToAutoAndRejectsNonObjects`: a missing file is Auto; non-objects are refused.
- `TestReadPreferenceLoadsCustomMebibytes`: Custom MiB is read.
- `TestCalculateSaturatesExtremePhysicalMemoryWithoutOverflow`: huge RAM values do not overflow.

**Pros:**
- Covers every mode and edge value.

**Cons / risks:**
- The `Apply` test changes process-global runtime settings and must restore them.

### `backend/memorylimit/reclaim.go` (Added, +60 -0)

**Reason:** Cache location and memory guard, plus the media fixes: opening an image or streaming HLS can drop cached video blocks instead of failing for memory, and transfers no longer wait forever on memory held by an idle video cache.

**Changes:**
- `Reclaimer` (type): `func(need uint64)` that frees cached memory.
- `reclaimerEntry` (type).
- `(*Budget).AddReclaimer(fn)`: new, registers a reclaimer and returns an idempotent unregister function.
- `(*Budget).TryReserveReclaiming(bytes)`: new, tries `TryReserve`, then asks each reclaimer to make room and retries; skips requests above the limit.

**Pros:**
- Idle caches give memory back instead of blocking active work.

**Cons / risks:**
- Reclaimers run without the budget lock and must not re-enter; a slow reclaimer delays admissions.

### `backend/memorylimit/reclaim_test.go` (Added, +73 -0)

**Reason:** Cache location and memory guard; tests reclaiming.

**Changes:**
- `TestReserveReclaimsBeforeWaiting`: `Reserve` asks reclaimers before blocking.
- `TestTryReserveReclaimingAsksReclaimersForRoom`: reclaimers are called and the retry succeeds.
- `TestTryReserveReclaimingSkipsImpossibleRequests`: requests above the limit do not trigger reclaimers.

**Pros:**
- Locks in the no-deadlock behaviour with idle caches.

**Cons / risks:**
- None notable.


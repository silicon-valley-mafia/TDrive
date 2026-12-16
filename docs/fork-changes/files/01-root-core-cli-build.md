# Repository root, CI, backend core, CLI and platform builds

This area covers the repository root (CI workflow, Go module versions, README, a gofmt guard test), the shared backend building blocks (auth logout, core path resolution, random-access decryption, the CLI daemon and the single-instance process lock), the `tdrive` CLI commands, and the Android, iOS and Windows build files. Most changes support the cache location and memory guard feature, the import from links feature, the name conflict rules and the mounted drive encryption setting. The Android, iOS and Windows changes are hardening fixes to code that also exists upstream.

### `.github/appimage-smoke.Dockerfile` (Modified, +3 -1)

**Reason:** CI reliability. The AppImage smoke image install step failed on transient Ubuntu mirror errors.

**Changes:**
- `RUN apt-get ... update`: now passes `Acquire::Retries=3`, `Acquire::http::Timeout=20` and `APT::Update::Error-Mode=any`, so mirror errors are retried and a partial package index fails the build instead of being used.

**Pros:**
- Fewer spurious CI failures from mirror hiccups.
- `Error-Mode=any` prevents installing from an incomplete index.

**Cons / risks:**
- None notable; a persistently broken mirror still fails, now slightly later.

### `.github/workflows/ci.yml` (Modified, +56 -2)

**Reason:** Supports the cache location and memory guard feature (new packages and native cache tests) and makes CI runs cheaper and easier to diagnose.

**Changes:**
- `concurrency`: new top-level group per workflow and pull request with `cancel-in-progress: true`, so a newer push cancels stale runs.
- Go package list: adds `./backend/datadir` and `./backend/thumbnail`.
- Step "Upload cache location feature screenshot": new, uploads `frontend/test-results/**/cache-location-*.png` as artifact `cache-location-feature-demo` (14 days, ignored if missing).
- Step "Run targeted race tests": now expands `./internal/...` without `TDrive/internal/app`, runs the race tests on that list, then runs `./internal/app` once more with `-race -v` so individual test names are printed.
- Step "Run native cache, auth logout, and media workspace tests": new, runs `./backend/datadir ./backend/auth ./backend/thumbnail ./backend/media` on every native desktop runner (Windows, macOS, Linux), because cache storage relies on `os.Root` and platform filesystem behaviour.
- AppImage smoke build: now creates a temporary BuildKit builder with the `network.host` entitlement, builds with `docker buildx build --allow network.host --network host --load`, and removes the builder on exit. The image still runs with `--network none` later.

**Pros:**
- Cache code is exercised on Windows and macOS, where `os.Root` and volume checks differ.
- Cancelled stale runs save runner time; verbose app race output eases diagnosis.

**Cons / risks:**
- More CI time per push (extra native test step, second app race run).
- The buildx builder adds moving parts and depends on the host-network entitlement being available on the runner.
- Workflow edits are a likely upstream merge conflict point.

### `README.md` (Modified, +2 -2)

**Reason:** Documents the temporary encryption password reset and the mounted drive encryption setting.

**Changes:**
- Encryption limits: replaces "There is no password reset" with a description of the one-time Telegram Saved Messages code, that it only proves control of the signed-in session, and that a reset while locked creates a new vault.
- Mount section: describes Settings > Mount > "Encrypt new files saved to the mounted drive", that it applies to the next mount and to the CLI daemon, and that an encrypted file is never overwritten by an unencrypted copy.

**Pros:**
- States the security limits of the reset honestly.
- Users learn where the mount encryption choice lives.

**Cons / risks:**
- None notable; text must be kept in sync if the behaviour changes.

### `go.mod` (Modified, +9 -9)

**Reason:** Toolchain and dependency refresh carried with the fork branch (security and compatibility updates of `golang.org/x` modules).

**Changes:**
- `go` directive: 1.26.11 to 1.26.12.
- `golang.org/x/crypto` v0.57.0 to v0.60.0; `x/net` v0.60.0 to v0.64.0; `x/sync` v0.23.0 to v0.25.0; `x/sys` v0.48.0 to v0.50.0; `x/term` v0.46.0 to v0.48.0; `x/text` v0.42.0 to v0.44.0.
- Indirect: `x/mod` v0.41.0 to v0.42.0; `x/tools` v0.49.0 to v0.52.0.

**Pros:**
- Picks up upstream fixes in the `x/` modules and the Go patch release.

**Cons / risks:**
- Requires Go 1.26.12 for every builder.
- Likely to conflict with independent upstream dependency bumps.

### `go.sum` (Modified, +16 -16)

**Reason:** Checksums matching the `go.mod` version bumps.

**Changes:**
- Replaces the hash lines of `golang.org/x/crypto`, `mod`, `net`, `sync`, `sys`, `term`, `text` and `tools` with the new versions.

**Pros:**
- Keeps module verification consistent with `go.mod`.

**Cons / risks:**
- None notable; generated file, merge conflicts are resolved with `go mod tidy`.

### `gofmt_test.go` (Added, +57 -0)

**Reason:** Cache location and memory guard feature. Guards that the largest new files of the feature stay gofmt-clean regardless of local editor setup.

**Changes:**
- `TestReviewedGoFilesRemainGofmtClean(t)`: new; for `backend/memorylimit/limit.go`, `backend/datadir/cache_location.go`, `internal/app/cache_location.go`, `backend/datadir/cache_cleanup.go` and `backend/services/file/service.go`, runs `go/format.Source` and fails on any difference, logging the Go version and the first mismatching lines.

**Pros:**
- Catches formatting drift in `go test` without a separate lint step.
- Helpful diagnostics show the exact mismatching lines.

**Cons / risks:**
- Hard-coded file list must be maintained; a renamed file makes the test fail.
- Formatter output can change between Go versions, causing failures unrelated to a change.

### `backend/auth/auth.go` (Modified, +20 -4)

**Reason:** Cache location and memory guard feature. With a configurable data and cache location, a data directory that cannot be resolved must not make credentials fall back to a relative path in the working directory.

**Changes:**
- `GetConfigPath()`: changed; returns `""` when the data directory cannot be resolved, instead of returning the error text as if it were a path.
- `impConfigPath()`: new helper returning the `imp_config.json` path or a wrapped error.
- `SaveImpCredentials(id, hash)` / `LoadImpCredentials()`: now use `impConfigPath()` and return its error instead of reading or writing a file named after the error message.

**Pros:**
- API credentials can no longer be written into the current working directory by accident.
- Callers get a real error.

**Cons / risks:**
- Callers of `GetConfigPath()` that did not expect an empty string must handle it.

### `backend/auth/config_test.go` (Modified, +29 -0)

**Reason:** Tests the data directory error handling added in `auth.go`.

**Changes:**
- `TestImpCredentialsFailWhenDataDirUnavailable`: new; points the config home at a regular file, then checks that save and load fail, `GetConfigPath()` returns `""`, and nothing is created in the working directory.

**Pros:**
- Locks in that credentials never leak into the working directory.

**Cons / risks:**
- Relies on environment variables per platform; a new OS lookup rule could make it pass for the wrong reason.

### `backend/auth/logout.go` (Modified, +41 -27)

**Reason:** Cache location and memory guard feature: a full logout wipes old thumbnails, photo staging and database WAL/SHM files, and finishes the wipe later if the chosen cache drive is unplugged.

**Changes:**
- `ClearUserData(mode)`, `LogoutFull`: also removes `tdrive.db-wal` and `tdrive.db-shm`.
- `ClearUserData(mode)`, cache part: cache cleanup is now best effort and logged with `slog.Warn`; it no longer fails the logout. Uses `datadir.RemoveCacheDir` for `thumbnails`, `mount-staging`, `photo-backup-stage` and `photo-backup-desktop`; folders that cannot be removed are passed to `datadir.ScheduleLogoutCacheWipe` for a later start.
- `TDrivePhotoBackup` in the OS cache folder is now removed only on iOS, where the native bridge owns it.
- Calls `datadir.CleanupPendingCacheLocationsAfterLogout()` to clean previous cache roots recorded before a location change.

**Pros:**
- An unplugged cache volume no longer leaves the user half logged out.
- Projection WAL pages, which may contain file names, are removed too.
- Desktop logout no longer deletes a same-named folder it does not own.

**Cons / risks:**
- Cache cleanup errors are only logged, so leftover data is less visible.
- Behaviour change for callers that relied on logout failing when cache cleanup failed.
- Depends on several new `datadir` functions; more moving parts during logout.

### `backend/auth/logout_test.go` (Modified, +182 -20)

**Reason:** Tests the new full logout behaviour with custom cache locations.

**Changes:**
- `TestClearUserDataFullLogoutCustomCacheKeepsDefaultAndForeignFiles`: new; with a custom cache, checks owned temporary files and staging folders are removed while the volume marker, unrelated files and the OS default cache stay.
- `TestClearUserData/soft keeps everything but session`, `/full removes all user-scoped files`: now include `tdrive.db-wal`/`-shm`; the full case checks that a desktop logout keeps an unrelated `TDrivePhotoBackup` folder in the OS cache.
- `TestClearUserData/full logout completes when the selected cache volume is unavailable`: new; removes the custom cache volume, checks logout succeeds, `pending-logout-cache-wipe.json` is written and the custom cache preference stays.
- `setupThumbnailCache`: now uses `datadir.CacheDir()`.
- `setupConfigDir`: now uses separate data and cache temp roots (and `APPDATA`) so the data/cache overlap guard stays active.

**Pros:**
- Covers the safety rule that logout never deletes foreign files.
- Covers the unplugged drive case.

**Cons / risks:**
- Tests touch package-global `datadir` overrides and must restore them; ordering mistakes could leak state between tests.

### `backend/core/engine.go` (Modified, +17 -1)

**Reason:** Cache location and memory guard feature (start even when a custom cache drive is missing), temporary encryption password reset (send the one-time code), and the shared drive encryption hook placeholder.

**Changes:**
- `New(ctx, cfg)`: a `CleanupCacheTemps` failure is now only a warning (`cfg.Warnf`) when a custom cache location is configured, so the engine still starts when that drive is unavailable. With the default cache it is still fatal.
- `(*Engine).newEncryptionService()`: adds a `SendSavedMessage` callback that sends text to the user's own Saved Messages through `tg.SendControl` with `PeerSelf`; returns an error if the Telegram client is not ready. Marked temporary in a comment.
- `(*Engine).newFileService()`: comment showing where a `SharedDriveEncryption` implementation will be registered; while unset, Copy to refuses to encrypt into or decrypt out of shared drives.

**Pros:**
- An unplugged cache drive no longer blocks start-up.
- Reset code delivery reuses the existing Telegram control path.

**Cons / risks:**
- Leftover temporary files on an unavailable custom cache are not cleaned until it returns.
- The reset path is explicitly temporary and gives no cryptographic protection; it may be replaced upstream.

### `backend/core/folder_ambiguity_test.go` (Added, +59 -0)

**Reason:** Name conflicts feature: a path through two sibling folders with the same name is refused as ambiguous.

**Changes:**
- `TestChildFolderIDPicksTheOnlyMatch`: one matching folder returns its id.
- `TestChildFolderIDRefusesDuplicateSiblings`: two folders with the same name return an "ambiguous" error naming the prefix, not `ErrPathNotFound`.
- `TestChildFolderIDMissingIsNotFound`: no match returns `ErrPathNotFound`.
- `TestChildFolderIDIsCaseSensitive`: `Photos` and `photos` are distinct; the exact case is picked.

**Pros:**
- Pure unit tests on the helper, fast and deterministic.

**Cons / risks:**
- None notable.

### `backend/core/paths.go` (Modified, +28 -9)

**Reason:** Name conflicts feature. CLI commands (`cd`, `ls`, and the parent of `rm`, `mv`, `get`) acted on whichever duplicate folder the projection returned first.

**Changes:**
- `(*Engine).ResolveFolderPath(channelID, cwd, input)`: tracks the path prefix and resolves each segment through `childFolderID`.
- `childFolderID(folders, name, prefix, abs)`: new; returns the single sibling folder with an exact name, an "folder path is ambiguous: <prefix>" error if there are two, or `ErrPathNotFound`.

**Pros:**
- Commands can no longer silently act on the wrong folder.
- The error names the exact ambiguous segment.

**Cons / risks:**
- Behaviour change: paths that used to resolve (to an arbitrary folder) now fail until the duplicate is renamed.
- Matching stays case sensitive here while creation rules ignore case, which may surprise users.

### `backend/crypto/random_access.go` (Modified, +38 -1)

**Reason:** Cache location and memory guard feature: decryption buffers are counted against the shared memory budget.

**Changes:**
- `RandomAccessDecryptor`: new field `budget *memorylimit.Budget`, copied by `Clone`.
- `NewRandomAccessDecryptor(...)`: now delegates to `newRandomAccessDecryptorWithBudget` with `memorylimit.ProcessBudget()`.
- `newRandomAccessDecryptorWithBudget(ctx, source, storedSize, masterKey, budget)`: new; refuses a nil budget.
- `authenticateFinalChunk(..., budget)`: reserves the final ciphertext chunk size before allocating and reading it.
- `(*RandomAccessDecryptor).ReadAt(...)`: reserves one chunk buffer before storage access; returns `ErrDecryptorClosed` if the reservation fails because the decryptor was closed.

**Pros:**
- Many parallel encrypted reads can no longer exhaust memory.
- Waiting for budget respects the caller's context.

**Cons / risks:**
- Reads can now block or fail under memory pressure where they used to proceed.
- Adds a dependency from `crypto` to `memorylimit`.

### `backend/crypto/random_access_test.go` (Modified, +111 -0)

**Reason:** Tests the memory budget use in `random_access.go`.

**Changes:**
- `TestRandomAccessDecryptorReservesFinalChunkBeforeReading`: a budget one byte too small refuses open with `ErrReservationTooLarge` after reading only the header, and leaves nothing reserved.
- `TestRandomAccessDecryptorReservesReadChunkBeforeStorageAccess`: a too-small limit refuses `ReadAt` without touching storage; after raising the limit the read works and the budget returns to 0.
- `TestRandomAccessDecryptorCancelsWhileWaitingForReadChunkBudget`: with the budget held elsewhere, `ReadAt` ends with `context.DeadlineExceeded`, does not read storage, and does not leak a reservation.

**Pros:**
- Verifies admission happens before I/O and that reservations are always released.

**Cons / risks:**
- The cancel test uses a 30 ms timeout, which is timing dependent but only waits for expiry.

### `backend/daemon/auth_drive.go` (Modified, +5 -0)

**Reason:** Cache location and memory guard feature (logout changes). If clearing user data fails after the engine is closed, the daemon was left running but unable to serve anything.

**Changes:**
- `(*Server).authLogout(ctx, mode)`: when `coreauth.ClearUserData` fails, now also stops the daemon (`s.stopOnce.Do(s.stop)` in a goroutine) before returning the error.

**Pros:**
- No zombie daemon after a failed logout; the next command starts a fresh one.

**Cons / risks:**
- A failed logout now ends the daemon, which callers may not expect.

### `backend/daemon/cache_location_test.go` (Added, +774 -0)

**Reason:** Cache location and memory guard feature: the CLI daemon must use the same persisted cache location as the GUI and fail closed when that location is unusable.

**Changes:**
- `isolateDaemonCacheLocationEnvironment(t)` / `sameDirectory(t, got, want)`: helpers that isolate config and cache environment variables and compare directories.
- `TestDaemonLoadsSharedCacheLocationPreferenceBeforeWritingCacheFiles`: the daemon loader reads the persisted preference before any cache file is written, so files land in the custom location.
- `TestDaemonRestartSwitchesDefaultCacheToPersistedCustomLocation`: after a simulated restart, only the persisted preference and volume marker decide the cache, and it moves from default to custom.
- `TestDaemonSwitchesCustomCacheBackToDefault`: removing the preference ("Use default") and restarting returns to the OS default cache.
- `TestDaemonMissingCustomCacheVolumeFailsClosedAndWarnsWithoutWrites`: a missing custom volume produces a warning, no fallback to the OS cache and no writes.
- `TestDaemonMalformedCacheLocationPreferenceFailsClosedWithoutWrites`: a malformed preference file fails closed without writes.
- `TestDaemonReplacementCacheVolumeFailsClosedWithoutWrites`: a different volume mounted at the same path (marker mismatch) is refused.
- `TestDaemonUnavailableCustomCacheDoesNotFallbackOrWriteTemp`: a read-only base (POSIX) or a file in the cache child path (Windows) fails closed without temporary files.

**Pros:**
- Broad coverage of the fail-closed rules for removable and replaced volumes.
- Runs on every desktop OS with platform-specific setup.

**Cons / risks:**
- Large test file tied to `datadir` internals; refactors there need test updates.
- Relies on environment variable overrides, which can be fragile across OS versions.

### `backend/daemon/client.go` (Modified, +24 -1)

**Reason:** Import from links feature: `tdrive import` supports Ctrl-C cancel, so the CLI upload stream must stop when its context ends. Also matches the fix that request frame reads stop when their context ends.

**Changes:**
- `(*Client).UploadInDrive(...)`: now calls `UploadInDriveContext` with `context.Background()`.
- `(*Client).UploadInDriveContext(ctx, ...)`: new; same as `UploadInDrive` but cancellable.
- `(*Client).stream(...)`: now delegates to `streamContext`.
- `(*Client).streamContext(ctx, ...)`: new; checks `ctx` before connecting, closes the connection via `context.AfterFunc` when `ctx` ends, and returns the context error instead of a generic encode or decode error.

**Pros:**
- Closing the connection makes the daemon cancel the upload too.
- Existing callers are unchanged.

**Cons / risks:**
- None notable; only the upload path has a context variant so far.

### `backend/daemon/client_context_test.go` (Added, +74 -0)

**Reason:** Tests context cancellation on both ends of the daemon connection.

**Changes:**
- `TestUploadInDriveContextClosesTheConnectionWhenCanceled`: after the request is sent, cancelling returns `context.Canceled` and the server side sees the connection close.
- `TestHandleConnReturnsOnShutdownWhileIdle`: `handleConn` returns promptly on shutdown while the client is idle.

**Pros:**
- Uses `net.Pipe`, no real socket needed.

**Cons / risks:**
- Uses 2 to 5 second timeouts; a slow CI machine could be flaky in theory.

### `backend/daemon/ensure_folder_path_test.go` (Added, +43 -0)

**Reason:** Name conflicts feature, daemon side of ambiguous folder paths.

**Changes:**
- `TestUniqueChildFolderPicksTheOnlyMatch`: returns the entry with id, joined path and type `folder`.
- `TestUniqueChildFolderMissingIsNil`: no match returns `nil, nil` so the caller can create it.
- `TestUniqueChildFolderRefusesDuplicateSiblings`: duplicate names return an "ambiguous" error naming the path.

**Pros:**
- Small and deterministic.

**Cons / risks:**
- None notable.

### `backend/daemon/memory_limit_test.go` (Added, +35 -0)

**Reason:** Cache location and memory guard feature: the daemon applies the same memory preference file as the GUI.

**Changes:**
- `TestApplyMemoryLimitPreferenceUsesSharedPersistedAutoSetting`: with `{"mode":"auto"}` in the preference file, `applyMemoryLimitPreference` returns a positive limit and sets the Go soft memory limit to exactly that value.

**Pros:**
- Restores the previous process memory limit after the test.

**Cons / risks:**
- Changes a process-wide setting during the test; parallel tests in the package could observe it.

### `backend/daemon/mount_lifecycle_test.go` (Modified, +28 -0)

**Reason:** Tests the daemon stop after a failed logout added in `auth_drive.go`.

**Changes:**
- `TestAuthLogoutStopsDaemonWhenClearUserDataFails`: makes `session.json` an undeletable non-empty folder, checks `authLogout` returns an error and the server's `stop` callback runs.

**Pros:**
- Uses a simple, cross-platform way to force the failure.

**Cons / risks:**
- None notable.

### `backend/daemon/server.go` (Modified, +34 -0)

**Reason:** Cache location and memory guard feature: the CLI daemon loads the shared cache location, staging location and memory limit preferences.

**Changes:**
- `applyMemoryLimitPreference(dataDir)`: new; applies `memorylimit.ApplyFromFile` on the shared preference file.
- `loadDaemonCacheLocation(warnf)`: new; loads the custom cache location and staging location, warns on errors, logs the configuration. An unavailable volume stays an explicit override so writes fail closed.
- `Run(ctx, cfg)`: calls `loadDaemonCacheLocation` before `core.New`, and applies the memory limit after the engine is built, logging the result.

**Pros:**
- GUI and CLI share one configuration, so files never end up in two caches.
- Fail-closed behaviour avoids filling the system drive unexpectedly.

**Cons / risks:**
- With an unavailable custom cache, cache-dependent daemon commands fail until the drive returns or the setting is reset.
- Applying a process-wide memory limit can increase GC work on small machines.

### `backend/daemon/server_commands.go` (Modified, +76 -20)

**Reason:** Name conflicts feature: services now refuse a name a sibling already uses (ignoring case), so `tdrive mv` with a new name must rename first when the destination already holds the old name; daemon folder paths through duplicate siblings are refused.

**Changes:**
- `(*Server).move(...)`: computes `moving`, `renaming` and `renameFirst`; renames before moving when the target folder already uses the current name, otherwise moves then renames. Applies to files and folders.
- `(*Server).ensureFolderPath(...)`: uses `uniqueChildFolder` instead of taking the first match.
- `uniqueChildFolder(folders, name, parentPath)`: new; returns the single matching folder entry, `nil` when none, or an "ambiguous" error.
- `(*Server).ensureNameFree(...)`: compares names with `strings.EqualFold`.
- `(*Server).nameUsedIgnoringCase(channelID, parentID, name)`: new; reports whether any sibling uses the name ignoring case; a listing error counts as unused.

**Pros:**
- `mv` into a folder that already has the old name now works.
- Consistent case-insensitive conflict rule with the GUI.

**Cons / risks:**
- If the move fails after a rename-first, the item is left renamed in its old folder.
- Behaviour change: names that differ only in case are now refused.

### `backend/daemon/server_connection.go` (Modified, +14 -2)

**Reason:** Fix: request frame reads stop when their context ends, so shutdown does not wait for the read timeout on an idle client (upstream code).

**Changes:**
- `(*Server).handleConn(ctx, conn)`: registers `context.AfterFunc` that sets an immediate read deadline on shutdown; writes in progress still complete.
- `readRequestFrame(ctx, conn, reader, req)`: new `ctx` parameter; checks `ctx.Err()` after arming the deadline so a racing shutdown is not lost.

**Pros:**
- Faster, predictable daemon shutdown.

**Cons / risks:**
- None notable; signature change is internal.

### `backend/daemon/server_dispatch.go` (Modified, +5 -2)

**Reason:** Daemon robustness for long streaming requests such as imports: after a drain timeout the handler may still be running.

**Changes:**
- `(*Server).handleStreamingRequest(...)`: `streamMu` is now released by the handler goroutine when it finishes (or immediately on validation failure), not when this function returns.

**Pros:**
- A new streaming request cannot overlap a still-running previous one.

**Cons / risks:**
- A stuck handler now blocks all later streaming requests until it ends.

### `backend/processlock/acquire_retry_test.go` (Added, +58 -0)

**Reason:** Fix: a backend that starts while another process checks the single instance lock no longer fails to start (upstream code).

**Changes:**
- `TestAcquireWaitsOutABriefStatusProbe`: holds the guard file like `ReadActive` does, releases it after two retry delays, and checks `Acquire("daemon")` succeeds.
- `TestAcquireStillRefusesARunningOwner`: with a real owner holding the lock, a second `Acquire` still returns `ErrAlreadyRunning`.

**Pros:**
- Covers both the retry and the refusal path.

**Cons / risks:**
- Timing based (sleeps of 40 ms against a 300 ms retry window); robust but not instantaneous.

### `backend/processlock/lock.go` (Modified, +22 -1)

**Reason:** Same fix as above: a status probe briefly takes the guard, which made a starting backend report that another one was running.

**Changes:**
- Constants `acquireAttempts = 15` and `acquireRetryDelay = 20ms`: new.
- `Acquire(role)`: now uses `acquireGuard`.
- `acquireGuard(path)`: new; retries `createLockFile` up to 15 times while the error is `ErrAlreadyRunning`, returns other errors at once.

**Pros:**
- Removes a start-up race between GUI, daemon and status checks.

**Cons / risks:**
- A real conflict is reported up to about 300 ms later.

### `cmd/tdrive/cache.go` (Added, +180 -0)

**Reason:** Cache location and memory guard feature: CLI commands `tdrive cache path`, `tdrive cache usage` and `tdrive cache clear` that work on local files only and never start the daemon.

**Changes:**
- `CacheReport` (type): JSON result with `directory`, `custom_base`, `staging_directory`, `portable_root`, `bytes`, `free_bytes`, `categories`, `truncated`.
- `CacheClearReport` (type): JSON result of a clear with `category`, `files`, `bytes`.
- `loadCLICacheLocation()`: loads the custom cache with `LoadCustomCacheLocationWithoutCleanup` and the staging location; never deletes a previous cache folder or runs a pending logout wipe.
- `cacheResult(args)`: dispatches `path` (cache folder, staging, portable root, free space), `usage` (`datadir.MeasureCacheUsage` per category) and `clear <category>`; rejects bad arguments with `invalid_argument`.
- `refuseWhileRunning()`: returns a `conflict` error naming role and pid when a TDrive backend holds the process lock.
- `clearCLICache(category)`: `temporary` removes files older than `StaleTemporaryAge`, `updates` removes downloads older than one hour, `thumbnails` removes the thumbnail folder; refuses while TDrive runs; photo backup and mount staging cannot be cleared.
- `runCache(args)`: human output for path, usage table with sizes, free space, truncation note and clear summary; paths are passed through `terminalSafeText`.

**Pros:**
- Users can find and inspect the cache without the GUI.
- Clearing is limited to disposable data and refused while the app may still use it.

**Cons / risks:**
- `clear` goes beyond the read-only `path` and `usage` described in the feature summary, so it adds a deletion path to maintain.
- Age thresholds are heuristics; a very long running transfer outside TDrive's lock is not possible, but clock changes could affect them.

### `cmd/tdrive/cache_test.go` (Added, +43 -0)

**Reason:** Tests the `tdrive cache` command wiring.

**Changes:**
- `TestCacheHelpTopics`: help exists for `cache`, `cache path`, `cache usage`, `cache clear`, and points to Settings > Storage.
- `TestCacheCommandsAreInMachineManifest`: the three commands are in the machine manifest and do not need a drive.
- `TestCacheResultRejectsBadArguments`: no args, extra args, missing or unsupported clear category (`photo-backup`) and unknown subcommands are refused.

**Pros:**
- Guards that photo backup staging cannot be cleared from the CLI.

**Cons / risks:**
- No test exercises a real clear on disk.

### `cmd/tdrive/help.go` (Modified, +57 -5)

**Reason:** Documents the new `import` and `cache` commands and the mounted drive encryption setting.

**Changes:**
- `isHelpGroup(arg)`: adds `cache`.
- `canonicalHelpKey(topic)`: maps `cache path|usage|clear` to `cache`.
- Help topic `mount start`: says personal drives, including unlocked encrypted ones, mount read/write; describes the "Encrypt new files saved to the mounted drive" setting; shared drives mount read-only.
- Help topic `import`: new; usage, supported link kinds, options `-e`, `--extract`, `-d/--dest`, `--preset`, `-k/--keep-going`, JSON mode and Ctrl-C notes.
- Help topic `cache`: new; describes `path`, `usage`, `clear` and what is never cleared.

**Pros:**
- Help matches the new behaviour, including the old "encrypted drives are read-only" text being removed.

**Cons / risks:**
- The import help mentions a "2 GB file limit", which does not match the 40 GiB per-link cap described for the feature; the text may need updating.

### `cmd/tdrive/help_test.go` (Modified, +10 -0)

**Reason:** Tests the updated mount help.

**Changes:**
- `TestMountStartHelpDescribesEncryptedWrites`: `mount start` help no longer says encrypted drives fall back to read-only and mentions the new-file encryption setting.

**Pros:**
- Prevents the outdated text from returning.

**Cons / risks:**
- String matching on help text is brittle to rewording.

### `cmd/tdrive/import.go` (Added, +459 -0)

**Reason:** Import from links feature: `tdrive import` downloads links on this computer with the app's URL import rules and uploads them through the daemon like `tdrive put`.

**Changes:**
- `importCLIMaxURLs = 100`: cap on links per run.
- `importLog` / `importEventHandler()`: progress goes to stderr; silenced in JSON mode.
- `importJSONResult`, `importJSONFailure`, `importResult`, `importOptions` (types): JSON data, the `ok:false` envelope with per-link results, and parsed options.
- `runMachineImport(args, opts)`: JSON mode; requires `--drive-id`, counts imported and failed.
- `writeImportJSON(writer, data)`: `ok:true` only if every link imported; otherwise writes `ok:false` with results and returns `import_failed` for a non-zero exit code.
- `parseImportArgs(args)`: parses `-e`, `--extract`, `-k`, `-d/--dest`, `--preset` (also `--opt=value`); refuses unknown options, stdin `-`, no links or more than 100.
- `validImportPreset(preset)`: `best`, `smallest`, `audio`, or `144p` to `4320p`.
- `chooseImportVariant(media, preset)`: picks a media variant per preset, mirroring the app presets; a height preset falls back to `smallest`.
- `runImport(args)`: prints uploaded paths, reports failures with redacted links, returns `import_failed` if any failed.
- `importURLs(args)`: checks `--dest` before any download, loads the user's cache and large temporary files folders, downloads each link, uploads with `UploadInDriveContext`, removes the link workspace, stops on the first failure unless `--keep-going`; Ctrl-C/SIGTERM cancel via `signal.NotifyContext`.
- `importDestination(raw, explicitDrive)`: normalises `--dest` to a folder path; with `--drive-id` it must be absolute and defaults to `/`.
- `acquireImport(ctx, raw, cacheDir, preset)`: only `http`/`https`; handles direct files and cloud share links, platform media pages (yt-dlp), and refuses Internet Archive items, playlists and Telegram posts with a hint to use the app; maps too large and unsafe links to service errors.
- `renameStagedImports(staged)`: renames each staged file to its safe display name inside its private folder; cleans up on failure.
- `newImportResult(raw)` / `redactImportURL(raw)`: remove query strings, fragments and user info from links shown in output and JSON.

**Pros:**
- Same network policy and staging rules as the GUI, so the CLI adds no weaker download path.
- Signed links are never printed; JSON reports real failure status.
- Clean cancellation of both download and upload.

**Cons / risks:**
- Large new CLI surface that depends on many `fileservice` URL import APIs; changes there need CLI updates.
- Archive, playlist and Telegram post links are not supported from the CLI.
- Downloads run in the CLI process, so a crash leaves workspace cleanup to the app's later cleanup.

### `cmd/tdrive/import_test.go` (Added, +142 -0)

**Reason:** Tests the `tdrive import` parsing, preset choice, JSON output and redaction.

**Changes:**
- `TestParseImportArgs`: all options parse (including `--dest=/Inbox`); missing values, bad presets (`4k`, `100p`), unknown options, `-` and more than 100 links are refused.
- `TestChooseImportVariant`: each preset picks the expected variant; media with only unavailable variants picks nothing.
- `TestImportResultJSONRedactsLink`: JSON never contains the signature or password from the link.
- `TestWriteImportJSONFailsWhenAnyLinkFailed`: full success gives `ok:true`; a partial failure gives `ok:false`, both results, and an `import_failed` error.
- `TestImportDestination`: folder normalisation with and without `--drive-id`; relative or `..` paths with a drive id are `invalid_argument`.
- `TestRedactImportURL`: query, user info and fragment are removed.

**Pros:**
- Covers the safety-relevant redaction and the exit status contract.

**Cons / risks:**
- No end-to-end test of an actual download and upload from the CLI.

### `cmd/tdrive/machine.go` (Modified, +15 -0)

**Reason:** Exposes `import` and `cache` in JSON (machine) mode.

**Changes:**
- `machineCommands`: adds `import` (needs vault/drive flags as `put` does) and `cache path`, `cache usage`, `cache clear`, which do not need a drive.
- `runMachine(args, opts)`: routes `import` to `runMachineImport` and `cache` to `cacheResult` without contacting the daemon.

**Pros:**
- Agents and scripts can use the new commands with structured output.

**Cons / risks:**
- None notable.

### `cmd/tdrive/main.go` (Modified, +13 -1)

**Reason:** Wires the new commands and portable mode from the cache location feature into the CLI entry point.

**Changes:**
- `main()`: calls `datadir.ApplyPortableMode()` first, so a `TDrive-portable` folder next to the program keeps data and cache there, like the desktop app.
- `run(args)`: adds `import` (`runImport`) and `cache` (`runCache`).
- `supportsExplicitDrive(command)`: adds `import`.
- Usage text: lists `tdrive import` and the three `tdrive cache` commands.

**Pros:**
- CLI and portable desktop app share the same data folder.

**Cons / risks:**
- A stray `TDrive-portable` folder next to the binary changes where the CLI looks for data.

### `build/android/app/src/main/AndroidManifest.xml` (Modified, +1 -1)

**Reason:** Fix: config changes no longer restart the Android activity (upstream code). A restart tore down the page and its running work on a resize or keyboard change.

**Changes:**
- `MainActivity` `android:configChanges`: adds `screenLayout`, `smallestScreenSize`, `keyboard` and `navigation` to the existing `orientation|screenSize|keyboardHidden|uiMode`.

**Pros:**
- Split screen, foldables and hardware keyboards no longer reload the app.

**Cons / risks:**
- The activity must now handle these changes itself; layout bugs on unusual devices would show up instead of a reload.

### `build/android/app/src/main/java/com/wails/app/DownloadExport.java` (Modified, +4 -2)

**Reason:** Fix: Downloads export only reads from TDrive/Downloads (upstream code).

**Changes:**
- `DownloadExport.save(ctx, source, jobId)`: the allowed source root is now `filesDir/TDrive/Downloads` (matching Go's `downloadsDir()`), instead of the whole app files folder, which also holds the database and session.

**Pros:**
- Restricts the export to finished downloads only.

**Cons / risks:**
- If the Go downloads folder ever moves, this path must change with it.

### `build/android/app/src/main/java/com/wails/app/GalleryImage.java` (Modified, +27 -4)

**Reason:** Fix: Android photo thumbnails reserve memory for the reduced decode, not the full photo (memory guard).

**Changes:**
- `GalleryImage.dimensions(sourceBytes, encoded)`: new; bounds-only decode returning `{width, height, sampled}` without allocating a bitmap, or `null` for invalid or over 200 megapixel sizes; wipes encoded input bytes afterwards.
- `sampledMime(mime)`: new helper for JPEG, HEIF, HEIC and WebP, formats whose decoder honours `inSampleSize`.
- `GalleryImage.downsample(...)`: uses `sampledMime`.

**Pros:**
- Go can reserve a realistic amount of memory before decoding, so large photos do not over-reserve or fail.

**Cons / risks:**
- The sampled format list is a heuristic; a vendor decoder that ignores sampling would use more memory than reserved.

### `build/android/app/src/main/java/com/wails/app/MainActivity.java` (Modified, +217 -36)

**Reason:** Fixes (upstream code): Android folder picks number their files per pick and an old pick's cache folder is removed; the problem notification's button opens TDrive directly; the foreground service stops when the activity is destroyed.

**Changes:**
- Fields: replaces `pickedTree`, `pickedCache`, `pickedFiles` with `pickLock`, `pickGeneration`, `currentPick`, `retiredPicks` and constant `STALE_PICK_ERROR`; adds `pageLoaded`.
- `readTree(tree)` / `collectTree(pick, ...)`: ids are now `g<generation>:<index>`.
- `holdTree(tree)`: returns a new `FolderPick`; the previous pick is retired, not released at once.
- `retireIfIdle(pick)`: new; once a retired pick has no staged copies, releases its URI grant (unless another held pick uses the same tree) and deletes its cache.
- `deleteCacheTree(file)`, `pickFor(id)`, `generationOf(id)`, `unstage(pick, id)`: new helpers.
- `materialize(id)`: throws `StalePickException` for an id from a replaced pick; marks the id staged before copying.
- File copy callback: a stale id fails the batch with `STALE_PICK_ERROR`.
- Release callback: removes staged ids and retires idle old picks.
- `cacheSlot(pick, id, file)`: now static and per pick.
- `FolderPick` (class): generation, tree, cache, files and staged set. `StalePickException` (class): new.
- `deliverNotificationAction(intent)`: new; after the page loads, hands a notification action to the page and only then removes the notification. Called on page load, `onNewIntent` and resume.
- `onDestroy()`: uses `detachRuntimeBridge(bridge)` and stops `WailsForegroundService` unless the activity is only changing configuration.

**Pros:**
- An old import can no longer read a file from a newer pick.
- Notification actions work on Android 12 and later and are not lost.
- No stale ongoing notification after the app closes.

**Cons / risks:**
- Much more state and locking in an already large activity; harder to review.
- A cancelled-then-retried import from an old pick now fails with "choose it again" instead of reading the newer tree.
- Likely upstream merge conflicts in this file.

### `build/android/app/src/main/java/com/wails/app/WailsBridge.java` (Modified, +6 -3)

**Reason:** Fix: secure preferences are synchronized (upstream code).

**Changes:**
- `securePrefs()`: now `synchronized`; caches only a successful initialization, so a transient Keystore error is retried on the next call.

**Pros:**
- No race between bridge threads; a temporary failure no longer lasts for the whole process.

**Cons / risks:**
- Repeated failures retry Keystore setup on every call, which is slower.

### `build/android/app/src/main/java/com/wails/app/WailsForegroundService.java` (Modified, +32 -3)

**Reason:** Fixes (upstream code): the foreground service stops when the activity is destroyed, and the problem notification's button opens TDrive directly.

**Changes:**
- `attachRuntimeBridge(bridge)`: now `synchronized`.
- `detachRuntimeBridge(bridge)`: new; clears the handle only if it still belongs to that bridge, so an old activity's late teardown cannot detach its replacement.
- Problem notification action: built with `openingActionIntent` instead of `actionIntent`.
- `openingActionIntent(context, actionId, dismissId, route)`: new; an activity `PendingIntent` that opens TDrive on the row's screen with the action and dismiss ids; falls back to `actionIntent` when no route intent exists.

**Pros:**
- The button works on Android 12 and later, where receivers may not open activities.

**Cons / risks:**
- Two intent styles for notification buttons to maintain.

### `build/android/app/src/main/java/com/wails/app/WailsNotificationReceiver.java` (Modified, +16 -8)

**Reason:** Fix: the notification is removed only after the action reaches the app; Android 12 and later block opening the app from the receiver (upstream code).

**Changes:**
- `onReceive(context, intent)`: cancels the notification only when `dispatchNotificationAction` succeeds; on Android 12 (`S`) and later it no longer tries to open the activity as a fallback. Class comment updated.

**Pros:**
- A row is not removed for an action nobody received, so the user can tap again.

**Cons / risks:**
- On Android 12 and later a receiver-only button does nothing when the page is gone.

### `build/android/app/src/main/res/xml/backup_rules.xml` (Modified, +5 -0)

**Reason:** Fix: Android backups leave out secure preferences and export receipts (upstream code).

**Changes:**
- Excludes shared preference files `wails_secure.xml` (keyset wrapped by a device-only Keystore key) and `download_export_receipts.xml` (names sandbox files not in the backup).

**Pros:**
- A restore no longer brings back preferences that can only fail to open.

**Cons / risks:**
- None notable.

### `build/android/app/src/main/res/xml/data_extraction_rules.xml` (Modified, +4 -0)

**Reason:** Same backup fix for Android 12 and later data extraction rules.

**Changes:**
- `cloud-backup` and `device-transfer`: exclude `wails_secure.xml` and `download_export_receipts.xml`.

**Pros:**
- Consistent with `backup_rules.xml` for newer Android versions.

**Cons / risks:**
- None notable.

### `build/ios/TDrivePhotoBridge.inc` (Modified, +3 -5)

**Reason:** Fix: the iOS photo bridge checks its origin (`wails://localhost`) (upstream code).

**Changes:**
- `userContentController:didReceiveScriptMessage:`: uses `frameInfo.securityOrigin` and accepts only protocol `wails` with host `localhost`, the same rule as `TDrivePlayerBridge`; the previous rule also accepted any `wails` host and `http(s)` localhost addresses.

**Pros:**
- Restricts photo bridge messages to the app's own page.

**Cons / risks:**
- A development setup that served the page from `http://localhost` can no longer use the bridge.

### `build/windows/Taskfile.yml` (Modified, +4 -1)

**Reason:** Fix: the Windows installer sign step signs `build/bin/<name>-<arch>-installer.exe`, the file NSIS actually writes (upstream code).

**Changes:**
- Sign task: passes `ARCH` to `create:nsis:installer`, defines `ARCH` with a default, and signs `{{.ROOT_DIR}}/{{.BIN_DIR}}/{{.APP_NAME}}-{{.ARCH}}-installer.exe` instead of `build/windows/installer/{{.APP_NAME}}-installer.exe`.

**Pros:**
- The shipped installer is actually signed.

**Cons / risks:**
- Depends on `project.nsi` keeping the same output name and folder.


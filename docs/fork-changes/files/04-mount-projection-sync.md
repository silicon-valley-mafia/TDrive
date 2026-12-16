# Mounted drive, projection and sync

This area covers the WebDAV mounted drive (adapter session, controller writer, DAV server, OS connector, path handling, scratch store and the write coordinator with its disk staging), the local projection database that backs folder listings, trash, search and the gallery, and the Telegram sync that feeds it. Changes here add the "Encrypt new files saved to the mounted drive" setting, move mount staging under the chosen cache folder with read-only access to older staging folders, and make pending empty files, resume and recovery behave like normal files. The projection and sync changes correct restore, trash size, search escaping, folder tree loops, case-insensitive name conflicts, gallery load cancellation and the handling of Telegram answers that cannot be confirmed.

### `backend/mountadapter/constructor.go` (Modified, +18 -1)

**Reason:** Mounted drive encryption setting, plus cache location (mount staging under the chosen cache folder) and the mounted drive fixes for portable copies and old staging folders. The constructor is where the mount session receives its staging and encryption options.

**Changes:**
- `Config.StagingParentRoot` (`*os.Root`), `Config.StagingRootRelative`: new; let the staging store work through a pinned parent folder.
- `Config.LegacyStagingRoots`: new; old staging folders that are recovered and may be pruned.
- `Config.SharedStagingRoots`: new; old staging folders another TDrive install may still use. They are read for journaled stages, never counted or pruned.
- `Config.PlaintextNewFiles`: new; stores new files on an encrypted drive without encryption. The zero value keeps encrypting every write.
- `New(ctx, config)`: changed; sets `session.plaintextNewFiles` only when the drive policy is encrypted, and logs it.
- `buildCoordinator(ctx, config)`: changed; passes `ParentRoot`, `RootRelative`, `LegacyRoots` and `SharedLegacyRoots` to `mountwrite.NewDiskStagingStore`.

**Pros:**
- Zero value keeps the previous behaviour, so existing callers stay safe.
- Separates staging folders that may be pruned from shared ones that must only be read.

**Cons / risks:**
- More configuration fields that every caller must fill consistently.
- Touches the upstream constructor, so merge conflicts are likely if upstream changes staging.

### `backend/mountadapter/constructor_test.go` (Modified, +38 -0)

**Reason:** Mounted drive encryption setting. Covers a full session built with `PlaintextNewFiles`.

**Changes:**
- `TestEncryptedSessionWithPlaintextNewFilesStagesAndCommitsPlaintext`: new; an unlocked encrypted session with `PlaintextNewFiles` accepts a Put of unknown length, uploads the plaintext bytes and commits metadata with `EncryptionNone` and `Encrypted=false`.

**Pros:**
- Exercises the path end to end through staging, upload and commit.

**Cons / risks:**
- None notable.

### `backend/mountadapter/resolver.go` (Modified, +16 -8)

**Reason:** Mounted drive fixes (upstream code). A path whose dirent still exists but whose file row was removed between the two lookups resolved as an empty node instead of as missing.

**Changes:**
- `projectionResolver.Resolve(ctx, value)`: changed; returns not found when `nodeFromDirent` reports the file row is gone.
- `projectionResolver.nodeFromDirent(ctx, dirent)`: changed signature to return `(Node, bool, error)`; `found=false` when the file row is missing.

**Pros:**
- A tombstoned file no longer appears as a zero-value node to WebDAV clients.

**Cons / risks:**
- Signature change of an internal helper; small conflict risk with upstream.

### `backend/mountadapter/resolver_test.go` (Modified, +14 -0)

**Reason:** Mounted drive fixes. Covers the missing file row case in the resolver.

**Changes:**
- `TestProjectionResolverTreatsAMissingFileRowAsNotFound`: new; a file dirent pointing at a message id with no row returns `found=false` and no error.

**Pros:**
- Pins the new not-found contract.

**Cons / risks:**
- None notable.

### `backend/mountadapter/session.go` (Modified, +148 -3)

**Reason:** Mounted drive encryption setting. The session decides per request whether a Put is encrypted, and makes sure an encrypted file is never replaced by an unencrypted copy.

**Changes:**
- `Session.plaintextNewFiles`: new field; the user's choice to store new files unencrypted.
- `Session.vacatedMu`, `Session.vacated`, `Session.now`: new fields; a short-lived record of paths an encrypted file was just renamed away from or deleted at, and an injectable clock.
- `vacatedEncryptedTTL` (1 minute), `maxVacatedEncrypted` (256): new constants.
- `Session.Put(ctx, request, body)`: changed; computes `encrypt` from `encryptsPut` or a recently vacated encrypted path. A length is only required when the Put is encrypted.
- `Session.encryptsPut(target, found)`: new; default mode encrypts every Put, plaintext mode encrypts only a Put that replaces an encrypted file.
- `Session.Move(ctx, request)`: changed; an overwriting Move of a plaintext file over an encrypted one returns `ErrWriteForbidden`; moving an encrypted file away records the source path as vacated.
- `Session.replacesEncryptedWithPlaintext(source, destination)`: new; the check used by Move.
- `Session.Delete(ctx, request)`: changed; deleting an encrypted file records its path as vacated.
- `Session.rememberVacatedEncrypted(path)`: new; stores the path key, drops expired entries and evicts the oldest past the cap.
- `Session.recentlyVacatedEncrypted(path)`: new; true while the record is younger than the TTL.
- `Session.clock()`: new; returns `now()` or `time.Now()`.
- `vacatedPathKey(value)`: new; normalizes and case-folds the path like the namespace so another spelling cannot bypass the record.

**Pros:**
- Saves in place, temp-file renames and editors that delete or rename the original first all keep encrypted documents encrypted.
- Default mode is unchanged; the new logic only runs when the setting is off.
- Vacated record is bounded in size and time.

**Cons / risks:**
- Some editor save flows now fail with a forbidden rename, which the user sees as a failed save.
- The one-minute window is a heuristic; a slower save sequence falls back to plaintext.
- In-memory state is lost on restart or remount.

### `backend/mountadapter/session_test.go` (Modified, +95 -0)

**Reason:** Mounted drive encryption setting. Unit tests for the per-Put encryption choice and the Move refusal.

**Changes:**
- `TestEncryptedSessionPutEncryptionFollowsNewFilesChoice`: new; table test: in plaintext mode a new file stays plaintext even with unknown length, a replaced encrypted file stays encrypted and still needs a length, a replaced plaintext file stays plaintext; in default mode new and replaced plaintext files are encrypted.
- `TestPlaintextNewFilesMoveNeverReplacesAnEncryptedFile`: new; table test: plaintext over encrypted is forbidden before the engine runs; encrypted over encrypted, plaintext over plaintext, rename to a free name and default mode are allowed.

**Pros:**
- Covers each combination of mode, target state and content length.

**Cons / risks:**
- None notable.

### `backend/mountadapter/session_vacated_test.go` (Added, +154 -0)

**Reason:** Mounted drive encryption setting. Tests the vacated-path record that keeps editor safe saves encrypted.

**Changes:**
- `vacatedFixture`, `newVacatedFixture`, `rename`, `put`: new test helpers with a fake resolver, fake engine and fixed clock.
- `TestPlaintextNewFilesKeepsEncryptionWhenOriginalIsRenamedAwayFirst`: a Put to the name an encrypted file was renamed away from two seconds earlier is encrypted.
- `TestPlaintextNewFilesAllowsPlaintextRenameIntoVacatedEncryptedName`: a plaintext temporary file can be renamed into the vacated name.
- `TestPlaintextNewFilesStillRefusesPlaintextOverEncrypted`: an overwriting plaintext rename over an encrypted file is forbidden.
- `TestPlaintextNewFilesKeepsEncryptionAfterDeleteAndRecreate`: after deleting an encrypted file, a Put with a different letter case is encrypted.
- `TestPlaintextNewFilesVacatedRecordExpires`: after the TTL a Put to the old name is plaintext.
- `TestPlaintextNewFilesIgnoresVacatedPlaintextNames`: a name a plaintext file left is not tracked.
- `TestDefaultModeDoesNotTrackVacatedNames`: default mode records nothing.
- `TestVacatedRecordsStayBounded`: the record never exceeds `maxVacatedEncrypted`.

**Pros:**
- Deterministic thanks to the injected clock.

**Cons / risks:**
- Relies on internal fields (`vacated`, `now`), so refactors of the session need test updates.

### `backend/mountcontroller/writer.go` (Modified, +130 -3)

**Reason:** Cache location (mount staging follows the chosen cache folder), mounted drive encryption setting, and the mounted drive fix that keeps a portable copy or second Windows profile from pruning the installed copy's unsent writes. The writer builder is where a mount session gets its staging folders and the saved encryption choice.

**Changes:**
- `mountPlaintextNewFiles(driveID)`: new; reads `datadir.LoadMountPreferences()` once per mount start. An unreadable preference keeps encrypting every write.
- `engineWriterBuilder.Build(ctx, drive, filesystem, lease)`: changed; uses `datadir.OpenCacheDir()` (path plus pinned `os.Root` handle, closed after build) instead of `os.UserCacheDir()`, wraps the underlying error, and passes `StagingParentRoot`, `StagingRootRelative`, `LegacyStagingRoots`, `SharedStagingRoots` and `PlaintextNewFiles` to `mountadapter.New`.
- `writerStagingRoot(cacheRoot, driveID)`: changed; staging is now `<cache>/mount-staging/<drive>` with no extra `TDrive` segment, since `CacheDir()` already points at the TDrive cache.
- `writerLegacyStagingRoot(userCacheRoot, driveID)`: new; the pre-custom-cache location `<user cache>/TDrive/mount-staging/<drive>`.
- `writerLegacyStagingRoots(cacheRoot, driveID)`: new; collects the old user cache staging folder and staging folders of previous cache locations still pending cleanup (`datadir.PendingCacheStagingRoots`), without duplicates or the current folder. Returns nothing on Android and iOS.
- `writerPortableRoot`: new package variable (defaults to `datadir.PortableRoot`), replaceable in tests.
- `writerStagingRootSets(cacheRoot, driveID)`: new; splits old roots into owned (may be counted and pruned) and shared (read only).
- `userCacheStagingRoot(driveID)`: new; reports the old user cache staging folder and whether this install owns it (not portable, and the default cache resolves to that folder, also through symlinks).
- `sameMountStagingPath(left, right)`: new; cleaned path comparison, case-insensitive on Windows.

**Pros:**
- Journal records with absolute staging paths from before the upgrade or before a cache move stay recoverable.
- Another install's pending writes are never deleted or counted against this install's quota.
- Encryption choice fails safe when preferences are unreadable.

**Cons / risks:**
- Staging location changes on upgrade; correctness depends on the legacy root logic.
- Ownership detection relies on path comparison and symlink resolution, which can misjudge unusual setups (then the folder is only read).
- Adds a dependency from `mountcontroller` on `datadir`.

### `backend/mountcontroller/writer_adapter_test.go` (Modified, +148 -0)

**Reason:** Cache location, mounted drive encryption setting and the portable copy staging fix. Tests the new staging root helpers and the preference read.

**Changes:**
- `TestWriterStagingRootUsesCacheDirectoryWithoutExtraTDrive`: new staging root is `CacheDir()/mount-staging/<drive>`.
- `TestWriterLegacyStagingRootPreservesPreviousDefaultLocation`: legacy root keeps `<user cache>/TDrive/mount-staging/<drive>`.
- `TestWriterLegacyStagingRootsIncludesPendingPreviousCustomVolume`: a previous custom cache scheduled for cleanup is included only while its volume marker matches.
- `TestWriterStagingRootSetsOnlyReadsUserCacheRootOfAnotherInstall`: in a portable install the user cache staging folder is in the shared set, not the owned set.
- `TestMountPlaintextNewFilesFollowsSavedPreference`: no preference means encrypt, a saved `PlaintextNewFiles` is applied, and a corrupt preference file falls back to encrypt.

**Pros:**
- Covers the safety rules (marker match, ownership) that protect another install's data.

**Cons / risks:**
- Tests change global `datadir` overrides and read the real user cache path; they must not run in parallel with other tests in the package.

### `backend/mountdav/pending_create.go` (Modified, +185 -18)

**Reason:** Mounted drive fix (upstream code): a file just created empty can be moved, renamed, listed, read and have its properties set before it uploads, and a move leaves nothing at the old name. Empty creates are deferred for a grace period, so other requests must see and flush them.

**Changes:**
- `pendingCreateStore.committing`: new field; map of paths whose deferred commit is in flight, each with a completion channel.
- `pendingCreateStore.reapDue(ctx)`: changed; uses `beginCommitLocked` and `runCommit` instead of a local `duePath` type.
- `pendingCreateStore.flush(ctx, path)`: new; commits now every pending entry at or below `path` and waits for in-flight commits there (or for the context to end).
- `pendingCreateStore.pending(path)`: new; reports whether a path has a not-yet-committed empty create and when it was armed.
- `pendingCreateStore.pendingChildren(directory)`: new; pending creates directly inside a directory.
- `pendingCommit`: new type (path, entry, finished channel).
- `pendingCreateStore.beginCommitLocked(path, entry)`: new; moves an entry from pending to in flight.
- `pendingCreateStore.runCommit(ctx, item)`: new; runs the commit, then clears the in-flight record and closes the channel.
- `pendingPathWithin(candidate, root)`: new; path equal to or under root.
- `readApplication.commitDeferredEmptyCreate(ctx, path)`: changed; the Put carries `If-None-Match: *` so a concurrent write is never overwritten with empty content; a precondition failure is logged and skipped.
- `readApplication.pendingCreateInfo(name)`: new; returns a synthetic empty file entry for a pending create.
- `readApplication.addPendingCreateChildren(snapshot, name)`: new; adds pending creates to a Depth 1 PROPFIND listing.
- `pendingCreateFileInfo(writable, armedAt)`: new; builds the `fileInfo` for a pending empty file.

**Pros:**
- Clients that create then immediately rename or inspect a file (Finder, Explorer, editors) behave as expected.
- The create-only condition makes the deferred commit safe against racing writes.

**Cons / risks:**
- More shared state and locking in the DAV layer.
- `flush` waits on in-flight commits, which can slow a MOVE when Telegram is slow.

### `backend/mountdav/pending_create_test.go` (Modified, +134 -0)

**Reason:** Covers the pending empty create fixes.

**Changes:**
- `TestServePUTCommitsDeferredEmptyCreateWhenNothingFollows`: changed; also checks the deferred commit carries `If-None-Match: *`.
- `orderRecordingWriteCoordinator` (with `Put`, `Move`, `operations`): new test helper that records operation order.
- `TestServeMOVECommitsPendingEmptyCreateBeforeMoving`: the empty file is committed before the MOVE, and nothing is committed later at the old path.
- `TestServePROPPATCHAcceptsPendingEmptyCreate`: PROPPATCH on a pending file returns 207 without forcing the commit.
- `TestServeReadsSeePendingEmptyCreate`: PROPFIND Depth 0 and Depth 1 and GET see the pending file as empty, without committing it.

**Pros:**
- Verifies ordering, not just final state.

**Cons / risks:**
- None notable.

### `backend/mountdav/proppatch.go` (Modified, +3 -0)

**Reason:** Pending empty create fix. Setting properties on a just-created empty file failed because the file did not exist remotely yet.

**Changes:**
- `readApplication.validateProppatchTarget(request, ...)`: changed; accepts a path that holds a pending empty create.

**Pros:**
- Windows clients that set metadata right after creating a file no longer fail.

**Cons / risks:**
- Properties on a pending file are accepted without a remote object to check against.

### `backend/mountdav/put_body_buffer.go` (Modified, +6 -13)

**Reason:** Cache location. Temporary files of the mount go through the shared cache temp helpers so they are logged and removed safely.

**Changes:**
- `bufferUnknownLengthPUTBody(response, body)`: changed; seeks back after the copy, logs the write with `datadir.LogTempFileWrite("webdav-put-buffer", ...)`, and removes the file on error with `datadir.RemoveCacheTemp`.
- `closeAndRemoveTempFile(file)`: changed; delegates to `datadir.RemoveCacheTemp`.

**Pros:**
- One cleanup path for cache temp files; less duplicated code.

**Cons / risks:**
- Depends on `datadir` helpers behaving for nil and already closed files.

### `backend/mountdav/resume.go` (Modified, +177 -38)

**Reason:** Cache location and mount resume fixes (upstream code). The resume workspace moves from the system temp folder to the chosen cache folder, opened through a pinned root, and a large seed copy no longer blocks other paths.

**Changes:**
- `resumeStore.ownedRootInfo`: new field; identity of the created workspace folder.
- `newResumeStoreInCache()`: new, replaces `newResumeStoreInTemp()`; creates `tdrive-mountdav-resume-*` in the cache with `datadir.CreateCacheDir`, opens it through `datadir.OpenCacheDir` and `mountscratch.NewStore` with `ParentRoot`, and checks before and after opening that the cache root and workspace are the same non-symlink directories and the cache volume is still valid. On any failure it removes only the folder it created.
- `resumeStore.removeResumeScratchFile(path)`: new; removes a file by base name through the pinned scratch store; missing files are ignored.
- `resumeStore.closeAndRemoveResumeFile(file)`: new method, replaces the package function `closeAndRemoveResumeFile`; logs a close error and removes through the pinned root.
- `resumeStore.Close()`: changed; nil safe, closes the scratch handle and removes the workspace with `datadir.RemoveCacheDirIfSame` when owned.
- `resumeStore.claim(...)`: changed; prepares and seeds the new buffer before taking the store lock, then registers it or discards it on a race or closed store.
- `resumeStore.prepareEntry(total, lockTokens, seed, seedSize)`: new, replaces `createLocked`; reserves quota and seeds the file outside the lock.
- `resumeStore.discardPrepared(entry)`: new; closes, removes and releases quota for an unregistered entry.
- `appendResumeChunk`, `discardLocked`: changed; use `removeResumeScratchFile`.

**Pros:**
- Resume data follows the user's cache choice and fails closed if that volume is gone, instead of falling back to system temp.
- A replaced or symlinked path is never written into or deleted.
- Unrelated resume sequences are no longer stalled by one large seed copy.

**Cons / risks:**
- Much more validation code in the start path; harder to read.
- A mount cannot start writable when the cache volume is unavailable.

### `backend/mountdav/resume_test.go` (Modified, +362 -2)

**Reason:** Covers the cache-backed resume store and the lock change.

**Changes:**
- Existing tests: changed to call `store.closeAndRemoveResumeFile`.
- `TestResumeStoreInCacheUsesSelectedCacheRootAndCleansOnClose`: workspace is a direct child of the cache, mode 0700 on Unix, removed on Close.
- `TestResumeStoreInCacheRejectsUnavailableSelectedVolume`: a changed volume marker makes creation fail with nothing written to system temp.
- `TestResumeStoreInCacheClosePreservesReplacementDirectory`: after the workspace path is replaced, writes go to the pinned original and Close leaves the replacement intact.
- `TestResumeStoreInCacheCloseLeavesWorkspaceWhenVolumeDisappears`: Close returns an error and keeps the folder when the volume changed.
- `TestResumeStoreInCacheIntermediateFileRemovalUsesPinnedRoot`: removing a chunk file removes it in the pinned folder, not the replacement.
- `TestResumeStoreInCacheFinalFileRemovalUsesPinnedRoot`: same for the assembled file.
- `TestResumeStoreSeedCopyDoesNotHoldTheStoreLock`: a blocked seed copy for one path does not block a chunk for another path; quota returns to 0.

**Pros:**
- Directly tests the path replacement and volume loss cases.

**Cons / risks:**
- Tests modify global `datadir` state and environment variables, so they cannot run in parallel.

### `backend/mountdav/server.go` (Modified, +1 -1)

**Reason:** Cache location. The writable server now creates its resume store in the cache.

**Changes:**
- `Server.Start(ctx, config)`: changed; calls `newResumeStoreInCache()` instead of `newResumeStoreInTemp()`.

**Pros:**
- Large resume buffers no longer fill the system temp folder.

**Cons / risks:**
- Writable start fails when the cache is unavailable.

### `backend/mountdav/server_lifecycle_test.go` (Modified, +55 -0)

**Reason:** Covers the fail-closed writable start.

**Changes:**
- `TestWritableServerStartFailsClosedWhenSelectedCacheVolumeIsUnavailable`: with a changed volume marker, `Start` fails, returns a zero status, keeps no listener, HTTP server or resume store, and writes nothing to system temp.

**Pros:**
- Checks there is no silent fallback and no leaked listener.

**Cons / risks:**
- None notable.

### `backend/mountdav/serving.go` (Modified, +21 -3)

**Reason:** Pending empty create fix. Reads must see a file the client was told it created.

**Changes:**
- `readApplication.servePropfind(response, request)`: changed; a not-found target that is a pending create is answered with a one-entry snapshot; otherwise pending children are added to a listing.
- `readApplication.serveFile(response, request)`: changed; a pending create is served as an empty file with normal headers.

**Pros:**
- Listing and reading a just-created file no longer returns 404.

**Cons / risks:**
- The synthetic entry has no remote id or hash until the commit lands.

### `backend/mountdav/writes.go` (Modified, +5 -1)

**Reason:** Pending empty create and resume fixes.

**Changes:**
- `readApplication.servePutResume(...)`: changed; uses `application.resume.closeAndRemoveResumeFile`.
- `readApplication.serveMove(response, request)`: changed; flushes pending creates at the source and destination before the move.

**Pros:**
- A move of a just-created file moves the real file and leaves nothing behind at the old name.

**Cons / risks:**
- A MOVE can now wait for an upload commit.

### `backend/mountos/connector_linux.go` (Modified, +97 -1)

**Reason:** Mounted drive fix (upstream code): the Linux mount location only matches a GVFS mount for the current endpoint. The attachment now reports the real gvfsd-fuse path when one exists.

**Changes:**
- `linuxConnector.Attach(parent, config)`: changed; sets the attachment location to `linuxGVFSMountPath(mountURI)` and falls back to the label when there is no FUSE path.
- `linuxGVFSMountPath(mountURI)`: new; searches `$XDG_RUNTIME_DIR/gvfs` and `~/.gvfs` for a non-symlink directory whose mount spec matches host, port and path prefix; returns it only when exactly one matches.
- `linuxGVFSMountSpecMatches(name, host, port, prefix)`: new; parses a `dav:` GMountSpec directory name, unescapes `prefix`, and requires an exact match of all three.
- `linuxGVFSPrefix(path)`: new; trims trailing slashes, empty becomes `/`.

**Pros:**
- Users and file pickers get an ordinary filesystem path for the mounted drive.
- A stale mount from an earlier endpoint on the same port, an ambiguous match or a symlinked entry is never reported.

**Cons / risks:**
- Depends on GVFS naming conventions, which could change between versions.
- Reads directories in the user's runtime folder on every attach.

### `backend/mountos/connector_linux_test.go` (Modified, +86 -0)

**Reason:** Covers the GVFS mount path lookup.

**Changes:**
- `TestLinuxGVFSMountSpecMatchesExactHostAndPort`: only an exact host, port and prefix `dav:` spec matches; other hosts, ports, missing port or prefix, a different prefix, bad escapes and other schemes do not.
- `TestLinuxGVFSMountPathUsesRuntimeGVFSDirectory`: finds the mount under `XDG_RUNTIME_DIR/gvfs` and ignores a stale prefix.
- `TestLinuxGVFSMountPathUsesLegacyHomeDirectory`: falls back to `~/.gvfs`.
- `TestLinuxGVFSMountPathRejectsAmbiguousOrSymlinkedEntries`: two matches give no path; a symlinked legacy entry is ignored.

**Pros:**
- Uses temporary folders and environment overrides, so no real GVFS is needed.

**Cons / risks:**
- Symlink case is skipped where directory symlinks are unavailable.

### `backend/mountpath/path.go` (Modified, +1 -1)

**Reason:** Mounted drive fixes (upstream code). `CONIN$` and `CONOUT$` are Windows device names that were not treated as reserved.

**Changes:**
- `IsWindowsReservedComponent(component)`: changed; also returns true for `CONIN$` and `CONOUT$` (any case, with or without extension).

**Pros:**
- Prevents creating names Windows cannot open as regular files.

**Cons / risks:**
- Such names, if they already exist on a drive, are now treated as reserved on the mount.

### `backend/mountpath/path_test.go` (Modified, +1 -1)

**Reason:** Covers the added reserved names.

**Changes:**
- `TestIsWindowsReservedComponentMatchesDeviceAliases`: changed; adds `CONIN$`, `CONOUT$`, `conin$.txt` and `ConOut$.mp4` to the reserved list.

**Pros:**
- Checks case and extension handling.

**Cons / risks:**
- None notable.

### `backend/mountscratch/store.go` (Modified, +236 -10)

**Reason:** Cache location. Mount staging and the resume workspace now live in the user's chosen cache folder and must be accessed through a pinned directory handle, so a replaced or symlinked path cannot redirect writes or deletes.

**Changes:**
- `ErrClosed`: new error; returned by I/O on a closed pinned store.
- `Config.ParentRoot` (`*os.Root`), `Config.RootRelative`: new; open the scratch folder below a pinned parent.
- `Store.rootHandle`, `Store.pinnedRoot`, `Store.rootMu`: new fields.
- `NewStore(config)`: changed; with a parent root it opens or creates the folder through `openOrCreateRoot`, checks the display path is the same non-symlink directory, and scans existing files through the handle. Without a parent root the old path-based behaviour remains; mixing the two settings returns `ErrInvalidConfig`.
- `openOrCreateRoot(parent, relative)`: new; walks each component with root-relative `Lstat`/`Mkdir`/`OpenRoot`, rejects `..`, absolute paths and symlinks, verifies each opened directory, and sets mode 0700.
- `Store.FilePath(name)`: new; display path of a validated child name.
- `Store.Close()`: new; releases the pinned handle; safe to call twice.
- `Store.CreateExclusive(name, flags)`: changed; goes through the pinned handle when present.
- `Store.Open(name)`, `Store.Lstat(name)`, `Store.Remove(name)`: new; child operations through the pinned handle or the path.
- `scanRegularFilesInRoot(root)`: new; counts existing regular files through the handle.

**Pros:**
- Writes and deletes stay on the folder that was validated, even if the path is swapped later.
- Backward compatible for path-only callers.

**Cons / risks:**
- Relies on Go `os.Root` (Go 1.24+), raising the toolchain floor.
- Windows cannot rename open folders, so some protections are only exercised on Unix.
- A store now has to be closed to release its handle.

### `backend/mountscratch/store_test.go` (Modified, +206 -0)

**Reason:** Covers the pinned root store.

**Changes:**
- `TestStoreKeepsOperationsOnOpenedRootAfterPathReplacement`: after the parent is renamed and replaced, create, open, lstat and remove act on the original folder; after Close they return `ErrClosed`.
- `TestNewStoreRejectsSymlinkedRootComponent`: a symlinked path component returns `ErrInvalidConfig` and the target is untouched.
- `TestNewStoreRejectsDisplayPathReplacedDuringConstruction`: a display path that no longer matches the handle is refused.
- `TestPinnedStoreSupportsUnicodeLongPathsAndConcurrentOperations`: Unicode and long nested paths work, existing bytes are counted, 24 concurrent creates succeed.

**Pros:**
- Exercises the replacement cases the change exists for.

**Cons / risks:**
- Two tests are skipped on Windows.

### `backend/mountwrite/coordinator.go` (Modified, +17 -1)

**Reason:** Cache location (release the pinned staging handle) and mount recovery fixes (upstream code).

**Changes:**
- `Coordinator.closeOnce`, `Coordinator.closeErr`: new fields.
- `Coordinator.Close(ctx)`: changed; after draining, closes the staging store once if it implements `Close() error`, and returns that result on later calls.
- `Coordinator.existingResult(ctx, record)`: changed; a `CleanupPending` record with only a receipt result (no object id) is reported as the stored error, not as success, so a retry of a rejected commit does not report success.

**Pros:**
- No leaked directory handles after unmount.
- A rejected write cannot be reported as saved on retry.

**Cons / risks:**
- Close now has a side effect on the staging store; callers that shared one store across coordinators would break (none do today).

### `backend/mountwrite/coordinator_test.go` (Modified, +194 -6)

**Reason:** Covers closing the pinned staging root and stabilises a concurrency test.

**Changes:**
- `TestCoordinatorBoundsAdmittedAndConcurrentOperations`: changed; setup uses `t.Context()` and the 30 second timeout starts only after setup, as a hang guard.
- `TestCoordinatorCloseReleasesPinnedStagingRoot`: Close releases the staging handle (`ErrClosed` afterwards) and a second Close succeeds.
- `TestCoordinatorCloseWaitsForActiveOperationBeforeClosingPinnedStagingRoot`: while a move is in its remote commit, Close waits and the staging folder stays usable; after the move finishes, Close returns and the handle is closed.

**Pros:**
- Less flaky on slow Windows runners.

**Cons / risks:**
- Concurrency tests remain timing sensitive.

### `backend/mountwrite/hard_delete_test.go` (Modified, +51 -0)

**Reason:** Mounted drive fix (upstream code): a permanent delete that Telegram already committed is no longer reported as cancelled after 30 seconds while its cleanup runs.

**Changes:**
- `TestCoordinatorHardDeleteBodyStagesAreNotBoundedByMaintenanceTimeout`: a 150 message hard delete runs body deletion and finalize without a deadline and ends in `StateDone`.
- `deadlineCheckingHardDeleteRemote` (with `DeleteBodies`, `FinalizeHardDelete`): new test remote that fails when called under any deadline.

**Pros:**
- Detects a reintroduced timeout directly.

**Cons / risks:**
- None notable.

### `backend/mountwrite/operations.go` (Modified, +8 -0)

**Reason:** Hard delete fix (upstream code). After the namespace change is durable, the rest of the delete scales with the tree size and must not be cut by the 30 second maintenance timeout or by caller cancellation.

**Changes:**
- `Coordinator.confirmCommitted(...)`: changed; for `MutationHardDelete` it calls `resumeHardDelete(context.WithoutCancel(ctx), committed)` instead of `finalizeCommitted` under the maintenance timeout.

**Pros:**
- Large deletes finish and report success; a failure still leaves the journal at a checkpoint for retry.

**Cons / risks:**
- Post-commit work has no deadline, so a stuck remote can hold the operation slot longer.

### `backend/mountwrite/recovery.go` (Modified, +42 -2)

**Reason:** Mount recovery fixes (upstream code) and the fix that stops leftovers in a previous cache's staging folder from using up the quota.

**Changes:**
- `Coordinator.Recover(ctx)`: changed; calls `pruneLegacyStaging` after recovery.
- `legacyStagingPruner`: new interface with `PruneLegacy(keep) int`.
- `Coordinator.pruneLegacyStaging(ctx)`: new; builds the set of staging keys referenced by unfinished journal records and asks the store to remove the other legacy files.
- `Coordinator.recoverCleanup(ctx, record)`: changed; when the hidden cleanup stage is missing or unverifiable (`ErrNotFound`, `ErrInvalidRequest`), logs and falls back to discarding projected parts instead of failing every recovery and mount.

**Pros:**
- A lost stage file no longer blocks the mount forever.
- Old staging leftovers stop counting against the quota.

**Cons / risks:**
- Falling back means a hidden body whose stage vanished is cleaned up from projected parts only.
- Pruning deletes files; it relies on the journal listing being complete.

### `backend/mountwrite/recovery_test.go` (Modified, +48 -0)

**Reason:** Covers the recovery changes.

**Changes:**
- `TestCoordinatorRecoveryRetriesCleanupAfterReceiptRejection`: changed; a same-operation retry of a rejected Put returns an error, not success.
- `TestCoordinatorRecoveryCleansUpWhenTheStageIsGone`: a `CleanupPending` record whose stage was removed is aborted after one discard call, with no failure.

**Pros:**
- Pins both new recovery outcomes.

**Cons / risks:**
- None notable.

### `backend/mountwrite/staging.go` (Modified, +380 -32)

**Reason:** Cache location and memory guard, plus the fixes for portable copies and previous cache staging folders. The disk staging store now uses a pinned root, reads stages left in older locations, keeps the quota honest and reserves memory from the shared budget.

**Changes:**
- `encryptedStagingWorkingSetBytes`: new constant; memory for one plaintext and one ciphertext TDE1 chunk.
- `DiskStagingConfig.ParentRoot`, `RootRelative`, `LegacyRoots`, `SharedLegacyRoots`: new fields.
- `DiskStagingStore.maxAggregateBytes`, `memoryBudget`, `legacyMu`, `legacyRoots`, `sharedLegacyRoots`, `legacyFiles`, `legacyBytes`: new fields.
- `NewDiskStagingStore(config)`: changed; opens the scratch store under the parent root, inventories legacy and shared roots, and takes `memorylimit.ProcessBudget()`.
- `DiskStagingStore.UsedBytes()`: changed; includes legacy bytes.
- `DiskStagingStore.Close()`: new; closes the scratch store.
- `DiskStagingStore.Stage(...)`: changed; resolves the path with `scratch.FilePath` and removes through the scratch store.
- `copyPlaintextToStage`, `copyEncryptedToStage`: changed; reserve the buffer or working set from the memory budget before reading.
- `DiskStagingStore.Open(staged)`: changed; a stage whose path is in a known legacy root is opened there with `openLegacyStagedFile`, otherwise through the scratch store; verification moved to `verifyOpenedStagedFile`.
- `verifyOpenedStagedFile(file, staged, budget)`: new; size and SHA-256 check with a memory reservation for the hash buffer.
- `DiskStagingStore.Remove(ctx, staged)`: changed; legacy paths go to `removeLegacyStagedFile`; active ones through the scratch store.
- `DiskStagingStore.RemoveOperation(ctx, operationID)`: changed; also looks in legacy roots.
- `legacyRootForPath`, `removeLegacyStagedFile`, `isSharedLegacyRoot`, `forgetLegacyFile`: new helpers; removal through `os.OpenRoot` with identity checks, and shared roots never lower the counted quota.
- `DiskStagingStore.PruneLegacy(keep)`: new; removes legacy files present at startup that no unfinished operation references; files that appeared later are left alone. Shared roots are not inventoried, so they are never pruned.
- `openLegacyStagedFile(rootPath, key)`: new; opens a regular file via `os.OpenRoot`, refusing symlinks or a changed file.
- `reserveBytes(size)`: changed; checks scratch plus legacy bytes against the aggregate limit.
- `inspectLegacyStagingRoots(activeRoot, roots)`: new; deduplicates, skips missing, unsafe or replaced roots and returns their regular files and total size.
- `sameStagingPath(left, right)`: new; case-insensitive on Windows.

**Pros:**
- Unsent writes survive an upgrade or cache move and another install's stages are never deleted.
- Staging cannot exceed the shared memory budget.
- Symlinks and swapped folders cannot redirect reads or deletes.

**Cons / risks:**
- Large, security-sensitive change in a core write path; harder to review and to merge with upstream.
- Legacy inventory runs at every mount start and can be slow for big old folders.
- Staging can now wait on, or fail for, memory held elsewhere in the process.

### `backend/mountwrite/staging_memory_budget_test.go` (Added, +115 -0)

**Reason:** Memory guard. Checks that staging reserves memory before reading any data.

**Changes:**
- `countingStageReader`, `newBudgetedStageStore`: new test helpers.
- `TestDiskStagingStoreReservesPlaintextBufferBeforeReading`: a budget smaller than the buffer refuses with `ErrReservationTooLarge` and no reads.
- `TestDiskStagingStoreReservesEncryptedWorkingSetBeforeReading`: same for the TDE1 working set.
- `TestVerifyOpenedStagedFileReservesHashBufferBeforeReading`: hash verification refuses before reading and leaves the budget at 0.

**Pros:**
- Confirms no partial reads or leaked reservations on refusal.

**Cons / risks:**
- Tied to the exact buffer size constants.

### `backend/mountwrite/staging_test.go` (Modified, +279 -0)

**Reason:** Covers legacy, shared and pinned staging behaviour.

**Changes:**
- `TestDiskStagingStorePrunesUnreferencedLegacyFiles`: unreferenced and half-written legacy files are removed, referenced and late files kept, and usage drops to the kept size.
- `TestDiskStagingStoreRecoversAndRemovesLegacyStagedFiles`: a stage from the old location is counted, read with hash check, and removed, after which usage is 0.
- `TestDiskStagingStoreReadsSharedLegacyRootWithoutCountingOrPruning`: a shared folder is not counted or pruned; this install's journaled stage there can be read and removed while the other install's file stays.
- `TestDiskStagingStoreRejectsSymlinkedLegacyStageFile`: a symlinked legacy stage is refused with `ErrInvalidRequest`.
- `TestDiskStagingStoreKeepsWritesOnOpenedRootAfterPathReplacement`: after the cache folder is renamed and replaced, stage, open and remove act on the original.

**Pros:**
- Covers each safety rule of the legacy and shared folders.

**Cons / risks:**
- Some tests skip on Windows.

### `backend/projection/channels.go` (Modified, +1 -0)

**Reason:** Restore fix (upstream code): restoring a trashed folder brings back only what that trash took down. The new `trash_tree_members` table must be cleared with the rest of a channel.

**Changes:**
- `DeleteChannel(db, channelID)`: changed; also deletes `trash_tree_members` rows of the channel.

**Pros:**
- No orphan rows after a drive is removed.

**Cons / risks:**
- None notable.

### `backend/projection/gallery_timeline_cache.go` (Modified, +43 -31)

**Reason:** Fix (upstream code): a gallery timeline load cancelled by one window no longer fails another window waiting for the same load.

**Changes:**
- `galleryTimelineCache.load(ctx, generation, build)`: changed; now a loop. A waiter whose shared load failed with a context error, while its own context is still live, retries and runs its own build instead of returning that error.
- `isContextError(err)`: new; true for `context.Canceled` or `context.DeadlineExceeded`.

**Pros:**
- Closing or navigating one window no longer shows an error in another.

**Cons / risks:**
- A waiter may rebuild the timeline, doing the work twice in that case.

### `backend/projection/gallery_timeline_cancel_test.go` (Added, +85 -0)

**Reason:** Covers the gallery load cancellation fix.

**Changes:**
- `TestGalleryTimelineWaiterSurvivesCancelledLeader`: when the starter of a load is cancelled, a waiter gets its own successful build and the cache holds it.
- `TestGalleryTimelineWaiterHonoursOwnCancel`: a waiter with a cancelled context returns an error at once without building.

**Pros:**
- Covers both sides of the new rule.

**Cons / risks:**
- Uses a 50 ms sleep to order goroutines, which can be timing sensitive on slow runners.

### `backend/projection/hard_delete.go` (Modified, +14 -0)

**Reason:** Restore fix. A permanent delete of a trashed folder must also drop its recorded trash members.

**Changes:**
- `removeHardDeleteTrashEntriesTx(tx, scope)`: changed; deletes `trash_tree_members` rows whose root is the deleted folder or any folder below it (recursive CTE).

**Pros:**
- Keeps the members table consistent with trash entries.

**Cons / risks:**
- One more recursive query per hard delete.

### `backend/projection/namespace.go` (Modified, +11 -0)

**Reason:** Name conflicts: imports and copies use the next free folder name, such as "Photos (2)".

**Changes:**
- `PortableFolderName(name, ordinal)`: new; normalizes a folder name and appends ` (N)` for ordinal 2 and above, without treating a dot as an extension, truncating to stay within the length limit.

**Pros:**
- "Archive.2024" becomes "Archive.2024 (3)" instead of "Archive (3).2024".

**Cons / risks:**
- A second naming helper next to `PortableFileName` that must stay consistent with it.

### `backend/projection/namespace_test.go` (Added, +45 -0)

**Reason:** Covers `PortableFolderName`.

**Changes:**
- `TestPortableFolderNameAppendsSuffixWithoutSplittingExtension`: table of ordinals, dotted names, slashes, trailing dots, empty and reserved names; every result is portable and differs from the file variant for dotted names.
- `TestPortableFolderNameKeepsSuffixWithinLimit`: a 300 byte name is cut to the maximum length and keeps the ` (12)` suffix.

**Pros:**
- Checks results against `CanonicalNameKey`.

**Cons / risks:**
- None notable.

### `backend/projection/read.go` (Modified, +24 -10)

**Reason:** Fixes (upstream code): the folder tree query has a loop guard, and search matches `%` and `_` literally.

**Changes:**
- `OrphanedFiles(db, channelID)`: changed; the recursive CTE carries a visited path; a repeated folder marks the chain broken and ends the walk.
- `Search(db, channelID, query, limit)`: changed; escapes the query and adds `ESCAPE '\'` to both LIKE clauses.
- `escapeLikePattern(s)`: new; escapes `\`, `%` and `_`.

**Pros:**
- A folder cycle from corrupted history no longer hangs the query.
- Searching "100%" or "a_b" returns what the user typed.

**Cons / risks:**
- The path string grows with tree depth; very deep trees cost more memory in the query.

### `backend/projection/read_test.go` (Modified, +34 -0)

**Reason:** Covers the loop guard.

**Changes:**
- `TestOrphanedFilesTerminatesOnAParentCycle`: with folders A and B pointing at each other, `OrphanedFiles` returns within 10 seconds and reports only the file inside the cycle.

**Pros:**
- Guards against a hang with a timeout.

**Cons / risks:**
- None notable.

### `backend/projection/rebuild.go` (Modified, +1 -0)

**Reason:** Restore fix. A projection rebuild must also reset the new members table.

**Changes:**
- `rebuildProjectionTx(tx, channelID)`: changed; clears `trash_tree_members` for the channel.

**Pros:**
- Rebuilt state is consistent.

**Cons / risks:**
- None notable.

### `backend/projection/restore_apply.go` (Modified, +23 -5)

**Reason:** Fix (upstream code): restoring a trashed folder brings back only what that trash took down, not files deleted for good or vanished from Telegram meanwhile.

**Changes:**
- `applyRestoreTree(tx, channelID, op)`: changed; deletes the folder's `trash_tree_members` rows after restore. Doc comment updated.
- `restoreScope.withRestorable(body)`: changed; when members were recorded for this root, only those objects are restorable; with no rows (trash from before the upgrade) the old rule applies.

**Pros:**
- Permanently deleted or vanished files no longer reappear as broken entries.
- Old trash entries keep working.

**Cons / risks:**
- Restore behaviour now depends on a new table, adding a migration path to keep in mind.

### `backend/projection/restore_members_test.go` (Added, +129 -0)

**Reason:** Covers trash member recording and restore.

**Changes:**
- `TestRestoreFolderKeepsPreviouslyDeletedFilesDeleted`: after trash and restore, a kept file returns while a hard-deleted and a vanished file stay gone; no member rows remain.
- `TestRestoreFolderWithoutRecordedMembersRestoresDescendants`: with member rows removed (pre-upgrade trash), descendants are restored as before.
- `TestHardDeleteOfTrashedFolderClearsTrashMembers`: a folder trash records two members, and a hard delete removes them.

**Pros:**
- Covers the new path and the fallback.

**Cons / risks:**
- None notable.

### `backend/projection/schema.go` (Modified, +8 -0)

**Reason:** Restore fix. Adds the table that records what a folder trash took down.

**Changes:**
- `EnsureSchema(db)`: changed; creates `trash_tree_members (channel_id, root_object_id, object_id)` with a composite primary key.

**Pros:**
- `CREATE TABLE IF NOT EXISTS` makes the migration additive.

**Cons / risks:**
- Schema change that upstream would need to adopt too.

### `backend/projection/search_escape_test.go` (Added, +71 -0)

**Reason:** Covers literal search.

**Changes:**
- `searchNames`: new helper.
- `TestSearchMatchesWildcardCharactersLiterally`: "100%", "%", "a_b", a backslash and a case-insensitive query return only literal matches.
- `TestEscapeLikePattern`: escapes `%`, `_` and `\`.

**Pros:**
- Includes a folder hit and case folding.

**Cons / risks:**
- None notable.

### `backend/projection/trash.go` (Modified, +6 -4)

**Reason:** Fix (upstream code): the trash shows the plaintext size of encrypted files.

**Changes:**
- `queryTrashEntries(db, channelID, tail, args...)`: changed; size is `plaintext_size` for encrypted files with a known plaintext size, otherwise `size`, instead of the larger of the two.

**Pros:**
- Trash shows the same size as the drive listing.

**Cons / risks:**
- None notable.

### `backend/projection/trash_size_test.go` (Added, +62 -0)

**Reason:** Covers the trash size fix.

**Changes:**
- `TestTrashEntryReportsPlaintextSizeForEncryptedFile`: an encrypted file stored as 60 bytes with 12 bytes plaintext shows 12 in `TrashEntryByID` and `ListTrashEntries`.
- `TestTrashEntryReportsZeroSizeForFolder`: a folder entry reports zero size, revision and encryption.

**Pros:**
- Simple, direct check.

**Cons / risks:**
- None notable.

### `backend/projection/writable_apply.go` (Modified, +33 -0)

**Reason:** Restore fix. A folder trash now records exactly which objects it took down.

**Changes:**
- `applyTrashTree(tx, channelID, op)`: changed; calls `recordTrashTreeMembers` before `trashFolderTree` for folders.
- `recordTrashTreeMembers(tx, channelID, rootID)`: new; resets and inserts the root, every live subfolder and every live file under it.

**Pros:**
- Restore has an exact record to work from.

**Cons / risks:**
- Extra writes proportional to the folder size on every folder trash.

### `backend/projection/writable_revision_migration.go` (Modified, +1 -0)

**Reason:** Restore fix. The legacy revision backfill replays history from scratch and must clear the new table too.

**Changes:**
- `backfillLegacyRevisionsFromReplay(tx)`: changed; adds `trash_tree_members` to the tables cleared before replay.

**Pros:**
- Replay rebuilds members consistently.

**Cons / risks:**
- None notable.

### `backend/sync/difference.go` (Modified, +20 -13)

**Reason:** Sync fixes (upstream code). If a deletion reported by Telegram's channel difference could not be tombstoned, sync used to mark deletions as current anyway, so the missed deletion was never checked again.

**Changes:**
- `Engine.differenceLocked(ctx, channelID, peer, pts, watermark, parseOpts)`: changed; returns a new `deletionsComplete` flag, false when any page's tombstoning failed.
- `Engine.tombstoneDeleted(channelID, deleted)`: changed; returns whether every affected file was tombstoned (false also when live files cannot be listed).

**Pros:**
- A failed tombstone is caught later by the existence check instead of being lost.

**Cons / risks:**
- More existence checks after transient failures, which cost extra Telegram calls.

### `backend/sync/difference_test.go` (Modified, +43 -0)

**Reason:** Covers the deletion completeness flag.

**Changes:**
- `TestDifferenceFailedTombstoneKeepsExistenceCheck`: when the first tombstone fails, the file stays live after the difference, and a later `ReconcileDeletions` runs the existence check and tombstones it.

**Pros:**
- End-to-end through the fake Telegram client.

**Cons / risks:**
- None notable.

### `backend/sync/initial_scan_spool.go` (Modified, +18 -5)

**Reason:** Fix (upstream code): the initial scan spool keeps the mime type, so a full scan names caption-less media without extension the same way the incremental path does.

**Changes:**
- `ensureInitialScanSpool(db)`: changed; creates the `mime_type` column and adds it with `ALTER TABLE` to spools from older builds.
- `spoolHistoryPage(db, channelID, page)`: changed; stores `MimeType`.
- `eachSpooledBatch(tx, channelID, apply)`: changed; reads `mime_type` back.

**Pros:**
- Consistent file names between initial and incremental sync.

**Cons / risks:**
- A small schema migration on first run.

### `backend/sync/initial_scan_spool_test.go` (Added, +57 -0)

**Reason:** Covers the spool mime type.

**Changes:**
- `TestInitialScanSpoolKeepsMimeTypeAcrossLegacySchema`: on a legacy spool without the column, the migration runs twice safely, the mime type survives a round trip and `MediaName` matches the incremental result.

**Pros:**
- Tests the upgrade path, not only a fresh schema.

**Cons / risks:**
- None notable.

### `backend/sync/sync.go` (Modified, +10 -9)

**Reason:** Sync fixes (upstream code). Uses the new deletion completeness result.

**Changes:**
- `Engine.incrementalLockedWithReplayStatus(...)`: changed; sets deletions current only when `deletionsComplete` is true.
- `Engine.ReconcileDeletions(ctx, channelID)`: changed; uses the first value of `tombstoneMissing`.
- `Engine.tombstoneMissing(channelID, refs, missingSet)`: changed; returns `(tombstoned, failed int)`.

**Pros:**
- Failures are counted instead of silently skipped.

**Cons / risks:**
- Signature change of an internal helper; small merge conflict risk.


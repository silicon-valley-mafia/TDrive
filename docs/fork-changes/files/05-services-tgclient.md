# Services (auth, encryption, folder, file transfers) and Telegram client

This area covers the backend services that sit between the desktop app and Telegram: sign-in, the encryption vault, folder operations, and the file service that runs uploads, downloads, imports and previews. It also covers `backend/tgclient`, the Telegram client wrapper built on gotd. The fork changes here add the temporary password reset, case-insensitive name conflict handling, failed upload retry data, memory budget reservations for transfers and previews, configurable cache and large temporary file locations, and several correctness changes to how uploads record their Telegram messages and how media connections are scoped.

### `backend/services/auth/service.go` (Modified, +125 -17)

**Reason:** Bug fix "Login generation and create locks prevent races" (upstream code). Starting a new login while an older flow was still running could let the old flow take a code meant for the new one or reset its stage when it ended.

**Changes:**
- `Service`: new fields `attempt uint64` (generation counter) and `cancelAttempt context.CancelFunc`, guarded by `mu`.
- `loginFlow` (new type): callback set bound to one attempt generation; methods `WaitCode`, `WaitPassword`, `SendHint`, `CodeRejected` forward to the service only for that attempt (hint and rejection only when still current).
- `StartLogin(ctx, phoneNumber)`: changed - derives a cancellable attempt context, calls `beginAttempt`, passes a `loginFlow` to `coreauth.StartLogin`, and emits `login-error` / `login-success` only if the attempt is still current; a superseded attempt logs at debug and returns.
- `WaitCode(ctx)` / `WaitPassword(ctx, hint)`: changed - now wrappers that delegate to the attempt-aware variants with the current attempt.
- `waitCode(ctx, attempt)` / `waitPassword(ctx, attempt, hint)` (new): return `context.Canceled` if the attempt is no longer current; if the context is already cancelled when a value arrives, the value is put back for the successor.
- `resetAttempt(stage)`: now returns the new generation via `beginAttempt`.
- `beginAttempt(stage, cancel)` (new): cancels the previous attempt, increments the generation, drains code and password channels.
- `finishAttempt(attempt) bool`: changed - only resets stage and channels when the attempt is current; reports whether it was.
- `currentAttempt()`, `isCurrent(attempt)`, `setStageFor(attempt, stage) bool` (new; `setStage` removed).
- `putBack(ch, value)` (new): non-blocking re-send of a value taken by a cancelled waiter.
- Package doc comment extended to describe attempt generations.

**Pros:**
- A stale login flow can no longer steal a code or clear the current flow's stage.
- Previous attempts are actively cancelled instead of left running.

**Cons / risks:**
- More state and locking in a small service; generation logic must stay consistent in every callback.
- `putBack` is best effort; if a newer value already filled the channel the old value is dropped (intended, but subtle).

### `backend/services/auth/service_test.go` (Modified, +45 -0)

**Reason:** Covers the login generation change in `service.go`.

**Changes:**
- `TestNewLoginAttemptSupersedesThePreviousOne`: starting a second attempt makes the first `waitCode` return an error, finishing the old attempt reports false and does not reset the new one, and the new attempt receives the submitted code.

**Pros:**
- Exercises the race directly through the internal attempt API.

**Cons / risks:**
- Uses 1 second timeouts; could flake on a very slow CI runner.

### `backend/services/encryption/password_reset.go` (Added, +407 -0)

**Reason:** Feature "Temporary encryption password reset". Holds the backend side of the reset that sends a one-time code to the signed-in account's Telegram Saved Messages and then either re-wraps the master key or creates a new vault.

**Changes:**
- Constants `PasswordResetModeRewrap` ("rewrap") and `PasswordResetModeNewVault` ("new_vault"); internal limits: 10 minute code lifetime, 60 second resend interval, 5 attempts, 6 digit code, 16 byte salt.
- `passwordResetArchiveTableSQL`: creates `encryption_archived_configs`, where configs replaced by a new vault are kept so a remembered old password can still open older files.
- Errors `ErrResetCodeRateLimited`, `ErrResetCodeInvalid`, `ErrResetCodeExpired`, `ErrResetCodeAttemptsExceeded`, `ErrResetNeedsDataLossConfirm`, `ErrResetCodeDeliveryUnavailable`.
- `SendSavedMessageFunc` (type): callback that posts text to Saved Messages.
- `PasswordResetCode` (type): `ExpiresAt` and `ResendAt`; the code itself is never returned.
- `passwordResetState` (type): channel id, salt, HMAC digest, expiry, attempt count.
- `PasswordResetMode()`: reports "rewrap" when the loaded master key matches the current config, otherwise "new_vault"; changes nothing.
- `RequestPasswordResetCode(ctx)`: requires a delivery callback and an existing vault, enforces the resend interval, generates a random code, sends it outside the lock, rolls back the resend slot if delivery fails, and stores only a salted HMAC of the code.
- `ResetPasswordWithCode(ctx, code, newPassword, hint, confirmDataLoss, beforeCommit)`: validates the new password, refreshes the personal channel config from Telegram first, verifies the code, picks rewrap or new vault (new vault needs `confirmDataLoss`), runs `beforeCommit` (used to remove biometric enrollment), archives the old config for a new vault, builds and publishes the new config, clears the code and stores the master key. Returns the applied mode.
- `ArchivedConfigs(channelID)`: lists archived configs newest first.
- Helpers `archiveConfig`, `refreshedResetConfig` (fails closed when the refresh is unavailable or fails), `resetMasterKeyFor` (returns the loaded key only if its key check matches), `verifyPasswordResetCodeLocked` (constant time compare, attempt counting, expiry), `clock`, `newPasswordResetCode`, `normalizePasswordResetCode` (strips whitespace), `passwordResetDigest` (domain separated HMAC-SHA256).

**Pros:**
- Unlocked vaults keep every file readable after a reset; the data loss path requires explicit confirmation.
- The code is never stored in plain form, is rate limited, expires and locks out after five wrong tries.
- Refreshing before deciding avoids overwriting a vault that another device replaced.

**Cons / risks:**
- Marked temporary; the code only proves control of the Telegram session and adds no cryptographic protection.
- A new vault reset leaves older encrypted files unreadable unless the old password is remembered.
- Adds a new database table created lazily outside the normal migration path.

### `backend/services/encryption/password_reset_test.go` (Added, +350 -0)

**Reason:** Tests for the temporary password reset in `password_reset.go`.

**Changes:**
- Helpers: `savedMessages` fake (`send`, `lastCode`), `newResetTestService`, `wrongResetCode`.
- `TestRequestPasswordResetCodeSendsCodeToSavedMessages`: a request posts a 6 digit code and returns expiry and resend times.
- `TestRequestPasswordResetCodeRequiresDeliveryAndVault`: no delivery callback gives `ErrResetCodeDeliveryUnavailable`; no vault gives `ErrVaultNotConfigured` and sends nothing.
- `TestRequestPasswordResetCodeIsRateLimited`: a second request inside the interval is refused with a `ResendAt` and sends nothing; after the interval it succeeds.
- `TestRequestPasswordResetCodeSendDoesNotBlockReset`: a slow delivery does not block a reset with an earlier code, and a failed delivery releases the resend slot.
- `TestResetPasswordWithCodeRejectsWrongAndMissingCodes`: no request gives expired; four wrong codes give invalid, the fifth gives attempts exceeded, the right code then fails, and the old password still works.
- `TestResetPasswordWithCodeExpires`: a code used after its lifetime is rejected.
- `TestResetPasswordWithCodeRewrapKeepsMasterKey`: unlocked reset uses rewrap, calls `beforeCommit`, keeps the master key, the new password unwraps it, the old one does not, nothing is archived.
- `TestResetPasswordWithCodeNewVaultRequiresConfirmAndArchives`: locked reset needs confirmation before `beforeCommit`, then installs a new key, archives one config and cannot reuse the code.
- `TestResetPasswordWithCodeRefreshesBeforeChoosingRewrap`: a vault replaced on another device is detected after refresh, so the reset asks for new vault confirmation and does not overwrite it.
- `TestResetPasswordWithCodeFailsClosedWhenRefreshFails`: a failed refresh aborts before `beforeCommit` and keeps the code usable.

**Pros:**
- Covers rate limiting, lockout, expiry, both modes and the multi-device case with an injected clock.

**Cons / risks:**
- Large test file tied to internal fields such as `now`; refactors of the service will need test updates.

### `backend/services/encryption/service.go` (Modified, +24 -8)

**Reason:** Feature "Temporary encryption password reset" (delivery callback and reset state), bug fix "Login generation and create locks prevent races" (create lock), and feature "Cache location and memory guard" (ciphertext temp files go through the datadir temp helpers).

**Changes:**
- `Config.SendSavedMessage` (new field): callback for reset code delivery; nil disables it.
- `Service`: new fields `createMu`, `sendSavedMessage`, `resetMu`, `reset`, `resetLastIssued`, `resetSeq`, `now`.
- `NewService(cfg)`: stores `SendSavedMessage`.
- `CreatePasswordContext(...)`: now holds `createMu` across the existence check, publish and store, so two concurrent creates cannot publish different master keys.
- `WriteCiphertextTemp(...)`: unified error path; logs the temp write through `datadir.LogTempFileWrite("encryption-ciphertext", ...)` and removes failed files with `datadir.RemoveCacheTemp`.

**Pros:**
- Prevents two vaults being created by concurrent submits.
- Temporary ciphertext files are tracked and cleaned like other cache temps.

**Cons / risks:**
- Several reset-only fields now live on the core service struct, which upstream may not want.

### `backend/services/encryption/service_test.go` (Modified, +25 -0)

**Reason:** Covers the new create lock in `service.go`.

**Changes:**
- `TestConcurrentCreatePasswordPublishesOneMasterKey`: two concurrent `CreatePassword` calls result in exactly one success and one `ErrPasswordAlreadySet`.

**Pros:**
- Direct regression test for the race.

**Cons / risks:**
- Race tests only fail probabilistically without the lock.

### `backend/services/folder/name_conflict_test.go` (Added, +107 -0)

**Reason:** Tests for feature "Name conflicts" in `folder/service.go`.

**Changes:**
- Helper `liveDisplayName`.
- `TestCreateFolderRefusesCaseOnlyDuplicate`: "photos" is refused next to "Photos".
- `TestCreateFolderRefusesNameOfSiblingFile`: a folder cannot take the name of a sibling file; the error names the file clash.
- `TestRenameFolderRefusesSiblingName`: renaming onto a sibling's name fails and keeps the old name; a case-only rename of the same folder succeeds.
- `TestMoveFolderRefusesNameTakenInDestination`: moving into a folder that already has that name (ignoring case) fails and leaves the name unchanged.
- `TestCreateUniqueFolderSkipsCaseOnlyDuplicate`: `CreateUniqueContext` picks "Photos (2)" and the projection shows it.

**Pros:**
- Covers create, rename, move and unique-name paths, including case-only changes.

**Cons / risks:**
- None notable.

### `backend/services/folder/service.go` (Modified, +91 -0)

**Reason:** Feature "Name conflicts". New folder, Rename and Move refuse a name a sibling already uses (ignoring case) instead of showing an alias such as "Photos (folder 1a2b3c4d5e6f)", and imports get a next-free-name helper.

**Changes:**
- `Create(channelID, name, parentID)`: now checks `siblingNameOwner` before creating and returns "folder '...' already exists here" or "a file named '...' already exists here". `CreateContext` is unchanged.
- `CreateUniqueContext(ctx, channelID, name, parentID)` (new): tries `name`, then `name (2)` up to `name (10000)`, creating the first free one.
- `siblingNameOwner(channelID, parentID, name)` (new): looks up the live dirent by the portable, case-folded name via `projection.LiveDirentByName`.
- `RenameContext(...)`: refuses a new name owned by another sibling; the folder itself may change case.
- `MoveContext(...)`: refuses a move when the destination already holds a live entry with the folder's display name.

**Pros:**
- Users no longer get confusing generated aliases.
- Imports and copies can create sibling copies instead of merging or failing.

**Cons / risks:**
- Behaviour change: operations that previously succeeded with an alias now fail.
- The check is local; two devices can still race and fall back to the projection's alias handling.
- `CreateUniqueContext` may issue many lookups in a folder with many numbered copies.

### `backend/tgclient/client.go` (Modified, +11 -10)

**Reason:** Feature "Copy to". Copies can target any writable shared drive, so the client must report whether this account may post documents to a joined channel.

**Changes:**
- `JoinedBroadcastChannel.CanPostMedia` (new field): true when this account may send documents to the channel. Other fields only realigned.

**Pros:**
- Lets the UI and copy service hide or refuse drives the user cannot write to.

**Cons / risks:**
- None notable.

### `backend/tgclient/download.go` (Modified, +12 -0)

**Reason:** Feature "Cache location and memory guard" and fix "Uploads, downloads and mount writes no longer wait forever on memory held by an idle video cache". Download block buffers are charged to the shared memory budget.

**Changes:**
- `documentDownload.parallel(...)`: each worker reserves `downloadBlockBytes` from `memorylimit.ProcessBudget()` before allocating its buffer and releases it when done.
- `documentDownload.stream(...)`: same reservation for the single stream buffer.

**Pros:**
- Concurrent downloads cannot exceed the process memory budget.

**Cons / risks:**
- Downloads may wait on memory under pressure; a too-small budget fails them with `ErrReservationTooLarge`.

### `backend/tgclient/download_test.go` (Modified, +65 -0)

**Reason:** Tests for the download buffer reservation in `download.go`.

**Changes:**
- `TestDocumentDownloadReservesBufferBeforeReadAndReleasesAfterward`: the budget is charged before the first read and returns to baseline after streaming; bytes match.
- `TestDocumentDownloadDoesNotAllocateWhenBufferCannotFit`: a budget one byte short fails with `ErrReservationTooLarge` before any read.

**Pros:**
- Checks admission happens before allocation.

**Cons / risks:**
- Temporarily changes the process-wide budget limit, so these tests must not run in parallel with other budget users.

### `backend/tgclient/fake.go` (Modified, +19 -0)

**Reason:** Test support for feature "Copy to" (post rights) and upload message tracking.

**Changes:**
- `Fake.postDenied` (new field) and `SetDrivePostAllowed(channelID, allowed)` (new): control the `CanPostMedia` flag returned by `GetJoinedDrivePeer`.
- `GetJoinedDrivePeer(...)`: sets `CanPostMedia` for channels and supergroups.
- `SendFileWithRandomID(...)`: recorded history messages now carry `PeerKind`.

**Pros:**
- Tests can simulate read-only shared drives.

**Cons / risks:**
- None notable.

### `backend/tgclient/fake_resend_media.go` (Modified, +1 -1)

**Reason:** Bug fix "Supergroup shared drive copies work" (link import and copy).

**Changes:**
- `Fake.ResendMedia(...)`: accepts supergroup peers as well as channels.

**Pros:**
- The fake matches the real client's new behaviour.

**Cons / risks:**
- None notable.

### `backend/tgclient/fake_test.go` (Modified, +13 -0)

**Reason:** Covers the new fake post-right control.

**Changes:**
- `TestFakeJoinedDrivePeerReportsSettablePostRight`: toggling `SetDrivePostAllowed` is reflected in `GetJoinedDrivePeer().CanPostMedia`.

**Pros:**
- Keeps the fake trustworthy for copy tests.

**Cons / risks:**
- None notable.

### `backend/tgclient/gotd.go` (Modified, +100 -28)

**Reason:** Bug fixes "An upload records the message Telegram created for that upload, instead of the first new message in the reply", "Media connections are scoped to their download", "Sync no longer treats a Telegram answer it cannot confirm as every message being deleted", "The self profile lookup logs through slog" (all upstream code except the last), plus memory guard for upload parts and write-forbidden classification for "Copy to".

**Changes:**
- `Gotd.uploadPartBudget` (new test seam) and `Gotd.mediaClient` (new): the client whose run scope owns CDN and pool connections.
- `scope(...)`: records `mediaClient` when a client becomes ready; `closeMediaConns()` clears it.
- `registerMediaConnLocked(conns, client, dcID, invoker)` (new): registers a dialed media connection only if its client is still the current scope; otherwise closes it and returns an error; keeps an already registered connection.
- `SelfProfile(...)`: optional photo failure logged with `slog.Warn` instead of `fmt.Printf`.
- `SendControlWithRandomID(...)`: wraps send errors with `classifyWriteError`.
- `sendFileWithThumbnail(...)`: reserves the uploader working set (`reserveUploadPartWorkingSet`) before starting.
- `MissingMessages(...)`: uses new `missingFromChannelMessages(result, batch)`, which errors on an unexpected response type or an inexact answer instead of reporting every id missing.
- `extractMsgIDFromUpdates(updates, randomID)`: prefers the `UpdateMessageID` mapping for this random id anywhere in the list; the fallback only accepts a single new message not claimed by another mapping, and returns 0 (unknown outcome) when ambiguous.

**Pros:**
- Uploads no longer record a wrong message id when Telegram batches updates.
- A dial that finishes after its connection scope ended can no longer leak a connection.
- Sync cannot mass-delete files because of an inexact answer.

**Cons / risks:**
- Ambiguous replies now surface as unknown outcomes, which users see as unconfirmed uploads.
- Core client file with many unrelated changes; likely merge conflicts with upstream.

### `backend/tgclient/gotd_media_scope_test.go` (Added, +63 -0)

**Reason:** Tests for media connection scoping in `gotd.go`.

**Changes:**
- `closeCountingInvoker` (test type).
- `TestMediaConnDialedByAnEndedScopeIsClosedNotRegistered`: a dial from an old client is closed and not registered; a current dial is registered; a duplicate is closed and the first kept; after `closeMediaConns` the pool is closed once and a late dial is refused and closed.

**Pros:**
- Covers every branch of `registerMediaConnLocked`.

**Cons / risks:**
- None notable.

### `backend/tgclient/gotd_pool.go` (Modified, +19 -9)

**Reason:** Bug fixes "A read cancelled by its caller no longer pauses fast downloads from that data center for 30 seconds" and "Media connections are scoped to their download" (upstream code).

**Changes:**
- `dialFilePool(...)`: backoff only when `dialFailureEarnsBackoff` is true; registration goes through `registerMediaConnLocked`; "file pool ready" is logged only for a new pool.
- `dialFailureEarnsBackoff(ctx, err)` (new): false for `context.Canceled` or when the caller's own context has ended (including deadline).

**Pros:**
- One impatient caller no longer slows every later download from that data center.

**Cons / risks:**
- None notable.

### `backend/tgclient/gotd_range.go` (Modified, +5 -7)

**Reason:** Bug fix "Media connections are scoped to their download" (upstream code).

**Changes:**
- `cdnClient(...)`: registers CDN connections through `registerMediaConnLocked`, returning an error when the scope ended during the dial.

**Pros:**
- Same leak protection for CDN connections as for file pools.

**Cons / risks:**
- A request racing a reconnect now gets an error instead of a connection that would never be closed.

### `backend/tgclient/missing_messages_test.go` (Added, +36 -0)

**Reason:** Tests for `missingFromChannelMessages` in `gotd.go` (sync fix).

**Changes:**
- `TestMissingFromChannelMessagesRefusesUnconfirmedAnswers`: another response type or an inexact answer returns an error.
- `TestMissingFromChannelMessagesReportsOnlyAbsentIDs`: empty messages and absent ids are missing; real and service messages are present.

**Pros:**
- Directly guards against the "everything deleted" failure.

**Cons / risks:**
- None notable.

### `backend/tgclient/personal_drive.go` (Modified, +30 -0)

**Reason:** Feature "Copy to" (writable shared drives only).

**Changes:**
- `joinedChannel(channel)`: fills `CanPostMedia`.
- `canPostMedia(channel)` (new): false if left; true for the creator; broadcasts need admin `PostMessages`; supergroup admins may post; other members may post unless their own banned rights (view, send, media, docs) or the default banned rights (send, media, docs) withhold it.

**Pros:**
- Read-only drives are known before a copy starts.

**Cons / risks:**
- Telegram rights rules may change; the local check can disagree with the server, which is why send errors are also classified.

### `backend/tgclient/personal_drive_test.go` (Modified, +37 -0)

**Reason:** Tests for `canPostMedia`.

**Changes:**
- `TestJoinedChannelReportsWhetherThisAccountCanPostMedia`: table of 11 cases (broadcast creator, subscriber, poster, editor; group member, left, media banned, documents banned, stickers banned, default media off, admin ignoring defaults).

**Pros:**
- Clear coverage of the rights matrix.

**Cons / risks:**
- None notable.

### `backend/tgclient/pool_backoff_test.go` (Added, +24 -0)

**Reason:** Tests for `dialFailureEarnsBackoff` in `gotd_pool.go`.

**Changes:**
- `TestPoolDialBackoffIgnoresTheCallersOwnContext`: an expired caller deadline and a cancellation do not earn backoff; a refused dial does.

**Pros:**
- Small and deterministic.

**Cons / risks:**
- None notable.

### `backend/tgclient/resend_media.go` (Modified, +4 -2)

**Reason:** Bug fix "Supergroup shared drive copies work" and feature "Copy to" (clear error when posting is not allowed).

**Changes:**
- `resendMedia(...)`: accepts supergroup destinations (both use `InputPeerChannel`); definite rejections are wrapped with `classifyWriteError`.

**Pros:**
- Copies into supergroup drives work; permission errors are recognisable.

**Cons / risks:**
- None notable.

### `backend/tgclient/resend_media_test.go` (Modified, +12 -3)

**Reason:** Extends tests for write-forbidden classification.

**Changes:**
- `TestResendMediaDistinguishesRejectionFromUnknownAcceptance`: new `forbidden` column and cases for `CHAT_WRITE_FORBIDDEN`, `CHAT_SEND_MEDIA_FORBIDDEN`, `CHAT_SEND_DOCS_FORBIDDEN`, `USER_BANNED_IN_CHANNEL` and `CHANNEL_PRIVATE`, which must match `ErrWriteForbidden`; existing cases must not.

**Pros:**
- Pins the classification list.

**Cons / risks:**
- None notable.

### `backend/tgclient/send_msg_id_test.go` (Added, +60 -0)

**Reason:** Tests for the message id extraction fix in `gotd.go`.

**Changes:**
- `TestExtractMsgIDPrefersTheRandomIDMapping`: the mapped id wins even when a new-message update comes first; without a matching mapping the single new message is used.
- `TestExtractMsgIDFallbackRefusesToGuess`: a message claimed by another mapping is skipped; two unmapped new messages give 0 and `requiredSendMsgID` returns `ErrSendOutcomeUnknown`; a repeated single message is accepted.

**Pros:**
- Covers the ambiguous cases that caused wrong ids.

**Cons / risks:**
- None notable.

### `backend/tgclient/upload_media_retry.go` (Modified, +1 -1)

**Reason:** Feature "Copy to" (write-forbidden classification on uploads).

**Changes:**
- `sendUploadedMedia(...)`: the unknown-outcome error wraps `classifyWriteError(err)`.

**Pros:**
- Callers can detect missing post rights in upload errors.

**Cons / risks:**
- The error is still wrapped as unknown outcome, so callers must check `ErrWriteForbidden` explicitly.

### `backend/tgclient/upload_memory_budget.go` (Added, +34 -0)

**Reason:** Feature "Cache location and memory guard". Uploads reserve the buffers gotd's uploader will allocate.

**Changes:**
- `uploadPartWorkingSetBytes(totalSize, thumbnailSize)` (new): 3 part buffers for small uploads; `3*UploadThreads + 2` part buffers for big, unknown-size, or large-thumbnail uploads.
- `Gotd.reserveUploadPartWorkingSet(ctx, totalSize, thumbnailSize)` (new): blocking reserve from the test budget or `memorylimit.ProcessBudget()`.

**Pros:**
- Reserving the whole working set up front avoids deadlocks from partly held buffers.

**Cons / risks:**
- The estimate depends on gotd internals and must be revisited when gotd is upgraded.

### `backend/tgclient/upload_memory_budget_test.go` (Added, +133 -0)

**Reason:** Tests for `upload_memory_budget.go` and its use in `sendFileWithThumbnail`.

**Changes:**
- `TestUploadPartWorkingSetBytesAccountsForGotdBuffers`: small upload uses 3 parts; large file, unknown size and large thumbnail use the big formula.
- `TestSendFileRejectsBeforeUploaderWhenPartWorkingSetCannotFit`: a budget one byte short fails with `ErrReservationTooLarge` and leaves usage at zero.
- `TestSendFileWaitsForPartWorkingSetAndCancelsWithoutLeak`: a send waits while the budget is held and returns `context.Canceled` on cancel without leaking a reservation.
- `TestReserveUploadPartWorkingSetReleasesAfterUse`: the reservation charges the estimate and a double release returns usage to zero.

**Pros:**
- Uses isolated budgets via the `uploadPartBudget` seam.

**Cons / risks:**
- Uses short timeouts to assert waiting.

### `backend/tgclient/write_forbidden.go` (Added, +30 -0)

**Reason:** Feature "Copy to". A send refused because the account may not post in the destination needs a distinct error so copies and uploads can report it clearly.

**Changes:**
- `ErrWriteForbidden` (new exported error).
- `writeForbiddenRPCErrors`: `CHAT_WRITE_FORBIDDEN`, `CHAT_SEND_MEDIA_FORBIDDEN`, `CHAT_SEND_DOCS_FORBIDDEN`, `CHANNEL_PRIVATE`, `USER_BANNED_IN_CHANNEL`.
- `classifyWriteError(err)` (new): wraps matching RPC errors with `ErrWriteForbidden`, keeping the original in the chain.

**Pros:**
- Small, reusable classification with the original error preserved.

**Cons / risks:**
- The list of RPC error names must be kept current with Telegram.

### `backend/services/file/download.go` (Modified, +64 -2)

**Reason:** Feature "Cache location and memory guard" (previews reserve memory from the shared budget) and bug fix "Opening an image or streaming HLS can drop cached video blocks instead of failing for memory".

**Changes:**
- `PreviewFile(ctx, channelID, msgID)`: also refuses previews whose stored (ciphertext) size exceeds the preview budget; reserves the preview working set from `memorylimit.ProcessBudget()` before downloading and releases it after; a reservation that does not fit returns the existing "too large" error. The downloaded buffer is now taken directly from the attempt instead of copied.
- `previewFileWorkingSetOverheadBytes` (new const, 1 MiB).
- `previewFileWorkingSetBytes(storedSize, plaintextSize)` (new): estimates ciphertext x2 + plaintext x2 + base64 output + overhead, with overflow checks.
- `reservePreviewFileWorkingSet(budget, storedSize, plaintextSize)` (new): non-blocking `TryReserve`; returns `ErrReservationTooLarge` when the budget is nil or full.

**Pros:**
- Previews can no longer push the process past the memory budget.
- Avoids one full copy of the downloaded bytes.

**Cons / risks:**
- A busy budget now makes a preview fail as "too large" instead of waiting, which can be confusing for files that are actually small.
- The working set estimate is a heuristic and may over-reserve.

### `backend/services/file/download_file.go` (Modified, +26 -3)

**Reason:** Feature "Cache location and memory guard". Download temp and staging files are logged through the datadir helpers so storage usage and low space diagnostics name the right folder.

**Changes:**
- `downloadProjectedFileToPath(...)`: now has a named `resultErr`; logs the final temp file with `datadir.LogTempFileWrite("download-final", ...)` on failure, and `datadir.LogStagingWrite` with the final size after verification and on close or replace errors. Adds a `Stat` of the final temp (returns "Disk Error" on failure).
- `downloadSingleEncrypted(...)`: named result; logs the ciphertext temp (`"download-ciphertext"`).
- `downloadPlainPart(...)`: named result; logs part temps (`"download-part"`).
- `downloadEncryptedPartsOrdered(...)`: tracks `partResultErr` per part and logs it in the cleanup closure.

**Pros:**
- Disk write failures are attributed to a specific temp kind and path.

**Cons / risks:**
- Adds logging boilerplate and named results to several functions; easy to miss a path when editing.

### `backend/services/file/download_file_test.go` (Modified, +38 -0)

**Reason:** Bug fix "Discarding a resumable download that was stopped while saving puts the previous file back" (upstream code).

**Changes:**
- `TestDiscardRereadsJobAfterStoppingItsRun`: a run whose cancel moves the job to the saving state with the previous file at the backup path; Discard must restore the previous file to the destination and remove the backup.

**Pros:**
- Reproduces the exact ordering where the job state changes while the run stops.

**Cons / risks:**
- Manipulates internal maps (`downloadRuns`) directly, so it is coupled to implementation details.

### `backend/services/file/download_staging.go` (Modified, +3 -0)

**Reason:** Feature "Cache location and memory guard" (staging write diagnostics).

**Changes:**
- `createFolderDownloadStaging(parentPath)`: logs the created workspace with `datadir.LogStagingWrite("folder-download-workspace", ...)`.

**Pros:**
- Folder download workspaces show up in staging diagnostics.

**Cons / risks:**
- None notable.

### `backend/services/file/file_name_conflict_test.go` (Added, +46 -0)

**Reason:** Tests for feature "Name conflicts" on files (code in `mutations.go`).

**Changes:**
- Helper `seedNamedFile`.
- `TestRenameFileRefusesCaseVariantOfSibling`: renaming a file to a case variant of a sibling's name fails; a case-only rename of the file's own name succeeds.
- `TestMoveFileRefusesNameTakenInDestination`: moving a file into a folder that already holds the name (ignoring case) fails and leaves the parent unchanged.

**Pros:**
- Small, focused tests on the projection fixture.

**Cons / risks:**
- None notable.

### `backend/services/file/import.go` (Modified, +61 -34)

**Reason:** Feature "Cache location and memory guard" (archive extraction moves from the OS temp folder into private workspaces under the selected cache), feature "Import from links" (archive roots in different letter cases import into one folder), and feature "Shared drive encryption hook" (#189 hook on uploads).

**Changes:**
- `stripArchiveRoot(rel, root)`: compares the first path segment with the root ignoring case, so "Backup/a" and "backup/b" both lose the root.
- `runImport(...)`: calls `s.sharedDriveEncryptedUpload(ctx, channelID, encrypt)` and only requires the personal master key when the target is not a shared drive using the hook. Replaces the lazy `os.MkdirTemp("", "tdrive-import-*")` root with one `archiveWorkspace` per extracted archive, all kept until queued uploads flush and then removed.
- `createArchiveImportWorkspace()` (new): creates a `tdrive-import-*` folder via `datadir.CreateCacheDir` and logs it as `archive-import-workspace`.
- `removeArchiveImportWorkspace(dir, info)` (new): removes it with `datadir.RemoveCacheDirIfSame`, logging failures.
- `extractArchiveToWorkspace(ctx, archivePath, workspacePath, expectedWorkspace, encrypt)` (renamed from `extractArchiveToTemp`): extracts straight into the caller's workspace after checking with `Lstat` and `os.SameFile` that it is still the created directory and not a symlink; logs each extracted entry (`archive-import-extraction`); no longer removes the directory itself on error.

**Pros:**
- Large extractions use the user's chosen cache volume instead of a possibly small system temp.
- Workspace identity checks make cleanup safe against path swaps.
- Mixed-case archive roots no longer produce two folders.

**Cons / risks:**
- Import now fails when the selected cache volume is unavailable instead of falling back to the OS temp folder.
- Workspaces live until the whole import flushes, so peak disk use is higher for multi-archive imports.

### `backend/services/file/import_batch_test.go` (Modified, +12 -0)

**Reason:** Adjusts an existing test for the archive workspace change in `import.go`.

**Changes:**
- `TestRunImportArchiveFallbackUsesScheduledUploadCount`: now points the cache at a temp folder and asserts with `assertNoArchiveImportWorkspaces` that no `tdrive-import-*` folders remain.

**Pros:**
- Also checks cleanup on the fallback path.

**Cons / risks:**
- None notable.

### `backend/services/file/import_name_conflict_test.go` (Added, +122 -0)

**Reason:** Tests for feature "Name conflicts" on imports and the case-insensitive archive root in "Import from links".

**Changes:**
- Helper `seedRootFile`.
- `TestRunImportRenamesFolderNextToCaseVariant`: importing "Photos" next to "photos" creates "Photos (2)".
- `TestRunImportRenamesSubfolderNextToCaseVariant`: a source with "Docs" and "docs" subfolders yields two folders, one named "... (2)", and no generated alias (skipped on case-insensitive file systems).
- `TestStripArchiveRootIgnoresCase`: table test for `stripArchiveRoot` with mixed-case roots, the bare root, unrelated and similar prefixes.
- `TestRunImportRenamesFolderNextToSameNamedFile`: importing "Photos" next to a file "Photos" creates "Photos (2)".

**Pros:**
- Covers top-level, subfolder and file-versus-folder clashes.

**Cons / risks:**
- The subfolder test is skipped on macOS and Windows default file systems.

### `backend/services/file/import_retry.go` (Modified, +18 -5)

**Reason:** Feature "Failed upload retry". Files whose upload receipt was lost must appear in Review failed files so they can be uploaded again after a warning.

**Changes:**
- `RunImportWithRetry(...)`: doc comment now states that sends with code `outcome_unknown` are also returned.
- `uploadImportWindow(...)`: collects failures with code `outcome_unknown` in a separate `unknown` list, keeps them out of the "waits for sync" filter, and appends them to the returned retry files; non-retryable failures with other codes are still dropped.

**Pros:**
- Users can see and choose to re-send files that may not have reached Telegram.

**Cons / risks:**
- Callers must treat `outcome_unknown` entries differently from safe retries, or duplicates may be created.

### `backend/services/file/import_retry_test.go` (Modified, +29 -3)

**Reason:** Updates and extends tests for the `outcome_unknown` reporting in `import_retry.go`.

**Changes:**
- `TestFolderImportReportsUnknownAcceptanceAsUnconfirmed` (renamed from `TestFolderImportDoesNotRetryUnknownAcceptance`): an unknown outcome now returns one entry with code `outcome_unknown`.
- `TestFolderImportRetriesADefinitelyRejectedFile` (new): a `MEDIA_INVALID` rejection returns the original source with code `upload_failed` and nothing is sent.
- `TestFolderImportDropsEarlierRetryAfterMatchingSendIsUnconfirmed`: now expects exactly the unconfirmed send to be reported.

**Pros:**
- Pins the split between safe retries and unconfirmed sends.

**Cons / risks:**
- None notable.

### `backend/services/file/import_test.go` (Modified, +203 -0)

**Reason:** Tests for the archive workspace change in `import.go` (feature "Cache location and memory guard").

**Changes:**
- Helpers `captureArchiveImportTrace` (captures debug slog output) and `assertNoArchiveImportWorkspaces`.
- `TestRunImportArchiveWorkspaceUsesSelectedCacheRoot`: the workspace is traced under the selected cache (`storage=tdrive_cache`), never OS temp, and is removed after import.
- `TestRunImportArchiveFailsClosedWhenSelectedCacheVolumeIsUnavailable`: a changed cache volume marker makes the import fail with no uploads.
- `TestRunImportMultipleArchivesKeepWorkspacesThroughUploadFlush`: two archives each get a workspace, both entries upload, and no workspace remains.
- `TestRunImportArchiveCancellationRemovesWorkspace`: cancelling during folder creation returns `context.Canceled`, uploads nothing, emits `import_complete`, and removes the workspace.

**Pros:**
- Checks location, fail-closed behaviour, lifetime and cleanup.

**Cons / risks:**
- Asserts on log text (`component=...`, `storage=...`), which is brittle if log fields are renamed.
- Uses global datadir state; tests must not run in parallel.

### `backend/services/file/import_tree.go` (Modified, +21 -6)

**Reason:** Feature "Name conflicts". Imports use the next free name for subfolders too, not only the top-level folder.

**Changes:**
- `importTreeFolder(...)`: always calls `nextFreeImportFolderName`, not only when `topLevel`.
- `nextFreeImportFolderName(channelID, parentID, name)` (new): uses `projection.NextFreeSiblingName` with the portable, case-folded key against all live siblings (files included); falls back to `projection.NextFreeFolderName` for names the portable rules reject.

**Pros:**
- No more alias folder names for case variants inside imports.

**Cons / risks:**
- Behaviour change: subfolders that previously merged by exact name may now be renamed when a case variant exists.
- One extra lookup per imported folder.

### `backend/services/file/mutations.go` (Modified, +37 -0)

**Reason:** Feature "Name conflicts" for files: Rename and Move refuse a name a sibling already uses, ignoring case.

**Changes:**
- `Rename(ctx, channelID, msgID, newName)`: looks up the file's parent and refuses with "'...' already exists in this folder" when another live sibling uses the name.
- `Move(ctx, channelID, msgID, newParent)`: refuses with "'...' already exists in the destination folder" when the destination holds the file's display name.
- `fileNameTaken(channelID, parentID, name, self)` (new): case-folded portable name lookup, ignores the file itself, and leaves non-portable names to the projection's aliasing.

**Pros:**
- Same rule for files and folders; no confusing aliases.

**Cons / risks:**
- Behaviour change for users and scripts that relied on the alias behaviour.

### `backend/services/file/preview_memory_budget_test.go` (Added, +65 -0)

**Reason:** Tests for the preview memory reservation added to `download.go` (feature "Cache location and memory guard").

**Changes:**
- `TestPreviewFileWorkingSetAccountsOverlappingBuffers`: the estimate equals 2x stored + 2x plaintext + base64 size + overhead.
- `TestPreviewFileWorkingSetRejectsOversizedAndInvalidSizes`: zero, negative and over-budget sizes return `errPreviewTooLarge`.
- `TestReservePreviewFileWorkingSetAccountsAndReleases`: the reservation charges exactly the estimate and a double `Release` returns the budget to zero.
- `TestReservePreviewFileWorkingSetSkipsWhenCapacityIsUnavailable`: a too-small budget returns `ErrReservationTooLarge`, no reservation, and no usage.

**Pros:**
- Pure unit tests with private budgets; no global state.

**Cons / risks:**
- None notable.

### `backend/services/file/rendition.go` (Modified, +6 -4)

**Reason:** Bug fix "Renditions honour If-None-Match, and the rendition lookup is fixed" (upstream code). The post-download re-check used `projection.FileByID`, which does not find trashed files, so a trashed file's thumbnail was never cached.

**Changes:**
- `Rendition(...)`: passes the admitting `lookup` function into `loadRendition`.
- `loadRendition(ctx, f, kind, ref, cacheKey, lookup)`: new `lookup` parameter, used for the re-check after I/O instead of `projection.FileByID`.

**Pros:**
- Trashed file thumbnails are served and cached consistently.

**Cons / risks:**
- Signature change on an internal function; minor merge friction.

### `backend/services/file/rendition_prepare.go` (Modified, +5 -2)

**Reason:** Feature "Cache location and memory guard" (temp file diagnostics and cleanup through datadir).

**Changes:**
- `PrepareRemoteRenditionsWithinBudget(...)`: named results `(written int64, resultErr error)`; the stored source temp is logged as `rendition-source` and removed with `datadir.RemoveCacheTemp` instead of a plain `Close` + `os.Remove`.

**Pros:**
- Consistent temp handling with the rest of the cache code.

**Cons / risks:**
- None notable.

### `backend/services/file/rendition_test.go` (Modified, +23 -0)

**Reason:** Covers the rendition lookup change and the test fix "`TestTrashedFileThumbnailIsServedAndCached` sets up its thumbnail cache".

**Changes:**
- `TestTrashedFileThumbnailIsServedAndCached`: trashes a photo, requests its thumbnail twice with a dedicated thumbnail cache, and expects identical bytes and only one Telegram download.

**Pros:**
- Proves the cache is hit for trashed files.

**Cons / risks:**
- None notable.

### `backend/services/file/resumable_download.go` (Modified, +8 -0)

**Reason:** Bug fix "Discarding a resumable download that was stopped while saving puts the previous file back, instead of leaving it under a hidden backup name" (upstream code).

**Changes:**
- `DiscardResumableDownload(ctx, jobID)`: after stopping the active run, reloads the job with `loadDownloadJob` so the saving status, output digest and backup are seen and the previous file is restored.

**Pros:**
- The user's previous file is no longer stranded at a hidden backup path.

**Cons / risks:**
- One extra database read per discard of an active download.

### `backend/services/file/resumable_download_memory_budget_test.go` (Added, +59 -0)

**Reason:** Tests for the resumable download buffer reservation in `resumable_download_run.go` (memory guard).

**Changes:**
- `TestReserveResumableDownloadBufferRejectsBeforeAllocation`: a budget smaller than one range buffer returns `ErrReservationTooLarge` and allocates nothing.
- `TestReserveResumableDownloadBufferReleasesAfterUse`: the buffer has `RangeReadMaxBytes` length, the budget is charged while it lives and freed on release.
- `TestReserveResumableDownloadBufferHonorsCancellation`: a full budget plus a context deadline returns `DeadlineExceeded` and leaves the existing reservation untouched.

**Pros:**
- Covers reject, release and cancellation paths.

**Cons / risks:**
- Uses a 30 ms timeout; timing based but not flaky in direction.

### `backend/services/file/resumable_download_run.go` (Modified, +25 -2)

**Reason:** Feature "Cache location and memory guard" and fix "Uploads, downloads and mount writes no longer wait forever on memory held by an idle video cache". Each download worker's range buffer is now charged to the shared memory budget.

**Changes:**
- `transferResumableDownload(...)`: each worker gets its buffer from `reserveResumableDownloadBuffer(groupCtx, memorylimit.ProcessBudget())` and releases it when done.
- `validDownloadBlocks(...)`: the verification buffer is reserved the same way.
- `reserveResumableDownloadBuffer(ctx, budget)` (new): blocking `Reserve` of `RangeReadMaxBytes`, honouring cancellation, then allocates the buffer; errors if the budget is nil.

**Pros:**
- Parallel downloads can no longer exceed the process memory budget.

**Cons / risks:**
- Downloads may now wait for memory held by other subsystems, which can slow them under pressure.

### `backend/services/file/resumable_run.go` (Modified, +54 -24)

**Reason:** Bug fixes "An interrupted large upload with a long file name resumes from the parts already in Telegram" and "A part whose size really differs asks for a restart, and its error says which size differs. Discard parts removes all of the upload's parts and clears it from Activity" (upstream code).

**Changes:**
- `errRemotePartMismatch` (new sentinel, "does not match job"): marks a remote part whose size differs from the job.
- `runResumableUpload(...)`: treats `errRemotePartMismatch` like `errResumablePartMismatch` and moves the job to `resumeRestartRequired`.
- `reconcileUploadMessages(...)`: no longer compares the Telegram attachment name with `partAttachmentName` (Telegram rewrites long names); identity rests on upload id, sender, part index and size. Mismatch errors wrap `errRemotePartMismatch` and include a description.
- `remotePartMismatch(windowErr, op, msg, size)` (new): describes the first difference (outside the upload, recorded size, or Telegram size).
- `verifiedCancelIDs(...)`: also collects unrecorded part messages of this job sent by this account (refusing parts from another sender), and no longer compares attachment names.
- `CancelResumableUpload(...)`: refuses only when the manifest may be published; otherwise always reads saved parts from the projection and verifies cancel ids before switching to canceling, instead of reconciling for resume (which failed on mismatched parts and left the upload stuck).

**Pros:**
- Long file names no longer block Resume and Discard forever.
- Discard removes every part of the upload, including unrecorded ones, so nothing is orphaned.
- Error messages say which size differs.

**Cons / risks:**
- Relaxing the name check relies on upload id, sender and size for identity; a weaker check than before, though parts are hashed before trust.
- Changed ordering in `CancelResumableUpload` alters behaviour for existing jobs in edge states.

### `backend/services/file/service.go` (Modified, +50 -29)

**Reason:** Feature "Cache location and memory guard" (staging in the selected cache, guarded temp removal, photo snapshot budget seam), feature "Shared drive encryption hook" (new field), and feature "Copy to" (copy event throttle, updated doc comment).

**Changes:**
- Package doc item 5: copies now go into My Drive or a postable shared drive.
- `Service`: new fields `SharedDriveEncryption` (inert #189 hook), `photoSnapshotBudget` (test seam), `copyEvents copyEventThrottle`.
- `writeCiphertextTemp(...)`: single error path, logs `upload-ciphertext` and removes failures with `discardStagedTemp`.
- `stageUploadPart(...)`: single error path (short read becomes `io.ErrUnexpectedEOF`), logs `upload-part`, uses `discardStagedTemp`.
- `discardStagedTemp(tmp)` (new): wraps `datadir.RemoveTempFile`, which only removes while the selected cache volume is valid and the path still names the opened file.
- `createTempWithFallback(dir, pattern)`: when a custom cache location is configured, always stages in it via `datadir.CreateCacheTemp` instead of next to the source.

**Pros:**
- Staging honours the user's chosen location; cleanup cannot delete a file on a swapped volume.

**Cons / risks:**
- Behaviour change: with a custom cache, uploads from an external drive no longer stage on that drive, which may fill the cache volume.
- The struct gains fields for three unrelated features, increasing merge conflict risk.

### `backend/services/file/service_cache_location_test.go` (Added, +497 -0)

**Reason:** Tests for cache-aware upload sources and staging (feature "Cache location and memory guard") in `upload_single.go` and `service.go`.

**Changes:**
- `TestResumableUploadEligibilityRejectsCacheOwnedSources`: `resumableUploadEligible` is false for cache-owned sources.
- `TestOpenUploadSourcePinsConfiguredCacheFile`: a file inside the configured cache is opened through the pinned cache root and reported as cache-owned.
- `TestOpenUploadSourceTreatsExternalSymlinkToCacheAsCacheOwned`: an outside symlink pointing into the cache is treated as cache-owned.
- `TestOpenUploadSourceRejectsCacheSymlinkToOutside`: a symlink inside the cache pointing outside is refused.
- `TestOpenUploadSourceDoesNotFallBackWhenCachePreferenceIsUntrusted`: an untrusted cache preference does not silently fall back to a plain open.
- `TestOpenUploadSourceFallsBackForExternalPath`: an ordinary external path opens normally and is not cache-owned.
- `TestCreateTempWithFallbackUsesConfiguredCacheRoot`: staging goes to the configured cache.
- `TestCreateTempWithFallbackDoesNotUseSourceWhenCachePreferenceIsUnavailable`: an unavailable custom cache fails instead of staging next to the source.
- `TestDiscardStagedTempLeavesFileWhenCustomCacheVolumeChanges`: a changed volume marker prevents removal.
- `TestDiscardStagedTempRemovesFileWhenCacheIsValid`: removal works on a valid cache.
- `TestStageUploadPartUsesSourceDirectoryByDefault`: without a custom cache, parts stage beside the source.
- `TestStageUploadPartUsesConfiguredCacheInsteadOfSourceDirectory`: with a custom cache, parts stage there (helper type `namedUploadReadSeeker`).
- `TestStageUploadPartFallsBackToCacheWhenSourceDirectoryIsUnavailable`: an unusable source directory falls back to the cache.

**Pros:**
- Broad coverage of symlink and volume-swap edge cases.

**Cons / risks:**
- Large and dependent on global datadir state and platform symlink support.

### `backend/services/file/upload.go` (Modified, +61 -19)

**Reason:** Feature "Import from links" (uploads under a display name different from the staging file name), feature "Failed upload retry" (panics reported as unknown outcome), feature "Shared drive encryption hook" (#189 upload hook), and memory guard staging cleanup.

**Changes:**
- `uploadOptions.fileNames` (new field): optional display names, length checked in `upload(...)`.
- `upload(...)`: uses `displayNameForUpload` for failure reports, warnings and the single upload call; a recovered panic is now wrapped with `tgclient.ErrSendOutcomeUnknown`.
- `uploadVisibleSource(...)`: asks `sharedDriveEncryptedUpload`; for shared drives skips the vault key, refuses multipart encrypted uploads and oversize sealed bodies with `ErrSharedDriveEncryptionUnavailable`, seals via `sealSharedDriveUpload`, and records the envelope's `EncryptionVersion`. Ciphertext temps are removed via `discardStagedTemp`.
- `uploadMultipart(...)`: staged parts are removed via `discardStagedTemp`.
- `displayNameForUpload(path, names, index)` (new): returns the given name or `filepath.Base(path)`.

**Pros:**
- Link imports show the real file name instead of a random staging name.
- A panic after Telegram may have accepted the file is no longer offered as a safe retry.

**Cons / risks:**
- The shared drive hook adds branches to a hot path for a feature that is not implemented yet.
- Large shared drive encrypted uploads are refused until multipart sealing is defined.

### `backend/services/file/upload_backup.go` (Modified, +6 -2)

**Reason:** Feature "Cache location and memory guard". The size check for backup renditions opens the source the same way as the upload, so cache-owned files are pinned.

**Changes:**
- `uploadBackup(...)`: replaces `os.Stat(path)` with `openUploadSource(path)` + `Stat` + `Close`, joining stat and close errors.

**Pros:**
- Consistent symlink and cache checks with the upload path.

**Cons / risks:**
- One extra open per encrypted image backup.

### `backend/services/file/upload_control_test.go` (Modified, +4 -0)

**Reason:** The photo snapshot now reserves from a memory budget, which must be created inside the synctest bubble.

**Changes:**
- `TestCancellingOneImportFileLetsTheImportFinish`: sets `svc.photoSnapshotBudget = memorylimit.NewBudget(1 << 20)` inside the bubble.

**Pros:**
- Keeps the deterministic test working without touching the global budget.

**Cons / risks:**
- None notable.

### `backend/services/file/upload_discard_mismatch_test.go` (Added, +109 -0)

**Reason:** Tests for the resumable upload fixes in `resumable_run.go`.

**Changes:**
- Helpers `interruptedMultipartUpload` (three-part upload crashing after part 0) and `sendPartAs` (puts part 1 in Telegram with a chosen name and size delta).
- `TestResumeAcceptsPartsTelegramRenamed`: a part whose long name had spaces and dashes replaced by underscores still resumes, with one manifest send.
- `TestDiscardRemovesUploadWhosePartHasWrongSize`: a part one byte short makes Resume fail with "does not match job" and the job status become restart required; Discard then removes the job and every upload message.

**Pros:**
- Reproduces both real-world failure modes end to end against the fake client.

**Cons / risks:**
- Relies on crash simulation through a panic hook.

### `backend/services/file/upload_failures.go` (Modified, +37 -2)

**Reason:** Feature "Failed upload retry" (definite failures become retryable, too-large files are not) and feature "Import from links" (named uploads).

**Changes:**
- `UploadWithFailuresNamed(ctx, channelID, filePaths, parentIDs, displayNames, encrypt)` (new): validates and sanitises display names with `safeURLImportDisplayName`, then runs a resumable, pausable upload with those names.
- `uploadWithFailures(...)`: failure names use `displayNameForUpload`.
- `classifyUploadFailure(...)`: new codes `shared_drive_encryption_unavailable` and `file_too_large`; the default case now sets `Retryable = true` for definite failures (exhausted flood wait, rejected part, local read error).

**Pros:**
- Users can retry failures that cannot have created a duplicate.
- Too-large files are reported clearly and not offered for retry.

**Cons / risks:**
- Default-retryable means any new error path that may leave a message behind must be classified explicitly, or a retry could duplicate.

### `backend/services/file/upload_failures_test.go` (Modified, +57 -0)

**Reason:** Tests for named uploads and retry classification in `upload_failures.go`.

**Changes:**
- `TestUploadWithFailuresNamedKeepsDisplayNameSeparateFromStagingPath`: a staged file uploads under the given display name.
- `TestUploadWithFailuresNamedReportsTheDisplayNameOnFailure`: a transport failure is reported under the display name as `temporary_failure`, retryable.
- `TestUploadFailureEligibility`: new cases for definite rejection (`upload_failed`, retryable), unknown rejection (`outcome_unknown`, not retryable), file too large and pending projection (not retryable).
- `TestUploadWithFailuresOffersRetryAfterADefiniteRejection`: in a two-file batch, the `MEDIA_INVALID` file is retryable and only the other file is sent.

**Pros:**
- Pins the retry eligibility table.

**Cons / risks:**
- None notable.

### `backend/services/file/upload_memory_budget_test.go` (Added, +63 -0)

**Reason:** Tests for the photo snapshot memory reservation in `upload_single.go`.

**Changes:**
- `TestReservePhotoSnapshotWaitsForBudgetAndReleases`: a snapshot waits while the budget is held, is admitted after release, and returns usage to zero.
- `TestReservePhotoSnapshotSkipsWhenItCanNeverFit`: a snapshot larger than the budget, above the 30 MiB cap, or of size zero is skipped without error.

**Pros:**
- Isolated budgets, no global state.

**Cons / risks:**
- Uses short sleeps to assert blocking.

### `backend/services/file/upload_single.go` (Modified, +75 -12)

**Reason:** Feature "Cache location and memory guard" (cache-owned sources are pinned, photo snapshots reserve memory) and feature "Import from links" (display names).

**Changes:**
- `resumableUploadEligible(requested, cacheOwnedSource)` (new): disables the path-reopening resumable path for cache-owned sources.
- `openUploadSource(path)` (new): opens through `datadir.OpenCacheFile`; falls back to `os.Open` only for paths outside the cache; reports whether the source is cache-owned.
- `uploadSingleWithObserver(...)`: now delegates to `uploadSingleWithObserverNamed` with no display name.
- `uploadSingleWithObserverNamed(...)` (new): uses the display name when given, opens with `openUploadSource`, reserves the photo snapshot from the budget (skipping the snapshot when it can never fit), and passes `resumableUploadEligible(...)` to `uploadVisibleSource`.
- `maxPhotoSnapshotBytes` (new const, 30 MiB, previously a local constant).
- `photoSnapshotBudgetForUploads()` (new): test budget or `memorylimit.ProcessBudget()`.
- `reservePhotoSnapshotWithBudget(ctx, budget, size)` (new): blocking reserve; returns not admitted for invalid sizes or `ErrReservationTooLarge`.

**Pros:**
- Cache files cannot be swapped between check and upload.
- Many parallel photo uploads no longer exceed the memory budget.

**Cons / risks:**
- Cache-owned sources lose resumable upload, so a crash restarts them.
- Photo uploads may wait for memory under pressure.


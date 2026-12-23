# Frontend bindings, end-to-end tests, API layer and translations

This area covers the TypeScript side that connects the Svelte UI to the Go backend. The generated Wails bindings expose the new backend services (cache location, memory guard, link import, Copy to, password reset, mounted drive encryption), and the hand-written `frontend/src/api` layer wraps them with typed helpers and browser-mode fallbacks. Playwright end-to-end specs and the Wails mock were extended to cover Copy to, link import, Settings > Storage and the screenshot capture run. The translation catalogs add the strings for these features in all 24 desktop languages and the workspace catalogs.

### `frontend/bindings/TDrive/backend/memorylimit/index.ts` (Added, +11 -0)

**Reason:** Cache location and memory guard. The Go `memorylimit` package is now used in a bound method signature (`SetMemoryLimit`), so the Wails generator emits a module for its types.

**Changes:**
- Re-exports the `Mode` enum and the `Effective` and `Preference` types from `./models.js`.

**Pros:**
- Gives the frontend typed access to memory guard settings without hand-written types.

**Cons / risks:**
- Generated file; any Go type change requires regenerating bindings or the bindings check fails.

### `frontend/bindings/TDrive/backend/memorylimit/models.ts` (Added, +31 -0)

**Reason:** Cache location and memory guard. Generated TypeScript mirror of the Go memory limit types used by Settings.

**Changes:**
- `Effective` interface: new, carries `preference`, `physical_mib`, `effective_mib`, `max_mib`, `minimum_custom_mib`, `mobile`, `ram_known`, `reason`.
- `Mode` enum: new, values `auto`, `low`, `balanced`, `high`, `custom` (plus the generated `$zero`).
- `Preference` interface: new, `mode` and optional `custom_mib`.

**Pros:**
- Frontend and backend share one definition of the memory modes.

**Cons / risks:**
- None notable (generated).

### `frontend/bindings/TDrive/backend/services/file/index.ts` (Modified, +15 -0)

**Reason:** Import from links and Copy to. New file service types used by bound methods are exported by the generator.

**Changes:**
- Exports the `URLImportPreflightState` enum.
- Adds type exports `CopyFolderSource`, `CopyOperationView`, `URLImportArchive`, `URLImportArchiveEntry`, `URLImportArchiveMember`, `URLImportMedia`, `URLImportPlaylist`, `URLImportPlaylistEntry`, `URLImportPreflightResult`, `URLImportVariant`, `URLToolStatus`.

**Pros:**
- Typed access to link import and copy results.

**Cons / risks:**
- Generated barrel file; likely merge conflict point if upstream adds its own file service types.

### `frontend/bindings/TDrive/backend/services/file/models.ts` (Modified, +292 -0)

**Reason:** Import from links and Copy to. Generated models for the link import preflight/resolution results and the new copy operation tracking.

**Changes:**
- `CopyFolderSource` interface: new, selects a live folder in any readable drive (`account_id`, `drive_id`, `folder_id`, `revision`).
- `CopyOperationView` interface: new, summarizes a folder copy or a batch of file copies (file/byte counters, `stage`, `cancel_requested`, timestamps, optional `jobs`).
- `SourceCopyInput`: new optional `encryption` field (Keep, Encrypt or Decrypt).
- `SourceCopyResult`: new fields `operation_id`, `drive_id`, `stage`, `bytes_done`, `bytes_total`, `encrypted`.
- `URLImportArchive`, `URLImportArchiveEntry`, `URLImportArchiveMember`: new, Internet Archive item/collection listings (manifest version, entries, members, truncation, preselect, rejected count, warnings).
- `URLImportMedia`, `URLImportVariant`: new, media objects on a page and their selectable formats (size, bitrate, audio only, needs FFmpeg merge, availability).
- `URLImportPlaylist`, `URLImportPlaylistEntry`: new, playlist/channel listing with paging (`start`, `next_start`, `truncated`).
- `URLImportPreflightResult` interface: new, per-link preflight outcome with optional platform, media, archive, playlist, provider and `insufficient_space`.
- `URLImportPreflightState` enum: new, values `valid`, `unknown-size`, `invalid`, `unsupported-scheme`, `unsafe`, `inaccessible`, `too-large`, `no-space`, `telegram`, `platform`, `tool-missing`, `unavailable`, `playlist`, `archive`. Declared in one Go block so the generator output is stable.
- `URLToolStatus` interface: new, availability, version and purpose of an optional helper (yt-dlp, aria2c, FFmpeg).
- `DownloadURLImportTools()` binding, `URLToolStatus.message`, `downloadURLImportTools()` in `src/api/files.ts`, its e2e mock plan and the desktop catalog strings: Settings > Imports downloads missing helpers (desktop only).

**Pros:**
- One typed contract for the large link import feature surface.
- Stable enum ordering avoids a flaky generated-bindings check.

**Cons / risks:**
- Large generated diff; regenerating against upstream changes may conflict.

### `frontend/bindings/TDrive/internal/app/app.ts` (Modified, +359 -13)

**Reason:** Cache location and memory guard, Import from links, Failed upload retry, Mounted drive encryption setting and the trash fix "Trash calls take the channel id". Every new bound `App` method gets a generated wrapper.

**Changes:**
- Browser file import (Failed upload retry): new `BeginBrowserFileImport(name, size, expectedChannelID, batchID, dataURI)`, `WriteBrowserFileImportChunk(token, offset, chunkBase64)`, `ImportBrowserFileToDriveFS(token, parentID, encrypt, expectedChannelID, batchID)`, `AbortBrowserFileImport(token)`.
- Link import: new `BeginURLImportBatch()`, `BeginURLImportBatchFor(itemCount)`, `EndURLImportBatch(batchID)`, `BeginURLImportPreflight()`, `EndURLImportPreflight(preflightID)`, `ResolveURLImports(rawURLs, expectedChannelID, preflightID)`, `ListURLImportPlaylistPage(listURL, start, expectedChannelID, preflightID)`, `ResolveArchiveItem(identifier, expectedChannelID, preflightID)`, `ImportURLToDriveFS(...)`, `ImportURLMediaToDriveFS(...)`, `ImportURLWithOptions(request)`, `ImportArchiveFileToDriveFS(...)`, `PrefetchURLImport(request)`, `PrefetchArchiveFile(...)`, `URLImportTools()`, `SetURLImportSpeedLimit(bytesPerSecond)`, `CreateImportFolderForDrive(name, parentID, expectedChannelID)`.
- Cache location and maintenance: new `GetCacheLocation()`, `GetCacheLocationStartupIssue()`, `SelectCacheLocation()`, `UseDefaultCacheLocation()`, `TestCacheLocation()`, `OpenCacheLocation()`, `CopyThumbnailsToSelectedLocation()`, `GetStagingLocation()`, `SelectStagingLocation()`, `UseDefaultStagingLocation()`, `GetCacheUsage()`, `ClearCache(category)`, `GetCacheMaintenance()`, `SetCacheMaintenance(settings)`, `GetStorageDiagnostics()`, `RestartApp()`.
- Memory guard: new `GetMemoryLimit()`, `SetMemoryLimit(preference)`.
- Mounted drive encryption: new `GetMountEncryptNewFiles()`, `SetMountEncryptNewFiles(encrypt)`.
- Trash: `DeleteFromTrashPermanently(channelID, objectID)` and `EmptyTrash(channelID)` now take the channel id.
- Some existing doc comments were regenerated from updated Go comments.

**Pros:**
- Frontend calls are typed and match the Go method IDs.
- Trash calls are bound to an explicit drive, so they cannot act on whichever drive happens to be active.

**Cons / risks:**
- Trash signature change breaks any caller that still passes only the object id.
- Large surface area added to the `App` service; generated file is a frequent merge conflict point.

### `frontend/bindings/TDrive/internal/app/driveservice.ts` (Modified, +48 -20)

**Reason:** Copy to (replaces Copy to My Drive). The source-copy methods that only targeted My Drive were replaced by generic copy methods that target any writable drive.

**Changes:**
- Removed `CancelSourceCopies`, `CreateSourceCopyFolder`, `ListSourceCopies`, `ListSourceCopyBatch`, `ListSourceCopyFolders`, `RetrySourceCopy`.
- New `StartCopy(request)`: starts a file or folder copy described by `CopyRequest`.
- New `CancelCopy(expectedAccountID, operationID)`, `RetryCopy(expectedAccountID, operationID)`, `GetCopyOperation(expectedAccountID, operationID)`, `ListCopies(expectedAccountID)`.
- New `ListCopyDestinations(expectedAccountID)`, `ListCopyFolders(expectedAccountID, driveID, parentID)`, `CreateCopyFolder(expectedAccountID, driveID, parentID, name)`.

**Pros:**
- Operation-scoped cancel and retry instead of cancelling every copy.
- Destination drive is explicit in each call.

**Cons / risks:**
- Removing the old methods is a breaking change for any upstream code still using them.

### `frontend/bindings/TDrive/internal/app/encryptionservice.ts` (Modified, +37 -0)

**Reason:** Temporary encryption password reset. Generated wrappers for the Saved Messages reset flow.

**Changes:**
- New `PasswordResetMode()`: reports whether a reset would re-wrap the key or create a new vault, without changing anything.
- New `RequestPasswordResetCode()`: sends a one-time code to Telegram Saved Messages; `resend_at` tells when to retry if rate limited.
- New `ResetPasswordWithCode(code, newPassword, hint, confirmDataLoss)`: verifies the code and sets the new password; `confirmDataLoss` is required in new-vault mode.

**Pros:**
- Doc comments state plainly that the code adds no cryptographic protection.

**Cons / risks:**
- Marked temporary; will need removal or rework when a native recovery design ships.

### `frontend/bindings/TDrive/internal/app/index.ts` (Modified, +15 -1)

**Reason:** Cache location, Copy to, password reset and Import from links. Barrel file updated for the new app model types.

**Changes:**
- Adds type exports `CacheCategoryUsage`, `CacheClearResult`, `CacheHealthReport`, `CacheLocation`, `CacheMaintenanceSettings`, `CacheUsageReport`, `CopyDestination`, `CopyFolderPage`, `CopyRequest`, `CopyStartResponse`, `PasswordResetResult`, `StagingLocation`, `StorageDiagnostics`, `ThumbnailCopyResult`, `URLImportRequest`.
- Removes the `SourceCopyFolderPage` export.

**Pros:**
- Keeps imports from `internal/app` complete.

**Cons / risks:**
- Removed export breaks imports of `SourceCopyFolderPage`.

### `frontend/bindings/TDrive/internal/app/models.ts` (Modified, +249 -11)

**Reason:** Cache location and memory guard, Copy to, password reset, Import from links and Mounted drive encryption setting. Generated models for the new app-level results.

**Changes:**
- `CacheCategoryUsage`, `CacheClearResult`, `CacheUsageReport`: new, Settings > Storage usage breakdown and clear results.
- `CacheHealthReport`: new, "Test folder" result (read/write speed, free space, low space).
- `CacheLocation`: new, selected base, actual directory, free bytes, warning, `pending_restart`.
- `CacheMaintenanceSettings`: new, thumbnail limit, default limit, max age days, clear on logout.
- `StagingLocation`: new, large temporary files folder with `pending_restart`, `issue`, `free_bytes`.
- `StorageDiagnostics`: new, text block for bug reports (directories, portable flag, usage).
- `ThumbnailCopyResult`: new, result of copying thumbnails to a new location.
- `CopyDestination`, `CopyFolderPage`, `CopyRequest`, `CopyStartResponse`: new, Copy to destinations, folder listing, request and start response.
- `PasswordResetResult`: new, envelope with `mode` (`rewrap` or `new_vault`), `expires_at`, `resend_at`.
- `URLImportRequest`: new, one queued link (media/variant id, rename, parent, encrypt, batch, `extract`, `media_extras`).
- `SourceCopyFolderPage`: removed (replaced by `CopyFolderPage`).
- Mount doc comment now mentions the mount-wide "encrypt new files" preference.

**Pros:**
- All new Settings and copy data are typed end to end.

**Cons / risks:**
- Large generated diff; removal of `SourceCopyFolderPage` is breaking.

### `frontend/e2e/app.spec.ts` (Modified, +45 -28)

**Reason:** Copy to (replaces Copy to My Drive). The existing shared-drive copy journeys were rewritten for the new Copy to dialog and the `StartCopy` / `ListCopyFolders` bindings.

**Changes:**
- Imports `copyStarted`, `MY_DRIVE_DESTINATION`, `sharedDestination` from `./copy-fixtures`.
- Test `a Shared Drive file can be copied to a subfolder in My Drive`: now opens "Copy to…", checks My Drive is the default destination radio, navigates folders through `ListCopyFolders(account, drive, parent)`, presses Start, expects "Copy started, follow it in Activity" and one `StartCopy` request with `encryption: 'plain'`, `allow_decrypt: false` and per-item `encryption: ''`. The open-folder error text changed to "Could not open the folder. Try again."
- Test `the phone can copy a forwarded Shared Drive file from its overflow menu`: same migration for the phone overflow menu.

**Pros:**
- Asserts the exact request shape sent to the backend, so a contract change is caught.

**Cons / risks:**
- Tied to English labels ("Copy to…", "Start"); label changes require test updates.

### `frontend/e2e/channels.spec.ts` (Modified, +95 -64)

**Reason:** Copy to, plus the test fix "The channels end-to-end tests fail on unexpected page errors, like the other specs". Telegram source saves now go through Copy to, and the spec now uses the shared `test`/`expect` from `wails-mock` that fail on page errors.

**Changes:**
- Imports `test` and `expect` from `./wails-mock` instead of `@playwright/test`; the `mockTest` alias is removed.
- `save selected source files to My Drive while a shared drive is active`: checks the Copy to dialog defaults to My Drive and "Keep as is", sends one `StartCopy` request, shows "Starting copy…" with Cancel disabled, then "Copy started".
- `mobile can save a basic group attachment with no viewer or Telegram link`: uses `CreateCopyFolder`; a `not_started` reply shows "Choose a valid destination folder." and a second Start succeeds into the new folder.
- `mobile selects source files from row actions and adds more files by tapping`: dialog name is now "Copy to".
- `Activity restores and checks a pending copy with the source disconnected`: restores a failed operation from `ListCopies`, loads jobs with `GetCopyOperation`, retries with `RetryCopy` ("Retry copy", "Retrying…").
- `Activity shows a committed copy after the save response is lost`: `StartCopy` rejects, a `copy_operation_changed` event still updates Activity to "1 of 1 files" with no Retry or Cancel.
- Several tests add plans for `Haptic`, `ListChannelMedia` and `GetMediaStats` so no unexpected call errors appear.

**Pros:**
- Unexpected page errors now fail these specs.
- Covers lost-response and restart recovery for copies.

**Cons / risks:**
- Larger mock setup per test; more places to update when bindings change.

### `frontend/e2e/copy-fixtures.ts` (Added, +44 -0)

**Reason:** Copy to. Shared fixtures for the new copy bindings, used by several specs and the screenshot capture.

**Changes:**
- `MY_DRIVE_DESTINATION`: new constant, a personal `CopyDestination` that can post.
- `sharedDestination(driveId, title, overrides)`: new, builds a shared `CopyDestination`.
- `copyOperationView(overrides)`: new, builds a `CopyOperationView` with queued defaults.
- `copyStarted(overrides)`: new, builds a `CopyStartResponse` for a started operation.

**Pros:**
- One place to update when the copy model changes.

**Cons / risks:**
- Hand-written shapes can drift from the generated bindings since they are untyped records.

### `frontend/e2e/copy-to.spec.ts` (Added, +141 -0)

**Reason:** Copy to. New end-to-end coverage of the Copy to dialog and Activity rows.

**Changes:**
- `a My Drive folder is copied into a shared drive folder as is`: a My Drive folder defaults to the other drive and sends `StartCopy` with a `folder` source and no items.
- `Encrypt is unavailable for a shared drive destination`: Encrypt is disabled with a reason for a shared drive and enabled once My Drive (with a vault) is chosen.
- `Decrypt needs the confirmation before the copy can start`: Start is disabled until the "copies will not be encrypted" checkbox is checked; the request carries `encryption: 'decrypt'` and `allow_decrypt: true`.
- `Activity shows a running copy and cancels it`: shows stage, file counts and a 50 % progress bar; Cancel copy calls `CancelCopy` and shows Canceling.

**Pros:**
- Covers the encryption choices and the Decrypt confirmation end to end.

**Cons / risks:**
- Mock-based; does not exercise the real backend copy runner.

### `frontend/e2e/failed-upload-history.spec.ts` (Modified, +4 -3)

**Reason:** Failed upload retry. Saved failure reports now keep Retry after a restart.

**Changes:**
- Test renamed to `Activity keeps failed upload details and retry through a restart until history is cleared`; it now expects the Retry button to be visible after restart, the old "To retry, upload these files again." hint to be absent, and Retry to disappear once history is cleared.

**Pros:**
- Locks in the restart-persistent retry behaviour.

**Cons / risks:**
- None notable.

### `frontend/e2e/mobile-shared-copy.spec.ts` (Modified, +53 -3)

**Reason:** Copy to and the fix "Phone tap in selection mode". Covers the phone selection bar entry and copy rows in the Transfers tab.

**Changes:**
- `the phone copies selected Shared Drive files from the selection bar`: button and dialog renamed to "Copy to…" / "Copy to"; mocks `ListCopyDestinations` and `ListCopyFolders`.
- New `the phone selects a tapped My Drive row after Select and offers Copy to for a file and a folder`: after Select, a tap selects the row (no preview opened, no folder navigation) and Copy to is offered.
- New `the phone Transfers tab lists a running copy and opens its details`: a running copy appears in Transfers with "1 of 3 files" and its details show Cancel copy.

**Pros:**
- Guards the phone tap-to-select behaviour.

**Cons / risks:**
- Depends on CSS class selectors (`.topbar-selection-count`, `.mobile-panel`), which are brittle to layout changes.

### `frontend/e2e/screenshots/pages.capture.ts` (Added, +777 -0)

**Reason:** Screenshots. Captures review screenshots of every page and the new feature surfaces into `docs/screenshots/pr-217/`.

**Changes:**
- Constants `OUT_DIR`, `DESKTOP_VIEWPORT` (1440x900), `PHONE_VIEWPORT` (390x844), `PHONE_URL`, `CHANNELS`, `TEAM_ACTIVE`, `DESTINATIONS`, `ROOT`, `MEMORY_LIMIT`, `ALBUM_NAMES`, `SETTINGS_SECTIONS`, `SCENES`.
- Helpers `trashRows`, `boot`, `imageName`, `rowFor`, `tab`, `showCopyEntry`, `openCopyDialog`, `openFolder`, `openActivity`, `openMedia`, `openAccount`, `openDesktopSettings` (skips a section the build does not offer).
- `Scene` interface (slug, title, check, platforms, run).
- 34 scenes, each run per platform as test `NN <title> (<platform>)`: sign-in, My Drive, folder, shared drive, Copy to entry points and dialog states (drives, folder picker, Encrypt disabled, Decrypt confirm, started), Activity copy running/details/failed, media gallery, albums, preview, trash, account and Settings sections, URL import (with Encrypt), encryption reset (new vault and rewrap), Telegram channel, upload queue, join/create drive, search, Transfers tab, drive switcher, phone upload menu.
- `test.afterAll` writes `INDEX.md` with a table linking each captured image and what to check.

**Pros:**
- Reproducible screenshots from the mock for review.

**Cons / risks:**
- Large file that must follow UI changes; not part of the regular suite, so it can go stale unnoticed.

### `frontend/e2e/settings-helpers.ts` (Modified, +6 -3)

**Reason:** Supports the new Settings tests (Storage, Mount, Imports) and the screenshot run, which may switch the workspace language.

**Changes:**
- `openSettingsSection(page, section)`: now finds the dialog by `#settings-modal [role="dialog"]`, opens it via `#profile-menu-settings`, and selects a section by `#settings-nav-<id>` (Photo backup maps to `backup`) instead of translated accessible names.

**Pros:**
- Helper keeps working after a language change.

**Cons / risks:**
- Depends on element IDs staying stable.

### `frontend/e2e/settings.spec.ts` (Modified, +81 -4)

**Reason:** Cache location and memory guard, Mounted drive encryption setting and Import from links (Settings > Imports).

**Changes:**
- `the shortcut opens Settings, arrows move between sections, Escape returns`: now also passes through the new Imports section and checks the "Dropped, pasted and typed links" select defaults to `immediate`.
- New `Storage settings show the active cache location and handle changes`: shows path and memory limit; Change calls `SelectCacheLocation` and shows "Restart TDrive to use the new location."; Default calls `UseDefaultCacheLocation`; Open calls `OpenCacheLocation`.
- New `Storage settings show cache usage, clear thumbnails and test the folder`: shows "50 MB used"; Clear on thumbnails calls `ClearCache('thumbnails')` and reports "Cleared 50 MB"; Test folder shows read/write speeds.
- `Mount is hidden where drives have no letters` replaced by `Mount offers only the encryption choice where drives have no letters`: the Mount section shows no drive letter but an "Encrypt new files saved to the mounted drive" switch, on by default, that calls `SetMountEncryptNewFiles(false)`.

**Pros:**
- Covers the main Storage panel flows and the new mount switch.

**Cons / risks:**
- Changes the expectation that Mount is hidden on non-Windows; it is now always present.

### `frontend/e2e/source-copy-dialog.spec.ts` (Modified, +20 -17)

**Reason:** Copy to. Layout tests of the copy dialog follow its rename and new controls.

**Changes:**
- `copyPlans(...)` helper: mocks `ListCopyDestinations` and `ListCopyFolders`.
- `expanded copy selection keeps long names compact and explains renames`: dialog "Copy to", Start button, Keep text "Files are copied exactly as they are stored."
- `the mobile copy sheet keeps its footer in view with a long selection`: checks "Keep as is" is selected and Start/Cancel stay in view.
- `keyboard focus follows the copy folder editor`: waits on `ListCopyFolders`.
- `reduced motion keeps the busy copy sheet reachable after a swipe`: uses `StartCopy`; checks Cancel is disabled and in view while starting.

**Pros:**
- Keeps layout regressions covered after the rename.

**Cons / risks:**
- None notable.

### `frontend/e2e/trash.spec.ts` (Modified, +1 -1)

**Reason:** Fix "Trash calls take the channel id".

**Changes:**
- Permanent delete test now expects `DeleteFromTrashPermanently` args `[<number>, 'f:2615']`.

**Pros:**
- Asserts a channel id is passed.

**Cons / risks:**
- Uses `expect.any(Number)`, so a wrong channel id would still pass.

### `frontend/e2e/url-import.spec.ts` (Added, +120 -0)

**Reason:** Import from links. End-to-end coverage of the Import from URL review dialog.

**Changes:**
- `URL import review explains every row and queues only importable links`: shows "Blocked for safety" for an unsafe link, "Not enough cache space" with its hint and the Google Drive provider label; Queue stays disabled while a blocked row is present; then only the valid links are queued.
- `a public Telegram post is reviewed as a Telegram copy and queued`: shows "Telegram post" and "nothing is re-uploaded", then queues one import.
- `Load more appends the next page of a long playlist`: 50 playlist entries; "Load 50 more videos" calls `ListURLImportPlaylistPage(list, 51, 1, preflightID)` and shows 70.

**Pros:**
- Checks that unsafe and no-space links never reach the import calls.

**Cons / risks:**
- Accepts either `ImportURLToDriveFS` or `ImportURLWithOptions`, so it does not pin which path is used.

### `frontend/e2e/wails-mock.ts` (Modified, +43 -2)

**Reason:** Cache location and memory guard, Copy to, Mounted drive encryption setting and Import from links. Default mock plans for the new startup calls so every spec boots without unexpected-call errors.

**Changes:**
- `DEFAULT_METHODS`: adds plans for `GetCacheLocation`, `GetCacheLocationStartupIssue`, `SelectCacheLocation`, `UseDefaultCacheLocation`, `OpenCacheLocation`, `GetCacheUsage` (sample categories), `ClearCache`, `GetCacheMaintenance`, `SetCacheMaintenance`, `TestCacheLocation`, `RestartApp`, `CopyThumbnailsToSelectedLocation`, `GetStagingLocation`, `SelectStagingLocation`, `UseDefaultStagingLocation`, `GetStorageDiagnostics`, `GetMountEncryptNewFiles` (true), `SetMountEncryptNewFiles`, `SetURLImportSpeedLimit`; replaces `ListSourceCopies` with `ListCopies`.
- `jsonResponse`: serializes `undefined` as `null`.
- Bound call handler: answers the Clipboard.Text runtime call (object 1, method 1) with an empty string.

**Pros:**
- Specs stay short; new startup calls do not need per-test plans.

**Cons / risks:**
- Defaults can hide a missing per-test expectation.

### `frontend/playwright.screenshots.config.ts` (Added, +43 -0)

**Reason:** Screenshots. Separate Playwright config for the capture run.

**Changes:**
- `defineConfig`: test dir `./e2e/screenshots`, match `**/*.capture.ts`, one worker, no retries, reduced motion, 1440x900 Chromium, output `test-results-screenshots`, web server `npm run build && npm run preview` on port 4173.

**Pros:**
- Kept out of the regular suite by its file pattern.

**Cons / risks:**
- Full production build before capture makes the run slow.

### `frontend/tsconfig.json` (Modified, +1 -1)

**Reason:** Screenshots. The new config file must be type-checked.

**Changes:**
- `include`: adds `playwright.screenshots.config.ts`.

**Pros:**
- Type errors in the config are caught by the type check.

**Cons / risks:**
- None notable.

### `frontend/src/api.archive.test.ts` (Added, +90 -0)

**Reason:** Import from links (Internet Archive items and collections). Unit tests for the archive normalization and bindings wrappers in `api/files.ts`.

**Changes:**
- `keeps only safe, well-formed entries and never invents sizes`: drops path-traversal, bad-group and duplicate entries, turns a negative size into -1, a bad MD5 into "", rejects an unsafe preselect, an unsafe identifier and an empty item.
- `turns an archive preflight without usable files into unavailable`: an archive result with no usable entries becomes state `unavailable` with a message.
- `lists collection members and calls the archive bindings with every argument`: `resolveArchiveItem`, `importArchiveFileToDriveFs` and `createImportFolderForDrive` forward every argument and return normalized values (a taken folder name becomes "Docs (2)").
- `uses the ordinary batch for small imports and a sized batch for large ones`: `beginURLImportBatchFor(5)` uses `BeginURLImportBatch`, 400 uses `BeginURLImportBatchFor(400)`.

**Pros:**
- Validates the defensive parsing of untrusted archive listings.

**Cons / risks:**
- None notable.

### `frontend/src/api.media.test.ts` (Modified, +99 -0)

**Reason:** Import from links. Adds coverage of the URL preflight and platform media wrappers to the existing media API test.

**Changes:**
- Hoisted binding mocks gain `ImportURLToDriveFS`, `ImportURLMediaToDriveFS`, `URLImportTools`, the browser file import calls, `BeginURLImportBatch`, `EndURLImportBatch`, `ResolveURLImports`, `BeginURLImportPreflight`, `EndURLImportPreflight`.
- New suite `URL import preflight API`:
  - `creates, resolves within, and ends the independent review session`: preflight session id is passed through to `ResolveURLImports` and `EndURLImportPreflight`.
  - `normalizes platform media, drops malformed entries, and downgrades empty platform pages`: camelCase output, invalid owners and kinds dropped, missing default variant replaced by the first valid one, a platform page without media becomes `unavailable`, `tool-missing` keeps its message.
  - `imports a selected platform media variant and reports helper tools`: `importURLMediaToDriveFs` forwards arguments; `urlImportTools` drops entries without a name.

**Pros:**
- Confirms malformed backend replies cannot reach the review dialog.

**Cons / risks:**
- Adds many mocks to an existing file, making it longer to maintain.

### `frontend/src/api.ts` (Modified, +2 -0)

**Reason:** Cache location and memory guard. Exposes the new API modules through the main barrel.

**Changes:**
- Re-exports `./api/cache-location` and `./api/memory-limit`.

**Pros:**
- Callers import from one place.

**Cons / risks:**
- None notable.

### `frontend/src/api/cache-location.ts` (Added, +31 -0)

**Reason:** Cache location and memory guard. Typed wrappers for the cache folder choice in Settings > Storage.

**Changes:**
- Re-exports the `CacheLocation` type.
- `getCacheLocation()`, `selectCacheLocation()`, `useDefaultCacheLocation()`, `getCacheLocationStartupIssue()`, `openCacheLocation()`: new, each calls the matching binding through `invokeBackend`.

**Pros:**
- Thin, typed and consistent with the other API modules.

**Cons / risks:**
- None notable.

### `frontend/src/api/cache-maintenance.ts` (Added, +161 -0)

**Reason:** Cache location and memory guard. Settings > Storage housekeeping: usage, clearing, limits, health check, large temporary files folder, restart and diagnostics.

**Changes:**
- Interfaces `CacheCategoryUsage`, `CacheUsageReport`, `CacheClearResult`, `CacheMaintenanceSettings`, `CacheHealthReport`, `StagingLocation`, `ThumbnailCopyResult`, `StorageDiagnostics`.
- `appBindings()` / `call(name, ...args)`: lazily import the app bindings and fail with "<name> is unavailable in this build" when missing.
- `plain(value, fallback)`: merges a reply over defaults.
- `getCacheUsage()` (always returns a categories array), `clearCache(category)`, `getCacheMaintenance()`, `setCacheMaintenance(settings)`, `testCacheLocation()`, `restartApp()`, `copyThumbnailsToSelectedLocation()`, `getStagingLocation()`, `selectStagingLocation()`, `useDefaultStagingLocation()`, `getStorageDiagnostics()`: new wrappers.
- `formatStorageBytes(size)`: new, 1024-based human size; a dash for unknown values.
- Constants `THUMBNAIL_LIMIT_CHOICES` (default, 256 MiB to 10 GiB) and `MAX_AGE_CHOICES` (never, 7, 30, 90, 180 days).

**Pros:**
- Lazy loading keeps modules and tests that never open Storage independent of these bindings.
- Defaults guard the UI against partial replies.

**Cons / risks:**
- Hand-written interfaces duplicate the generated models and can drift.
- String-based binding lookup loses compile-time checks of names and arguments.

### `frontend/src/api/files.ts` (Modified, +678 -0)

**Reason:** Import from links, Failed upload retry (browser file import) and Temporary encryption password reset. The file API gains wrappers and strict normalizers for all new backend calls.

**Changes:**
- Binding access: imports the app bindings namespace and resolves newer exports with `Reflect.get` or `appBinding(name, unavailable)`, so partial test mocks and the first binding-generation build still work.
- Password reset: `PasswordResetMode` type, `PasswordResetView` interface, `normalizePasswordResetView(value, fallback)`, `getPasswordResetMode()`, `requestPasswordResetCode()`, `resetPasswordWithCode(code, newPassword, hint, confirmDataLoss)`.
- Preflight session: `beginURLImportPreflight()`, `endURLImportPreflight(id)`.
- `resolveURLImports(rawURLs, expectedChannelID, preflightID)`: requires one result per URL with a known state and valid size; keeps platform, message and provider; normalizes media, archive and playlist; downgrades a platform, archive or playlist result with nothing usable to `unavailable`.
- Playlists: `normalizeURLImportPlaylist(value)` (YouTube watch URLs only, deduplicated, capped at 50, bounded `nextStart`), `listURLImportPlaylistPage(listURL, start, channel, preflightID)`.
- Internet Archive: `normalizeURLImportArchive(value)` with helpers `archiveSize`, `archiveWarnings`, `safeArchivePath` (rejects absolute, backslash, empty, `.` and `..` segments), `normalizeArchiveEntry`, `normalizeArchiveMember`; caps of 5000 entries, 200 members, 20 warnings. `resolveArchiveItem(...)`, `importArchiveFileToDriveFs(...)`, `prefetchArchiveFile(...)`.
- Media: `normalizeURLImportMedia` and `normalizeURLImportVariant` (known kinds and owners only, caps of 20 media and 12 variants, text bounded to 300 characters), `importURLMediaToDriveFs(...)`.
- Requests: `URLImportRequest` interface and `urlImportRequestPayload`, `importURLWithOptions(request)`, `prefetchURLImport(request)`, `importURLToDriveFs(...)`.
- Batches and tools: `beginURLImportBatch()`, `beginURLImportBatchFor(itemCount)` (sized batch above 20 items), `endURLImportBatch(id)`, `setURLImportSpeedLimit(bytesPerSecond)` (ignored by older builds), `URLImportToolStatus` and `urlImportTools()`.
- `createImportFolderForDrive(name, parentId, channel)`: new, a taken name becomes "name (2)".
- Browser file import: `beginBrowserFileImport(...)`, `writeBrowserFileImportChunk(token, offset, chunk)` (validates the returned offset), `importBrowserFileToDriveFs(...)`, `abortBrowserFileImport(token)`.

**Pros:**
- Every backend reply is validated and bounded before it reaches the UI.
- Missing bindings fail with a clear message instead of a crash.

**Cons / risks:**
- Large addition to an already central file; harder to review and likely to conflict with upstream edits.
- Reflection-based lookups bypass TypeScript checks on binding names.
- Frontend caps mirror backend constants and must be kept in sync by hand.

### `frontend/src/api/memory-limit.test.ts` (Added, +73 -0)

**Reason:** Cache location and memory guard. Unit tests for the memory limit adapter.

**Changes:**
- `normalizes Wails snake_case fields into the frontend view model`: maps every field to camelCase.
- `maps customMiB to custom_mib when saving`: `setMemoryLimit` sends `{ mode, custom_mib }`.
- `loads and normalizes the persisted preference`: `getMemoryLimit` returns the normalized view.

**Pros:**
- Pins the snake_case to camelCase contract.

**Cons / risks:**
- None notable.

### `frontend/src/api/memory-limit.ts` (Added, +78 -0)

**Reason:** Cache location and memory guard. Frontend adapter for the memory guard setting.

**Changes:**
- `binding(name)`: resolves `GetMemoryLimit` / `SetMemoryLimit` dynamically and throws when unavailable.
- Types `MemoryLimitMode`, `MemoryLimitPreference`, interface `MemoryLimitSettings`.
- Helpers `asRecord`, `nonNegativeNumber`, `normalizeMode` (unknown modes fall back to `auto`).
- `normalizeMemoryLimit(value)`: new, converts snake_case to camelCase with safe defaults.
- `getMemoryLimit()`, `setMemoryLimit(preference)`: new.

**Pros:**
- Bad or missing values fall back to safe defaults.

**Cons / risks:**
- Dynamic binding lookup loses compile-time checking.

### `frontend/src/api/mount.ts` (Modified, +13 -0)

**Reason:** Mounted drive encryption setting.

**Changes:**
- `getMountEncryptNewFiles()`: new, returns true unless the backend answers an explicit false.
- `setMountEncryptNewFiles(encrypt)`: new, saves the choice for the next mount.

**Pros:**
- Fails toward encryption when the reply is unexpected.

**Cons / risks:**
- None notable.

### `frontend/src/api/operation.ts` (Modified, +7 -0)

**Reason:** Copy to (Encrypt unavailable for shared drives) and Temporary encryption password reset. New backend error codes must be recognized.

**Changes:**
- `OPERATION_ERROR_CODES`: adds `shared_drive_encryption_unavailable`, `password_reset_rate_limited`, `password_reset_code_invalid`, `password_reset_code_expired`, `password_reset_attempts_exceeded`, `password_reset_needs_confirm`, `password_reset_unavailable`.

**Pros:**
- Lets the UI show specific messages for each failure.

**Cons / risks:**
- None notable.

### `frontend/src/api/runtime.ts` (Modified, +7 -0)

**Reason:** Import from links and Copy to. New backend events for progress updates.

**Changes:**
- `RuntimeEventMap`: adds `url_import_progress` (received, total bytes), `url_import_stage` (resolving, acquiring, processing, uploading), `copy_job_changed` (a `SourceCopyResult`), `copy_operation_changed` (a `CopyOperationView` without jobs).

**Pros:**
- Typed event names for live progress.

**Cons / risks:**
- Payloads are typed `unknown` and must be normalized by each consumer.

### `frontend/src/api/source-copies.ts` (Modified, +185 -40)

**Reason:** Copy to (replaces Copy to My Drive). The copy API moves from My-Drive-only batch saves to operation-based copies into any writable drive with an encryption choice.

**Changes:**
- Removed `copyResult`, `listSourceCopyFolders`, `createSourceCopyFolder`, `saveSourceCopies`, `cancelSourceCopies`, `listSourceCopies`, `listSourceCopyBatch`, `retrySourceCopy`.
- `previewSourceCopyNames(names)`: unchanged behaviour, moved.
- New types `CopyStage`, `CopyItemEncryption` (`''`, `encrypt`, `decrypt`), interfaces `CopyInput`, `CopyFolderSource`, `CopyDestination`, `CopyJob`, `CopyOperation`, `CopyStartRequest`.
- New helpers `record`, `text`, `count`, `copyStage` (unknown stages fall back to `queued`), `requireOperation`.
- `copyJob(value)` and `copyOperation(value)`: new, read binding results and `copy_job_changed` / `copy_operation_changed` payloads.
- `listCopyDestinations(accountId)`: new, keeps only personal and shared drives.
- `listCopyFolders(accountId, driveId, parentId)`, `createCopyFolder(accountId, driveId, parentId, name)`: new, take the destination drive.
- `startCopy(request)`: new, sends a `CopyRequest`; returns no operation when `not_started` is set.
- `listCopies`, `getCopyOperation`, `cancelCopy`, `retryCopy`: new, operation-scoped.

**Pros:**
- Cancel and retry act on one operation instead of every copy.
- Payloads from events and calls share one normalizer.

**Cons / risks:**
- Breaking API change for every caller of the old functions.

### `frontend/src/api/trash.ts` (Modified, +4 -4)

**Reason:** Fix "Trash calls take the channel id".

**Changes:**
- `deleteFromTrashPermanently(channelId, objectId)`: now passes the channel id.
- `emptyTrash(channelId)`: now passes the channel id.

**Pros:**
- Trash actions target the drive shown in the Trash view, not whichever drive is active.

**Cons / risks:**
- Signature change requires every caller to pass a channel id.

### `frontend/src/ui/i18n/catalogs/asia.ts` (Modified, +16 -0)

**Reason:** Cache location and memory guard (Settings > Storage) and Import from links (Settings > Imports). New Settings navigation labels.

**Changes:**
- `asianCatalogs`: adds `storage` and `imports` messages for the 8 locales in this file.

**Pros:**
- Settings navigation is translated.

**Cons / risks:**
- Some values are written as `\u` escapes, which are hard to review.

### `frontend/src/ui/i18n/catalogs/chinese.ts` (Modified, +4 -0)

**Reason:** Cache location and memory guard and Import from links. New Settings navigation labels.

**Changes:**
- `chineseCatalogs`: adds `storage` and `imports` for Simplified and Traditional Chinese.

**Pros:**
- Settings navigation is translated.

**Cons / risks:**
- None notable.

### `frontend/src/ui/i18n/catalogs/desktop/ar.json` (Modified, +91 -2)

**Reason:** Copy to, Failed upload retry, Cache location and memory guard, Encrypt new uploads and imports by default, and Temporary encryption password reset. Every desktop locale must carry the new English source keys ("New strings are machine translated into all 24 desktop languages").

**Changes:**
- 89 new keys, machine translated (the same key set is added to every desktop locale file below):
  - Copy to (36): "A folder cannot be copied into itself.", "Cancel copy", "Canceling", "Copied to {drive}", "Copies are encrypted with your vault password.", "Copy progress", "Copy started, follow it in Activity", "Could not cancel the copy", "Could not retry the copy", "Decrypt", "Decrypting", "Destination", "Destination drive", "Encrypt", "Encrypted files are copied without encryption.", "Encrypting", "Files are copied exactly as they are stored.", "Folders", the Decrypt confirmation "I understand the copies will not be encrypted…", "Keep as is", "Loading drives…", "No drive can receive this copy…", "No folders here. Copy here, or make a new one.", "None of the selected files are encrypted", "Preparing", "Retry copy", "Retrying…", "Set an encryption password in Settings first", "Shared drive encryption is not available yet", "Stage", "Start", "Starting copy…", "The copy could not be read. Try again.", "The copy did not start. Try again.", "This drive changed. Close this dialog and select the items again.", "You cannot post to this drive".
  - Failed upload retry (6): "Open {drive} before retrying these files.", "Retry anyway", "Telegram may already have some of these files. Retrying can create duplicates.", "Telegram may already have these files. Uploading them again can create duplicates in {drive}.", "Upload again anyway ({count})", "Upload unconfirmed files again ({count})".
  - Cache location (15): "Cache folder unavailable", "Choose again", "Restart TDrive to use the selected cache location.", "The default cache location will be used after TDrive restarts.", "Use default location", "The configured cache folder is unavailable.", "The cache folder {folder} is unavailable.", "Dismiss cache location notice", "Details", "Open Settings", "Cache location", "(default)", "Change…", "Use default", "Restart TDrive to use the new location.".
  - Memory guard (18): "Memory limit", "Choose how much memory TDrive can use for managed work.", the WebView/mpv note, "Memory profile", "Auto", "Low", "Balanced", "High", "Custom", "Custom limit (MiB)", "Enter a whole number from {minimum} to {maximum} MiB.", "Effective limit: {effective} MiB", "Maximum: {maximum} MiB", "Physical RAM: {physical} MiB", "Physical memory unavailable; using safe default.", "Save memory limit", "Memory limit saved and applied to this process.", "This setting applies now. The background service uses it after restart.".
  - Encrypt by default (1): "Encrypt new uploads and imports by default".
  - Password reset (12): "Forgot password?", "Reset password", "Temporary recovery method…", the new-vault warning, the Saved Messages explanation, "Resend code in {seconds}s", "Resend code", "Send code to Saved Messages", "6-digit code", "Type RESET to confirm", "Encryption password reset", "Code sent. It expires in 10 minutes.".
  - Other (1): "Resized preview".
- Existing key `"Copy to"`: translation updated for the new dialog title.

**Pros:**
- Arabic users see the new features in their language.

**Cons / risks:**
- Machine translations not reviewed by native speakers.
- Mix of `\u` escapes and raw characters makes diffs harder to read.

### `frontend/src/ui/i18n/catalogs/desktop/bn.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Bengali desktop strings for Copy to, Failed upload retry, Cache location and memory guard, Encrypt by default and password reset.

**Changes:**
- The same 89 new keys as `ar.json` (Copy to 36, Failed upload retry 6, Cache location 15, Memory guard 18, Encrypt by default 1, Password reset 12, "Resized preview" 1).
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/de.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: German desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation changed from "kopieren auf" to "Kopieren nach".

**Pros:**
- New features are translated; the old "Copy to" wording is corrected.

**Cons / risks:**
- Machine translations; formal and informal address are mixed ("du" and "Sie").

### `frontend/src/ui/i18n/catalogs/desktop/error-copy-asia.json` (Modified, +78 -6)

**Reason:** Temporary encryption password reset and Copy to. Backend error titles and messages for the new error codes, for the 6 locales this file covers.

**Changes:**
- 12 new keys per locale: "Shared drive encryption is not available yet", "Wait before requesting another code", "A code was sent recently. Wait a minute before requesting another one.", "That reset code is incorrect. Check Saved Messages and try again.", "Reset code expired", "This reset code expired or was replaced. Request a new code.", "Too many attempts", "Too many incorrect codes. Request a new code.", "Confirmation required", "Type RESET to confirm that a new vault will be created.", "Code could not be sent", "The reset code could not be sent to Saved Messages. Try again later.".
- The previous last entry of each locale block only gains a trailing comma.

**Pros:**
- Reset and shared drive encryption errors appear in the user's language.

**Cons / risks:**
- Machine translated.

### `frontend/src/ui/i18n/catalogs/desktop/error-copy-east-asia.json` (Modified, +52 -4)

**Reason:** Same as `error-copy-asia.json`, for Japanese, Korean, Simplified and Traditional Chinese.

**Changes:**
- The same 12 new error keys per locale (4 locales); trailing comma added to each block's previous last entry.

**Pros:**
- Errors are translated.

**Cons / risks:**
- Machine translated.

### `frontend/src/ui/i18n/catalogs/desktop/error-copy-europe-mena.json` (Modified, +91 -7)

**Reason:** Same as `error-copy-asia.json`, for the 7 locales of this file.

**Changes:**
- The same 12 new error keys per locale; trailing comma added to each block's previous last entry.

**Pros:**
- Errors are translated.

**Cons / risks:**
- Machine translated.

### `frontend/src/ui/i18n/catalogs/desktop/error-copy-west.json` (Modified, +91 -7)

**Reason:** Same as `error-copy-asia.json`, for the 7 locales of this file.

**Changes:**
- The same 12 new error keys per locale; trailing comma added to each block's previous last entry.

**Pros:**
- Errors are translated.

**Cons / risks:**
- Machine translated.

### `frontend/src/ui/i18n/catalogs/desktop/error-copy.ts` (Modified, +12 -0)

**Reason:** Temporary encryption password reset and Copy to. The list of translatable error sources must include the new error strings.

**Changes:**
- `errorSources`: adds the 12 new error sources listed under `error-copy-asia.json`, kept in alphabetical order.

**Pros:**
- Catalog parity checks cover the new errors.

**Cons / risks:**
- None notable.

### `frontend/src/ui/i18n/catalogs/desktop/es.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Spanish desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/fa.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Persian desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/fr.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: French desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/he.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Hebrew desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/hi.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Hindi desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/id.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Indonesian desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/it.json` (Modified, +90 -1)

**Reason:** Same features as `ar.json`: Italian desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`; the existing last entry only gains a trailing comma.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/ja.json` (Modified, +93 -4)

**Reason:** Same features as `ar.json`: Japanese desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.
- Existing keys `"Playlist ({position} of {count})"` and `"This deletes {summary} from Telegram right away. It can't be undone."` now hold the English source text; the base had Japanese text (the playlist one with an unbalanced parenthesis).

**Pros:**
- New features are translated.

**Cons / risks:**
- Two existing strings now show English in Japanese, which looks unintended and should be checked.
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/ko.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Korean desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/nl.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Dutch desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/pl.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Polish desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/pt-BR.json` (Modified, +90 -1)

**Reason:** Same features as `ar.json`: Brazilian Portuguese desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`; the existing last entry only gains a trailing comma.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/pt-PT.json` (Modified, +90 -1)

**Reason:** Same features as `ar.json`: European Portuguese desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`; the existing last entry only gains a trailing comma.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/ru.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Russian desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/surface-copy.ts` (Modified, +25 -25)

**Reason:** Copy to (replaces Copy to My Drive). The multi-select menu item no longer names My Drive.

**Changes:**
- `menuCopy`: the third entry of every locale changes from "Copy {count} files to My Drive" to "Copy {count} files to" (and the matching translation) for English and all 24 locales.

**Pros:**
- Menu text matches the new destination choice.

**Cons / risks:**
- Positional arrays: a wrong index would show the wrong label without a type error.

### `frontend/src/ui/i18n/catalogs/desktop/th.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Thai desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/tr.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Turkish desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/uk.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Ukrainian desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/ur.json` (Modified, +91 -2)

**Reason:** Same features as `ar.json`: Urdu desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`.
- Existing key `"Copy to"`: translation updated.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/vi.json` (Modified, +90 -1)

**Reason:** Same features as `ar.json`: Vietnamese desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`; the existing last entry only gains a trailing comma.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/zh-CN.json` (Modified, +90 -1)

**Reason:** Same features as `ar.json`: Simplified Chinese desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`; the existing last entry only gains a trailing comma.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/desktop/zh-TW.json` (Modified, +90 -1)

**Reason:** Same features as `ar.json`: Traditional Chinese desktop strings.

**Changes:**
- The same 89 new keys as `ar.json`; the existing last entry only gains a trailing comma.

**Pros:**
- New features are translated.

**Cons / risks:**
- Machine translations not reviewed by native speakers.

### `frontend/src/ui/i18n/catalogs/en.ts` (Modified, +2 -0)

**Reason:** Cache location and memory guard and Import from links. English source for the new Settings sections.

**Changes:**
- `englishMessages`: adds `storage: 'Storage'` and `imports: 'Imports'`.

**Pros:**
- Defines the keys the other catalogs translate.

**Cons / risks:**
- None notable.

### `frontend/src/ui/i18n/catalogs/europe-mena.ts` (Modified, +14 -0)

**Reason:** Cache location and memory guard and Import from links. New Settings navigation labels.

**Changes:**
- Adds `storage` and `imports` messages for the 7 locales in this file.

**Pros:**
- Settings navigation is translated.

**Cons / risks:**
- None notable.

### `frontend/src/ui/i18n/catalogs/western-europe.ts` (Modified, +14 -0)

**Reason:** Cache location and memory guard and Import from links. New Settings navigation labels.

**Changes:**
- Adds `storage` and `imports` messages for the 7 locales in this file.

**Pros:**
- Settings navigation is translated.

**Cons / risks:**
- None notable.

### `frontend/src/ui/i18n/catalogs/workspace/east-asia.ts` (Modified, +4 -0)

**Reason:** Cache location and memory guard. The workspace catalog needs a label for the cache location.

**Changes:**
- `eastAsianWorkspace`: adds a translated `cacheLocation` label for Simplified Chinese, Traditional Chinese, Japanese and Korean.

**Pros:**
- Cache location text follows the workspace language.

**Cons / risks:**
- None notable.

### `frontend/src/ui/i18n/catalogs/workspace/en.ts` (Modified, +1 -0)

**Reason:** Cache location and memory guard. English source for the workspace cache location label.

**Changes:**
- `workspaceEnglish`: adds `cacheLocation: 'Cache location'`.

**Pros:**
- Defines the key the other workspace catalogs translate.

**Cons / risks:**
- None notable.

### `frontend/src/ui/i18n/catalogs/workspace/europe-mena.ts` (Modified, +7 -0)

**Reason:** Cache location and memory guard. Workspace cache location label.

**Changes:**
- Adds a translated `cacheLocation` label for the 7 locales in this file.

**Pros:**
- Cache location text follows the workspace language.

**Cons / risks:**
- None notable.

### `frontend/src/ui/i18n/catalogs/workspace/south-southeast.ts` (Modified, +6 -0)

**Reason:** Cache location and memory guard. Workspace cache location label.

**Changes:**
- Adds a translated `cacheLocation` label for the 6 locales in this file.

**Pros:**
- Cache location text follows the workspace language.

**Cons / risks:**
- None notable.

### `frontend/src/ui/i18n/catalogs/workspace/west.ts` (Modified, +7 -0)

**Reason:** Cache location and memory guard. Workspace cache location label.

**Changes:**
- `westernWorkspace`: adds a translated `cacheLocation` label for German, Spanish, French, Italian, Dutch, Brazilian Portuguese and European Portuguese.

**Pros:**
- Cache location text follows the workspace language.

**Cons / risks:**
- None notable.

### `frontend/src/ui/i18n/desktop-copy.test.ts` (Modified, +51 -1)

**Reason:** Cache location and memory guard. Guards the new translations against missing keys and broken placeholders.

**Changes:**
- Imports `translate` from `./messages`.
- New `localizes the unavailable cache-folder message and preserves its folder placeholder in every locale`: every non-English locale has "The cache folder {folder} is unavailable.", and the rendered text contains a long Unicode folder path with no leftover `{folder}`.
- New `localizes memory-limit settings across every desktop locale and preserves their placeholders`: each of the 18 memory guard strings exists in every locale, differs from the English text and keeps the same placeholders; the `storage` navigation label is not English.

**Pros:**
- Catches untranslated or placeholder-broken strings in CI.

**Cons / risks:**
- Only covers the cache folder and memory strings; Copy to and password reset strings are not checked the same way.


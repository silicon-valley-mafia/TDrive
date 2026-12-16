# Frontend modules (frontend/src/modules)

This area holds the non-visual TypeScript logic of the desktop and phone frontend: transfer orchestration, drag and drop, context menus, modal controllers and the stores behind them. On this branch it gains the client side of Import from links (models, review tools, destination and preference stores), the generalised Copy to flow with per-copy encryption, failed upload retry for picked, dropped and Android files, the temporary encryption password reset, and a handful of upstream fixes (2FA password spaces, search wildcards, move retry, video prefetch). Most new files are small single-purpose modules with a sibling unit or DOM test.

### `frontend/src/main.dom.test.ts` (Modified, +10 -1)

**Reason:** Import from links and Failed upload retry. The app bindings mock must expose the new browser file import and URL import bindings because modules loaded at start-up now import them.

**Changes:**
- `vi.mock('../bindings/TDrive/internal/app/app')`: changed - adds `ImportURLToDriveFS`, `AbortBrowserFileImport`, `BeginBrowserFileImport`, `ImportBrowserFileToDriveFS`, `WriteBrowserFileImportChunk`, `BeginURLImportBatch`, `EndURLImportBatch` stubs beside `CheckSystemStatus`.

**Pros:**
- Keeps the boot test isolated from the real Wails bindings.

**Cons / risks:**
- The same stub list is repeated in several test files and must be kept in sync when bindings change.

### `frontend/src/modules/archive-import-model.test.ts` (Added, +150 -0)

**Reason:** Import from links (Internet Archive items and collections). Unit tests for the pure selection model behind `ArchiveImportPicker.svelte`.

**Changes:**
- `selects originals and unclassified files by default and hides auxiliary files`: default keys skip derivatives and metadata.
- `reports unknown sizes instead of a false exact total`: stats count files without a listed size separately.
- `selects a nested folder recursively and deselects one file inside it`: folder checkbox and partial state.
- `can select a folder's own files without its subfolders`: `selectFolderFilesOnly`.
- `never selects empty files`: zero-byte entries are not selectable.
- `preselects the linked folder and reveals a linked auxiliary file`: preselect path handling.
- `preserves the hierarchy under one import folder by default`: destination folders keep structure under the root folder.
- `flattens only when asked and renames collisions deterministically`: flatten mode with "name (2)" suffixes.
- `groups collection members under one folder per item`: collection grouping folder names.
- `sanitizes folder names for every platform`: `safeArchiveFolderName` strips reserved characters.

**Pros:**
- Covers the selection math without a DOM, so it runs fast and is deterministic.

**Cons / risks:**
- Tests are tied to the exact naming rules; any change to collision naming needs test updates.

### `frontend/src/modules/archive-import-model.ts` (Added, +483 -0)

**Reason:** Import from links (Internet Archive). Holds the state and tree logic for picking files inside an Internet Archive item or collection before they are queued.

**Changes:**
- `MAX_ARCHIVE_IMPORT_FILES` (1000) and `MAX_ARCHIVE_COLLECTION_ITEMS` (25): new limits for one review.
- `ArchiveSource`, `ArchiveSelection`, `ArchiveTreeNode`, `ArchiveSelectionStats`, `ArchiveCheckState`: new types for listed items, the user's selection and the virtual folder tree.
- `entryKey(identifier, path)`: new - unique key per entry.
- `isAuxiliaryEntry(entry)` / `isImportableEntry(entry)`: new - derivative/metadata detection; empty files are not importable.
- `safeArchiveFolderName(raw)` / `archiveGroupFolderName(source)`: new - cross-platform safe names (control and reserved characters removed, 120 characters max).
- `archiveSourceFromListing`, `defaultArchiveKeys`, `initialArchiveSelection`: new - build the initial selection, honouring a preselected path and revealing auxiliary files when the link points at one.
- `addArchiveSource`, `toggleArchiveMember`, `removeArchiveSource`: new - add or drop collection members.
- `buildArchiveTree(selection)`: new - sorted folder tree, one top folder per collection member, single items lifted to their own top level.
- `archiveCheckState`, `setArchiveKeys`, `selectFolderFilesOnly`, `visibleArchiveKeys`: new - checkbox state and bulk selection helpers.
- `archiveSelectionStats(selection)`: new - file count, known bytes, unknown-size count and folders to create.
- `expandArchiveSelection(item, selection)`: new - turns one reviewed URL into one `URLImportItem` per selected file with destination folder and a case-insensitive unique name.
- `archiveFilterMatcher(query)` / `filterArchiveTree(nodes, query)`: new - comma or space separated globs and substrings (max 20 terms), tree pruned to matches.
- `oneCopyPerFileKeys(sources)` / `keysIncludeDerivative`: new - keeps originals, or the largest derivative when no original exists.
- `archiveFolderPlan(folders)`: new - parents-first folder creation order.

**Pros:**
- Pure functions, easy to unit test and reuse from the picker component.
- Deterministic collision renaming and platform-safe names avoid failed folder creation.

**Cons / risks:**
- Large file (480 lines) with heuristics such as the derivative suffix list that depend on Internet Archive naming habits.
- Rebuilding the tree for a 1000-file item on each change can cost some renderer time.

### `frontend/src/modules/auth-submission.dom.test.ts` (Modified, +21 -0)

**Reason:** Fix "The 2FA password is sent as typed, so leading or trailing spaces work" (upstream code).

**Changes:**
- `sends the Telegram password exactly as typed, including surrounding spaces`: new test - `submitPassword` receives the untrimmed value.
- `rejects a whitespace-only password inline without calling the backend`: new test - shows "Enter your Telegram password." without a backend call.

**Pros:**
- Locks in the exact-password behaviour and the empty-input guard.

**Cons / risks:**
- None notable.

### `frontend/src/modules/auth.ts` (Modified, +6 -3)

**Reason:** Fix for the 2FA password spaces (upstream code), plus Import from links: links left queued at the last close are offered again after sign-in.

**Changes:**
- `submitPassword(password)`: changed - no longer trims the password; trimming is only used to detect an empty entry.
- `showDashboardForFlow(flowVersion)`: changed - lazily imports `./transfers` and calls `offerPendingImports()` after the place is restored, ignoring errors.

**Pros:**
- Users whose Telegram password has leading or trailing spaces can sign in.
- Dynamic import keeps the transfers module off the auth critical path.

**Cons / risks:**
- Behaviour change: a password typed with accidental surrounding spaces is now rejected by Telegram instead of being silently trimmed.
- The pending-import offer swallows errors, so a failure there is invisible.

### `frontend/src/modules/browser-file-import.test.ts` (Added, +134 -0)

**Reason:** Failed upload retry and Import from links. Tests the bridge that streams browser-dropped files and data URLs to the backend staging API.

**Changes:**
- `retains a File by reference for review and releases it exactly once on confirmation`: review stage holds a reference and `takeBrowserFileReviewStage` empties it.
- `discards a data-URI review source without staging or decoding its bytes`: discard does not touch the backend.
- `bounds retained browser review sources and releases capacity after discard`: 20-item cap.
- `streams a File in bounded chunks and preserves byte offsets`: 128 KiB chunks with offset checks.
- `streams base64 data URLs without decoding the full body into memory`: encoded-chunk streaming.
- `percent-decodes data URLs through bounded byte chunks`: non-base64 data URLs.
- `rejects unsupported, malformed and oversized data URLs before opening staging`: validation before `beginBrowserFileImport`.
- `aborts incomplete staging when a chunk write fails`: `abortBrowserFileImport` is always called.

**Pros:**
- Exercises memory bounds and cleanup paths that are hard to test manually.

**Cons / risks:**
- Depends on mocked API functions; real bridge limits are only checked on the backend side.

### `frontend/src/modules/browser-file-import.ts` (Added, +287 -0)

**Reason:** Failed upload retry and Import from links. Files and image/video data dropped or pasted from a browser have no local path, so their bytes are streamed to backend staging (`internal/app/browser_file_import.go`), which keeps them so a failed drop can be retried.

**Changes:**
- `BROWSER_FILE_CHUNK_BYTES` (128 KiB), `BROWSER_DATA_URI_MAX_BYTES` (32 MiB): new constants.
- `BrowserImportProgress` type and `BrowserFileImportError` class (with `phase: 'staging' | 'upload'`): new.
- `importBrowserFile(file, parentId, encrypt, expectedChannelId, batchID, onProgress)`: new - streams a `File` in base64 chunks, verifies each returned offset, then calls `importBrowserFileToDriveFs`; always aborts the staging token in `finally`.
- `inspectBrowserDataURI(raw)` / `importBrowserDataURI(...)`: new - validates image/video data URLs (header length, base64 shape, percent escapes, size) and streams them without decoding the full body.
- `BrowserFileReviewSource` type and `stageBrowserFileForReview`, `stageBrowserDataURIForReview`, `takeBrowserFileReviewStage`, `discardBrowserFileReviewStage`: new - keep sources by reference for the import review, capped at 20 items and 40 GiB per file.

**Pros:**
- Bounded memory: chunks are encoded one at a time and the review keeps references, not copies.
- Strict data URL validation rejects non-media and malformed payloads before any staging.

**Cons / risks:**
- Base64 over the Wails bridge adds about one third overhead and is slower than a native path upload.
- Review sources live only in renderer memory; closing the window loses them.

### `frontend/src/modules/context-menu.dom.test.ts` (Modified, +15 -13)

**Reason:** Copy to (replaces Copy to My Drive). Tests follow the renamed action and new call shape.

**Changes:**
- Mock: `openSharedDriveCopy` replaced by `openDriveCopy`.
- Label expectations: "Copy to My Drive…" becomes "Copy to…" and "Copy 2 files to…"; the Hindi and Traditional Chinese strings change accordingly.
- `openDriveCopy` expectations: source drive now includes `kind: 'shared'`, files are passed as `{ files: [...] }` with an `encrypted` flag.

**Pros:**
- Keeps coverage of the multi-select and localized labels for the new action.

**Cons / risks:**
- None notable.

### `frontend/src/modules/context-menu.ts` (Modified, +59 -17)

**Reason:** Copy to (files and folders, from My Drive or shared drives) and Import from links (Copy source link for imported files).

**Changes:**
- `copySourceDrive(channelId)`: new - returns the source drive when it is My Drive or a shared drive and the user is known.
- `copyToAction(rows, primary)`: new, replaces `sharedDriveCopyAction` - works from My Drive too; encrypted files are allowed only from My Drive; raw Telegram rows are excluded in My Drive; passes `encrypted` per file and calls `openDriveCopy`.
- `copyFolderAction(folderID, folderName, channelId, primary)`: new - "Copy to…" for a single folder.
- `selectedCopyToAction()`: renamed from `selectedSharedDriveCopyAction`; a single selected folder yields the folder action, a folder in a mixed selection yields none.
- `buildFolderContextMenuItems`: changed - adds the folder copy item before the divider.
- `buildFileContextMenuItems`: changed - uses `copyToAction` and adds "Copy source link" when `importSourceFor` knows the file's link.
- `copySourceLink(url)`: new - writes to the clipboard and notifies success, or shows the link in a warning.

**Pros:**
- One copy entry point for every drive and for folders.
- Source link copy gives provenance for imported files.

**Cons / risks:**
- More conditions in the eligibility check; a mistake there hides the action silently.
- Renamed exports conflict with any upstream change to the old shared drive copy helpers.

### `frontend/src/modules/copy-encryption.test.ts` (Added, +78 -0)

**Reason:** Copy to (Keep, Encrypt or Decrypt per copy). Tests the encryption choice rules.

**Changes:**
- `disables Encrypt for a shared drive destination and says why`: reason text for shared drives.
- `disables Encrypt until the My Drive vault is set up`: vault check.
- `offers Decrypt only when something may be encrypted`: needs encrypted files or a folder.
- `requires confirmation before a Decrypt copy can start`: `copyEncryptionReady`.
- `always allows Keep as is`: keep is never disabled when a destination exists.
- `marks only encrypted files for decryption and carries consent`: request mapping.

**Pros:**
- Documents the rule set in executable form.

**Cons / risks:**
- None notable.

### `frontend/src/modules/copy-encryption.ts` (Added, +66 -0)

**Reason:** Copy to. Decides which encryption choices the copy dialog offers and builds the request fields.

**Changes:**
- `CopyEncryptionChoice` type and `COPY_ENCRYPTION_CHOICES`: new - keep, encrypt, decrypt.
- `CopySelectionTraits`, `CopyEncryptionOption`: new types.
- `SHARED_DRIVE_ENCRYPTION_UNAVAILABLE`, `VAULT_NOT_SET_UP`, `NOTHING_TO_DECRYPT`: new reason strings.
- `copyEncryptionOptions(destination, traits)`: new - disables Encrypt for shared drives or without a vault, Decrypt when nothing can be encrypted.
- `allowedCopyEncryption(...)`: new - falls back to keep when the choice is no longer allowed.
- `copyEncryptionReady(choice, decryptConfirmed)`: new - Decrypt needs confirmation.
- `copyEncryptionRequest(choice, items, decryptConfirmed)`: new - maps to `encryption: 'plain' | 'vault'`, `allowDecrypt` and per-item `encryption: 'decrypt'`.

**Pros:**
- Explicit consent before producing plaintext copies of encrypted files.
- Small pure module, shared by desktop and phone UI.

**Cons / risks:**
- The shared drive reason string is duplicated in `encryption-capabilities.ts`.

### `frontend/src/modules/copy-operation-store.ts` (Added, +9 -0)

**Reason:** Copy to (Activity progress and phone Transfers tab badge).

**Changes:**
- `copyOperations`: new writable store of `CopyOperation[]`, separate from `source-copies.ts` so the mobile shell can read it without loading the copy flow.

**Pros:**
- Avoids a heavy import chain in the mobile shell.

**Cons / risks:**
- None notable.

### `frontend/src/modules/drop-import-preferences.ts` (Added, +43 -0)

**Reason:** Import from links and Encrypt new uploads and imports by default (drag and drop behaviour). Remembers whether dropped or pasted links and files go straight to the queue or into the review first.

**Changes:**
- `DroppedPasteMode` type (`'review' | 'immediate'`): new.
- `droppedPasteMode` store: new - initialised from `localStorage` key `tdrive.dropped-paste-mode.v1`, default immediate.
- `setDroppedPasteMode(mode)`: new - updates store and storage, tolerating storage failures.
- `getDroppedPasteMode()`: new - reads storage at intake time so another window's change is seen, else the in-memory value.

**Pros:**
- Choice survives restarts and is consistent across windows.

**Cons / risks:**
- Default immediate mode queues drops without a review unless the user changes it.

### `frontend/src/modules/drop-overlay.dom.test.ts` (Modified, +1092 -6)

**Reason:** Import from links and Failed upload retry. The drop overlay now imports browser files, links, HTML media and data URLs, so it needs broad DOM coverage of what is accepted, refused or left to native handlers.

**Changes:**
- New tests for routing: `routes clipboard File bytes and item-only File pastes through the shared importer`, `routes real browser File bytes through the chunked importer only on the file list`, `routes bounded image and video data URLs from drops and paste into the data importer`, `routes a large image data URI from an HTML drag to the chunked data importer`, `imports image and video sources carried in HTML paste only on the file list`, `imports links pasted with nothing focused, but not while a dialog is open`.
- URL list tests: `imports URL-list drops only when dropped over the file list`, `does not import URI-list drops without an active drive or from a virtual view`, `does not import a URI-list dropped onto an editable control in the file list`, `shows the URL-import overlay for URI-list drags`, `imports valid URI-list entries and warns when an overlong line is skipped`, `warns when a plain-text direct URL exceeds the per-URL limit`, `warns about skipped URL text when a data URL from HTML is still imported`, `reports oversized URI-list drops without attempting URL import`.
- Native drop correlation: `suppresses the delayed browser-byte fallback when the matching native path event arrives`, `keeps separate delayed fallbacks for two browser File drops close together`, `bounds pending browser-byte fallback timers and reports overflow`, `accepts a browser File drag over the file list so the DOM drop event can arrive`.
- Unsupported payload feedback: `shows unsupported feedback for a blob-only plain-text browser drag`, `shows unsupported feedback for ordinary plain-text drops on the import surface`, `blocks unsupported URI-list drops and explains the accepted payloads`, `shows an actionable message for blob-only browser drops`, `shows the overlay for actionable plain-text data URIs over the file list`.
- Internal row move isolation: `does not show the browser overlay for internal row drags after dragState clears`, `keeps Files payloads with the private row marker out of the browser overlay`, `does not import Files drops carrying the private marker without text/plain`, `does not consume internal row-move drops as browser payloads`, `keeps the internal row-move sentinel authoritative when Files is also offered`.
- Stale drag state (about 15 tests, e.g. `still imports browser URL drops when an internal drag state is stale`, `imports Mozilla URL drops while an internal drag state is stale`, `keeps stale browser File drops bounded to the active real file list`): external drops still work after a stale internal drag.
- Editable surfaces (about 8 tests, e.g. `does not intercept ordinary text paste inside an editable control`, `inherits the nearest valid contenteditable state through invalid values`, `treats valid contenteditable keywords case-insensitively`, `allows File drops on a non-editable region inside an editable surface`): drops and pastes into inputs and contenteditable stay untouched.

**Pros:**
- Very thorough coverage of a browser API with many edge cases.

**Cons / risks:**
- Over a thousand lines of DOM tests are slow to maintain and closely mirror implementation details such as the private MIME marker.

### `frontend/src/modules/drop-overlay.ts` (Modified, +164 -4)

**Reason:** Import from links and Failed upload retry. Drops and pastes of links, browser files, HTML media and data URLs onto the file list now start an import, while internal row moves and OS file drops keep their own paths.

**Changes:**
- `INTERNAL_ROW_DRAG_TYPE` (`application/x-tdrive-row-move`), `EXTERNAL_DROP_TYPES`, `MAX_PENDING_BROWSER_FILE_DROP_TIMERS` (10): new constants.
- `isFileDrag` removed; replaced by `hasInternalRowDragMarker`, `hasExternalDropPayload` and `isSupportedDrag` (accepts files, URI lists, Mozilla URLs, HTML, and plain text over the file list).
- `isEditableSurface(target)` / `isFileListTarget(target)`: new - skip inputs, selects, textareas and contenteditable hosts, following contenteditable inheritance rules.
- `isUnfocusedPasteTarget(event)`: new - a paste on the document body counts as a file list paste unless a modal is open.
- `handleDropPayload(event, transfer)`: new - classifies the payload with `readDropPayload` and routes files to `captureBrowserFileImport` (delayed 250 ms so a matching native Wails path drop wins), URLs to `importURLsForCurrentFolder`, data URLs to `importDataURLForCurrentFolder`, and unsupported payloads to a warning notice.
- `activateDropOverlay()`: changed - `dragover` accepts supported drags over the file list even with stale drag state; `drop` ignores internal row moves and calls `handleDropPayload`; a new `paste` listener; teardown clears pending browser-drop timers.

**Pros:**
- Users can drag links or images straight from a browser into TDrive.
- The private row-move marker prevents internal moves from being mistaken for imports.

**Cons / risks:**
- The 250 ms fallback timer is a heuristic; slow native drop events could lead to a browser-byte import of an OS file.
- Global paste handling on the document body may surprise users who paste with nothing focused.

### `frontend/src/modules/drop-payload.test.ts` (Added, +244 -0)

**Reason:** Import from links. Tests the classifier that turns a `DataTransfer` into files, URLs, a data URL or an unsupported result.

**Changes:**
- `prefers actual file bytes when DataTransfer.files is populated` / `recovers actual File bytes from file-kind DataTransfer.items when files is empty` / `ignores unavailable or throwing file items and continues with URL formats`: file extraction.
- `reads multiple HTTP(S) entries from URI lists and ignores comments`, `reads Firefox URL drags from the first text/x-moz-url line`, `accepts a plain-text HTTP(S) URL when richer URL formats are absent`: URL formats.
- `retains only one overflow sentinel when a URI list contains too many unique URLs`, `normalizes URL fragments before applying the 21-item overflow sentinel`, `bounds both FileList and DataTransfer.items to 21 entries`, `does not scan beyond the bounded prefix of string-only DataTransfer items`: item caps.
- `rejects an oversized URI list before splitting or retaining its entries`, `rejects an overlong plain-text URL before constructing URL candidates`, `skips an overlong URI-list line while retaining later valid links`: size limits.
- `extracts image and video src values from HTML drags`, `extracts bounded quoted and unquoted media src attributes without DOMParser`, `extracts media sources from HTML above the DOM parser size threshold`, `extracts a large image data URI from HTML without parsing a second DOM`, `retains one HTML media-source overflow sentinel`: HTML parsing.
- `accepts image and video data URLs but rejects other data media types`, `rejects credentials, non-HTTP schemes and relative HTML sources`, `reports blob-only drops explicitly`, `reports empty or unusable payloads explicitly`: rejection paths.

**Pros:**
- Pins down every size and count bound, which protects renderer memory.

**Cons / risks:**
- None notable.

### `frontend/src/modules/drop-payload.ts` (Added, +275 -0)

**Reason:** Import from links. One bounded parser for everything a browser drag or paste can carry.

**Changes:**
- `DropURLSource` and `DropPayload` types: new - `files`, `urls` (with `oversizedURLs`), `data-uri` and `unsupported` (with a reason such as `blob`, `too-large`, `url-too-large`).
- `MAX_BROWSER_DROP_FILES` (21), `MAX_BROWSER_DROP_URLS` (20 + 1 sentinel), `MAX_HTML_DROP_BYTES`, `MAX_HTML_DOM_PARSE_BYTES` (64 KiB), `MAX_HTML_MEDIA_SOURCES`, `MAX_HTML_MEDIA_TAGS_SCANNED` (1024): new bounds.
- Helpers `filesFromList`, `filesFromItems`, `candidate`, `safeGetData`, `exceedsUTF8ByteLimit`, `fromCandidates`, `htmlMediaSources`: new - small HTML is parsed with `DOMParser`, large HTML is scanned for `img`/`video`/`source` `src` attributes without building a DOM.
- `readDropPayload(transfer)`: new exported entry point.

**Pros:**
- Explicit caps keep huge drops from exhausting memory.
- Credentials and non-HTTP schemes are rejected early; the backend still enforces network rules.

**Cons / risks:**
- The non-DOM HTML scanner is a hand-written parser and may miss unusual markup.

### `frontend/src/modules/encryption-capabilities.test.ts` (Added, +38 -0)

**Reason:** Encrypt new uploads and imports by default, and the Shared drive encryption hook.

**Changes:**
- `allows encryption in My Drive and keeps shared drives off until the hook ships`: `canEncryptUploadsTo`.
- `defaults to the Settings value only where encryption is possible`: `defaultUploadEncrypt`.
- `lets the pop-up choice override the default, except for shared drives`: `uploadEncryptFor`.

**Pros:**
- Guards against an accidental encrypted upload into a shared drive.

**Cons / risks:**
- None notable.

### `frontend/src/modules/encryption-capabilities.ts` (Added, +40 -0)

**Reason:** Encrypt new uploads and imports by default, and the Shared drive encryption hook. One place decides whether a target drive can encrypt new uploads.

**Changes:**
- `sharedDriveEncryptionAvailable` (false) and `SHARED_DRIVE_ENCRYPTION_UNAVAILABLE`: new constants.
- `EncryptionTarget` interface: new.
- `sharedDriveEncryptionAvailableFor(driveId)`: new - placeholder for the shared drive hook.
- `canEncryptUploadsTo(target)`: new - My Drive always, shared drives only when the hook says so.
- `defaultUploadEncrypt(target)`: new - Settings value from `encryptUploads` where allowed.
- `uploadEncryptFor(target, choice)`: new - pop-up choice wins, never encrypts into shared drives.

**Pros:**
- Single switch point for enabling shared drive encryption later.

**Cons / risks:**
- Hard-coded flag means shared drive encryption stays off until code changes.

### `frontend/src/modules/errors.ts` (Modified, +38 -0)

**Reason:** Temporary encryption password reset and the Shared drive encryption hook. New backend error codes need user-facing titles and messages.

**Changes:**
- `OPERATION_PRESENTATIONS`: adds `shared_drive_encryption_unavailable`, `password_reset_rate_limited`, `password_reset_code_invalid`, `password_reset_code_expired`, `password_reset_attempts_exceeded`, `password_reset_needs_confirm`, `password_reset_unavailable`, with a comment marking the reset as temporary and not cryptographic.

**Pros:**
- Clear, specific messages for each reset failure.

**Cons / risks:**
- Strings must be kept in sync with the backend codes and `types.ts`.

### `frontend/src/modules/file-list.desktop.dom.test.ts` (Modified, +118 -9)

**Reason:** Import from links. Folder rows must not swallow external drops when an internal drag state is stale.

**Changes:**
- `does not highlight folder rows for external dragovers when internal drag state is stale`: new.
- `does not consume external File drops on folder rows when internal drag state is stale`: new.
- `lets URI-list and plain-URL folder drops bubble to the browser importer`: new.
- `does not consume folder drops without the complete private row marker`: new.
- Existing row-move tests updated to set the private row-move MIME type.

**Pros:**
- Protects the boundary between row moves and browser imports.

**Cons / risks:**
- None notable.

### `frontend/src/modules/file-list.ts` (Modified, +25 -4)

**Reason:** Import from links (internal row moves get a private marker so browser drops are never taken as moves) and the fix "Phone tap in selection mode".

**Changes:**
- `INTERNAL_ROW_DRAG_TYPE`, `INTERNAL_ROW_DRAG_VALUE`, `INTERNAL_ROW_DRAG_TEXT`: new constants.
- `hasInternalRowDragMarker(event)` / `isInternalRowDrop(event)`: new - a drop counts as a row move only with the private MIME type and the `tdrive-move` text.
- `handleListDragStart`: changed - also sets the private MIME type.
- `handleListDragOver` / `handleListDrop`: changed - ignore events without the marker even when `state.dragState` is set.
- `handleMobileTap`: changed - toggles selection when the selection bar is active, even before anything is selected.

**Pros:**
- A stale drag state can no longer turn an external drop into a move.
- Phone "Select" mode behaves as users expect.

**Cons / risks:**
- Hosts that strip custom MIME types would break row moves; the tests assume Chromium/WebKit behaviour.

### `frontend/src/modules/import-clipboard.ts` (Added, +24 -0)

**Reason:** Import from links (clipboard paste in the review).

**Changes:**
- `MAX_CLIPBOARD_SCAN_CHARS` (64 KiB): new.
- `readClipboardImportLinks()`: new - reads the Wails desktop clipboard only and extracts links; nothing is fetched.

**Pros:**
- No browser permission prompt; large clipboards are skipped.

**Cons / risks:**
- Desktop only; phones rely on the keyboard paste.

### `frontend/src/modules/import-destination-preferences.ts` (Added, +72 -0)

**Reason:** Import from links (destination picker, remembered choice).

**Changes:**
- `chooseImportDestination` store and `setChooseImportDestination` / `getChooseImportDestination`: new - "Save to" picker on or off (`tdrive.import-choose-destination.v1`, default off).
- `startImportAtLastDestination` store and `setStartImportAtLastDestination` / `getStartImportAtLastDestination`: new - start the picker at the last folder used in that drive (`tdrive.import-start-at-last.v1`).

**Pros:**
- Storage-first getters honour changes made in another window.

**Cons / risks:**
- Two more localStorage keys to migrate if the preference model changes.

### `frontend/src/modules/import-destination.dom.test.ts` (Added, +209 -0)

**Reason:** Import from links (destination picker and duplicate check).

**Changes:**
- `defaults to the open folder and persists the choice`, `reads a change made by another window at intake time`, `re-hydrates after a fresh module load`: preference behaviour.
- `lists sub-folders by natural name order`, `starts from the open breadcrumb, or the bare folder when the view moved on`, `labels a destination from the drive and folder names`: browsing.
- `settles with the destination chosen in the review`, `ignores a destination change when the review does not offer one`: review result.
- `keeps the newest five folders per drive without repeats`, `remembers the drive root and forgets a folder on request`, `ignores malformed or inconsistent stored history`, `starts at the remembered folder when asked to`: recent destinations.
- `trims the name and creates it in the open drive`, `rejects names the drive cannot hold before calling the backend`: folder creation.
- `lists rows whose name and size are known and land in the destination itself`, `matches files already in the folder by name (any case) and size`, `does not list the folder when nothing can collide`: duplicate check.

**Pros:**
- Covers storage corruption and cross-window cases.

**Cons / risks:**
- None notable.

### `frontend/src/modules/import-destination.ts` (Added, +181 -0)

**Reason:** Import from links (destination picker, remembered folders, duplicate check before Queue).

**Changes:**
- `ImportDestinationDrive`, `RememberedDestination`, `ImportDuplicateCandidate`: new types.
- `recentImportDestinations(driveId)` / `rememberImportDestination` / `forgetImportDestination`: new - up to five recent folders per drive, 50 drives, bounded depth and text, in `tdrive.import-destination-history.v1`.
- `createImportDestinationFolder(name, parentID, expectedChannelID)`: new - validates and creates a folder for the picker.
- `importDuplicateCandidates(...)`: new - rows with known name and size that land directly in the destination.
- `findImportDuplicates(parentID, candidates)`: new - case-insensitive name plus size match against existing files.
- `listImportDestinationFolders(parentID)`: new - sub-folders sorted by name.
- `initialImportDestination(...)`: new - picker start point from the open breadcrumb or the bare folder.

**Pros:**
- Duplicate check prevents accidental re-imports.
- Stored history is validated on read, so corrupt data is ignored.

**Cons / risks:**
- The duplicate check is a heuristic (name and size), not a content hash.

### `frontend/src/modules/import-download-preferences.ts` (Added, +81 -0)

**Reason:** Import from links (download speed limit and parallel downloads in Settings).

**Changes:**
- `IMPORT_SPEED_LIMITS` (no limit to 50 MB/s) and `MAX_IMPORT_DOWNLOADS_AT_ONCE` (3): new.
- `importSpeedLimit` and `importDownloadsAtOnce` stores: new, clamped values from localStorage.
- `importSpeedLabel`, `getImportSpeedLimit`, `getImportDownloadsAtOnce`, `setImportSpeedLimit`, `setImportDownloadsAtOnce`: new.
- `applyImportSpeedLimit()`: new - sends the stored limit to the backend; failure leaves downloads uncapped.

**Pros:**
- Users on slow links can cap import bandwidth; downloads overlap uploads when allowed.

**Cons / risks:**
- A failed apply silently leaves no limit.

### `frontend/src/modules/import-extras.dom.test.ts` (Added, +88 -0)

**Reason:** Import from links (source links and persisted queue).

**Changes:**
- `never keeps credentials, signed or non-http links`: `shareableSourceURL`.
- `remembers source links only when enabled and forgets them when turned off`: source store toggling.
- `caps the source store`: 2000-entry cap.
- `keeps unfinished links only when enabled, until they finish`: pending queue.
- `survives corrupted storage`: bad JSON ignored.

**Pros:**
- Checks the privacy rule that signed links are never stored.

**Cons / risks:**
- None notable.

### `frontend/src/modules/import-extras.ts` (Added, +209 -0)

**Reason:** Import from links. Optional Settings behaviours plus two small local stores: where an imported file came from, and links still queued when the app closed.

**Changes:**
- Flags with store/get/set: `unpackImportedArchives` (unpack .zip/.tar/.tgz), `importMediaExtras` (yt-dlp subtitles and cover art), `rememberImportSources`, `persistImportQueue`.
- `shareableSourceURL(raw)`: new - drops links with credentials, signed query keys (S3, GCS, Azure SAS, CloudFront, tokens), non-HTTP schemes or over 2048 characters.
- `rememberImportSource`, `importSourceFor`, `clearImportSources`: new - per-file source links, capped at 2000.
- `trackPendingImport`, `finishPendingImport`, `pendingImportURLs`, `clearPendingImports`: new - up to 100 queued links kept across restarts.

**Pros:**
- Everything stays on the device and signed links are never stored.

**Cons / risks:**
- Stored source links can still reveal browsing history to anyone with access to the profile.
- Regex-based signed-link detection may miss provider-specific parameters.

### `frontend/src/modules/import-filters.ts` (Added, +55 -0)

**Reason:** Import from links (filters in the import review).

**Changes:**
- `ImportFileKind`, `ImportFilter`, `ImportFilterSubject` types and `NO_IMPORT_FILTER`: new.
- `importFilterActive(filter)`: new.
- `importFileKind(name, contentType, mediaKind)`: new - classifies by MIME type, then extension.
- `matchesImportFilter(subject, filter)`: new - kind and max size; unknown sizes always pass.

**Pros:**
- Simple, pure, testable.

**Cons / risks:**
- Extension lists need upkeep for new formats.

### `frontend/src/modules/import-format-presets.ts` (Added, +60 -0)

**Reason:** Import from links (yt-dlp format presets).

**Changes:**
- `formatPreset(platform, media)`: new - last chosen format label per platform and media kind.
- `rememberFormatPreset(platform, media, label)`: new - bounded to 24 presets and 120-character labels.
- `clearFormatPresets()`: new.

**Pros:**
- Saves repeated format picking for the same site.

**Cons / risks:**
- Labels are matched by text, so a site renaming formats drops the preset.

### `frontend/src/modules/import-helpers.test.ts` (Added, +68 -0)

**Reason:** Import from links. Tests link extraction from pasted text and the Internet Archive picker filter.

**Changes:**
- `reads links from CSV, notes and lists, dropping separators and sentence punctuation`: `extractURLsFromText`.
- `stops at the requested number of links and ignores bare schemes`: cap and invalid input.
- `matches globs on the file name and words anywhere in the path, ignoring case`: `archiveFilterMatcher`.
- `keeps only matching files and the folders leading to them, with their keys`: `filterArchiveTree`.

**Pros:**
- Covers realistic paste formats.

**Cons / risks:**
- None notable.

### `frontend/src/modules/import-link-history.ts` (Added, +84 -0)

**Reason:** Import from links (link history in the review).

**Changes:**
- `MAX_IMPORT_LINK_HISTORY` (50) and `ImportLinkHistoryEntry`: new.
- `importLinkHistory()`: new - validated entries, newest first.
- `recordImportLinks(links, now)`: new - adds queued links, skipping data URIs and links with secret query parameters.
- `forgetImportLink(url)`, `clearImportLinkHistory()`: new.
- `hasSecretQuery(url)`: new - detects token, signature and similar parameters.

**Pros:**
- Bounded and skips signed links.

**Cons / risks:**
- The secret-parameter regex differs from the one in `import-extras.ts`, so the two stores can disagree.

### `frontend/src/modules/import-retry-store.ts` (Added, +39 -0)

**Reason:** Failed upload retry (Retry in Activity for browser, URL and Internet Archive imports).

**Changes:**
- `retryableImports` readable store and `importRetryDetails` (with `files` and `unconfirmed` flags): new.
- `setRetryableImports(ids, details)`: new.
- `setImportRetryHandler(handler)` / `retryImport(activityId)`: new - Activity calls the handler registered by `transfers.ts`.

**Pros:**
- Activity can show Retry without importing the upload pipeline.

**Cons / risks:**
- Module-level handler means only one registered owner at a time.

### `frontend/src/modules/import-review-tools.dom.test.ts` (Added, +172 -0)

**Reason:** Import from links (review tools: filters, history, presets, one copy per file, shortcut, playlists, speed labels).

**Changes:**
- `classifies by MIME type, extension and media kind`, `filters by kind and size, keeping unknown sizes`: filters.
- `keeps the newest links first without repeats`, `never records signed links or data URIs and stays bounded`, `ignores corrupt storage`: link history.
- `starts media on the remembered format when it is offered`: format presets.
- `keeps originals and the largest derivative where no original exists`: `oneCopyPerFileKeys`.
- `opens the import on Ctrl+Shift+V outside text fields`, `leaves text fields and other keys alone`: shortcut.
- `keeps valid watch links once and drops the rest`: playlist normalisation.
- `formats limits`: speed labels.

**Pros:**
- One file covers the small review helpers together.

**Cons / risks:**
- Mixed concerns in one test file make failures less obvious to locate.

### `frontend/src/modules/import-shortcut.ts` (Added, +61 -0)

**Reason:** Import from links (keyboard shortcut).

**Changes:**
- `isImportShortcut`, `isEditable`, `openImportFromClipboard`: new internal helpers.
- `handleImportShortcut(event, open)`: new - Cmd/Ctrl+Shift+V outside text fields and without an open dialog opens Import from links pre-filled with clipboard links.
- `activateImportShortcut()`: new - registers the keydown listener and returns a teardown.

**Pros:**
- Fast path for power users; text fields keep the usual paste-as-plain-text.

**Cons / risks:**
- Overrides a system shortcut outside text fields, which some users may rely on.

### `frontend/src/modules/modals/delete.dom.test.ts` (Modified, +7 -0)

**Reason:** Import from links and Failed upload retry. The bindings mock needs the new URL and browser file import functions that the module graph now loads.

**Changes:**
- `vi.mock('../../../bindings/TDrive/internal/app/app')`: adds `ImportURLToDriveFS`, `AbortBrowserFileImport`, `BeginBrowserFileImport`, `ImportBrowserFileToDriveFS`, `WriteBrowserFileImportChunk`, `BeginURLImportBatch`, `EndURLImportBatch`.

**Pros:**
- Keeps the test isolated.

**Cons / risks:**
- Repeated stub list across files.

### `frontend/src/modules/modals/encryption-settings.ts` (Modified, +5 -2)

**Reason:** Temporary encryption password reset. The header comment said there was no reset; it now points to the Saved Messages flow.

**Changes:**
- File header comment: replaced - names `ui/settings/PasswordResetPanel.svelte` as the only reset path and marks it temporary, adding no cryptographic protection.

**Pros:**
- Comment matches actual behaviour.

**Cons / risks:**
- None notable.

### `frontend/src/modules/modals/file-viewer.dom.test.ts` (Modified, +17 -0)

**Reason:** Media and previews: when the backend serves a resized image instead of the original (memory guard), the viewer marks it.

**Changes:**
- `visibly marks a source image when the backend serves resized preview bytes`: new - `imagePreview: true` shows the "Resized preview" note and the next normal image clears it.

**Pros:**
- Users know they are not seeing full resolution.

**Cons / risks:**
- None notable.

### `frontend/src/modules/modals/file-viewer.ts` (Modified, +1 -0)

**Reason:** Cache location and memory guard (resized source image previews).

**Changes:**
- `openFileViewer(target, sourceOpener)`: changed - passes `imagePreview: Boolean(opened.imagePreview)` to the viewer state.

**Pros:**
- Minimal change.

**Cons / risks:**
- None notable.

### `frontend/src/modules/modals/logout.ts` (Modified, +2 -0)

**Reason:** Failed upload retry: saved desktop failure reports are cleared at any logout.

**Changes:**
- `confirmLogout(mode)`: changed - a non-full logout calls `forgetSavedFailedUploadReportsOnDisk()`; a full logout already clears all history.

**Pros:**
- No failure reports, with their paths and links, survive a logout.

**Cons / risks:**
- None notable.

### `frontend/src/modules/modals/move.dom.test.ts` (Added, +72 -0)

**Reason:** Fix "Move refreshes the list after a partial failure, and a retry only re-sends the items that failed" (upstream code).

**Changes:**
- `refreshes after a partial bulk move and retries only the items left`: new.
- `leaves the list alone when the first item of a bulk move fails`: new.

**Pros:**
- Covers both partial and immediate failure.

**Cons / risks:**
- None notable.

### `frontend/src/modules/modals/move.ts` (Modified, +29 -10)

**Reason:** Fix for partial bulk move failures (upstream code).

**Changes:**
- `confirmMove()`: changed - tracks moved items in a `Set`; on error after some items moved it narrows `pendingTarget` to the rest, updates the modal title, invalidates the folder index and refreshes the list, then rethrows.

**Pros:**
- The list shows what actually moved and a retry does not re-send moved items.

**Cons / risks:**
- Slightly more state in the modal; the title changes mid-flow.

### `frontend/src/modules/modals/preview-info-sheet.dom.test.ts` (Modified, +12 -0)

**Reason:** Phone UI fix in the preview info sheet: an interrupted quick drag should not close it.

**Changes:**
- `springs back instead of closing when a quick drag down is interrupted`: new - a `pointercancel` after a fast drag leaves the sheet open with no transform.

**Pros:**
- Locks in the operator-precedence correction.

**Cons / risks:**
- None notable.

### `frontend/src/modules/modals/preview.ts` (Modified, +2 -1)

**Reason:** Phone preview fix (info sheet gesture).

**Changes:**
- `infoTouchHandlers().dragEnd`: changed - the `cancelled` check now covers both the distance and the velocity condition, so a cancelled fast drag springs back.

**Pros:**
- Fixes an operator precedence bug with a one-line change.

**Cons / risks:**
- None notable.

### `frontend/src/modules/modals/url-import.ts` (Added, +125 -0)

**Reason:** Import from links. Controller for `UrlImportModal.svelte`: opens the review, carries its destination and lets later drops append to it.

**Changes:**
- `URLImportChoice`, `URLImportReviewResult`, `URLImportDriveTarget`: new types.
- `openURLImportReview(payload, initialItems)` / `openURLImportModal(...)`: new - open the review and settle with confirmed rows (and the final destination).
- `cancelURLImport()` / `confirmURLImport(items)`: new.
- `setURLImportDestination(choice)`: new - point the review at another folder of the same drive.
- `setURLImportDriveSwitcher(switcher)`, `canSwitchURLImportDrive()`, `switchURLImportDrive(driveId)`: new - drive switching owned by the transfer layer; rows are kept and pending checks rerun.
- `appendURLImportReviewItems(items)`: new - adds later drops/pastes to the open review.
- `removeURLImportReviewItem(id)`: new - removes a row and releases its retained browser source.

**Pros:**
- One review modal for every intake path; no stacked dialogs.

**Cons / risks:**
- Module-level state for the open review couples it to `transfers.ts`.

### `frontend/src/modules/native-file-drop-state.test.ts` (Added, +60 -0)

**Reason:** Import from links and Failed upload retry: native OS file drops must win over browser-byte imports.

**Changes:**
- `uses a matching Wails native path drop in preference to browser bytes`.
- `preserves another native notification when a browser drop does not match its coordinates`.
- `matches multiple native notifications independently even when callbacks arrive out of order`.
- `expires a native marker after the one-second correlation window`.
- `bounds the pending native marker queue to 20 entries`.
- `does not match when there is no native path event`.

**Pros:**
- Covers ordering and expiry of the correlation.

**Cons / risks:**
- None notable.

### `frontend/src/modules/native-file-drop-state.ts` (Added, +44 -0)

**Reason:** Import from links. Correlates Wails native file drop events with DOM drop events by position, so an OS file drop uploads by path rather than by streamed bytes.

**Changes:**
- `NATIVE_FILE_DROP_MATCH_MS` (1000), `NATIVE_FILE_DROP_COORDINATE_TOLERANCE` (24 px), `MAX_PENDING_NATIVE_FILE_DROPS` (20): new.
- `noteNativeFileDrop(x, y)`: new - records a native drop.
- `consumeNativeFileDropMatch(x, y)`: new - consumes a nearby, recent marker.
- `resetNativeFileDropState()`: new.

**Pros:**
- Avoids double imports and keeps the efficient native path.

**Cons / risks:**
- Coordinate and time heuristics may mismatch on high-DPI scaling or slow systems.

### `frontend/src/modules/password-reset.test.ts` (Added, +32 -0)

**Reason:** Temporary encryption password reset.

**Changes:**
- `accepts pasted codes with spaces and drops extra digits`: `normalizeResetCode`.
- `blocks submit until the code, passwords and data-loss confirmation are valid`: `passwordResetFormProblem`.
- `counts down whole seconds until a code can be resent`: `resendSecondsLeft`.

**Pros:**
- Covers form validation without the Svelte component.

**Cons / risks:**
- None notable.

### `frontend/src/modules/password-reset.ts` (Added, +41 -0)

**Reason:** Temporary encryption password reset. Form logic for `PasswordResetPanel.svelte`.

**Changes:**
- `PASSWORD_RESET_CONFIRM_WORD` (`RESET`), `PASSWORD_RESET_CODE_DIGITS` (6), `PASSWORD_RESET_MIN_PASSWORD` (8): new.
- `PasswordResetFormProblem` and `PasswordResetForm` types: new.
- `normalizeResetCode(value)`: new - digits only, at most six.
- `passwordResetFormProblem(form)`: new - first blocking problem (code, password length, mismatch, missing RESET confirmation when a new vault will be made).
- `resendSecondsLeft(resendAt, now)`: new.

**Pros:**
- Pure validation, easy to test; marks the flow as temporary.

**Cons / risks:**
- The reset only proves control of the Telegram session; anyone with the signed-in session can reset the vault password.

### `frontend/src/modules/search.dom.test.ts` (Modified, +29 -0)

**Reason:** Import from links (a link typed in the search bar is imported).

**Changes:**
- Mock for `./transfers`: adds `importURLsForCurrentFolder`.
- `imports a link typed into the search bar on Enter instead of searching for it`: new.
- `keeps searching for text that only mentions a link`: new.

**Pros:**
- Confirms ordinary searches are unaffected.

**Cons / risks:**
- None notable.

### `frontend/src/modules/search.ts` (Modified, +12 -1)

**Reason:** Import from links. A query that is only links is imported on Enter instead of searched.

**Changes:**
- `scheduleSearch()`: changed - skips live search while the query consists only of links (`searchQueryLinks`).
- `activateSearchBar()`: changed - on Enter with links and an open drive, clears the search, calls `importURLsForCurrentFolder(links)` and blurs on phones.

**Pros:**
- Quick import without opening a dialog.

**Cons / risks:**
- Behaviour change: users who search for a URL to find a file by name can no longer do so.

### `frontend/src/modules/source-copies.test.ts` (Modified, +141 -72)

**Reason:** Copy to (replaces Copy to My Drive). The old receipt reconciliation tests are replaced with tests for the operation-based copy flow.

**Changes:**
- `describe('copy Activity reconciliation')` renamed to `describe('Copy to')`.
- Removed: `keeps other pending receipts when startup finishes after a successful save`, `does not restore a pending receipt that settled after startup began`, `recovers only the attempted batch after the save response is lost`, `keeps the picker editable after a confirmed preflight failure`, `keeps a history clear effective while recovery is in flight`.
- `picks a drive other than the source, skipping drives that cannot be posted to`: new - `defaultCopyDestination`.
- `starts a Keep as is copy and tracks the returned operation`: new.
- `keeps the dialog editable when the backend does not start the copy`: new.
- `holds a Decrypt copy until the user confirms it`: new.
- `falls back to Keep as is when Encrypt is chosen and a shared drive is picked`: new.
- `ignores a drive the user cannot post to`: new.
- `updates operations from runtime events and announces a finished copy`: new.
- `keeps cleared history cleared when a late update for a finished copy arrives`: new.
- `refuses to copy a folder into itself`: new - `copyTargetsSourceFolder`.

**Pros:**
- Tests match the new event-driven operation model.

**Cons / risks:**
- Coverage of lost-response recovery moved to the backend; the frontend no longer tests it.

### `frontend/src/modules/source-copies.ts` (Modified, +297 -142)

**Reason:** Copy to. The save-to-My-Drive receipt flow becomes a general copy flow into any writable drive, with per-copy encryption and live progress.

**Changes:**
- API imports: `cancelSourceCopies`, `createSourceCopyFolder`, `listSourceCopyBatch`, `listSourceCopies`, `listSourceCopyFolders`, `retrySourceCopy`, `saveSourceCopies` replaced by `cancelCopy`, `copyJob`, `copyOperation`, `createCopyFolder`, `getCopyOperation`, `listCopies`, `listCopyDestinations`, `listCopyFolders`, `onRuntimeEvent`, `retryCopy`, `startCopy`.
- Types: `CopyItem` exported with `encrypted`; new `CopyFolderItem`, `DriveCopyFile` (replaces `SharedCopyFile`), `DriveCopySource`, `CopySourceKind`; `CopyDialog` exported with `sourceKind`, `sourceDriveId`, `folder`, `destinations`, `destination`, `encryption`, `decryptConfirmed`, `operation` and stages `starting`/`started` (removes `fromSharedDrive`, `driveId`, `stopping`, `results`, `saving`, `done`).
- Stores: `sourceCopyActivity` and `activeCopyChecks` removed; `copyOperations` re-exported; `activeCopyActions` new.
- `isCopyFinished`, `isCopyCancelable`, `isCopyRetryable`: new.
- `rememberOperation`, `rememberJob`, `loadOperations`, `announceFinished`, `driveTitle`: new, replacing `mergeActivity`, `remember`, `loadActivity`.
- `activateSourceCopies()`: changed - subscribes to `copy_operation_changed` and `copy_job_changed` runtime events.
- `copySelectionTraits(dialog)`, `defaultCopyDestination(destinations, sourceKind, sourceDriveId)`: new.
- `browse(path, initial)`: changed - loads destinations once, picks a default away from the source, adjusts the encryption choice, lists folders of the chosen drive.
- `openDriveCopy(identity, drive, selection)`: new, replaces `openSharedDriveCopy` - files or one folder from My Drive (`drive` peer kind) or a shared drive.
- `selectCopyDestination`, `setCopyEncryption`, `setCopyDecryptConfirmed`: new.
- `copyTargetsSourceFolder(dialog)`, `canStartCopy(dialog)`: new - a folder cannot be copied into itself; Decrypt needs confirmation.
- `confirmSourceCopy()`: changed - calls `startCopy` with an operation id, folder or items, `encryption` and `allowDecrypt`.
- `stopSourceCopy()` and `checkSourceCopy(id)` removed; `cancelCopyOperation(id)`, `retryCopyOperation(id)`, `loadCopyJobs(id)` and internal `copyAction` new.
- `clearSourceCopyHistory()`: changed - removes finished operations and ignores late updates for them.

**Pros:**
- One flow for every source and destination, with cancel and retry per operation.
- Event-driven progress avoids polling and lost-response guessing.

**Cons / risks:**
- Large API rename; conflicts with any upstream work on the old Copy to My Drive flow.
- Behaviour now depends on backend runtime events arriving; a missed event leaves a stale row until reload.

### `frontend/src/modules/transfers.android-folder.dom.test.ts` (Modified, +7 -0)

**Reason:** Import from links and Failed upload retry: bindings mock update.

**Changes:**
- Bindings mock: adds the seven URL and browser file import functions.

**Pros:**
- Keeps the test compiling against the new module graph.

**Cons / risks:**
- Repeated stub list.

### `frontend/src/modules/transfers.android-retry.dom.test.ts` (Added, +254 -0)

**Reason:** Failed upload retry (Android folder imports retry from the saved document list).

**Changes:**
- `copies and uploads only the failed files again, into the folders they came from`.
- `lists the files a failed call left in doubt apart from the ones it never tried`.
- `asks for the folder again once another folder has been picked`.
- `still retries after the folder picker was closed without a choice`.

**Pros:**
- Covers the per-pick numbering rule and doubtful outcomes.

**Cons / risks:**
- Heavy mocking of the Android bridge.

### `frontend/src/modules/transfers.archive.dom.test.ts` (Added, +433 -0)

**Reason:** Import from links (Internet Archive queue, Encrypt choice, destination picker) and Encrypt new uploads by default.

**Changes:**
- `creates each destination folder once, parents first, and uploads every file into its folder`.
- `fails only the files under a folder that cannot be created and finishes the rest`.
- `starts a sized batch for selections larger than 20 files`.
- `opens the review with the Settings default and sends the batch with the pop-up choice`.
- `falls back to the Settings default when the review leaves Encrypt unset`.
- `does not start an encrypted batch when the vault password prompt is cancelled`.
- `never encrypts into a shared drive, whatever the default or the pop-up says`.
- `keeps the plain review when Settings does not ask for a destination`.
- `offers the open folder as the starting point and imports into the folder picked in the review`.
- `imports into the open folder when the destination is left unchanged`.
- `remembers the folder an import went to and can start there next time`.
- `moves the review to another drive and queues into it`.
- `queues only the failed links again, into the folders the first attempt created`.

**Pros:**
- End-to-end style coverage of the queue without a backend.

**Cons / risks:**
- Long test file tied to the current orchestration in `transfers.ts`.

### `frontend/src/modules/transfers.dom.test.ts` (Modified, +1135 -2)

**Reason:** Import from links and Failed upload retry. `transfers.ts` gained URL, browser drop and retry paths; this file adds their DOM tests.

**Changes:**
- `native file drop`: new `does not leave a native-drop marker for a drop outside the import surface`.
- `safe failed-file retry`: new `does not offer a file Activity saw uploaded when the upload call itself fails` and `uploads an unconfirmed file again only when asked, and only once`.
- New `describe('URL import item cancellation and upload event identity')` with 13 tests, e.g. `skips a queued URL canceled while the previous URL is running`, `does not keep a queued link the user cancelled for the next start`, `keeps a retried link for the next start until the retry finishes`, `cancels a URL run on dashboard teardown and holds new uploads until it settles`, `keeps URL batch byte totals cumulative and advances aggregate progress during Telegram upload`.
- New `describe('review before importing dropped browser files')` with 16 tests, e.g. `starts acquiring a dropped File only after the review modal confirms it`, `queues pasted links directly by default, without opening the review`, `appends a second pasted URL list to the open review instead of opening another modal`, `confirms one mixed URL, File, and data-URI review with only selected sources acquired`.
- New `describe('browser drop and paste imports')` with 10 tests, e.g. `uploads dropped File bytes through the shared upload queue and Activity row`, `does not redirect a delayed browser drop after the selected folder changes`, `offers Retry for a dropped file that never reached Telegram and sends the same file again`, `marks a dropped file Telegram may already have as unconfirmed and keeps it off the notice`.
- New `describe('encrypted browser drops with a locked vault')`: `asks for the vault password before importing and then encrypts`, `imports nothing when the password prompt is dismissed`.
- Bindings mock extended with the URL and browser import functions.

**Pros:**
- Broad behavioural coverage of cancellation, retry and review semantics.

**Cons / risks:**
- The file is now very large and slow to run and navigate.

### `frontend/src/modules/transfers.download-destination.dom.test.ts` (Modified, +7 -0)

**Reason:** Import from links and Failed upload retry: bindings mock update.

**Changes:**
- Bindings mock: adds the seven URL and browser file import functions.

**Pros:**
- Keeps the test isolated.

**Cons / risks:**
- Repeated stub list.

### `frontend/src/modules/transfers.download.dom.test.ts` (Modified, +7 -0)

**Reason:** Import from links and Failed upload retry: bindings mock update.

**Changes:**
- Bindings mock: adds the seven URL and browser file import functions.

**Pros:**
- Keeps the test isolated.

**Cons / risks:**
- Repeated stub list.

### `frontend/src/modules/transfers.restart-retry.dom.test.ts` (Added, +298 -0)

**Reason:** Failed upload retry (desktop failure reports saved across restarts).

**Changes:**
- `restores the report for its Activity batch and retries the original paths`.
- `retries a restored folder import into the original folders and then forgets it`.
- `drops reports older than seven days`.
- `keeps reports per account and clears them all on logout`.
- `neither saves nor restores reports on a phone`.

**Pros:**
- Verifies retention limits and account isolation.

**Cons / risks:**
- None notable.

### `frontend/src/modules/transfers.retry.dom.test.ts` (Added, +258 -0)

**Reason:** Failed upload retry (folder import notice links to Review failed files).

**Changes:**
- `gives the same failure notice a Review failed files action once the report exists`.
- `says which drive to open, in the copy the modal shows, before a retry on another drive`.

**Pros:**
- Covers the cross-drive retry message.

**Cons / risks:**
- None notable.

### `frontend/src/modules/transfers.ts` (Modified, +1504 -48)

**Reason:** Import from links and Failed upload retry, plus Encrypt new uploads by default. This module orchestrates all uploads, so URL imports, browser drops, the import review, retries and saved failure reports are wired in here.

**Changes:**
- URL import runs: `updateActiveURLImportFile`, `updateURLImportAggregateProgress` new - per-link progress and cumulative batch totals.
- Import review: `nextBrowserDropReviewItemId`, `discardReviewSources`, `isBrowserReviewItem`, `browserReviewItemToUpload`, `queueBrowserImportReview`, `switchReviewDrive` new - mixed URL, File and data-URI reviews with drive switching.
- Browser and archive uploads: `uploadBrowserBatch`, `enqueueBrowserImportItems`, `unlockThenEnqueueBrowserImportItems`, `queueBrowserImportItems` new - queue items, create archive folders parents first, ask for the vault password before encrypted batches, never encrypt into shared drives.
- `openImportDestination(driveId, path)`: new - opens the folder an import went to.
- Import retries: `publishImportRetries`, `rememberImportRetry`, `retryFailedImports(activityId)` new - feeds `import-retry-store.ts`.
- Intake entry points: `captureBrowserFileImport(files)`, `importBrowserFilesForCurrentFolder(files)`, `importURLsForCurrentFolder(rawURLs, options)`, `planDirectURLImport(...)`, `importDataURLForCurrentFolder(dataURI)`, `importURLForCurrentFolder()`, `offerPendingImports()` new; `URLImportIntakeOptions` interface new; internal `skippedURLReason`, `queueURLImportsDirectly` new.
- Android: `runAndroidImport` and `finishAndroidImport` changed to pass a failure report for retry from the saved document list.
- Desktop failure reports: `currentImportNotice`, `persistFailedUploadReport`, `restoredFailedUploadReport`, `restoreFailedUploadReports`, `reviewFailedFilesAction` new - reports saved and restored after restart.
- `retryFailedUploads(options)`: changed - accepts `includeUnconfirmed` to upload unconfirmed files again after a warning.
- Teardown cancels URL runs and holds new uploads until they settle.

**Pros:**
- One queue and one Activity model for picked, dropped, linked and archived files.
- Retry paths distinguish files Telegram never got from files it may already have.

**Cons / risks:**
- The module grows by about 1500 lines; complexity and coupling are high and merge conflicts with upstream are likely.
- Many async paths (review, drive switch, vault prompt, teardown) increase the risk of subtle ordering bugs.

### `frontend/src/modules/trash/controller.ts` (Modified, +5 -2)

**Reason:** Fix "Trash calls take the channel id".

**Changes:**
- `confirmTrashAction()`: changed - pins `channelId` from the active drive and passes it to `emptyTrash(channelId)` and `deleteFromTrashPermanently(channelId, objectId)`.

**Pros:**
- The backend can refuse the call if the user switched drives meanwhile.

**Cons / risks:**
- API signature change must match the regenerated bindings.

### `frontend/src/modules/updates.dom.test.ts` (Modified, +7 -0)

**Reason:** Import from links and Failed upload retry: bindings mock update.

**Changes:**
- Bindings mock: adds the seven URL and browser file import functions.

**Pros:**
- Keeps the test isolated.

**Cons / risks:**
- Repeated stub list.

### `frontend/src/modules/upload-queue.test.ts` (Modified, +3 -2)

**Reason:** Import from links. A full queue now throws a typed error so URL intake can warn without adding an Activity row.

**Changes:**
- `bounds waiting batches and leaves accepted selections intact when full`: changed - expects `UploadQueueFullError` and checks that no overflow activity was added.

**Pros:**
- Asserts on the error type instead of message text.

**Cons / risks:**
- None notable.

### `frontend/src/modules/upload-queue.ts` (Modified, +9 -1)

**Reason:** Import from links (warn when the waiting URL queue is full).

**Changes:**
- `UploadQueueFullError`: new exported error class.
- `createUploadQueue().add`: changed - throws `UploadQueueFullError` when 10 batches are waiting.

**Pros:**
- Callers can recognise the condition reliably.

**Cons / risks:**
- None notable.

### `frontend/src/modules/url-import-model.test.ts` (Added, +81 -0)

**Reason:** Import from links.

**Changes:**
- `treats a query made only of http(s) links as links` / `leaves ordinary searches alone`: `searchQueryLinks`.
- `accepts one direct HTTP or HTTPS URL per line`: `parseURLImportList`.
- `keeps unsupported schemes for preflight while rejecting credentials and malformed lines`.
- `deduplicates equivalent URLs after dropping fragments`.
- `caps the review list at 20 unique URL candidates`.
- `rejects a URL line above 8 KiB without retaining the raw input`.
- `rejects an aggregate paste above the bounded text size before parsing`.
- `bounds retained invalid-line diagnostics for newline-heavy input`.
- `never puts query or fragment data into the display name`: `safeURLImportName`.

**Pros:**
- Covers the input bounds and the privacy rule for display names.

**Cons / risks:**
- None notable.

### `frontend/src/modules/url-import-model.ts` (Added, +377 -0)

**Reason:** Import from links. Shared types and parsing for the review dialog and the transfer layer.

**Changes:**
- `MAX_URL_IMPORT_ITEMS` (20), `MAX_URL_IMPORT_URL_BYTES` (8 KiB), `MAX_URL_IMPORT_TEXT_BYTES`, `MAX_URL_LIST_FILE_BYTES` (1 MiB): new.
- Types: `URLImportPreflightState`, `URLImportPlaylistEntry`, `URLImportPlaylist`, `URLImportArchiveGroup`, `URLImportArchiveEntry`, `URLImportArchiveMember`, `URLImportArchive`, `URLImportArchiveTarget`, `URLImportOwner` (`go-http`, `aria2c`, `yt-dlp`), `URLImportVariant`, `URLImportMediaKind`, `URLImportMedia`, `URLImportPreflightResult`, `URLImportItem`, `URLImportMediaChoice`, `BrowserFileReviewStage`, `BrowserFileReviewItem`, `URLImportReviewItem`, `URLImportParseResult`.
- `defaultMediaChoice(media, presetLabel)`: new - picks the remembered or default yt-dlp format.
- `expandPlatformItem(...)`: new - expands a playlist or platform result into items.
- `searchQueryLinks(query)`: new - links when the query is only links.
- `extractURLsFromText(text, max)`: new - finds links in CSV, notes and lists.
- `safeURLImportName(rawURL)`: new - display name without query or fragment.
- `parseURLImportList(value)`: new - bounded, de-duplicated parser that rejects credentials.

**Pros:**
- Central, typed contract between UI and transfer code.

**Cons / risks:**
- Types must track the Go preflight structures by hand.

### `frontend/src/modules/url-import-outcomes.test.ts` (Added, +30 -0)

**Reason:** Import from links and Failed upload retry (cancelled links are not offered again).

**Changes:**
- `records a canceled acquisition as canceled and not retryable`.
- `preserves ambiguous upload outcomes when cancellation occurs`.
- `keeps ordinary not-sent failures retryable when the operation was not canceled`.

**Pros:**
- Pins down the cancel versus unknown distinction.

**Cons / risks:**
- None notable.

### `frontend/src/modules/url-import-outcomes.ts` (Added, +21 -0)

**Reason:** Import from links and Failed upload retry.

**Changes:**
- `normalizeURLImportFailures(...)`: new - when the whole operation was cancelled, `not_sent` failures become cancelled and lose Retry; `outcome_unknown` and upload-stage results are left unchanged.

**Pros:**
- Users are not offered to retry links they cancelled, while possibly-sent files stay flagged.

**Cons / risks:**
- None notable.

### `frontend/src/modules/video/video-prefetch.test.ts` (Modified, +38 -0)

**Reason:** Fix "Video prefetch ignores stale loads" (upstream code).

**Changes:**
- `keeps one session when prepares overlap while an earlier one is closing`: new.
- `lets the latest prepare win when a different item is requested meanwhile`: new.

**Pros:**
- Reproduces the race with controlled promises.

**Cons / risks:**
- None notable.

### `frontend/src/modules/video/video-prefetch.ts` (Modified, +14 -4)

**Reason:** Fix "Video prefetch ignores stale loads" (upstream code).

**Changes:**
- `MediaPrefetcher.generation`: new private counter bumped by every `prepare` and `discard`.
- `prepare(id)`: changed - gives up after waiting on `release()` if a newer prepare started, and closes an opened session that is no longer current.
- `discard()`: changed - bumps the generation, then calls the new private `release()`.

**Pros:**
- No leaked reader sessions or overwritten newer sessions.

**Cons / risks:**
- None notable.

### `frontend/src/types.ts` (Modified, +7 -0)

**Reason:** Temporary encryption password reset and the Shared drive encryption hook.

**Changes:**
- `OperationErrorCode`: adds `shared_drive_encryption_unavailable`, `password_reset_rate_limited`, `password_reset_code_invalid`, `password_reset_code_expired`, `password_reset_attempts_exceeded`, `password_reset_needs_confirm`, `password_reset_unavailable`.

**Pros:**
- Type-checked mapping in `errors.ts`.

**Cons / risks:**
- None notable.


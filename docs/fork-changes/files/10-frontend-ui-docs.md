# Frontend UI components and documentation

This area covers the Svelte components, small UI stores and their tests under `frontend/src/ui`, the architecture notes under `docs/architecture`, and the PR #217 screenshot set. The UI changes surface the fork's features: Import from links, Copy to, cache location and memory guard, mounted drive encryption, temporary encryption password reset and failed upload retry, plus several UI fixes (Check and retry buttons, Escape handling, text viewer links). The documentation changes describe the new cache storage model and the behaviour of the new features. Line counts were computed from the BASE and HEAD file contents.

### `frontend/src/ui/AppShell.svelte` (Modified, +2 -1)

**Reason:** Import from links. The desktop upload menu needs an entry that opens the link import dialog for the current folder.

**Changes:**
- Import: adds `importURLForCurrentFolder` from `modules/transfers`.
- `<UploadMenu>`: passes the new `onImportURL={importURLForCurrentFolder}` prop.

**Pros:**
- One-line wiring; the action reuses the existing current-folder context.

**Cons / risks:**
- Small merge conflict surface with upstream changes to the upload menu props.

### `frontend/src/ui/app/AppRoot.dom.test.ts` (Modified, +160 -0)

**Reason:** Cache location and memory guard. Tests the startup notice shown when the chosen cache folder is unavailable.

**Changes:**
- `cacheLocationMocks` / `vi.mock('../../api')`: mocks `isMobilePlatform`, `getCacheLocationStartupIssue`, `selectCacheLocation`, `useDefaultCacheLocation`; `beforeEach`/`afterEach` reset mocks and set the locale to `en` / `system`.
- `shows cache recovery actions after startup when the selected folder is unavailable`: notice shows the folder, Choose again and Use default location; choosing a folder switches to the restart message and hides the old path.
- `updates the unavailable cache notice when the desktop language changes`: message and all labels (title, dismiss, Details, actions, Open Settings) re-render in Hindi.
- `offers the default-cache recovery action and confirms restart is required`: Use default location calls the API and shows the restart message.
- `does not query or show desktop cache recovery UI on mobile`: no startup issue query on mobile.
- `allows dismissing an unavailable cache notice`: dismiss button removes the notice.
- `keeps the raw startup error behind Details and allows dismissing the notice in both states`: raw error sits in a closed `<details>`; dismiss works in the restart state too.

**Pros:**
- Covers each recovery path, localisation and the mobile exclusion.

**Cons / risks:**
- Relies on matching English text and button labels, so copy edits require test edits.

### `frontend/src/ui/app/AppRoot.svelte` (Modified, +163 -3)

**Reason:** Cache location and memory guard. When the saved cache folder cannot be used at startup (for example an unplugged drive), the desktop app tells the user and offers recovery.

**Changes:**
- `cacheLocationNotice` state: new; either `{kind:'unavailable', message, folder, details}` or `{kind:'restart', message}`.
- `cacheLocationNoticeMessage` / `cacheLocationNoticeLabels`: new derived values that translate the message and labels through `desktopText`, re-evaluated on locale change.
- `lifecycle.start().then(...)`: after start on desktop, calls `getCacheLocationStartupIssue()`, parses the folder out of "Cache folder X is unavailable:" and sets the notice; errors go to `notifyAppError`.
- `chooseCacheAgain()`: new; calls `selectCacheLocation()` and switches the notice to the restart message.
- `useDefaultCache()`: new; calls `useDefaultCacheLocation()` and shows the restart message.
- `cacheLocationActionBusy` state: disables the action buttons while a call runs.
- Markup: `.cache-location-notice` section pinned to the bottom corner (`role="alert"` or `status`) with title, dismiss button, message, a `<details>` with the raw error, and Choose again / Use default location / Open Settings (`openSettings('storage')`) buttons; matching styles.

**Pros:**
- The user sees a clear, localised recovery path instead of a silent fallback.
- Raw diagnostic text is kept but hidden behind Details.

**Cons / risks:**
- Parses the backend's English error string to extract the folder; a wording change in the backend breaks extraction (falls back to the generic message).
- Adds a startup API call and another floating overlay to the root component.

### `frontend/src/ui/app/FeatureLayer.svelte` (Modified, +8 -1)

**Reason:** Import from links and Failed upload retry. Mounts the link import dialog and its shortcut, and wires the new unconfirmed-retry action of Failed uploads.

**Changes:**
- Imports `activateImportShortcut`, `cancelURLImport`, `confirmURLImport`, `UrlImportModal`.
- Activation list: adds `activateImportShortcut()`.
- `<FailedUploadsModal>`: new `onRetryUnconfirmed` prop calling `retryFailedUploads({ includeUnconfirmed: true })`.
- New `#url-import-modal` overlay hosting `<UrlImportModal onCancel onConfirm>`.

**Pros:**
- Follows the existing overlay and activation pattern.

**Cons / risks:**
- Adds a global keyboard shortcut that could collide with future upstream shortcuts.

### `frontend/src/ui/chrome/UploadMenu.svelte` (Modified, +11 -3)

**Reason:** Import from links. Adds the menu entry on desktop and in the phone FAB sheet.

**Changes:**
- `Props.onImportURL?: () => void`: new optional prop.
- UI element: `#upload-menu-url` button "Import from URL" with a `LinkIcon`, shown only when the prop is set.

**Pros:**
- Optional prop keeps other callers unchanged.

**Cons / risks:**
- Button label is a literal English string in the template.

### `frontend/src/ui/gallery/PhotoBackupPanel.svelte` (Modified, +12 -0)

**Reason:** Settings layout polish done together with the new Settings sections (Storage, Mount). Makes the photo backup page match the framed row groups used by the other desktop Settings sections.

**Changes:**
- CSS only: desktop `.photo-backup.is-page` loses padding, `.pb-master` loses its bottom border, `.pb-card` gets a bordered surface frame, and switch rows get 12px block padding.

**Pros:**
- Consistent visual grouping in Settings.

**Cons / risks:**
- `:global` selectors couple this component to Settings markup.

### `frontend/src/ui/mobile/MobileCopyRow.svelte` (Added, +39 -0)

**Reason:** Copy to. The phone Transfers tab lists copy operations so users can follow them there.

**Changes:**
- Component with props `op: CopyOperation`, `driveTitle: string`, `onOpen: () => void`.
- Derived `name` (root name or file count label), `percent` (bytes done / total), `running` (stage not done, failed or canceled).
- Markup: list item with copy icon, a button that opens details, a progress bar while running, and `copySummary(...)` text; failed stage colours the icon.

**Pros:**
- Small, presentational; Cancel and Retry stay in Activity, so there is one place for actions.

**Cons / risks:**
- Another row type for the Transfers tab to maintain.

### `frontend/src/ui/mobile/MobileResumableUploadRow.svelte` (Modified, +3 -0)

**Reason:** Bug fix "Pause and Discard work again on an upload resumed with Check and retry".

**Changes:**
- State effect: resets `busy = false` when the job status changes, so the new Pause and Discard buttons are enabled.

**Pros:**
- Minimal fix for buttons stuck disabled while a resumed upload runs.

**Cons / risks:**
- None notable.

### `frontend/src/ui/mobile/MobileShell.svelte` (Modified, +2 -2)

**Reason:** Copy to (replaces Copy to My Drive). The phone selection bar uses the generalised action.

**Changes:**
- Replaces `selectedSharedDriveCopyAction()` with `selectedCopyToAction()` for `selectionCopy`.

**Pros:**
- Same entry point now targets any writable drive.

**Cons / risks:**
- Renamed export; conflicts with upstream code still using the old name.

### `frontend/src/ui/mobile/MobileTransferRow.svelte` (Modified, +9 -1)

**Reason:** Failed upload retry. The phone Transfers tab gets a Details button for failed uploads.

**Changes:**
- `Props.onDetails?: () => void`: new prop.
- `control` derivation: new `'details'` case for failed transfers when no retry handler exists.
- UI element: chevron button "Details for {name}".

**Pros:**
- Gives phone users a path to the retry options in Activity.

**Cons / risks:**
- Reuses the `is-retry` button style, which may confuse styling later.

### `frontend/src/ui/mobile/TransfersTab.svelte` (Modified, +34 -4)

**Reason:** Copy to and Failed upload retry. Lists copy operations and links failed upload batches to Activity.

**Changes:**
- `activeCopies` / `finishedCopies`: new derived lists from `copyOperations` split by `isCopyFinished`.
- `hasActive`: includes active copies; new `hasRecent` includes finished copies.
- `copyDriveTitle(driveId)`: new; resolves the drive title from the sidebar state.
- `openCopy(op)`: new; opens Activity at `copy:<id>`.
- `detailsFor(transfer)`: new; returns an opener for the matching failed upload batch, or undefined.
- Markup: `MobileCopyRow` in active and recent sections; Clear also calls `clearSourceCopyHistory()`; `onDetails` passed to transfer rows.

**Pros:**
- Copies and failed uploads are discoverable from the phone's main transfer view.

**Cons / risks:**
- More derived state in an already busy component.

### `frontend/src/ui/mobile/mobile-shell-store.ts` (Modified, +18 -4)

**Reason:** Copy to. Failed copies badge the phone Transfers tab.

**Changes:**
- `transferAttentionCount`: now also derives from `copyOperations` and adds copies that need attention.
- `copyNeedsAttention(copy, seenAt)`: new; true for a failed copy or a done copy with failed files whose finish (or start, if stranded) time in seconds is after the tab was last seen.

**Pros:**
- Users notice failed copies without opening Activity.

**Cons / risks:**
- Mixes second and millisecond timestamps; the conversion must stay in sync with the backend.

### `frontend/src/ui/mobile/shell-signals.test.ts` (Modified, +42 -0)

**Reason:** Copy to. Tests the new badge logic.

**Changes:**
- `copy(stage, overrides)` helper and `copyOperations.set([])` reset.
- `badges failed copies and copies with failed files until the tab is seen`: counts 2 of 5 mixed copies; zero after marking seen.
- `badges a stranded copy by its start until the tab is seen`: uses `createdAt` when `finishedAt` is 0.

**Pros:**
- Covers the stranded-copy edge case.

**Cons / risks:**
- None notable.

### `frontend/src/ui/mobile/transfers-tab.dom.test.ts` (Modified, +24 -0)

**Reason:** Failed upload retry. Tests the phone Details button.

**Changes:**
- `opens its Activity details, where the failed files can be retried`: clicking Details opens Activity at the batch id.
- `offers no details for a failed upload that has no batch`: no button without a matching batch.

**Pros:**
- Checks both presence and absence of the button.

**Cons / risks:**
- None notable.

### `frontend/src/ui/modals/ArchiveImportPicker.svelte` (Added, +385 -0)

**Reason:** Import from links. Lets the user pick which files of an Internet Archive item, or which members of a collection, to import before anything is queued.

**Changes:**
- Props: `archive`, `selection`, `destination`, `personal`, `canChangeDestination`, `expectedChannelID`, `preflightID`, `onChange`, `onDone`.
- State: `expanded` / `collapsedTop` sets (folders start collapsed below the first level), `loadingMembers`, `memberErrors`, `filter`.
- Derived: `tree`, `shownTree` (filtered), `matchingKeys`, `stats`, `visibleKeys`, `auxiliaryCount`, `allSelected`, `overLimit` (above `MAX_ARCHIVE_IMPORT_FILES`), `warnings`.
- Functions: `isOpen`, `toggleOpen`, `update`, `toggleNode`, `toggleAll`, `selectOneCopyPerFile`, `toggleMember`, `loadChosenMembers()` (resolves ticked collection members three at a time with `resolveArchiveItem`, records per-member errors), `sizeLabel`.
- UI: header with title and Done; collection member list (up to `MAX_ARCHIVE_COLLECTION_ITEMS`, nested collections disabled) and "List files of ticked items"; toolbar with select all, Show auxiliary files, One copy per file; filter box with Select matches / Clear matches; recursive file tree with folder checkboxes, a "files in this folder only" action and per-entry warnings.

**Pros:**
- Large items render lazily and stay within a file cap.
- Nothing is imported until the user queues it; derivatives and metadata start hidden.

**Cons / risks:**
- Large new component with its own selection model; depends on the Internet Archive metadata shape.
- Member listing makes several network calls per click.

### `frontend/src/ui/modals/EncryptionSettingsModal.svelte` (Modified, +1 -1)

**Reason:** Accessibility polish in the vault dialog, done alongside the temporary encryption password reset work in Settings > Encryption.

**Changes:**
- Password hint input: replaces `aria-label` with a visible `<label class="field-label" for="encryption-settings-hint">`.

**Pros:**
- Visible label for sighted users and screen readers.

**Cons / risks:**
- Slight layout change in the dialog.

### `frontend/src/ui/modals/FailedUploadsModal.svelte` (Modified, +28 -6)

**Reason:** Failed upload retry. Files whose upload receipt was lost can be uploaded again after a duplicate warning.

**Changes:**
- `Props.onRetryUnconfirmed?: () => void`: new prop.
- `unconfirmedCount`: new derived count of failures matching `isUnconfirmedUploadFailure`.
- `initialFocus`: new derived; focuses Retry, else the unconfirmed resend, else Close.
- `confirmingUnconfirmed` state: two-step confirm; reset when the payload changes.
- UI: `#close-failed-uploads` id on Close; new `#retry-unconfirmed-uploads` button ("Upload unconfirmed files again (n)", then "Upload again anyway (n)"); warning "Telegram may already have these files..." shown during confirmation.

**Pros:**
- Makes the duplicate risk explicit before resending.
- Focus no longer lands on a disabled button.

**Cons / risks:**
- More dialog states to translate and test.

### `frontend/src/ui/modals/ImportDestinationPicker.svelte` (Added, +289 -0)

**Reason:** Import from links. Chooses the drive and folder an import goes to; the choice is remembered.

**Changes:**
- Props: `choice: ImportDestinationChoice`, `driveId`, `drives`, `onSwitchDrive`, `onDone`, `onCancel`.
- State: `path`, `folders`, `status` (loading/ready/error), `recents`, `naming`, `newName`, `creating`, `folderError`, `switching`, `driveError`, plus an `epoch` counter that ignores stale listings.
- Effect: restarts browsing and reloads `recentImportDestinations(driveId)` when the drive changes.
- Functions: `recentLabel`, `changeDrive(next)` (calls `onSwitchDrive`, shows a refusal), `createFolder(event)` (calls `createImportDestinationFolder`, then opens it), `browse(next)` (lists folders via `listImportDestinationFolders`), `save()`.
- UI: "Choose where to save" heading, drive select, recent destinations group, back button and breadcrumbs, folder list with retry, New folder form, Back to import and Save buttons.

**Pros:**
- Stale responses are dropped by the epoch check.
- Recent folders make repeat imports quick.

**Cons / risks:**
- Repeats folder browsing logic that also exists in the Move and Copy to dialogs.

### `frontend/src/ui/modals/SourceCopyModal.svelte` (Modified, +228 -78)

**Reason:** Copy to (replaces Copy to My Drive). The dialog now picks any writable drive and folder, offers Keep / Encrypt / Decrypt, and hands progress to Activity. It also uses the local Escape marker from the "Escape closes only the top modal" fix.

**Changes:**
- Imports: adds `canStartCopy`, `copySelectionTraits`, `copyTargetsSourceFolder`, `selectCopyDestination`, `setCopyDecryptConfirmed`, `setCopyEncryption`, `copyEncryptionOptions`; drops `stopSourceCopy`.
- Removed: `anySaved`, `sharedCopy`, the `names` result labels, the per-file results list, the "saved without vault encryption" notice and the Stop button.
- New derived: `busy`, `encryptionOptions`, `intoItself`, `canStart`, `encryptionLabels`, `encryptionHints`.
- `pickDestination(driveId)`: new; resets the new-folder editor and selects the drive.
- UI: title "Copy to"; folder source row when copying a folder; "Destination drive" radio group (My Drive and shared drives, disabled with a reason when posting is not allowed); breadcrumb root shows the drive title; "A folder cannot be copied into itself." alert; "Encryption" radio group with per-option hints or disabled reasons; decrypt confirmation checkbox; "Copy started, follow it in Activity" state with Done / Open folder / View Activity; Start button.
- Folder name input: `data-modal-escape="local"` so Escape closes only the inline editor.
- Errors pass through `$desktopCopy`; new styles for drives, encryption options and the started state.

**Pros:**
- One dialog for every destination, with an explicit encryption choice and a confirmation for Decrypt.
- Long copies no longer block the dialog; Activity owns progress, cancel and retry.

**Cons / risks:**
- Large rewrite of a dialog that upstream also edits; conflict-prone.
- Behaviour change: results are no longer listed in the dialog.

### `frontend/src/ui/modals/UrlImportModal.svelte` (Added, +1099 -0)

**Reason:** Import from links. The main dialog: paste links, review them, choose formats, destination and encryption, then queue.

**Changes:**
- Props: `onCancel()`, `onConfirm(items: URLImportReviewItem[])`.
- State: link text `value`, `preflightResults` / `preflightPending`, `mediaChoices`, `archiveSelections` / `activeArchiveURL`, `choosingDestination`, `clipboardOffer`, `fileNote` / `fileError`, `duplicateIDs` / `pendingQueue` / `checkingDuplicates`, `renames` / `renamingID` / `renameDraft`, `playlistPicks` / `playlistLoading` / `playlistErrors`, `filter`, `linkHistory`, plus preflight session tracking (`activePreflightID`, `preflightGeneration`, `preflightQueue`).
- Preflight: `isCurrentPreflight`, `enqueuePreflight` (resolves links in groups via `resolveURLImports` and ignores results from a closed session), `statusLabel`.
- Media and playlists: `presetFor`, `choiceFor`, `setChoice` (format presets remembered), `togglePlaylistPick`, `loadMorePlaylist` (`listURLImportPlaylistPage`), `playlistCapacity`, `setPlaylistPicks`, `addPlaylistVideos`, `durationLabel`, `variantLabel`.
- Rename: `startRename`, `finishRename`, `renameKeydown` (renames are keyed by link so they stay on their row).
- Filters and history: `FILTER_KINDS`, `FILTER_SIZES`, `toggleFilterKind`, `filterSubject`, `refreshLinkHistory`, `addHistoryLink`, `clearHistory`, `forgetHistoryLink`.
- Archives: `archiveSelectionFor`, `setArchiveSelection`, `expandItem`, `expandedItems`, `confirmedItems`; opens `ArchiveImportPicker`.
- Input: `formKeydown`, `submit`, `appendURLs`, `offerClipboardLinks` / `useClipboardLinks` / `clipboardLabel` (clipboard links added only on request), `loadListFile` (text or CSV file of links), `removeItem` (releases staged payloads).
- Queue: `setEncryptChoice(encrypt)` (Encrypt only where `canEncryptUploadsTo` allows), `queue()` (duplicate check with `findImportDuplicates`; re-runs if rows or Encrypt changed during the check; goes ahead if the check fails), `resolveDuplicates('skip' | 'import' | 'back')`.
- Derived: `parsed`, `reviewItems`, `confirmed`, `queuedCount`, `filteredOut`, `archiveQueuedCount`, `activeArchive`, `ready`, `duplicateNames`, `driveOptions`.
- UI: ModalShell with the destination picker view, duplicate prompt, archive picker view and the "Review files" list.

**Pros:**
- One place for every link type, with per-row status and blocking of unsafe or oversized rows.
- Guards against stale preflight results and stale queues.

**Cons / risks:**
- Very large component (over 1000 lines); hard to review and maintain.
- Many async paths (preflight, playlists, duplicates) raise the chance of race bugs.

### `frontend/src/ui/modals/failed-upload-report-history.dom.test.ts` (Added, +57 -0)

**Reason:** Failed upload retry. Tests the saved desktop failure reports.

**Changes:**
- `keeps the source path for retry but redacts paths in saved messages`: the source path is kept; paths in the error text are redacted in storage.
- `removes saved reports from disk at a soft logout`: logout clears storage.

**Pros:**
- Checks the privacy-relevant behaviour directly.

**Cons / risks:**
- None notable.

### `frontend/src/ui/modals/failed-upload-report-history.ts` (Added, +334 -0)

**Reason:** Failed upload retry. Desktop failure reports survive a restart so Review failed files and Retry still work.

**Changes:**
- Constants: `MAX_SAVED_FAILED_UPLOAD_REPORTS = 20`, `SAVED_FAILED_UPLOAD_REPORT_MAX_AGE_MS` (7 days), internal caps for files, text, path and a 1.5 MB snapshot; `ERROR_LOCATION` regex for paths and links.
- Types: `SavedFailedUploadReport`, `SavedFailedUploadReports`; read-only store `savedFailedUploadReports`.
- `setSavedFailedUploadReportsAccount(accountId)`: loads the account's reports; zero detaches them.
- `saveFailedUploadReport(payload, now)`: compacts and stores a report.
- `updateSavedFailedUploadReport(activityId, paths, ...)`: updates or drops files after a retry; removes an empty report.
- `forgetSavedFailedUploadReport(activityId, accountId)`, `savedFailedUploadReportsAccount()`, `savedFailedUploadFileKey(path, importFile)`.
- `clearSavedFailedUploadReports()` (with Activity history), `forgetSavedFailedUploadReportsOnDisk()` (any logout), `clearAllSavedFailedUploadReports()` (explicit logout; stops later saves).
- `safeUploadError(value)`: redacts local paths and links in error text.
- Internal: `write`, `snapshot`, `storageKey`, `fresh`, `readReports`, `compactReport`, `savedReport`, `savedFailure`, `savedImportFile` and bounded field parsers.

**Pros:**
- Bounded size and age, per account, with redaction of saved error text.
- Defensive parsing of stored data; tolerates a webview that refuses storage.

**Cons / risks:**
- Stores local file paths in webview storage until logout or expiry.
- New persistence format to keep compatible (`v1` key prefix).

### `frontend/src/ui/modals/failed-uploads-store.test.ts` (Modified, +19 -5)

**Reason:** Failed upload retry. Matches the larger report limit and the new eviction order.

**Changes:**
- `reportsOf(count)` helper.
- `bounds retained source references and dismisses only the selected report`: now 22 reports against a limit of 20.
- `evicts a report whose retry already started before an untouched older one`: new.

**Pros:**
- Covers the eviction priority.

**Cons / risks:**
- None notable.

### `frontend/src/ui/modals/failed-uploads-store.ts` (Modified, +55 -4)

**Reason:** Failed upload retry. Adds Android folder retry sources, unconfirmed failures and saved report cleanup.

**Changes:**
- `AndroidRetryFile`, `AndroidRetrySource`: new types (document ids, relative paths, folder ids, pick tree number).
- `FailedUploadsPayload.android?`: new field; `importFiles` is no longer described as session-only.
- `isUnconfirmedUploadFailure(failure)`: new; non-retryable with code `outcome_unknown`.
- `MAX_FAILED_UPLOAD_REPORTS = 20` (was an inline 10).
- `setFailedUploadReportRetried(payload, retried)`: new; marks a report whose retry started.
- `rememberFailedUploadReport`: when full, evicts a retried report first and forgets evicted saved reports.
- `dismissFailedUploadReport`: also forgets the saved report.

**Pros:**
- Keeps untouched reports longer than ones already being retried.

**Cons / risks:**
- Twice as many in-memory reports can hold more source references.

### `frontend/src/ui/modals/failed-uploads.dom.test.ts` (Modified, +40 -1)

**Reason:** Failed upload retry. Tests the unconfirmed resend.

**Changes:**
- Mounts the modal with `onRetryUnconfirmed`.
- `uploads unconfirmed files again only after the duplicate warning is confirmed`: two clicks needed; normal retry not called.
- `offers no unconfirmed resend when every failure is safe or owned elsewhere`: button absent.
- `focuses the unconfirmed resend when Retry is disabled`.
- `focuses Close when no action can be taken`.

**Pros:**
- Covers the confirmation step and the focus rules.

**Cons / risks:**
- None notable.

### `frontend/src/ui/modals/modal-a11y.dom.test.ts` (Modified, +20 -0)

**Reason:** Bug fix "Escape closes only the top modal". Tests the local Escape marker.

**Changes:**
- `leaves Escape to a control that handles it locally`: Escape in a `data-modal-escape="local"` field runs only the local handler; Escape elsewhere closes the modal.

**Pros:**
- Locks in the opt-out behaviour.

**Cons / risks:**
- None notable.

### `frontend/src/ui/modals/modal-a11y.ts` (Modified, +3 -0)

**Reason:** Bug fix "Escape closes only the top modal". Inline editors inside a modal need to handle Escape without closing the dialog.

**Changes:**
- Escape handler: returns early when the event target is inside `[data-modal-escape="local"]`.

**Pros:**
- Small, opt-in change.

**Cons / risks:**
- A control marked local must handle Escape itself, or Escape does nothing there.

### `frontend/src/ui/modals/url-import-archive.dom.test.ts` (Added, +151 -0)

**Reason:** Import from links. Tests the Internet Archive picker inside the review.

**Changes:**
- `opens the item picker, applies folder/file selection and queues one item per file with its folder`.
- `requires listing collection members before anything can be queued`.

**Pros:**
- Exercises the picker through the real dialog.

**Cons / risks:**
- Relies on mocked archive metadata.

### `frontend/src/ui/modals/url-import-destination.dom.test.ts` (Added, +374 -0)

**Reason:** Import from links. Tests the destination picker, duplicate check and link sources.

**Changes:**
- `shows where the import goes without a Change button when Settings does not ask`.
- `browses the drive, saves the picked folder into the review and keeps the rows`.
- `leaves the destination unchanged when the picker is dismissed`.
- `offers a retry when folders cannot be listed`.
- `creates a folder where you are browsing and opens it`.
- `shows why a folder could not be created`.
- `offers recent folders of the drive as one-click choices`.
- `asks before queueing files that are already in the destination`.
- `can import duplicates anyway or go back to the list`.
- `queues without asking when the duplicate check cannot run`.
- `offers links from the clipboard and adds them only on request`.
- `loads links from a text or CSV file`.
- `switches drives from the picker and checks pending links again for the new drive`.
- `shows why a drive switch was refused and stays on the drive`.
- `reports a file without links`.

**Pros:**
- Broad coverage of user flows and failure paths.

**Cons / risks:**
- Long DOM test file; slower and sensitive to markup changes.

### `frontend/src/ui/modals/url-import-modal-store.ts` (Added, +44 -0)

**Reason:** Import from links. Holds the dialog's payload type and destination helpers.

**Changes:**
- `ImportDestinationEntry`, `ImportDestinationChoice`, `URLImportPayload` (destination, personal, preflightID, expectedChannelID, items, destinationChoice, parentID, encrypt): new types.
- `importDestinationParent(payload)`: the folder the import goes to.
- `importDestinationLabel(choice)`: "Drive / folder / sub-folder" label.
- `urlImportModal`: modal controller.

**Pros:**
- Small, typed contract between the module and the dialog.

**Cons / risks:**
- None notable.

### `frontend/src/ui/modals/url-import-modal.dom.test.ts` (Added, +571 -0)

**Reason:** Import from links. Tests the review list, preflight, media selection and the Encrypt checkbox.

**Changes:**
- `renders mixed staged and URL entries, appends new sources, removes entries, and confirms the remaining selection`.
- `keeps a rename on its link after an earlier row is removed`.
- `blocks Queue for unsafe and oversized preflight results`.
- `allows Queue for valid and unknown-size URL preflights only`.
- `preflights a newly pasted URL and blocks Queue until it is classified`.
- `preflights growing review lists in groups of at most four URLs`.
- `preflights a URL appended after the review has opened`.
- `ignores a resolver response after its review session closes`.
- `keeps unsupported-scheme URLs visible and prevents confirmation`.
- `releases a staged File source as soon as its review row is removed`.
- `releases a staged data URI as soon as its review row is removed`.
- `removes a staged File row from the modal payload before confirmation`.
- `cancels a pending review when the dashboard unmounts`.
- `hands Cancel to the caller without confirming any selected entries`.
- `lists every media item and queues one item per selected media with its chosen variant`.
- `blocks Queue when every media item of a platform URL is deselected`.
- `disables merged formats that need FFmpeg and defaults to an available one`.
- `explains missing helper tools and unavailable posts and keeps them out of the queue`.
- `starts checked from the Settings default for My Drive and confirms the batch unencrypted once unticked`.
- `starts unchecked when Settings does not encrypt and confirms the batch encrypted once ticked`.
- `keeps Encrypt off and disabled for a shared drive even when Settings encrypts by default`.

**Pros:**
- Covers safety gates (unsafe, oversized, unsupported links) and resource release.

**Cons / risks:**
- Large test surface to update when the dialog changes.

### `frontend/src/ui/mount/MountEncryptionSetting.svelte` (Added, +37 -0)

**Reason:** Mounted drive encryption setting. Settings > Mount shows the "Encrypt new files saved to the mounted drive" switch.

**Changes:**
- Prop `store?: MountEncryptionStore` (defaults to `mountEncryption`, injectable for tests).
- UI: `#mount-encrypt-new-files` `SwitchRow` with title and a description of the behaviour (no plaintext overwrite of encrypted files; applies at next mount), disabled while saving; error line with `role="alert"`.
- Styles: matches the inset of other Settings rows.

**Pros:**
- Explains the trade-off next to the switch.

**Cons / risks:**
- Title and description are literal English strings in the component.

### `frontend/src/ui/mount/MountLetterSetting.svelte` (Modified, +22 -5)

**Reason:** Settings > Mount polish shipped with the mounted drive encryption setting, so the drive letter select matches the other Settings controls.

**Changes:**
- Wraps the `<select>` in `.mount-letter-field` and adds a `ChevronDownIcon` overlay.
- CSS: native appearance removed, wider min width, stronger border and surface colour, padding for the chevron.

**Pros:**
- Consistent select styling across platforms.

**Cons / risks:**
- Custom select styling must be kept in step with theme tokens.

### `frontend/src/ui/mount/mount-encryption-store.test.ts` (Added, +43 -0)

**Reason:** Mounted drive encryption setting. Tests the store.

**Changes:**
- `stays hidden on phones without asking the backend`.
- `loads once and retries after a failed load`.
- `keeps the previous choice and reports why a save failed`.

**Pros:**
- Covers the platform gate, load caching and rollback on error.

**Cons / risks:**
- None notable.

### `frontend/src/ui/mount/mount-encryption-store.ts` (Added, +67 -0)

**Reason:** Mounted drive encryption setting. Loads and saves the preference through the backend.

**Changes:**
- `MountEncryptionApi` (`load`, `save`, `supported`), `MountEncryptionState` (`available`, `encrypt`, `saving`, `error`), `MountEncryptionStore` (`load`, `choose`): new types.
- `createMountEncryptionStore(api)`: new; `load()` asks once (not on phones) and clears the cache on failure; `choose(encrypt)` applies optimistically, then restores the previous value and sets a `safeMountError` message if the save fails.
- `mountEncryption`: default store using `getMountEncryptNewFiles` / `setMountEncryptNewFiles`.
- Default state: `encrypt: true` (on by default).

**Pros:**
- Injectable API makes it testable; failed saves do not leave the switch out of sync.

**Cons / risks:**
- Optimistic update briefly shows a value the backend may refuse.

### `frontend/src/ui/notifications/ActivityDetails.svelte` (Modified, +59 -10)

**Reason:** Copy to and Failed upload retry. Activity shows copy progress with Cancel and Retry, and offers Retry for failed browser, link and Internet Archive imports.

**Changes:**
- Imports: `importRetryDetails`, `retryImport`, `retryableImports`; copy actions `activeCopyActions`, `cancelCopyOperation`, `isCopyCancelable`, `isCopyRetryable`, `loadCopyJobs`, `retryCopyOperation`; `copyStageLabel`. Removes `activeCopyChecks` / `checkSourceCopy`.
- Import retry: `importRetry`, `importRetryInfo` derived; `confirmImportRetryFor` state; `onRetryImport(id)` asks once before retrying when files may be unconfirmed.
- Copy: `copyOp`, `copyDrive`, `copyPercent`, `copyBusy`, `copyRetryable`, `copyFailedJobs` derived; an effect loads copy jobs once for a retryable copy.
- UI: "Retry failed files" / "Retry failed links" / "Retry anyway" button (`data-testid="retry-failed-imports"`); duplicate note (`retry-unconfirmed-note`); "To retry, upload these files again." now also shown for failed batches with no retry; copy details with progress bar, Destination, Stage, Files, Copied, failed job messages, Cancel copy and Retry copy buttons.
- Entry kind `sourceCopy` renamed to `copy`.

**Pros:**
- Users can cancel and retry copies and imports from one place.
- Duplicate risk is explained before an unconfirmed retry.

**Cons / risks:**
- The detail view grows more branches per entry kind.

### `frontend/src/ui/notifications/ActivityView.svelte` (Modified, +9 -6)

**Reason:** Copy to. The Activity list reads copy operations instead of the old save results.

**Changes:**
- Imports `copyOperations`, `isCopyFinished`; drops `activeCopyChecks`, `sourceCopyActivity`.
- `activityEntries(...)` options: `copies` and `copyDriveTitle` replace `sourceCopies` / `checkingCopies`.
- Filter: removes the special case for pending copies under Needs attention.
- `canClear`: true when any copy is finished.
- `copyDriveTitle(driveId)`: new helper.
- `entryPercent(entry)`: returns copy progress for active copies.
- Copy icon shown for `kind === 'copy'`.

**Pros:**
- Copies use the same filters and progress display as other transfers.

**Cons / risks:**
- None notable beyond the model rename.

### `frontend/src/ui/notifications/ResumableUploadRow.svelte` (Modified, +3 -0)

**Reason:** Bug fix "Pause and Discard work again on an upload resumed with Check and retry" (desktop row).

**Changes:**
- State effect: resets `busy = false` when the job status changes.

**Pros:**
- Minimal fix.

**Cons / risks:**
- None notable.

### `frontend/src/ui/notifications/activity-model.test.ts` (Modified, +55 -1)

**Reason:** Copy to. Tests the copy entries in the Activity model.

**Changes:**
- `copyOp(overrides)` helper.
- `adds one entry per operation, keyed and summarized by its stage`.
- `files %o under %s` (table): stage to filter mapping, including done with failed files.
- `names the destination drive once a copy finishes cleanly`.
- `does not call a copy with canceled or unsent files copied`.
- `falls back to a file count when the operation has no root name`.
- `orders running copies ahead of finished ones`.

**Pros:**
- Locks in the "partly cancelled copies are not labelled copied" rule.

**Cons / risks:**
- None notable.

### `frontend/src/ui/notifications/activity-model.ts` (Modified, +52 -16)

**Reason:** Copy to. Activity entries model copy operations with stages.

**Changes:**
- `ActivityEntry`: `{kind:'sourceCopy', copy: SourceCopyResult}` replaced by `{kind:'copy', op: CopyOperation}`.
- `copyActivityFilter(op)`: new; maps stage to Queued / Active / Needs attention / History.
- `copyStageLabel(stage, desktopCopy)`: new; labels for queued, resolving, downloading, encrypting, decrypting, uploading, verifying, canceling, done, failed, canceled.
- `copySummary(op, driveTitle, desktopCopy)`: new; "Copied to {drive}" only for a clean finish, else stage, files, failed count and bytes while running.
- `activityEntries(...)`: options `copies`, `copyDriveTitle`; builds `copy:<id>` entries timed by finish or start.

**Pros:**
- Pure functions, easy to test and reuse on the phone row.

**Cons / risks:**
- Removes the old `sourceCopy` shape; any upstream code using it breaks.

### `frontend/src/ui/notifications/failed-upload-history.ts` (Modified, +4 -16)

**Reason:** Failed upload retry. Saved failure reports follow the same account switch and clear rules as the Activity history.

**Changes:**
- Account switch calls `setSavedFailedUploadReportsAccount`.
- `clearFailedUploadHistory()` also calls `clearSavedFailedUploadReports()`; `clearAllFailedUploadHistory()` also calls `clearAllSavedFailedUploadReports()`.
- `safeError` and `ERROR_LOCATION` moved out; now imported as `safeUploadError`.

**Pros:**
- One redaction function shared by both stores.

**Cons / risks:**
- Cross-dependency from notifications into the modals folder.

### `frontend/src/ui/notifications/upload-activity-store.ts` (Modified, +1 -1)

**Reason:** Failed upload retry. Updates the meaning of `restored`.

**Changes:**
- `UploadActivity.restored` comment: a restored batch can still retry through a saved desktop report.

**Pros:**
- Documentation matches behaviour.

**Cons / risks:**
- None notable.

### `frontend/src/ui/selection/SelectionBar.svelte` (Modified, +2 -2)

**Reason:** Copy to (replaces Copy to My Drive). Selection bar label follows the new action.

**Changes:**
- Copy button title, aria-label and label: "Copy to…" instead of "Copy to My Drive".

**Pros:**
- Matches the generalised dialog.

**Cons / risks:**
- Existing translations of "Copy to My Drive" are no longer used here.

### `frontend/src/ui/settings/CacheStoragePanel.svelte` (Added, +472 -0)

**Reason:** Cache location and memory guard. Settings > Storage shows cache usage, thumbnail limits, folder health, the large temporary files folder and diagnostics.

**Changes:**
- Constants: `CATEGORY_LABELS`, `CATEGORY_HINTS` for usage categories.
- State: `usage`, `usageError`, `busy`, `status`, `error`, `maintenance`, `health`, `staging`, `restartNeeded`.
- Derived: `visibleCategories`, `thumbnailChoices`, `ageChoices`.
- Functions: `message`, `categoryLabel`, `share` (bar width per category), `refreshUsage`, `refreshAll`, `run(label, task)` (single busy guard with status/error), `clear(category)`, `saveMaintenance(change, control)` and `restoreSavedChoice(...)` (puts the saved value back into the control when a save is refused), `runHealthCheck`, `chooseStaging`, `resetStaging`, `restart`, `copyDiagnostics`, `limitLabel`, `ageLabel`.
- UI: `#settings-cache-storage` with usage total and Refresh, low-space alert naming the folder, per-category usage with Clear, thumbnail size limit and age selects, clear-on-logout switch, folder health Test, temporary files folder with Change… and Use cache folder, restart prompt, Copy diagnostics, status and error lines.

**Pros:**
- Gives users visibility and control over disk use, including large temporary files.
- Refused changes revert in the UI instead of showing an unsaved value.

**Cons / risks:**
- Large panel with many backend calls; desktop only paths must stay guarded.
- Restart-dependent settings can confuse users if the restart is skipped.

### `frontend/src/ui/settings/PasswordResetPanel.svelte` (Added, +315 -0)

**Reason:** Temporary encryption password reset. Settings > Encryption offers a reset that sends a one-time code to Telegram Saved Messages.

**Changes:**
- State: `open`, `mode` (rewrap or `new_vault`), `codeSent`, `resendAt`, `now`, `busy`, `error`, `status`, `code`, `newPassword`, `confirmPassword`, `hint`, `confirmWord`, a resend `ticker` and a `generation` counter.
- Derived: `newVault`, `secondsLeft` (`resendSecondsLeft`), `problem` (`passwordResetFormProblem`), `mismatch`.
- Functions: `startTicker`, `stopTicker`, `clearForm`, `openPanel()` (loads the mode), `closePanel()`, `sendCode()` (handles rate limits and the resend countdown), `submit()`.
- UI: `#password-reset-open` link; panel with "Reset password" heading, data-loss warning for a locked vault (`#password-reset-data-loss`), Send code button, code / new password / confirm / hint inputs shown after the code is sent, RESET confirmation field for a new vault, error line, Cancel and submit buttons.

**Pros:**
- Clear separation between re-wrapping (files kept) and a new vault (old files unreadable), with a typed RESET for the destructive path.
- Stale responses are ignored through the generation counter.

**Cons / risks:**
- The code only proves control of the Telegram session; it adds no cryptographic protection, which users may misread.
- A new vault makes earlier encrypted files unreadable without the old password.

### `frontend/src/ui/settings/SettingsWindow.svelte` (Modified, +528 -5)

**Reason:** Several features surface in Settings: Import from links and Encrypt new uploads and imports by default (new Imports section), Cache location and memory guard (new Storage section), Mounted drive encryption setting (Mount section) and Temporary encryption password reset (Encryption section).

**Changes:**
- Sections: adds `imports` (link icon) and `storage` (folder-cog icon); Mount now shows when either the drive letter or the encryption setting is available; Storage always shows; Storage keeps the selected locale.
- Imports section: "Dropped, pasted and typed links" mode select, "Encrypt new uploads and imports by default" switch (explains shared drives), "Choose where imports are saved", "Start at the last folder used", "Unpack downloaded archives", "Embed subtitles and cover art", "Remember where imports came from", "Keep unfinished imports", "Downloads at once" and "Import download speed" selects.
- Encryption section: embeds `<PasswordResetPanel />`. Mount section: embeds `<MountEncryptionSetting />`; open loads `mountEncryption.load()`.
- Storage section state: `cacheLocation`, `cacheLocationIssue`, `cacheLocationError`, `cacheLocationStatus` (+ translated text), `cacheLocationBusy`, `cacheLocationWarning`, `cacheLocationChanged`, `cacheThumbnailCopy`, `memoryLimit`, `memoryLimitMode`, `memoryLimitCustomMiB`, `memoryLimitBusy`, `memoryLimitError`, `memoryLimitStatus`; derived `memoryPresetEnabled` (disables presets above the device Max, separate mobile targets).
- Functions: `refreshCacheLocation()` (location and startup issue, restart hint when `pending_restart`), `refreshMemoryLimit()`, `refreshStorageSettings()` (runs when Storage becomes visible), `saveMemoryLimit()` (validates the custom MiB range), `changeCacheLocation()`, `resetCacheLocation()` (keeps the restart hint unless the backend says none is needed), `copyThumbnailsToNewLocation()`, `restartForCacheLocation()`, `revealCacheLocation()`.
- Storage UI: unavailable folder alert, Cache location path with Change / Choose again / Use default location / Open folder, space warning, copy thumbnails and restart actions, Memory limit profile select with custom limit and effective limit, then `<CacheStoragePanel />`.

**Pros:**
- New preferences are grouped where users expect them.
- Cache move flow is explicit about restarts and keeps working when the chosen volume is missing.

**Cons / risks:**
- The file grows by over 500 lines; high conflict risk with upstream Settings edits.
- Several Imports labels are literal English strings rather than translated keys.

### `frontend/src/ui/settings/password-reset-panel.dom.test.ts` (Added, +220 -0)

**Reason:** Temporary encryption password reset. Tests the panel.

**Changes:**
- `shows the code entry only after a code was sent`.
- `surfaces a rate limit and keeps the code entry hidden`.
- `resets an unlocked vault with the normalized code and closes the panel`.
- `requires typing RESET before a locked vault can be replaced`.
- `does not submit a short password`.

**Pros:**
- Covers the destructive-path guard and input validation.

**Cons / risks:**
- None notable.

### `frontend/src/ui/settings/settings-store.ts` (Modified, +1 -1)

**Reason:** Import from links and Cache location. Adds the two new Settings sections.

**Changes:**
- `SettingsSection`: adds `'imports'` and `'storage'`.

**Pros:**
- Type-checked section ids (used by `openSettings('storage')`).

**Cons / risks:**
- None notable.

### `frontend/src/ui/settings/settings-window.dom.test.ts` (Modified, +592 -0)

**Reason:** Tests the new Imports, Mount and Storage settings.

**Changes:**
- `defaults dropped and pasted links to Import immediately and persists Review across remounts`.
- `toggles encrypting new uploads and imports by default and explains shared drives`.
- `re-hydrates the dropped and pasted mode after a fresh module load`.
- `turns off encryption for new files saved to the mounted drive`.
- `keeps cache recovery available when the selected volume is unavailable`.
- `keeps cache reset available when the selected volume becomes unavailable after startup`.
- `hides Use default when the operating-system default location is active`.
- `offers a restart on open when a saved cache folder is not active yet`.
- `calls Change, Use default and Open folder and shows inline restart status`.
- `drops the restart hint when Use default returns to the default folder in use`.
- `saves a memory profile and reports the effective limit`.
- `disables desktop presets whose targets exceed the device Max`.
- `uses mobile preset targets when checking Max`.
- `shows the memory setting on mobile while keeping desktop cache controls hidden`.
- `explains current-process application and background-service restart behavior`.
- `disables Custom when physical RAM detection is unavailable and explains the native-memory boundary`.
- `shows cache usage by category and clears thumbnails`.
- `saves the thumbnail limit and runs the folder health check`.
- `shows the saved cache settings again when saving fails`.
- `chooses a temporary files folder and offers a restart`.
- `offers Choose again, copies thumbnails and restarts after changing the cache folder`.
- `copies storage diagnostics to the clipboard`.

**Pros:**
- Broad coverage of the storage and memory flows, including failure and mobile paths.

**Cons / risks:**
- Large mock setup; brittle to markup and id changes.

### `frontend/src/ui/updates/UpdatesPanel.svelte` (Modified, +8 -1)

**Reason:** Settings layout polish alongside the new sections, so the embedded Updates panel uses the same framed group style.

**Changes:**
- CSS: `.updates-panel.is-embedded` now full width with border, radius and surface background.

**Pros:**
- Consistent look across Settings sections.

**Cons / risks:**
- None notable.

### `frontend/src/ui/viewers/FileViewerModal.svelte` (Modified, +20 -0)

**Reason:** Cache location and memory guard. When an image is opened as a reduced preview to stay within the memory budget, the viewer says so.

**Changes:**
- UI: "Resized preview" status note over the image when `$fileViewerState.imagePreview` is set and the image loaded.
- CSS: `.source-image-preview-note` overlay.

**Pros:**
- Users know they are not seeing the full-resolution image.

**Cons / risks:**
- None notable.

### `frontend/src/ui/viewers/file-viewer-store.ts` (Modified, +2 -0)

**Reason:** Cache location and memory guard. Carries the preview flag to the viewer.

**Changes:**
- `FileViewerState.imagePreview?: boolean`, default `false`.

**Pros:**
- Optional field; existing callers unaffected.

**Cons / risks:**
- None notable.

### `frontend/src/ui/viewers/text-viewer.dom.test.ts` (Modified, +17 -0)

**Reason:** Bug fix "Stricter link handling in the text viewer". Tests link filtering.

**Changes:**
- `keeps links on allowed schemes and drops ones that name another host without a scheme`: https, root-relative and parent-relative links stay; a `//host` link loses its href.

**Pros:**
- Directly checks the tightened rule.

**Cons / risks:**
- None notable.

### `frontend/src/ui/viewers/text-viewer.ts` (Modified, +4 -0)

**Reason:** Bug fix "Stricter link handling in the text viewer" (upstream code). Links in rendered Markdown must not leave the app through scheme-relative URLs.

**Changes:**
- Link sanitizer: after removing tabs and newlines and normalising backslashes, a link starting with `//` is dropped.

**Pros:**
- Closes a link form that browsers treat as another host.

**Cons / risks:**
- A legitimate scheme-relative link in a document no longer renders as a link.

### `docs/architecture/README.md` (Modified, +1 -0)

**Reason:** Cache location and memory guard. Links the new cache storage document from the architecture index.

**Changes:**
- Index table: new row "Cache roots, removable-volume identity and fail-closed cache operations" pointing to `cache-storage.md`.

**Pros:**
- New document is discoverable.

**Cons / risks:**
- None notable.

### `docs/architecture/cache-storage.md` (Added, +402 -0)

**Reason:** Cache location and memory guard. Describes how the selectable cache root works and why its operations are fail-closed.

**Changes:**
- Sections: Scope and ownership; Selecting a location; Detecting a missing or replaced volume; Windows profile and process boundary; Platform and RAM behavior; Tests; Deferred cleanup when a cache volume is offline; Housekeeping in Settings > Storage; Large temporary files folder; Portable mode; `tdrive cache`.

**Pros:**
- Records the safety rules (pinned root, volume checks, refusing folders with foreign files) for future maintainers.

**Cons / risks:**
- Long document that must be kept in step with `backend/datadir` behaviour.

### `docs/architecture/desktop-updates.md` (Modified, +20 -7)

**Reason:** Cache location and memory guard. Update payloads live in the selectable (possibly removable) cache, so the install step was changed and documented.

**Changes:**
- Flow diagram: "Open payload from validated cache root", "Copy and rehash exact bytes beside install target", installer receives a private staged file.
- Text: describes `stageVerifiedPayloadFromCache`, removal of the staged file, and that a temporarily unavailable cache keeps the payload in `ready` for retry.
- State diagram: `ready --> installing` stages and reverifies; `installing --> ready` also on unavailable cache or staging; `installing --> available` on integrity failure.

**Pros:**
- Explains how a volume change after staging cannot swap the installer bytes.

**Cons / risks:**
- None notable.

### `docs/architecture/encryption.md` (Modified, +82 -0)

**Reason:** Copy to, Encrypt new uploads and imports by default, Mounted drive encryption setting, Shared drive encryption hook, Temporary encryption password reset and the memory guard all change encryption behaviour.

**Changes:**
- New section "Copying between drives": Keep / Encrypt / Decrypt table, destination rules, `SharedDriveEncryption` hook (nil by default, `ErrSharedDriveEncryptionUnavailable`) and the frontend `sharedDriveEncryptionAvailable` flag.
- New section "Uploads and imports": Settings > Imports default, per-batch Encrypt checkbox, backend guard for shared drives, vault password asked before queueing; link to the mounted drive setting.
- New section "Temporary password reset with a Saved Messages code": six-digit code, 10 minute expiry, HMAC in memory, 60 second resend limit, five attempts; `rewrap` and `new_vault` modes table; archived configs.
- Random-access reader paragraph: per-`ReadAt` chunk reservation against the process memory budget.

**Pros:**
- States plainly that the reset code adds no cryptographic protection.

**Cons / risks:**
- Documents a temporary flow that is planned to be replaced, so it will need rewriting.

### `docs/architecture/media-streaming.md` (Modified, +32 -6)

**Reason:** Cache location and memory guard. Media temporary files moved under the selected cache root, and cached blocks are charged to the memory budget.

**Changes:**
- Thumbnails: unprotected generated thumbnails use private session workspaces under the TDrive cache root, not the OS temporary directory.
- New paragraph: cached blocks are charged to the process budget; least recently used blocks are dropped when an image open, HLS segment or waiting transfer needs room (`memorylimit/reclaim.go`).
- Encrypted-video frames: 0700 workspaces under the cache root, created only after validation; 24 hour sweep; fail instead of spilling to system temp.
- New paragraphs: video poster extraction reserves decode memory; the Windows seek-preview overlay caps and validates its frame input (24 MP / 2048 px limits).

**Pros:**
- Explains why plaintext frames never land in system temp.

**Cons / risks:**
- None notable.

### `docs/architecture/runtime-and-platforms.md` (Modified, +8 -0)

**Reason:** Cache location and memory guard. Describes startup when the configured cache volume is missing.

**Changes:**
- New paragraph: the selected root loads before cache-backed services; when unavailable, cleanup is skipped, thumbnail disk access fails closed and the updater stays disabled until restart; database failures are not covered by this exception.

**Pros:**
- Clarifies partial availability behaviour.

**Cons / risks:**
- None notable.

### `docs/architecture/storage-and-sync.md` (Modified, +45 -32)

**Reason:** Copy to (replaces Copy to My Drive). The copy section is rewritten for any destination drive with an encryption choice.

**Changes:**
- Section "Copying files into My Drive" replaced by "Copying files between drives": destinations, folder picker, background start, Activity progress, app bindings (`ListCopyDestinations`, `ListCopyFolders`, `CreateCopyFolder`, `StartCopy`, `ListCopies`, `GetCopyOperation`, `CancelCopy`, `RetryCopy`), stranded operations reported as failed or canceled so Retry is offered.
- Keep / Encrypt / Decrypt summary with a link to the encryption doc.
- Receipts are now scoped to account, destination drive and operation; reusing an operation id resumes a folder copy; public Telegram post imports still use the older source-copy call.

**Pros:**
- Matches the new behaviour and lists the binding surface.

**Cons / risks:**
- Removes the description of the old Save to My Drive flow that upstream still has.

### `docs/architecture/transfers-and-mounts.md` (Modified, +389 -12)

**Reason:** Import from links, Failed upload retry, Mounted drive encryption setting, and Cache location and memory guard all change transfers and mounted writes.

**Changes:**
- "Failed files" paragraph: failure codes and `retryable`; Retry failed files versus Upload unconfirmed files again.
- Archive extraction: private 0700 workspace under the cache root, fails before sending if the cache is unavailable.
- Activity: saved desktop failed-file reports (20 reports, 7 days, per account, cleared with history and on logout); phone picker copies kept for retry.
- New subsections: "URL import review and preflight", "Platform URLs, helper tools and acquisition owners", "Internet Archive items, folders and collections", "Playlists, prefetch, speed limits and checksums", "More sources, the CLI and optional extras", "Hardening and tests".
- Mounted write transaction: Encrypt new files saved to the mounted drive (`mount-preferences.json`, `Session.encryptsPut`, `Session.Move` refusal, `Session.rememberVacatedEncrypted` one-minute window, known plaintext cases).
- WebDAV resume store: workspace under the cache root through a pinned handle; fail-closed startup.
- New section "Transfer working-set admission": buffer reservations and `Reserve` / `SetLimit` waiting rules.

**Pros:**
- Documents edge cases (editor save patterns, unconfirmed sends) that are easy to break later.

**Cons / risks:**
- Large additions to an upstream document; likely merge conflicts.

### Screenshots: `docs/screenshots/pr-217/*` (Added: 65 PNG files and `INDEX.md`)

**Reason:** Screenshots feature. Visual reference of every page touched by the fork, captured from the Wails mock by `frontend/e2e/screenshots/pages.capture.ts` with `frontend/playwright.screenshots.config.ts` (desktop 1440x900, phone Android shell 390x844).

**Changes:**

| File | Page shown |
| --- | --- |
| `INDEX.md` (Added, +51 -0) | Index table of all pages with links and what to check in each |
| `01-sign-in-desktop.png` | Sign-in (phone number), desktop |
| `01-sign-in-phone.png` | Sign-in (phone number), phone |
| `02-my-drive-desktop.png` | My Drive file list, desktop |
| `02-my-drive-phone.png` | My Drive file list, phone |
| `03-folder-desktop.png` | Inside a folder, desktop |
| `03-folder-phone.png` | Inside a folder, phone |
| `04-shared-drive-desktop.png` | Shared drive, desktop |
| `04-shared-drive-phone.png` | Shared drive, phone |
| `05-file-copy-to-entry-desktop.png` | File context menu with "Copy to…", desktop |
| `05-file-copy-to-entry-phone.png` | Selection bar with "Copy to…", phone |
| `06-folder-copy-to-entry-desktop.png` | Folder menu with "Copy to…", desktop |
| `06-folder-copy-to-entry-phone.png` | Folder menu with "Copy to…", phone |
| `07-copy-dialog-drives-desktop.png` | Copy to dialog: drive list, desktop |
| `07-copy-dialog-drives-phone.png` | Copy to dialog: drive list, phone |
| `08-copy-dialog-folder-picker-desktop.png` | Copy to dialog: folder picker, desktop |
| `08-copy-dialog-folder-picker-phone.png` | Copy to dialog: folder picker, phone |
| `09-copy-encrypt-disabled-shared-desktop.png` | Encrypt disabled for a shared drive, desktop |
| `09-copy-encrypt-disabled-shared-phone.png` | Encrypt disabled for a shared drive, phone |
| `10-copy-decrypt-confirm-desktop.png` | Decrypt confirmation, desktop |
| `10-copy-decrypt-confirm-phone.png` | Decrypt confirmation, phone |
| `11-copy-started-desktop.png` | "Copy started" state, desktop |
| `11-copy-started-phone.png` | "Copy started" state, phone |
| `12-activity-copy-running-desktop.png` | Activity: running copy, desktop |
| `12-activity-copy-running-phone.png` | Activity: running copy, phone |
| `13-activity-copy-details-desktop.png` | Activity: copy details with Cancel, desktop |
| `13-activity-copy-details-phone.png` | Activity: copy details with Cancel, phone |
| `14-activity-copy-failed-desktop.png` | Activity: failed copy with Retry, desktop |
| `14-activity-copy-failed-phone.png` | Activity: failed copy with Retry, phone |
| `15-media-gallery-desktop.png` | Media gallery timeline, desktop |
| `15-media-gallery-phone.png` | Media gallery timeline, phone |
| `16-albums-desktop.png` | Albums, desktop |
| `16-albums-phone.png` | Albums, phone |
| `17-preview-desktop.png` | Preview / lightbox, desktop |
| `17-preview-phone.png` | Preview / lightbox, phone |
| `18-trash-desktop.png` | Trash, desktop |
| `18-trash-phone.png` | Trash, phone |
| `19-settings-account-desktop.png` | Settings: Account |
| `20-settings-imports-desktop.png` | Settings: Imports |
| `21-settings-appearance-desktop.png` | Settings: Appearance |
| `22-settings-language-desktop.png` | Settings: Language |
| `23-settings-backup-desktop.png` | Settings: Photo backup |
| `24-settings-encryption-desktop.png` | Settings: Encryption (vault) |
| `25-settings-mount-desktop.png` | Settings: Mount (encryption switch) |
| `26-settings-updates-desktop.png` | Settings: Updates |
| `27-settings-storage-desktop.png` | Settings: Storage / cache location |
| `28-account-phone.png` | Phone Account page |
| `29-account-appearance-phone.png` | Phone Appearance settings |
| `30-account-backup-phone.png` | Phone Photo and video backup settings |
| `31-account-encryption-phone.png` | Phone Encryption (vault) settings |
| `32-url-import-desktop.png` | Import from URL dialog |
| `33-url-import-encrypt-desktop.png` | URL import review with the Encrypt choice |
| `34-encryption-reset-new-vault-desktop.png` | Forgot password: code sent, vault locked (new vault) |
| `35-encryption-reset-rewrap-desktop.png` | Forgot password: vault unlocked (files kept) |
| `36-telegram-channel-desktop.png` | Telegram source (channel) view, desktop |
| `36-telegram-channel-phone.png` | Telegram source (channel) view, phone |
| `37-upload-queue-desktop.png` | Upload queue in Activity, desktop |
| `37-upload-queue-phone.png` | Upload queue in Transfers, phone |
| `38-join-drive-desktop.png` | Join shared drive dialog, desktop |
| `38-join-drive-phone.png` | Join shared drive dialog, phone |
| `39-create-drive-desktop.png` | Create shared drive dialog, desktop |
| `39-create-drive-phone.png` | Create shared drive dialog, phone |
| `40-search-desktop.png` | Search results |
| `41-tab-transfers-phone.png` | Phone tab bar: Transfers (empty state) |
| `42-drive-switcher-phone.png` | Phone drive switcher |
| `43-upload-menu-phone.png` | Phone FAB upload menu (files, folder, URL, new folder) |

**Pros:**
- Reviewers can check every changed page without running the app.
- Reproducible from the capture script against mock data.

**Cons / risks:**
- Adds many binary files to the repository; they go stale as the UI changes and need recapturing.
- Upstream may not want generated images in the main tree.


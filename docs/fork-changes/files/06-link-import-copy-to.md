# Link import and Copy to (backend/services/file)

This area holds the backend for two fork features. The `url_*.go` and `data_url_download.go` files implement Import from links: link preflight, direct, yt-dlp, aria2c, Internet Archive, cloud share and playlist downloads, all staged in private workspaces under the large temporary files folder and bounded by per-file, per-batch and free-space limits behind an egress proxy. The `source_copy*.go` and `shared_*.go` files implement Copy to, which copies files and folders into My Drive or a writable shared drive with Keep, Encrypt or Decrypt transforms, cancel, retry and progress events. All link import files are new; the Copy to files extend the upstream "Copy to My Drive" code.

### `backend/services/file/data_url_download.go` (Added, +285 -0)

**Reason:** Import from links. Browser-dropped images and videos can arrive as `data:` URLs, so the link importer needs a way to stage them like any other link, under the same caps and batch accounting.

**Changes:**
- `URLDataURIMaxBytes` (32 MiB): new constant, decoded size cap for a data URL.
- `ErrURLDataURIInvalid`, `ErrURLDataURITooLarge`: new errors for unsupported or oversized data URLs.
- `percentDataURIReader` and its `Read(buffer)`: new streaming decoder for percent-encoded (non-base64) data URLs.
- `dataURIHex(value)`: new helper that decodes one hex digit.
- `dataURIReader(raw)`: new; parses the `data:` header, accepts only image/video media types and returns a base64 or percent decoder.
- `dataURIFileExtension(mediaType)`, `dataURIDisplayName(mediaType)`: new; derive a file extension and a generated display name from the media type.
- `(*URLDownloader).DownloadDataURI(ctx, rawDataURI, stagingDir, progress)`: new; decodes incrementally into a private staging file, charges each bounded write to the batch budget and removes the partial file on failure.

**Pros:**
- Streaming decode keeps memory flat regardless of payload size.
- Uses the same batch budget and staging rules as normal link downloads.

**Cons / risks:**
- The renderer-provided media type is only a hint; the generated name may not match the real content.
- Adds a separate decode path to maintain alongside HTTP downloads.

### `backend/services/file/data_url_download_test.go` (Added, +123 -0)

**Reason:** Import from links. Tests for the data URL staging path.

**Changes:**
- `TestURLDownloaderStagesDataImageWithGeneratedNameAndBatchAccounting`: a base64 image is staged with a generated name and charged to the batch.
- `TestURLDownloaderDecodesPercentEncodedVideoDataURL`: a percent-encoded video data URL decodes to the right bytes.
- `TestURLDownloaderRejectsInvalidAndOversizedDataURIs`: invalid media types, malformed payloads and payloads over the cap are refused.
- `TestURLDownloaderRemovesPartialDataURIWhenBatchBudgetRejectsChunk`: a batch budget refusal mid-decode removes the partial file.

**Pros:**
- Covers the cap, the budget and cleanup on failure.

**Cons / risks:**
- None notable.

### `backend/services/file/url_acquire.go` (Added, +803 -0)

**Reason:** Import from links. This is the acquisition layer that turns a reviewed link into a staged file: re-resolving media pages, running yt-dlp or aria2c under a watchdog, and resuming dropped direct downloads.

**Changes:**
- `URLImportStageResolving`, `URLImportStageAcquiring`, `URLImportStageProcessing`: new progress stage names.
- Constants `urlAria2cMinBytes` (64 MiB), `urlResumeMaxAttempts`, `urlResumeMaxRestarts`, `urlToolWatchInterval`, `urlToolStallTimeout` (10 minutes): new tuning values.
- `ErrURLSourceChanged`: new error when a file changes on the server during download.
- `(*URLDownloader).AcquireMedia(ctx, pageURL, mediaID, variantID, stagingDir, progress, stage)`: new; resolves the page again so signed URLs are fresh, picks the media item and variant and stages it.
- `mediaFileName(item, variant, fallback)`: new; safe display name from the media name plus the staged extension.
- `makePrivateTempDir`, `removeAllQuiet`, `directorySize`: new filesystem helpers.
- `stagingWatchdog` with `touch`, `stalled`, `check`, `run`: new; enforces the byte cap, cache headroom and batch budget on a folder an external tool writes, reports progress and cancels the tool after a ten-minute stall.
- `ytdlpPostprocessTemp(name)`: new; recognises yt-dlp's `payload.temp.<ext>` merge files so they are not counted twice against limits.
- `ytdlpProgressPattern`, `parseToolInt`: new; parse yt-dlp progress lines.
- `(*URLDownloader).downloadWithYTDLP(...)`: new; runs yt-dlp with the chosen format, subtitles and container extras.
- `mediaExtrasContainer(container)`, `findYTDLPOutput(stageDir)`, `rejectHTMLPayload(path)`: new helpers for container choice, output discovery and refusing HTML error pages.
- `urlResumeValidator`, `resumeValidatorFor`, `ifRange`, `errURLResumeRestart`, `resumeRequest`, `parseContentRange`, `transientReadError`: new; resume a dropped direct download only against the same representation (strong ETag or Last-Modified plus byte ranges), otherwise restart from zero.
- `(*URLDownloader).aria2Eligible(...)`, `aria2ProgressPattern`, `parseAria2Size`, `aria2HeaderValue`, `(*URLDownloader).downloadWithAria2c(...)`: new; hand large range-capable downloads to aria2c with a private conf file and a TDrive-chosen output name.

**Pros:**
- Downloads end only on lack of progress, not a set wall-clock limit, which suits slow large files.
- Resume is guarded by validators, so a changed file is never stitched together.

**Cons / risks:**
- Large file with several external tool integrations; tool output formats can change between versions.
- Polling watchdog adds periodic directory scans during long tool runs.

### `backend/services/file/url_acquire_test.go` (Added, +294 -0)

**Reason:** Import from links. Tests for resume, tool output handling and the watchdog.

**Changes:**
- `resumableTestServer`: new helper server with a strong ETag and byte ranges that cuts the first response.
- `TestURLDownloaderResumesDroppedConnectionWithValidator`: a dropped body resumes with a ranged request.
- `TestURLDownloaderRestartsWhenSourceChangesDuringResume`: a changed representation restarts from zero.
- `TestURLDownloaderDoesNotResumeWithoutValidator`: no resume without ETag or Last-Modified.
- `TestParseContentRange`: Content-Range parsing.
- `TestResumeValidatorRequiresRangesAndStrongIdentity`: weak ETags or missing Accept-Ranges disable resume.
- `TestMediaFileNameUsesMediaNameAndStagedExtension`: display name building.
- `TestFindYTDLPOutputIgnoresPartialFiles`: `.part` files are not taken as output.
- `TestAcquireMediaRejectsUnavailableMergeWithoutFFmpeg`: a merge format is refused when FFmpeg is missing.
- `TestURLDownloaderRestartDoesNotDoubleChargeBatchBudget`: a restart does not charge the batch twice.
- `TestYTDLPWatchdogIgnoresPostprocessTempFile`: yt-dlp temp merge files are not counted.
- `TestStagingWatchdogStallOnlyWithoutProgress`: stall is reported only when size and output stay unchanged.

**Pros:**
- Exercises resume edge cases with a real HTTP test server.

**Cons / risks:**
- Timing-based watchdog tests can be sensitive on slow CI machines.

### `backend/services/file/url_archive.go` (Added, +865 -0)

**Reason:** Import from links. Adds Internet Archive items and collections, including the reviewable listing used by the archive picker and checksum-verified acquisition.

**Changes:**
- Constants: `URLImportArchiveKindItem/Collection`, `URLImportArchiveGroup*` (original, derivative, metadata, unclassified), `URLImportArchiveMaxEntries` (5000), `URLImportArchiveMaxMembers` (200), plus private limits for page size, timeouts, cache TTL, path length/depth and response sizes.
- `ErrURLArchiveChanged`, `ErrURLArchiveChecksum`: new errors.
- `URLImportArchive`, `URLImportArchiveEntry`, `URLImportArchiveMember`: new exported types for the listing (entries for items, members for collections).
- `archiveURLClass`, `archiveURLKind(u)`: new; recognise archive.org item, download and file URLs; direct ia* hosts keep the normal flow.
- `validArchiveIdentifier`, `normalizeArchivePath`, `archiveDownloadURL`, `archiveBase`: new; validate identifiers and untrusted item paths and build escaped download URLs.
- `archiveManifest`, `archiveManifestFile`, `archiveJSONText`, `archiveJSONBool`, `archiveSize`, `boundedArchiveText`, `parseArchiveMetadata`: new; tolerant metadata parsing that never invents sizes or checksums.
- `archiveAuxiliaryFormats`, `archiveEntryGroup`, `buildArchiveListing`, `archiveFoldKey`, `archiveFolderKeyFor`, `archiveManifestVersion`: new; classify files, build collision-free display paths (case-insensitive folder folding so one root folder in different cases imports as one) and a manifest version.
- `fetchArchiveJSON`, `fetchArchiveManifest`, `archiveManifestCache`, `archiveCachedManifest`, `cachedArchiveManifest`: new; bounded fetches and a short-lived manifest cache for multi-file imports.
- `ResolveArchive(ctx, identifier, subpath)`, `ResolveArchiveItem(ctx, identifier)`, `archiveListingHasPath`, `resolveArchiveCollection`, `resolveArchivePreflight`, `archiveKnownTotal`: new; list items and collections (paged, capped, no recursion) and feed the preflight result.
- `AcquireArchiveFile(ctx, identifier, entryPath, expectedSize, expectedMD5, stagingDir, ...)`: new; re-reads the manifest, refuses changed entries and verifies the MD5 after download.
  `gdrive:<folder id>` identifiers go to `AcquireDriveFolderFile` instead (Google Drive folders share the picker).
- `fileMD5(name)`: new helper.

**Pros:**
- Strict path normalisation and bounded responses protect the destination tree.
- Checksum and manifest re-checks prevent importing a different file than reviewed.

**Cons / risks:**
- Depends on archive.org metadata and advanced-search API shapes.
- Global manifest cache is process-wide state that tests must reset.

### `backend/services/file/url_drive_folder.go` (Added)

**Reason:** Import from links. Public Google Drive folder links open the archive file picker, including subfolders.

**Changes:**
- `URLImportDriveFolderPrefix` ("gdrive:"), `driveFolderIdentifier`, `URLImportArchiveSourceURL(identifier, entryPath)`: new; tag Drive folder listings so the shared archive calls can route them, and label Activity entries with the Drive file link.
- `parseDriveFolderPage`, `fetchDriveFolderPage`: new; read Drive's public embedded folder view (`/embeddedfolderview?id=`) without an account or API key. Files, subfolders and Google Docs/Sheets/Slides/Drawings (exported as DOCX/XLSX/PPTX/PDF) are listed; forms, sites and other items are counted as skipped.
- `walkDriveFolder`, `buildDriveFolderListing`: new; breadth-first walk (at most 1000 files, 60 folder pages, 10 levels, cycle-safe) into a collision-free `URLImportArchive` (duplicate names become "name (2).ext"). Subfolders that are not shared are skipped and counted.
- `ResolveDriveFolder`, `resolveDriveFolderPreflight`: new; preflight returns state `archive` with platform `gdrive`, or `unavailable` with a sharing hint for private or missing folders.
- `cachedDriveFolder`, `AcquireDriveFolderFile`: new; re-list the folder (2-minute cache), refuse files no longer in it, then download through the ordinary Drive file path (`Download`, virus-scan confirmation included).

**Pros:**
- No new UI: the Internet Archive picker, folder creation and batch limits are reused.
- A file is only downloaded if the folder still lists it.

**Cons / risks:**
- Depends on the HTML of Drive's embedded folder view; a layout change makes folders show as unavailable.
- Drive does not list sizes there, so sizes are only known when each file downloads.

### `backend/services/file/url_media_x_backups.go` (Added)

**Reason:** Import from links. Settings switch for the third-party X backups.

**Changes:**
- `SetURLImportXBackups(enabled)`, `URLImportXBackupsEnabled()`: new; process-wide switch (on by default). When off, `ResolvePlatform` skips FixTweet and vxTwitter; X syndication and yt-dlp still run. Bound as `App.SetURLImportXBackups` and set from Settings > "Use backup services for X posts".

**Pros:**
- Users who do not want third-party lookups can turn them off.

**Cons / risks:**
- With the backups off, photo-only X posts fail again when X refuses syndication.

### `backend/services/file/url_archive_test.go` (Added, +345 -0)

**Reason:** Import from links. Tests for Internet Archive parsing, listing and acquisition.

**Changes:**
- `resetArchiveManifestCache`, `archiveTestServer`, `newArchiveTestServer`, `md5Hex`: new test helpers.
- `TestArchiveURLKindRecognizesItemsAndRejectsTraversal`: URL classification and refusal of traversal paths.
- `TestNormalizeArchivePathRejectsUnsafePaths`: absolute, dot, backslash and control-character paths are refused.
- `TestBuildArchiveListingClassifiesAndResolvesCollisions`: grouping and unique display paths.
- `TestParseArchiveMetadataToleratesOddFieldTypes`: string, number and array field forms.
- `TestResolveArchiveItemPreflightListsManifestAndPreselection`: item preflight with a preselected subpath.
- `TestResolveArchiveCollectionPaginatesWithinBounds`: collection paging stays within the member cap.
- `TestAcquireArchiveFileVerifiesManifestAndChecksum`: changed entries and bad MD5 are refused.
- `TestArchiveDownloadURLEscapesSegments`: download URLs escape each path segment.

**Pros:**
- Covers the safety rules for untrusted manifest paths.

**Cons / risks:**
- None notable.

### `backend/services/file/url_cloud_share.go` (Added, +117 -0)

**Reason:** Import from links. Public cloud share links (Google Drive, Google Docs, Dropbox, OneDrive) point at web pages, so they are rewritten to their direct download form.

**Changes:**
- `CloudShareGoogleDrive`, `CloudShareGoogleDocs`, `CloudShareDropbox`, `CloudShareOneDrive`: new provider name constants.
- `cloudShareDriveID`: new id pattern.
- `cloudShareDirectURL(source)`: new; returns the direct download URL and provider for a recognised share link (Docs exported as docx, xlsx, pptx or pdf), leaving other URLs untouched.
- `cloudShareHTMLMessage(provider)`: new; user message when a share link answers with a web page (private, deleted or over quota).

**Pros:**
- Users can paste ordinary share links instead of hunting for direct links.
- Strict id pattern limits what is rewritten.

**Cons / risks:**
- Providers change their URL schemes; the rewrite needs upkeep.

### `backend/services/file/url_cloud_share_test.go` (Added, +54 -0)

**Reason:** Import from links. Table test for cloud share rewriting.

**Changes:**
- `TestCloudShareDirectURL`: each provider's share forms map to the expected direct URL, and unrelated or malformed links are left alone.

**Pros:**
- Documents the supported link forms.

**Cons / risks:**
- None notable.

### `backend/services/file/url_download.go` (Added, +1073 -0)

**Reason:** Import from links. Core of the feature: the `URLDownloader` type, metadata-only preflight of each link and the direct HTTP download with the public-address policy, size caps, free-space reserve and filename sanitising.

**Changes:**
- Constants: `URLDownloadMaxBytes` (equal to `LargeFileMaxBytes`, the picked-file cap), URL length limit, buffer size, `urlDownloadOverallTimeout` (30 minutes, used only as the data URL default), connect (10 s), header (20 s), preflight (10 s) and idle (45 s) timeouts, five redirects, 1 GiB free-space reserve.
- Errors: `ErrURLDownloadBlocked`, `ErrURLDownloadTooLarge`, `ErrURLDownloadInvalid`, `ErrURLDownloadTimeout`, `ErrURLDownloadTooManyRedirects`, `ErrURLDownloadNotDirectFile`, `ErrURLDownloadNotFound`, `ErrURLDownloadInsufficientStorage`, `ErrURLDownloadPartialResponse`; NAT64 and global unicast prefixes for the IP policy.
- `URLDownloadResult`: new; staged path, name, size and content type.
- `URLImportPreflightState` and its values (valid, unknown-size, invalid, unsupported-scheme, unsafe, inaccessible, too-large, no-space, telegram, platform, tool-missing, unavailable, playlist, archive): new, declared in one block so generated bindings stay stable.
- `URLImportPreflightResult`, `URLIPResolver`: new result type and resolver interface.
- `URLDownloader`: new; resolver, caps, `ConsumeBytes` batch hook, timeouts (an optional `OverallTimeout`), aria2c settings, `EmbedMediaExtras`, `DisableSyndication` and test seams.
- `ResolveMany(ctx, rawURLs)`: new; preflights in input order with at most four in parallel.
- `Resolve(ctx, rawURL)`: new; HEAD, or a one-byte ranged GET fallback, to classify a link without staging it; also routes media pages, playlists, archives, cloud shares and Telegram links.
- `urlImportPreflightErrorState`, `urlImportPreflightResponseSize`: new; map errors to states and read the full size from Content-Range.
- `newHTTPClient(connectTimeout, headerTimeout)`: new; the single client that pins connections to validated public IPs and re-checks every redirect.
- `NewURLDownloader()`: new constructor with defaults.
- `Download(ctx, rawURL, stagingDir, progress)`: new; streams a direct file into a private stage, charging the batch before each write, enforcing the size cap and free-space reserve, rejecting HTML landing pages and cleaning up on failure.
- `SafeURLImportDisplayName(name)`, `CheckURLImportStagingSpace(path, incoming)`: new exported helpers shared with browser file imports.
- `availableFreeSpace`, `idleTimeoutReader` (`Read`), `errURLDownloadIdle`, `isURLTimeout`, `numericLookingHost`, `durationOr`, `validDirectURL`, `publicInternetIP`, `publicInternetIPv4`, `isHTMLResponse`, `stripRedirectCredentials`, `sameURLAuthority`, `safeURLImportDisplayName`, `safeURLDownloadFilename`, `sanitizeURLDownloadFilename`: new helpers for idle timeouts, address policy, redirect credential stripping and Windows-safe names.

**Pros:**
- One network path with IP pinning makes the public-address policy hard to bypass through redirects or DNS changes.
- Preflight gives the review dialog sizes and states before any bytes are staged.
- Idle-based timeouts let slow but progressing downloads finish.

**Cons / risks:**
- Large file mixing preflight, routing and download logic; hard to review as one unit.
- The strict address policy refuses intranet or self-hosted links on private addresses.
- The 1 GiB free-space reserve can block downloads on nearly full disks.

### `backend/services/file/url_download_space_other.go` (Added, +9 -0)

**Reason:** Import from links. Free space is checked before staging, and platforms without a check need a stub.

**Changes:**
- `availableDiskSpace(string)`: new; returns an error on platforms other than Unix and Windows, so the download fails closed.

**Pros:**
- Keeps the package building everywhere.

**Cons / risks:**
- Link import cannot stage files on such platforms.

### `backend/services/file/url_download_space_unix.go` (Added, +25 -0)

**Reason:** Import from links. Unix implementation of the free-space check.

**Changes:**
- `availableDiskSpace(path)`: new; `statfs` available blocks times block size, with an overflow guard and an invalid block size check.

**Pros:**
- Reports space available to the user, not total free space.

**Cons / risks:**
- None notable.

### `backend/services/file/url_download_space_windows.go` (Added, +21 -0)

**Reason:** Import from links. Windows implementation of the free-space check.

**Changes:**
- `availableDiskSpace(path)`: new; `GetDiskFreeSpaceEx` caller-available bytes.

**Pros:**
- Honours per-user disk quotas.

**Cons / risks:**
- None notable.

### `backend/services/file/url_download_test.go` (Added, +1252 -0)

**Reason:** Import from links. Main test suite for preflight, direct download, address policy and filename rules.

**Changes:**
- Helpers: `urlTestResolver`, `testServerURL`, `localURLDialer`, `timeoutURLResolver`, `failingURLIPResolver`, `testURLDownloader`.
- Preflight tests `TestURLDownloaderResolveUsesHEADMetadataWithoutAcquiringBody`, `...ResolveFallsBackToRangedGETWhenHEADIsRefused`, `...ResolveRetriesPresignedGETOnlyURLs`, `...ResolveClassifiesUnsupportedAndInvalidURLs`, `...ResolveClassifiesPrivateDNSAsUnsafeWithoutDialing`, `...ResolveClassifiesHTTPFailuresAndTooLarge`, `...ResolveRevalidatesPrivateRedirectBeforeDialing`, `...ResolveReportsUnknownSizeWithoutInventingZero`, `...ResolveMapsDNSFailureToInaccessible`, `...ResolveEnforcesPerURLTimeout`, `...ResolveManyCapsParallelismAtFour`, `...ResolveReportsWebPageWithoutMedia`: preflight classifies each case correctly, never stages bodies and runs at most four links at once.
- Download tests `TestURLDownloaderStreamsAndSanitizesFilename`, `...PreservesEncodedGzipDownloadBytes`, `...RejectsOversizeByHeaderAndStream`, `...RejectsUnsafeDNSAnswersAtDial`, `...RevalidatesPrivateRedirect`, `...FollowsAllowedRedirectChain`, `...CapsRedirectCount`, `TestStripRedirectCredentialsOnlyAcrossAuthorities`, `...TimeoutAndCancellation`, `...MapsMissingHTTPResourcesToNotFound`, `...MapsHTTP413ToTooLarge`, `...RejectsHTMLLandingPage`, `...TimeoutsDNSResolution`, `...RejectsInvalidURLs`, `...RejectsOversizedURLInput`: streaming, caps, redirects, timeouts and error mapping.
- Filename tests `TestURLDownloadFilenameEdgeCases`, `TestSafeURLDownloadFilename`, `...PrefixesWindowsSuperscriptDeviceNames`, `...PrefixesWindowsConsoleAliases`, `...CapsLongExtensions`, `...PrefixesWindowsDeviceNamesBeforeFirstDot`, `...ReplacesWindowsInvalidCharacters`, `...StripsBidiAndC1Controls`, `...UsesSharedWindowsReservedNames`, `...DoesNotDecodeExtendedFilenameTwice`, `TestSafeURLImportDisplayNameStripsBidiAndC1Controls`: names are safe on every platform.
- Policy and space tests `TestPublicInternetIPPolicy`, `TestURLDownloaderAllowsPublicWellKnownNAT64Destination`, `TestURLDownloaderMaxBytesDefault`, `...RejectsKnownSizeThatWouldConsumeCacheHeadroom`, `...CapsUnknownLengthToPreserveCacheHeadroom`, `...AllowsDownloadWithCacheHeadroom`, `...FailsClosedWhenFreeSpaceCannotBeRead`, `...CleansPartialStageWhenFreeSpaceCheckFailsDuringStream`, `...ChargesBatchBytesBeforeStagingWrites`, `...FailedDownloadReleasesWorkspace`: IP policy, default cap, free-space reserve, batch charging and cleanup.

**Pros:**
- Broad coverage of the security and limit rules with local test servers.

**Cons / risks:**
- Large suite with some timing-based cases that may be slow or flaky under load.

### `backend/services/file/url_download_windows_test.go` (Added, +57 -0)

**Reason:** Import from links. Windows-specific staging behaviour.

**Changes:**
- `TestURLDownloaderWindowsLongStagingPathAndReservedNames`: stages into a folder deeper than MAX_PATH and serves Windows reserved names, which must be renamed safely.

**Pros:**
- Guards against path length failures with deep cache folders.

**Cons / risks:**
- Runs only on Windows.

### `backend/services/file/url_egress_proxy.go` (Added, +385 -0)

**Reason:** Import from links. External tools (yt-dlp, aria2c) do their own networking, so they are forced through a loopback proxy that applies the same public-address policy as the Go client.

**Changes:**
- `urlEgressProxyMaxConns` (32), `urlEgressProxyIdleTimeout` (2 minutes): new limits.
- `(*URLDownloader).policyDialer(connectTimeout)`: new; resolves the host, refuses non-public answers and dials a validated address.
- `urlEgressProxy`: new loopback proxy type with `policyBlocked`, `URL` (with credential, for private config files only), `Address`, `Close`, `authorized`, `ServeHTTP`, `tunnel` (CONNECT) and `forward` (plain HTTP).
- `randomHexToken`, `(*URLDownloader).startEgressProxy(parent)`: new; start the proxy on a random port with a random credential.
- `idleDeadlineConn` (`Read`, `Write`), `pipeConnections`, `closeWrite`: new tunnel plumbing with idle deadlines.
- `hopByHopHeaders`, `removeHopByHopHeaders(header)`: new; drop hop-by-hop headers per RFC 9110.

**Pros:**
- External tools cannot reach private addresses even when they follow redirects themselves.
- Credentialed, loopback-only and connection-capped.

**Cons / risks:**
- A custom proxy is security-sensitive code that needs careful upkeep.
- Tool features that need other protocols do not work through it.

### `backend/services/file/url_fuzz_test.go` (Added, +113 -0)

**Reason:** Import from links. Fuzz targets for parsers that handle untrusted input.

**Changes:**
- `FuzzSanitizeURLDownloadFilename`, `FuzzSafeURLDownloadFilename`: names stay safe for any input.
- `FuzzParseContentRange`: Content-Range parsing never panics and returns consistent ranges.
- `FuzzValidDirectURL`: URL validation never panics.
- `FuzzPublicInternetIP`: the IP policy is consistent for arbitrary addresses.

**Pros:**
- Finds edge cases that table tests miss.

**Cons / risks:**
- Normal `go test` only runs the seed corpus; real fuzzing needs a separate run.

### `backend/services/file/url_hardening_test.go` (Added, +523 -0)

**Reason:** Import from links. Network hardening tests for misbehaving servers and address policy bypass attempts.

**Changes:**
- Helpers: `hardenedTestDownloader`, `requireEmptyStaging`, `rawHTTPServer`, `countingURLResolver`, `requireSafeFilename`, `mustParseURL`.
- `TestURLDownloaderMisbehavingServerMatrix`: servers that misreport lengths, stall, loop or send fragments give a clean error and no staged leftovers.
- `TestURLDownloaderRejectsMalformedRawResponses`: malformed raw HTTP responses are refused.
- `TestURLDownloaderSSRFBypassMatrix`: alternative address spellings and resolver tricks never reach a dial.
- `TestURLDownloaderDNSRebindingBetweenPreflightAndDownload`: a host that resolves public at preflight and loopback at download is refused.
- `TestNumericLookingHost`: numeric host forms are detected.
- `TestURLDownloadFilenameHostileNames`: hostile names produce safe filenames.

**Pros:**
- Documents the address policy guarantees as tests.

**Cons / risks:**
- None notable.

### `backend/services/file/url_import_limits.go` (Added, +238 -0)

**Reason:** Import from links. Adds a shared download rate cap for link imports and checks staged payloads against checksums the server publishes.

**Changes:**
- `urlImportMinRateLimit` (32 KiB/s): new floor so a cap cannot push a download into the idle timeout.
- `urlImportRateLimit`, `urlImportToolRunning`, `urlImportBucket`: new shared token bucket state.
- `SetURLImportRateLimit(bytesPerSecond)`, `URLImportRateLimit()`: new; set and read the cap (0 means none).
- `waitURLImportRate(ctx, n)`: new; blocks until n bytes fit, allowing up to one second of saved allowance.
- `rateLimitedTimeout(base, maxBytes)`: new; stretches an optional overall deadline so a capped download can still finish.
- `urlToolRateLimit()`: new; gives each running external tool its share of the cap.
- `ErrURLChecksumMismatch`, `urlDigest`, `urlDigestStrength`: new.
- `responseDigest(header)`: new; picks the strongest checksum from Repr-Digest/Content-Digest (RFC 9530), Digest (RFC 3230) or Content-MD5, skipping encoded responses.
- `urlDigestSize`, `newURLDigestHash`: new helpers.
- `verifyResponseDigest(ctx, path, header)`: new; checks the staged file against the published checksum.
- `formatURLRate(bytesPerSecond)`: new display helper.

**Pros:**
- One cap covers Go downloads and external tools together.
- Checksum verification catches corrupted transfers when servers publish digests.

**Cons / risks:**
- Global process-wide state; tests and concurrent batches share it.
- Hashing large staged files adds a full extra read.

### `backend/services/file/url_import_limits_test.go` (Added, +240 -0)

**Reason:** Import from links. Tests for checksums, the rate cap and YouTube listing helpers.

**Changes:**
- `TestResponseDigestPicksStrongestUsableChecksum`: the strongest supported digest wins.
- `TestVerifyResponseDigestDetectsMismatch`: a wrong digest is reported.
- `TestURLDownloaderRejectsChecksumMismatch`: a download with a bad digest fails and is not kept.
- `TestURLImportRateLimitPacesDownloads`: downloads are paced to the cap.
- `TestURLToolRateLimitSharesTheCap`: running tools split the cap.
- `TestYouTubeListURLRecognisesPlaylistsAndChannels`: playlist and channel URL detection.
- `TestParseYouTubeFlatPlaylist`: yt-dlp flat listing parsing.

**Pros:**
- Covers the pacing math and digest selection.

**Cons / risks:**
- Playlist tests live in the limits test file, which makes them harder to find.
- Pacing tests depend on wall-clock timing.

### `backend/services/file/url_import_space.go` (Added, +58 -0)

**Reason:** Import from links. Free space is checked before a download, so the review can warn about links that will not fit before they are queued.

**Changes:**
- `AnnotateURLImportSpace(results, stagingDir)`: new; marks preflight results whose known size cannot be staged while keeping the 1 GiB reserve, naming the cache or large temporary files folder.
- `annotateURLImportSpace(results, stagingDir, freeSpace)`: new testable variant with an injected free-space function.
- `formatURLImportBytes(value)`: new size formatter.

**Pros:**
- Users learn about space problems at review time, not mid-download.

**Cons / risks:**
- Free space can change between review and download; the download still checks again.

### `backend/services/file/url_import_space_test.go` (Added, +76 -0)

**Reason:** Import from links. Tests for the review-time space check.

**Changes:**
- `TestAnnotateURLImportSpaceFlagsItemsThatCannotBeStaged`: items too large for the free space are flagged.
- `TestAnnotateURLImportSpaceNamesTheTemporaryFilesFolder`: the message names the large temporary files folder when that is the staging place.
- `TestFormatURLImportBytes`: byte formatting.

**Pros:**
- Deterministic through the injected free-space function.

**Cons / risks:**
- None notable.

### `backend/services/file/url_media.go` (Added, +1103 -0)

**Reason:** Import from links. Video pages are resolved into media items and real format variants, with yt-dlp for most sites and the public X syndication endpoint as a first try for X posts.

**Changes:**
- Constants: owners `URLImportOwnerGoHTTP`, `URLImportOwnerAria2c`, `URLImportOwnerYTDLP`; `URLImportVariantBest`; resolve timeout (45 s), item and variant caps (10 each), syndication size and timeout, platform and resolver names, syndication endpoint URL.
- `URLImportVariant`, `URLImportMedia`, `URLImportResolvedPage`: new exported types for formats, media items and a resolved page.
- `platformURLKind(u)`, `xStatusPattern`, `xStatusID(path)`: new; classify X and YouTube URLs.
- `(*URLDownloader).ResolvePlatform(ctx, rawURL)`: new; X via syndication, then FixTweet (`url_media_fixtweet.go`, needed for photos), then vxTwitter (`url_media_vxtwitter.go`), then yt-dlp; other platforms via yt-dlp.
- `resolvePlatformPreflight`: new; turns the result into a preflight row without downloading.
- `xSyndicationResponse`, `xSyndicationMedia`, `xSyndicationToken`, `formatJSRadix`, `resolveXSyndication`, `xVideoDimensionsPattern`, `parseXSyndication`, `twimgURL`: new; reproduce the embed widget token and normalise syndication posts, accepting only https twimg.com targets.
- `minPositive`, `pathExtension`, `mediaIDUnsafe`, `sanitizeMediaID`, `truncateRunes`, `dedupeVariantIDs`, `firstNonEmpty`: new helpers.
- `ytdlpInfo`, `ytdlpFormat` with `codecsUnknown`, `looksLikeVideo`, `hasVideo`, `hasAudio`, `drm`, `size`: new yt-dlp metadata model.
- `ytdlpArgs`, `withYTDLPSession`, `resolveWithYTDLP`: new; run yt-dlp in a private work folder with a private config and the egress proxy.
- `urlMediaUnavailableError` (`Error`, `Unwrap`), `urlMediaUnavailableDefault`, `urlMediaUnavailableMessage`, `ytdlpUnavailableReasons`, `ytdlpUnavailableMarkers`, `classifyYTDLPError(stderr)`: new; map yt-dlp errors to specific user-facing reasons.
- `normalizeYTDLPInfo(info, ffmpegAvailable)`, `ytdlpProxySafeProtocol`, `ytdlpVariants`, `betterVideo`, `audioRate`, `heightLabel`: new; build muxed, merged (only with FFmpeg) and audio-only variants, dropping DRM, live and non-HTTP protocols.
- `findVariant(media, mediaID, variantID)`: new; picks the selected or default variant.

**Pros:**
- Shows only formats that can really be downloaded through the proxy.
- Specific unavailable reasons instead of a generic error.

**Cons / risks:**
- The X syndication endpoint is unofficial and can change or disappear; a setting can turn it off.
- yt-dlp output and error texts change often, so classification needs upkeep.

### `backend/services/file/url_media_test.go` (Added, +452 -0)

**Reason:** Import from links. Tests for platform detection, X syndication, yt-dlp normalisation and the egress proxy.

**Changes:**
- `TestPlatformURLKindRecognizesXAndYouTube`: URL classification.
- `TestFormatJSRadixMatchesNumberToString`, `TestXSyndicationTokenIsCompactBase36`: token generation matches JavaScript.
- `sampleXSyndication`, `TestParseXSyndicationNormalizesVideosAndPhotos`, `TestParseXSyndicationReportsTombstonesAsUnavailable`: syndication parsing and removed posts.
- `sampleYTDLPInfo`, `TestNormalizeYTDLPInfoOffersRealVariantsAndMarksMergeAvailability`, `TestNormalizeYTDLPInfoExpandsMultiVideoPosts`, `TestNormalizeYTDLPInfoRejectsLiveStreams`, `TestNormalizeYTDLPInfoAcceptsFormatsWithUnreportedCodecs`: variant building rules.
- `TestFindVariantUsesDefaultForBest`: "best" selects the default variant.
- `TestClassifyYTDLPErrorGivesSpecificReasons`, `TestClassifyYTDLPErrorRecognizesUnavailablePosts`, `TestClassifyYTDLPErrorDoesNotMislabelSiteErrors`: error classification.
- `TestResolvePlatformUsesSyndicationForXPosts`, `TestResolvePlatformReportsMissingYTDLP`: resolver selection and missing tool.
- `url_media_fixtweet_test.go`: FixTweet photo-only and mixed posts (same IDs and names as syndication), GIF URL without variants, removed posts, and the fallback when syndication answers HTTP 403.
- `url_media_vxtwitter_test.go`: vxTwitter photos and videos, matching a variant across resolvers, and the fallback when syndication and FixTweet both fail.
- `url_cloud_share_drive_test.go`: more Google Drive link forms, folder links, Drive virus-scan and quota pages.
- `startTestEgressProxy`, `proxyConnect`, `TestEgressProxyRequiresItsCredential`, `TestEgressProxyBlocksPrivateDestinationsForTools`, `TestEgressProxyTunnelsAndForwardsToPublicDestinations`: proxy credential, policy and forwarding.
- `TestToolDiagnosticsStayValidUTF8AndHideCredentials`: tool error text is valid UTF-8 and has no credentials.

**Pros:**
- Uses recorded samples, so it does not need network or yt-dlp.

**Cons / risks:**
- Samples can drift from real yt-dlp and X output over time.

### `backend/services/file/url_playlist.go` (Added, +225 -0)

**Reason:** Import from links. YouTube playlists and channels are listed for review so the user can pick videos.

**Changes:**
- `urlPlaylistMaxEntries` (50 per page), `urlPlaylistMaxTitle`, `urlPlaylistMaxStart` (2000): new limits.
- `URLImportPlaylist`, `URLImportPlaylistEntry`: new exported listing types.
- `youtubeListIDPattern`, `youtubeVideoIDPattern`, `youtubeChannelPattern`, `youtubeUnlistedEntries`: new validation patterns and skipped placeholder titles.
- `youtubeListURL(u)`: new; canonical listing URL for playlists and channels; a watch URL with a list parameter stays a single video.
- `ytdlpFlatPlaylist`, `parseYouTubeFlatPlaylist(raw)`, `parseYouTubeFlatPlaylistPage(raw, start)`: new; parse yt-dlp flat listings.
- `ResolvePlaylist(ctx, listURL)`, `ResolvePlaylistPage(ctx, listURL, start)`: new; list a page of up to 50 videos, re-canonicalising the URL on each page request.
- `resolvePlaylistPreflight`: new; preflight row for a playlist.

**Pros:**
- Paged and capped, so large channels do not stall the review.
- Re-canonicalising each page keeps the input to yt-dlp constrained.

**Cons / risks:**
- YouTube only; other sites' playlists are not listed.
- Deep pages beyond the start cap are unreachable.

### `backend/services/file/url_stress_test.go` (Added, +227 -0)

**Reason:** Import from links. Stress tests for leaks and races in large batches.

**Changes:**
- Helpers: `openFileDescriptors`, `stressPayload`, `waitForGoroutines`.
- `TestURLDownloaderTwoHundredFileBatchHasNoLeaks`: a 200-link batch with failures, drops, cancellations and a shared budget returns goroutines, descriptors and staging files to baseline.
- `TestURLDownloaderResolveManyRaceAndOrder`: 200 concurrent preflights keep input order (for `-race`).
- `TestURLDownloaderCancelledContextNeverStages`: cancellation before, during and after headers leaves nothing staged.

**Pros:**
- Catches resource leaks that unit tests miss.

**Cons / risks:**
- Slower tests; descriptor counting is platform dependent.

### `backend/services/file/url_tools.go` (Added, +430 -0)

**Reason:** Import from links. Finds and runs the optional helper tools (yt-dlp, aria2c, FFmpeg) safely and reports their status to Settings.

**Changes:**
- `URLToolYTDLP`, `URLToolAria2c`, `URLToolFFmpeg`: new tool names; private limits for version timeout, output buffers, three concurrent tools and stop wait.
- `ErrURLToolMissing`, `ErrURLMediaUnavailable`, `ErrURLMediaNotFound`, `ErrURLProcessingFailed`, `urlToolSlots`: new errors and a concurrency semaphore.
- `urlToolEnv`: new; environment variables that can pin a tool path.
- `URLTool`, `URLToolStatus`: new exported types; both carry the path in use and its `Source` (`path`, `folder` or `override`).
- `urlToolCacheEntry`, `urlToolCacheMu`, `urlToolCache`, `resetURLToolCache`: new lookup cache; a find is kept 5 minutes while its file exists, a miss 30 seconds.
- `urlToolExecutableName`, `regularExecutable`: new; `.exe` suffix on Windows and an executable regular-file check.
- `FindURLTool(ctx, name)`, `urlToolVersion`, `URLImportToolStatuses(ctx)`: new; resolve, version-check (20 s, so a cold standalone yt-dlp.exe is not reported missing; a timeout is not cached) and report tools. Settings' check forgets cached misses and probes the three tools in parallel.
- `urlToolResult`, `boundedBuffer` (`Write`): new bounded output capture.
- `urlToolEnvironment(workDir)`: new; minimal child environment without inherited proxy variables.
- `runURLTool(...)`, `runURLToolWithSlot(...)`: new; run a tool with an argument vector, private work folder, bounded output, line callback and process-tree cancellation.
- `lastToolErrorLine`, `truncateUTF8`, `redactURLQueries`: new; short, valid UTF-8, query-redacted diagnostics (text after an invalid byte is kept).
- `writePrivateConfig(dir, name, content)`: new; writes tool config with the proxy credential to a 0600 file instead of argv.

**Pros:**
- No shell, minimal environment and private config reduce exposure of credentials and paths.
- Concurrency cap protects the machine from many parallel tool runs.

**Cons / risks:**
- Search directory lists are platform-specific and need upkeep.
- Depends on users installing external tools.

### `backend/services/file/url_tools_locate.go`, `url_tools_path_windows.go`, `url_tools_path_other.go` (Added)

**Reason:** Use yt-dlp, aria2c and FFmpeg the user already installed, even when the PATH TDrive was started with does not show them.

**Changes:**
- `locateURLTool(name)`: an explicit `TDRIVE_*_PATH` wins, then the PATH TDrive started with, then the PATH as saved now, then install folders. Always an absolute path, never a shell.
- `urlToolNames`: also accepts yt-dlp's standalone release names (`yt-dlp_x86`, `yt-dlp_macos`, `yt-dlp_linux`).
- `urlToolSystemPathDirs`: Windows reads the user and machine `Path` from the registry (a tool installed while TDrive or Explorer runs); macOS reads `/etc/paths` and `/etc/paths.d` (apps opened from Finder get a minimal PATH).
- `urlToolSearchDirs`, `windowsURLToolDirs`, `globURLToolDirs`: TDrive's own folder and its `tools` subfolder; winget Links and portable packages; Scoop (user, `SCOOP`, global); Chocolatey; pip `--user`, python.org and pipx Scripts; Homebrew, MacPorts, Linuxbrew, Snap and `~/.local/bin`.
- `findURLToolIn`: skips relative and repeated folders.
- Tests: `url_tools_locate_test.go` (PATH, saved PATH, folders, release name, precedence, install after a miss, removed file, slow first start) and `url_tools_path_windows_test.go` (registry PATH, package-manager folders).

**Cons / risks:**
- More folders are probed on a miss (bounded: 200 matches per pattern; misses cached 30 seconds).
- Running a copy next to TDrive.exe trusts whatever the user put in that folder.

### `backend/services/file/url_tools_download.go`, `url_tools_download_test.go` (Added)

**Reason:** Settings > Imports can download the helpers that are missing, so link import works without installing anything by hand.

**Changes:**
- `DownloadURLImportTools(ctx)`: downloads only the tools that are not found (override, PATH, saved PATH, install folders), one at a time, then reports every tool again; the new `URLToolStatus.Message` says why a tool is still missing. Desktop operating systems only.
- `urlToolDownloadDir`: `%LocalAppData%\TDrive\tools` on Windows, `<user config dir>/TDrive/tools` elsewhere (`~/.config/TDrive/tools`, `~/Library/Application Support/TDrive/tools`). `locateURLTool` checks it last and reports the source `downloaded`, so a copy the user installs later wins.
- `urlToolDownloadPlan`: official GitHub releases only. yt-dlp from `yt-dlp/yt-dlp` `releases/latest/download` (`yt-dlp.exe`, `yt-dlp_x86.exe`, `yt-dlp_arm64.exe`, `yt-dlp_macos`, `yt-dlp_linux`, `yt-dlp_linux_aarch64`), checked against `SHA2-256SUMS`. aria2c on Windows only: the `-win-64bit-build1.zip` (or 32-bit) asset of the latest `aria2/aria2` release, found through the GitHub API and checked against the SHA-256 digest GitHub records when there is one. FFmpeg on Windows and Linux from BtbN/FFmpeg-Builds `latest` (`win64`, `winarm64`, `linux64`, `linuxarm64` GPL builds), checked against `checksums.sha256`. Elsewhere the reply carries an install hint (Homebrew, package manager, pip).
- Downloads go to a hidden temporary file in the tools folder, are capped at 400 MB, fail only after 60 seconds without data (never on total time), are verified, unpacked (zip in Go, `.tar.xz` with the system `tar`), marked executable and renamed into place.
- Tests: checksum, mismatch, Windows zip, Linux tar.xz, GitHub API asset and digest, foreign links, install hints, stalled transfer, lookup precedence and downloading only missing tools; `TestLiveDownloadURLImportTools` (`livenet`) downloads and runs the real builds.

**Cons / risks:**
- Release asset names are upstream conventions and may change.
- aria2 publishes no checksum file; without a GitHub digest the zip is trusted on HTTPS from github.com alone.
- Downloaded copies are not updated automatically; delete them from the tools folder to fetch the latest again.

### `backend/services/file/url_tools_test.go` (Added, +138 -0)

**Reason:** Import from links. Tests for tool running and related helpers.

**Changes:**
- `TestYTDLPProxySafeProtocolDropsDirectConnectProtocols`: non-HTTP protocols are dropped.
- `TestRemoveHopByHopHeadersHonorsConnectionTokens`: Connection-named headers are removed.
- `writeFakeTool`: new helper script writer.
- `TestRunURLToolReturnsWhenOrphanKeepsStdoutOpen`: a child holding stdout does not hang the run.
- `TestRunURLToolCancellationKillsProcessGroup`: cancel kills the whole process group.
- `TestRunURLToolSuccessIsNotTurnedIntoCancellation`: a clean exit is not reported as cancelled.
- `TestFindURLToolDoesNotCacheCancelledProbeAsMissing`: a cancelled probe is not cached as missing.
- `TestURLToolVersionProbeDoesNotWaitForBusySlots`: version checks bypass the tool slots.

**Pros:**
- Covers process lifetime edge cases.

**Cons / risks:**
- Fake tool scripts are Unix-oriented.

### `backend/services/file/url_tools_unix.go` (Added, +35 -0)

**Reason:** Import from links. Cancelling a tool must also stop its children (FFmpeg, aria2c) on Unix.

**Changes:**
- `prepareURLToolCommand(cmd)`: new; starts the tool in its own process group.
- `attachURLToolProcessTree(cmd)`: new; after exit, kills any process still in the group.

**Pros:**
- No orphan helper processes after cancel.

**Cons / risks:**
- None notable.

### `backend/services/file/url_tools_windows.go` (Added, +80 -0)

**Reason:** Import from links. Windows equivalent of process-tree control and hidden console windows.

**Changes:**
- `createNoWindow`: new constant.
- `prepareURLToolCommand(cmd)`: new; hides console windows and sets tree termination.
- `attachURLToolProcessTree(cmd)`: new; places the tool in a job object that kills all members when closed.

**Pros:**
- Job objects catch children whose parent already exited.

**Cons / risks:**
- Windows API code that is only exercised on Windows.

### `backend/services/file/url_truncate_test.go` (Added, +18 -0)

**Reason:** Link import and copy fix: tool error lines keep the text after an invalid byte.

**Changes:**
- `TestTruncateUTF8KeepsTextAfterInvalidBytes`: invalid bytes are dropped while later text is kept, and cuts never split a character.

**Pros:**
- Small, precise regression test.

**Cons / risks:**
- None notable.

### `backend/services/file/url_workspace_track.go` (Added, +15 -0)

**Reason:** Import from links. Workspaces are tracked while in use so the 24 hour cleanup never deletes a pending link import.

**Changes:**
- `trackURLWorkspace(dir)`: new; records the workspace through `datadir.TrackCacheWorkspace`.
- `releaseURLWorkspace(dir)`: new; forgets it through `datadir.ReleaseCacheWorkspace`.

**Pros:**
- Thin wrapper keeps the datadir dependency in one place.

**Cons / risks:**
- None notable.

### `backend/services/file/shared_copy.go` (Modified, +51 -25)

**Reason:** Copy to. Copies can now start from any projected drive the account can read, including My Drive, so the shared-drive-only source parsing was widened and the peer lookup moved to a shared helper.

**Changes:**
- `DriveCopyPeerKind` ("drive"): new constant for a managed file in any projected drive.
- `isDriveCopyPeerKind(kind)`: new; true for "shared-drive" and "drive".
- `sharedCopySelection`: new `kind` field.
- `parseSharedCopySelection` renamed to `parseDriveCopySelection(source)`: accepts both kinds; loose (raw) documents stay limited to "shared-drive".
- `ValidateSharedCopySource`, `ResolveSharedCopy`, `ResolveSharedCopyPart`: now use `parseDriveCopySelection`.
- `checkSharedCopyScope`: uses the new `driveCopySourceAllowed` instead of requiring a shared drive.
- `(*Service).driveCopySourceAllowed(source, kind)`: new; shared drives always, My Drive only for "drive" sources and only the current My Drive.
- `sharedCopyPeer`: now uses `drivePeer` (in `source_copy.go`) and refuses protected or restricted drives; the inline peer resolution was removed.
- `sharedCopyManagedFile`: now a wrapper over new `driveCopyManagedFile(ctx, source, allowEncrypted)`, which accepts encrypted revisions only for the transform path.
- Removed the `cmp` import.

**Pros:**
- One peer-resolution path for source and destination checks.
- Raw document copies keep their original, narrower scope.

**Cons / risks:**
- Renames an upstream function, which can conflict with upstream changes in this file.
- Broader source scope means more paths must keep the access checks right.

### `backend/services/file/shared_copy_test.go` (Modified, +125 -0)

**Reason:** Copy to. Tests for the new "drive" source kind.

**Changes:**
- `TestResolveDriveCopyReadsManagedMyDriveFile`: a managed My Drive file resolves as a copy source.
- `TestDriveCopySourceAcceptsSharedDrivesButOnlyManagedFiles`: "drive" sources accept shared drives but not raw documents.
- `TestResolveDriveCopyRejectsEncryptedMyDriveFile`: the plain resend path refuses an encrypted My Drive file.
- `TestSourceCopyCopiesMyDriveFileIntoSharedDrive`: end to end copy from My Drive into a shared drive.
- `myDriveCopyPeer`, `myDriveCopyMessage`: new fixtures.

**Pros:**
- Covers both the allowed and refused source shapes.

**Cons / risks:**
- None notable.

### `backend/services/file/shared_drive_encryption.go` (Added, +166 -0)

**Reason:** Shared drive encryption hook (#189). Shared drive encryption is not implemented on the fork; this file defines the single hook a later implementation plugs into, so Copy to and uploads can refuse or delegate encrypted bodies for shared drives.

**Changes:**
- `SharedDriveEncryption` interface (`Available`, `Seal`, `Open`): new integration point.
- `SharedDriveEnvelope`: new metadata of a sealed body.
- `ErrSharedDriveEncryptionUnavailable`: new error.
- `noSharedDriveEncryption` with `Available` (false), `Seal`, `Open`: new default that refuses.
- `(*Service).sharedDriveEncryption()`: new; returns the configured hook or the default.
- `createUploadSealTemp`, `errSharedDriveEnvelope`: new staging hook and invalid envelope error.
- `(*Service).sharedDriveEncryptedUpload(ctx, channelID, wantEncrypted)`: new; decides whether an encrypted upload into a shared drive must use the hook, and refuses while it is unavailable.
- `(*Service).sealSharedDriveUpload(ctx, channelID, plain, plaintextSize)`: new; writes the sealed body to a private temp file and rewinds it.

**Pros:**
- Keeps the future feature to one seam and makes "Encrypt is unavailable for shared drives" explicit.
- Validates envelopes returned by a hook.

**Cons / risks:**
- Unused code paths until #189 lands; the interface may need to change when it does.

### `backend/services/file/shared_drive_upload_test.go` (Added, +73 -0)

**Reason:** Shared drive encryption hook (#189). Tests for the upload side of the hook.

**Changes:**
- `useUploadSealDir`: new helper that redirects seal staging.
- `TestSharedDriveEncryptedUploadRefusedWithoutTheHook`: an encrypted upload into a shared drive is refused by default.
- `TestSharedDriveEncryptedUploadSealsThroughTheHook`: with a hook, the body is sealed through it.

**Pros:**
- Pins the refuse-by-default behaviour.

**Cons / risks:**
- None notable.

### `backend/services/file/source_copy.go` (Modified, +123 -18)

**Reason:** Copy to. The upstream code only saved plaintext copies into My Drive; it now accepts any writable shared drive as destination, carries the Keep, Encrypt or Decrypt choice, and reports progress fields.

**Changes:**
- `SourceCopyInput.Encryption`: new field (Keep, Encrypt or Decrypt).
- `SourceCopyResult`: new fields `OperationID`, `DriveID`, `Stage`, `BytesDone`, `BytesTotal`, `Encrypted`.
- `SourceCopyDependencies.SyncShared`: comment now says reconciliation uses the destination drive.
- `StartSourceCopies`: runs `preflightCopyTransforms` before recording anything and flushes copy events at the end.
- `RetrySourceCopy`: also flushes copy events.
- `validSourceCopyKind`: accepts both drive peer kinds.
- `errCopyAccountChanged`, `errCopyDestinationUnreachable`, `errCopyDestinationForbidden`, `errDriveNotJoined`: new errors.
- `checkSourceCopyScope`: now a wrapper over new `copyDestinationScope`, which accepts My Drive or a shared drive and returns the channel.
- `checkCopyDestination(ctx, channelID, accountID)`: new; also checks the live right to post in a shared destination.
- `checkSharedDrivePost`, `postableDrivePeer`: new; confirm membership and `CanPostMedia`.
- `drivePeer(ctx, accountID, driveID)`: new; resolves a drive peer and live membership, accepting channels and supergroups, with the current access hash.
- User-facing text changes from "Save to My Drive" to "Copying".

**Pros:**
- Destination posting rights are checked before writes, so failures are clear.
- Supergroup shared drives resolve with their live kind.

**Cons / risks:**
- Extra Telegram calls to check posting rights.
- Changes behaviour and wording of an upstream feature; merges with upstream edits will conflict.

### `backend/services/file/source_copy_body.go` (Modified, +79 -18)

**Reason:** Copy to. Body preparation now supports transformed (encrypted or decrypted) bodies, cancel between parts, drive sources, and posting-right errors.

**Changes:**
- `bodyUUID()`: now uses new `bodyOperationID()`, which adds a body generation so a re-uploaded transformed body never mixes parts with an interrupted one.
- `startedBody()`: any recorded part counts as started for transformed jobs.
- `needsBodyPreparation()`: new; also true for an accepted transformed upload whose documents were not pinned yet, so a retry finishes it.
- `prepareBodies`: uses `transformBodies` for transformed jobs and `pinTransformedBodies` for unpinned accepted uploads.
- `sendMissingBodies`: accepts both drive kinds and stops canceled jobs between parts (`stopCanceledBodies`).
- `planBodies`: accepts both drive kinds.
- `ensureSharedProjection(ctx, source)`: now takes the selection, checks `driveCopySourceAllowed`, and forgets transient sync failures so the next file retries instead of failing the batch.
- `resolveBody`, send path: use `checkDestination`; a Telegram write refusal maps to `errCopyDestinationForbidden`.
- `stopBodyPreparation`: handles unreachable (pending) and forbidden destinations alongside a missing destination folder.
- Receipt verification: transformed jobs may have parts without a source document ID.

**Pros:**
- A transient source drive sync failure no longer fails the rest of a batch.
- Retries complete accepted but unpinned transformed uploads.

**Cons / risks:**
- More branches in a stateful, crash-recovery sensitive path.

### `backend/services/file/source_copy_cancel_test.go` (Added, +179 -0)

**Reason:** Copy to. Cancel must stop folder creation and verification and leave no orphan parts; resume totals must stay right.

**Changes:**
- `TestCanceledCopyCleansBodyOfUnsentCommit`: a cancel before the commit removes the sent body.
- `TestCanceledTransformCleansUnreceiptedUploadParts`: parts of a canceled transform without receipts are cleaned up.
- `TestVerifyCopyCiphertextStopsWhenCanceled`: ciphertext verification ends on cancel.
- `TestFolderCopyCancelStopsRemainingFolderCreates`: cancel stops later folder creates.
- `TestFolderCopyResumeCountsFilesOfTheCurrentManifest`: resume totals use the current manifest.
- `commitFailingTelegram` and its `SendControlWithRandomID`: new fake that refuses commit sends.

**Pros:**
- Covers each cancel boundary.

**Cons / risks:**
- None notable.

### `backend/services/file/source_copy_commit.go` (Modified, +27 -6)

**Reason:** Copy to. Commits now describe encrypted or decrypted bodies, honour cancel, and handle a lost posting right.

**Changes:**
- `commitOp()`: sets `PlaintextSize`, `Encrypted` and `EncryptionVersion` 1 for encrypted bodies, or `ContentHash` for plaintext; legacy rows keep identical commit text.
- Commit loop: a canceled copy sends no new commit and abandons its body; a forbidden destination leaves the copy pending.
- `sendCopyCommit`: uses `checkDestination`.
- Messages say "destination drive" instead of "My Drive".

**Pros:**
- Commit format mirrors the mount adapter, so encrypted copies read like other encrypted files.

**Cons / risks:**
- Commit metadata changes must stay compatible with older readers of the journal.

### `backend/services/file/source_copy_destination_test.go` (Added, +120 -0)

**Reason:** Copy to. Tests for shared drive destinations.

**Changes:**
- `TestSourceCopyPublishesIntoPostableSharedDrive`: a copy publishes into a shared drive with posting rights.
- `TestSourceCopyRefusesSharedDriveWithoutPostRight`: refused without the right to post.
- `TestSourceCopyFailsWhenTelegramRefusesTheSharedDriveBody`: a Telegram write refusal fails the copy with the forbidden message.
- `TestSourceCopyRechecksSharedDrivePostRightAfterTheCacheExpires`: the posting right is re-read after 60 seconds.
- `newSharedDestinationSourceCopyFixture`: new fixture.

**Pros:**
- Covers the post-right cache expiry.

**Cons / risks:**
- None notable.

### `backend/services/file/source_copy_events.go` (Added, +149 -0)

**Reason:** Copy to. Activity shows live copy progress, which needs throttled change events per job and per operation.

**Changes:**
- `copyOperationChangedEvent`, `copyEventInterval` (250 ms): new.
- `copyEventThrottle`, `copyJobEventSlot`, `copyOperationEventSlot` with `admitJob`, `admitOperation`, `drain`: new; coalesce non-terminal updates, always pass terminal ones.
- `emitCopyJobChanged`, `emitCopyOperationChanged`, `emitCopyOperationSummary`: new; emit job and operation summaries.
- `flushCopyEvents(ctx)`: new; sends held-back states when a run ends.
- `copyOperationOpen`: new; whether an operation still has open jobs.

**Pros:**
- Live progress without flooding the UI.

**Cons / risks:**
- Event emission adds database reads for summaries on each admitted change.

### `backend/services/file/source_copy_folder.go` (Added, +513 -0)

**Reason:** Copy to. Folders can be copied, into a chosen folder or a new one, with the next free name when a sibling already uses it.

**Changes:**
- `CopyFolderSource`: new exported type selecting a folder in any readable drive.
- `copyOperationEntryLimit` (10,000), `copyFolderNameAttempts`, `copyFolderFailedMessage`, `errCopyFolderTooLarge`, `errCopyFolderChanged`: new limits and errors.
- `copyFolder`, `copyOperationRecord`: new journal row types.
- `(*Service).StartFolderCopy(ctx, channelID, accountID, parent, folder, encryption, deps, ...)`: new; records the operation, creates destination folders parents first (keeping empty ones), then copies files.
- `copyFolderManifest`: new; expands the tree from one revision-pinned snapshot.
- `loadCopyOperation`, `recordFolderCopy`, `loadCopyFolders`, `persistCopyFolder`: new journal helpers.
- `publishCopyFolders`, `publishCopyFolder`: new; create folders through the folder-create path, recording the candidate name first so a resume does not duplicate.
- `copyFolderNameTaken`, `liveCopyFolderID`: new; case-folded sibling name checks for "Photos (2)" naming.
- `folderCopyJobs`, `pendingCopyBatchJobs`: new; one job per file under its destination folder.

**Pros:**
- Crash-safe: everything is journaled before remote writes.
- Case-insensitive naming avoids duplicate-looking folders.

**Cons / risks:**
- 10,000-item cap forces large trees to be copied in parts.
- Large new stateful component with its own journal tables.

### `backend/services/file/source_copy_folder_test.go` (Added, +290 -0)

**Reason:** Copy to. Tests for folder copies.

**Changes:**
- `TestFolderCopyCopiesNestedTreeAndKeepsEmptyFolders`: nested tree copy, empty folders kept.
- `TestFolderCopyResumeDoesNotDuplicateFolders`: resume reuses created folders.
- `TestFolderCopyFailedFolderCreateIsRetryable`: a failed create can be retried.
- `TestFolderCopyCancelDuringFolderCreationStopsFiles`: cancel during folder creation stops file copies.
- `TestFolderCopyRootNameAvoidsCaseVariantFolder`, `TestFolderCopyRootNameAvoidsExistingFolder`: next free name for the root folder.
- `TestFolderCopyRefusesTreesOverTheEntryLimit`: trees over the cap are refused.
- `newFolderCopyFixture`, `seedMyDriveCopyTree`, `myDriveCopyFolder`, `telegramFolderCreator`, `folderCopyTree`: new fixtures.

**Pros:**
- Covers resume and naming edge cases.

**Cons / risks:**
- None notable.

### `backend/services/file/source_copy_history_test.go` (Modified, +108 -0)

**Reason:** Copy to. The copy journal gained many columns; the upgrade from the first released schema must work.

**Changes:**
- `TestSourceCopyJournalUpgradesFirstReleaseSchema`: a first-release journal is upgraded and its rows still read.
- `createFirstReleaseSourceCopyJournal`, `insertFirstReleaseSourceCopyJob`: new fixtures; new imports.

**Pros:**
- Protects existing users' copy history on upgrade.

**Cons / risks:**
- None notable.

### `backend/services/file/source_copy_journal.go` (Modified, +202 -30)

**Reason:** Copy to. The journal records stages, transforms, staging, progress, cancel, retries, folder operations and emits change events.

**Changes:**
- Stage constants `copyStageQueued`, `copyStageResolving`, `copyStageVerifying`, `copyStageDone`, `copyStageFailed`, `copyStageCanceled`, and `copyJobChangedEvent`: new.
- `sourceCopyJob`: new fields `Stage`, `Transform`, `DestEncrypted`, `PlaintextSize`, `ContentHash`, `BodyGeneration`, `StagePath`, `StageSHA256`, `StageSize`, `BytesDone`, `CancelRequested`, `RetryOf`.
- Result filling: sets `OperationID`, `DriveID`, `Stage`, `BytesDone`, `BytesTotal`, `Encrypted`.
- `stage()`, `terminalCopyStage(stage)`, `bytesTotal()`, `withStatus(status, message)`: new.
- Schema setup: column upgrades are now table-driven (`sourceCopyJournalUpgrades`, `sourceCopyJournalColumns`); adds `source_copy_jobs_open_by_account` index and `copy_operations` and `copy_folders` tables.
- `insertSourceCopyJob`: new helper used when recording jobs, storing stage, transform and retry link.
- Job reads and listings use the shared column list and `scanSourceCopyJob`; job saves persist the new fields and emit `copy_job_changed`.

**Pros:**
- Additive upgrades keep older builds able to read the journal.
- Table-driven upgrades are easier to extend.

**Cons / risks:**
- Many new columns and two tables; schema grows with each feature.
- Every save now emits an event.

### `backend/services/file/source_copy_legacy_test.go` (Modified, +56 -0)

**Reason:** Copy to. Legacy rows must still work after the journal upgrade.

**Changes:**
- `TestSourceCopyLegacyRowRoundTripsThroughUpgradedJournal`: a legacy row is read, saved and read again unchanged through the upgraded journal.

**Pros:**
- Guards backwards compatibility.

**Cons / risks:**
- None notable.

### `backend/services/file/source_copy_operations.go` (Added, +574 -0)

**Reason:** Copy to. Activity lists copy operations with cancel and retry, and copies stranded by a restart or early stop offer Retry.

**Changes:**
- `copyCancelPollInterval` (1 s), `copyOperationHistoryLimit` (100), `copyStageCanceling`, `errCopyOperationNotFound`: new.
- `CopyOperationView`: new exported summary type; `copyOperationRow`: new.
- `operationID()`, `mayHaveRemoteState()`, `uploadUnsettled()`: new job helpers.
- `ListCopyOperations(ctx, accountID)`, `GetCopyOperation(ctx, accountID, id)`: new; list open and recent operations, get one with jobs.
- `CancelCopyOperation(ctx, accountID, id)`: new; cancels untouched jobs at once and asks running ones to stop at the next boundary.
- `RetryCopyOperation(ctx, accountID, id, deps)`: new; reruns open jobs and replaces failed or canceled ones.
- `resumeFolderCopy`, `prepareCopyRetry`, `finishCopyOperation`: new; resume folder copies, clone jobs (superseding old rows so counts stay right) and stamp finished operations.
- `loadCopyOperationView`, `copyOperationRows`, `copyOperationJobs`, `summarizeCopyOperation`, `copyOperationStage`: new query and summary helpers; partly canceled copies are not labelled copied.
- `copyCancelRequested`, `copyOperationCancelRequested`, `watchCopyCancel`: new; read cancel at stage boundaries and cancel long transforms through a polled context.
- `stopCanceledBodies`, `recordUnreceiptedUpload`: new; stop canceled jobs safely and record parts an interrupted upload left without receipts.

**Pros:**
- Cancel never leaves remote state untracked.
- Retry works across restarts because state is journaled.

**Cons / risks:**
- Cancel polling adds a database read every second during transforms.
- Complex state machine; correctness depends on many edge cases.

### `backend/services/file/source_copy_operations_test.go` (Added, +264 -0)

**Reason:** Copy to. Tests for operation listing, cancel, retry and events.

**Changes:**
- `TestCopyOperationsListAndGetAggregateJobs`: list and get aggregate job counts.
- `TestListCopyOperationsSummarizesFolderCopy`: folder copies summarise correctly.
- `TestCancelCopyOperationStopsBetweenFiles`: cancel stops before the next file.
- `TestCancelCopyOperationKeepsWorkerProgressRecordedAfterSnapshot`: cancel does not overwrite later worker progress.
- `TestRetryCopyOperationReplacesFailedJob`: retry clones a failed job.
- `errInterruptedTestUpload`, `TestRetryCopyOperationResumesInterruptedDecryptingUpload`: a decrypting upload interrupted mid-way resumes on retry.
- `TestCopyEventsCoalesceUpdatesButEmitTerminalOnes`: event throttling.

**Pros:**
- Covers the user-visible Activity actions.

**Cons / risks:**
- None notable.

### `backend/services/file/source_copy_pin_test.go` (Added, +33 -0)

**Reason:** Link import and copy fix: an encrypted or decrypted copy whose uploaded parts could not be pinned finishes on retry.

**Changes:**
- `TestSourceCopyNeedsBodyPreparationRepinsAcceptedTransformedUploads`: a transformed job with bodies but no document IDs still needs body preparation.

**Pros:**
- Small regression test for the retry path.

**Cons / risks:**
- None notable.

### `backend/services/file/source_copy_run.go` (Modified, +87 -19)

**Reason:** Copy to. The worker now targets any allowed destination, re-checks shared drive posting rights, sets stages and handles cancel and unsettled uploads.

**Changes:**
- `sourceCopyReceiptPending`: text says "destination drive".
- `copyPostCheckInterval` (60 s), `copyPostCheck`: new cache of the last posting-right check.
- `sourceCopyWorker`: new fields `dest` and `postCheck`.
- `newSourceCopyWorker`: uses `copyDestinationScope`; for shared drives resolves a postable peer up front.
- `checkDestination(ctx, channelID)`: new; repeats destination checks before sends, re-reading the posting right when the cache is older than 60 seconds.
- `run`: a canceled transformed upload with unsettled parts stays pending for cleanup; jobs without remote state cancel at once; sets `resolving` and `verifying` stages; uses `needsBodyPreparation`.
- Reconciliation: when no commit receipt exists, a fresh sync decides whether a commit owns the body; canceled jobs finish as canceled.
- `finish`/`stop`: use `withStatus`; messages say "copy" instead of "save".

**Pros:**
- A lost commit receipt is resolved by a fresh sync instead of staying pending.

**Cons / risks:**
- Posting-right cache can allow up to 60 seconds of sends after a right is revoked; Telegram still refuses them.

### `backend/services/file/source_copy_sync_retry_test.go` (Added, +68 -0)

**Reason:** Link import and copy fix: a transient source drive sync failure no longer fails the rest of a copy batch.

**Changes:**
- `TestSourceCopySharedSyncRetriesAfterTransientFailure`: a failed sync is tried again for the next file.
- `TestSourceCopySharedSyncRemembersRefusedSource`: a refused source stays refused without a new sync.

**Pros:**
- Pins both sides of the retry rule.

**Cons / risks:**
- None notable.

### `backend/services/file/source_copy_test.go` (Modified, +15 -4)

**Reason:** Copy to. Shared drives are now valid destinations, so the old "nonpersonal target fails" test changed; the fake needed body errors and peer kinds (supergroup shared drive copies).

**Changes:**
- `TestSourceCopyRejectsWrongAccountAndNonpersonalTarget` renamed to `TestSourceCopyRejectsWrongAccountAndUnjoinedSharedTarget`: an unjoined shared target fails with `errCopyDestinationForbidden`.
- `sourceCopyTelegram`: new `bodyErr` field to fail body sends; seeded history now records the peer kind.
- `(*sourceCopyTelegram).GetChannelMessage`: new override that ignores peer kind, so shared drive sends are found.

**Pros:**
- Keeps the existing suite valid for the wider destination rules.

**Cons / risks:**
- The fake ignoring peer kind can hide kind mismatches in tests.

### `backend/services/file/source_copy_transform.go` (Added, +577 -0)

**Reason:** Copy to. Each copy can Keep, Encrypt or Decrypt; this file stages the source plaintext, encrypts or decrypts it, verifies ciphertext and uploads it as a hidden body.

**Changes:**
- `SourceCopyKeep`, `SourceCopyEncrypt`, `SourceCopyDecrypt`: new exported choices.
- `copyStageDownloading`, `copyStageEncrypting`, `copyStageUploading`: new stages.
- `errInvalidCopyEncryption`, `errCopyEncryptionUnchecked`, `createCopyStageTemp`, `copyKeyError` (`Unwrap`), `copyPlaintext`: new.
- `sourceCopyTransform(choice)`, `validSourceCopyEncryption(choice)`, `transforms()`: new.
- `preflightCopyTransforms(ctx, items)`, `checkEncryptedDestination(ctx)`: new; refuse before any write when the destination cannot hold an encrypted body.
- `transformBodies(ctx, job)`: new; stage, optionally encrypt, upload hidden body and record receipts.
- `stopTransform`, `settleInterruptedUpload`, `recordHiddenBody`, `pinTransformedBodies`: new; recover uncertain uploads and pin uploaded documents.
- `stageCopyPlaintext`, `downloadDriveCopySource`, `downloadChatCopySource`, `downloadCopyDocument`, `openSharedDriveCopySource`: new; download sources (decrypting vault-encrypted My Drive files; shared-drive encrypted files only through the hook).
- `sealCopyBody`, `verifyCopyCiphertext`, `copySourceKey`: new; encrypt with the vault for My Drive or the hook for shared drives, then decrypt and compare before upload.
- `hashCopyStage`, `removeCopyStage`, `ignoreCopyProgress`: new helpers.

**Pros:**
- Ciphertext is verified before upload, so a bad encryption is never committed.
- A locked vault leaves the copy pending for retry after unlock.

**Cons / risks:**
- Transforms stage full files on disk and read them several times (hash, encrypt, verify).
- Decrypt produces plaintext copies of encrypted data; the UI confirmation is the only guard.

### `backend/services/file/source_copy_transform_test.go` (Added, +371 -0)

**Reason:** Copy to. Tests for Keep, Encrypt and Decrypt copies.

**Changes:**
- `TestSourceCopyKeepResendsTheSourceBody`: Keep resends the original body.
- `TestSourceCopyDecryptsMyDriveFileIntoSharedDrive`: decrypting copy into a shared drive.
- `TestSourceCopyEncryptsSharedFileIntoMyDrive`: encrypting copy into My Drive.
- `TestSourceCopyRefusesEncryptingIntoSharedDriveWithoutTheHook`: Encrypt into a shared drive is refused by default.
- `TestSourceCopyEncryptsIntoSharedDriveThroughTheHook`: with a hook, encryption goes through it.
- `TestSourceCopyRejectsInvalidSharedDriveEnvelope`: a bad envelope from the hook is refused.
- `TestSourceCopyCancelStopsRunningTransform`: cancel stops a running transform.
- `fakeSharedDriveEncryption` (`Available`, `Seal`, `Open`), `useCopyStageDir`, `useCopyVault`, `sealCopyTestBody`, `openCopyTestBody`, `sentCopyTestBody`, `assertCopyStageEmpty`, `sha256Hex`: new fixtures.

**Pros:**
- Checks the bytes actually sent, not only statuses, and that staging is cleaned up.

**Cons / risks:**
- None notable.


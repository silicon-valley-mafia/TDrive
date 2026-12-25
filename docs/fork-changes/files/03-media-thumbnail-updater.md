# Media, thumbnails and updater

This area covers the media streaming backend (`backend/media`, its `remux` package and the native player seek overlay), the thumbnail cache and generators (`backend/thumbnail`), and the self updater (`backend/updater`). Most changes connect these subsystems to the shared memory guard and the movable cache folder from the cache location feature, so video blocks, image decodes, thumbnails and update downloads respect one memory budget and the chosen cache root. A smaller set of changes are media fixes to upstream code: nested Matroska seek heads, rendition lookups with If-None-Match, a document-keyed media cache, and video thumbnails under deep cache folders.

### `backend/media/cache.go` (Modified, +235 -23)

**Reason:** Cache location and memory guard; fixes "Opening an image or streaming HLS can drop cached video blocks instead of failing for memory" and "Uploads, downloads and mount writes no longer wait forever on memory held by an idle video cache". The video block cache now charges its bytes to the shared memory budget and can give them back on demand.

**Changes:**
- `blockCache`: new fields `budget *memorylimit.Budget`, `closed bool`, `unregister func()`.
- `cacheEntry`: new fields `reservation`, `readers`, `evicted`.
- `blockLease` / `(*blockLease).Release()`: new; keeps an entry's reservation alive while a reader copies its bytes; idempotent release.
- `newBudgetedBlockCache(maxBytes, budget)`: new constructor; `newBlockCache` now wraps it with a nil budget.
- `get(key)`: now returns nothing after the cache is closed; documented as a non-owning lookup.
- `acquire(key)`: new; leases a cached block and bumps its reader count.
- `put(key, data)`: now delegates to `putReserved`.
- `putReserved(key, data, reservation)`: new; transfers a reservation to the cache, releasing it if the entry cannot be kept.
- `putReservedRefs(key, data, reservation, refs)`: new; inserts with pre-pinned reader refs, evicts LRU to fit `maxBytes`, and reserves budget (evicting more if needed).
- `releaseEntry(entry)`: new; drops one reader and releases the reservation of an evicted entry once no reader remains.
- `reserveTransient(ctx, size)`: new; admits a fetch buffer by evicting LRU blocks, then waits cancellably on the budget.
- `clear()`: new; evicts all blocks, marks the cache closed and unregisters the reclaimer.
- `registerReclaimer()` / `reclaim(need)`: new; register the cache with the budget so non-blocking admissions can evict blocks; reclaim does nothing if eviction could not make enough room.
- `evictOneLocked()` / `removeLocked(elem)`: new helpers replacing `evictLocked()` (removed).

**Pros:**
- Video cache memory is counted against the same limit as uploads, downloads and previews.
- Readers keep their charge while copying, so eviction cannot under-count live memory.
- Reclaim avoids flushing the cache when it would not help.

**Cons / risks:**
- Reference counting and lock ordering between cache and budget add complexity.
- A put can now fail silently when the budget is full, lowering cache hit rate under load.

### `backend/media/cache_reclaim_test.go` (Added, +52 -0)

**Reason:** Cache location and memory guard; tests the reclaim hook that lets image and HLS admissions drop cached video blocks.

**Changes:**
- `TestRangeCacheReclaimsForNonBlockingAdmission`: a full cache evicts only the least recently used block so `TryReserveReclaiming` succeeds, and `clear` returns the budget to zero.
- `TestRangeCacheKeepsBlocksWhenReclaimCannotHelp`: when other work holds too much budget, reclaim refuses and keeps the cached block.

**Pros:**
- Covers both the evict and the do-not-flush paths.

**Cons / risks:**
- None notable.

### `backend/media/cache_test.go` (Modified, +94 -1)

**Reason:** Cache location and memory guard; covers the budgeted block cache.

**Changes:**
- `TestBudgetedBlockCacheAggregatesLRUAcrossSessions`: one LRU and one byte cap across sessions; budget usage tracks residency; closed cache refuses new entries.
- `TestBudgetedBlockCacheEvictsWhenTransientWorkUsesBudget`: the cache yields old entries when transient work holds budget, and leaks nothing after clear.
- `TestBudgetedBlockCacheKeepsReservationUntilReaderReleasesEvictedEntry`: an evicted entry keeps its charge until its lease is released; double release is safe.

**Pros:**
- Pins the accounting rules that prevent budget leaks.

**Cons / risks:**
- None notable.

### `backend/media/external.go` (Modified, +2 -4)

**Reason:** Cache location and memory guard; external (source drive) images now go through the same budgeted admission as drive images, so a photo too large for the memory budget falls back to a resized preview.

**Changes:**
- `(*Service).OpenExternal(...)`: image admission now calls `s.admitViewerImage(ctx, session, true)` instead of `admitImage` directly, so it reserves decoded memory and can fall back to a preview.
- `OpenResult.ImagePreview`: now set for external images when a preview was used.

**Pros:**
- One admission path for drive and external images.
- Large external photos open as a preview instead of failing.

**Cons / risks:**
- External image opens may now return preview bytes instead of the original, a visible behaviour change.

### `backend/media/external_access_test.go` (Modified, +113 -0)

**Reason:** Cache location and memory guard; tests budgeted admission for external images.

**Changes:**
- `TestOpenExternalImageFallsBackToBoundedPreviewWhenOriginalExceedsPixelLimit`: an external image above the pixel limit opens as a reserved preview, keeps original metadata, and releases its reservation and bytes on close.
- `TestOpenExternalImageHoldsAndReleasesDecodeReservation`: an external image holds at least width x height x 4 bytes of budget while open and returns the budget to baseline after close.

**Pros:**
- Checks reservation lifetime end to end, including service close.

**Cons / risks:**
- Tests change the process-wide budget limit; they restore it in cleanup but cannot run in parallel with other budget tests.

### `backend/media/hls.go` (Modified, +7 -2)

**Reason:** Cache location and memory guard; "Opening an image or streaming HLS can drop cached video blocks instead of failing for memory". HLS segments are now built inside a memory reservation.

**Changes:**
- `(*Server).handleHLS`: uses `stream.SegmentBudgeted(...)` and releases the segment after writing `segment.Data`.
- `writeRemuxError`: new cases map `remux.ErrSegmentTooLarge` to HTTP 413 and `remux.ErrMemoryBudgetExceeded` to HTTP 503 with plain messages.

**Pros:**
- Segment memory is counted and freed deterministically.
- Clear status codes for oversize and low memory cases.

**Cons / risks:**
- Playback can now fail with 503 under memory pressure where it previously allocated freely.

### `backend/media/image_admission.go` (Modified, +28 -11)

**Reason:** Cache location and memory guard; image admission now reports how many decoded bytes an image needs so the caller can reserve them.

**Changes:**
- `admitImage(ctx, session, name, limits)`: now returns `(mime, pixelBytes, error)`.
- `imagePixelReservationBytes(width, height)`: new; returns width x height x 4 with overflow checks (`ErrInvalidImage` / `ErrImageTooLarge`).

**Pros:**
- Overflow-safe estimate of decoded surface size.

**Cons / risks:**
- Assumes 4 bytes per pixel; real decoders may use more or less memory.

### `backend/media/image_preview.go` (Modified, +23 -10)

**Reason:** Cache location and memory guard; viewer images reserve their decoded size against the process budget, reclaiming idle video blocks, and fall back to the resized preview when the original does not fit.

**Changes:**
- `(*Service).admitViewerImage(ctx, session, allowPreview)`: reserves decoded bytes with `memorylimit.ProcessBudget().TryReserveReclaiming`; stores it as `session.imageReservation`; on `ErrImageMemoryBudget` (or `ErrImageTooLarge`) falls back to the preview, which also gets a reservation; releases it if the context is cancelled.
- `validateImagePreview(raw)`: now returns the preview's decoded byte count as well as the error.

**Pros:**
- Large photos degrade to a preview instead of risking memory exhaustion.
- Reservation is released on every failure path.

**Cons / risks:**
- More images may be shown as previews on low memory systems.

### `backend/media/image_preview_test.go` (Modified, +52 -0)

**Reason:** Cache location and memory guard; tests the budget fallback for drive images.

**Changes:**
- `TestDirectImageBudgetPressureFallsBackToReservedPreview`: with a 1 KiB budget, a 100x100 PNG opens as an 8x8 JPEG preview with a bounded reservation, released on session and service close.

**Pros:**
- Covers the new memory-budget fallback path.

**Cons / risks:**
- Changes the process-wide budget during the test.

### `backend/media/mpv_socket_path_unix_test.go` (Added, +35 -0)

**Reason:** "Video thumbnails keep working under a deep cache folder". Tests the short socket folder fallback.

**Changes:**
- `TestMPVSocketPathStaysInShortWorkspaces`: a short workspace keeps `mpv.sock` inside it with no extra folder.
- `TestMPVSocketPathMovesOutOfDeepWorkspaces`: a deep workspace gets a separate private (0700) folder for the socket, removed by `removeMPVSocketDir`.

**Pros:**
- Pins the Unix socket length workaround.

**Cons / risks:**
- Unix only (`!windows` build tag).

### `backend/media/mpv_thumbnail_session_unix.go` (Modified, +64 -6)

**Reason:** Cache location and memory guard, plus "Video thumbnails keep working under a deep cache folder". The mpv workspace moves from the system temp folder into the selected cache folder, and the IPC socket moves to a short folder when the path would exceed the Unix socket length limit.

**Changes:**
- `mpvSocketPathLimit`: new constant (100 bytes).
- `mpvThumbnailSession`: new fields `dirInfo`, `socketDir`.
- `ensureStarted(ctx)`: creates the workspace with `createMPVThumbnailSessionWorkspace`, picks the socket with `mpvSocketPath`, and cleans both up on every failure.
- `createMPVThumbnailSessionWorkspace()`: new; `datadir.CreateCacheDir` plus a staging log entry.
- `mpvSocketPath(workspace)`: new; socket inside the workspace if short enough, else in a new `tdmpv-` temp folder.
- `removeMPVSocketDir(dir)`: new.
- `removeMPVThumbnailSessionWorkspace(dir, info)`: new; removes via `datadir.RemoveCacheDirIfSame` so only the same folder is deleted.
- `closeProcessLocked()`: uses the new removal helpers.

**Pros:**
- Thumbnail scratch data follows the user's cache location.
- Removal checks folder identity before deleting.
- Deep custom cache paths no longer break mpv thumbnails.

**Cons / risks:**
- The socket still lands in the system temp folder for deep paths.
- Workspace creation fails when the selected cache volume is unavailable, which disables video thumbnails in that state.

### `backend/media/mpv_thumbnail_session_unix_test.go` (Modified, +50 -0)

**Reason:** Cache location and memory guard; tests the mpv workspace location.

**Changes:**
- `TestMPVThumbnailSessionWorkspaceUsesSelectedCacheDirectory`: the workspace is created directly inside the selected cache folder and removed afterwards.
- `TestMPVThumbnailSessionWorkspaceFailsClosedWhenSelectedVolumeIsUnavailable`: if the cache volume marker changes, no workspace is created.

**Pros:**
- Checks the fail-closed behaviour for swapped volumes.

**Cons / risks:**
- None notable.

### `backend/media/range_reader.go` (Modified, +136 -31)

**Reason:** Cache location and memory guard, plus "The shared media cache is keyed by document, not only message" (upstream code). Block fetches now reserve memory before allocating and hand out leases instead of raw slices, and the block key names the document so a shared cache cannot mix different media.

**Changes:**
- `flight`: new fields `waiters`, `entry`, `reservation`, `completed` to track who still reads a finished fetch.
- `(*RangeReader).ReadStoredAt(...)`: copies from a `blockLease` and releases it after each copy.
- `span(...)`: now returns `*blockLease`; calls `fetch` directly.
- `block(...)`: removed (merged into `span`).
- `fetch(...)`: returns `*blockLease`; uses `cache.acquire`; registers itself as a flight waiter and drops the waiter on error or cancel.
- `leaseFromFlight(f)`, `dropFlightWaiter(f)`, `releaseFlightData(f)`: new; manage lease and reservation hand-off between a flight and its waiters.
- `flightFor(..., waiter bool)`: new `waiter` argument; returns nil if the block is already cached.
- `run(...)`: stores the block with `putReservedRefs` pinned for current waiters; keeps or releases the reservation if the cache refuses it; closes `done` under the lock.
- `fetchSpan(...)`: reserves the buffer with `cache.reserveTransient` before `make`; returns the reservation; releases it on failure.
- `docKey(ref)`: now includes peer kind, channel id, message id, document id, size and photo size type.

**Pros:**
- No block buffer is allocated before it is admitted to the budget.
- Different documents in the same message, or same ids in different peer types, cannot share cached bytes.
- Fetches waiting for memory stop on cancellation without hitting the network.

**Cons / risks:**
- Lease and waiter bookkeeping is subtle; a missed release would leak budget.
- Changing `docKey` invalidates existing in-memory cache entries (no persistent effect).
- Upstream merge conflicts likely in this core streaming file.

### `backend/media/range_reader_test.go` (Modified, +145 -4)

**Reason:** Cache location and memory guard and the document-keyed cache fix; tests budgeted range reads and the new key.

**Changes:**
- `TestRangeReaderForegroundJoinsBackgroundFlightOnTheWire`: updated to use `fetch` and release the returned lease.
- `TestRangeReaderReservesBlockBeforeFetching`: a block larger than the budget fails with `ErrReservationTooLarge` and makes no remote read.
- `TestBlockKeysSeparateDocumentsOfTheSameMessage`: replaced media, other size, photo variant and user peer get distinct keys; a refreshed file reference keeps the same key.
- `TestRangeReaderEvictsCachedBlockBeforeReservingFetch`: a full budget evicts the LRU block so a new fetch succeeds with the budget unchanged.
- `TestRangeReaderCancellationWhileWaitingForBudgetDoesNotFetch`: a fetch blocked on budget stops on cancel with no remote read and no leaked reservation.

**Pros:**
- Covers admission before network, eviction and cancellation.

**Cons / risks:**
- The cancellation test uses short sleeps and may be timing sensitive on slow CI.

### `backend/media/raw_drive.go` (Modified, +1 -1)

**Reason:** Cache location and memory guard; raw drive sessions now use the service-wide budgeted block cache.

**Changes:**
- `(*Service).openRawDrive(...)`: passes `RangeCache: s.rangeCache` in `SessionOptions`.

**Pros:**
- One shared, budgeted cache for all sessions.

**Cons / risks:**
- None notable.

### `backend/media/remux/fmp4.go` (Modified, +151 -6)

**Reason:** Cache location and memory guard; HLS fMP4 segments are bounded in size and their source and output bytes are charged to the memory budget, reclaiming idle video blocks when needed.

**Changes:**
- `maxMediaSegmentBytes` (64 MiB), `segmentFixedOverheadBytes`, `segmentPerSampleOverhead`: new constants.
- `ErrSegmentTooLarge`, `ErrMemoryBudgetExceeded`: new exported errors.
- `EncodedSegment` / `(*EncodedSegment).Release()`: new; owns segment bytes and their reservations; release runs once.
- `limitedSegmentBuffer` / `Write`: new; refuses writes past the reserved size.
- `MediaSegment(...)`: now a wrapper over `MediaSegmentBudgeted` that releases at once.
- `MediaSegmentBudgeted(...)`: new exported; uses the process budget.
- `mediaSegmentBudgeted(..., budget, sourceReservation, sourceBytes)`: new; reserves the estimated output with `TryReserveReclaiming`, encodes into the limited buffer, releases all reservations on failure.
- `estimateMediaSegmentBytes(tracks, samples, maximum)`: new; payload plus box overhead with overflow and cap checks.
- Removed an inline comment about `DecodeTime` in the sample loop.

**Pros:**
- Segment memory cannot grow past what was admitted.
- Source and output are counted together, matching the real peak.

**Cons / risks:**
- Very large segments (over 64 MiB) are now refused instead of served.
- The overhead estimate is heuristic; an underestimate fails the segment rather than growing.

### `backend/media/remux/fmp4_test.go` (Modified, +117 -0)

**Reason:** Cache location and memory guard; tests budgeted segment encoding.

**Changes:**
- `TestMediaSegmentBudgetedCountsSourceAndOutputWorkingSetsTogether`: refuses when only source or output alone would fit; holds both until release.
- `TestEstimateMediaSegmentBytesEnforcesHardCap`: estimate over the cap returns `ErrSegmentTooLarge`; otherwise exceeds the payload.
- `TestMediaSegmentBudgetReservationLivesUntilRelease`: output is charged until release; double release is safe.
- `TestMediaSegmentRejectsWhenBudgetCannotAdmitOutput`: a tiny budget refuses with no leak.
- `TestLimitedSegmentBufferDoesNotGrowBeyondReservation`: writes past the limit fail.

**Pros:**
- Covers success, refusal and release paths.

**Cons / risks:**
- None notable.

### `backend/media/remux/matroska.go` (Modified, +7 -1)

**Reason:** "Matroska files with a nested seek head play" (upstream code). After following a nested SeekHead past the clusters, the reader was beyond the current element and the skip went wrong.

**Changes:**
- `Probe(ctx, src)`: if the reader position is past the element end it seeks back to `stop`; otherwise it skips as before.

**Pros:**
- Files from muxers that write a stub front SeekHead now probe correctly.

**Cons / risks:**
- None notable.

### `backend/media/remux/matroska_seekhead_test.go` (Added, +74 -0)

**Reason:** Tests the nested SeekHead fix.

**Changes:**
- `TestProbeFollowsANestedSeekHeadAndComesBack`: rebuilds `clip.mkv` with a stub front SeekHead pointing to the real one at the end, and checks tracks and cue offsets match the original probe.

**Pros:**
- Reproduces the real-world layout from a checked-in fixture.

**Cons / risks:**
- The byte-level fixture rewrite is hard to read and depends on the fixture's SeekHead size.

### `backend/media/remux/stream.go` (Modified, +35 -1)

**Reason:** Cache location and memory guard; the source cluster range of a segment is reserved before it is read.

**Changes:**
- `(*Stream).Segment(...)`: now wraps `SegmentBudgeted` and releases at once.
- `(*Stream).SegmentBudgeted(ctx, rendition, index)`: new exported; reserves source bytes with `TryReserveReclaiming`, releases on read failure, passes the reservation into `mediaSegmentBudgeted`.
- `segmentRangeBytes(source)`: new; validates the range and caps it at `maxMediaSegmentBytes`.

**Pros:**
- Read buffers for HLS are counted before allocation.

**Cons / risks:**
- Callers must remember to release `EncodedSegment`.

### `backend/media/remux/stream_test.go` (Modified, +32 -0)

**Reason:** Tests the source range checks.

**Changes:**
- `TestSegmentRangeBytesValidatesBoundsAndCap`: valid, empty, reversed, negative start and over-cap ranges.

**Pros:**
- Table test of every boundary.

**Cons / risks:**
- None notable.

### `backend/media/service.go` (Modified, +15 -3)

**Reason:** Cache location and memory guard; the media service now owns one budgeted block cache shared by every session, registered as a reclaimer on the process budget.

**Changes:**
- `Service.rangeCache`: new field.
- `NewService(cfg)`: creates `newBudgetedBlockCache(defaultRangeCacheBytes, memorylimit.ProcessBudget())` and calls `registerReclaimer()`.
- `(*Service).open(...)`: passes `RangeCache: s.rangeCache` to sessions.
- `(*Service).Close()`: closes the server, then clears the range cache, and returns the server error.

**Pros:**
- One cache cap for all open media instead of one cache per session.
- All cache memory is returned when the service closes.

**Cons / risks:**
- Sessions now compete for one cache, so a busy stream can evict another's blocks.

### `backend/media/session.go` (Modified, +14 -3)

**Reason:** Cache location and memory guard; sessions can use the shared cache and hold an image decode reservation.

**Changes:**
- `Session.imageReservation`: new field.
- `SessionOptions.RangeCache`: new field; when set, `newSession` uses it instead of creating a private `newBlockCache`.
- `(*Session).Close()`: releases `imageReservation` outside the lock.

**Pros:**
- Image reservations are tied to session lifetime.

**Cons / risks:**
- None notable.

### `backend/media/session_cache_test.go` (Modified, +29 -0)

**Reason:** Cache location and memory guard; checks cache sharing.

**Changes:**
- `TestSessionOptionsReusesServiceRangeCacheAcrossSessions`: two sessions given the same `RangeCache` both read through that one cache.

**Pros:**
- Guards against a regression to per-session caches.

**Cons / risks:**
- None notable.

### `backend/media/types.go` (Modified, +1 -0)

**Reason:** Cache location and memory guard; new error for image decode refused by the budget.

**Changes:**
- `ErrImageMemoryBudget`: new exported error.

**Pros:**
- Lets callers tell memory refusals apart from size limits.

**Cons / risks:**
- None notable.

### `backend/media/video_thumbnails.go` (Modified, +115 -31)

**Reason:** Cache location and memory guard; video thumbnail workspaces move from the system temp folder into the selected cache folder, are tagged per data profile, and are removed only after an identity check.

**Changes:**
- `videoThumbDirMode`: removed constant.
- `videoThumbnailTempPrefixForProfile()`: new; appends a hash of the data folder path (case-folded on Windows) to `tdrive-media-thumbs-`, so one profile's cleanup cannot remove another's workspaces.
- `videoThumbnailer.dirInfo`: new field.
- `(*videoThumbnailer).ensureDir()`: re-validates an existing workspace against the cache root (same path, not a symlink, `os.SameFile`); recreates it if it was removed; creates new ones with `datadir.CreateCacheDir`.
- `removeVideoThumbnailDirIfSame(path, expected)`: new; deletes via `datadir.RemoveCacheDirIfSame`.
- `(*videoThumbnailer).Close()`: uses the identity-checked removal.
- `(*videoThumbnailer).generate(...)`: logs each frame write or failure with `datadir.LogStagingWrite`; empty output handling reordered.
- `sweepStaleVideoThumbnailDirs()`: scans the pinned cache root instead of `os.TempDir()`, only for this profile's prefix, skips symlinks, and stops on a failed identity check.

**Pros:**
- Plaintext frames stay on the user's chosen volume and are covered by cache cleanup.
- Two profiles or a portable copy sharing a cache folder do not delete each other's live workspaces.
- Removal never follows a swapped or missing volume.

**Cons / risks:**
- The comment on `videoThumbnailTempPrefixForProfile` still says workspaces stay under `os.TempDir`, which no longer matches the code.
- Old workspaces left in the system temp folder by earlier versions are no longer swept.
- More filesystem checks per thumbnail request.

### `backend/media/video_thumbnails_test.go` (Modified, +138 -0)

**Reason:** Cache location and memory guard; tests the workspace location and cleanup rules.

**Changes:**
- `TestVideoThumbnailerRecreatesWorkspaceRemovedByAnotherProcess`: a workspace deleted externally is replaced with a new folder.
- `TestVideoThumbnailerWorkspaceUsesSelectedCacheDirectory`: the workspace is created directly in the selected cache folder.
- `TestVideoThumbnailerWorkspaceFailsClosedWhenSelectedVolumeIsUnavailable`: no workspace is created after the volume marker changes.
- `TestSweepStaleVideoThumbnailDirsIsolatedByDataProfile`: two profiles get different prefixes (case-insensitive on Windows); sweeping as profile B removes only B's stale workspace.

**Pros:**
- Covers recovery, location, fail-closed and profile isolation.

**Cons / risks:**
- Tests change global `datadir` state and must not run in parallel.

### `backend/nativeplayer/seek_overlay.go` (Modified, +59 -5)

**Reason:** Cache location and memory guard; the native player seek preview decodes frames received from the frontend, so their source and output surfaces are bounded and reserved before decoding.

**Changes:**
- `maxOverlaySourcePixels` (24,000,000) and exported `MaxSeekThumbnailBytes` (8 MiB): new constants alongside `maxOverlayDimension`.
- `errSeekThumbnailMemoryBudget`: new error.
- `composeSeekThumbnail(data, width, height)`: now wraps `composeSeekThumbnailWithBudget` with the process budget.
- `composeSeekThumbnailWithBudget(...)`: new; rejects oversize input, reads the header with `image.DecodeConfig` (JPEG or PNG only), reserves compressed + source + destination bytes, then decodes and checks the format and size did not change.
- `overlaySurfaceBytes(width, height, maxPixels)`: new; overflow-safe width x height x 4.

**Pros:**
- A huge or malformed frame cannot allocate an unbounded decode surface.
- Header and decoded size are cross-checked.

**Cons / risks:**
- Seek previews are skipped under memory pressure.
- Uses `TryReserve` without reclaiming, so the video cache is not evicted for overlays.

### `backend/nativeplayer/seek_overlay_test.go` (Modified, +24 -0)

**Reason:** Tests the overlay memory reservation.

**Changes:**
- `TestComposeSeekThumbnailReservesDecodedAndOutputSurfaces`: a budget one byte short is refused with no usage left; an exact budget succeeds and returns to zero.

**Pros:**
- Pins the exact working-set formula.

**Cons / risks:**
- None notable.

### `backend/thumbnail/cache.go` (Modified, +1050 -95)

**Reason:** Cache location and memory guard. The thumbnail cache can now live on a user-chosen, possibly removable volume, so every disk operation is checked against that volume and pinned to an opened directory (`os.Root`) so that an unplugged or swapped drive cannot redirect reads, writes or deletes to another path.

**Changes:**
- `Cache`: new fields `validateDir func() error`, `maxEntries`, `pending`, `overflowBytes`, `overflowEntries`, `indexDirty`, `active`, `cond`, and test hook `removeFile`.
- `entry.fileInfo`: new; identity of the indexed file, used by `os.SameFile` checks.
- `defaultMaxCacheEntries` (65,536), `cacheTempPrefix`, `cacheDirMode`, `cacheFileMode`: new constants; `ErrCacheDisabled`, `ErrCacheEntryTooLarge`, `ErrCacheFull`: documented exported errors.
- `NewCache(dir, maxBytes)`: now wraps `NewCacheWithValidator(dir, maxBytes, nil)` (new exported), which runs a volume check before each disk operation.
- `checkDir()`, `openPinnedRoot()`, `openCacheRoot(create)`: new; open the cache folder through its parent and verify path and opened handle are the same directory before and after volume checks.
- Root-relative helpers (new): `thumbnailRelativePath`, `checkDirectoryOnRoot`, `chmodDirectoryOnRoot`, `createTempOnRoot`, `removeFileIfSameOnRoot`, `touchFileOnRoot`, `chmodFileOnRoot`, `removeFileIdentityCheck`.
- Path helpers (new): `removeRelativeFile`, `removeEmptyDirectory`, `removeIfAvailable`, `chmodDirectory`, `checkEntryParentOnRoot`, `checkEntryParent`, `checkEntryFile`, `openEntryFile`, `ensureEntryDirectory`; they reject symlinked shards and replaced files.
- `Get(key)` / `GetLimited(key, limit)`: open the entry through the pinned root, require the same file identity as indexed, read with `readCacheEntryLimited` (new; rejects short or oversize reads), and keep the index on transient I/O errors.
- `Has(key)`: checks the entry through a pinned root and file identity before reporting a hit.
- `Put(key, data)`: builds the index first, reserves bytes for the temp file, writes through the pinned root, tracks active writers, and marks the index dirty if the volume disappears mid-write.
- `Usage()`: includes overflow bytes and entries; returns zeros when the volume check fails.
- `Clear()`: waits for active writers, then deletes via `removeCacheRoot()` (new) relative to an opened parent.
- `ensureInitLocked()`: rebuilds the index after a dirty write; does not commit a partial index after a walk error or volume loss; keeps overflow totals for files it could not delete; blocks writes if stale temp files cannot be removed.
- `evictLocked`, `reserveLocked`, `entryLimit`, `removeLocked`, `forgetLocked`: changed for identity checks and the entry cap.
- `touchLocked`: removed; replaced by `touchIfCurrentLocked(...)` (new) plus `markIndexDirty()` and `forgetIfAvailable(...)` (new).

**Pros:**
- Deletes and writes cannot escape the chosen cache folder, even if the drive is swapped.
- Index stays consistent across volume loss and concurrent replacement.
- Bounded metadata for caches with millions of tiny files.

**Cons / risks:**
- The file grew from about 530 to about 1,490 lines; hard to review and maintain.
- More syscalls per Get and Has, which may slow thumbnail grids on slow drives.
- High upstream merge conflict risk if upstream touches the thumbnail cache.

### `backend/thumbnail/cache_maintenance.go` (Added, +49 -0)

**Reason:** Cache location and memory guard; Settings > Storage and the cache maintenance service can shrink the thumbnail cache and drop unused thumbnails.

**Changes:**
- `(*Cache).SetMaxBytes(maxBytes)`: new; changes the byte budget and evicts LRU entries at once; ignores non-positive values.
- `(*Cache).RemoveUnusedSince(cutoff)`: new; removes entries last used before `cutoff` and returns count and bytes freed.

**Pros:**
- Small, reuses existing eviction logic.
- Nil-safe.

**Cons / risks:**
- Holds the cache lock while removing many files, which can stall thumbnail reads during cleanup.

### `backend/thumbnail/cache_maintenance_test.go` (Added, +64 -0)

**Reason:** Tests the maintenance methods.

**Changes:**
- `TestSetMaxBytesEvictsLeastRecentlyUsed`: shrinking to 200 bytes keeps the two most recently used entries; a zero budget is ignored.
- `TestRemoveUnusedSinceFreesOldEntries`: only entries older than the cutoff are removed; a nil cache is a no-op.

**Pros:**
- Covers both methods and nil receivers.

**Cons / risks:**
- Relies on short sleeps for ordering, which can be flaky on coarse clocks.

### `backend/thumbnail/cache_test.go` (Modified, +1238 -2)

**Reason:** Cache location and memory guard; tests the pinned-root and volume-loss behaviour of the thumbnail cache.

**Changes:**
- `TestCacheEvictionPinsRootAgainstPathReplacement`, `TestCacheOpenRootPinsDirectoryAgainstPathReplacement`, `TestCacheRemoveIfAvailablePinsRootAgainstPathReplacement`, `TestCacheClearPinsParentAgainstPathReplacement`: eviction, open, removal and clear stay on the original folder when its path is replaced.
- `TestCachePutRejectsReplacedParentBeforeWriting`: Put refuses a replaced parent before writing.
- `TestCacheGetAndHasRejectEntrySymlink`, `TestCacheRemovalRejectsSymlinkedShardParent`, `TestCachePutRejectsSymlinkedShardDirectory`, `TestCacheGetRejectsSymlinkedShardParent`: symlinked entries or shard folders are refused.
- `TestCacheValidatorStopsDiskAccessAfterVolumeDisappears`: no disk access after the validator fails.
- `TestReadCacheEntryLimitedRequiresCompleteContents`: short or oversized reads are refused.
- `TestCacheHasPreservesIndexWhenVolumeValidationFailsAfterPathCheck`, `TestCachePreservesIndexWhenVolumeDisappearsDuringPathLookup`, `TestCacheRemoveLockedPreservesIndexWhenVolumeDisappearsDuringLookup`, `TestCacheHasRejectsVolumeLossWhilePinningRoot`: volume loss mid-operation keeps the index and reports a miss.
- `TestCacheDoesNotForgetConcurrentReplacementAfterLookupFailure`, `TestCacheEvictionCannotRemoveConcurrentUnindexedReplacement`, `TestCacheRejectsReplacementAtIndexedPath`, `TestCacheDoesNotTouchReplacementGeneration`: a file replaced at an indexed path is neither served, touched nor deleted.
- `TestCacheReindexesWhenTempCleanupFailsDuringVolumeLoss`, `TestCacheReindexesEntryPublishedBeforeVolumeDisappears`: the index is rebuilt after an interrupted write.
- `TestCacheBlocksWritesWhenStaleTempCannotBeRemoved`: writes are disabled while stale temp files remain.
- `TestCacheDoesNotCommitIndexWhenShardDisappearsDuringWalk`, `TestCacheDoesNotCommitPartialIndexAfterTraversalError`, `TestCacheDoesNotCommitIndexWhenVolumeDisappearsAfterWalk`: no partial index is committed.
- A helper method type (`func (r ...)`) for injecting failures was added.

**Pros:**
- Broad coverage of race and volume-loss cases that are hard to test by hand.

**Cons / risks:**
- Large test file with fault injection hooks; symlink tests may skip or behave differently on Windows.

### `backend/thumbnail/generate.go` (Modified, +46 -7)

**Reason:** Cache location and memory guard; thumbnail generation reserves the decoded source surface against the process memory budget before decoding.

**Changes:**
- `ErrMemoryBudgetExceeded`: new exported error.
- `Generate(src, maxEdge)`: overflow-safe pixel check; reserves the surface with `reservePixelSurface` and releases it after `generateDecoded`.
- `generateDecoded(src, maxEdge)`: new; the decode, scale, orient and encode step, split out for callers that already hold a reservation.
- `maxNativeSourcePixels` (200,000,000): new constant.
- `reservePixelSurface(width, height)` / `reservePixelSurfaceWithBudget(...)`: new; width x height x 4 reservation with overflow checks.
- Removed some inline comments.

**Pros:**
- Large photos cannot decode past the memory limit.
- Reservation shared with the native samplers in `local.go`.

**Cons / risks:**
- Thumbnails may be refused under memory pressure; uses `TryReserve` without reclaiming the video cache.

### `backend/thumbnail/generate_test.go` (Modified, +52 -0)

**Reason:** Tests generation reservations.

**Changes:**
- `TestGenerateRefusesDecodeWhenPixelSurfaceExceedsBudget`: a 1024x1024 header with a 1 MiB budget returns `ErrMemoryBudgetExceeded` and leaves usage unchanged.
- `TestGenerateReleasesDecodeReservationAfterDecodeFailure`: a header-only PNG fails decode and releases its reservation.
- `TestGenerateReleasesDecodeReservationAfterSuccess`: a valid PNG returns usage to baseline.

**Pros:**
- Checks release on success and failure.

**Cons / risks:**
- Changes the process-wide budget during tests.

### `backend/thumbnail/local.go` (Modified, +179 -25)

**Reason:** Cache location and memory guard, plus "Android photo thumbnails reserve memory for the reduced decode, not the full photo". Local file thumbnails now probe image dimensions natively, reserve the expected decode working set, and reserve compressed copies before reading.

**Changes:**
- `GenerateLocal(ctx, source, maxEdge)`: now delegates to `generateLocalUnderSlot` after taking the decode slot.
- `generateLocalUnderSlot(ctx, source, maxEdge)`: new; validates arguments, restores the source position, probes native dimensions for files (`nativeImageDimensionsLocal`) and reserves the surface before `generateNativeLocal`; for in-memory sources reserves 2x the compressed size before `ReadAll`, checks the length did not change, probes `nativeImageDimensionsBytes` or `image.DecodeConfig`, and reserves the surface before native or portable decode.
- `nativeSampledImageSurfaceCopies` (3) and `nativeSampledImageEncodedBufferBytes` (16 MiB): new constants.
- `reserveLocalPixelSurface(...)` / `reserveLocalPixelSurfaceWithBudget(...)`: new; for decoders that sample at decode time (JPEG, HEIC/HEIF, WebP on Android) reserve three output-sized surfaces plus 16 MiB; otherwise the full source raster.
- `generatePortableLocal(ctx, raw, maxEdge)`: reserves the surface and calls `generatePortableLocalReserved` (new), which uses `generateDecoded`.
- `checkPortablePixelLimit(cfg)`: new; extracted desktop and mobile pixel limits.

**Pros:**
- Large camera photos no longer reserve memory for the full raster when the native decoder only allocates a small sampled bitmap.
- Source changes during read are detected.

**Cons / risks:**
- The working-set constants are estimates of ImageIO and BitmapFactory internals.
- Two compressed copies are reserved even on platforms that make only one.

### `backend/thumbnail/local_android.c` (Modified, +44 -0)

**Reason:** "Android photo thumbnails reserve memory for the reduced decode, not the full photo". Adds a JNI bridge to read image dimensions without decoding.

**Changes:**
- `dimensions_binding`: new JNI binding to `GalleryImage.dimensions([BZ)[J`.
- `tdrive_android_image_dimensions(path, pathLength, encoded, width, height, sampled)`: new; calls the Java method, returns 0 with width, height and sampled flag, 2 if above 200,000,000 pixels, 1 or 3 on failure.

**Pros:**
- Metadata-only probe; cleans up JNI frames and exceptions on every path.

**Cons / risks:**
- Depends on the matching Java method in `GalleryImage.java`; the two must stay in sync.

### `backend/thumbnail/local_android.go` (Modified, +37 -0)

**Reason:** Go side of the Android dimension probe.

**Changes:**
- `nativeImageDimensionsLocal(path)`: new; probe by file path.
- `nativeImageDimensionsBytes(input)`: new; probe by bytes.
- `nativeAndroidDimensionsResult(code, width, height, sampled)`: new; maps result codes to `(width, height, known, sampled, error)`, `ErrTooLarge` above the pixel cap.

**Pros:**
- Small, cgo-contained wrapper.

**Cons / risks:**
- Android only; behaviour can only be checked on a device or emulator.

### `backend/thumbnail/local_apple.c` (Modified, +58 -2)

**Reason:** Cache location and memory guard; ImageIO metadata probe for reserving decode memory on macOS and iOS.

**Changes:**
- `source_supports_decode_time_sampling(source)`: new; true for JPEG, HEIC and HEIF; `sample_source` now uses it.
- `image_source_dimensions(source, width, height, sampled)`: new; reads pixel width and height from image properties, refuses above 200,000,000 pixels.
- `tdrive_image_dimensions(path, ...)` and `tdrive_image_dimensions_data(input, count, ...)`: new; probe by path or by bytes without copying.

**Pros:**
- No bitmap allocation to learn dimensions.

**Cons / risks:**
- Apple only; needs a macOS or iOS build to verify.

### `backend/thumbnail/local_apple.go` (Modified, +35 -0)

**Reason:** Go side of the Apple dimension probe.

**Changes:**
- `nativeImageDimensionsLocal(path)`, `nativeImageDimensionsBytes(input)`: new cgo wrappers.
- `nativeDimensionsResult(code, width, height, sampled)`: new; maps result codes and enforces the pixel cap.

**Pros:**
- Mirrors the Android wrapper.

**Cons / risks:**
- None notable.

### `backend/thumbnail/local_portable.go` (Modified, +8 -0)

**Reason:** Stub implementations so non-native builds compile.

**Changes:**
- `nativeImageDimensionsLocal`, `nativeImageDimensionsBytes`: new; always report "unknown".

**Pros:**
- Portable builds fall back to `image.DecodeConfig`.

**Cons / risks:**
- None notable.

### `backend/thumbnail/local_test.go` (Modified, +74 -0)

**Reason:** Tests local thumbnail reservations.

**Changes:**
- `TestGenerateLocalNativeMemorySource`: now raises the budget to 128 MiB above current use so the native path is not refused.
- `TestGenerateLocalRejectsDecodeWhenPixelBudgetIsUnavailable`: a 1 KiB budget refuses a 32x32 PNG with `ErrMemoryBudgetExceeded` and no leak.
- `TestGenerateReservesPixelSurfaceAndReleasesIt`: same check for `Generate`.
- `TestSampledNativePixelReservationUsesBoundedImageIOSurfaces`: a 50 MP sampled JPEG reserves 3 x 1200 x 1600 x 4 + 16 MiB; the full raster is refused by a 64 MiB budget.
- `TestNativeImageDimensionsReportsJPEGDecodeSampling`: on Apple, a JPEG probe reports 640x480, known and sampled.

**Pros:**
- Pins the sampled reservation formula.

**Cons / risks:**
- The Apple test is skipped elsewhere.

### `backend/thumbnail/poster_desktop.go` (Modified, +35 -12)

**Reason:** Cache location and memory guard; desktop video posters are decoded through the budgeted local decoder instead of reading the whole frame into memory first.

**Changes:**
- `generateVideoPoster(ctx, path, maxEdge)`: logs the workspace and frame with `datadir.LogStagingWrite`; opens the frame and calls `generateLocalUnderSlot` instead of `Generate`.
- `readSinglePosterFrame(dir)`: removed; replaced by `openSinglePosterFrame(dir)` (new), which skips non-regular and empty entries and checks that the opened file is the same as the listed one.

**Pros:**
- Frame size is checked before any bytes are read.
- Symlinked or swapped frame files are refused.

**Cons / risks:**
- Relies on the caller already holding `localDecodeSlot`.

### `backend/thumbnail/poster_desktop_test.go` (Added, +135 -0)

**Reason:** Tests the desktop poster frame handling.

**Changes:**
- `posterTestJPEG`, `withPosterDecodeSlot`: test helpers.
- `TestOpenSinglePosterFrameSkipsEmptyAndNonRegularEntries`: a folder, an empty file and a symlink are skipped; the real frame is opened.
- `TestDesktopPosterUsesBudgetedLocalFileDecode`: a frame file produces a JPEG poster.
- `TestDesktopPosterRejectsOversizedFrameBeforeReading`: a frame above `localSourceLimit` returns `ErrTooLarge` without moving the read offset.

**Pros:**
- Checks rejection happens before reading.

**Cons / risks:**
- Desktop build tags only.

### `backend/updater/cache.go` (Modified, +218 -28)

**Reason:** Cache location and memory guard, plus "The updater no longer runs without a cache folder". Update downloads now live under the selected TDrive cache folder, and every create, prune and delete is pinned to an opened directory and re-checks the cache volume.

**Changes:**
- `defaultCacheDir()`: now `<datadir.CacheDir()>/updates`; returns "" (updater disabled) when the cache folder is unavailable instead of falling back to a temp folder.
- `resolveDefaultCacheDir(...)`: removed (the user-cache and `MkdirTemp` fallback).
- `ensureCacheDir(dir)`: now wraps `ensureCacheDirWithValidator(dir, nil)` (new), which creates and chmods `updates` relative to a pinned parent and validates the volume before and after.
- `openValidatedCacheRoot(dir, validate)`: new; opens the folder as `os.Root` and checks the path still names it.
- `cacheEntries(root)`, `removeCacheEntry(root, entry, validate)`: new helpers; deletion only if the entry is unchanged; stop when the volume check fails.
- `removeCacheFileWithValidator(dir, name, validate)`: new; removes one regular payload by name with identity and volume checks.
- `pruneCache(dir, current)` / `pruneCacheExcept(dir, keep)`: now wrap new `pruneCacheWithValidator` / `pruneCacheExceptWithValidator`, which scan through the pinned root and stop on volume loss.

**Pros:**
- Updates follow the user's cache location and respect cleanup rules.
- A missing removable volume cannot make the updater delete files on the underlying mount point.

**Cons / risks:**
- If the cache folder cannot be resolved, updates are unavailable rather than using a temp folder.
- Payloads cached by earlier versions in the old user cache path are no longer reused or pruned.

### `backend/updater/cache_test.go` (Modified, +245 -59)

**Reason:** Tests the new updater cache location and volume checks.

**Changes:**
- `TestResolveDefaultCacheDirKeepsPersistentUserCache`, `TestResolveDefaultCacheDirCreatesPrivateUnpredictableFallback`, `TestResolveDefaultCacheDirFailsClosedWhenPrivateFallbackFails`: removed with `resolveDefaultCacheDir`.
- `TestDefaultCacheDirUsesCentralCacheResolver`: the default is `<cache base>/TDrive/updates`.
- `TestDefaultCacheDirFailsClosedWhenCentralCacheIsUnavailable`: returns "" when datadir disables the cache.
- `TestRemoveCacheFileWithValidatorPinsRootAgainstPathReplacement`: removal hits the opened folder, not a replacement at the same path.
- `TestNewDoesNotPruneCacheWhenSelectedVolumeIsUnavailable`: `New` keeps old payloads when the validator fails.
- `TestEnsureCacheDirWithValidatorPinsParentAgainstPathReplacement`, `TestEnsureCacheDirWithValidatorRejectsUpdatesSymlink`, `TestEnsureCacheDirWithValidatorDoesNotChmodReplacementTarget`, `TestEnsureCacheDirWithValidatorFailsBeforeCreatingDirectory`: creation refuses replaced parents, symlinks and unavailable volumes.
- `TestPruneCacheWithValidatorDoesNotDeleteWhenVolumeIsUnavailable`, `TestPruneCacheRevalidatesBeforeEachDeletion`, `TestPruneCacheExceptWithValidatorPreservesFilesWhenUnavailable`: pruning deletes nothing once the volume is gone.

**Pros:**
- Covers each fail-closed path.

**Cons / risks:**
- Several tests skip on Windows, so the Windows path has less coverage.

### `backend/updater/download.go` (Modified, +352 -18)

**Reason:** Cache location and memory guard; update downloads, verification and install hand-off run against a pinned cache root with volume checks, so a payload is never read from or written to a different filesystem after an unplug.

**Changes:**
- `openDownloadPart(part, validateCache)` / `openDownloadPartRooted(...)`: new; create the `.part` file with `O_EXCL` relative to the pinned root (replacing a stale regular partial, refusing symlinks).
- `downloadFile(...)`: now wraps `downloadFileWithValidator(...)` (new).
- `downloadFileWithLimits(...)`: now wraps `downloadFileWithLimitsAndValidator(...)` (new), which validates the volume before opening, before each body write and before publishing; renames through the root; removes the partial only if unchanged; logs the staging write with `datadir.LogStagingWrite`.
- Partial file mode changed from 0644 to 0600; on checksum mismatch the partial is removed by the deferred identity-checked cleanup instead of `os.Remove`.
- `verifyFile(path, ...)`: now wraps `verifyFileWithValidator(dir, name, ...)` (new), reading through the root and checking identity before and after hashing; refuses symlinks.
- `stageVerifiedPayloadFromCache(dir, name, installDir, wantSize, wantSHA, validate)`: new; copies the verified payload into a private `.tdrive-verified-update-*.tmp` beside the install target and re-hashes it.
- `removeStagedPayloadIfSame(path, expected)`: new.

**Pros:**
- The installer receives bytes that were hashed, not a path that could change.
- Partial downloads are private and cannot follow symlinks.

**Cons / risks:**
- Install now copies the payload once more, needing free space beside the install target.
- Much longer download path; more code to keep correct across platforms.

### `backend/updater/download_test.go` (Modified, +341 -1)

**Reason:** Tests the rooted download and staging.

**Changes:**
- `TestStageVerifiedPayloadLogsInstallTargetSeparatelyFromCache`: staging logs `updater-install-stage` with `storage=install_target` and byte count, without leaking the path or payload.
- `TestOpenDownloadPartRejectsSymlink`: an existing symlink partial is not followed.
- `TestOpenDownloadPartReplacesStaleRegularPartial`: a stale partial is replaced with fresh content.
- `TestDownloadFileStopsWritingWhenCacheVolumeDisappears`: the download stops after volume loss and leaves only the first chunk.
- `TestOpenDownloadPartPinsParentAgainstPathReplacement`: writes go to the opened folder after a path swap.
- `TestDownloadFileLeavesReplacementWhenVolumeDisappearsAfterOpen`: a replacement partial on the underlying path is not touched.
- `TestVerifyFileWithValidatorReadsOpenedRootAfterPathReplacement`: verification reads the opened folder.
- `TestVerifyFileRejectsSymlinkedPayload`: a symlinked payload fails verification.

**Pros:**
- Simulates unplug and path swaps with real files.

**Cons / risks:**
- Several tests skip on Windows.

### `backend/updater/install.go` (Modified, +13 -4)

**Reason:** Cache location and memory guard; the verified payload copy now sits in the install folder, so staging cleanup must keep it.

**Changes:**
- `verifiedPayloadStagingPrefix` (`.tdrive-verified-update-`): new constant.
- `removeStaging(dir)`: now wraps `removeStagingExcept(dir, "")`.
- `removeStagingExcept(dir, preserve)`: new; removes stale `.tdrive-update-*` and `.tdrive-verified-update-*` entries except `preserve`.

**Pros:**
- Leftover verified copies from crashed installs are cleaned up.

**Cons / risks:**
- None notable.

### `backend/updater/install_darwin.go` (Modified, +2 -2)

**Reason:** Keeps the staged payload during the macOS install.

**Changes:**
- `(darwinInstaller).Install(payload, target)`: calls `removeStagingExcept(parent, filepath.Base(payload))` instead of removing only its own staging path.

**Pros:**
- The payload copy beside the target is not deleted before use.

**Cons / risks:**
- Now also removes other stale staging entries in the parent folder, which is broader than before.

### `backend/updater/install_linux.go` (Modified, +1 -1)

**Reason:** Keeps the staged payload during the Linux install.

**Changes:**
- `(linuxInstaller).Install(payload, target)`: `removeStaging(dir)` replaced by `removeStagingExcept(dir, filepath.Base(payload))`.

**Pros:**
- Same protection as macOS and Windows.

**Cons / risks:**
- None notable.

### `backend/updater/install_test.go` (Modified, +31 -0)

**Reason:** Tests staging cleanup with a preserved payload.

**Changes:**
- `TestRemoveStagingExceptPreservesActiveVerifiedPayload`: the active verified payload and unrelated files stay; stale verified and installer staging entries are removed.

**Pros:**
- Directly checks the preserve rule.

**Cons / risks:**
- None notable.

### `backend/updater/install_windows.go` (Modified, +2 -2)

**Reason:** Keeps the staged payload during the Windows install.

**Changes:**
- `(windowsInstaller).Install(payload, target)`: calls `removeStagingExcept(dir, filepath.Base(payload))` before creating its staging folder.

**Pros:**
- The payload copy beside the target is not deleted before use.

**Cons / risks:**
- Broader cleanup of stale staging entries than before.

### `backend/updater/service.go` (Modified, +85 -21)

**Reason:** Cache location and memory guard; the updater service checks the selected cache volume at each step and installs from the private verified copy.

**Changes:**
- `Options.CacheValidator func() error`: new option.
- `New(opts)`: prunes with `pruneCacheWithValidator`.
- `(*Service).validateCacheDir()`: new.
- `Check(ctx)`: returns early with `ErrorStage = "cache"` and a message when the cache volume is unavailable, without contacting the update source.
- `resolve(ctx, release)`: verifies with `verifyFileWithValidator`, removes bad payloads with `removeCacheFileWithValidator`, prunes with `pruneCacheExceptWithValidator`.
- `setUpToDateLocked()`: removes the payload with the validated helper.
- `StartDownload()`: validates before and after `ensureCacheDirWithValidator`.
- `runDownload(...)`: uses `downloadFileWithValidator`.
- `Install()`: validates, stages the payload with `stageVerifiedPayloadFromCache`, passes the staged copy to the installer and removes it afterwards; a checksum mismatch discards the cached payload only when the volume is present; other staging failures keep the payload in `PhaseReady` with an install or cache error.

**Pros:**
- A local install-folder problem no longer throws away a verified download.
- Updates do not run against a missing cache volume.

**Cons / risks:**
- New "cache" error stage that the UI must show.
- Behaviour change: installer receives a temp copy path instead of the cache path, which platform installers must handle.

### `backend/updater/service_test.go` (Modified, +226 -9)

**Reason:** Tests the service-level cache checks and staged install.

**Changes:**
- `fakeInstaller.installHook`: new test hook.
- `TestCheckFailsClosedWhenCustomCacheVolumeIsUnavailable`: Check reports a cache error and never calls the source.
- `TestStartDownloadRejectsCustomCacheVolumeThatDisappeared`: StartDownload fails and the phase stays available.
- `TestFullLifecycle`: now expects the installer to get a private staged file beside the target, removed afterwards.
- `unmountAfterInstallInstaller`: new test type.
- `TestSetUpToDatePreservesPayloadWhenCacheVolumeIsUnavailable`: the payload is kept when the volume is gone.
- `TestInstallUsesPinnedVerifiedPayloadWhenCachePathIsReplaced`: the installer reads the verified bytes even after the cache path is swapped.
- `TestInstallKeepsReadyPayloadWhenLocalStagingDirectoryIsUnavailable`: a missing install folder leaves the phase ready with the payload kept.
- `TestInstallPreservesPayloadWhenVolumeDisappearsDuringInstaller`: the payload is not deleted if the volume disappears during install.

**Pros:**
- End-to-end coverage of the new install flow.

**Cons / risks:**
- None notable.


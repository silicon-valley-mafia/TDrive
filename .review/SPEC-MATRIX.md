# PR #2 spec verification matrix (reviewer-owned; agent updates Status/Evidence)

Sources: `silicon-valley-mafia/public-shed-1` -> `jeetrex17/TDrive/Issues/Community-2026-11-24/04-advanced-settings.md` (cache location parts) and `18-bounded-memory-encryption.md`; plus this PR's `.review/DIRECTIVE.md` / `REVIEW.md` items (RV-). Audit: reviewer 2026-12-09 09:35 UTC, code at `3281aea`. Read the spec files yourself before closing a row.

**Status:** T = implemented + tested (test fails without the code) | U = implemented, no test | P = partial | M = missing | C = contradicts | D = owner decision recorded. **Every row must be T or D before READY.** Close rows in the same commit as the code: Status + `file:line` + test name.

| ID | Requirement (short) | Src | Status | Evidence | Gap / what closes it |
|---|---|---|---|---|---|
| CL-01 | set cache location in Settings -> Storage | 04 | T | cache_location.go:141; `TestLoadCacheLocationAppliesSavedBase` | - |
| CL-02 | only where supported (desktop) | 04 | T | cache_location.go:142,108,46 | - |
| CL-03 | preference persisted safely (atomic) | 04 | T | cache_location.go:553-598; `TestReplaceCacheLocationFileFailurePreservesExistingPreference` | no parent-dir fsync after rename (B8) |
| CL-04 | sensible default + back to default | 04 | T | `TestUseDefaultCacheLocationRemovesPreference` | - |
| CL-05 | explicit, visible fallback (fail closed + startup notice) | 18 | T | `TestThumbnailCacheDoesNotFallbackWhenConfiguredDriveIsUnavailable` | - |
| CL-06 | RAM disk / custom path can hold upload staging | 18 | T | service.go:418; `TestCreateTempWithFallbackUsesConfiguredCacheRoot` | T2 manual still open |
| CL-07 | never keep recovery-critical state in volatile memory | 18 | **C** | mountcontroller/writer.go:85,105,133 | mount-write staging follows the selectable cache root; no tmpfs/RAM-disk detection. Keep mount staging on persistent storage or detect + warn/refuse |
| CL-08 | no second cache-path setting | 18 | U | `datadir.CreateCacheTemp` everywhere | one test |
| CL-09 | cache never overlaps persistent data | PR | T | `TestValidateCacheBaseRejectsPersistentDataOverlap` | - |
| CL-10 | reject mount + folders inside the old cache | T3 | T | `TestValidateCacheBaseRejectsOverlapWithCurrentCustomCache`; `TestCleanupPendingCacheLocationsPreservesActiveNestedCache` | parent/descendant overlap rejected; cleanup retains active nested cache and staged writes; run 349 Linux/Windows checks PASS |
| CL-11 | reject unwritable target at selection | edge | U | probe cache_location.go:376-405 | selection-time test |
| CL-12 | reject symlinked base / child | edge | T | `TestLoadCacheLocationRejectsSymlinkedBase` | - |
| CL-13 | volume marker; unmounted drive fails closed | PR | T | `TestLoadCacheLocationRejectsDifferentVolumeMarker` | - |
| CL-14 | old cache cleanup via crash-safe journal with retries | PR | T | `TestCleanupPendingCacheLocationsRetainsUnavailableVolume`; `TestCacheCleanupKeepsMissingVolumeUntilMountRecovery` | run 351 `48284494808` Tests/frontend + Static PASS; missing base retains zero-attempt record; permanent invalid-root still expires after five attempts; parent-dir fsync remains untested |
| CL-15 | pending mount writes in old root kept + recovered | PR | T | `TestCacheCleanupKeepsMissingVolumeUntilMountRecovery` | run 351 `48284494808`: six offline cleanup calls preserve the staged bytes + zero-attempt journal; after remount `PendingCacheStagingRoots(7)` returns the expected root and cleanup still defers for staging; this tests discoverability, not end-to-end coordinator replay |
| CL-16 | change location while transfers/mounts active | edge | U | applies after restart (cache_location.go:137-140) | test: live mount/upload keeps old root until restart |
| CL-17 | target on another volume (EXDEV) | edge | U | nothing copied/renamed across volumes | write the reason as D or one test |
| CL-18 | non-empty target folder | edge | U | only `TDrive` child + marker written | test with foreign files present (untouched after switch + cleanup) |
| CL-19 | network drive target | edge | M | none | decide warn/refuse (OWNER QUESTION) |
| CL-20 | Windows long + non-ASCII paths | edge | U | `TestValidateCacheBasePreservesWhitespaceInPath` only | `t.TempDir()+"/キャッシュ"` + >260 chars round-trip |
| CL-21 | logout with custom volume missing | T4 | P | auth/logout.go:71-80 | T4 manual |
| CL-22 | daemon uses the same preference | PR | U | daemon/server.go:148 | daemon-level test |
| MEM-01 | measure bytes per stage; benchmark report | 18 | P | `datadir.LogTempFileWrite` | report not produced |
| MEM-02 | avoid full-size intermediate write or document why | 18 | P | service.go:412-432 | document reason in docs + PR body, or stream |
| MEM-03 | peak memory bounded regardless of file size | 18 | T | `TestSendFileRejectsBeforeUploaderWhenPartWorkingSetCannotFit` | - |
| MEM-04 | bounded concurrency + buffers | 18 | T | `TestSendFileWaitsForPartWorkingSetAndCancelsWithoutLeak` | - |
| MEM-05 | large-file upload/retry/cancel/restart tests | 18 | P | unit only | large-file test under a constrained budget |
| MEM-06 | constrained-memory + Windows run; peak RSS + per-path writes | 18 | M | - | CI job or BLOCKED with steps |
| MEM-07 | TDE1 format unchanged | 18 | U | random_access.go:216,304 | golden-file test |
| MEM-08 | clear sensitive buffers (best effort, documented) | 18 | P | service.go:417 | preview plaintext buffer (download.go:241) not zeroed |
| MEM-09 | no "zero SSD writes" / "guarantee" claims | 18 | U | none found | test or grep gate |
| MEM-10 | no unbounded disk use on a RAM-disk target | 18 | P | - | free-space check before full-size ciphertext write |
| RV-01 | R1 Auto/Low/Balanced/High/Custom persisted | R1 | T | `TestMemoryLimitPreferencePersistsAcrossAppInstances` | - |
| RV-02 | Auto from RAM, desktop/mobile shares | R1 | T | `TestCalculateAutoUsesPlatformShareAndClamp` | - |
| RV-03 | Custom floor + ceiling | R1 | P | `TestCalculateCustomFloorAndCeiling` | Vitest for Custom input |
| RV-04 | show effective value + why | R1 | T | Vitest "saves a memory profile and reports the effective limit" | text says "MiB of N MiB" (cosmetic) |
| RV-05 | one shared budget before allocating | R2 | T | download.go:87,115; staging.go:194,277 | small unbudgeted buffers remain (stream.go:113,226; video_thumbnails.go:301,668; gotd.go:204) - list them in docs |
| RV-06 | over budget: wait / lower parallelism / skip with note | R2 | P | waiting only | **D-R4-4**; preview shows "too large" not a memory note (B9) |
| RV-07 | `debug.SetMemoryLimit` from effective value | R2 | T | `TestApplySetsValidatedGoSoftMemoryLimitAndTransientBudget` | check GC thrash on small limits (B7) |
| RV-08 | large files stream | R2 | T | `TestReservePhotoSnapshotSkipsWhenItCanNeverFit` | - |
| RV-09 | (a) range caches aggregate + LRU | R2a | T | `TestBudgetedBlockCacheAggregatesLRUAcrossSessions` | - |
| RV-10 | (b) image decode w*h*4 or 1600 px + note | R2b | T | `TestDirectImageBudgetPressureFallsBackToReservedPreview` | visible note untested |
| RV-11 | (c) fMP4 segments capped + charged | R2c | T | `TestMediaSegmentRejectsWhenBudgetCannotAdmitOutput` | - |
| RV-12 | (d) thumbnail decode reserves pixels | R2d | T | `TestGenerateRefusesDecodeWhenPixelSurfaceExceedsBudget` | - |
| RV-13 | R3 no leak on error/cancel | R3 | T | `TestBudgetReserveWaitsAndHonorsCancellation` | - |
| RV-14 | R3 Auto on small/large/unknown RAM | R3 | T | `TestCalculateUnknownRAMUsesSafeDefault` | - |
| RV-15 | R3 stress: more work than budget, peak <= limit, 70% reserve | R3 | P | budget_test.go:91-170; fixed `3eb1273`, Tests job green in run 48265819750 | 70% split never asserted: `Apply(Effective{100 MiB})` -> budget 70 MiB, Go soft limit 100 MiB |
| RV-16 | R3 Vitest selector + validation | R3 | P | memory-limit.test.ts | Custom: floor-1 / floor / Max / Max+1 cases |
| RV-17 | new strings via Phase B catalogs | R3 | U | - | check every new string |
| RV-18 | Bug hunt R cases | R | P | `TestBudgetLimitDecreaseBelowUsageBlocksUntilRelease` | 32-bit, D-R4-4 |
| RV-19 | Q1 both startup paths + live GUI apply | ruling | T | `TestApplyMemoryLimitPreferenceUsesSharedPersistedAutoSetting` | - |
| RV-20 | Q2 limitation text in help + PR body | ruling | P | Vitest "explains the native-memory boundary" | PR-body proposal |
| RV-21 | bindings regenerated, never hand-edited | gate | T | CI Generated bindings PASS | - |
| RV-22 | record run + R status | Q0 | T | AGENT-LOG | - |
| RV-23 | Phase A whole-diff sweep | Q | M | - | - |
| RV-24 | F7 split proposal | C | M | - | - |
| RV-25 | T1 marker broken / path missing | C | M | - | - |
| RV-26 | T2 RAM disk recreated empty | C | M | - | - |
| RV-27 | T3 mount / default cache as target | C | P | unit tests | manual + D-R4-1 |
| RV-28 | T4 logout with volume missing | C | M | - | - |
| RV-29 | T5 2 GB copy into mount: where staging lands | C | M | - | - |
| RV-30 | final PR body + READY | C | M | - | - |
| RV-31 | gofmt clean gate | gate | T | Manual gofmt-style corrections in `backend/memorylimit/limit.go`, `backend/datadir/cache_location.go`, `internal/app/cache_location.go`, `backend/datadir/cache_cleanup.go`, and `backend/services/file/service.go` | Run 367 `48301164070` on code SHA `01b2aa1`: Tests and frontend build PASS (Go tests include `TestReviewedGoFilesRemainGofmtClean`); Static and vulnerability analysis PASS; Windows daemon/mount test step PASS. |

Counts at audit: 63 = T 29, U 11, P 13, M 9, C 1.

## Phase W - cache write identification (owner 2026-12-09 18:05 IST; reviewer 12:50 UTC)

Each W row = one harness subtest asserting where every write lands (default vs custom vs temp vs next-to-destination vs data dir), bytes per category, and nothing left behind. Status starts M.

| ID | Scenario | Status | Evidence | Gap |
|---|---|---|---|---|
| W-00 | harness: env-isolated roots, before/after diff, category attribution, unknown category fails | T | `backend/datadir/writepaths_test.go`; `TestWritePathHarnessMeasuresDefaultAndCustomCacheTemp`; `TestWritePathHarnessRestoresDatadirOverrides`; run 385 Tests/frontend PASS (`backend/datadir` ok) | - |
| W-01 | small upload (default + custom) | P | `backend/datadir/writepaths_test.go`; `TestWritePathHarnessMeasuresSmallUploadDefaultAndCustom` runs `Service.Upload` with plaintext and asserts no unclassified, leftover, removed or logged staging/cache files in default and custom scenarios | exact-head CI pending |
| W-02 | multi-part upload | P | `backend/datadir/writepaths_test.go`; `TestWritePathHarnessMeasuresMultipartUploadDefaultAndCustom` uses `Service.Upload`, verifies four durable part sizes via `projection.MultipartParts`, and checks no cache/temp writes under default and custom roots | exact-head CI pending |
| W-03 | encrypted vs plain upload (ciphertext temp only in cache root) | P | `TestWritePathHarnessMeasuresEncryptedAndPlainUploadDefaultAndCustom`; plaintext writes no temp; encrypted single-part writes one `upload-ciphertext` temp in the selected default/custom cache, event bytes match TDE1 size and are removed after send | exact-head CI pending |
| W-04 | upload under Low memory profile: no extra spill files | P | `TestWritePathHarnessLowMemoryUploadDoesNotSpill`; applies desktop `ModeLow` at 256 MiB/70% transient budget and runs 1 MiB multipart `Service.Upload` under default + custom cache, asserting exact parts and zero scratch writes | exact-head CI pending |
| W-05 | upload cancelled at 0/50/99% - nothing left | P | `TestWritePathHarnessCanceledEncryptedUploadCleansCiphertextTemp`; default/custom cache x 0/50/99% encrypted-send cancellation; confirms selected-cache ciphertext temp byte count/event and no residual files or accepted Telegram messages | exact-head CI pending |
| W-06 | upload failing on Telegram side - nothing left | P | `TestWritePathHarnessTelegramFailureCleansEncryptedCiphertextTemp`; injects a definitive Telegram send failure after ciphertext staging under default + custom cache; verifies selected-cache path/bytes, no accepted send and no residual files | exact-head CI pending |
| W-07 | download file / encrypted file / folder (+ cancel leaves no .tdrive-download-*) | P | `TestWritePathHarnessCanceledDownloadRemovesDestinationLocalTemp` (plain 0/50/99%); `TestWritePathHarnessEncryptedDownloadCancellationRemovesCipherAndFinalTemps` (cipher + final temp, key zeroing, mapped `download-cipher` category and event byte counts); `TestWritePathHarnessFolderDownloadCancellationRemovesStagingAndFileTemps` (atomic final-tree visibility, folder-workspace + nested final-temp events and cleanup); default/custom cache | Run 415 `48400399597`: W-07 assertion-only failures because category mapping and folder-workspace event were not reflected; corrected in next batch commit 1/4. |
| W-08 | image preview + video range cache | P | `TestWritePathHarnessImagePreviewAndVideoRangeCacheDoNotWriteDisk`; plain + encrypted `PreviewFile` decode exact PNG bytes (encrypted TDE1 fixture created in memory, returned key zeroed); 1 MiB video range streamed twice with second response served from shared in-memory range cache (no extra Telegram reads); default/custom roots have zero disk deltas/events | exact-head CI pending |
| W-09 | image + video thumbnails | P | `TestWritePathHarnessImageAndVideoThumbnailCachesUseSelectedCache` verifies image/video thumbnail persistence, exact bytes, cache-hit reuse, selected paths and workspace accounting; `TestWritePathHarnessFailedVideoThumbnailRemovesPartialFrameAndWorkspace` injects a generator error after partial-frame write and verifies partial file removal, selected-cache workspace cleanup on Close, no persistent thumbnail entry, and both zero-byte failure/workspace events; parser handles quoted paths and unquoted paths followed by structured error fields | Run 417 `48405066064`: Linux + Windows failed only because parser handled quoted `cache_dir` but not unquoted value with trailing `error_class`/`error_type`; fixed in next-batch code commit 1/4. |
| W-10 | rendition prepare | P | `TestWritePathHarnessRenditionPreparationUsesSelectedCache`; default/custom x plain/encrypted; proves original bytes (ciphertext for encrypted) stage once in selected cache, exact byte count, durable thumbnail+preview sidecars published, retry is a no-op, and temporary sources are removed | run 394 `48356654073` on `5de8b69` exposed a vet `Fatalf` format/argument mismatch; fixed in `0e2cc24` by removing the unused extra argument. Exact-head behavior CI pending. |
| W-11 | mount copy-in 64 MiB incl. WebDAV PUT buffer (T5 in CI size) | P | `TestWritePathHarnessWebDAVPutAndMountStagingUseSelectedCache`; 64 MiB successful chunked PUT proves selected-cache buffer + mount stage coexist and exact remote bytes/hash; a second 2 MiB PUT injects remote failure after staging, recovers/discards a valid hidden receipt, asserts pinned stage + PUT buffer cleanup, one recovery/discard and no second commit; expected typed `ErrWriteUnavailable` response is HTTP 503 | Run 415 `48400399597`: injected remote-unavailable path correctly returned 503, while test expected 500; corrected in next batch commit 1/4. |
| W-12 | archive import | P | `TestWritePathHarnessMeasuresArchiveImportDefaultAndCustom` imports two ZIP entries via `Service.RunImport` for plain + encrypted modes under default + custom roots; the encrypted fixture injects a TDE1 `WriteCiphertextTemp` using `datadir.CreateCacheTemp`, selected-cache write logging, key-copy clearing and cleanup on error. Asserts plaintext extraction event bytes, encrypted Telegram metadata sizes via independent `tdcrypto.CiphertextSize`, exact selected-cache ciphertext-temp events, deterministic simultaneous plaintext extraction peak, largest per-file ciphertext-temp peak and full workspace/temp cleanup. Telegram sends are matched by uploaded filename rather than order. | run 397 order-sensitive send assertion fixed by filename; encrypted branch awaits exact-head CI. |
| W-13 | desktop photo-backup staging | P | `TestStagePhotoBackupFileMeasuresSelectedCacheAndCleanupDefaultAndCustom` asserts per-asset `photo-backup-stage` path/bytes, POSIX 0600 mode, cache_dir, no OS-temp/default-cache writes, original-source preservation and cleanup; `TestStagePhotoBackupFileCanceledDuringCopyRemovesPartialStage` cancels at the first 1 MiB writer boundary and asserts the partial resource directory is removed, exact partial-byte error event, no OS-temp/default-cache spill and unchanged source; both default + custom cache | exact-head CI pending |
| W-14 | daemon (tdrived) path, same preference (CL-22) | P | `TestDaemonLoadsSharedCacheLocationPreferenceBeforeWritingCacheFiles` persists the shared base/marker preference, invokes the same loader as `daemon.Run`, writes/removes exact-size upload temp under selected cache and leaves OS-default cache untouched; `TestDaemonMalformedCacheLocationPreferenceFailsClosedWithoutWrites` proves truncated persisted JSON emits the startup warning, retains an explicit fail-closed override, rejects cache writes and leaves default/TMP/persistent data and preference bytes unchanged | exact-head CI pending |
| W-15 | default -> custom -> restart: new writes only in new root | P | `backend/daemon/cache_location_test.go`; `TestDaemonRestartSwitchesDefaultCacheToPersistedCustomLocation` leaves a prior default-cache temp in place, clears the process-local override, reloads the persisted marker-backed preference, checks new upload temp only in custom cache, old default bytes/entry set unchanged, and cleans new temp | exact-head CI pending |
| W-16 | custom -> default | P | `backend/daemon/cache_location_test.go`; `TestDaemonSwitchesCustomCacheBackToDefault` removes the persisted preference and resets the process override, verifies new upload temp uses OS-default cache, prior custom-cache file/bytes remain untouched, and removes new default staging | exact-head CI pending |
| W-17 | custom root missing at startup: zero writes anywhere + notice | P | `backend/daemon/cache_location_test.go`; `TestDaemonMissingCustomCacheVolumeFailsClosedAndWarnsWithoutWrites` simulates removed marker-backed volume, exercises the same warning+load helper used by daemon startup, verifies cache operations fail, default/TMP roots remain untouched, mount point is not recreated, and persistent data is unchanged | exact-head CI pending |
| W-18 | custom root read-only | P | `backend/daemon/cache_location_test.go`; `TestDaemonReadOnlyCustomCacheDoesNotFallbackOrWriteTemp` marks selected base 0500 on non-Windows, verifies `CacheDir` fails to create the TDrive child, OS-default and TMP roots remain untouched, marker and preference survive unchanged | run 399 `48366084536`: Windows fails three W-14/W-15/W-16 assertions due 8.3 short-name spelling; all seven now use boolean `os.SameFile` directory identity checks, exact-head CI pending |
| W-19 | custom root full (ENOSPC) | P | `backend/datadir/writepaths_test.go`; `TestWritePathHarnessCustomCacheFullStopsEncryptedUploadWithoutFallback` injects ENOSPC at the existing `WriteCiphertextTemp` file hook after confirming the selected custom cache, asserts upload fails before Telegram send, source is unchanged and no temp/default/OS-temp files or write events are produced | exact-head CI pending; file-hook simulation (not physical quota) |
| W-20 | crash mid-upload + restart: orphan cleanup removes only owned names | P | `backend/datadir/writepaths_test.go`; `TestWritePathHarnessCrashRestartCleansOnlyOwnedCacheTemps` creates five measured TDrive orphan prefixes, reloads persisted custom-cache base+marker, calls `datadir.CleanupCacheTemps`, and proves owned names are removed while foreign.keep, marker and preference survive | run 401 `48371667802`: Windows failed after restart because it compared a TempDir 8.3 path and canonical long path as strings; fixed with `os.SameFile` directory identity in this commit, exact-head CI pending |
| W-21 | logout: cache root emptied, default + foreign files untouched | P | `backend/auth/logout_test.go`; `TestClearUserDataFullLogoutCustomCacheKeepsDefaultAndForeignFiles` covers custom-volume owned temp/staging cleanup, default-cache isolation, marker retention and foreign-file preservation | exact-head CI pending |
| W-22 | 3 uploads + 1 preview concurrently | P | `backend/datadir/writepaths_test.go`; `TestWritePathHarnessThreeConcurrentUploadsAndPreview` blocks three encrypted sends after selected-cache temp creation, completes a real image preview while sends remain blocked, and asserts all three ciphertext files coexist in the measured custom cache with no leaks | exact-head CI pending |
| W-23 | Windows: non-ASCII + >260-char custom base | P | `backend/datadir/datadir_test.go`; `TestLoadCustomCacheLocationSupportsUnicodeLongWindowsBase` creates a 12-component Unicode base >260 characters, persists/reloads it, creates a selected-cache temp, then identity-safely removes it | exact-head Windows CI pending |
| W-24 | `docs/architecture/cache-writes.md` table, drift-checked by a test | M | - | closes MEM-01 |
| W-B1 | video-thumbnail frame + Unix mpv IPC workspaces | T | `datadir.CreateCacheDir`; `TestVideoThumbnailerWorkspaceUsesSelectedCacheDirectory`; `TestVideoThumbnailerWorkspaceFailsClosedWhenSelectedVolumeIsUnavailable`; `TestMPVThumbnailSessionWorkspaceUsesSelectedCacheDirectory`; fail-closed + stale-sweep profile-isolation tests; cache-storage/media-streaming docs | run 375 `48322935188`: Tests/frontend, Static, race, Linux, Windows, Darwin, Android, Browser and Bindings PASS; iOS/WebKit cancelled; Windows Store skipped. W-09 write-inventory scenario remains separate. |
| W-B2 | per-archive extraction workspace | T | `datadir.CreateCacheDir`; selected-cache + fail-closed + multiple-archive-through-flush + corrupt-archive raw-fallback cleanup + cancellation cleanup tests; cache-storage/transfers docs | run 380 `48326956520`: Tests/frontend, Static, race, Windows, Darwin, Android, Browser, WebKit and Bindings PASS; Linux AppImage packaging alone failed on external Ubuntu mirror 404 for dbus packages; iOS cancelled; Windows Store skipped. |
| W-B3 | mountdav resume scratch workspace | T | `newResumeStoreInCache`; selected-cache placement/private mode + unavailable-volume rejection + pinned-root replacement + identity-safe close + final/intermediate deletion through pinned root + writable startup fail-closed regression; Windows POSIX-mode assertion guarded in `673607e` | run 385 `48341846881`: Tests/Static/Linux/Android/Browser/Bindings/race PASS; Windows initially failed only the unsupported POSIX-mode assertion. Run 388 `48345813216`: Tests/Static/Windows/Android/Browser/Bindings PASS after guard; run 389 `48347480564`: Tests/Static/Windows/Android/Bindings/race PASS. Linux pass is from run 385. |
| W-B4 | source-local staging next to source (service.go:478) | P | `TestStageUploadPartUsesSourceDirectoryByDefault`; `TestStageUploadPartUsesConfiguredCacheInsteadOfSourceDirectory`; `TestStageUploadPartFallsBackToCacheWhenSourceDirectoryIsUnavailable`; `TestWritePathHarnessEncryptedMultipartSourceLocalStagingAndCacheOverride` measures a live 64 KiB part in default/source-local and custom/tdrive_cache modes; cache-storage docs retain the 1,900 MiB production cap | Runs 388 `48345813216` and 389 `48347480564`: Tests/Windows pass; run 389 Static/race pass. Run 48397290508 failed before test execution on Linux/Windows because `wantStorage` was declared unused at writepaths_test.go:895; remove in next-batch commit 1. |
| W-B5 | download temps next to destination | D | docs/architecture/cache-storage.md: same-directory temporary output/parts/ciphertext preserve atomic rename and avoid cross-volume publication; failure/cancellation removes incomplete siblings; TestWritePathHarnessCanceledDownloadRemovesDestinationLocalTemp | owner decision: destination-local by design; only completed destination and journaled recovery backup may remain |
| W-B6 | mpv IPC dir, daemon socket | M | - | allow-list with reason |

## Phase Z - rigorous final testing

| ID | Check | Status | Evidence |
|---|---|---|---|
| Z-01 | fuzz: cache-base validation | M | - |
| Z-02 | fuzz: cleanup-journal decode never deletes outside owned names | M | - |
| Z-03 | fuzz: memory-limit Custom parser | M | - |
| Z-04 | mutation check: 8 critical lines named, >=4 proven on mut/ branches | M | - |
| Z-05 | 3 consecutive full CI runs green on the final head | M | - |
| Z-06 | race -count=3 over datadir, memorylimit, mountwrite, mountcontroller, services/file | M | - |
| Z-07 | manual T1-T5 steps per OS | M | - |
| Z-08 | reviewer's independent long fuzz + scenario run (reviewer fills in) | M | - |

# Every changed file

647 files differ from upstream `master` (`d1f8b257`) at `05b54353`: 284 added (A), 363 modified (M). No files were deleted or renamed. The five `docs/fork-changes/` files are added on top of that count.

| Area | Added | Modified |
| --- | --- | --- |
| Repository root and CI | 1 | 5 |
| backend/auth, core, crypto, daemon, processlock | 6 | 16 |
| backend/datadir (cache location, cleanup, staging) | 22 | 2 |
| backend/memorylimit (memory guard) | 11 | 0 |
| backend/media and nativeplayer | 3 | 26 |
| backend/mount* (mounted drive) | 2 | 32 |
| backend/projection and sync | 6 | 16 |
| backend/services/auth, encryption, folder | 3 | 5 |
| backend/services/file: link import (url_*) | 31 | 0 |
| backend/services/file: Copy to (source_copy*, shared_*) | 13 | 10 |
| backend/services/file: uploads, downloads, imports, previews | 7 | 24 |
| backend/tgclient (Telegram client) | 7 | 14 |
| backend/thumbnail | 3 | 12 |
| backend/updater | 0 | 11 |
| build (Android, iOS, Windows) | 0 | 11 |
| cmd/tdrive (CLI) | 4 | 4 |
| internal/app (desktop app services) | 30 | 30 |
| frontend/bindings (generated) | 2 | 7 |
| frontend/e2e and test config | 5 | 10 |
| frontend/src/api | 5 | 8 |
| frontend/src/modules | 40 | 34 |
| frontend/src/ui/i18n (translations) | 0 | 41 |
| frontend/src/ui (components) | 16 | 38 |
| docs/architecture | 1 | 7 |
| docs/screenshots/pr-217 | 66 | 0 |
| docs/fork-changes (this folder) | 5 | 0 |

## Repository root and CI

- M `.github/appimage-smoke.Dockerfile`
- M `.github/workflows/ci.yml`
- M `README.md`
- M `go.mod`
- M `go.sum`
- A `gofmt_test.go`

## backend/auth, core, crypto, daemon, processlock

- M `backend/auth/auth.go`
- M `backend/auth/config_test.go`
- M `backend/auth/logout.go`
- M `backend/auth/logout_test.go`
- M `backend/core/engine.go`
- A `backend/core/folder_ambiguity_test.go`
- M `backend/core/paths.go`
- M `backend/crypto/random_access.go`
- M `backend/crypto/random_access_test.go`
- M `backend/daemon/auth_drive.go`
- A `backend/daemon/cache_location_test.go`
- M `backend/daemon/client.go`
- A `backend/daemon/client_context_test.go`
- A `backend/daemon/ensure_folder_path_test.go`
- A `backend/daemon/memory_limit_test.go`
- M `backend/daemon/mount_lifecycle_test.go`
- M `backend/daemon/server.go`
- M `backend/daemon/server_commands.go`
- M `backend/daemon/server_connection.go`
- M `backend/daemon/server_dispatch.go`
- A `backend/processlock/acquire_retry_test.go`
- M `backend/processlock/lock.go`

## backend/datadir (cache location, cleanup, staging)

- A `backend/datadir/cache_cleanup.go`
- A `backend/datadir/cache_cleanup_recovery_test.go`
- A `backend/datadir/cache_location.go`
- A `backend/datadir/cache_maintenance.go`
- A `backend/datadir/cache_maintenance_test.go`
- A `backend/datadir/cache_rigor_test.go`
- M `backend/datadir/datadir.go`
- M `backend/datadir/datadir_test.go`
- A `backend/datadir/free_space_other.go`
- A `backend/datadir/free_space_unix.go`
- A `backend/datadir/free_space_windows.go`
- A `backend/datadir/integration_url_import_test.go`
- A `backend/datadir/live_temps.go`
- A `backend/datadir/logout_cache_wipe.go`
- A `backend/datadir/logout_cache_wipe_test.go`
- A `backend/datadir/mount_preferences.go`
- A `backend/datadir/mount_preferences_test.go`
- A `backend/datadir/portable.go`
- A `backend/datadir/retained_workspaces.go`
- A `backend/datadir/retained_workspaces_test.go`
- A `backend/datadir/staging.go`
- A `backend/datadir/url_import_workspace_remove.go`
- A `backend/datadir/url_import_workspace_remove_test.go`
- A `backend/datadir/writepaths_test.go`

## backend/memorylimit (memory guard)

- A `backend/memorylimit/budget.go`
- A `backend/memorylimit/budget_test.go`
- A `backend/memorylimit/detect_darwin.go`
- A `backend/memorylimit/detect_darwin_test.go`
- A `backend/memorylimit/detect_linux.go`
- A `backend/memorylimit/detect_other.go`
- A `backend/memorylimit/detect_windows.go`
- A `backend/memorylimit/limit.go`
- A `backend/memorylimit/limit_test.go`
- A `backend/memorylimit/reclaim.go`
- A `backend/memorylimit/reclaim_test.go`

## backend/media and nativeplayer

- M `backend/media/cache.go`
- A `backend/media/cache_reclaim_test.go`
- M `backend/media/cache_test.go`
- M `backend/media/external.go`
- M `backend/media/external_access_test.go`
- M `backend/media/hls.go`
- M `backend/media/image_admission.go`
- M `backend/media/image_preview.go`
- M `backend/media/image_preview_test.go`
- A `backend/media/mpv_socket_path_unix_test.go`
- M `backend/media/mpv_thumbnail_session_unix.go`
- M `backend/media/mpv_thumbnail_session_unix_test.go`
- M `backend/media/range_reader.go`
- M `backend/media/range_reader_test.go`
- M `backend/media/raw_drive.go`
- M `backend/media/remux/fmp4.go`
- M `backend/media/remux/fmp4_test.go`
- M `backend/media/remux/matroska.go`
- A `backend/media/remux/matroska_seekhead_test.go`
- M `backend/media/remux/stream.go`
- M `backend/media/remux/stream_test.go`
- M `backend/media/service.go`
- M `backend/media/session.go`
- M `backend/media/session_cache_test.go`
- M `backend/media/types.go`
- M `backend/media/video_thumbnails.go`
- M `backend/media/video_thumbnails_test.go`
- M `backend/nativeplayer/seek_overlay.go`
- M `backend/nativeplayer/seek_overlay_test.go`

## backend/mount* (mounted drive)

- M `backend/mountadapter/constructor.go`
- M `backend/mountadapter/constructor_test.go`
- M `backend/mountadapter/resolver.go`
- M `backend/mountadapter/resolver_test.go`
- M `backend/mountadapter/session.go`
- M `backend/mountadapter/session_test.go`
- A `backend/mountadapter/session_vacated_test.go`
- M `backend/mountcontroller/writer.go`
- M `backend/mountcontroller/writer_adapter_test.go`
- M `backend/mountdav/pending_create.go`
- M `backend/mountdav/pending_create_test.go`
- M `backend/mountdav/proppatch.go`
- M `backend/mountdav/put_body_buffer.go`
- M `backend/mountdav/resume.go`
- M `backend/mountdav/resume_test.go`
- M `backend/mountdav/server.go`
- M `backend/mountdav/server_lifecycle_test.go`
- M `backend/mountdav/serving.go`
- M `backend/mountdav/writes.go`
- M `backend/mountos/connector_linux.go`
- M `backend/mountos/connector_linux_test.go`
- M `backend/mountpath/path.go`
- M `backend/mountpath/path_test.go`
- M `backend/mountscratch/store.go`
- M `backend/mountscratch/store_test.go`
- M `backend/mountwrite/coordinator.go`
- M `backend/mountwrite/coordinator_test.go`
- M `backend/mountwrite/hard_delete_test.go`
- M `backend/mountwrite/operations.go`
- M `backend/mountwrite/recovery.go`
- M `backend/mountwrite/recovery_test.go`
- M `backend/mountwrite/staging.go`
- A `backend/mountwrite/staging_memory_budget_test.go`
- M `backend/mountwrite/staging_test.go`

## backend/projection and sync

- M `backend/projection/channels.go`
- M `backend/projection/gallery_timeline_cache.go`
- A `backend/projection/gallery_timeline_cancel_test.go`
- M `backend/projection/hard_delete.go`
- M `backend/projection/namespace.go`
- A `backend/projection/namespace_test.go`
- M `backend/projection/read.go`
- M `backend/projection/read_test.go`
- M `backend/projection/rebuild.go`
- M `backend/projection/restore_apply.go`
- A `backend/projection/restore_members_test.go`
- M `backend/projection/schema.go`
- A `backend/projection/search_escape_test.go`
- M `backend/projection/trash.go`
- A `backend/projection/trash_size_test.go`
- M `backend/projection/writable_apply.go`
- M `backend/projection/writable_revision_migration.go`
- M `backend/sync/difference.go`
- M `backend/sync/difference_test.go`
- M `backend/sync/initial_scan_spool.go`
- A `backend/sync/initial_scan_spool_test.go`
- M `backend/sync/sync.go`

## backend/services/auth, encryption, folder

- M `backend/services/auth/service.go`
- M `backend/services/auth/service_test.go`
- A `backend/services/encryption/password_reset.go`
- A `backend/services/encryption/password_reset_test.go`
- M `backend/services/encryption/service.go`
- M `backend/services/encryption/service_test.go`
- A `backend/services/folder/name_conflict_test.go`
- M `backend/services/folder/service.go`

## backend/services/file: link import (url_*)

- A `backend/services/file/data_url_download.go`
- A `backend/services/file/data_url_download_test.go`
- A `backend/services/file/url_acquire.go`
- A `backend/services/file/url_acquire_test.go`
- A `backend/services/file/url_archive.go`
- A `backend/services/file/url_archive_test.go`
- A `backend/services/file/url_cloud_share.go`
- A `backend/services/file/url_cloud_share_test.go`
- A `backend/services/file/url_download.go`
- A `backend/services/file/url_download_space_other.go`
- A `backend/services/file/url_download_space_unix.go`
- A `backend/services/file/url_download_space_windows.go`
- A `backend/services/file/url_download_test.go`
- A `backend/services/file/url_download_windows_test.go`
- A `backend/services/file/url_egress_proxy.go`
- A `backend/services/file/url_fuzz_test.go`
- A `backend/services/file/url_hardening_test.go`
- A `backend/services/file/url_import_limits.go`
- A `backend/services/file/url_import_limits_test.go`
- A `backend/services/file/url_import_space.go`
- A `backend/services/file/url_import_space_test.go`
- A `backend/services/file/url_media.go`
- A `backend/services/file/url_media_test.go`
- A `backend/services/file/url_playlist.go`
- A `backend/services/file/url_stress_test.go`
- A `backend/services/file/url_tools.go`
- A `backend/services/file/url_tools_test.go`
- A `backend/services/file/url_tools_unix.go`
- A `backend/services/file/url_tools_windows.go`
- A `backend/services/file/url_truncate_test.go`
- A `backend/services/file/url_workspace_track.go`

## backend/services/file: Copy to (source_copy*, shared_*)

- M `backend/services/file/shared_copy.go`
- M `backend/services/file/shared_copy_test.go`
- A `backend/services/file/shared_drive_encryption.go`
- A `backend/services/file/shared_drive_upload_test.go`
- M `backend/services/file/source_copy.go`
- M `backend/services/file/source_copy_body.go`
- A `backend/services/file/source_copy_cancel_test.go`
- M `backend/services/file/source_copy_commit.go`
- A `backend/services/file/source_copy_destination_test.go`
- A `backend/services/file/source_copy_events.go`
- A `backend/services/file/source_copy_folder.go`
- A `backend/services/file/source_copy_folder_test.go`
- M `backend/services/file/source_copy_history_test.go`
- M `backend/services/file/source_copy_journal.go`
- M `backend/services/file/source_copy_legacy_test.go`
- A `backend/services/file/source_copy_operations.go`
- A `backend/services/file/source_copy_operations_test.go`
- A `backend/services/file/source_copy_pin_test.go`
- M `backend/services/file/source_copy_run.go`
- A `backend/services/file/source_copy_sync_retry_test.go`
- M `backend/services/file/source_copy_test.go`
- A `backend/services/file/source_copy_transform.go`
- A `backend/services/file/source_copy_transform_test.go`

## backend/services/file: uploads, downloads, imports, previews

- M `backend/services/file/download.go`
- M `backend/services/file/download_file.go`
- M `backend/services/file/download_file_test.go`
- M `backend/services/file/download_staging.go`
- A `backend/services/file/file_name_conflict_test.go`
- M `backend/services/file/import.go`
- M `backend/services/file/import_batch_test.go`
- A `backend/services/file/import_name_conflict_test.go`
- M `backend/services/file/import_retry.go`
- M `backend/services/file/import_retry_test.go`
- M `backend/services/file/import_test.go`
- M `backend/services/file/import_tree.go`
- M `backend/services/file/mutations.go`
- A `backend/services/file/preview_memory_budget_test.go`
- M `backend/services/file/rendition.go`
- M `backend/services/file/rendition_prepare.go`
- M `backend/services/file/rendition_test.go`
- M `backend/services/file/resumable_download.go`
- A `backend/services/file/resumable_download_memory_budget_test.go`
- M `backend/services/file/resumable_download_run.go`
- M `backend/services/file/resumable_run.go`
- M `backend/services/file/service.go`
- A `backend/services/file/service_cache_location_test.go`
- M `backend/services/file/upload.go`
- M `backend/services/file/upload_backup.go`
- M `backend/services/file/upload_control_test.go`
- A `backend/services/file/upload_discard_mismatch_test.go`
- M `backend/services/file/upload_failures.go`
- M `backend/services/file/upload_failures_test.go`
- A `backend/services/file/upload_memory_budget_test.go`
- M `backend/services/file/upload_single.go`

## backend/tgclient (Telegram client)

- M `backend/tgclient/client.go`
- M `backend/tgclient/download.go`
- M `backend/tgclient/download_test.go`
- M `backend/tgclient/fake.go`
- M `backend/tgclient/fake_resend_media.go`
- M `backend/tgclient/fake_test.go`
- M `backend/tgclient/gotd.go`
- A `backend/tgclient/gotd_media_scope_test.go`
- M `backend/tgclient/gotd_pool.go`
- M `backend/tgclient/gotd_range.go`
- A `backend/tgclient/missing_messages_test.go`
- M `backend/tgclient/personal_drive.go`
- M `backend/tgclient/personal_drive_test.go`
- A `backend/tgclient/pool_backoff_test.go`
- M `backend/tgclient/resend_media.go`
- M `backend/tgclient/resend_media_test.go`
- A `backend/tgclient/send_msg_id_test.go`
- M `backend/tgclient/upload_media_retry.go`
- A `backend/tgclient/upload_memory_budget.go`
- A `backend/tgclient/upload_memory_budget_test.go`
- A `backend/tgclient/write_forbidden.go`

## backend/thumbnail

- M `backend/thumbnail/cache.go`
- A `backend/thumbnail/cache_maintenance.go`
- A `backend/thumbnail/cache_maintenance_test.go`
- M `backend/thumbnail/cache_test.go`
- M `backend/thumbnail/generate.go`
- M `backend/thumbnail/generate_test.go`
- M `backend/thumbnail/local.go`
- M `backend/thumbnail/local_android.c`
- M `backend/thumbnail/local_android.go`
- M `backend/thumbnail/local_apple.c`
- M `backend/thumbnail/local_apple.go`
- M `backend/thumbnail/local_portable.go`
- M `backend/thumbnail/local_test.go`
- M `backend/thumbnail/poster_desktop.go`
- A `backend/thumbnail/poster_desktop_test.go`

## backend/updater

- M `backend/updater/cache.go`
- M `backend/updater/cache_test.go`
- M `backend/updater/download.go`
- M `backend/updater/download_test.go`
- M `backend/updater/install.go`
- M `backend/updater/install_darwin.go`
- M `backend/updater/install_linux.go`
- M `backend/updater/install_test.go`
- M `backend/updater/install_windows.go`
- M `backend/updater/service.go`
- M `backend/updater/service_test.go`

## build (Android, iOS, Windows)

- M `build/android/app/src/main/AndroidManifest.xml`
- M `build/android/app/src/main/java/com/wails/app/DownloadExport.java`
- M `build/android/app/src/main/java/com/wails/app/GalleryImage.java`
- M `build/android/app/src/main/java/com/wails/app/MainActivity.java`
- M `build/android/app/src/main/java/com/wails/app/WailsBridge.java`
- M `build/android/app/src/main/java/com/wails/app/WailsForegroundService.java`
- M `build/android/app/src/main/java/com/wails/app/WailsNotificationReceiver.java`
- M `build/android/app/src/main/res/xml/backup_rules.xml`
- M `build/android/app/src/main/res/xml/data_extraction_rules.xml`
- M `build/ios/TDrivePhotoBridge.inc`
- M `build/windows/Taskfile.yml`

## cmd/tdrive (CLI)

- A `cmd/tdrive/cache.go`
- A `cmd/tdrive/cache_test.go`
- M `cmd/tdrive/help.go`
- M `cmd/tdrive/help_test.go`
- A `cmd/tdrive/import.go`
- A `cmd/tdrive/import_test.go`
- M `cmd/tdrive/machine.go`
- M `cmd/tdrive/main.go`

## internal/app (desktop app services)

- M `internal/app/app.go`
- M `internal/app/auth_startup_test.go`
- A `internal/app/browser_file_import.go`
- A `internal/app/browser_file_import_test.go`
- A `internal/app/cache_location.go`
- A `internal/app/cache_location_replace_other.go`
- A `internal/app/cache_location_replace_windows.go`
- A `internal/app/cache_location_test.go`
- A `internal/app/cache_location_unavailable_reset_test.go`
- A `internal/app/cache_maintenance.go`
- A `internal/app/cache_maintenance_test.go`
- A `internal/app/copy_runner.go`
- A `internal/app/copy_runner_test.go`
- A `internal/app/copy_to.go`
- A `internal/app/copy_to_test.go`
- M `internal/app/encryption.go`
- M `internal/app/logout.go`
- M `internal/app/media.go`
- A `internal/app/memory_limit.go`
- A `internal/app/memory_limit_test.go`
- M `internal/app/mount.go`
- A `internal/app/mount_encryption.go`
- A `internal/app/mount_encryption_test.go`
- M `internal/app/mount_test.go`
- M `internal/app/native_media.go`
- M `internal/app/native_media_test.go`
- M `internal/app/operation.go`
- M `internal/app/operation_test.go`
- A `internal/app/password_reset.go`
- A `internal/app/password_reset_test.go`
- M `internal/app/photo_backup.go`
- M `internal/app/photo_backup_staging.go`
- M `internal/app/photo_backup_test.go`
- M `internal/app/run.go`
- M `internal/app/share.go`
- M `internal/app/share_test.go`
- M `internal/app/shared_copy_test.go`
- M `internal/app/source_copy.go`
- M `internal/app/source_copy_test.go`
- M `internal/app/source_copy_work.go`
- M `internal/app/transfer_state.go`
- M `internal/app/transfer_state_test.go`
- M `internal/app/trash.go`
- M `internal/app/trash_sweep.go`
- M `internal/app/trash_test.go`
- M `internal/app/updates.go`
- M `internal/app/updates_test.go`
- M `internal/app/upload_retry_test.go`
- M `internal/app/upload_staging.go`
- A `internal/app/url_archive_import.go`
- A `internal/app/url_import_budget.go`
- A `internal/app/url_import_budget_test.go`
- A `internal/app/url_import_prefetch.go`
- A `internal/app/url_import_prefetch_test.go`
- A `internal/app/url_import_preflight.go`
- A `internal/app/url_import_preflight_test.go`
- A `internal/app/url_import_test.go`
- A `internal/app/url_import_workspaces.go`
- A `internal/app/url_telegram_post.go`
- A `internal/app/url_telegram_post_test.go`

## frontend/bindings (generated)

- A `frontend/bindings/TDrive/backend/memorylimit/index.ts`
- A `frontend/bindings/TDrive/backend/memorylimit/models.ts`
- M `frontend/bindings/TDrive/backend/services/file/index.ts`
- M `frontend/bindings/TDrive/backend/services/file/models.ts`
- M `frontend/bindings/TDrive/internal/app/app.ts`
- M `frontend/bindings/TDrive/internal/app/driveservice.ts`
- M `frontend/bindings/TDrive/internal/app/encryptionservice.ts`
- M `frontend/bindings/TDrive/internal/app/index.ts`
- M `frontend/bindings/TDrive/internal/app/models.ts`

## frontend/e2e and test config

- M `frontend/e2e/app.spec.ts`
- M `frontend/e2e/channels.spec.ts`
- A `frontend/e2e/copy-fixtures.ts`
- A `frontend/e2e/copy-to.spec.ts`
- M `frontend/e2e/failed-upload-history.spec.ts`
- M `frontend/e2e/mobile-shared-copy.spec.ts`
- A `frontend/e2e/screenshots/pages.capture.ts`
- M `frontend/e2e/settings-helpers.ts`
- M `frontend/e2e/settings.spec.ts`
- M `frontend/e2e/source-copy-dialog.spec.ts`
- M `frontend/e2e/trash.spec.ts`
- A `frontend/e2e/url-import.spec.ts`
- M `frontend/e2e/wails-mock.ts`
- A `frontend/playwright.screenshots.config.ts`
- M `frontend/tsconfig.json`

## frontend/src/api

- A `frontend/src/api.archive.test.ts`
- M `frontend/src/api.media.test.ts`
- M `frontend/src/api.ts`
- A `frontend/src/api/cache-location.ts`
- A `frontend/src/api/cache-maintenance.ts`
- M `frontend/src/api/files.ts`
- A `frontend/src/api/memory-limit.test.ts`
- A `frontend/src/api/memory-limit.ts`
- M `frontend/src/api/mount.ts`
- M `frontend/src/api/operation.ts`
- M `frontend/src/api/runtime.ts`
- M `frontend/src/api/source-copies.ts`
- M `frontend/src/api/trash.ts`

## frontend/src/modules

- M `frontend/src/main.dom.test.ts`
- A `frontend/src/modules/archive-import-model.test.ts`
- A `frontend/src/modules/archive-import-model.ts`
- M `frontend/src/modules/auth-submission.dom.test.ts`
- M `frontend/src/modules/auth.ts`
- A `frontend/src/modules/browser-file-import.test.ts`
- A `frontend/src/modules/browser-file-import.ts`
- M `frontend/src/modules/context-menu.dom.test.ts`
- M `frontend/src/modules/context-menu.ts`
- A `frontend/src/modules/copy-encryption.test.ts`
- A `frontend/src/modules/copy-encryption.ts`
- A `frontend/src/modules/copy-operation-store.ts`
- A `frontend/src/modules/drop-import-preferences.ts`
- M `frontend/src/modules/drop-overlay.dom.test.ts`
- M `frontend/src/modules/drop-overlay.ts`
- A `frontend/src/modules/drop-payload.test.ts`
- A `frontend/src/modules/drop-payload.ts`
- A `frontend/src/modules/encryption-capabilities.test.ts`
- A `frontend/src/modules/encryption-capabilities.ts`
- M `frontend/src/modules/errors.ts`
- M `frontend/src/modules/file-list.desktop.dom.test.ts`
- M `frontend/src/modules/file-list.ts`
- A `frontend/src/modules/import-clipboard.ts`
- A `frontend/src/modules/import-destination-preferences.ts`
- A `frontend/src/modules/import-destination.dom.test.ts`
- A `frontend/src/modules/import-destination.ts`
- A `frontend/src/modules/import-download-preferences.ts`
- A `frontend/src/modules/import-extras.dom.test.ts`
- A `frontend/src/modules/import-extras.ts`
- A `frontend/src/modules/import-filters.ts`
- A `frontend/src/modules/import-format-presets.ts`
- A `frontend/src/modules/import-helpers.test.ts`
- A `frontend/src/modules/import-link-history.ts`
- A `frontend/src/modules/import-retry-store.ts`
- A `frontend/src/modules/import-review-tools.dom.test.ts`
- A `frontend/src/modules/import-shortcut.ts`
- M `frontend/src/modules/modals/delete.dom.test.ts`
- M `frontend/src/modules/modals/encryption-settings.ts`
- M `frontend/src/modules/modals/file-viewer.dom.test.ts`
- M `frontend/src/modules/modals/file-viewer.ts`
- M `frontend/src/modules/modals/logout.ts`
- A `frontend/src/modules/modals/move.dom.test.ts`
- M `frontend/src/modules/modals/move.ts`
- M `frontend/src/modules/modals/preview-info-sheet.dom.test.ts`
- M `frontend/src/modules/modals/preview.ts`
- A `frontend/src/modules/modals/url-import.ts`
- A `frontend/src/modules/native-file-drop-state.test.ts`
- A `frontend/src/modules/native-file-drop-state.ts`
- A `frontend/src/modules/password-reset.test.ts`
- A `frontend/src/modules/password-reset.ts`
- M `frontend/src/modules/search.dom.test.ts`
- M `frontend/src/modules/search.ts`
- M `frontend/src/modules/source-copies.test.ts`
- M `frontend/src/modules/source-copies.ts`
- M `frontend/src/modules/transfers.android-folder.dom.test.ts`
- A `frontend/src/modules/transfers.android-retry.dom.test.ts`
- A `frontend/src/modules/transfers.archive.dom.test.ts`
- M `frontend/src/modules/transfers.dom.test.ts`
- M `frontend/src/modules/transfers.download-destination.dom.test.ts`
- M `frontend/src/modules/transfers.download.dom.test.ts`
- A `frontend/src/modules/transfers.restart-retry.dom.test.ts`
- A `frontend/src/modules/transfers.retry.dom.test.ts`
- M `frontend/src/modules/transfers.ts`
- M `frontend/src/modules/trash/controller.ts`
- M `frontend/src/modules/updates.dom.test.ts`
- M `frontend/src/modules/upload-queue.test.ts`
- M `frontend/src/modules/upload-queue.ts`
- A `frontend/src/modules/url-import-model.test.ts`
- A `frontend/src/modules/url-import-model.ts`
- A `frontend/src/modules/url-import-outcomes.test.ts`
- A `frontend/src/modules/url-import-outcomes.ts`
- M `frontend/src/modules/video/video-prefetch.test.ts`
- M `frontend/src/modules/video/video-prefetch.ts`
- M `frontend/src/types.ts`

## frontend/src/ui/i18n (translations)

- M `frontend/src/ui/i18n/catalogs/asia.ts`
- M `frontend/src/ui/i18n/catalogs/chinese.ts`
- M `frontend/src/ui/i18n/catalogs/desktop/ar.json`
- M `frontend/src/ui/i18n/catalogs/desktop/bn.json`
- M `frontend/src/ui/i18n/catalogs/desktop/de.json`
- M `frontend/src/ui/i18n/catalogs/desktop/error-copy-asia.json`
- M `frontend/src/ui/i18n/catalogs/desktop/error-copy-east-asia.json`
- M `frontend/src/ui/i18n/catalogs/desktop/error-copy-europe-mena.json`
- M `frontend/src/ui/i18n/catalogs/desktop/error-copy-west.json`
- M `frontend/src/ui/i18n/catalogs/desktop/error-copy.ts`
- M `frontend/src/ui/i18n/catalogs/desktop/es.json`
- M `frontend/src/ui/i18n/catalogs/desktop/fa.json`
- M `frontend/src/ui/i18n/catalogs/desktop/fr.json`
- M `frontend/src/ui/i18n/catalogs/desktop/he.json`
- M `frontend/src/ui/i18n/catalogs/desktop/hi.json`
- M `frontend/src/ui/i18n/catalogs/desktop/id.json`
- M `frontend/src/ui/i18n/catalogs/desktop/it.json`
- M `frontend/src/ui/i18n/catalogs/desktop/ja.json`
- M `frontend/src/ui/i18n/catalogs/desktop/ko.json`
- M `frontend/src/ui/i18n/catalogs/desktop/nl.json`
- M `frontend/src/ui/i18n/catalogs/desktop/pl.json`
- M `frontend/src/ui/i18n/catalogs/desktop/pt-BR.json`
- M `frontend/src/ui/i18n/catalogs/desktop/pt-PT.json`
- M `frontend/src/ui/i18n/catalogs/desktop/ru.json`
- M `frontend/src/ui/i18n/catalogs/desktop/surface-copy.ts`
- M `frontend/src/ui/i18n/catalogs/desktop/th.json`
- M `frontend/src/ui/i18n/catalogs/desktop/tr.json`
- M `frontend/src/ui/i18n/catalogs/desktop/uk.json`
- M `frontend/src/ui/i18n/catalogs/desktop/ur.json`
- M `frontend/src/ui/i18n/catalogs/desktop/vi.json`
- M `frontend/src/ui/i18n/catalogs/desktop/zh-CN.json`
- M `frontend/src/ui/i18n/catalogs/desktop/zh-TW.json`
- M `frontend/src/ui/i18n/catalogs/en.ts`
- M `frontend/src/ui/i18n/catalogs/europe-mena.ts`
- M `frontend/src/ui/i18n/catalogs/western-europe.ts`
- M `frontend/src/ui/i18n/catalogs/workspace/east-asia.ts`
- M `frontend/src/ui/i18n/catalogs/workspace/en.ts`
- M `frontend/src/ui/i18n/catalogs/workspace/europe-mena.ts`
- M `frontend/src/ui/i18n/catalogs/workspace/south-southeast.ts`
- M `frontend/src/ui/i18n/catalogs/workspace/west.ts`
- M `frontend/src/ui/i18n/desktop-copy.test.ts`

## frontend/src/ui (components)

- M `frontend/src/ui/AppShell.svelte`
- M `frontend/src/ui/app/AppRoot.dom.test.ts`
- M `frontend/src/ui/app/AppRoot.svelte`
- M `frontend/src/ui/app/FeatureLayer.svelte`
- M `frontend/src/ui/chrome/UploadMenu.svelte`
- M `frontend/src/ui/gallery/PhotoBackupPanel.svelte`
- A `frontend/src/ui/mobile/MobileCopyRow.svelte`
- M `frontend/src/ui/mobile/MobileResumableUploadRow.svelte`
- M `frontend/src/ui/mobile/MobileShell.svelte`
- M `frontend/src/ui/mobile/MobileTransferRow.svelte`
- M `frontend/src/ui/mobile/TransfersTab.svelte`
- M `frontend/src/ui/mobile/mobile-shell-store.ts`
- M `frontend/src/ui/mobile/shell-signals.test.ts`
- M `frontend/src/ui/mobile/transfers-tab.dom.test.ts`
- A `frontend/src/ui/modals/ArchiveImportPicker.svelte`
- M `frontend/src/ui/modals/EncryptionSettingsModal.svelte`
- M `frontend/src/ui/modals/FailedUploadsModal.svelte`
- A `frontend/src/ui/modals/ImportDestinationPicker.svelte`
- M `frontend/src/ui/modals/SourceCopyModal.svelte`
- A `frontend/src/ui/modals/UrlImportModal.svelte`
- A `frontend/src/ui/modals/failed-upload-report-history.dom.test.ts`
- A `frontend/src/ui/modals/failed-upload-report-history.ts`
- M `frontend/src/ui/modals/failed-uploads-store.test.ts`
- M `frontend/src/ui/modals/failed-uploads-store.ts`
- M `frontend/src/ui/modals/failed-uploads.dom.test.ts`
- M `frontend/src/ui/modals/modal-a11y.dom.test.ts`
- M `frontend/src/ui/modals/modal-a11y.ts`
- A `frontend/src/ui/modals/url-import-archive.dom.test.ts`
- A `frontend/src/ui/modals/url-import-destination.dom.test.ts`
- A `frontend/src/ui/modals/url-import-modal-store.ts`
- A `frontend/src/ui/modals/url-import-modal.dom.test.ts`
- A `frontend/src/ui/mount/MountEncryptionSetting.svelte`
- M `frontend/src/ui/mount/MountLetterSetting.svelte`
- A `frontend/src/ui/mount/mount-encryption-store.test.ts`
- A `frontend/src/ui/mount/mount-encryption-store.ts`
- M `frontend/src/ui/notifications/ActivityDetails.svelte`
- M `frontend/src/ui/notifications/ActivityView.svelte`
- M `frontend/src/ui/notifications/ResumableUploadRow.svelte`
- M `frontend/src/ui/notifications/activity-model.test.ts`
- M `frontend/src/ui/notifications/activity-model.ts`
- M `frontend/src/ui/notifications/failed-upload-history.ts`
- M `frontend/src/ui/notifications/upload-activity-store.ts`
- M `frontend/src/ui/selection/SelectionBar.svelte`
- A `frontend/src/ui/settings/CacheStoragePanel.svelte`
- A `frontend/src/ui/settings/PasswordResetPanel.svelte`
- M `frontend/src/ui/settings/SettingsWindow.svelte`
- A `frontend/src/ui/settings/password-reset-panel.dom.test.ts`
- M `frontend/src/ui/settings/settings-store.ts`
- M `frontend/src/ui/settings/settings-window.dom.test.ts`
- M `frontend/src/ui/updates/UpdatesPanel.svelte`
- M `frontend/src/ui/viewers/FileViewerModal.svelte`
- M `frontend/src/ui/viewers/file-viewer-store.ts`
- M `frontend/src/ui/viewers/text-viewer.dom.test.ts`
- M `frontend/src/ui/viewers/text-viewer.ts`

## docs/architecture

- M `docs/architecture/README.md`
- A `docs/architecture/cache-storage.md`
- M `docs/architecture/desktop-updates.md`
- M `docs/architecture/encryption.md`
- M `docs/architecture/media-streaming.md`
- M `docs/architecture/runtime-and-platforms.md`
- M `docs/architecture/storage-and-sync.md`
- M `docs/architecture/transfers-and-mounts.md`

## docs/screenshots/pr-217

- A `docs/screenshots/pr-217/01-sign-in-desktop.png`
- A `docs/screenshots/pr-217/01-sign-in-phone.png`
- A `docs/screenshots/pr-217/02-my-drive-desktop.png`
- A `docs/screenshots/pr-217/02-my-drive-phone.png`
- A `docs/screenshots/pr-217/03-folder-desktop.png`
- A `docs/screenshots/pr-217/03-folder-phone.png`
- A `docs/screenshots/pr-217/04-shared-drive-desktop.png`
- A `docs/screenshots/pr-217/04-shared-drive-phone.png`
- A `docs/screenshots/pr-217/05-file-copy-to-entry-desktop.png`
- A `docs/screenshots/pr-217/05-file-copy-to-entry-phone.png`
- A `docs/screenshots/pr-217/06-folder-copy-to-entry-desktop.png`
- A `docs/screenshots/pr-217/06-folder-copy-to-entry-phone.png`
- A `docs/screenshots/pr-217/07-copy-dialog-drives-desktop.png`
- A `docs/screenshots/pr-217/07-copy-dialog-drives-phone.png`
- A `docs/screenshots/pr-217/08-copy-dialog-folder-picker-desktop.png`
- A `docs/screenshots/pr-217/08-copy-dialog-folder-picker-phone.png`
- A `docs/screenshots/pr-217/09-copy-encrypt-disabled-shared-desktop.png`
- A `docs/screenshots/pr-217/09-copy-encrypt-disabled-shared-phone.png`
- A `docs/screenshots/pr-217/10-copy-decrypt-confirm-desktop.png`
- A `docs/screenshots/pr-217/10-copy-decrypt-confirm-phone.png`
- A `docs/screenshots/pr-217/11-copy-started-desktop.png`
- A `docs/screenshots/pr-217/11-copy-started-phone.png`
- A `docs/screenshots/pr-217/12-activity-copy-running-desktop.png`
- A `docs/screenshots/pr-217/12-activity-copy-running-phone.png`
- A `docs/screenshots/pr-217/13-activity-copy-details-desktop.png`
- A `docs/screenshots/pr-217/13-activity-copy-details-phone.png`
- A `docs/screenshots/pr-217/14-activity-copy-failed-desktop.png`
- A `docs/screenshots/pr-217/14-activity-copy-failed-phone.png`
- A `docs/screenshots/pr-217/15-media-gallery-desktop.png`
- A `docs/screenshots/pr-217/15-media-gallery-phone.png`
- A `docs/screenshots/pr-217/16-albums-desktop.png`
- A `docs/screenshots/pr-217/16-albums-phone.png`
- A `docs/screenshots/pr-217/17-preview-desktop.png`
- A `docs/screenshots/pr-217/17-preview-phone.png`
- A `docs/screenshots/pr-217/18-trash-desktop.png`
- A `docs/screenshots/pr-217/18-trash-phone.png`
- A `docs/screenshots/pr-217/19-settings-account-desktop.png`
- A `docs/screenshots/pr-217/20-settings-imports-desktop.png`
- A `docs/screenshots/pr-217/21-settings-appearance-desktop.png`
- A `docs/screenshots/pr-217/22-settings-language-desktop.png`
- A `docs/screenshots/pr-217/23-settings-backup-desktop.png`
- A `docs/screenshots/pr-217/24-settings-encryption-desktop.png`
- A `docs/screenshots/pr-217/25-settings-mount-desktop.png`
- A `docs/screenshots/pr-217/26-settings-updates-desktop.png`
- A `docs/screenshots/pr-217/27-settings-storage-desktop.png`
- A `docs/screenshots/pr-217/28-account-phone.png`
- A `docs/screenshots/pr-217/29-account-appearance-phone.png`
- A `docs/screenshots/pr-217/30-account-backup-phone.png`
- A `docs/screenshots/pr-217/31-account-encryption-phone.png`
- A `docs/screenshots/pr-217/32-url-import-desktop.png`
- A `docs/screenshots/pr-217/33-url-import-encrypt-desktop.png`
- A `docs/screenshots/pr-217/34-encryption-reset-new-vault-desktop.png`
- A `docs/screenshots/pr-217/35-encryption-reset-rewrap-desktop.png`
- A `docs/screenshots/pr-217/36-telegram-channel-desktop.png`
- A `docs/screenshots/pr-217/36-telegram-channel-phone.png`
- A `docs/screenshots/pr-217/37-upload-queue-desktop.png`
- A `docs/screenshots/pr-217/37-upload-queue-phone.png`
- A `docs/screenshots/pr-217/38-join-drive-desktop.png`
- A `docs/screenshots/pr-217/38-join-drive-phone.png`
- A `docs/screenshots/pr-217/39-create-drive-desktop.png`
- A `docs/screenshots/pr-217/39-create-drive-phone.png`
- A `docs/screenshots/pr-217/40-search-desktop.png`
- A `docs/screenshots/pr-217/41-tab-transfers-phone.png`
- A `docs/screenshots/pr-217/42-drive-switcher-phone.png`
- A `docs/screenshots/pr-217/43-upload-menu-phone.png`
- A `docs/screenshots/pr-217/INDEX.md`

## docs/fork-changes (this folder)

- A `docs/fork-changes/README.md`
- A `docs/fork-changes/FEATURES.md`
- A `docs/fork-changes/FIXES.md`
- A `docs/fork-changes/FILES.md`
- A `docs/fork-changes/BUILD-AND-CI.md`

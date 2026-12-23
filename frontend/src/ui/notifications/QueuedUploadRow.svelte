<script lang="ts">
    import { desktopCopy, desktopLocale } from '../i18n/desktop-copy';
    import ClockIcon from '@lucide/svelte/icons/clock';
    import XIcon from '@lucide/svelte/icons/x';
    import type { UploadActivity } from './upload-activity-store';
    import { fileCountLabel } from './activity-model';
    import { removeQueuedUpload } from '../../modules/upload-queue';

    interface Props { batch: UploadActivity; onOpen: () => void; mobile?: boolean }
    let { batch, onOpen, mobile = false }: Props = $props();
</script>

<div class="notif-row queued-upload-row" class:mobile lang={$desktopLocale} role="listitem">
    <span class="notif-row-icon" aria-hidden="true"><ClockIcon size={14} strokeWidth={2} /></span>
    <div class="notif-row-body">
        <div class="notif-row-title"><button class="queued-upload-name" type="button" onclick={onOpen}>{batch.name}</button></div>
        <div class="notif-row-sub">{$desktopCopy('Queued · {files} · {destination}', { files: fileCountLabel(batch.fileCount, $desktopCopy), destination: batch.destination })}</div>
    </div>
    <div class="queued-upload-actions">
        <button class="notif-row-cancel" type="button" aria-label={$desktopCopy('Remove {name} from queue', { name: batch.name })} onclick={() => removeQueuedUpload(batch.id)}>
            <XIcon size={14} strokeWidth={2} aria-hidden="true" />
        </button>
    </div>
</div>

<style>
    .queued-upload-row { grid-template-columns: 22px minmax(0, 1fr) auto; }
    .notif-row-icon { color: var(--color-text-muted); }
    .queued-upload-name { max-width: 100%; padding: 0; border: 0; background: transparent; color: inherit; font: inherit; text-align: left; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; cursor: pointer; }
    .queued-upload-actions { display: flex; align-items: center; gap: var(--space-1); }
    .queued-upload-actions .notif-row-cancel { display: inline-flex; align-items: center; justify-content: center; cursor: pointer; }
    .queued-upload-name:focus-visible, .queued-upload-actions .notif-row-cancel:focus-visible { outline: 2px solid var(--color-accent); outline-offset: 2px; }
    .mobile { padding: var(--space-3) var(--space-4); background: transparent; border-radius: 0; }
    .mobile .queued-upload-actions .notif-row-cancel { width: 40px; height: 40px; }
</style>

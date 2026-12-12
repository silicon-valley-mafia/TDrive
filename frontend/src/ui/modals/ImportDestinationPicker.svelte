<script lang="ts">
    import ChevronLeftIcon from '@lucide/svelte/icons/chevron-left';
    import ChevronRightIcon from '@lucide/svelte/icons/chevron-right';
    import FolderIcon from '@lucide/svelte/icons/folder';
    import { onMount } from 'svelte';
    import { desktopCopy } from '../i18n/desktop-copy';
    import {
        createImportDestinationFolder,
        listImportDestinationFolders,
        recentImportDestinations,
        type ImportDestinationDrive,
        type RememberedDestination,
    } from '../../modules/import-destination';
    import { humanizeBackendError } from '../../modules/errors';
    import type { ImportDestinationChoice, ImportDestinationEntry } from './url-import-modal-store';

    interface Props {
        choice: ImportDestinationChoice;
        /** The drive the import currently goes to (the open drive). */
        driveId: number;
        /** Drives offered in the drive menu; one entry or none hides it. */
        drives?: readonly ImportDestinationDrive[];
        onSwitchDrive?: (driveId: number) => Promise<void>;
        onDone: (choice: ImportDestinationChoice) => void;
        onCancel: () => void;
    }

    let { choice, driveId, drives = [], onSwitchDrive, onDone, onCancel }: Props = $props();

    // Browsing starts where the import currently points; nothing changes
    // until the user picks "Save here".
    let path = $state<ImportDestinationEntry[]>([]);
    let folders = $state<ImportDestinationEntry[]>([]);
    let status = $state<'loading' | 'ready' | 'error'>('loading');
    let recents = $state<RememberedDestination[]>([]);
    let naming = $state(false);
    let newName = $state('');
    let creating = $state(false);
    let folderError = $state('');
    let switching = $state(false);
    let driveError = $state('');
    let epoch = 0;
    let browsedDrive = 0;

    const currentID = $derived(path[path.length - 1]?.id ?? '');
    const currentName = $derived(path[path.length - 1]?.name ?? choice.driveTitle);
    const busy = $derived(creating || switching);

    function recentLabel(entry: RememberedDestination): string {
        const names = entry.path.map((segment) => segment.name).filter(Boolean);
        return names.length ? names.join(' / ') : choice.driveTitle;
    }

    // Start (again) whenever the review points at another drive.
    $effect(() => {
        if (driveId === browsedDrive) return;
        browsedDrive = driveId;
        recents = recentImportDestinations(driveId);
        naming = false;
        folderError = '';
        void browse([...choice.path]);
    });

    async function changeDrive(next: number): Promise<void> {
        if (!onSwitchDrive || next === driveId || switching) return;
        switching = true;
        driveError = '';
        try {
            await onSwitchDrive(next);
        } catch (error) {
            driveError = humanizeBackendError(error);
        } finally {
            switching = false;
        }
    }

    async function createFolder(event: SubmitEvent): Promise<void> {
        event.preventDefault();
        if (creating) return;
        creating = true;
        folderError = '';
        try {
            const created = await createImportDestinationFolder(newName, currentID, driveId);
            naming = false;
            newName = '';
            await browse([...path, created]);
        } catch (error) {
            folderError = humanizeBackendError(error);
        } finally {
            creating = false;
        }
    }

    async function browse(next: ImportDestinationEntry[]): Promise<void> {
        const mine = ++epoch;
        path = next;
        status = 'loading';
        try {
            const listed = await listImportDestinationFolders(next[next.length - 1]?.id ?? '');
            if (mine !== epoch) return;
            folders = listed;
            status = 'ready';
        } catch {
            if (mine !== epoch) return;
            folders = [];
            status = 'error';
        }
    }

    onMount(() => () => { epoch += 1; });

    function save(): void {
        onDone({ driveTitle: choice.driveTitle, parentID: currentID, path: [...path] });
    }
</script>

<section class="import-destination" aria-labelledby="import-destination-title">
    <h4 id="import-destination-title">{$desktopCopy('Choose where to save')}</h4>
    {#if onSwitchDrive && drives.length > 1}
        <label class="import-destination-drive">
            <span>{$desktopCopy('Drive')}</span>
            <select
                id="import-destination-drive"
                value={String(driveId)}
                disabled={busy}
                onchange={(event) => void changeDrive(Number(event.currentTarget.value))}
            >
                {#each drives as drive (drive.id)}
                    <option value={String(drive.id)}>{drive.title}{drive.kind === 'shared' ? ` · ${$desktopCopy('Shared drive')}` : ''}</option>
                {/each}
            </select>
        </label>
        {#if switching}<p class="import-destination-help" aria-live="polite">{$desktopCopy('Opening drive…')}</p>{/if}
        {#if driveError}<p class="import-destination-error" role="alert">{driveError}</p>{/if}
    {/if}
    {#if recents.length}
        <div class="import-destination-recents" role="group" aria-label={$desktopCopy('Recent destinations')}>
            <span class="import-destination-recents-label">{$desktopCopy('Recent')}</span>
            {#each recents as recent (recent.parentID)}
                <button
                    type="button"
                    class="import-destination-recent"
                    title={recentLabel(recent)}
                    disabled={busy || recent.parentID === currentID}
                    onclick={() => void browse(recent.path.map((entry) => ({ ...entry })))}
                >{recentLabel(recent)}</button>
            {/each}
        </div>
    {/if}
    <div class="import-destination-nav">
        <button
            type="button"
            class="import-destination-back"
            aria-label={$desktopCopy('Back')}
            disabled={path.length === 0}
            onclick={() => void browse(path.slice(0, -1))}
        >
            <ChevronLeftIcon size={16} strokeWidth={2} aria-hidden="true" />
        </button>
        <div class="import-destination-crumbs" id="import-destination-crumbs">
            <button type="button" class="import-destination-crumb" disabled={path.length === 0} onclick={() => void browse([])}>
                {choice.driveTitle}
            </button>
            {#each path as segment, index (segment.id)}
                <span class="import-destination-sep" aria-hidden="true">/</span>
                <button
                    type="button"
                    class="import-destination-crumb"
                    disabled={index === path.length - 1}
                    onclick={() => void browse(path.slice(0, index + 1))}
                >
                    {segment.name}
                </button>
            {/each}
        </div>
    </div>

    <div class="import-destination-list" id="import-destination-list" aria-busy={status === 'loading'}>
        {#if status === 'loading'}
            <p class="import-destination-empty">{$desktopCopy('Loading folders…')}</p>
        {:else if status === 'error'}
            <p class="import-destination-empty" role="alert">
                {$desktopCopy('Could not load folders.')}
                <button type="button" class="secondary-btn" onclick={() => void browse(path)}>{$desktopCopy('Try again')}</button>
            </p>
        {:else if folders.length === 0}
            <p class="import-destination-empty">{$desktopCopy('No folders here.')}</p>
        {:else}
            {#each folders as folder (folder.id)}
                <button type="button" class="import-destination-item" onclick={() => void browse([...path, folder])}>
                    <FolderIcon size={16} strokeWidth={2} aria-hidden="true" />
                    <span class="import-destination-name">{folder.name}</span>
                    <ChevronRightIcon size={16} strokeWidth={2} aria-hidden="true" />
                </button>
            {/each}
        {/if}
    </div>

    {#if naming}
        <form class="import-destination-new" onsubmit={createFolder}>
            <input
                id="import-destination-new-name"
                type="text"
                maxlength="255"
                autocomplete="off"
                aria-label={$desktopCopy('New folder name')}
                placeholder={$desktopCopy('New folder name')}
                bind:value={newName}
                disabled={creating}
            />
            <button type="submit" class="primary-btn" id="import-destination-create" disabled={creating || !newName.trim()}>
                {$desktopCopy(creating ? 'Creating…' : 'Create')}
            </button>
            <button type="button" class="secondary-btn" disabled={creating} onclick={() => { naming = false; newName = ''; folderError = ''; }}>{$desktopCopy('Cancel')}</button>
        </form>
    {/if}
    {#if folderError}<p class="import-destination-error" role="alert">{folderError}</p>{/if}

    {#if onSwitchDrive && drives.length > 1}
        <p class="import-destination-help">
            {$desktopCopy('Choosing another drive opens it in TDrive. Uploading to a shared drive needs permission to post there.')}
        </p>
    {:else}
        <p class="import-destination-help">
            {$desktopCopy('Imports go into the open drive. To save to another drive, cancel and switch drives first.')}
        </p>
    {/if}

    <div class="import-destination-actions">
        {#if !naming}
            <button type="button" class="secondary-btn import-destination-new-btn" id="import-destination-new" disabled={busy || status === 'loading'} onclick={() => { naming = true; folderError = ''; }}>{$desktopCopy('New folder')}</button>
        {/if}
        <button type="button" class="secondary-btn" id="import-destination-cancel" disabled={switching} onclick={onCancel}>{$desktopCopy('Back to import')}</button>
        <button type="button" class="primary-btn" id="import-destination-save" disabled={busy} onclick={save}>
            {$desktopCopy('Save to "{name}"', { name: currentName })}
        </button>
    </div>
</section>

<style>
    .import-destination { display: grid; gap: var(--space-2); min-width: 0; }
    .import-destination h4 { margin: 0; font-size: var(--type-sm); font-weight: var(--weight-semibold); }
    .import-destination-nav { display: flex; align-items: center; gap: var(--space-1); min-width: 0; }
    .import-destination-back {
        display: inline-flex; align-items: center; justify-content: center; flex: none;
        width: 28px; height: 28px; border: 1px solid var(--color-border); border-radius: var(--radius-sm);
        background: var(--color-surface-1); color: var(--color-text); cursor: pointer;
    }
    .import-destination-back:disabled { opacity: 0.5; cursor: default; }
    .import-destination-crumbs { display: flex; flex-wrap: wrap; align-items: center; gap: 2px; min-width: 0; font-size: var(--type-sm); }
    .import-destination-crumb { border: 0; padding: 2px var(--space-1); background: transparent; color: var(--color-accent, var(--color-text)); cursor: pointer; max-width: 16rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .import-destination-crumb:disabled { color: var(--color-text); font-weight: var(--weight-semibold); cursor: default; }
    .import-destination-sep { color: var(--color-text-muted); }
    .import-destination-list {
        display: grid; align-content: start; max-height: 240px; min-height: 120px; overflow: auto;
        border: 1px solid var(--color-border); border-radius: var(--radius-md);
    }
    .import-destination-item {
        display: flex; align-items: center; gap: var(--space-2); min-width: 0; width: 100%;
        border: 0; border-bottom: 1px solid var(--color-border); padding: var(--space-2) var(--space-3);
        background: transparent; color: var(--color-text); font: inherit; font-size: var(--type-sm); text-align: start; cursor: pointer;
    }
    .import-destination-item:hover { background: var(--color-surface-2, var(--color-surface-1)); }
    .import-destination-item:focus-visible, .import-destination-crumb:focus-visible, .import-destination-back:focus-visible { outline: none; box-shadow: var(--focus-ring); }
    .import-destination-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .import-destination-empty { margin: 0; padding: var(--space-3); color: var(--color-text-muted); font-size: var(--type-sm); }
    .import-destination-help { margin: 0; color: var(--color-text-muted); font-size: var(--type-xs); line-height: var(--leading-normal); }
    .import-destination-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--space-2); }
    .import-destination-new-btn { margin-inline-end: auto; }
    .import-destination-error { margin: 0; color: var(--color-danger); font-size: var(--type-xs); }
    .import-destination-drive { display: flex; align-items: center; gap: var(--space-2); font-size: var(--type-sm); }
    .import-destination-drive span { color: var(--color-text-soft); font-weight: var(--weight-medium); }
    .import-destination-drive select, .import-destination-new input {
        min-width: 0; border: 1px solid var(--color-border); border-radius: var(--radius-sm);
        padding: var(--space-1) var(--space-2); background: var(--color-surface-1); color: var(--color-text); font: inherit; font-size: var(--type-sm);
    }
    .import-destination-drive select { flex: 1 1 auto; }
    .import-destination-new { display: flex; flex-wrap: wrap; gap: var(--space-2); }
    .import-destination-new input { flex: 1 1 12rem; }
    .import-destination-drive select:focus-visible, .import-destination-new input:focus-visible, .import-destination-recent:focus-visible { outline: none; box-shadow: var(--focus-ring); }
    .import-destination-recents { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1); font-size: var(--type-xs); }
    .import-destination-recents-label { color: var(--color-text-soft); }
    .import-destination-recent {
        max-width: 14rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
        border: 1px solid var(--color-border); border-radius: 999px; padding: 2px var(--space-2);
        background: var(--color-surface-1); color: var(--color-text); font: inherit; cursor: pointer;
    }
    .import-destination-recent:disabled { opacity: 0.6; cursor: default; }
</style>

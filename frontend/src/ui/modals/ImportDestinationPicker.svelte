<script lang="ts">
    import ChevronLeftIcon from '@lucide/svelte/icons/chevron-left';
    import ChevronRightIcon from '@lucide/svelte/icons/chevron-right';
    import FolderIcon from '@lucide/svelte/icons/folder';
    import { onMount } from 'svelte';
    import { desktopCopy } from '../i18n/desktop-copy';
    import { listImportDestinationFolders } from '../../modules/import-destination';
    import type { ImportDestinationChoice, ImportDestinationEntry } from './url-import-modal-store';

    interface Props {
        choice: ImportDestinationChoice;
        onDone: (choice: ImportDestinationChoice) => void;
        onCancel: () => void;
    }

    let { choice, onDone, onCancel }: Props = $props();

    // Browsing starts where the import currently points; nothing changes
    // until the user picks "Save here".
    let path = $state<ImportDestinationEntry[]>([]);
    let folders = $state<ImportDestinationEntry[]>([]);
    let status = $state<'loading' | 'ready' | 'error'>('loading');
    let epoch = 0;

    const currentID = $derived(path[path.length - 1]?.id ?? '');
    const currentName = $derived(path[path.length - 1]?.name ?? choice.driveTitle);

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

    onMount(() => {
        void browse([...choice.path]);
        return () => { epoch += 1; };
    });

    function save(): void {
        onDone({ driveTitle: choice.driveTitle, parentID: currentID, path: [...path] });
    }
</script>

<section class="import-destination" aria-labelledby="import-destination-title">
    <h4 id="import-destination-title">{$desktopCopy('Choose where to save')}</h4>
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

    <p class="import-destination-help">
        {$desktopCopy('Imports go into the open drive. To save to another drive, cancel and switch drives first.')}
    </p>

    <div class="import-destination-actions">
        <button type="button" class="secondary-btn" id="import-destination-cancel" onclick={onCancel}>{$desktopCopy('Back to import')}</button>
        <button type="button" class="primary-btn" id="import-destination-save" onclick={save}>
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
</style>

<script lang="ts">
    import ModalShell from './ModalShell.svelte';
    import { onDestroy } from 'svelte';
    import { SvelteSet } from 'svelte/reactivity';
    import { desktopCopy, desktopLocale } from '../i18n/desktop-copy';
    import { urlImportModal } from './url-import-modal-store';
    import { removeURLImportReviewItem } from '../../modules/modals/url-import';
    import { resolveURLImports } from '../../api/files';
    import { formatBytes } from '../../utils';
    import { MAX_URL_IMPORT_ITEMS, parseURLImportList, type URLImportReviewItem, type URLImportPreflightResult, type URLImportPreflightState } from '../../modules/url-import-model';

    interface Props {
        onCancel: () => void;
        onConfirm: (items: URLImportReviewItem[]) => void;
    }

    let { onCancel, onConfirm }: Props = $props();
    let value = $state('');
    let preflightResults = $state<Record<string, URLImportPreflightResult>>({});
    let preflightPending = $state<Record<string, boolean>>({});
    const requestedURLs = new SvelteSet<string>();
    let activePreflightID: string | null = null;
    let preflightGeneration = 0;
    let preflightQueue: Promise<void> = Promise.resolve();
    let wasOpen = false;
    const view = urlImportModal.state;
    function isCurrentPreflight(preflightID: string, generation: number): boolean {
        return activePreflightID === preflightID && preflightGeneration === generation;
    }

    function enqueuePreflight(urls: string[], preflightID: string, expectedChannelID: number, generation: number): void {
        preflightQueue = preflightQueue.catch(() => undefined).then(async () => {
            for (let offset = 0; offset < urls.length; offset += 4) {
                if (!isCurrentPreflight(preflightID, generation)) return;
                const group = urls.slice(offset, offset + 4);
                try {
                    const results = await resolveURLImports(group, expectedChannelID, preflightID);
                    if (!isCurrentPreflight(preflightID, generation)) return;
                    const updated = { ...preflightResults };
                    for (const result of results) updated[result.url] = result;
                    preflightResults = updated;
                } catch {
                    if (!isCurrentPreflight(preflightID, generation)) return;
                    const updated = { ...preflightResults };
                    for (const url of group) updated[url] = {
                        url, name: '', content_type: '', size: -1, state: 'inaccessible',
                    };
                    preflightResults = updated;
                } finally {
                    if (isCurrentPreflight(preflightID, generation)) {
                        const pending = { ...preflightPending };
                        for (const url of group) delete pending[url];
                        preflightPending = pending;
                    }
                }
            }
        });
    }

    function statusLabel(state: URLImportPreflightState | undefined, pending: boolean): string {
        if (!state) return pending ? 'Checking' : 'Waiting for validation';
        switch (state) {
            case 'valid': return 'Ready';
            case 'unknown-size': return 'Size unknown';
            case 'invalid': return 'Invalid URL';
            case 'unsupported-scheme': return 'Unsupported URL scheme';
            case 'unsafe': return 'Blocked for safety';
            case 'inaccessible': return 'Could not access URL';
            case 'too-large': return 'File is too large';
            default: return 'Could not access URL';
        }
    }

    function confirmedItems(): URLImportReviewItem[] {
        return reviewItems.map((item) => {
            if (!('url' in item)) return item;
            const safeName = preflightResults[item.url]?.name;
            return safeName ? { ...item, displayName: safeName } : item;
        });
    }

    // The dashboard can unmount while a review is open (for example, a drive
    // or app-surface transition). Settle the pending import and release staged
    // sources through the same Cancel path as an explicit user dismissal.
    onDestroy(() => {
        preflightGeneration += 1;
        activePreflightID = null;
        if ($view.open) onCancel();
    });
    const parsed = $derived(parseURLImportList(value));
    const reviewItems = $derived([...( $view.payload?.items ?? []), ...parsed.items]);
    const ready = $derived(
        reviewItems.length > 0
        && reviewItems.length <= MAX_URL_IMPORT_ITEMS
        && !parsed.exceededLimit
        && !parsed.inputTooLarge
        && reviewItems.every((item) => {
            if (!('url' in item)) return true;
            const state = preflightResults[item.url]?.state;
            return state === 'valid' || state === 'unknown-size';
        }),
    );

    $effect(() => {
        const open = $view.open;
        const payload = $view.payload;
        if (!open || !payload) {
            wasOpen = false;
            if (activePreflightID !== null) {
                preflightGeneration += 1;
                activePreflightID = null;
                requestedURLs.clear();
                preflightResults = {};
                preflightPending = {};
            }
            return;
        }

        if (!wasOpen) value = '';
        wasOpen = true;
        if (activePreflightID !== payload.preflightID) {
            preflightGeneration += 1;
            activePreflightID = payload.preflightID;
            requestedURLs.clear();
            preflightResults = {};
            preflightPending = {};
        }

        const newURLs: string[] = [];
        for (const item of reviewItems) {
            if ('url' in item && !requestedURLs.has(item.url)) {
                requestedURLs.add(item.url);
                newURLs.push(item.url);
            }
        }
        if (!newURLs.length) return;

        const generation = preflightGeneration;
        for (const url of newURLs) preflightPending[url] = true;
        enqueuePreflight(newURLs, payload.preflightID, payload.expectedChannelID, generation);
    });

    function removeItem(id: string): void {
        if (removeURLImportReviewItem(id)) return;
        const remaining = parsed.items.filter((item) => item.id !== id);
        value = remaining.map((item) => item.url).join('\n');
    }

    function submit(event: SubmitEvent): void {
        event.preventDefault();
        if (ready) onConfirm(confirmedItems());
    }
</script>

<ModalShell
    lang={$desktopLocale}
    hostId="url-import-modal"
    open={$view.open}
    title={$desktopCopy('Import from URL')}
    subtitle={$desktopCopy('Paste one or more direct file URLs, one per line.')}
    titleId="url-import-title"
    initialFocus="#url-import-value"
    restoreFocus="#upload-menu"
    onClose={onCancel}
>
    <form class="url-import-form" onsubmit={submit}>
        <label for="url-import-value">{$desktopCopy('File URLs')}</label>
        <textarea
            id="url-import-value"
            bind:value
            rows="4"
            spellcheck="false"
            autocomplete="off"
            autocapitalize="off"
            placeholder="https://example.com/first.mp4&#10;https://example.com/second.zip"
            aria-describedby="url-import-help"
        ></textarea>
        <p id="url-import-help" class="url-import-help">
            {$desktopCopy('Up to 20 direct HTTP or HTTPS file links. Private-network addresses and redirects to them are blocked.')}
            {$desktopCopy('File name, type and size are checked before you queue.')}
        </p>
        {#if parsed.inputTooLarge}
            <p class="url-import-error" role="alert">{$desktopCopy('The pasted URL list exceeds the text limit.')}</p>
        {/if}
        {#if parsed.oversizedURLs > 0}
            <p class="url-import-error" role="alert">{$desktopCopy('Each URL must be 8 KiB or smaller. Oversized lines will be skipped.')}</p>
        {/if}
        {#if parsed.invalid.length > 0}
            <p class="url-import-error" role="alert">
                {$desktopCopy('Some lines are not valid HTTP or HTTPS URLs and will be skipped.')}
            </p>
        {/if}
        {#if parsed.duplicates > 0}
            <p class="url-import-help">{$desktopCopy('Duplicate URLs are removed from this list.')}</p>
        {/if}
        {#if parsed.exceededLimit || reviewItems.length > MAX_URL_IMPORT_ITEMS}
            <p class="url-import-error" role="alert">{$desktopCopy('The import list is limited to 20 URLs.')}</p>
        {/if}
        {#if reviewItems.length > 0}
            <section class="url-import-review" aria-label={$desktopCopy('Review files')}>
                <h4>{$desktopCopy('Review files')} ({reviewItems.length})</h4>
                {#each reviewItems as item (item.id)}
                    {@const preflight = 'url' in item ? preflightResults[item.url] : undefined}
                    {@const pending = 'url' in item && preflightPending[item.url] === true}
                    {@const displayName = 'url' in item ? (preflight?.name || item.displayName) : item.displayName}
                    <div class="url-import-row">
                        <div class="url-import-item">
                            <span class="url-import-name" title={displayName}>{displayName}</span>
                            {#if 'url' in item}
                                <div class="url-import-preflight">
                                    <span class="url-import-status" data-state={preflight?.state ?? (pending ? 'checking' : 'waiting')} aria-live="polite">
                                        {$desktopCopy(statusLabel(preflight?.state, pending))}
                                    </span>
                                    {#if preflight}
                                        <span class="url-import-metadata">
                                            {preflight.content_type || $desktopCopy('Type unknown')}
                                            · {preflight.size >= 0 ? formatBytes(preflight.size, $desktopLocale) : $desktopCopy('Size unknown')}
                                        </span>
                                    {/if}
                                </div>
                            {/if}
                        </div>
                        <button type="button" class="remove-item" aria-label={('url' in item ? $desktopCopy('Remove URL') : $desktopCopy('Remove')) + ' ' + displayName} onclick={() => removeItem(item.id)}>
                            {$desktopCopy('Remove')}
                        </button>
                    </div>
                {/each}
            </section>
        {/if}
    </form>
    {#snippet actions()}
        <button class="secondary-btn" type="button" onclick={onCancel}>{$desktopCopy('Cancel')}</button>
        <button class="primary-btn" type="button" disabled={!ready} onclick={() => onConfirm(confirmedItems())}>
            {$desktopCopy('Queue') } ({reviewItems.length})
        </button>
    {/snippet}
</ModalShell>

<style>
    .url-import-form { display: grid; gap: var(--space-2); min-width: 0; }
    label { color: var(--color-text-soft); font-size: var(--type-sm); font-weight: var(--weight-medium); }
    textarea {
        box-sizing: border-box; width: 100%; min-height: 96px; resize: vertical;
        border: 1px solid var(--color-border); border-radius: var(--radius-md);
        padding: var(--space-3); background: var(--color-surface-1);
        color: var(--color-text); font: inherit; font-size: var(--type-sm);
        overflow-wrap: anywhere;
    }
    textarea:focus-visible { outline: none; box-shadow: var(--focus-ring); }
    .url-import-help, .url-import-error { margin: 0; color: var(--color-text-muted); font-size: var(--type-xs); line-height: var(--leading-normal); overflow-wrap: anywhere; }
    .url-import-error { color: var(--color-danger); }
    .url-import-review { display: grid; gap: var(--space-1); max-height: 220px; overflow: auto; }
    .url-import-review h4 { margin: 0; font-size: var(--type-sm); font-weight: var(--weight-semibold); }
    .url-import-row { display: flex; align-items: flex-start; gap: var(--space-2); min-width: 0; padding: var(--space-2) 0; border-bottom: 1px solid var(--color-border); }
    .url-import-item { display: grid; gap: 2px; min-width: 0; flex: 1; }
    .url-import-name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--type-sm); }
    .url-import-preflight { display: flex; flex-wrap: wrap; gap: var(--space-2); min-width: 0; font-size: var(--type-xs); }
    .url-import-status { color: var(--color-text-muted); }
    .url-import-status[data-state="unsafe"], .url-import-status[data-state="too-large"], .url-import-status[data-state="invalid"], .url-import-status[data-state="unsupported-scheme"], .url-import-status[data-state="inaccessible"] { color: var(--color-danger); }
    .url-import-metadata { color: var(--color-text-muted); overflow-wrap: anywhere; }
    .remove-item { flex: none; border: 0; padding: var(--space-1) var(--space-2); background: transparent; color: var(--color-text-muted); cursor: pointer; }
    @media (prefers-reduced-motion: reduce) { textarea { transition: none; } }
</style>

<script lang="ts">
    import ModalShell from './ModalShell.svelte';
    import { onDestroy } from 'svelte';
    import { desktopCopy, desktopLocale } from '../i18n/desktop-copy';
    import { urlImportModal } from './url-import-modal-store';
    import { MAX_URL_IMPORT_ITEMS, parseURLImportList, type URLImportReviewItem } from '../../modules/url-import-model';

    interface Props {
        onCancel: () => void;
        onConfirm: (items: URLImportReviewItem[]) => void;
    }

    let { onCancel, onConfirm }: Props = $props();
    let value = $state('');
    let wasOpen = false;
    const view = urlImportModal.state;
    // The dashboard can unmount while a review is open (for example, a drive
    // or app-surface transition). Settle the pending import and release staged
    // sources through the same Cancel path as an explicit user dismissal.
    onDestroy(() => {
        if ($view.open) onCancel();
    });
    const parsed = $derived(parseURLImportList(value));
    const reviewItems = $derived([...( $view.payload?.items ?? []), ...parsed.items]);
    const ready = $derived(reviewItems.length > 0 && reviewItems.length <= MAX_URL_IMPORT_ITEMS && !parsed.exceededLimit && !parsed.inputTooLarge);

    $effect(() => {
        if ($view.open && !wasOpen) value = '';
        wasOpen = $view.open;
    });

    function removeItem(id: string): void {
        const payload = $view.payload;
        const staged = payload?.items ?? [];
        if (staged.some((item) => item.id === id)) {
            if (payload) urlImportModal.setPayload({ ...payload, items: staged.filter((item) => item.id !== id) });
            return;
        }
        const remaining = parsed.items.filter((item) => item.id !== id);
        value = remaining.map((item) => item.url).join('\n');
    }

    function submit(event: SubmitEvent): void {
        event.preventDefault();
        if (ready) onConfirm(reviewItems);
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
            {$desktopCopy('File size appears as each download starts.')}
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
                    <div class="url-import-row">
                        <span title={item.displayName}>{item.displayName}</span>
                        <button type="button" class="remove-item" aria-label={('url' in item ? $desktopCopy('Remove URL') : $desktopCopy('Remove')) + ' ' + item.displayName} onclick={() => removeItem(item.id)}>
                            {$desktopCopy('Remove')}
                        </button>
                    </div>
                {/each}
            </section>
        {/if}
    </form>
    {#snippet actions()}
        <button class="secondary-btn" type="button" onclick={onCancel}>{$desktopCopy('Cancel')}</button>
        <button class="primary-btn" type="button" disabled={!ready} onclick={() => onConfirm(reviewItems)}>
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
    .url-import-row { display: flex; align-items: center; gap: var(--space-2); min-width: 0; padding: var(--space-2) 0; border-bottom: 1px solid var(--color-border); }
    .url-import-row span { min-width: 0; flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--type-sm); }
    .remove-item { flex: none; border: 0; padding: var(--space-1) var(--space-2); background: transparent; color: var(--color-text-muted); cursor: pointer; }
    @media (prefers-reduced-motion: reduce) { textarea { transition: none; } }
</style>

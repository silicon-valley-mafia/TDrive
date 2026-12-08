<script lang="ts">
    import ModalShell from './ModalShell.svelte';
    import { desktopCopy, desktopLocale } from '../i18n/desktop-copy';
    import { urlImportModal } from './url-import-modal-store';

    interface Props {
        onCancel: () => void;
        onConfirm: (url: string) => void;
    }

    let { onCancel, onConfirm }: Props = $props();
    let value = $state('');
    let wasOpen = false;
    const view = urlImportModal.state;

    const validURL = $derived.by(() => {
        try {
            const parsed = new URL(value.trim());
            return (parsed.protocol === 'https:' || parsed.protocol === 'http:')
                && !!parsed.hostname && !parsed.username && !parsed.password;
        } catch {
            return false;
        }
    });

    $effect(() => {
        if ($view.open && !wasOpen) value = '';
        wasOpen = $view.open;
    });

    function submit(event: SubmitEvent): void {
        event.preventDefault();
        if (!validURL) return;
        onConfirm(value.trim());
    }
</script>

<ModalShell
    lang={$desktopLocale}
    hostId="url-import-modal"
    open={$view.open}
    title={$desktopCopy('Import from URL')}
    subtitle={$desktopCopy('Paste a direct link to a downloadable file.')}
    titleId="url-import-title"
    initialFocus="#url-import-value"
    restoreFocus="#upload-menu"
    onClose={onCancel}
>
    <form class="url-import-form" onsubmit={submit}>
        <label for="url-import-value">{$desktopCopy('File URL')}</label>
        <textarea
            id="url-import-value"
            bind:value
            rows="3"
            spellcheck="false"
            autocomplete="url"
            autocapitalize="off"
            placeholder="https://example.com/file.zip"
            aria-describedby="url-import-help"
        ></textarea>
        <p id="url-import-help" class="url-import-help">
            {$desktopCopy('Only direct HTTP or HTTPS file links are supported. Private-network addresses and redirects to them are blocked.')}
        </p>
        {#if value.trim() && !validURL}
            <p class="url-import-error" role="alert">{$desktopCopy('Enter a valid HTTP or HTTPS URL without embedded credentials.')}</p>
        {/if}
    </form>
    {#snippet actions()}
        <button class="secondary-btn" type="button" onclick={onCancel}>{$desktopCopy('Cancel')}</button>
        <button class="primary-btn" type="button" disabled={!validURL} onclick={() => onConfirm(value.trim())}>{$desktopCopy('Review import')}</button>
    {/snippet}
</ModalShell>

<style>
    .url-import-form { display: grid; gap: var(--space-2); }
    label { color: var(--color-text-soft); font-size: var(--type-sm); font-weight: var(--weight-medium); }
    textarea {
        box-sizing: border-box; width: 100%; min-height: 84px; resize: vertical;
        border: 1px solid var(--color-border); border-radius: var(--radius-md);
        padding: var(--space-3); background: var(--color-surface-1);
        color: var(--color-text); font: inherit; font-size: var(--type-sm);
        overflow-wrap: anywhere;
    }
    textarea:focus-visible { outline: none; box-shadow: var(--focus-ring); }
    .url-import-help, .url-import-error { margin: 0; color: var(--color-text-muted); font-size: var(--type-xs); line-height: var(--leading-normal); overflow-wrap: anywhere; }
    .url-import-error { color: var(--color-danger); }
    @media (prefers-reduced-motion: reduce) { textarea { transition: none; } }
</style>

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, tick, unmount } from 'svelte';
import UrlImportModal from './UrlImportModal.svelte';
import { appendURLImportReviewItems } from '../../modules/modals/url-import';
import { urlImportModal } from './url-import-modal-store';
import { stageBrowserDataURIForReview, stageBrowserFileForReview, takeBrowserFileReviewStage } from '../../modules/browser-file-import';

let host: HTMLElement;
let component: ReturnType<typeof mount> | null;
const onCancel = vi.fn();
const onConfirm = vi.fn();

async function settle(): Promise<void> {
    flushSync();
    await tick();
    flushSync();
}

beforeEach(() => {
    onCancel.mockClear();
    onConfirm.mockClear();
    host = document.createElement('div');
    host.id = 'url-import-modal';
    document.body.appendChild(host);
    component = mount(UrlImportModal, { target: host, props: { onCancel, onConfirm } });
});

afterEach(async () => {
    urlImportModal.close();
    flushSync();
    if (component) await unmount(component);
    component = null;
    host.remove();
});

describe('mixed URL import review modal', () => {
    it('renders mixed staged and URL entries, appends new sources, removes entries, and confirms the remaining selection', async () => {
        const fileItem = {
            id: 'file-1',
            sourceKind: 'file' as const,
            stage: { id: 'file-1', token: 'file-token', name: 'shared.png', size: 5, sourceKind: 'file' as const },
            displayName: 'shared.png',
            size: 5,
        };
        const urlItem = {
            id: 'url-1',
            url: 'https://cdn.test/first.mp4',
            displayName: 'first.mp4',
        };
        const dataItem = {
            id: 'data-1',
            sourceKind: 'data-uri' as const,
            stage: { id: 'data-1', token: 'data-token', name: 'Dropped image', size: 5, sourceKind: 'data-uri' as const },
            displayName: 'Dropped image',
            size: 5,
        };

        urlImportModal.open({ destination: 'Personal', personal: false, items: [fileItem, urlItem] });
        await settle();
        expect(host.textContent).toContain('shared.png');
        expect(host.textContent).toContain('first.mp4');
        expect(host.textContent).toContain('Review files (2)');

        appendURLImportReviewItems([dataItem]);
        await settle();
        expect(host.textContent).toContain('Dropped image');
        expect(host.textContent).toContain('Review files (3)');

        const removeURL = host.querySelector<HTMLButtonElement>('[aria-label="Remove URL first.mp4"]');
        expect(removeURL).not.toBeNull();
        removeURL?.click();
        await settle();
        expect(host.textContent).not.toContain('first.mp4');
        expect(host.textContent).toContain('Review files (2)');

        const confirm = [...host.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.includes('Queue'));
        expect(confirm?.disabled).toBe(false);
        confirm?.click();
        expect(onConfirm).toHaveBeenCalledWith([fileItem, dataItem]);
    });

    it('releases a staged File source as soon as its review row is removed', async () => {
        const file = new File(['photo'], 'release-me.png', { type: 'image/png' });
        const stage = await stageBrowserFileForReview(file);
        const fileItem = {
            id: stage.id,
            sourceKind: 'file' as const,
            stage,
            displayName: stage.name,
            size: stage.size,
        };
        urlImportModal.open({ destination: 'Personal', personal: false, items: [fileItem] });
        await settle();

        const removeFile = host.querySelector<HTMLButtonElement>('[aria-label="Remove release-me.png"]');
        expect(removeFile).not.toBeNull();
        removeFile?.click();
        await settle();

        expect(takeBrowserFileReviewStage(stage)).toBeNull();
    });

    it('releases a staged data URI as soon as its review row is removed', async () => {
        const dataURI = 'data:image/png;base64,SGVsbG8=';
        const stage = await stageBrowserDataURIForReview(dataURI);
        const dataItem = {
            id: stage.id,
            sourceKind: 'data-uri' as const,
            stage,
            displayName: stage.name,
            size: stage.size,
        };
        urlImportModal.open({ destination: 'Personal', personal: false, items: [dataItem] });
        await settle();

        const removeItem = host.querySelector<HTMLButtonElement>('[aria-label="Remove Dropped image"]');
        expect(removeItem).not.toBeNull();
        removeItem?.click();
        await settle();

        expect(takeBrowserFileReviewStage(stage)).toBeNull();
    });

    it('removes a staged File row from the modal payload before confirmation', async () => {
        const fileItem = {
            id: 'file-remove',
            sourceKind: 'file' as const,
            stage: { id: 'file-remove', token: 'file-remove-token', name: 'remove-me.png', size: 5, sourceKind: 'file' as const },
            displayName: 'remove-me.png',
            size: 5,
        };
        const urlItem = {
            id: 'url-keep',
            url: 'https://cdn.test/keep.mp4',
            displayName: 'keep.mp4',
        };
        urlImportModal.open({ destination: 'Personal', personal: false, items: [fileItem, urlItem] });
        await settle();

        const removeFile = host.querySelector<HTMLButtonElement>('[aria-label="Remove remove-me.png"]');
        expect(removeFile).not.toBeNull();
        removeFile?.click();
        await settle();

        expect(host.textContent).not.toContain('remove-me.png');
        expect(host.textContent).toContain('keep.mp4');
        const confirm = [...host.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.includes('Queue'));
        confirm?.click();
        expect(onConfirm).toHaveBeenCalledWith([urlItem]);
    });

    it('cancels a pending review when the dashboard unmounts', async () => {
        urlImportModal.open({ destination: 'Personal', personal: false, items: [] });
        await settle();

        const mounted = component;
        component = null;
        if (!mounted) throw new Error('URL import modal was not mounted');
        await unmount(mounted);

        expect(onCancel).toHaveBeenCalledOnce();
        expect(onConfirm).not.toHaveBeenCalled();
    });

    it('hands Cancel to the caller without confirming any selected entries', async () => {
        const fileItem = {
            id: 'file-2',
            sourceKind: 'file' as const,
            stage: { id: 'file-2', token: 'file-token-2', name: 'cancel.png', size: 5, sourceKind: 'file' as const },
            displayName: 'cancel.png',
            size: 5,
        };
        urlImportModal.open({ destination: 'Personal', personal: false, items: [fileItem] });
        await settle();

        const cancel = [...host.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.trim() === 'Cancel');
        cancel?.click();
        expect(onCancel).toHaveBeenCalledOnce();
        expect(onConfirm).not.toHaveBeenCalled();
    });
});

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, tick, unmount } from 'svelte';
import UrlImportModal from './UrlImportModal.svelte';
import { appendURLImportReviewItems } from '../../modules/modals/url-import';
import { urlImportModal } from './url-import-modal-store';
import { stageBrowserDataURIForReview, stageBrowserFileForReview, takeBrowserFileReviewStage } from '../../modules/browser-file-import';

const apiMocks = vi.hoisted(() => ({
    resolveURLImports: vi.fn(),
}));
vi.mock('../../api/files', () => ({ resolveURLImports: apiMocks.resolveURLImports }));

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
    apiMocks.resolveURLImports.mockReset();
    apiMocks.resolveURLImports.mockImplementation(async (urls: string[]) => urls.map((url) => ({
        url, name: url.split('/').pop() || 'download', content_type: 'application/octet-stream', size: 5, state: 'valid',
    })));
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

        urlImportModal.open({ destination: 'Personal', personal: false, preflightID: 'test-preflight', expectedChannelID: 1, items: [fileItem, urlItem] });
        await settle();
        expect(host.textContent).toContain('shared.png');
        expect(host.textContent).toContain('first.mp4');
        expect(host.textContent).toContain('Review files (2)');
        await vi.waitFor(() => expect(apiMocks.resolveURLImports).toHaveBeenCalledOnce());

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

    it('blocks Queue for unsafe and oversized preflight results', async () => {
        const items = [
            { id: 'unsafe', url: 'https://unsafe.test/private.mp4', displayName: 'private.mp4' },
            { id: 'large', url: 'https://large.test/huge.zip', displayName: 'huge.zip' },
        ];
        apiMocks.resolveURLImports.mockResolvedValueOnce([
            { url: items[0].url, name: 'private.mp4', content_type: 'video/mp4', size: 12, state: 'unsafe' },
            { url: items[1].url, name: 'huge.zip', content_type: 'application/zip', size: 3_000_000_000, state: 'too-large' },
        ]);
        urlImportModal.open({
            destination: 'Personal', personal: false, preflightID: 'test-preflight', expectedChannelID: 1, items,
        });
        await settle();
        await vi.waitFor(() => expect(apiMocks.resolveURLImports).toHaveBeenCalledOnce());

        await vi.waitFor(() => expect(host.querySelector('[data-state="unsafe"]')?.textContent).toContain('Blocked for safety'));
        await vi.waitFor(() => expect(host.querySelector('[data-state="too-large"]')?.textContent).toContain('File is too large'));
        const confirm = [...host.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.includes('Queue'));
        expect(confirm?.disabled).toBe(true);
        expect(onConfirm).not.toHaveBeenCalled();
    });

    it('allows Queue for valid and unknown-size URL preflights only', async () => {
        const items = [
            { id: 'valid', url: 'https://cdn.test/known.mp4', displayName: 'known.mp4' },
            { id: 'unknown', url: 'https://cdn.test/unknown.bin', displayName: 'unknown.bin' },
        ];
        apiMocks.resolveURLImports.mockResolvedValueOnce([
            { url: items[0].url, name: 'known.mp4', content_type: 'video/mp4', size: 500, state: 'valid' },
            { url: items[1].url, name: 'unknown.bin', content_type: 'application/octet-stream', size: -1, state: 'unknown-size' },
        ]);
        urlImportModal.open({
            destination: 'Personal', personal: false, preflightID: 'test-preflight', expectedChannelID: 1, items,
        });
        await settle();
        await vi.waitFor(() => expect(apiMocks.resolveURLImports).toHaveBeenCalledOnce());

        await vi.waitFor(() => expect(host.querySelector('[data-state="valid"]')?.textContent).toContain('Ready'));
        await vi.waitFor(() => expect(host.querySelector('[data-state="unknown-size"]')?.textContent).toContain('Size unknown'));
        const confirm = [...host.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.includes('Queue'));
        expect(confirm?.disabled).toBe(false);
        confirm?.click();
        expect(onConfirm).toHaveBeenCalledWith(items);
    });

    it('preflights a newly pasted URL and blocks Queue until it is classified', async () => {
        urlImportModal.open({
            destination: 'Personal', personal: false, preflightID: 'test-preflight', expectedChannelID: 1, items: [],
        });
        await settle();
        const textarea = host.querySelector<HTMLTextAreaElement>('#url-import-value');
        if (!textarea) throw new Error('URL input was not mounted');
        textarea.value = 'https://cdn.test/typed.mp4';
        textarea.dispatchEvent(new Event('input', { bubbles: true }));
        await settle();

        await vi.waitFor(() => expect(apiMocks.resolveURLImports).toHaveBeenCalledWith(
            ['https://cdn.test/typed.mp4'], 1, 'test-preflight',
        ));
        await vi.waitFor(() => expect(host.querySelector('[data-state="valid"]')?.textContent).toContain('Ready'));
        const confirm = [...host.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.includes('Queue'));
        expect(confirm?.disabled).toBe(false);
    });

    it('preflights growing review lists in groups of at most four URLs', async () => {
        const items = Array.from({ length: 5 }, (_, index) => ({
            id: `url-${index + 1}`,
            url: `https://cdn.test/file-${index + 1}.mp4`,
            displayName: `file-${index + 1}.mp4`,
        }));
        urlImportModal.open({
            destination: 'Personal', personal: false, preflightID: 'test-preflight', expectedChannelID: 1, items,
        });
        await settle();
        await vi.waitFor(() => expect(apiMocks.resolveURLImports).toHaveBeenCalledTimes(2));

        expect(apiMocks.resolveURLImports).toHaveBeenNthCalledWith(1, items.slice(0, 4).map((item) => item.url), 1, 'test-preflight');
        expect(apiMocks.resolveURLImports).toHaveBeenNthCalledWith(2, [items[4].url], 1, 'test-preflight');
    });

    it('preflights a URL appended after the review has opened', async () => {
        const first = { id: 'first-url', url: 'https://cdn.test/first.mp4', displayName: 'first.mp4' };
        const second = { id: 'second-url', url: 'https://cdn.test/second.mp4', displayName: 'second.mp4' };
        urlImportModal.open({
            destination: 'Personal', personal: false, preflightID: 'test-preflight', expectedChannelID: 1, items: [first],
        });
        await settle();
        await vi.waitFor(() => expect(apiMocks.resolveURLImports).toHaveBeenCalledOnce());

        appendURLImportReviewItems([second]);
        await settle();
        await vi.waitFor(() => expect(apiMocks.resolveURLImports).toHaveBeenCalledTimes(2));
        expect(apiMocks.resolveURLImports).toHaveBeenNthCalledWith(1, [first.url], 1, 'test-preflight');
        expect(apiMocks.resolveURLImports).toHaveBeenNthCalledWith(2, [second.url], 1, 'test-preflight');
        await vi.waitFor(() => expect(host.querySelector('[data-state="valid"]')?.textContent).toContain('Ready'));
    });

    it('ignores a resolver response after its review session closes', async () => {
        type MockPreflightResult = { url: string; name: string; content_type: string; size: number; state: string };
        let finishOld: ((value: MockPreflightResult[]) => void) | undefined;
        apiMocks.resolveURLImports.mockImplementationOnce(() => new Promise<MockPreflightResult[]>((resolve) => {
            finishOld = resolve;
        }));
        const oldItem = { id: 'old-url', url: 'https://cdn.test/old.mp4', displayName: 'old.mp4' };
        urlImportModal.open({
            destination: 'Personal', personal: false, preflightID: 'old-preflight', expectedChannelID: 1, items: [oldItem],
        });
        await settle();
        await vi.waitFor(() => expect(apiMocks.resolveURLImports).toHaveBeenCalledOnce());

        urlImportModal.close();
        await settle();
        const newItem = { id: 'new-url', url: 'https://cdn.test/new.mp4', displayName: 'new.mp4' };
        apiMocks.resolveURLImports.mockResolvedValueOnce([{
            url: newItem.url, name: 'new.mp4', content_type: 'video/mp4', size: 10, state: 'valid',
        }]);
        urlImportModal.open({
            destination: 'Personal', personal: false, preflightID: 'new-preflight', expectedChannelID: 1, items: [newItem],
        });
        await settle();
        if (!finishOld) throw new Error('First preflight did not start');
        finishOld([{
            url: oldItem.url, name: 'old.mp4', content_type: 'video/mp4', size: 10, state: 'valid',
        }]);
        await vi.waitFor(() => expect(apiMocks.resolveURLImports).toHaveBeenCalledTimes(2));
        await settle();
        expect(host.textContent).toContain('new.mp4');
        expect(host.textContent).not.toContain('old.mp4');
        await vi.waitFor(() => expect(host.querySelector('[data-state="valid"]')?.textContent).toContain('Ready'));
    });

    it('keeps unsupported-scheme URLs visible and prevents confirmation', async () => {
        const item = { id: 'unsupported', url: 'ftp://files.test/archive.zip', displayName: 'archive.zip' };
        apiMocks.resolveURLImports.mockResolvedValueOnce([{
            url: item.url, name: 'archive.zip', content_type: '', size: -1, state: 'unsupported-scheme',
        }]);
        urlImportModal.open({
            destination: 'Personal', personal: false, preflightID: 'test-preflight', expectedChannelID: 1, items: [item],
        });
        await settle();
        await vi.waitFor(() => expect(apiMocks.resolveURLImports).toHaveBeenCalledOnce());

        await vi.waitFor(() => expect(host.querySelector('[data-state="unsupported-scheme"]')?.textContent).toContain('Unsupported URL scheme'));
        const confirm = [...host.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.includes('Queue'));
        expect(confirm?.disabled).toBe(true);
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
        urlImportModal.open({ destination: 'Personal', personal: false, preflightID: 'test-preflight', expectedChannelID: 1, items: [fileItem] });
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
        urlImportModal.open({ destination: 'Personal', personal: false, preflightID: 'test-preflight', expectedChannelID: 1, items: [dataItem] });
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
        urlImportModal.open({ destination: 'Personal', personal: false, preflightID: 'test-preflight', expectedChannelID: 1, items: [fileItem, urlItem] });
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
        urlImportModal.open({ destination: 'Personal', personal: false, preflightID: 'test-preflight', expectedChannelID: 1, items: [] });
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
        urlImportModal.open({ destination: 'Personal', personal: false, preflightID: 'test-preflight', expectedChannelID: 1, items: [fileItem] });
        await settle();

        const cancel = [...host.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.trim() === 'Cancel');
        cancel?.click();
        expect(onCancel).toHaveBeenCalledOnce();
        expect(onConfirm).not.toHaveBeenCalled();
    });
});

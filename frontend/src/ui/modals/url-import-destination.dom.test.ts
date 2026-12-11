import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, tick, unmount } from 'svelte';
import { get } from 'svelte/store';
import UrlImportModal from './UrlImportModal.svelte';
import { urlImportModal } from './url-import-modal-store';

const mocks = vi.hoisted(() => ({
    resolveURLImports: vi.fn(),
    resolveArchiveItem: vi.fn(),
    listImportDestinationFolders: vi.fn(),
}));
vi.mock('../../api/files', () => ({ resolveURLImports: mocks.resolveURLImports, resolveArchiveItem: mocks.resolveArchiveItem }));
vi.mock('../../modules/import-destination', () => ({ listImportDestinationFolders: mocks.listImportDestinationFolders }));

let host: HTMLElement;
let component: ReturnType<typeof mount> | null;
const onCancel = vi.fn();
const onConfirm = vi.fn();

async function settle(): Promise<void> {
    for (let index = 0; index < 3; index += 1) {
        flushSync();
        await tick();
        await Promise.resolve();
    }
    flushSync();
}

function button(text: string): HTMLButtonElement | undefined {
    return [...host.querySelectorAll<HTMLButtonElement>('button')].find((node) => node.textContent?.includes(text));
}

const url = 'https://example.com/file.bin';

function open(withChoice: boolean): void {
    urlImportModal.open({
        destination: 'Personal / Inbox', personal: true, preflightID: 'pre', expectedChannelID: 1,
        items: [{ id: 'url-1', url, displayName: 'file.bin' }],
        ...(withChoice ? { destinationChoice: { driveTitle: 'Personal', parentID: 'inbox', path: [{ id: 'inbox', name: 'Inbox' }] } } : {}),
    });
}

beforeEach(() => {
    onCancel.mockClear();
    onConfirm.mockClear();
    mocks.resolveURLImports.mockReset().mockResolvedValue([{ url, name: 'file.bin', content_type: 'application/octet-stream', size: 5, state: 'valid' }]);
    mocks.listImportDestinationFolders.mockReset();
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

describe('URL import destination', () => {
    it('shows where the import goes without a Change button when Settings does not ask', async () => {
        open(false);
        await settle();
        expect(host.querySelector('#url-import-destination')?.textContent).toContain('Personal / Inbox');
        expect(host.querySelector('#url-import-destination-change')).toBeNull();
    });

    it('browses the drive, saves the picked folder into the review and keeps the rows', async () => {
        mocks.listImportDestinationFolders.mockImplementation(async (parentID: string) => (
            parentID === '' ? [{ id: 'projects', name: 'Projects' }, { id: 'inbox', name: 'Inbox' }]
                : parentID === 'projects' ? [{ id: 'y2024', name: '2024' }]
                    : []
        ));
        open(true);
        await settle();
        host.querySelector<HTMLButtonElement>('#url-import-destination-change')?.click();
        await settle();

        // Browsing starts at the current destination.
        expect(mocks.listImportDestinationFolders).toHaveBeenLastCalledWith('inbox');
        expect(host.querySelector('#import-destination-crumbs')?.textContent).toContain('Inbox');
        expect(button('Queue')?.disabled).toBe(true);

        button('Personal')?.click();
        await settle();
        expect(mocks.listImportDestinationFolders).toHaveBeenLastCalledWith('');
        button('Projects')?.click();
        await settle();
        button('2024')?.click();
        await settle();
        expect(host.querySelector('#import-destination-save')?.textContent).toContain('Save to "2024"');
        host.querySelector<HTMLButtonElement>('#import-destination-save')?.click();
        await settle();

        const payload = get(urlImportModal.state).payload;
        expect(payload?.destination).toBe('Personal / Projects / 2024');
        expect(payload?.destinationChoice).toEqual({
            driveTitle: 'Personal', parentID: 'y2024', path: [{ id: 'projects', name: 'Projects' }, { id: 'y2024', name: '2024' }],
        });
        expect(host.querySelector('#url-import-destination')?.textContent).toContain('Personal / Projects / 2024');
        expect(host.textContent).toContain('file.bin');

        await settle();
        button('Queue')?.click();
        expect(onConfirm).toHaveBeenCalledOnce();
    });

    it('leaves the destination unchanged when the picker is dismissed', async () => {
        mocks.listImportDestinationFolders.mockResolvedValue([{ id: 'other', name: 'Other' }]);
        open(true);
        await settle();
        host.querySelector<HTMLButtonElement>('#url-import-destination-change')?.click();
        await settle();
        button('Other')?.click();
        await settle();
        host.querySelector<HTMLButtonElement>('#import-destination-cancel')?.click();
        await settle();
        expect(get(urlImportModal.state).payload?.destination).toBe('Personal / Inbox');
        expect(get(urlImportModal.state).payload?.destinationChoice?.parentID).toBe('inbox');
    });

    it('offers a retry when folders cannot be listed', async () => {
        mocks.listImportDestinationFolders.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce([{ id: 'sub', name: 'Sub' }]);
        open(true);
        await settle();
        host.querySelector<HTMLButtonElement>('#url-import-destination-change')?.click();
        await settle();
        expect(host.querySelector('#import-destination-list')?.textContent).toContain('Could not load folders.');
        button('Try again')?.click();
        await settle();
        expect(button('Sub')).toBeDefined();
    });
});

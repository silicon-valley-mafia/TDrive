import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, tick, unmount } from 'svelte';
import { get } from 'svelte/store';
import UrlImportModal from './UrlImportModal.svelte';
import { urlImportModal } from './url-import-modal-store';
import { setURLImportDriveSwitcher } from '../../modules/modals/url-import';
import { sidebarState } from '../sidebar/sidebar-store';

const mocks = vi.hoisted(() => ({
    resolveURLImports: vi.fn(),
    resolveArchiveItem: vi.fn(),
    listImportDestinationFolders: vi.fn(),
    createImportDestinationFolder: vi.fn(),
    recentImportDestinations: vi.fn(() => [] as Array<{ parentID: string; path: Array<{ id: string; name: string }> }>),
    findImportDuplicates: vi.fn(async () => [] as string[]),
    readClipboardImportLinks: vi.fn(async () => [] as string[]),
}));
vi.mock('../../api/files', () => ({ resolveURLImports: mocks.resolveURLImports, resolveArchiveItem: mocks.resolveArchiveItem }));
vi.mock('../../modules/import-destination', async (importOriginal) => ({
    ...(await importOriginal<typeof import('../../modules/import-destination')>()),
    listImportDestinationFolders: mocks.listImportDestinationFolders,
    createImportDestinationFolder: mocks.createImportDestinationFolder,
    recentImportDestinations: mocks.recentImportDestinations,
    findImportDuplicates: mocks.findImportDuplicates,
}));
vi.mock('../../modules/import-clipboard', () => ({ readClipboardImportLinks: mocks.readClipboardImportLinks }));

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

// A dropped link, as transfers hands it over: its id cannot clash with the
// "url-N" ids the dialog gives typed or loaded lines.
function openDropped(): void {
    urlImportModal.open({
        destination: 'Personal / Inbox', personal: true, preflightID: 'pre', expectedChannelID: 1,
        items: [{ id: 'drop-url-1', url, displayName: 'file.bin' }],
    });
}

beforeEach(() => {
    onCancel.mockClear();
    onConfirm.mockClear();
    mocks.resolveURLImports.mockReset().mockResolvedValue([{ url, name: 'file.bin', content_type: 'application/octet-stream', size: 5, state: 'valid' }]);
    mocks.listImportDestinationFolders.mockReset();
    mocks.createImportDestinationFolder.mockReset();
    mocks.recentImportDestinations.mockReset().mockReturnValue([]);
    mocks.findImportDuplicates.mockReset().mockResolvedValue([]);
    mocks.readClipboardImportLinks.mockReset().mockResolvedValue([]);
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
        await settle();
        expect(mocks.findImportDuplicates).toHaveBeenCalledWith('y2024', [{ id: 'url-1', name: 'file.bin', size: 5 }]);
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

    it('creates a folder where you are browsing and opens it', async () => {
        mocks.listImportDestinationFolders.mockResolvedValue([]);
        mocks.createImportDestinationFolder.mockResolvedValueOnce({ id: 'new-1', name: 'Lectures' });
        open(true);
        await settle();
        host.querySelector<HTMLButtonElement>('#url-import-destination-change')?.click();
        await settle();
        host.querySelector<HTMLButtonElement>('#import-destination-new')?.click();
        await settle();
        const input = host.querySelector<HTMLInputElement>('#import-destination-new-name');
        if (!input) throw new Error('name field did not render');
        input.value = 'Lectures';
        input.dispatchEvent(new Event('input', { bubbles: true }));
        await settle();
        host.querySelector<HTMLButtonElement>('#import-destination-create')?.click();
        await settle();
        expect(mocks.createImportDestinationFolder).toHaveBeenCalledWith('Lectures', 'inbox', 1);
        expect(mocks.listImportDestinationFolders).toHaveBeenLastCalledWith('new-1');
        expect(host.querySelector('#import-destination-save')?.textContent).toContain('Save to "Lectures"');
    });

    it('shows why a folder could not be created', async () => {
        mocks.listImportDestinationFolders.mockResolvedValue([]);
        mocks.createImportDestinationFolder.mockRejectedValueOnce(new Error('Folder names cannot contain / or \\.'));
        open(true);
        await settle();
        host.querySelector<HTMLButtonElement>('#url-import-destination-change')?.click();
        await settle();
        host.querySelector<HTMLButtonElement>('#import-destination-new')?.click();
        await settle();
        const input = host.querySelector<HTMLInputElement>('#import-destination-new-name');
        if (!input) throw new Error('name field did not render');
        input.value = 'a/b';
        input.dispatchEvent(new Event('input', { bubbles: true }));
        await settle();
        host.querySelector<HTMLButtonElement>('#import-destination-create')?.click();
        await settle();
        expect(host.querySelector('.import-destination-error')?.textContent).toContain('cannot contain');
    });

    it('offers recent folders of the drive as one-click choices', async () => {
        mocks.listImportDestinationFolders.mockResolvedValue([]);
        mocks.recentImportDestinations.mockReturnValue([
            { parentID: 'y2024', path: [{ id: 'projects', name: 'Projects' }, { id: 'y2024', name: '2024' }] },
            { parentID: '', path: [] },
        ]);
        open(true);
        await settle();
        host.querySelector<HTMLButtonElement>('#url-import-destination-change')?.click();
        await settle();
        expect(mocks.recentImportDestinations).toHaveBeenCalledWith(1);
        const recents = [...host.querySelectorAll<HTMLButtonElement>('.import-destination-recent')];
        expect(recents.map((node) => node.textContent?.trim())).toEqual(['Projects / 2024', 'Personal']);
        recents[0].click();
        await settle();
        expect(mocks.listImportDestinationFolders).toHaveBeenLastCalledWith('y2024');
        host.querySelector<HTMLButtonElement>('#import-destination-save')?.click();
        await settle();
        expect(get(urlImportModal.state).payload?.destination).toBe('Personal / Projects / 2024');
    });

    it('asks before queueing files that are already in the destination', async () => {
        mocks.findImportDuplicates.mockResolvedValue(['url-1']);
        urlImportModal.open({
            destination: 'Personal / Inbox', personal: true, preflightID: 'pre', expectedChannelID: 1, parentID: 'inbox',
            items: [{ id: 'url-1', url, displayName: 'file.bin' }, { id: 'url-2', url: 'https://example.com/other.bin', displayName: 'other.bin' }],
        });
        mocks.resolveURLImports.mockReset().mockImplementation(async (urls: string[]) => urls.map((entry) => ({
            url: entry, name: entry.endsWith('other.bin') ? 'other.bin' : 'file.bin', content_type: '', size: 5, state: 'valid',
        })));
        await settle();
        button('Queue')?.click();
        await settle();
        expect(onConfirm).not.toHaveBeenCalled();
        expect(host.querySelector('#url-import-duplicates')?.textContent).toContain('1 file is already in Personal / Inbox');
        host.querySelector<HTMLButtonElement>('#url-import-duplicates-skip')?.click();
        await settle();
        expect(onConfirm).toHaveBeenCalledWith([expect.objectContaining({ id: 'url-2' })]);
    });

    it('can import duplicates anyway or go back to the list', async () => {
        mocks.findImportDuplicates.mockResolvedValue(['url-1']);
        open(false);
        const opened = get(urlImportModal.state).payload;
        if (!opened) throw new Error('review did not open');
        urlImportModal.setPayload({ ...opened, parentID: 'inbox' });
        await settle();
        button('Queue')?.click();
        await settle();
        host.querySelector<HTMLButtonElement>('#url-import-duplicates-back')?.click();
        await settle();
        expect(onConfirm).not.toHaveBeenCalled();
        expect(host.querySelector('#url-import-value')).not.toBeNull();
        button('Queue')?.click();
        await settle();
        host.querySelector<HTMLButtonElement>('#url-import-duplicates-import')?.click();
        await settle();
        expect(onConfirm).toHaveBeenCalledWith([expect.objectContaining({ id: 'url-1' })]);
    });

    it('queues without asking when the duplicate check cannot run', async () => {
        mocks.findImportDuplicates.mockRejectedValue(new Error('offline'));
        open(true);
        await settle();
        button('Queue')?.click();
        await settle();
        expect(onConfirm).toHaveBeenCalledOnce();
    });

    it('offers links from the clipboard and adds them only on request', async () => {
        mocks.readClipboardImportLinks.mockResolvedValue([url, 'https://example.com/clip.mp4']);
        openDropped();
        await settle();
        const offer = host.querySelector('#url-import-clipboard');
        // The row already in the review is not offered again.
        expect(offer?.textContent).toContain('Link on the clipboard: https://example.com/clip.mp4');
        expect(host.querySelector<HTMLTextAreaElement>('#url-import-value')?.value).toBe('');
        host.querySelector<HTMLButtonElement>('#url-import-clipboard-use')?.click();
        await settle();
        expect(host.querySelector<HTMLTextAreaElement>('#url-import-value')?.value).toBe('https://example.com/clip.mp4');
        expect(host.querySelector('#url-import-clipboard')).toBeNull();
    });

    it('loads links from a text or CSV file', async () => {
        openDropped();
        await settle();
        const input = host.querySelector<HTMLInputElement>('#url-import-file');
        if (!input) throw new Error('file input did not render');
        // The dropped link already in the review is not added twice.
        const file = new File([`name,link\n"Talk","https://example.com/a.mp4"\nnotes https://example.com/b.pdf.\n${url}\n`], 'links.csv', { type: 'text/csv' });
        Object.defineProperty(input, 'files', { value: [file], configurable: true });
        input.dispatchEvent(new Event('change', { bubbles: true }));
        await vi.waitFor(() => expect(host.querySelector<HTMLTextAreaElement>('#url-import-value')?.value).toBe('https://example.com/a.mp4\nhttps://example.com/b.pdf'));
        await settle();
        expect(host.textContent).toContain('Added 2 links from links.csv.');
    });

    it('switches drives from the picker and checks pending links again for the new drive', async () => {
        sidebarState.set({
            personal: [{ id: 1, title: 'Personal', kind: 'personal', isActive: true, inviteLink: '' }],
            shared: [{ id: 2, title: 'Team', kind: 'shared', isActive: false, inviteLink: '' }],
            pending: [], activeChannelId: 1, virtualView: null,
        });
        const switcher = vi.fn(async (driveId: number) => ({
            driveId, driveTitle: 'Team', personal: false, choice: { driveTitle: 'Team', parentID: '', path: [] },
        }));
        const stop = setURLImportDriveSwitcher(switcher);
        // The first answer never arrives before the switch.
        mocks.resolveURLImports.mockReset()
            .mockImplementationOnce(() => new Promise(() => {}))
            .mockResolvedValue([{ url, name: 'file.bin', content_type: '', size: 5, state: 'valid' }]);
        mocks.listImportDestinationFolders.mockResolvedValue([{ id: 'team-docs', name: 'Docs' }]);
        try {
            open(true);
            await settle();
            host.querySelector<HTMLButtonElement>('#url-import-destination-change')?.click();
            await settle();
            const select = host.querySelector<HTMLSelectElement>('#import-destination-drive');
            if (!select) throw new Error('drive menu did not render');
            expect([...select.options].map((option) => option.value)).toEqual(['1', '2']);
            select.value = '2';
            select.dispatchEvent(new Event('change', { bubbles: true }));
            await settle();

            expect(switcher).toHaveBeenCalledWith(2);
            const payload = get(urlImportModal.state).payload;
            expect(payload).toMatchObject({ expectedChannelID: 2, personal: false, destination: 'Team', destinationChoice: { driveTitle: 'Team', parentID: '' } });
            expect(mocks.listImportDestinationFolders).toHaveBeenLastCalledWith('');
            expect(host.querySelector('#import-destination-crumbs')?.textContent).toContain('Team');
            // The link still unanswered on drive 1 is checked again for drive 2.
            expect(mocks.resolveURLImports).toHaveBeenLastCalledWith([url], 2, 'pre');
        } finally {
            stop();
        }
    });

    it('shows why a drive switch was refused and stays on the drive', async () => {
        sidebarState.set({
            personal: [{ id: 1, title: 'Personal', kind: 'personal', isActive: true, inviteLink: '' }],
            shared: [{ id: 2, title: 'Team', kind: 'shared', isActive: false, inviteLink: '' }],
            pending: [], activeChannelId: 1, virtualView: null,
        });
        const stop = setURLImportDriveSwitcher(async () => { throw new Error('Wait for the running upload to finish before switching drives.'); });
        mocks.listImportDestinationFolders.mockResolvedValue([]);
        try {
            open(true);
            await settle();
            host.querySelector<HTMLButtonElement>('#url-import-destination-change')?.click();
            await settle();
            const select = host.querySelector<HTMLSelectElement>('#import-destination-drive');
            if (!select) throw new Error('drive menu did not render');
            select.value = '2';
            select.dispatchEvent(new Event('change', { bubbles: true }));
            await settle();
            expect(host.querySelector('.import-destination-error')?.textContent).toContain('Wait for the running upload');
            expect(get(urlImportModal.state).payload?.expectedChannelID).toBe(1);
        } finally {
            stop();
        }
    });

    it('reports a file without links', async () => {
        open(false);
        await settle();
        const input = host.querySelector<HTMLInputElement>('#url-import-file');
        if (!input) throw new Error('file input did not render');
        Object.defineProperty(input, 'files', { value: [new File(['nothing here'], 'empty.txt')], configurable: true });
        input.dispatchEvent(new Event('change', { bubbles: true }));
        await vi.waitFor(() => expect(host.querySelector('.url-import-error')?.textContent).toContain('No http or https links were found in empty.txt.'));
    });
});

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, tick, unmount } from 'svelte';
import UrlImportModal from './UrlImportModal.svelte';
import { urlImportModal } from './url-import-modal-store';

const apiMocks = vi.hoisted(() => ({
    resolveURLImports: vi.fn(),
    resolveArchiveItem: vi.fn(),
}));
vi.mock('../../api/files', () => ({ resolveURLImports: apiMocks.resolveURLImports, resolveArchiveItem: apiMocks.resolveArchiveItem }));

let host: HTMLElement;
let component: ReturnType<typeof mount> | null;
const onCancel = vi.fn();
const onConfirm = vi.fn();

async function settle(): Promise<void> {
    flushSync();
    await tick();
    flushSync();
}

function entry(path: string, size: number, group = 'original') {
    return { path, displayPath: path, size, format: 'File', md5: '', group, warnings: [] as string[] };
}

const itemURL = 'https://archive.org/details/lectures';
const itemArchive = {
    identifier: 'lectures', kind: 'item', title: 'Lectures', manifestVersion: 'v1',
    entries: [
        entry('Documents/book.pdf', 100),
        entry('Documents/notes/ch1.pdf', 10),
        entry('Media/lecture.mp4', 1000),
        entry('Media/lecture.ogv', 900, 'derivative'),
        entry('lectures_meta.xml', 1, 'metadata'),
    ],
    members: [], totalMembers: 0, truncated: false, preselect: '', rejected: 0, warnings: [],
};

function queueButton(): HTMLButtonElement | undefined {
    return [...host.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.includes('Queue'));
}

function buttonWithText(text: string): HTMLButtonElement | undefined {
    return [...host.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.includes(text));
}

function checkboxFor(label: string): HTMLInputElement | null {
    const span = [...host.querySelectorAll('.archive-name')].find((node) => node.textContent?.trim() === label);
    return span?.closest('label')?.querySelector<HTMLInputElement>('input[type="checkbox"]') ?? null;
}

beforeEach(() => {
    onCancel.mockClear();
    onConfirm.mockClear();
    apiMocks.resolveURLImports.mockReset();
    apiMocks.resolveArchiveItem.mockReset();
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

describe('Internet Archive import review', () => {
    it('opens the item picker, applies folder/file selection and queues one item per file with its folder', async () => {
        apiMocks.resolveURLImports.mockResolvedValueOnce([
            { url: itemURL, name: 'Lectures', content_type: '', size: -1, state: 'archive', platform: 'archive', archive: itemArchive },
        ]);
        urlImportModal.open({
            destination: 'Personal / Inbox', personal: true, preflightID: 'pre', expectedChannelID: 1,
            items: [{ id: 'url-1', url: itemURL, displayName: 'lectures' }],
        });
        await settle();
        await vi.waitFor(() => expect(host.querySelector('[data-state="archive"]')?.textContent).toContain('Choose files'));
        expect(host.textContent).toContain('3 selected');
        expect(queueButton()?.textContent).toContain('3');

        buttonWithText('Choose files…')?.click();
        await settle();
        expect(host.textContent).toContain('Select entire item');
        expect(host.textContent).toContain('Personal / Inbox');
        // Auxiliary files start hidden.
        expect(host.textContent).not.toContain('lecture.ogv');

        // Clear the Media folder recursively, then drop one nested file.
        const media = checkboxFor('Media/');
        expect(media?.checked).toBe(true);
        media!.click();
        await settle();
        expect(host.textContent).toContain('2 files selected');

        // Top-level folders start open; deeper folders start collapsed.
        expect(host.querySelector('[aria-label="Collapse Documents"]')).not.toBeNull();
        const notesToggle = [...host.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.getAttribute('aria-label') === 'Expand notes');
        notesToggle?.click();
        await settle();
        checkboxFor('ch1.pdf')?.click();
        await settle();
        expect(host.textContent).toContain('1 files selected');

        buttonWithText('Done')?.click();
        await settle();
        queueButton()?.click();
        expect(onConfirm).toHaveBeenCalledOnce();
        const queued = onConfirm.mock.calls[0][0];
        expect(queued).toHaveLength(1);
        expect(queued[0].archive).toMatchObject({ identifier: 'lectures', path: 'Documents/book.pdf', folder: 'Lectures/Documents', name: 'book.pdf' });
    });

    it('requires listing collection members before anything can be queued', async () => {
        const collectionURL = 'https://archive.org/details/talks';
        apiMocks.resolveURLImports.mockResolvedValueOnce([{
            url: collectionURL, name: 'Talks', content_type: '', size: -1, state: 'archive', platform: 'archive',
            archive: {
                ...itemArchive, identifier: 'talks', kind: 'collection', title: 'Talks', entries: [],
                members: [{ identifier: 'talk1', title: 'Talk one', size: 10, mediaType: 'movies' }], totalMembers: 340, truncated: true,
            },
        }]);
        apiMocks.resolveArchiveItem.mockResolvedValueOnce({ ...itemArchive, identifier: 'talk1', title: 'Talk one', entries: [entry('talk.mp4', 10)] });
        urlImportModal.open({
            destination: 'Team', personal: false, preflightID: 'pre', expectedChannelID: 7,
            items: [{ id: 'url-1', url: collectionURL, displayName: 'talks' }],
        });
        await settle();
        await vi.waitFor(() => expect(host.textContent).toContain('Collection of 340 items'));
        expect(queueButton()?.disabled).toBe(true);

        buttonWithText('Choose items…')?.click();
        await settle();
        expect(host.textContent).toContain('Showing 1 of 340 items');
        checkboxFor('Talk one')?.click();
        await settle();
        buttonWithText('List files of ticked items')?.click();
        await vi.waitFor(() => expect(apiMocks.resolveArchiveItem).toHaveBeenCalledWith('talk1', 7, 'pre'));
        await vi.waitFor(() => expect(host.textContent).toContain('1 files selected'));

        buttonWithText('Done')?.click();
        await settle();
        expect(queueButton()?.disabled).toBe(false);
        queueButton()?.click();
        expect(onConfirm.mock.calls[0][0][0].archive).toMatchObject({ identifier: 'talk1', folder: 'Talks/Talk one (talk1)' });
    });
});

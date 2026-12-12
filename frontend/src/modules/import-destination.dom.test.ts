import { afterEach, describe, expect, it, vi } from 'vitest';
import { get } from 'svelte/store';

const api = vi.hoisted(() => ({ getFolderContents: vi.fn(), createFolderForDrive: vi.fn() }));
vi.mock('../api', () => api);

import {
    createImportDestinationFolder,
    findImportDuplicates,
    forgetImportDestination,
    importDuplicateCandidates,
    initialImportDestination,
    listImportDestinationFolders,
    recentImportDestinations,
    rememberImportDestination,
} from './import-destination';
import { getStartImportAtLastDestination, setStartImportAtLastDestination } from './import-destination-preferences';
import { chooseImportDestination, getChooseImportDestination, setChooseImportDestination } from './import-destination-preferences';
import { importDestinationLabel, urlImportModal } from '../ui/modals/url-import-modal-store';
import { cancelURLImport, confirmURLImport, openURLImportModal, openURLImportReview, setURLImportDestination } from './modals/url-import';

const KEY = 'tdrive.import-choose-destination.v1';

afterEach(() => {
    localStorage.removeItem(KEY);
    localStorage.removeItem('tdrive.import-destination-history.v1');
    localStorage.removeItem('tdrive.import-start-at-last.v1');
    chooseImportDestination.set(false);
    if (get(urlImportModal.state).open) cancelURLImport();
});

describe('import destination preference', () => {
    it('defaults to the open folder and persists the choice', () => {
        expect(getChooseImportDestination()).toBe(false);
        setChooseImportDestination(true);
        expect(localStorage.getItem(KEY)).toBe('ask');
        expect(get(chooseImportDestination)).toBe(true);
        expect(getChooseImportDestination()).toBe(true);
        setChooseImportDestination(false);
        expect(localStorage.getItem(KEY)).toBe('current');
        expect(getChooseImportDestination()).toBe(false);
    });

    it('reads a change made by another window at intake time', () => {
        localStorage.setItem(KEY, 'ask');
        expect(getChooseImportDestination()).toBe(true);
    });

    it('re-hydrates after a fresh module load', async () => {
        localStorage.setItem(KEY, 'ask');
        vi.resetModules();
        const restarted = await import('./import-destination-preferences');
        expect(get(restarted.chooseImportDestination)).toBe(true);
        vi.resetModules();
    });
});

describe('import destination browsing', () => {
    it('lists sub-folders by natural name order', async () => {
        api.getFolderContents.mockResolvedValueOnce({
            folders: [{ id: 3, name: 'b10' }, { id: 1, name: 'B2' }, { id: 2, name: '' }],
            files: [{ id: 9, name: 'file.txt' }],
        });
        await expect(listImportDestinationFolders('parent')).resolves.toEqual([
            { id: '1', name: 'B2' },
            { id: '3', name: 'b10' },
            { id: '2', name: 'Folder' },
        ]);
        expect(api.getFolderContents).toHaveBeenCalledWith('parent');
    });

    it('starts from the open breadcrumb, or the bare folder when the view moved on', () => {
        const path = [{ id: 'a', name: 'A' }, { id: 'b', name: 'B' }];
        expect(initialImportDestination('Drive', 'b', path)).toEqual({ driveTitle: 'Drive', parentID: 'b', path });
        expect(initialImportDestination('Drive', '', [])).toEqual({ driveTitle: 'Drive', parentID: '', path: [] });
        expect(initialImportDestination('Drive', 'x', path)).toEqual({ driveTitle: 'Drive', parentID: 'x', path: [{ id: 'x', name: 'Selected folder' }] });
    });

    it('labels a destination from the drive and folder names', () => {
        expect(importDestinationLabel({ driveTitle: 'Drive', parentID: '', path: [] })).toBe('Drive');
        expect(importDestinationLabel({ driveTitle: 'Drive', parentID: 'b', path: [{ id: 'a', name: 'A' }, { id: 'b', name: 'B' }] })).toBe('Drive / A / B');
    });
});

describe('import review destination', () => {
    const base = { destination: 'Drive', personal: true, preflightID: 'p', expectedChannelID: 1 };

    it('settles with the destination chosen in the review', async () => {
        const pending = openURLImportReview({ ...base, destinationChoice: { driveTitle: 'Drive', parentID: '', path: [] } });
        setURLImportDestination({ driveTitle: 'Drive', parentID: 'b', path: [{ id: 'a', name: 'A' }, { id: 'b', name: 'B' }] });
        expect(get(urlImportModal.state).payload?.destination).toBe('Drive / A / B');
        const item = { id: '1', url: 'https://example.com/a.bin', displayName: 'a.bin' };
        confirmURLImport([item]);
        const result = await pending;
        expect(result?.items).toEqual([item]);
        expect(result?.payload.destinationChoice?.parentID).toBe('b');
        expect(result?.payload.destination).toBe('Drive / A / B');
    });

    it('ignores a destination change when the review does not offer one', async () => {
        const pending = openURLImportModal(base);
        setURLImportDestination({ driveTitle: 'Drive', parentID: 'b', path: [{ id: 'b', name: 'B' }] });
        expect(get(urlImportModal.state).payload?.destination).toBe('Drive');
        cancelURLImport();
        await expect(pending).resolves.toBeNull();
    });
});

describe('recent import destinations', () => {
    const docs = { parentID: 'docs', path: [{ id: 'docs', name: 'Docs' }] };

    it('keeps the newest five folders per drive without repeats', () => {
        for (let index = 0; index < 7; index += 1) {
            rememberImportDestination(1, { parentID: `f${index}`, path: [{ id: `f${index}`, name: `F${index}` }] });
        }
        rememberImportDestination(1, { parentID: 'f5', path: [{ id: 'f5', name: 'F5' }] });
        rememberImportDestination(2, docs);
        expect(recentImportDestinations(1).map((entry) => entry.parentID)).toEqual(['f5', 'f6', 'f4', 'f3', 'f2']);
        expect(recentImportDestinations(2)).toEqual([docs]);
        expect(recentImportDestinations(3)).toEqual([]);
    });

    it('remembers the drive root and forgets a folder on request', () => {
        rememberImportDestination(1, { parentID: '', path: [] });
        rememberImportDestination(1, docs);
        forgetImportDestination(1, 'docs');
        expect(recentImportDestinations(1)).toEqual([{ parentID: '', path: [] }]);
    });

    it('ignores malformed or inconsistent stored history', () => {
        localStorage.setItem('tdrive.import-destination-history.v1', JSON.stringify({
            1: [{ parentID: 'x', path: [{ id: 'y', name: 'Y' }] }, docs, 'junk', { parentID: 5, path: [] }],
            nope: [docs],
        }));
        expect(recentImportDestinations(1)).toEqual([docs]);
        localStorage.setItem('tdrive.import-destination-history.v1', '{not json');
        expect(recentImportDestinations(1)).toEqual([]);
    });

    it('starts at the remembered folder when asked to', () => {
        expect(initialImportDestination('Drive', 'open', [{ id: 'open', name: 'Open' }], docs))
            .toEqual({ driveTitle: 'Drive', parentID: 'docs', path: [{ id: 'docs', name: 'Docs' }] });
        expect(getStartImportAtLastDestination()).toBe(false);
        setStartImportAtLastDestination(true);
        expect(getStartImportAtLastDestination()).toBe(true);
        setStartImportAtLastDestination(false);
        expect(localStorage.getItem('tdrive.import-start-at-last.v1')).toBe('open');
    });
});

describe('creating a destination folder', () => {
    it('trims the name and creates it in the open drive', async () => {
        api.createFolderForDrive.mockResolvedValueOnce({ id: 42, name: 'New' });
        await expect(createImportDestinationFolder('  New  ', 'parent', 7)).resolves.toEqual({ id: '42', name: 'New' });
        expect(api.createFolderForDrive).toHaveBeenCalledWith('New', 'parent', 7);
    });

    it('rejects names the drive cannot hold before calling the backend', async () => {
        api.createFolderForDrive.mockClear();
        await expect(createImportDestinationFolder('   ', '', 1)).rejects.toThrow('Enter a folder name.');
        await expect(createImportDestinationFolder('a/b', '', 1)).rejects.toThrow('cannot contain');
        await expect(createImportDestinationFolder('..', '', 1)).rejects.toThrow('cannot contain');
        await expect(createImportDestinationFolder('x'.repeat(256), '', 1)).rejects.toThrow('255');
        expect(api.createFolderForDrive).not.toHaveBeenCalled();
    });
});

describe('duplicate check', () => {
    const preflight = {
        'https://a.test/file.bin': { url: 'https://a.test/file.bin', name: 'file.bin', content_type: '', size: 10, state: 'valid' as const },
        'https://a.test/unknown': { url: 'https://a.test/unknown', name: 'unknown', content_type: '', size: -1, state: 'unknown-size' as const },
        'https://x.test/post': {
            url: 'https://x.test/post', name: 'post', content_type: '', size: -1, state: 'platform' as const,
            media: [{ id: 'm1', kind: 'video' as const, name: 'clip.mp4', title: '', variants: [{ id: 'v1', label: '720p', size: 30, available: true }] }],
        },
    };

    it('lists rows whose name and size are known and land in the destination itself', () => {
        const items = [
            { id: 'a', url: 'https://a.test/file.bin', displayName: 'file' },
            { id: 'b', url: 'https://a.test/unknown', displayName: 'unknown' },
            { id: 'c', url: 'https://x.test/post', displayName: 'clip.mp4', mediaID: 'm1', variantID: 'v1' },
            { id: 'd', url: 'https://archive.org/details/x', displayName: 'x', archive: { identifier: 'x', path: 'a.pdf', size: 5, md5: '', folder: '', name: 'a.pdf' } },
            { id: 'e', url: 'https://archive.org/details/x', displayName: 'x', archive: { identifier: 'x', path: 'b.pdf', size: 5, md5: '', folder: 'X', name: 'b.pdf' } },
            { id: 'f', sourceKind: 'file' as const, stage: { id: 's', token: 't', name: 'photo.jpg', size: 7, sourceKind: 'file' as const }, displayName: 'photo.jpg', size: 7 },
        ];
        expect(importDuplicateCandidates(items as never, preflight as never)).toEqual([
            { id: 'a', name: 'file.bin', size: 10 },
            { id: 'c', name: 'clip.mp4', size: 30 },
            { id: 'd', name: 'a.pdf', size: 5 },
            { id: 'f', name: 'photo.jpg', size: 7 },
        ]);
    });

    it('matches files already in the folder by name (any case) and size', async () => {
        api.getFolderContents.mockResolvedValueOnce({ folders: [], files: [{ name: 'FILE.bin', size: 10 }, { name: 'a.pdf', size: 6 }] });
        await expect(findImportDuplicates('dest', [
            { id: 'a', name: 'file.bin', size: 10 },
            { id: 'd', name: 'a.pdf', size: 5 },
        ])).resolves.toEqual(['a']);
        expect(api.getFolderContents).toHaveBeenLastCalledWith('dest');
    });

    it('does not list the folder when nothing can collide', async () => {
        api.getFolderContents.mockClear();
        await expect(findImportDuplicates('dest', [])).resolves.toEqual([]);
        expect(api.getFolderContents).not.toHaveBeenCalled();
    });
});

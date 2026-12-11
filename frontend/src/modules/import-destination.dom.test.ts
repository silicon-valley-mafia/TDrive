import { afterEach, describe, expect, it, vi } from 'vitest';
import { get } from 'svelte/store';

const api = vi.hoisted(() => ({ getFolderContents: vi.fn() }));
vi.mock('../api', () => api);

import { initialImportDestination, listImportDestinationFolders } from './import-destination';
import { chooseImportDestination, getChooseImportDestination, setChooseImportDestination } from './import-destination-preferences';
import { importDestinationLabel, urlImportModal } from '../ui/modals/url-import-modal-store';
import { cancelURLImport, confirmURLImport, openURLImportModal, openURLImportReview, setURLImportDestination } from './modals/url-import';

const KEY = 'tdrive.import-choose-destination.v1';

afterEach(() => {
    localStorage.removeItem(KEY);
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

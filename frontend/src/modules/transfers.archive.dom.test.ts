import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { get } from 'svelte/store';
import { idleTransferActivity, state } from '../state';
import type { URLImportItem } from './url-import-model';

const mocks = vi.hoisted(() => ({
    dismissNotification: vi.fn(),
    markTransferDone: vi.fn(),
    notify: vi.fn(),
    openURLImportModal: vi.fn(),
    openURLImportReview: vi.fn(),
    pushTransferStart: vi.fn(),
    updateTransferName: vi.fn(),
    updateTransferProgress: vi.fn(),
    refreshFiles: vi.fn(),
    wasUploadCanceled: vi.fn(() => false),
    cancelSingleUpload: vi.fn(),
    BrowserFileImportError: class extends Error {
        readonly phase: 'staging' | 'upload';
        constructor(phase: 'staging' | 'upload', message: string) {
            super(message);
            this.phase = phase;
        }
    },
    appendURLImportReviewItems: vi.fn(),
}));

const eventListeners = vi.hoisted(() => new Map<string, (...args: unknown[]) => void>());
const eventsOn = vi.hoisted(() => vi.fn((eventName: string, callback: (event: { name: string; data: unknown[] }) => void) => {
    eventListeners.set(eventName, (...args: unknown[]) => callback({ name: eventName, data: args }));
    return () => eventListeners.delete(eventName);
}));
const app = vi.hoisted(() => ({
    ImportURLToDriveFS: vi.fn(),
    ImportArchiveFileToDriveFS: vi.fn(),
    CreateImportFolderForDrive: vi.fn(),
    BeginURLImportPreflight: vi.fn(),
    EndURLImportPreflight: vi.fn(),
    BeginURLImportBatch: vi.fn(),
    BeginURLImportBatchFor: vi.fn(),
    EndURLImportBatch: vi.fn(),
    BeginBrowserFileImport: vi.fn(),
    WriteBrowserFileImportChunk: vi.fn(),
    ImportBrowserFileToDriveFS: vi.fn(),
    AbortBrowserFileImport: vi.fn(),
    CancelUpload: vi.fn(),
    ReleaseUploadSources: vi.fn(),
    ListResumableUploads: vi.fn(),
    PauseUploads: vi.fn(),
    ResumeUploads: vi.fn(),
    FlushEvents: vi.fn(),
}));

vi.mock('../../bindings/TDrive/internal/app/app', () => app);
vi.mock('@wailsio/runtime', () => ({ Events: { On: eventsOn } }));
vi.mock('./notifications', () => ({ notify: mocks.notify, dismissNotification: mocks.dismissNotification }));
vi.mock('./app-actions', () => ({ appActions: () => ({ refreshFiles: mocks.refreshFiles }) }));
vi.mock('./notif-bell', () => ({
    forgetResumableUpload: vi.fn(),
    setTransferNote: vi.fn(),
    markTransferDone: mocks.markTransferDone,
    pushTransferStart: mocks.pushTransferStart,
    updateTransferName: mocks.updateTransferName,
    updateTransferProgress: mocks.updateTransferProgress,
    wasUploadCanceled: mocks.wasUploadCanceled,
    cancelSingleUpload: mocks.cancelSingleUpload,
}));
vi.mock('./encryption', () => ({ loadEncryptionStatus: vi.fn() }));
vi.mock('./modals/url-import', () => ({
    openURLImportModal: mocks.openURLImportModal,
    openURLImportReview: mocks.openURLImportReview,
    appendURLImportReviewItems: mocks.appendURLImportReviewItems,
}));
vi.mock('./browser-file-import', () => ({
    BrowserFileImportError: mocks.BrowserFileImportError,
    importBrowserFile: vi.fn(),
    importBrowserDataURI: vi.fn(),
    inspectBrowserDataURI: vi.fn(),
    stageBrowserFileForReview: vi.fn(),
    stageBrowserDataURIForReview: vi.fn(),
    discardBrowserFileReviewStage: vi.fn(),
    takeBrowserFileReviewStage: vi.fn(),
}));
vi.mock('./modals/import-options', () => ({ openImportOptionsModal: vi.fn(), cancelImportOptions: vi.fn() }));
vi.mock('./modals/upload-options', () => ({ openUploadOptionsModal: vi.fn().mockResolvedValue({ encrypt: false }), cancelUploadOptions: vi.fn() }));
vi.mock('./modals/encryption-setup', () => ({ openEncryptionSetupModal: vi.fn() }));
vi.mock('./modals/encryption-password', () => ({ openEncryptionPasswordModal: vi.fn() }));
vi.mock('../ui/chrome/UploadMenu.svelte', () => ({ default: {} }));
vi.mock('../ui/mount', () => ({ mountSvelte: vi.fn() }));

import { activateTransferSurfaces, importURLForCurrentFolder } from './transfers';

let deactivateTransfers = () => {};

function archiveItem(path: string, folder: string, name = path.split('/').pop() ?? path): URLImportItem {
    return {
        id: `url-1:lectures:${path}`,
        url: 'https://archive.org/details/lectures',
        displayName: name,
        archive: { identifier: 'lectures', path, size: 10, md5: '', folder, name },
    };
}

beforeEach(() => {
    vi.clearAllMocks();
    eventListeners.clear();
    state.activeChannel = { id: 1, title: 'Test drive', kind: 'personal' };
    state.currentFolderId = 'dest';
    state.virtualView = null;
    state.transferActivity = idleTransferActivity;
    state.cancelingUpload = false;
    state.importBatch = null;
    state.uploadBatch = null;
    state.uploadTransfers = new Map();
    app.FlushEvents.mockImplementation(async (token: string) => { eventListeners.get('events_flushed')?.(token); });
    app.BeginURLImportBatch.mockResolvedValue('small-batch');
    app.BeginURLImportBatchFor.mockResolvedValue('large-batch');
    app.EndURLImportBatch.mockResolvedValue(undefined);
    app.BeginURLImportPreflight.mockResolvedValue('preflight');
    app.EndURLImportPreflight.mockResolvedValue(undefined);
    app.ImportArchiveFileToDriveFS.mockImplementation(async (_id: string, _path: string, _size: number, _md5: string, name: string) => (
        { result: { ok: true }, files: [{ name, size: 10 }], failures: [] }
    ));
    let next = 0;
    app.CreateImportFolderForDrive.mockImplementation(async (name: string, parent: string) => {
        if (name === 'Broken') throw new Error('folder refused');
        next += 1;
        return { id: `folder-${next}`, name, parent_id: parent };
    });
    deactivateTransfers = activateTransferSurfaces();
});

afterEach(() => {
    localStorage.removeItem('tdrive.import-choose-destination.v1');
    state.folderPath = [];
    state.activeChannel = null;
    state.transferActivity = idleTransferActivity;
    deactivateTransfers();
});

describe('Internet Archive import queue', () => {
    it('creates each destination folder once, parents first, and uploads every file into its folder', async () => {
        const items = [
            archiveItem('Documents/book.pdf', 'Lectures/Documents'),
            archiveItem('Documents/notes/ch1.pdf', 'Lectures/Documents/notes'),
            archiveItem('Documents/notes/ch2.pdf', 'Lectures/Documents/notes'),
            archiveItem('readme.txt', 'Lectures'),
        ];
        mocks.openURLImportModal.mockResolvedValueOnce(items);
        const { uploadActivities } = await import('../ui/notifications/upload-activity-store');

        importURLForCurrentFolder();
        await vi.waitFor(() => expect(get(uploadActivities)[0]?.status).toBe('done'));

        expect(app.CreateImportFolderForDrive.mock.calls).toEqual([
            ['Lectures', 'dest', 1],
            ['Documents', 'folder-1', 1],
            ['notes', 'folder-2', 1],
        ]);
        const parents = app.ImportArchiveFileToDriveFS.mock.calls.map((call) => [call[1], call[5]]);
        expect(parents).toEqual([
            ['Documents/book.pdf', 'folder-2'],
            ['Documents/notes/ch1.pdf', 'folder-3'],
            ['Documents/notes/ch2.pdf', 'folder-3'],
            ['readme.txt', 'folder-1'],
        ]);
        expect(app.ImportArchiveFileToDriveFS).toHaveBeenCalledWith('lectures', 'readme.txt', 10, '', 'readme.txt', 'folder-1', false, 1, 'small-batch');
        expect(app.ImportURLToDriveFS).not.toHaveBeenCalled();
    });

    it('fails only the files under a folder that cannot be created and finishes the rest', async () => {
        const items = [
            archiveItem('Broken/a.pdf', 'Broken'),
            archiveItem('Broken/b.pdf', 'Broken'),
            archiveItem('ok.pdf', ''),
        ];
        mocks.openURLImportModal.mockResolvedValueOnce(items);
        const { uploadActivities } = await import('../ui/notifications/upload-activity-store');
        const before = get(uploadActivities).length;

        importURLForCurrentFolder();
        await vi.waitFor(() => expect(get(uploadActivities)[before]?.status).toBe('failed'));

        // The broken folder is attempted once, not once per file.
        expect(app.CreateImportFolderForDrive).toHaveBeenCalledTimes(1);
        expect(app.ImportArchiveFileToDriveFS).toHaveBeenCalledTimes(1);
        expect(app.ImportArchiveFileToDriveFS.mock.calls[0][5]).toBe('dest');
        expect(get(uploadActivities)[before].files.map((file) => file.status)).toEqual(['failed', 'failed', 'done']);
    });

    it('starts a sized batch for selections larger than 20 files', async () => {
        const items = Array.from({ length: 25 }, (_, index) => archiveItem(`f${index}.bin`, ''));
        mocks.openURLImportModal.mockResolvedValueOnce(items);
        const { uploadActivities } = await import('../ui/notifications/upload-activity-store');
        const before = get(uploadActivities).length;

        importURLForCurrentFolder();
        await vi.waitFor(() => expect(get(uploadActivities)[before]?.status).toBe('done'));
        expect(app.BeginURLImportBatchFor).toHaveBeenCalledWith(25);
        expect(app.BeginURLImportBatch).not.toHaveBeenCalled();
        expect(app.ImportArchiveFileToDriveFS).toHaveBeenCalledTimes(25);
    });
});

describe('Import destination choice', () => {
    it('keeps the plain review when Settings does not ask for a destination', async () => {
        mocks.openURLImportModal.mockResolvedValueOnce(null);
        importURLForCurrentFolder();
        await vi.waitFor(() => expect(mocks.openURLImportModal).toHaveBeenCalledOnce());
        expect(mocks.openURLImportReview).not.toHaveBeenCalled();
        expect(mocks.openURLImportModal.mock.calls[0][0]).not.toHaveProperty('destinationChoice');
    });

    it('offers the open folder as the starting point and imports into the folder picked in the review', async () => {
        localStorage.setItem('tdrive.import-choose-destination.v1', 'ask');
        state.folderPath = [{ id: 'dest', name: 'Dest' }];
        mocks.openURLImportReview.mockImplementationOnce(async (payload: Record<string, unknown>) => ({
            items: [archiveItem('Documents/book.pdf', 'Lectures/Documents'), archiveItem('readme.txt', '')],
            payload: {
                ...payload,
                destination: 'Test drive / Archive / 2024',
                destinationChoice: { driveTitle: 'Test drive', parentID: 'picked', path: [{ id: 'archive', name: 'Archive' }, { id: 'picked', name: '2024' }] },
            },
        }));
        const { uploadActivities } = await import('../ui/notifications/upload-activity-store');
        const before = get(uploadActivities).length;

        importURLForCurrentFolder();
        await vi.waitFor(() => expect(get(uploadActivities)[before]?.status).toBe('done'));

        expect(mocks.openURLImportModal).not.toHaveBeenCalled();
        expect(mocks.openURLImportReview.mock.calls[0][0]).toMatchObject({
            destination: 'Test drive / Dest',
            expectedChannelID: 1,
            destinationChoice: { driveTitle: 'Test drive', parentID: 'dest', path: [{ id: 'dest', name: 'Dest' }] },
        });
        // Folders are created under the picked folder and loose files land in it.
        expect(app.CreateImportFolderForDrive.mock.calls[0]).toEqual(['Lectures', 'picked', 1]);
        const parents = app.ImportArchiveFileToDriveFS.mock.calls.map((call) => [call[1], call[5]]);
        expect(parents).toEqual([
            ['Documents/book.pdf', 'folder-2'],
            ['readme.txt', 'picked'],
        ]);
        expect(JSON.stringify(get(uploadActivities)[before])).toContain('Test drive / Archive / 2024');
    });

    it('imports into the open folder when the destination is left unchanged', async () => {
        localStorage.setItem('tdrive.import-choose-destination.v1', 'ask');
        mocks.openURLImportReview.mockImplementationOnce(async (payload: Record<string, unknown>) => ({
            items: [archiveItem('readme.txt', '')],
            payload,
        }));
        const { uploadActivities } = await import('../ui/notifications/upload-activity-store');
        const before = get(uploadActivities).length;

        importURLForCurrentFolder();
        await vi.waitFor(() => expect(get(uploadActivities)[before]?.status).toBe('done'));
        expect(app.ImportArchiveFileToDriveFS.mock.calls[0][5]).toBe('dest');
    });
});

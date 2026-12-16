// A bulk move that fails part-way has still moved the items before the
// failure. The list has to show that, and a retry must only send what is left.

import { afterEach, describe, expect, it, vi } from 'vitest';
import { get } from 'svelte/store';

const moveFileMock = vi.fn();
const appActionMocks = vi.hoisted(() => ({ refreshFiles: vi.fn() }));
vi.mock('../../../bindings/TDrive/internal/app/app', () => ({
    ImportURLToDriveFS: vi.fn(),
    AbortBrowserFileImport: vi.fn(),
    BeginBrowserFileImport: vi.fn(),
    ImportBrowserFileToDriveFS: vi.fn(),
    WriteBrowserFileImportChunk: vi.fn(),
    BeginURLImportBatch: vi.fn(),
    EndURLImportBatch: vi.fn(),
    MoveFile: (...args: unknown[]) => moveFileMock(...args),
    MoveFolder: vi.fn(),
    GetFolderContents: vi.fn(async () => ({ folders: [], files: [] })),
}));
vi.mock('../app-actions', () => ({ appActions: () => appActionMocks }));

import { confirmMove, openMoveModal } from './move';
import { moveModal } from '../../ui/modals/move-modal-store';

afterEach(() => {
    moveFileMock.mockReset();
    appActionMocks.refreshFiles.mockReset();
    moveModal.close();
});

describe('confirmMove', () => {
    it('refreshes after a partial bulk move and retries only the items left', async () => {
        moveFileMock
            .mockResolvedValueOnce({ ok: true })
            .mockResolvedValueOnce({ ok: false, error: { code: 'operation_failed', message: 'Telegram refused the move' } });
        openMoveModal({ type: 'bulk', parentId: 'source', items: [
            { type: 'file', id: 42, name: 'first.png' },
            { type: 'file', id: 43, name: 'second.png' },
        ] });

        await confirmMove();

        expect(moveFileMock).toHaveBeenCalledTimes(2);
        expect(appActionMocks.refreshFiles).toHaveBeenCalledTimes(1);
        expect(get(moveModal.state).open).toBe(true);
        expect(get(moveModal.state).error).not.toBe('');
        expect(get(moveModal.state).payload?.title).toBe('Move 1 item');

        moveFileMock.mockResolvedValue({ ok: true });
        await confirmMove();

        expect(moveFileMock).toHaveBeenCalledTimes(3);
        expect(moveFileMock).toHaveBeenLastCalledWith(43, '');
        expect(get(moveModal.state).open).toBe(false);
        expect(appActionMocks.refreshFiles).toHaveBeenCalledTimes(2);
    });

    it('leaves the list alone when the first item of a bulk move fails', async () => {
        moveFileMock.mockResolvedValue({ ok: false, error: { code: 'operation_failed', message: 'Telegram refused the move' } });
        openMoveModal({ type: 'bulk', parentId: 'source', items: [
            { type: 'file', id: 42, name: 'first.png' },
            { type: 'file', id: 43, name: 'second.png' },
        ] });

        await confirmMove();

        expect(moveFileMock).toHaveBeenCalledTimes(1);
        expect(appActionMocks.refreshFiles).not.toHaveBeenCalled();
        expect(get(moveModal.state).payload?.title).toBe('Move 2 items');
    });
});

import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
    begin: vi.fn(),
    write: vi.fn(),
    upload: vi.fn(),
    abort: vi.fn(),
}));

vi.mock('../api', () => ({
    beginBrowserFileImport: mocks.begin,
    writeBrowserFileImportChunk: mocks.write,
    importBrowserFileToDriveFs: mocks.upload,
    abortBrowserFileImport: mocks.abort,
}));

import {
    importBrowserDataURI,
    importBrowserFile,
    inspectBrowserDataURI,
    stageBrowserFileForReview,
    stageBrowserDataURIForReview,
    takeBrowserFileReviewStage,
    discardBrowserFileReviewStage,
} from './browser-file-import';

function decodedLength(base64: string): number {
    return atob(base64).length;
}

describe('browser file intake bridge', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        mocks.begin.mockResolvedValue('opaque-stage-token');
        mocks.write.mockImplementation(async (_token: string, offset: number, chunk: string) => offset + decodedLength(chunk));
        mocks.upload.mockResolvedValue({
            result: { ok: true },
            files: [{ name: 'photo.png', size: 5 }],
            failures: [],
        });
        mocks.abort.mockResolvedValue(undefined);
    });

    it('retains a File by reference for review and releases it exactly once on confirmation', async () => {
        const file = new File(['photo'], 'review.png', { type: 'image/png' });
        const stage = await stageBrowserFileForReview(file);
        expect(stage).toMatchObject({ name: 'review.png', size: 5, sourceKind: 'file' });
        expect(takeBrowserFileReviewStage(stage)).toEqual({ kind: 'file', file });
        expect(takeBrowserFileReviewStage(stage)).toBeNull();
    });

    it('discards a data-URI review source without staging or decoding its bytes', async () => {
        const dataURI = 'data:image/png;base64,SGVsbG8=';
        const stage = await stageBrowserDataURIForReview(dataURI);
        expect(stage).toMatchObject({ name: 'Dropped image', size: 5, sourceKind: 'data-uri' });
        discardBrowserFileReviewStage(stage);
        expect(takeBrowserFileReviewStage(stage)).toBeNull();
        expect(mocks.begin).not.toHaveBeenCalled();
    });

    it('bounds retained browser review sources and releases capacity after discard', async () => {
        const stages = [];
        try {
            for (let index = 0; index < 20; index += 1) {
                const file = new File([String(index)], `review-${index}.png`, { type: 'image/png' });
                stages.push(await stageBrowserFileForReview(file));
            }
            await expect(stageBrowserFileForReview(new File(['extra'], 'overflow.png')))
                .rejects.toThrow('The review is limited to 20 items.');
        } finally {
            stages.forEach(discardBrowserFileReviewStage);
        }

        const afterDiscard = await stageBrowserFileForReview(new File(['next'], 'after-discard.png'));
        expect(takeBrowserFileReviewStage(afterDiscard)).toMatchObject({ kind: 'file' });
    });

    it('streams a File in bounded chunks and preserves byte offsets', async () => {
        const bytes = new Uint8Array(128 * 1024 + 3);
        for (let index = 0; index < bytes.length; index += 1) bytes[index] = index % 251;
        const file = new File([bytes.buffer as ArrayBuffer], 'photo.png', { type: 'image/png' });
        const progress: number[] = [];

        const result = await importBrowserFile(file, 'folder-1', true, 42, 'batch-1',
            (received) => progress.push(received));

        expect(mocks.begin).toHaveBeenCalledWith('photo.png', bytes.length, 42, 'batch-1', false);
        expect(mocks.write).toHaveBeenCalledTimes(2);
        expect(mocks.write.mock.calls.map((call) => call[1])).toEqual([0, 128 * 1024]);
        expect(mocks.write.mock.calls.map((call) => decodedLength(call[2]))).toEqual([128 * 1024, 3]);
        expect(progress).toEqual([128 * 1024, bytes.length]);
        expect(mocks.upload).toHaveBeenCalledWith('opaque-stage-token', 'folder-1', true, 42, 'batch-1');
        expect(mocks.abort).toHaveBeenCalledWith('opaque-stage-token');
        expect(result.result.ok).toBe(true);
    });

    it('streams base64 data URLs without decoding the full body into memory', async () => {
        const result = await importBrowserDataURI('data:image/png;base64,SGVsbG8=', 'folder-2', false, 43, 'batch-2');

        expect(inspectBrowserDataURI('data:image/png;base64,SGVsbG8=')).toEqual({ name: 'Dropped image', size: 5 });
        expect(mocks.begin).toHaveBeenCalledWith('Dropped image', 5, 43, 'batch-2', true);
        expect(mocks.write).toHaveBeenCalledWith('opaque-stage-token', 0, 'SGVsbG8=');
        expect(mocks.upload).toHaveBeenCalledWith('opaque-stage-token', 'folder-2', false, 43, 'batch-2');
        expect(mocks.abort).toHaveBeenCalledWith('opaque-stage-token');
        expect(result.result.ok).toBe(true);
    });

    it('percent-decodes data URLs through bounded byte chunks', async () => {
        await importBrowserDataURI('data:video/mp4,%48%65%6C%6C%6F', 'folder-3', false, 44, 'batch-3');

        expect(mocks.begin).toHaveBeenCalledWith('Dropped video', 5, 44, 'batch-3', true);
        expect(mocks.write).toHaveBeenCalledWith('opaque-stage-token', 0, 'SGVsbG8=');
    });

    it('rejects unsupported, malformed and oversized data URLs before opening staging', async () => {
        expect(() => inspectBrowserDataURI('data:text/html;base64,SGVsbG8=')).toThrow();
        expect(() => inspectBrowserDataURI('data:image/png,%GG')).toThrow();
        await expect(importBrowserDataURI('data:image/png;base64,SGVsbG8', 'folder-4', false, 45, 'batch-4')).rejects.toThrow();
        expect(mocks.begin).not.toHaveBeenCalled();
        expect(mocks.write).not.toHaveBeenCalled();
    });

    it('aborts incomplete staging when a chunk write fails', async () => {
        mocks.write.mockRejectedValueOnce(new Error('disk full'));
        const file = new File(['bytes'], 'clip.mp4', { type: 'video/mp4' });

        await expect(importBrowserFile(file, 'folder-5', false, 46, 'batch-5')).rejects.toMatchObject({
            name: 'BrowserFileImportError',
            phase: 'staging',
        });
        expect(mocks.upload).not.toHaveBeenCalled();
        expect(mocks.abort).toHaveBeenCalledWith('opaque-stage-token');
    });
});

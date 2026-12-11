import { beforeEach, describe, expect, it } from 'vitest';
import {
    clearPendingImports,
    finishPendingImport,
    getPersistImportQueue,
    importSourceFor,
    pendingImportURLs,
    rememberImportSource,
    setPersistImportQueue,
    setRememberImportSources,
    shareableSourceURL,
    trackPendingImport,
} from './import-extras';

describe('import extras', () => {
    beforeEach(() => {
        localStorage.clear();
    });

    it('never keeps credentials, signed or non-http links', () => {
        expect(shareableSourceURL('https://example.com/a.zip?download=1#frag')).toBe('https://example.com/a.zip?download=1');
        for (const raw of [
            'https://user:pw@example.com/a',
            'https://bucket.s3.amazonaws.com/a?X-Amz-Signature=abc&X-Amz-Expires=60',
            'https://storage.googleapis.com/b/o?X-Goog-Signature=abc',
            'https://acct.blob.core.windows.net/c/b?sv=2020&sig=abc',
            'https://cdn.example/a?token=secret',
            'https://d111.cloudfront.net/a?Expires=1&Signature=x&Key-Pair-Id=y',
            'ftp://example.com/a',
            'data:text/plain,hi',
            `https://example.com/${'a'.repeat(3000)}`,
            'not a url',
        ]) {
            expect(shareableSourceURL(raw), raw).toBeNull();
        }
    });

    it('remembers source links only when enabled and forgets them when turned off', () => {
        rememberImportSource(7, 42, 'https://example.com/a.pdf');
        expect(importSourceFor(7, 42)).toBeNull();
        setRememberImportSources(true);
        rememberImportSource(7, 42, 'https://example.com/a.pdf');
        rememberImportSource(7, 43, 'https://cdn.example/b?sig=1');
        expect(importSourceFor(7, 42)).toBe('https://example.com/a.pdf');
        expect(importSourceFor(8, 42)).toBeNull();
        expect(importSourceFor(7, 43)).toBeNull();
        setRememberImportSources(false);
        setRememberImportSources(true);
        expect(importSourceFor(7, 42)).toBeNull();
    });

    it('caps the source store', () => {
        setRememberImportSources(true);
        for (let id = 1; id <= 2100; id += 1) rememberImportSource(1, id, `https://example.com/${id}`);
        expect(importSourceFor(1, 2100)).toBe('https://example.com/2100');
        expect(importSourceFor(1, 1)).toBeNull();
    });

    it('keeps unfinished links only when enabled, until they finish', () => {
        expect(trackPendingImport('https://example.com/a')).toBeNull();
        setPersistImportQueue(true);
        expect(getPersistImportQueue()).toBe(true);
        const a = trackPendingImport('https://example.com/a');
        const b = trackPendingImport('https://example.com/b');
        const again = trackPendingImport('https://example.com/a');
        expect(trackPendingImport('https://cdn.example/x?token=1')).toBeNull();
        expect(pendingImportURLs()).toEqual(['https://example.com/a', 'https://example.com/b']);
        finishPendingImport(a);
        finishPendingImport(again);
        expect(pendingImportURLs()).toEqual(['https://example.com/b']);
        finishPendingImport(b);
        expect(pendingImportURLs()).toEqual([]);
        trackPendingImport('https://example.com/c');
        clearPendingImports();
        expect(pendingImportURLs()).toEqual([]);
        trackPendingImport('https://example.com/d');
        setPersistImportQueue(false);
        expect(pendingImportURLs()).toEqual([]);
    });

    it('survives corrupted storage', () => {
        localStorage.setItem('tdrive.import-remember-sources.v1', 'on');
        localStorage.setItem('tdrive.import-sources.v1', '{not json');
        localStorage.setItem('tdrive.import-queue.v1', '[1, null, {"id": 3}]');
        expect(importSourceFor(1, 1)).toBeNull();
        expect(pendingImportURLs()).toEqual([]);
    });
});

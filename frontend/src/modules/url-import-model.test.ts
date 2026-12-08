import { describe, expect, it } from 'vitest';
import { MAX_URL_IMPORT_ITEMS, parseURLImportList, safeURLImportName } from './url-import-model';

describe('URL import list parser', () => {
    it('accepts one direct HTTP or HTTPS URL per line', () => {
        const result = parseURLImportList('https://example.test/a.mp4\nhttp://files.test/b.zip');
        expect(result.items.map((item) => item.displayName)).toEqual(['a.mp4', 'b.zip']);
        expect(result.invalid).toEqual([]);
    });

    it('rejects non-HTTP schemes, credentials and malformed lines', () => {
        const result = parseURLImportList('ftp://files.test/a\nhttps://user:pass@example.test/b\nnot a URL');
        expect(result.items).toHaveLength(0);
        expect(result.invalid).toHaveLength(3);
    });

    it('deduplicates equivalent URLs after dropping fragments', () => {
        const result = parseURLImportList('https://example.test/a#one\nhttps://example.test/a#two');
        expect(result.items).toHaveLength(1);
        expect(result.duplicates).toBe(1);
    });

    it('caps the review list at 20 valid unique items', () => {
        const lines = Array.from({ length: MAX_URL_IMPORT_ITEMS + 1 }, (_, i) => `https://example.test/${i}.mp4`).join('\n');
        const result = parseURLImportList(lines);
        expect(result.items).toHaveLength(MAX_URL_IMPORT_ITEMS);
        expect(result.exceededLimit).toBe(true);
    });

    it('never puts query or fragment data into the display name', () => {
        expect(safeURLImportName('https://example.test/video.mp4?token=secret#frag')).toBe('video.mp4');
        expect(safeURLImportName('https://example.test/?token=secret')).toBe('example.test');
    });
});

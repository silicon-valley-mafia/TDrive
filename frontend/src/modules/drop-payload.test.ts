import { describe, expect, it } from 'vitest';
import { readDropPayload } from './drop-payload';
import { MAX_URL_IMPORT_ITEMS, MAX_URL_IMPORT_TEXT_BYTES, MAX_URL_IMPORT_URL_BYTES } from './url-import-model';

function transfer(values: Record<string, string>, files: File[] = [], items: DataTransferItem[] = []) {
    return {
        files,
        items,
        getData: (format: string) => values[format] ?? '',
    } as unknown as DataTransfer;
}

describe('browser drop payload classifier', () => {
    it('prefers actual file bytes when DataTransfer.files is populated', () => {
        const file = new File(['image bytes'], 'photo.png', { type: 'image/png' });
        expect(readDropPayload(transfer({
            'text/uri-list': 'https://example.test/photo.png',
        }, [file]))).toEqual({ kind: 'files', files: [file] });
    });

    it('recovers actual File bytes from file-kind DataTransfer.items when files is empty', () => {
        const file = new File(['clipboard image'], 'clipboard.png', { type: 'image/png' });
        const item = { kind: 'file', getAsFile: () => file } as unknown as DataTransferItem;
        expect(readDropPayload(transfer({
            'text/uri-list': 'https://cdn.test/fallback.mp4',
        }, [], [item]))).toEqual({ kind: 'files', files: [file] });
    });

    it('ignores unavailable or throwing file items and continues with URL formats', () => {
        const unavailable = { kind: 'file', getAsFile: () => null } as unknown as DataTransferItem;
        const throwing = { kind: 'file', getAsFile: () => { throw new Error('item expired'); } } as unknown as DataTransferItem;
        expect(readDropPayload(transfer({
            'text/uri-list': 'https://cdn.test/available.mp4',
        }, [], [unavailable, throwing]))).toEqual({
            kind: 'urls',
            urls: ['https://cdn.test/available.mp4'],
            source: 'text/uri-list',
        });
    });

    it('reads multiple HTTP(S) entries from URI lists and ignores comments', () => {
        expect(readDropPayload(transfer({
            'text/uri-list': '# browser drag\r\nhttps://cdn.test/a.mp4\r\n\r\nhttps://cdn.test/b.jpg',
        }))).toEqual({
            kind: 'urls',
            urls: ['https://cdn.test/a.mp4', 'https://cdn.test/b.jpg'],
            source: 'text/uri-list',
        });
    });

    it('retains only one overflow sentinel when a URI list contains too many unique URLs', () => {
        const urls = Array.from({ length: MAX_URL_IMPORT_ITEMS + 5 }, (_, index) =>
            `https://cdn.test/${index}.mp4`,
        );
        expect(readDropPayload(transfer({
            'text/uri-list': urls.join('\r\n'),
        }))).toEqual({
            kind: 'urls',
            urls: urls.slice(0, MAX_URL_IMPORT_ITEMS + 1),
            source: 'text/uri-list',
        });
    });

    it('rejects an oversized URI list before splitting or retaining its entries', () => {
        const oversized = '\n'.repeat(MAX_URL_IMPORT_TEXT_BYTES + 1);
        expect(readDropPayload(transfer({
            'text/uri-list': oversized,
        }))).toEqual({ kind: 'unsupported', reason: 'too-large' });
    });

    it('normalizes URL fragments before applying the 21-item overflow sentinel', () => {
        const fragmentVariants = Array.from({ length: MAX_URL_IMPORT_ITEMS + 5 }, (_, index) =>
            `https://cdn.test/shared.mp4#variant-${index}`,
        );
        const unique = Array.from({ length: MAX_URL_IMPORT_ITEMS + 5 }, (_, index) =>
            `https://cdn.test/unique-${index}.mp4`,
        );
        expect(readDropPayload(transfer({
            'text/uri-list': [...fragmentVariants, ...unique].join('\r\n'),
        }))).toEqual({
            kind: 'urls',
            urls: [fragmentVariants[0], ...unique.slice(0, MAX_URL_IMPORT_ITEMS)],
            source: 'text/uri-list',
        });
    });

    it('rejects an overlong plain-text URL before constructing URL candidates', () => {
        const oversized = `https://cdn.test/${'a'.repeat(MAX_URL_IMPORT_URL_BYTES)}`;
        expect(readDropPayload(transfer({
            'text/plain': oversized,
        }))).toEqual({ kind: 'unsupported', reason: 'url-too-large' });
    });

    it('skips an overlong URI-list line while retaining later valid links', () => {
        const oversized = `https://cdn.test/${'a'.repeat(MAX_URL_IMPORT_URL_BYTES)}`;
        expect(readDropPayload(transfer({
            'text/uri-list': [oversized, 'https://cdn.test/kept.mp4'].join('\r\n'),
        }))).toEqual({
            kind: 'urls',
            urls: ['https://cdn.test/kept.mp4'],
            source: 'text/uri-list',
            oversizedURLs: 1,
        });
    });

    it('extracts a large image data URI from HTML without parsing a second DOM', () => {
        const dataURI = `data:image/png;base64,${'A'.repeat(70 * 1024)}`;
        expect(readDropPayload(transfer({
            'text/html': `<div><img src="${dataURI}"></div>`,
        }))).toEqual({
            kind: 'data-uri',
            uri: dataURI,
            source: 'text/html',
        });
    });

    it('retains one HTML media-source overflow sentinel', () => {
        const sources = Array.from({ length: MAX_URL_IMPORT_ITEMS + 5 }, (_, index) =>
            `<img src="https://cdn.test/media-${index}.png">`,
        ).join('');
        expect(readDropPayload(transfer({ 'text/html': sources }))).toEqual({
            kind: 'urls',
            urls: Array.from({ length: MAX_URL_IMPORT_ITEMS + 1 }, (_, index) =>
                `https://cdn.test/media-${index}.png`,
            ),
            source: 'text/html',
        });
    });

    it('accepts a plain-text HTTP(S) URL when richer URL formats are absent', () => {
        expect(readDropPayload(transfer({
            'text/plain': '  https://cdn.test/plain-video.mp4  ',
        }))).toEqual({
            kind: 'urls',
            urls: ['https://cdn.test/plain-video.mp4'],
            source: 'text/plain',
        });
    });

    it('bounds both FileList and DataTransfer.items to 21 entries', () => {
        const files = Array.from({ length: 25 }, (_, index) =>
            new File([String(index)], `file-${index}.png`, { type: 'image/png' }),
        );
        const fromFiles = readDropPayload(transfer({}, files));
        expect(fromFiles.kind).toBe('files');
        if (fromFiles.kind === 'files') expect(fromFiles.files).toHaveLength(21);

        const items = files.map((file) =>
            ({ kind: 'file', getAsFile: () => file }) as unknown as DataTransferItem,
        );
        const fromItems = readDropPayload(transfer({}, [], items));
        expect(fromItems.kind).toBe('files');
        if (fromItems.kind === 'files') expect(fromItems.files).toHaveLength(21);
    });

    it('does not scan beyond the bounded prefix of string-only DataTransfer items', () => {
        const items = Array.from({ length: 21 }, () =>
            ({ kind: 'string', getAsFile: () => null }) as unknown as DataTransferItem,
        );
        items.push({
            kind: 'file',
            getAsFile: () => new File(['late'], 'late.png', { type: 'image/png' }),
        } as unknown as DataTransferItem);

        expect(readDropPayload(transfer({
            'text/uri-list': 'https://cdn.test/first.mp4',
        }, [], items))).toEqual({
            kind: 'urls',
            urls: ['https://cdn.test/first.mp4'],
            source: 'text/uri-list',
        });
    });

    it('reads Firefox URL drags from the first text/x-moz-url line', () => {
        expect(readDropPayload(transfer({
            'text/x-moz-url': 'https://cdn.test/lecture.mp4\r\nLecture recording',
        }))).toEqual({
            kind: 'urls',
            urls: ['https://cdn.test/lecture.mp4'],
            source: 'text/x-moz-url',
        });
    });

    it('extracts image and video src values from HTML drags', () => {
        expect(readDropPayload(transfer({
            'text/html': '<div><img src="https://cdn.test/photo.webp"><video><source src="https://cdn.test/movie.mp4"></video></div>',
        }))).toEqual({
            kind: 'urls',
            urls: ['https://cdn.test/photo.webp', 'https://cdn.test/movie.mp4'],
            source: 'text/html',
        });
    });

    it('extracts bounded quoted and unquoted media src attributes without DOMParser', () => {
        expect(readDropPayload(transfer({
            'text/html': "<img src='https://cdn.test/quoted.png'><video src=https://cdn.test/direct.mp4></video><source src='https://cdn.test/audio.mp3'>",
        }))).toEqual({
            kind: 'urls',
            urls: ['https://cdn.test/quoted.png', 'https://cdn.test/direct.mp4'],
            source: 'text/html',
        });
    });

    it('extracts media sources from HTML above the DOM parser size threshold', () => {
        expect(readDropPayload(transfer({
            'text/html': '<img src="https://cdn.test/photo.png">' + ' '.repeat(64 * 1024),
        }))).toEqual({
            kind: 'urls',
            urls: ['https://cdn.test/photo.png'],
            source: 'text/html',
        });
    });

    it('accepts image and video data URLs but rejects other data media types', () => {
        expect(readDropPayload(transfer({
            'text/plain': 'data:image/png;base64,AAAA',
        })).kind).toBe('data-uri');
        expect(readDropPayload(transfer({
            'text/plain': 'data:video/mp4;base64,AAAA',
        })).kind).toBe('data-uri');
        expect(readDropPayload(transfer({
            'text/plain': 'data:text/html;base64,AAAA',
        })).kind).toBe('unsupported');
    });

    it('rejects credentials, non-HTTP schemes and relative HTML sources', () => {
        expect(readDropPayload(transfer({
            'text/uri-list': 'ftp://cdn.test/file.mp4\nhttps://user:pass@cdn.test/file.mp4',
            'text/html': '<img src="/relative/photo.png">',
        })).kind).toBe('unsupported');
    });

    it('reports blob-only drops explicitly', () => {
        expect(readDropPayload(transfer({
            'text/uri-list': 'blob:https://example.test/123',
        }))).toEqual({ kind: 'unsupported', reason: 'blob' });
    });

    it('reports empty or unusable payloads explicitly', () => {
        expect(readDropPayload(transfer({
            'text/plain': 'hello from the browser',
        }))).toEqual({ kind: 'unsupported', reason: 'empty' });
    });
});

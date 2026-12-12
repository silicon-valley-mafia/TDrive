import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { importFileKind, matchesImportFilter, NO_IMPORT_FILTER } from './import-filters';
import { clearImportLinkHistory, forgetImportLink, hasSecretQuery, importLinkHistory, MAX_IMPORT_LINK_HISTORY, recordImportLinks } from './import-link-history';
import { clearFormatPresets, formatPreset, rememberFormatPreset } from './import-format-presets';
import { defaultMediaChoice, expandPlatformItem, type URLImportMedia, type URLImportVariant } from './url-import-model';
import { keysIncludeDerivative, oneCopyPerFileKeys, entryKey, type ArchiveSource } from './archive-import-model';
import { handleImportShortcut } from './import-shortcut';
import { normalizeURLImportPlaylist } from '../api/files';
import { importSpeedLabel } from './import-download-preferences';

vi.mock('../ui/modals/modal-a11y', () => ({ hasActiveModal: vi.fn(() => false) }));

function variant(id: string, label: string, available = true): URLImportVariant {
    return { id, label, container: 'mp4', width: 0, height: 0, size: 10, bitrate: 0, audioOnly: false, requiresProcessing: false, available, owner: 'yt-dlp' };
}

const media: URLImportMedia = {
    id: 'm1', kind: 'video', title: 'Clip', name: 'clip.mp4', durationSeconds: 0, width: 0, height: 0,
    variants: [variant('best', 'Best'), variant('720', '720p MP4'), variant('1080', '1080p MP4', false)],
    defaultVariant: 'best',
};

beforeEach(() => {
    localStorage.clear();
});

afterEach(() => {
    localStorage.clear();
});

describe('import filters', () => {
    it('classifies by MIME type, extension and media kind', () => {
        expect(importFileKind('a.bin', 'video/mp4')).toBe('video');
        expect(importFileKind('scan.PDF')).toBe('document');
        expect(importFileKind('song.flac')).toBe('audio');
        expect(importFileKind('pack.7z')).toBe('archive');
        expect(importFileKind('mystery')).toBe('other');
        expect(importFileKind('x.mp4', '', 'audio')).toBe('audio');
    });

    it('filters by kind and size, keeping unknown sizes', () => {
        const filter = { kinds: ['video' as const], maxBytes: 100 };
        expect(matchesImportFilter({ name: 'a.mp4', size: 50 }, filter)).toBe(true);
        expect(matchesImportFilter({ name: 'a.mp4', size: 500 }, filter)).toBe(false);
        expect(matchesImportFilter({ name: 'a.mp4', size: -1 }, filter)).toBe(true);
        expect(matchesImportFilter({ name: 'a.jpg', size: 5 }, filter)).toBe(false);
        expect(matchesImportFilter({ name: 'a.jpg', size: 5 }, NO_IMPORT_FILTER)).toBe(true);
    });
});

describe('import link history', () => {
    it('keeps the newest links first without repeats', () => {
        recordImportLinks([{ url: 'https://a.test/1', name: 'one' }], 1);
        recordImportLinks([{ url: 'https://a.test/2', name: 'two' }, { url: 'https://a.test/1', name: 'again' }], 2);
        expect(importLinkHistory().map((entry) => entry.url)).toEqual(['https://a.test/2', 'https://a.test/1']);
        forgetImportLink('https://a.test/2');
        expect(importLinkHistory().map((entry) => entry.url)).toEqual(['https://a.test/1']);
        clearImportLinkHistory();
        expect(importLinkHistory()).toEqual([]);
    });

    it('never records signed links or data URIs and stays bounded', () => {
        expect(hasSecretQuery('https://cdn.test/f?X-Amz-Signature=abc')).toBe(true);
        expect(hasSecretQuery('https://cdn.test/f?page=2')).toBe(false);
        recordImportLinks([{ url: 'https://cdn.test/f?token=abc', name: 'f' }, { url: 'data:text/plain,hi', name: 'd' }]);
        expect(importLinkHistory()).toEqual([]);
        const many = Array.from({ length: MAX_IMPORT_LINK_HISTORY + 10 }, (_, index) => ({ url: `https://a.test/${index}`, name: String(index) }));
        recordImportLinks(many);
        expect(importLinkHistory()).toHaveLength(MAX_IMPORT_LINK_HISTORY);
    });

    it('ignores corrupt storage', () => {
        localStorage.setItem('tdrive.import-link-history.v1', '{not json');
        expect(importLinkHistory()).toEqual([]);
    });
});

describe('format presets', () => {
    it('starts media on the remembered format when it is offered', () => {
        expect(defaultMediaChoice(media).variantID).toBe('best');
        rememberFormatPreset('youtube', media, '720p MP4');
        expect(formatPreset('youtube', media)).toBe('720p MP4');
        expect(formatPreset('x', media)).toBe('');
        expect(defaultMediaChoice(media, formatPreset('youtube', media)).variantID).toBe('720');
        // An unavailable preset falls back to the default.
        expect(defaultMediaChoice(media, '1080p MP4').variantID).toBe('best');
        const expanded = expandPlatformItem({ id: 'row', url: 'https://youtu.be/x', displayName: 'x' }, [media], undefined, () => '720p MP4');
        expect(expanded[0].variantID).toBe('720');
        clearFormatPresets();
        expect(formatPreset('youtube', media)).toBe('');
    });
});

describe('one copy per file', () => {
    const entry = (path: string, group: 'original' | 'derivative' | 'metadata' | 'unclassified', size: number) => ({
        path, displayPath: path, size, format: '', md5: '', group, warnings: [],
    });
    const source: ArchiveSource = {
        identifier: 'item', title: 'Item', manifestVersion: '', warnings: [],
        entries: [
            entry('film.mkv', 'original', 100),
            entry('film.mp4', 'derivative', 40),
            entry('film_512kb.mp4', 'derivative', 20),
            entry('talk.ogv', 'derivative', 10),
            entry('talk_512kb.mp4', 'derivative', 30),
            entry('item_meta.xml', 'metadata', 1),
            entry('notes.txt', 'unclassified', 5),
        ],
    };

    it('keeps originals and the largest derivative where no original exists', () => {
        const keys = oneCopyPerFileKeys([source]);
        expect(keys.sort()).toEqual([
            entryKey('item', 'film.mkv'),
            entryKey('item', 'notes.txt'),
            entryKey('item', 'talk_512kb.mp4'),
        ].sort());
        expect(keysIncludeDerivative([source], keys)).toBe(true);
        expect(keysIncludeDerivative([source], [entryKey('item', 'film.mkv')])).toBe(false);
    });
});

describe('import shortcut', () => {
    function press(init: KeyboardEventInit, target: EventTarget = document.body): KeyboardEvent {
        const event = new KeyboardEvent('keydown', { key: 'V', ctrlKey: true, shiftKey: true, cancelable: true, ...init });
        Object.defineProperty(event, 'target', { value: target });
        return event;
    }

    it('opens the import on Ctrl+Shift+V outside text fields', () => {
        const open = vi.fn();
        const event = press({});
        expect(handleImportShortcut(event, open)).toBe(true);
        expect(event.defaultPrevented).toBe(true);
        expect(open).toHaveBeenCalledTimes(1);
    });

    it('leaves text fields and other keys alone', () => {
        const open = vi.fn();
        const input = document.createElement('textarea');
        expect(handleImportShortcut(press({}, input), open)).toBe(false);
        expect(handleImportShortcut(press({ shiftKey: false }), open)).toBe(false);
        expect(handleImportShortcut(press({ key: 'c' }), open)).toBe(false);
        expect(open).not.toHaveBeenCalled();
    });
});

describe('playlist normalization', () => {
    it('keeps valid watch links once and drops the rest', () => {
        const playlist = normalizeURLImportPlaylist({
            title: 'List',
            total: 3,
            truncated: false,
            entries: [
                { url: 'https://www.youtube.com/watch?v=aaaaaaaaaaa', title: 'A', duration_seconds: 5 },
                { url: 'https://www.youtube.com/watch?v=aaaaaaaaaaa', title: 'dup' },
                { url: 'https://evil.test/watch?v=aaaaaaaaaaa', title: 'bad' },
            ],
        });
        expect(playlist?.entries).toEqual([{ url: 'https://www.youtube.com/watch?v=aaaaaaaaaaa', title: 'A', durationSeconds: 5 }]);
        expect(playlist?.total).toBe(3);
        expect(normalizeURLImportPlaylist({ entries: [] })).toBeNull();
    });
});

describe('speed labels', () => {
    it('formats limits', () => {
        expect(importSpeedLabel(0)).toBe('No limit');
        expect(importSpeedLabel(512 << 10)).toBe('512 KB/s');
        expect(importSpeedLabel(5 << 20)).toBe('5 MB/s');
    });
});

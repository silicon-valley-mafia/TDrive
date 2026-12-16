import { describe, expect, it } from 'vitest';
import { extractURLsFromText } from './url-import-model';
import { archiveFilterMatcher, buildArchiveTree, filterArchiveTree } from './archive-import-model';

describe('extractURLsFromText', () => {
    it('reads links from CSV, notes and lists, dropping separators and sentence punctuation', () => {
        const text = [
            'title,url',
            '"Talk","https://example.com/talk.mp4"',
            'See https://example.com/notes.pdf. Also <https://example.com/a?b=1&c=2>;',
            'https://en.wikipedia.org/wiki/Foo_(bar) and (https://example.com/paren)',
            'ftp://example.com/skip mailto:someone@example.com HTTPS://EXAMPLE.COM/UPPER',
            'https://example.com/talk.mp4',
        ].join('\n');
        expect(extractURLsFromText(text)).toEqual([
            'https://example.com/talk.mp4',
            'https://example.com/notes.pdf',
            'https://example.com/a?b=1&c=2',
            'https://en.wikipedia.org/wiki/Foo_(bar)',
            'https://example.com/paren',
            'HTTPS://EXAMPLE.COM/UPPER',
        ]);
    });

    it('stops at the requested number of links and ignores bare schemes', () => {
        const text = Array.from({ length: 30 }, (_, index) => `https://example.com/${index}`).join(' ');
        expect(extractURLsFromText(text, 3)).toEqual(['https://example.com/0', 'https://example.com/1', 'https://example.com/2']);
        expect(extractURLsFromText('https:// http://')).toEqual([]);
    });
});

describe('Internet Archive picker filter', () => {
    function entry(path: string) {
        return { path, displayPath: path, size: 1, format: '', md5: '', group: 'original' as const, warnings: [] as string[] };
    }
    const selection = {
        kind: 'item' as const,
        showAuxiliary: false,
        sources: [{
            identifier: 'x', title: 'X', manifestVersion: 'v', warnings: [],
            entries: [entry('Disc 1/01 Intro.mp3'), entry('Disc 1/cover.jpg'), entry('Disc 2/02 Song.MP3'), entry('notes.txt')],
        }],
    };

    it('matches globs on the file name and words anywhere in the path, ignoring case', () => {
        const match = archiveFilterMatcher('*.mp3, notes');
        if (!match) throw new Error('filter should compile');
        expect(match('02 song.mp3', 'disc 2/02 song.mp3')).toBe(true);
        expect(match('cover.jpg', 'disc 1/cover.jpg')).toBe(false);
        expect(match('notes.txt', 'notes.txt')).toBe(true);
        expect(archiveFilterMatcher('   ')).toBeNull();
        // Regex characters in a term are literal.
        const literal = archiveFilterMatcher('a+b(1)?.txt');
        expect(literal?.('a+b(1)x.txt', 'a+b(1)x.txt')).toBe(true);
        expect(literal?.('aab(1)x.txt', 'aab(1)x.txt')).toBe(false);
    });

    it('keeps only matching files and the folders leading to them, with their keys', () => {
        const tree = buildArchiveTree(selection);
        const filtered = filterArchiveTree(tree, '*.mp3');
        expect(filtered.map((node) => node.name)).toEqual(['Disc 1', 'Disc 2']);
        expect(filtered[0].children.map((node) => node.name)).toEqual(['01 Intro.mp3']);
        expect(filtered.flatMap((node) => node.fileKeys)).toHaveLength(2);
        expect(filterArchiveTree(tree, 'disc 1')).toHaveLength(1);
        expect(filterArchiveTree(tree, 'nothing-here')).toEqual([]);
        expect(filterArchiveTree(tree, '')).toEqual(tree);
    });
});

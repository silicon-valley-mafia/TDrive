import { describe, expect, it } from 'vitest';
import {
    MAX_ARCHIVE_IMPORT_FILES,
    addArchiveSource,
    archiveCheckState,
    archiveFolderPlan,
    archiveSelectionStats,
    buildArchiveTree,
    entryKey,
    expandArchiveSelection,
    initialArchiveSelection,
    removeArchiveSource,
    safeArchiveFolderName,
    selectFolderFilesOnly,
    setArchiveKeys,
    visibleArchiveKeys,
    type ArchiveTreeNode,
} from './archive-import-model';
import type { URLImportArchive, URLImportArchiveEntry, URLImportItem } from './url-import-model';

function entry(path: string, size: number, group: URLImportArchiveEntry['group'] = 'original', displayPath = path): URLImportArchiveEntry {
    return { path, displayPath, size, format: '', md5: '', group, warnings: [] };
}

function item(entries: URLImportArchiveEntry[], preselect = ''): URLImportArchive {
    return {
        identifier: 'lectures', kind: 'item', title: 'Lectures: 2024', manifestVersion: 'v1', entries,
        members: [], totalMembers: 0, truncated: false, preselect, rejected: 0, warnings: [],
    };
}

const reviewItem: URLImportItem = { id: 'url-1', url: 'https://archive.org/details/lectures', displayName: 'lectures' };

const sample = item([
    entry('Documents/book.pdf', 100),
    entry('Documents/notes/chapter-01.pdf', 10),
    entry('Documents/notes/chapter-02.pdf', -1),
    entry('Media/lecture.mp4', 1000),
    entry('Media/lecture.ogv', 900, 'derivative'),
    entry('lectures_meta.xml', 1, 'metadata'),
    entry('empty.txt', 0),
    entry('odd.bin', 5, 'unclassified'),
]);

function find(nodes: ArchiveTreeNode[], name: string): ArchiveTreeNode | undefined {
    for (const node of nodes) {
        if (node.name === name) return node;
        const nested = find(node.children, name);
        if (nested) return nested;
    }
    return undefined;
}

describe('Internet Archive selection model', () => {
    it('selects originals and unclassified files by default and hides auxiliary files', () => {
        const selection = initialArchiveSelection(sample);
        const keys = [...selection.selected].map((key) => key.split('\u0000')[1]).sort();
        expect(keys).toEqual([
            'Documents/book.pdf', 'Documents/notes/chapter-01.pdf', 'Documents/notes/chapter-02.pdf', 'Media/lecture.mp4', 'odd.bin',
        ]);
        const tree = buildArchiveTree(selection);
        expect(find(tree, 'lecture.ogv')).toBeUndefined();
        expect(find(tree, 'lectures_meta.xml')).toBeUndefined();
        const revealed = buildArchiveTree({ ...selection, showAuxiliary: true });
        expect(find(revealed, 'lecture.ogv')).toBeDefined();
    });

    it('reports unknown sizes instead of a false exact total', () => {
        const stats = archiveSelectionStats(initialArchiveSelection(sample));
        expect(stats).toEqual({ files: 5, knownBytes: 1115, unknownSizeFiles: 1, folders: 4 });
    });

    it('selects a nested folder recursively and deselects one file inside it', () => {
        let selection = initialArchiveSelection(sample);
        selection = { ...selection, selected: new Set() };
        const tree = buildArchiveTree(selection);
        const notes = find(tree, 'notes');
        expect(notes?.kind).toBe('folder');
        selection = { ...selection, selected: setArchiveKeys(selection.selected, notes!.fileKeys, true) };
        expect(selection.selected.size).toBe(2);
        const documents = find(buildArchiveTree(selection), 'Documents')!;
        expect(archiveCheckState(documents, selection.selected)).toBe('some');
        selection = { ...selection, selected: setArchiveKeys(selection.selected, [entryKey('lectures', 'Documents/notes/chapter-02.pdf')], false) };
        expect([...selection.selected]).toEqual([entryKey('lectures', 'Documents/notes/chapter-01.pdf')]);
        expect(archiveCheckState(find(buildArchiveTree(selection), 'notes')!, selection.selected)).toBe('some');
    });

    it('can select a folder\'s own files without its subfolders', () => {
        const selection = initialArchiveSelection(sample);
        const documents = find(buildArchiveTree(selection), 'Documents')!;
        const only = selectFolderFilesOnly(selection.selected, documents);
        expect(only.has(entryKey('lectures', 'Documents/book.pdf'))).toBe(true);
        expect(only.has(entryKey('lectures', 'Documents/notes/chapter-01.pdf'))).toBe(false);
        expect(only.has(entryKey('lectures', 'Media/lecture.mp4'))).toBe(true);
    });

    it('never selects empty files', () => {
        const selection = initialArchiveSelection(sample);
        expect(visibleArchiveKeys(selection)).not.toContain(entryKey('lectures', 'empty.txt'));
        const empty = find(buildArchiveTree(selection), 'empty.txt');
        expect(empty?.fileKeys).toEqual([]);
    });

    it('preselects the linked folder and reveals a linked auxiliary file', () => {
        const folder = initialArchiveSelection(item(sample.entries, 'Documents/notes'));
        expect(folder.selected.size).toBe(2);
        const derivative = initialArchiveSelection(item(sample.entries, 'Media/lecture.ogv'));
        expect(derivative.showAuxiliary).toBe(true);
        expect([...derivative.selected]).toEqual([entryKey('lectures', 'Media/lecture.ogv')]);
    });

    it('preserves the hierarchy under one import folder by default', () => {
        const queued = expandArchiveSelection(reviewItem, initialArchiveSelection(sample));
        const byPath = Object.fromEntries(queued.map((queuedItem) => [queuedItem.archive!.path, queuedItem.archive!]));
        expect(byPath['Documents/notes/chapter-01.pdf'].folder).toBe('Lectures_ 2024/Documents/notes');
        expect(byPath['odd.bin'].folder).toBe('Lectures_ 2024');
        expect(byPath['Media/lecture.mp4'].name).toBe('lecture.mp4');
        expect(archiveFolderPlan(queued.map((queuedItem) => queuedItem.archive!.folder))).toEqual([
            'Lectures_ 2024', 'Lectures_ 2024/Documents', 'Lectures_ 2024/Media', 'Lectures_ 2024/Documents/notes',
        ]);
    });

    it('flattens only when asked and renames collisions deterministically', () => {
        const colliding = item([entry('a/readme.txt', 1), entry('b/README.txt', 2), entry('c/readme.txt', 3)]);
        const selection = { ...initialArchiveSelection(colliding), keepStructure: false, createRootFolder: false };
        const names = expandArchiveSelection(reviewItem, selection).map((queuedItem) => [queuedItem.archive!.folder, queuedItem.displayName]);
        expect(names).toEqual([['', 'readme.txt'], ['', 'README (2).txt'], ['', 'readme (3).txt']]);
    });

    it('groups collection members under one folder per item', () => {
        const collection: URLImportArchive = {
            ...item([]), identifier: 'coll', kind: 'collection', title: 'Talks',
            members: [{ identifier: 'talk1', title: 'Talk one', size: 10, mediaType: 'movies' }], totalMembers: 1,
        };
        let selection = initialArchiveSelection(collection);
        expect(expandArchiveSelection(reviewItem, selection)).toEqual([]);
        selection = addArchiveSource(selection, { identifier: 'talk1', title: 'Talk one', manifestVersion: 'x', entries: [entry('talk.mp4', 10)], warnings: [] });
        const queued = expandArchiveSelection(reviewItem, selection);
        expect(queued.map((queuedItem) => queuedItem.archive!.folder)).toEqual(['Talks/Talk one (talk1)']);
        expect(buildArchiveTree(selection)[0].name).toBe('Talk one (talk1)');
        selection = removeArchiveSource(selection, 'talk1');
        expect(selection.selected.size).toBe(0);
    });

    it('sanitizes folder names for every platform', () => {
        expect(safeArchiveFolderName('a/b\\c:d*?"<>| end. ')).toBe('a_b_c_d______ end');
        expect(safeArchiveFolderName('\u0000')).toBe('Internet Archive import');
        expect(MAX_ARCHIVE_IMPORT_FILES).toBe(1000);
    });
});

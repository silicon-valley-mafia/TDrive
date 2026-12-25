import type {
    URLImportArchive,
    URLImportArchiveEntry,
    URLImportItem,
} from './url-import-model';

/** Files one review may queue from the Internet Archive (backend batch cap). */
export const MAX_ARCHIVE_IMPORT_FILES = 1000;
/** Collection members whose file lists can be loaded into one review. */
export const MAX_ARCHIVE_COLLECTION_ITEMS = 25;

/** One listed item: the item itself, or one member loaded from a collection. */
export interface ArchiveSource {
    identifier: string;
    title: string;
    manifestVersion: string;
    entries: URLImportArchiveEntry[];
    warnings: string[];
}

/** Everything the review dialog keeps for one Internet Archive URL. */
export interface ArchiveSelection {
    kind: 'item' | 'collection';
    sources: ArchiveSource[];
    /** Entry keys (see entryKey) the user selected. */
    selected: ReadonlySet<string>;
    showAuxiliary: boolean;
    /** Create one folder for the import under the destination. */
    createRootFolder: boolean;
    rootName: string;
    /** Keep the item's folder tree; false flattens files into one folder. */
    keepStructure: boolean;
    /** Collection members ticked for listing (identifiers). */
    chosenMembers: ReadonlySet<string>;
}

export interface ArchiveTreeNode {
    kind: 'folder' | 'file';
    /** Unique key: entryKey() for files, a folder path key for folders. */
    key: string;
    name: string;
    depth: number;
    children: ArchiveTreeNode[];
    /** Every visible file key below (or equal to) this node. */
    fileKeys: string[];
    identifier: string;
    entry?: URLImportArchiveEntry;
}

export interface ArchiveSelectionStats {
    files: number;
    knownBytes: number;
    unknownSizeFiles: number;
    folders: number;
}

export function entryKey(identifier: string, path: string): string {
    return `${identifier}\u0000${path}`;
}

/** Derivatives and Archive-generated metadata start hidden and unselected. */
export function isAuxiliaryEntry(entry: URLImportArchiveEntry): boolean {
    return entry.group === 'derivative' || entry.group === 'metadata';
}

/** TDrive cannot upload empty files, so they are listed but not selectable. */
export function isImportableEntry(entry: URLImportArchiveEntry): boolean {
    return entry.size !== 0;
}

function visible(entry: URLImportArchiveEntry, showAuxiliary: boolean): boolean {
    return showAuxiliary || !isAuxiliaryEntry(entry);
}

/** A folder or file name safe on every platform TDrive mounts on. */
export function safeArchiveFolderName(raw: string): string {
    const cleaned = Array.from(raw)
        .map((character) => {
            const code = character.codePointAt(0) ?? 0;
            if (code < 0x20 || code === 0x7f) return '';
            return '<>:"/\\|?*'.includes(character) ? '_' : character;
        })
        .join('')
        .replace(/\s+/g, ' ')
        .trim()
        .replace(/[. ]+$/, '');
    return Array.from(cleaned).slice(0, 120).join('') || 'Internet Archive import';
}

/** The per-item folder a collection import groups each item under. */
export function archiveGroupFolderName(source: Pick<ArchiveSource, 'identifier' | 'title'>): string {
    const title = source.title && source.title !== source.identifier ? `${source.title} (${source.identifier})` : source.identifier;
    return safeArchiveFolderName(title);
}

export function archiveSourceFromListing(archive: URLImportArchive): ArchiveSource {
    return {
        identifier: archive.identifier,
        title: archive.title || archive.identifier,
        manifestVersion: archive.manifestVersion,
        entries: archive.entries,
        warnings: archive.warnings,
    };
}

function inPreselection(entry: URLImportArchiveEntry, preselect: string): boolean {
    return entry.path === preselect || entry.path.startsWith(`${preselect}/`);
}

/** Default selection: every importable original or unclassified file, or the linked file/folder only. */
export function defaultArchiveKeys(source: ArchiveSource, preselect = ''): Set<string> {
    const keys = new Set<string>();
    for (const entry of source.entries) {
        if (!isImportableEntry(entry)) continue;
        if (preselect ? inPreselection(entry, preselect) : !isAuxiliaryEntry(entry)) {
            keys.add(entryKey(source.identifier, entry.path));
        }
    }
    return keys;
}

export function initialArchiveSelection(archive: URLImportArchive): ArchiveSelection {
    if (archive.kind === 'collection') {
        return {
            kind: 'collection',
            sources: [],
            selected: new Set(),
            showAuxiliary: false,
            createRootFolder: true,
            rootName: safeArchiveFolderName(archive.title || archive.identifier),
            keepStructure: true,
            chosenMembers: new Set(),
        };
    }
    const source = archiveSourceFromListing(archive);
    const preselect = archive.preselect;
    // A linked auxiliary file (for example a derivative) must be visible.
    const showAuxiliary = Boolean(preselect) && source.entries.some((entry) => inPreselection(entry, preselect) && isAuxiliaryEntry(entry));
    return {
        kind: 'item',
        sources: [source],
        selected: defaultArchiveKeys(source, preselect),
        showAuxiliary,
        createRootFolder: true,
        rootName: safeArchiveFolderName(archive.title || archive.identifier),
        keepStructure: true,
        chosenMembers: new Set(),
    };
}

/** Adds a loaded collection member; its default files start selected. */
export function addArchiveSource(selection: ArchiveSelection, source: ArchiveSource): ArchiveSelection {
    if (selection.sources.some((existing) => existing.identifier === source.identifier)) return selection;
    const selected = new Set(selection.selected);
    for (const key of defaultArchiveKeys(source)) selected.add(key);
    return { ...selection, sources: [...selection.sources, source], selected };
}

/** Ticks or unticks a collection member; unticking drops its listed files. */
export function toggleArchiveMember(selection: ArchiveSelection, identifier: string, on: boolean): ArchiveSelection {
    const chosen = new Set(selection.chosenMembers);
    if (on) chosen.add(identifier);
    else chosen.delete(identifier);
    const next = { ...selection, chosenMembers: chosen };
    return on ? next : removeArchiveSource(next, identifier);
}

export function removeArchiveSource(selection: ArchiveSelection, identifier: string): ArchiveSelection {
    const prefix = `${identifier}\u0000`;
    return {
        ...selection,
        sources: selection.sources.filter((source) => source.identifier !== identifier),
        selected: new Set([...selection.selected].filter((key) => !key.startsWith(prefix))),
    };
}

interface MutableFolder {
    node: ArchiveTreeNode;
    folders: Map<string, MutableFolder>;
}

function folderNode(key: string, name: string, depth: number, identifier: string): MutableFolder {
    return { node: { kind: 'folder', key, name, depth, children: [], fileKeys: [], identifier }, folders: new Map() };
}

function finish(folder: MutableFolder): ArchiveTreeNode {
    const folders = [...folder.folders.values()].map(finish)
        .sort((a, b) => a.name.localeCompare(b.name));
    const files = folder.node.children.filter((child) => child.kind === 'file')
        .sort((a, b) => a.name.localeCompare(b.name));
    folder.node.children = [...folders, ...files];
    folder.node.fileKeys = folder.node.children.flatMap((child) => child.fileKeys);
    return folder.node;
}

/**
 * Builds the virtual folder tree from the entries' sanitized display paths.
 * Collections get one top-level folder per item. Hidden auxiliary files are
 * left out of the tree entirely.
 */
export function buildArchiveTree(selection: Pick<ArchiveSelection, 'sources' | 'showAuxiliary' | 'kind'>): ArchiveTreeNode[] {
    const roots: ArchiveTreeNode[] = [];
    for (const source of selection.sources) {
        const grouped = selection.kind === 'collection';
        const top = folderNode(`${source.identifier}\u0000/`, archiveGroupFolderName(source), 0, source.identifier);
        for (const entry of source.entries) {
            if (!visible(entry, selection.showAuxiliary)) continue;
            const segments = entry.displayPath.split('/');
            const fileName = segments.pop() ?? entry.displayPath;
            let current = top;
            let folderPath = '';
            for (const segment of segments) {
                folderPath += `${segment}/`;
                let next = current.folders.get(segment);
                if (!next) {
                    next = folderNode(`${source.identifier}\u0000/${folderPath}`, segment, current.node.depth + 1, source.identifier);
                    current.folders.set(segment, next);
                }
                current = next;
            }
            const key = entryKey(source.identifier, entry.path);
            current.node.children.push({
                kind: 'file', key, name: fileName, depth: current.node.depth + 1, children: [],
                fileKeys: isImportableEntry(entry) ? [key] : [], identifier: source.identifier, entry,
            });
        }
        const finished = finish(top);
        if (grouped) {
            roots.push(finished);
        } else {
            // A single item shows its own top level directly.
            const lift = (node: ArchiveTreeNode): ArchiveTreeNode => ({
                ...node, depth: node.depth - 1, children: node.children.map(lift),
            });
            roots.push(...finished.children.map(lift));
        }
    }
    return roots;
}

export type ArchiveCheckState = 'all' | 'some' | 'none';

export function archiveCheckState(node: ArchiveTreeNode, selected: ReadonlySet<string>): ArchiveCheckState {
    if (!node.fileKeys.length) return 'none';
    let chosen = 0;
    for (const key of node.fileKeys) if (selected.has(key)) chosen += 1;
    return chosen === 0 ? 'none' : chosen === node.fileKeys.length ? 'all' : 'some';
}

/** Selects or clears every key (a file, or a folder recursively). */
export function setArchiveKeys(selected: ReadonlySet<string>, keys: readonly string[], on: boolean): Set<string> {
    const next = new Set(selected);
    for (const key of keys) {
        if (on) next.add(key);
        else next.delete(key);
    }
    return next;
}

/**
 * Selects only the files directly inside a folder: its own files are
 * selected and everything in its subfolders is cleared. Recursive selection
 * is the folder checkbox; this is the explicit "contents only" choice.
 */
export function selectFolderFilesOnly(selected: ReadonlySet<string>, node: ArchiveTreeNode): Set<string> {
    const direct = node.children.filter((child) => child.kind === 'file').flatMap((child) => child.fileKeys);
    const nested = node.children.filter((child) => child.kind === 'folder').flatMap((child) => child.fileKeys);
    return setArchiveKeys(setArchiveKeys(selected, nested, false), direct, true);
}

/** Every importable, currently visible file key. */
export function visibleArchiveKeys(selection: Pick<ArchiveSelection, 'sources' | 'showAuxiliary'>): string[] {
    const keys: string[] = [];
    for (const source of selection.sources) {
        for (const entry of source.entries) {
            if (visible(entry, selection.showAuxiliary) && isImportableEntry(entry)) keys.push(entryKey(source.identifier, entry.path));
        }
    }
    return keys;
}

function selectedEntries(selection: ArchiveSelection): Array<{ source: ArchiveSource; entry: URLImportArchiveEntry }> {
    const chosen: Array<{ source: ArchiveSource; entry: URLImportArchiveEntry }> = [];
    for (const source of selection.sources) {
        for (const entry of source.entries) {
            if (!visible(entry, selection.showAuxiliary) || !isImportableEntry(entry)) continue;
            if (selection.selected.has(entryKey(source.identifier, entry.path))) chosen.push({ source, entry });
        }
    }
    return chosen;
}

function parentPath(path: string): string {
    const cut = path.lastIndexOf('/');
    return cut < 0 ? '' : path.slice(0, cut);
}

function baseName(path: string): string {
    return path.slice(path.lastIndexOf('/') + 1);
}

/** Selected files, known total, files without a listed size, and folders created. */
export function archiveSelectionStats(selection: ArchiveSelection): ArchiveSelectionStats {
    const chosen = selectedEntries(selection);
    const folders = new Set<string>();
    let knownBytes = 0;
    let unknownSizeFiles = 0;
    for (const { entry, source } of chosen) {
        if (entry.size >= 0) knownBytes += entry.size;
        else unknownSizeFiles += 1;
        const folder = destinationFolder(selection, source, entry);
        let cursor = folder;
        while (cursor) {
            folders.add(cursor);
            cursor = parentPath(cursor);
        }
    }
    return { files: chosen.length, knownBytes, unknownSizeFiles, folders: folders.size };
}

function destinationFolder(selection: ArchiveSelection, source: ArchiveSource, entry: URLImportArchiveEntry): string {
    const parts: string[] = [];
    if (selection.createRootFolder) parts.push(safeArchiveFolderName(selection.rootName));
    if (selection.kind === 'collection') parts.push(archiveGroupFolderName(source));
    if (selection.keepStructure) {
        const dir = parentPath(entry.displayPath);
        if (dir) parts.push(dir);
    }
    return parts.join('/');
}

function uniqueName(name: string, taken: Set<string>): string {
    const fold = (value: string) => value.normalize('NFC').toLowerCase();
    if (!taken.has(fold(name))) {
        taken.add(fold(name));
        return name;
    }
    const dot = name.lastIndexOf('.');
    const stem = dot > 0 ? name.slice(0, dot) : name;
    const ext = dot > 0 ? name.slice(dot) : '';
    for (let attempt = 2; ; attempt += 1) {
        const candidate = `${stem} (${attempt})${ext}`;
        if (!taken.has(fold(candidate))) {
            taken.add(fold(candidate));
            return candidate;
        }
    }
}

/**
 * Expands one reviewed Internet Archive URL into one queued item per selected
 * file, each with its destination folder relative to the chosen destination.
 * Flattening resolves the resulting name collisions deterministically.
 */
export function expandArchiveSelection(item: URLImportItem, selection: ArchiveSelection): URLImportItem[] {
    const takenByFolder = new Map<string, Set<string>>();
    return selectedEntries(selection).map(({ source, entry }) => {
        const folder = destinationFolder(selection, source, entry);
        let taken = takenByFolder.get(folder);
        if (!taken) {
            taken = new Set();
            takenByFolder.set(folder, taken);
        }
        const name = uniqueName(baseName(entry.displayPath), taken);
        return {
            id: `${item.id}:${source.identifier}:${entry.path}`,
            url: item.url,
            displayName: name,
            archive: {
                identifier: source.identifier,
                path: entry.path,
                size: entry.size,
                md5: entry.md5,
                folder,
                name,
            },
        };
    });
}

const MAX_FILTER_TERMS = 20;

/**
 * Compiles the picker's filter. Terms are separated by commas (or by spaces
 * when every word is a glob, as in `*.mp4 *.mkv`) and any one may match. A
 * term with `*` or `?` is a glob against the file name or the whole path
 * (`*.mp4`, `disc?/*`); any other term, spaces included, is a substring of
 * the path. Matching ignores case. An empty filter returns null.
 */
export function archiveFilterMatcher(query: string): ((name: string, path: string) => boolean) | null {
    const terms = query.split(',').flatMap((part) => {
        const words = part.trim().split(/\s+/).filter(Boolean);
        return words.length > 1 && words.every((word) => /[*?]/.test(word)) ? words : [part.trim()];
    }).map((term) => term.toLowerCase()).filter(Boolean).slice(0, MAX_FILTER_TERMS);
    if (!terms.length) return null;
    const tests = terms.map((term) => {
        if (!/[*?]/.test(term)) return (name: string, path: string) => path.includes(term) || name.includes(term);
        const source = term.replace(/[.+^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '.*').replace(/\?/g, '.');
        const pattern = new RegExp(`^${source}$`);
        return (name: string, path: string) => pattern.test(name) || pattern.test(path);
    });
    return (name, path) => {
        const lowerName = name.toLowerCase();
        const lowerPath = path.toLowerCase();
        return tests.some((test) => test(lowerName, lowerPath));
    };
}

/**
 * The tree limited to files the filter matches, keeping the folders that lead
 * to them. Folder file counts and keys cover only the matching files, so a
 * folder checkbox then selects just those.
 */
export function filterArchiveTree(nodes: readonly ArchiveTreeNode[], query: string): ArchiveTreeNode[] {
    const match = archiveFilterMatcher(query);
    if (!match) return [...nodes];
    const walk = (node: ArchiveTreeNode): ArchiveTreeNode | null => {
        if (node.kind === 'file') return node.entry && match(node.name, node.entry.displayPath) ? node : null;
        const children = node.children.map(walk).filter((child): child is ArchiveTreeNode => child !== null);
        if (!children.length) return null;
        return { ...node, children, fileKeys: children.flatMap((child) => child.fileKeys) };
    };
    return nodes.map(walk).filter((node): node is ArchiveTreeNode => node !== null);
}

// Suffixes the Archive adds to derivative names ("film_512kb.mp4").
const DERIVATIVE_SUFFIX = /[_.-](512kb|256kb|128kb|64kb|vbr|hq|lq|edit|thumb|thumbs|meta|files|spectrogram|jp2|djvu|hocr|chocr|abbyy|page_numbers|text|bw)$/i;

/** The stem shared by an original and the derivatives made from it. */
function copyStem(path: string): string {
    const name = baseName(path);
    const dot = name.indexOf('.');
    let stem = (dot > 0 ? name.slice(0, dot) : name).toLowerCase();
    for (let guard = 0; guard < 3 && DERIVATIVE_SUFFIX.test(stem); guard += 1) stem = stem.replace(DERIVATIVE_SUFFIX, '');
    return `${parentPath(path).toLowerCase()}/${stem}`;
}

/**
 * Keys for "one copy per file": every original (and unclassified) file, plus
 * for any group of derivatives without an original, the single largest
 * derivative. Archive metadata is never included.
 */
export function oneCopyPerFileKeys(sources: readonly ArchiveSource[]): string[] {
    const keys: string[] = [];
    for (const source of sources) {
        const groups = new Map<string, URLImportArchiveEntry[]>();
        for (const entry of source.entries) {
            if (!isImportableEntry(entry) || entry.group === 'metadata') continue;
            const stem = copyStem(entry.path);
            const group = groups.get(stem);
            if (group) group.push(entry); else groups.set(stem, [entry]);
        }
        for (const group of groups.values()) {
            const originals = group.filter((entry) => entry.group !== 'derivative');
            if (originals.length) {
                for (const entry of originals) keys.push(entryKey(source.identifier, entry.path));
                continue;
            }
            const best = group.reduce((left, right) => (right.size > left.size ? right : left));
            keys.push(entryKey(source.identifier, best.path));
        }
    }
    return keys;
}

/** True when a key list includes a derivative, so the picker must show them. */
export function keysIncludeDerivative(sources: readonly ArchiveSource[], keys: readonly string[]): boolean {
    const wanted = new Set(keys);
    return sources.some((source) => source.entries.some((entry) => entry.group === 'derivative' && wanted.has(entryKey(source.identifier, entry.path))));
}

/** Folder paths (parents before children) the import has to create. */
export function archiveFolderPlan(folders: readonly string[]): string[] {
    const all = new Set<string>();
    for (const folder of folders) {
        let cursor = folder;
        while (cursor) {
            all.add(cursor);
            cursor = parentPath(cursor);
        }
    }
    return [...all].sort((a, b) => a.split('/').length - b.split('/').length || a.localeCompare(b));
}

import { createFolderForDrive, getFolderContents } from '../api';
import type { ImportDestinationChoice, ImportDestinationEntry } from '../ui/modals/url-import-modal-store';
import type { URLImportPreflightResult, URLImportReviewItem } from './url-import-model';

const HISTORY_KEY = 'tdrive.import-destination-history.v1';
const MAX_RECENT_PER_DRIVE = 5;
const MAX_REMEMBERED_DRIVES = 50;
const MAX_REMEMBERED_DEPTH = 64;
const MAX_REMEMBERED_TEXT = 512;

/** A drive offered in the destination picker's drive menu. */
export interface ImportDestinationDrive {
    id: number;
    title: string;
    kind: 'personal' | 'shared';
}

/** A folder an import went to: its id and the breadcrumb from the drive root. */
export interface RememberedDestination {
    parentID: string;
    path: ImportDestinationEntry[];
}

type DestinationHistory = Record<string, RememberedDestination[]>;

function boundedText(value: unknown): string | null {
    return typeof value === 'string' && value.length <= MAX_REMEMBERED_TEXT ? value : null;
}

function parseRemembered(value: unknown): RememberedDestination | null {
    if (!value || typeof value !== 'object') return null;
    const record = value as { parentID?: unknown; path?: unknown };
    const parentID = boundedText(record.parentID);
    if (parentID === null || !Array.isArray(record.path) || record.path.length > MAX_REMEMBERED_DEPTH) return null;
    const path: ImportDestinationEntry[] = [];
    for (const entry of record.path) {
        const id = boundedText((entry as { id?: unknown } | null)?.id);
        const name = boundedText((entry as { name?: unknown } | null)?.name);
        if (!id || name === null) return null;
        path.push({ id, name });
    }
    // The breadcrumb must end at the folder it names (empty for the root).
    if ((path[path.length - 1]?.id ?? '') !== parentID) return null;
    return { parentID, path };
}

function readHistory(): DestinationHistory {
    try {
        const raw = globalThis.localStorage?.getItem(HISTORY_KEY);
        if (!raw || raw.length > 1_000_000) return {};
        const parsed: unknown = JSON.parse(raw);
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
        const history: DestinationHistory = {};
        for (const [drive, list] of Object.entries(parsed as Record<string, unknown>).slice(0, MAX_REMEMBERED_DRIVES)) {
            if (!/^-?\d+$/.test(drive) || !Array.isArray(list)) continue;
            const entries = list.slice(0, MAX_RECENT_PER_DRIVE).map(parseRemembered).filter((entry): entry is RememberedDestination => entry !== null);
            if (entries.length) history[drive] = entries;
        }
        return history;
    } catch {
        return {};
    }
}

/** Recently used import folders of one drive, newest first (at most five). */
export function recentImportDestinations(driveId: number): RememberedDestination[] {
    return readHistory()[String(driveId)] ?? [];
}

/** Records the folder an import was queued into, as the newest entry for its drive. */
export function rememberImportDestination(driveId: number, destination: RememberedDestination): void {
    const entry = parseRemembered(destination);
    if (!entry || !driveId) return;
    const history = readHistory();
    const key = String(driveId);
    const list = [entry, ...(history[key] ?? []).filter((existing) => existing.parentID !== entry.parentID)].slice(0, MAX_RECENT_PER_DRIVE);
    // Re-inserting moves this drive to the end, so the oldest drives drop first.
    delete history[key];
    history[key] = list;
    const drives = Object.keys(history);
    for (const stale of drives.slice(0, Math.max(0, drives.length - MAX_REMEMBERED_DRIVES))) delete history[stale];
    try {
        globalThis.localStorage?.setItem(HISTORY_KEY, JSON.stringify(history));
    } catch {
        // History is a convenience; a full or blocked storage only loses it.
    }
}

/** Forgets a remembered folder, for example after it turned out to be gone. */
export function forgetImportDestination(driveId: number, parentID: string): void {
    const history = readHistory();
    const key = String(driveId);
    if (!history[key]) return;
    history[key] = history[key].filter((entry) => entry.parentID !== parentID);
    try {
        globalThis.localStorage?.setItem(HISTORY_KEY, JSON.stringify(history));
    } catch {
        // Ignore: see rememberImportDestination.
    }
}

/** Creates a folder in the open drive for the picker and returns it as a breadcrumb entry. */
export async function createImportDestinationFolder(name: string, parentID: string, expectedChannelID: number): Promise<ImportDestinationEntry> {
    const trimmed = name.trim();
    if (!trimmed) throw new Error('Enter a folder name.');
    if (trimmed.length > 255) throw new Error('Folder names can be up to 255 characters.');
    if (/[/\\]/.test(trimmed) || trimmed === '.' || trimmed === '..') throw new Error('Folder names cannot contain / or \\.');
    const folder = await createFolderForDrive(trimmed, parentID, expectedChannelID);
    return { id: String(folder.id), name: folder.name || trimmed };
}

/** A queued row that lands directly in the destination, with what it will be called. */
export interface ImportDuplicateCandidate {
    id: string;
    name: string;
    size: number;
}

/**
 * Rows whose name and size are known before download and that land directly
 * in the destination folder. Internet Archive files placed in a new folder
 * cannot collide and are left out, as are rows of unknown size.
 */
export function importDuplicateCandidates(
    items: readonly URLImportReviewItem[],
    preflight: Readonly<Record<string, URLImportPreflightResult>>,
): ImportDuplicateCandidate[] {
    const candidates: ImportDuplicateCandidate[] = [];
    for (const item of items) {
        if (!('url' in item)) {
            if (item.size > 0) candidates.push({ id: item.id, name: item.displayName, size: item.size });
            continue;
        }
        if (item.archive) {
            if (!item.archive.folder && item.archive.size > 0) candidates.push({ id: item.id, name: item.archive.name, size: item.archive.size });
            continue;
        }
        const result = preflight[item.url];
        if (item.mediaID) {
            const variant = result?.media?.find((media) => media.id === item.mediaID)?.variants.find((candidate) => candidate.id === item.variantID);
            if (variant && variant.size > 0) candidates.push({ id: item.id, name: item.displayName, size: variant.size });
            continue;
        }
        if (result && result.size > 0) candidates.push({ id: item.id, name: result.name || item.displayName, size: result.size });
    }
    return candidates;
}

/** Ids of candidates whose name (ignoring case) and size match a file already in `parentID`. */
export async function findImportDuplicates(parentID: string, candidates: readonly ImportDuplicateCandidate[]): Promise<string[]> {
    if (!candidates.length) return [];
    const contents = await getFolderContents(parentID);
    const existing = new Set(contents.files.map((file) => `${file.name.toLowerCase()}\u0000${file.size}`));
    return candidates.filter((candidate) => existing.has(`${candidate.name.toLowerCase()}\u0000${candidate.size}`)).map((candidate) => candidate.id);
}

/** Sub-folders of `parentID` in the open drive, by name, for the import destination picker. */
export async function listImportDestinationFolders(parentID: string): Promise<ImportDestinationEntry[]> {
    const contents = await getFolderContents(parentID);
    return contents.folders
        .map((folder) => ({ id: String(folder.id), name: folder.name || 'Folder' }))
        .sort((left, right) => left.name.localeCompare(right.name, undefined, { numeric: true, sensitivity: 'base' }));
}

/**
 * The picker's starting point. The open folder's breadcrumb is used when it
 * still names `parentID`; otherwise (the view moved on while a drop was being
 * staged) the folder is shown on its own so the import still targets it.
 */
export function initialImportDestination(
    driveTitle: string,
    parentID: string,
    folderPath: ReadonlyArray<{ id: string; name: string }>,
    remembered?: RememberedDestination | null,
): ImportDestinationChoice {
    if (remembered) return { driveTitle, parentID: remembered.parentID, path: remembered.path.map((entry) => ({ ...entry })) };
    const path = folderPath.map((entry) => ({ id: String(entry.id), name: entry.name }));
    const last = path[path.length - 1]?.id ?? '';
    if (last === parentID) return { driveTitle, parentID, path };
    return { driveTitle, parentID, path: parentID ? [{ id: parentID, name: 'Selected folder' }] : [] };
}

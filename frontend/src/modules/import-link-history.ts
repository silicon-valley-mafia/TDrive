const STORAGE_KEY = 'tdrive.import-link-history.v1';
/** Most links kept; the oldest are dropped first. */
export const MAX_IMPORT_LINK_HISTORY = 50;
const MAX_URL_LENGTH = 2048;
const MAX_NAME_LENGTH = 160;

export interface ImportLinkHistoryEntry {
    url: string;
    name: string;
    /** Milliseconds since the epoch when it was last queued. */
    at: number;
}

function validEntry(value: unknown): ImportLinkHistoryEntry | null {
    if (!value || typeof value !== 'object') return null;
    const record = value as Record<string, unknown>;
    const url = typeof record.url === 'string' ? record.url : '';
    if (!/^https?:\/\//i.test(url) || url.length > MAX_URL_LENGTH) return null;
    const name = typeof record.name === 'string' ? record.name.slice(0, MAX_NAME_LENGTH) : '';
    const at = Number(record.at);
    return { url, name, at: Number.isFinite(at) && at > 0 ? at : 0 };
}

/** Links queued before, newest first. Data URIs and dropped files are never kept. */
export function importLinkHistory(): ImportLinkHistoryEntry[] {
    try {
        const raw = globalThis.localStorage?.getItem(STORAGE_KEY);
        if (!raw) return [];
        const parsed: unknown = JSON.parse(raw);
        if (!Array.isArray(parsed)) return [];
        return parsed.slice(0, MAX_IMPORT_LINK_HISTORY)
            .map(validEntry)
            .filter((entry): entry is ImportLinkHistoryEntry => entry !== null);
    } catch {
        return [];
    }
}

function store(entries: readonly ImportLinkHistoryEntry[]): void {
    try {
        globalThis.localStorage?.setItem(STORAGE_KEY, JSON.stringify(entries.slice(0, MAX_IMPORT_LINK_HISTORY)));
    } catch {
        // History is a convenience; storage failures are ignored.
    }
}

/**
 * Records queued links at the top of the history. Links whose query string
 * carries a signature or token are not recorded: they expire and may grant
 * access to whoever has them.
 */
export function recordImportLinks(links: readonly { url: string; name: string }[], now = Date.now()): void {
    const fresh = links.filter((link) => validEntry({ ...link, at: now }) && !hasSecretQuery(link.url));
    if (!fresh.length) return;
    const urls = fresh.map((link) => link.url);
    const kept = importLinkHistory().filter((entry) => !urls.includes(entry.url));
    const added = fresh
        .filter((link, index) => urls.indexOf(link.url) === index)
        .map((link) => ({ url: link.url, name: link.name.slice(0, MAX_NAME_LENGTH), at: now }));
    store([...added, ...kept]);
}

export function forgetImportLink(url: string): void {
    store(importLinkHistory().filter((entry) => entry.url !== url));
}

export function clearImportLinkHistory(): void {
    try {
        globalThis.localStorage?.removeItem(STORAGE_KEY);
    } catch {
        // Nothing to clear.
    }
}

const SECRET_QUERY = /(^|[?&])(token|signature|sig|x-amz-signature|x-goog-signature|access_token|auth|key|expires|se|sp|sv)=/i;

/** True for links that look signed or carry a credential in the query. */
export function hasSecretQuery(url: string): boolean {
    try {
        return SECRET_QUERY.test(new URL(url).search);
    } catch {
        return true;
    }
}

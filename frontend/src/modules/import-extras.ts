// Optional URL import behaviour chosen in Settings, plus the two small
// local stores some of it needs: where an imported file came from, and the
// links still waiting in the import queue when the app closed.
//
// Nothing here leaves the device. Links that carry credentials or look
// signed (expiring object-store and CDN links) are never stored.

import { get, writable, type Writable } from 'svelte/store';

interface Flag {
    store: Writable<boolean>;
    key: string;
}

function readFlag(key: string): boolean {
    try {
        return globalThis.localStorage?.getItem(key) === 'on';
    } catch {
        return false;
    }
}

function flag(key: string): Flag {
    return { store: writable<boolean>(readFlag(key)), key };
}

function setFlag(target: Flag, enabled: boolean): void {
    target.store.set(enabled);
    try {
        globalThis.localStorage?.setItem(target.key, enabled ? 'on' : 'off');
    } catch {
        // Keep the current-session choice even when persistent storage is unavailable.
    }
}

/** Storage wins so another window's change is honoured. */
function getFlag(target: Flag): boolean {
    try {
        const stored = globalThis.localStorage?.getItem(target.key);
        if (stored === 'on') return true;
        if (stored === 'off') return false;
    } catch {
        // Fall back to the current-session setting below.
    }
    return get(target.store);
}

const unpackFlag = flag('tdrive.import-unpack-archives.v1');
const mediaExtrasFlag = flag('tdrive.import-media-extras.v1');
const rememberSourcesFlag = flag('tdrive.import-remember-sources.v1');
const persistQueueFlag = flag('tdrive.import-persist-queue.v1');

/** Unpack downloaded .zip/.tar/.tar.gz/.tgz files into a folder. */
export const unpackImportedArchives = unpackFlag.store;
export const setUnpackImportedArchives = (enabled: boolean): void => setFlag(unpackFlag, enabled);
export const getUnpackImportedArchives = (): boolean => getFlag(unpackFlag);

/** Embed subtitles and cover art in yt-dlp downloads (needs FFmpeg). */
export const importMediaExtras = mediaExtrasFlag.store;
export const setImportMediaExtras = (enabled: boolean): void => setFlag(mediaExtrasFlag, enabled);
export const getImportMediaExtras = (): boolean => getFlag(mediaExtrasFlag);

/** Remember each imported file's link for "Copy source link". */
export const rememberImportSources = rememberSourcesFlag.store;
export function setRememberImportSources(enabled: boolean): void {
    setFlag(rememberSourcesFlag, enabled);
    if (!enabled) clearImportSources();
}
export const getRememberImportSources = (): boolean => getFlag(rememberSourcesFlag);

/** Keep queued links across restarts and offer to import them again. */
export const persistImportQueue = persistQueueFlag.store;
export function setPersistImportQueue(enabled: boolean): void {
    setFlag(persistQueueFlag, enabled);
    if (!enabled) writeJSON(QUEUE_KEY, []);
}
export const getPersistImportQueue = (): boolean => getFlag(persistQueueFlag);

// Query keys used by signed or expiring links (S3, GCS, Azure SAS,
// CloudFront, generic tokens). Such links are never stored.
const SIGNED_QUERY_KEY = /^(x-amz-|x-goog-|x-ms-)|^(signature|sig|se|sp|sv|st|skoid|sktid|token|access_token|auth|authorization|key|apikey|api_key|expires|exp|policy|key-pair-id|hmac|hash|hdnts|e|validfrom|validto)$/i;
const MAX_STORED_URL = 2048;

/**
 * The link as it may be stored and shared again, or null when it holds
 * credentials, looks signed, is not http(s), or is too long.
 */
export function shareableSourceURL(raw: string): string | null {
    let parsed: URL;
    try {
        parsed = new URL(raw.trim());
    } catch {
        return null;
    }
    if ((parsed.protocol !== 'https:' && parsed.protocol !== 'http:') || parsed.username || parsed.password) return null;
    for (const key of parsed.searchParams.keys()) {
        if (SIGNED_QUERY_KEY.test(key)) return null;
    }
    parsed.hash = '';
    const value = parsed.toString();
    return value.length <= MAX_STORED_URL ? value : null;
}

function readJSON(key: string): unknown {
    try {
        const raw = globalThis.localStorage?.getItem(key);
        return raw ? JSON.parse(raw) : null;
    } catch {
        return null;
    }
}

function writeJSON(key: string, value: unknown): void {
    try {
        globalThis.localStorage?.setItem(key, JSON.stringify(value));
    } catch {
        // Storage full or unavailable: these stores are best effort.
    }
}

const SOURCES_KEY = 'tdrive.import-sources.v1';
const MAX_SOURCES = 2000;

interface SourceEntry {
    k: string;
    u: string;
}

function sourceKey(channelId: number, fileId: number): string {
    return `${channelId}:${fileId}`;
}

function readSources(): SourceEntry[] {
    const value = readJSON(SOURCES_KEY);
    if (!Array.isArray(value)) return [];
    return value.filter((entry): entry is SourceEntry => typeof entry?.k === 'string' && typeof entry?.u === 'string');
}

/** Records where an imported file came from, newest first, capped. */
export function rememberImportSource(channelId: number, fileId: number, rawURL: string): void {
    if (!getRememberImportSources() || !(channelId > 0) || !(fileId > 0)) return;
    const url = shareableSourceURL(rawURL);
    if (!url) return;
    const key = sourceKey(channelId, fileId);
    const next = [{ k: key, u: url }, ...readSources().filter((entry) => entry.k !== key)].slice(0, MAX_SOURCES);
    writeJSON(SOURCES_KEY, next);
}

export function importSourceFor(channelId: number | undefined, fileId: number): string | null {
    if (!channelId || !getRememberImportSources()) return null;
    const key = sourceKey(channelId, fileId);
    return readSources().find((entry) => entry.k === key)?.u ?? null;
}

export function clearImportSources(): void {
    try {
        globalThis.localStorage?.removeItem(SOURCES_KEY);
    } catch {
        // Nothing stored.
    }
}

const QUEUE_KEY = 'tdrive.import-queue.v1';
const MAX_PENDING = 100;

interface PendingImport {
    id: string;
    url: string;
    at: number;
}

function readPending(): PendingImport[] {
    const value = readJSON(QUEUE_KEY);
    if (!Array.isArray(value)) return [];
    return value.filter((entry): entry is PendingImport => typeof entry?.id === 'string' && typeof entry?.url === 'string');
}

let pendingSequence = 0;

/** Remembers a queued link until finishPendingImport; null when not kept. */
export function trackPendingImport(rawURL: string): string | null {
    if (!getPersistImportQueue()) return null;
    const url = shareableSourceURL(rawURL);
    if (!url) return null;
    pendingSequence += 1;
    const id = `${Date.now().toString(36)}-${pendingSequence.toString(36)}`;
    writeJSON(QUEUE_KEY, [...readPending(), { id, url, at: Date.now() }].slice(-MAX_PENDING));
    return id;
}

export function finishPendingImport(id: string | null): void {
    if (!id) return;
    const pending = readPending();
    const next = pending.filter((entry) => entry.id !== id);
    if (next.length !== pending.length) writeJSON(QUEUE_KEY, next);
}

/** Links left over from an earlier session, oldest first, de-duplicated. */
export function pendingImportURLs(): string[] {
    const urls: string[] = [];
    for (const entry of readPending()) {
        if (!urls.includes(entry.url)) urls.push(entry.url);
    }
    return urls;
}

export function clearPendingImports(): void {
    writeJSON(QUEUE_KEY, []);
}

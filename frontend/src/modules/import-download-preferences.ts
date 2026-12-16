import { get, writable } from 'svelte/store';
import { setURLImportSpeedLimit } from '../api/files';

const SPEED_KEY = 'tdrive.import-speed-limit.v1';
const PARALLEL_KEY = 'tdrive.import-downloads-at-once.v1';

/** Choices offered in Settings, in bytes per second (0 = no limit). */
export const IMPORT_SPEED_LIMITS: readonly number[] = [0, 256 << 10, 512 << 10, 1 << 20, 2 << 20, 5 << 20, 10 << 20, 25 << 20, 50 << 20];
export const MAX_IMPORT_DOWNLOADS_AT_ONCE = 3;

function readNumber(key: string): number | null {
    try {
        const raw = globalThis.localStorage?.getItem(key);
        if (raw === null || raw === undefined) return null;
        const value = Number(raw);
        return Number.isSafeInteger(value) && value >= 0 ? value : null;
    } catch {
        return null;
    }
}

function writeNumber(key: string, value: number): void {
    try {
        globalThis.localStorage?.setItem(key, String(value));
    } catch {
        // Keep the current-session value when storage is unavailable.
    }
}

function clampSpeed(value: number | null): number {
    return value !== null && IMPORT_SPEED_LIMITS.includes(value) ? value : 0;
}

function clampParallel(value: number | null): number {
    return value !== null ? Math.max(1, Math.min(MAX_IMPORT_DOWNLOADS_AT_ONCE, value)) : 1;
}

/** Shared cap for URL, YouTube and Internet Archive downloads; 0 = no limit. */
export const importSpeedLimit = writable<number>(clampSpeed(readNumber(SPEED_KEY)));
/**
 * How many queued links download at once. Uploads to Telegram stay one at a
 * time; with 2 or 3 the next links download while the current one uploads.
 */
export const importDownloadsAtOnce = writable<number>(clampParallel(readNumber(PARALLEL_KEY)));

/** "No limit", "512 KB/s", "5 MB/s". */
export function importSpeedLabel(bytesPerSecond: number): string {
    if (bytesPerSecond <= 0) return 'No limit';
    if (bytesPerSecond < 1 << 20) return `${Math.round(bytesPerSecond / 1024)} KB/s`;
    return `${Math.round(bytesPerSecond / (1 << 20))} MB/s`;
}

export function getImportSpeedLimit(): number {
    return clampSpeed(readNumber(SPEED_KEY) ?? get(importSpeedLimit));
}

export function getImportDownloadsAtOnce(): number {
    return clampParallel(readNumber(PARALLEL_KEY) ?? get(importDownloadsAtOnce));
}

/** Sends the stored speed limit to the backend; failures leave downloads uncapped. */
export async function applyImportSpeedLimit(): Promise<void> {
    try {
        await setURLImportSpeedLimit(getImportSpeedLimit());
    } catch {
        // An older backend without the binding simply does not cap downloads.
    }
}

export function setImportSpeedLimit(bytesPerSecond: number): void {
    const value = clampSpeed(bytesPerSecond);
    importSpeedLimit.set(value);
    writeNumber(SPEED_KEY, value);
    void applyImportSpeedLimit();
}

export function setImportDownloadsAtOnce(count: number): void {
    const value = clampParallel(count);
    importDownloadsAtOnce.set(value);
    writeNumber(PARALLEL_KEY, value);
}

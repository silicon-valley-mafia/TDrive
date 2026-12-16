// Settings > Storage housekeeping: usage, clearing, limits, health check,
// the large-temporary-files folder, restart and diagnostics. The bindings are
// loaded lazily so modules (and tests) that never open Storage do not need
// them.
import { invokeBackend } from "./gateway";

export interface CacheCategoryUsage {
    category: string;
    bytes: number;
    files: number;
    clearable: boolean;
}

export interface CacheUsageReport {
    directory: string;
    categories: CacheCategoryUsage[];
    total_bytes: number;
    free_bytes: number;
    low_space: boolean;
    thumbnail_limit_bytes: number;
    truncated: boolean;
}

export interface CacheClearResult {
    category: string;
    files: number;
    bytes: number;
}

export interface CacheMaintenanceSettings {
    thumbnail_limit_bytes: number;
    default_thumbnail_limit_bytes: number;
    max_age_days: number;
    clear_on_logout: boolean;
}

export interface CacheHealthReport {
    directory: string;
    ok: boolean;
    error?: string;
    write_mbps: number;
    read_mbps: number;
    free_bytes: number;
    low_space: boolean;
    probe_size_bytes: number;
}

export interface StagingLocation {
    base: string;
    directory: string;
    pending_restart: boolean;
    issue?: string;
    free_bytes: number;
}

export interface ThumbnailCopyResult {
    files: number;
    bytes: number;
    skipped: number;
}

export interface StorageDiagnostics {
    text: string;
    portable: boolean;
    portable_root?: string;
}

type AppBindings = Record<string, (...args: unknown[]) => Promise<unknown>>;

let bindings: Promise<AppBindings> | null = null;

function appBindings(): Promise<AppBindings> {
    bindings ??= import("../../bindings/TDrive/internal/app/app").then(
        (module) => module as unknown as AppBindings,
    );
    return bindings;
}

async function call<T>(name: string, ...args: unknown[]): Promise<T> {
    const app = await appBindings();
    const binding = app[name];
    if (typeof binding !== "function") throw new Error(`${name} is unavailable in this build`);
    return (await invokeBackend(binding, ...args)) as T;
}

function plain<T extends object>(value: T | null | undefined, fallback: T): T {
    return value && typeof value === "object" ? { ...fallback, ...value } : fallback;
}

export async function getCacheUsage(): Promise<CacheUsageReport> {
    const report = plain(await call<CacheUsageReport>("GetCacheUsage"), {
        directory: "", categories: [], total_bytes: 0, free_bytes: -1,
        low_space: false, thumbnail_limit_bytes: 0, truncated: false,
    });
    report.categories = Array.isArray(report.categories) ? report.categories : [];
    return report;
}

export function clearCache(category: string): Promise<CacheClearResult> {
    return call<CacheClearResult>("ClearCache", category);
}

export async function getCacheMaintenance(): Promise<CacheMaintenanceSettings> {
    return plain(await call<CacheMaintenanceSettings>("GetCacheMaintenance"), {
        thumbnail_limit_bytes: 0, default_thumbnail_limit_bytes: 0, max_age_days: 0, clear_on_logout: false,
    });
}

export function setCacheMaintenance(settings: CacheMaintenanceSettings): Promise<CacheMaintenanceSettings> {
    return call<CacheMaintenanceSettings>("SetCacheMaintenance", settings);
}

export function testCacheLocation(): Promise<CacheHealthReport> {
    return call<CacheHealthReport>("TestCacheLocation");
}

export function restartApp(): Promise<void> {
    return call<void>("RestartApp");
}

export function copyThumbnailsToSelectedLocation(): Promise<ThumbnailCopyResult> {
    return call<ThumbnailCopyResult>("CopyThumbnailsToSelectedLocation");
}

export function getStagingLocation(): Promise<StagingLocation> {
    return call<StagingLocation>("GetStagingLocation");
}

export function selectStagingLocation(): Promise<StagingLocation> {
    return call<StagingLocation>("SelectStagingLocation");
}

export function useDefaultStagingLocation(): Promise<StagingLocation> {
    return call<StagingLocation>("UseDefaultStagingLocation");
}

export function getStorageDiagnostics(): Promise<StorageDiagnostics> {
    return call<StorageDiagnostics>("GetStorageDiagnostics");
}

const UNITS = ["B", "KB", "MB", "GB", "TB"];

/** Human-readable size using 1024-based units, e.g. "1.5 GB". */
export function formatStorageBytes(size: number): string {
    if (!Number.isFinite(size) || size < 0) return "—";
    let value = size;
    let unit = 0;
    while (value >= 1024 && unit < UNITS.length - 1) {
        value /= 1024;
        unit++;
    }
    return unit === 0 ? `${value} B` : `${value.toFixed(value < 10 ? 1 : 0)} ${UNITS[unit]}`;
}

/** Thumbnail size limits offered in Settings, in bytes. 0 = default. */
const MiB = 1024 * 1024;
const GiB = 1024 * MiB;
export const THUMBNAIL_LIMIT_CHOICES: readonly number[] = [0, 256 * MiB, 512 * MiB, GiB, 2 * GiB, 5 * GiB, 10 * GiB];

/** Age cleanup choices in days. 0 = never. */
export const MAX_AGE_CHOICES: readonly number[] = [0, 7, 30, 90, 180];

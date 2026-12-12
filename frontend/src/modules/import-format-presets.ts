import type { URLImportMedia } from './url-import-model';

const STORAGE_KEY = 'tdrive.import-format-presets.v1';
const MAX_LABEL = 120;
const MAX_PRESETS = 24;

type Presets = Record<string, string>;

function presetKey(platform: string | undefined, kind: URLImportMedia['kind']): string {
    return `${(platform || 'web').slice(0, 40)}:${kind}`;
}

function readPresets(): Presets {
    try {
        const raw = globalThis.localStorage?.getItem(STORAGE_KEY);
        if (!raw) return {};
        const parsed: unknown = JSON.parse(raw);
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
        const presets: Presets = {};
        for (const [key, value] of Object.entries(parsed as Record<string, unknown>).slice(0, MAX_PRESETS)) {
            if (typeof value === 'string' && value && value.length <= MAX_LABEL) presets[key] = value;
        }
        return presets;
    } catch {
        return {};
    }
}

/**
 * The format label last chosen for this platform and kind of media ("1080p
 * MP4", "Audio only M4A"), or '' when none was chosen. The review starts new
 * media of the same kind on that format when the page offers it.
 */
export function formatPreset(platform: string | undefined, media: Pick<URLImportMedia, 'kind'>): string {
    return readPresets()[presetKey(platform, media.kind)] ?? '';
}

/** Remembers the format the user picked for this platform and kind of media. */
export function rememberFormatPreset(platform: string | undefined, media: Pick<URLImportMedia, 'kind'>, label: string): void {
    if (!label || label.length > MAX_LABEL) return;
    const presets = readPresets();
    const key = presetKey(platform, media.kind);
    if (presets[key] === label) return;
    delete presets[key];
    const next: Presets = { [key]: label, ...presets };
    try {
        globalThis.localStorage?.setItem(STORAGE_KEY, JSON.stringify(Object.fromEntries(Object.entries(next).slice(0, MAX_PRESETS))));
    } catch {
        // Presets are a convenience; storage failures are ignored.
    }
}

/** Forgets every remembered format. */
export function clearFormatPresets(): void {
    try {
        globalThis.localStorage?.removeItem(STORAGE_KEY);
    } catch {
        // Nothing to clear.
    }
}

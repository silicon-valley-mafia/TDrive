import { writable } from 'svelte/store';

export type DroppedPasteMode = 'review' | 'immediate';

const STORAGE_KEY = 'tdrive.dropped-paste-mode.v1';

function readStoredMode(): DroppedPasteMode {
    try {
        const value = globalThis.localStorage?.getItem(STORAGE_KEY);
        return value === 'immediate' ? 'immediate' : 'review';
    } catch {
        return 'review';
    }
}

/** Review is the safe default; the user's explicit choice survives app restarts. */
export const droppedPasteMode = writable<DroppedPasteMode>(readStoredMode());

export function setDroppedPasteMode(mode: DroppedPasteMode): void {
    droppedPasteMode.set(mode);
    try {
        globalThis.localStorage?.setItem(STORAGE_KEY, mode);
    } catch {
        // Keep the current-session choice even when persistent storage is unavailable.
    }
}

import { get, writable } from 'svelte/store';

const STORAGE_KEY = 'tdrive.import-choose-destination.v1';

function readStored(): boolean {
    try {
        return globalThis.localStorage?.getItem(STORAGE_KEY) === 'ask';
    } catch {
        return false;
    }
}

/**
 * Off (the default) imports into the folder that is open. On, the import
 * review shows a "Save to" picker so URL, Internet Archive and reviewed
 * drop/paste imports can target any folder of the open drive.
 */
export const chooseImportDestination = writable<boolean>(readStored());

export function setChooseImportDestination(enabled: boolean): void {
    chooseImportDestination.set(enabled);
    try {
        globalThis.localStorage?.setItem(STORAGE_KEY, enabled ? 'ask' : 'current');
    } catch {
        // Keep the current-session choice even when persistent storage is unavailable.
    }
}

const START_KEY = 'tdrive.import-start-at-last.v1';

function readStoredStart(): boolean {
    try {
        return globalThis.localStorage?.getItem(START_KEY) === 'last';
    } catch {
        return false;
    }
}

/** With the picker on: start at the last folder used in that drive instead of the open one. */
export const startImportAtLastDestination = writable<boolean>(readStoredStart());

export function setStartImportAtLastDestination(enabled: boolean): void {
    startImportAtLastDestination.set(enabled);
    try {
        globalThis.localStorage?.setItem(START_KEY, enabled ? 'last' : 'open');
    } catch {
        // Keep the current-session choice even when persistent storage is unavailable.
    }
}

export function getStartImportAtLastDestination(): boolean {
    try {
        const stored = globalThis.localStorage?.getItem(START_KEY);
        if (stored === 'last') return true;
        if (stored === 'open') return false;
    } catch {
        // Fall back to the current-session setting below.
    }
    return get(startImportAtLastDestination);
}

/** Read at intake time; storage wins so another window's change is honoured. */
export function getChooseImportDestination(): boolean {
    try {
        const stored = globalThis.localStorage?.getItem(STORAGE_KEY);
        if (stored === 'ask') return true;
        if (stored === 'current') return false;
    } catch {
        // Fall back to the current-session setting below.
    }
    return get(chooseImportDestination);
}

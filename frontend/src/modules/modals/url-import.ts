import { get } from 'svelte/store';
import { urlImportModal, type URLImportPayload } from '../../ui/modals/url-import-modal-store';
import type { URLImportReviewItem } from '../url-import-model';
import { discardBrowserFileReviewStage } from '../browser-file-import';

export type URLImportChoice = URLImportReviewItem[] | null;
let pending: ((result: URLImportChoice) => void) | null = null;

function finish(result: URLImportChoice): void {
    urlImportModal.close();
    const resolve = pending;
    pending = null;
    resolve?.(result);
}

export function cancelURLImport(): void {
    finish(null);
}

export function confirmURLImport(items: URLImportReviewItem[]): void {
    finish(items);
}

export function openURLImportModal(payload: URLImportPayload, initialItems?: URLImportReviewItem[]): Promise<URLImportChoice> {
    if (pending) finish(null);
    return new Promise((resolve) => {
        pending = resolve;
        urlImportModal.open(initialItems?.length ? { ...payload, items: initialItems } : payload);
    });
}

/** Append intake from a later drop/paste to the currently open review without opening a second modal. */
export function appendURLImportReviewItems(items: URLImportReviewItem[]): void {
    if (!items.length) return;
    const view = get(urlImportModal.state);
    if (!view.open || !view.payload) return;
    const existing = view.payload.items ?? [];
    const ids = new Set(existing.map((item) => item.id));
    const accepted = items.filter((item) => !ids.has(item.id));
    if (accepted.length) urlImportModal.setPayload({ ...view.payload, items: [...existing, ...accepted] });
}

/** Remove one modal row and release a retained browser source immediately. */
export function removeURLImportReviewItem(id: string): boolean {
    const view = get(urlImportModal.state);
    if (!view.open || !view.payload) return false;
    const items = view.payload.items ?? [];
    const removed = items.find((item) => item.id === id);
    if (!removed) return false;
    if ('stage' in removed) discardBrowserFileReviewStage(removed.stage);
    urlImportModal.setPayload({ ...view.payload, items: items.filter((item) => item.id !== id) });
    return true;
}

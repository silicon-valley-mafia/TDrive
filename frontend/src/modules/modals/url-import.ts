import { get } from 'svelte/store';
import { importDestinationLabel, urlImportModal, type ImportDestinationChoice, type URLImportPayload } from '../../ui/modals/url-import-modal-store';
import type { URLImportReviewItem } from '../url-import-model';
import { discardBrowserFileReviewStage } from '../browser-file-import';

export type URLImportChoice = URLImportReviewItem[] | null;
/** The confirmed rows plus the payload as the review left it (its destination may have changed). */
export interface URLImportReviewResult {
    items: URLImportReviewItem[];
    payload: URLImportPayload;
}
let pending: ((result: URLImportReviewResult | null) => void) | null = null;

function finish(items: URLImportReviewItem[] | null): void {
    const payload = get(urlImportModal.state).payload;
    urlImportModal.close();
    const resolve = pending;
    pending = null;
    resolve?.(items && payload ? { items, payload } : null);
}

export function cancelURLImport(): void {
    finish(null);
}

export function confirmURLImport(items: URLImportReviewItem[]): void {
    finish(items);
}

/** Open the review and settle with the confirmed rows and the final destination. */
export function openURLImportReview(payload: URLImportPayload, initialItems?: URLImportReviewItem[]): Promise<URLImportReviewResult | null> {
    if (pending) finish(null);
    return new Promise((resolve) => {
        pending = resolve;
        urlImportModal.open(initialItems?.length ? { ...payload, items: initialItems } : payload);
    });
}

export function openURLImportModal(payload: URLImportPayload, initialItems?: URLImportReviewItem[]): Promise<URLImportChoice> {
    return openURLImportReview(payload, initialItems).then((result) => result?.items ?? null);
}

/** Point the open review at another folder of the same drive. */
export function setURLImportDestination(choice: ImportDestinationChoice): void {
    const view = get(urlImportModal.state);
    if (!view.open || !view.payload?.destinationChoice) return;
    urlImportModal.setPayload({ ...view.payload, destinationChoice: choice, destination: importDestinationLabel(choice) });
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

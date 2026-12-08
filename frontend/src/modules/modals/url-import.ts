import { urlImportModal, type URLImportPayload } from '../../ui/modals/url-import-modal-store';
import type { URLImportItem } from '../url-import-model';

type URLImportChoice = URLImportItem[] | null;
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

export function confirmURLImport(items: URLImportItem[]): void {
    finish(items);
}

export function openURLImportModal(payload: URLImportPayload): Promise<URLImportChoice> {
    if (pending) finish(null);
    return new Promise((resolve) => {
        pending = resolve;
        urlImportModal.open(payload);
    });
}

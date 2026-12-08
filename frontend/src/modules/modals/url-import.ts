import { urlImportModal, type URLImportPayload } from '../../ui/modals/url-import-modal-store';

type URLImportChoice = { url: string } | null;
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

export function confirmURLImport(url: string): void {
    finish({ url: url.trim() });
}

export function openURLImportModal(payload: URLImportPayload): Promise<URLImportChoice> {
    if (pending) finish(null);
    return new Promise((resolve) => {
        pending = resolve;
        urlImportModal.open(payload);
    });
}

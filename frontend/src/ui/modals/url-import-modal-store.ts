import { createModalController } from './modal-store';

export interface URLImportPayload {
    destination: string;
    personal: boolean;
}

export const urlImportModal = createModalController<URLImportPayload>();

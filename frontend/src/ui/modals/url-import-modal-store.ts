import { createModalController } from './modal-store';
import type { URLImportReviewItem } from '../../modules/url-import-model';

export interface URLImportPayload {
    destination: string;
    personal: boolean;
    items?: URLImportReviewItem[];
}

export const urlImportModal = createModalController<URLImportPayload>();

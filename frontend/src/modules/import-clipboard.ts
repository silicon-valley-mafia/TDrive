import { Clipboard } from '@wailsio/runtime';
import { isGatewayReady } from '../api/runtime';
import { isMobilePlatform } from '../api';
import { MAX_URL_IMPORT_ITEMS, extractURLsFromText } from './url-import-model';

/** Clipboard text larger than this is not scanned for links. */
const MAX_CLIPBOARD_SCAN_CHARS = 64 * 1024;

/**
 * Links on the desktop clipboard, for the URL dialog to offer. Only the Wails
 * desktop clipboard is read: a browser would prompt for permission on every
 * open, and phones paste through their own keyboard. Nothing is fetched here;
 * the dialog adds the links only when the user asks.
 */
export async function readClipboardImportLinks(): Promise<string[]> {
    if (!isGatewayReady() || isMobilePlatform()) return [];
    try {
        const text = await Clipboard.Text();
        if (typeof text !== 'string' || !text || text.length > MAX_CLIPBOARD_SCAN_CHARS) return [];
        return extractURLsFromText(text, MAX_URL_IMPORT_ITEMS);
    } catch {
        return [];
    }
}

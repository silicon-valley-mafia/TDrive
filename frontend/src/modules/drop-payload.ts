export type DropURLSource = 'text/uri-list' | 'text/x-moz-url' | 'text/html' | 'text/plain';

import { MAX_URL_IMPORT_ITEMS, MAX_URL_IMPORT_TEXT_BYTES } from './url-import-model';

export type DropPayload =
    | { kind: 'files'; files: File[] }
    | { kind: 'urls'; urls: string[]; source: DropURLSource }
    | { kind: 'data-uri'; uri: string; source: DropURLSource }
    | { kind: 'unsupported'; reason: 'blob' | 'empty' | 'too-large' };

type TransferLike = Pick<DataTransfer, 'files' | 'items' | 'getData'>;

// Keep one sentinel beyond the accepted 20-item batch so the importer can
// report an over-limit drop without retaining an unbounded FileList.
const MAX_BROWSER_DROP_FILES = 21;
const MAX_BROWSER_DROP_URLS = MAX_URL_IMPORT_ITEMS + 1;

function filesFromList(transfer: TransferLike): File[] {
    const files: File[] = [];
    try {
        const list = transfer.files;
        for (let index = 0; list && index < list.length && index < MAX_BROWSER_DROP_FILES && files.length < MAX_BROWSER_DROP_FILES; index += 1) {
            const file = typeof list.item === 'function' ? list.item(index) : list[index];
            if (file) files.push(file);
        }
    } catch {
        // A protected or already-consumed DataTransfer can throw while reading.
    }
    return files;
}

function filesFromItems(transfer: TransferLike): File[] {
    const files: File[] = [];
    try {
        const items = transfer.items;
        for (let index = 0; items && index < items.length && index < MAX_BROWSER_DROP_FILES && files.length < MAX_BROWSER_DROP_FILES; index += 1) {
            const item = items[index];
            if (!item || item.kind !== 'file') continue;
            try {
                const file = item.getAsFile();
                if (file) files.push(file);
            } catch {
                // An item may no longer expose its File after the drag event.
            }
        }
    } catch {
        // Older WebViews can expose an incomplete DataTransferItemList.
    }
    return files;
}

type Candidate =
    | { kind: 'url'; value: string }
    | { kind: 'data-uri'; value: string }
    | { kind: 'blob' }
    | null;

function candidate(value: string): Candidate {
    const trimmed = value.trim();
    if (!trimmed) return null;
    if (/^blob:/i.test(trimmed)) return { kind: 'blob' };
    if (/^data:/i.test(trimmed)) {
        // Only image and video data URLs are eligible. The byte ceiling is
        // enforced by the Go staging API, not by trusting this renderer hint.
        if (/^data:(?:image|video)\/[a-z0-9.+-]+(?:;[^,]*)?,/i.test(trimmed)) {
            return { kind: 'data-uri', value: trimmed };
        }
        return null;
    }
    try {
        const parsed = new URL(trimmed);
        if (!['http:', 'https:'].includes(parsed.protocol) || !parsed.hostname || parsed.username || parsed.password) {
            return null;
        }
        return { kind: 'url', value: trimmed };
    } catch {
        return null;
    }
}

function safeGetData(transfer: TransferLike, format: string): string {
    try {
        return transfer.getData(format);
    } catch {
        return '';
    }
}

function exceedsUTF8ByteLimit(value: string, limit: number): boolean {
    let bytes = 0;
    for (let index = 0; index < value.length; index += 1) {
        const code = value.charCodeAt(index);
        if (code <= 0x7f) {
            bytes += 1;
        } else if (code <= 0x7ff) {
            bytes += 2;
        } else if (code >= 0xd800 && code <= 0xdbff && index + 1 < value.length) {
            const next = value.charCodeAt(index + 1);
            if (next >= 0xdc00 && next <= 0xdfff) {
                bytes += 4;
                index += 1;
            } else {
                bytes += 3;
            }
        } else {
            bytes += 3;
        }
        if (bytes > limit) return true;
    }
    return false;
}

function* uriListValues(value: string): Generator<string> {
    let lineStart = 0;
    for (let index = 0; index <= value.length; index += 1) {
        if (index < value.length && value[index] !== '\n') continue;
        const lineEnd = index > lineStart && value.charCodeAt(index - 1) === 13 ? index - 1 : index;
        const line = value.slice(lineStart, lineEnd);
        lineStart = index + 1;
        if (!line.trim() || line.trimStart().startsWith('#')) continue;
        yield line;
    }
}

function fromCandidates(values: Iterable<string>, source: DropURLSource): DropPayload | null {
    const urls: string[] = [];
    const seen = new Set<string>();
    let dataURI = '';
    let sawBlob = false;
    for (const value of values) {
        const item = candidate(value);
        if (!item) continue;
        if (item.kind === 'blob') {
            sawBlob = true;
        } else if (item.kind === 'data-uri') {
            dataURI ||= item.value;
        } else if (!seen.has(item.value)) {
            seen.add(item.value);
            urls.push(item.value);
            if (urls.length >= MAX_BROWSER_DROP_URLS) break;
        }
    }
    if (urls.length) return { kind: 'urls', urls, source };
    if (dataURI) return { kind: 'data-uri', uri: dataURI, source };
    if (sawBlob) return { kind: 'unsupported', reason: 'blob' };
    return null;
}

const MAX_HTML_DROP_BYTES = 64 * 1024;
const MAX_HTML_MEDIA_SOURCES = 20;

// Browsers normally provide DOMParser. The fallback keeps classification
// available in non-DOM runtimes and extracts only bounded media src values.
function htmlMediaSources(html: string): string[] {
    if (!html || html.length > MAX_HTML_DROP_BYTES) return [];
    if (typeof DOMParser !== 'undefined') {
        const document = new DOMParser().parseFromString(html, 'text/html');
        return Array.from(document.querySelectorAll('img[src], video[src], video source[src]'))
            .slice(0, MAX_HTML_MEDIA_SOURCES)
            .map((element) => element.getAttribute('src') ?? '')
            .filter((value) => value.length > 0 && value.length <= 8192);
    }

    const sources: string[] = [];
    const tags = /<(img|video|source)\b([^>]*)>|<\/video\s*>/gi;
    let insideVideo = false;
    let match: RegExpExecArray | null;
    while (sources.length < MAX_HTML_MEDIA_SOURCES && (match = tags.exec(html)) !== null) {
        if (match[0].startsWith('</')) {
            insideVideo = false;
            continue;
        }
        const tag = (match[1] ?? '').toLowerCase();
        if (tag === 'video') insideVideo = true;
        if (tag === 'source' && !insideVideo) continue;
        const attributes = match[2] ?? '';
        const src = /\bsrc\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+))/i.exec(attributes);
        const value = src?.[1] ?? src?.[2] ?? src?.[3] ?? '';
        if (value && value.length <= 8192) sources.push(value);
    }
    return sources;
}

/**
 * Classify the browser payload at drop/paste time. File objects are copied
 * while DataTransfer is still readable; MIME and filename fields remain hints.
 * Network destinations and decoded data-URL byte limits are enforced by Go.
 */
export function readDropPayload(transfer: TransferLike): DropPayload {
    const files = filesFromList(transfer);
    if (files.length) return { kind: 'files', files };

    // Some clipboard and WebView implementations expose File items even when
    // DataTransfer.files is empty. Only actual file-kind items qualify; string
    // items continue through the explicit URL/HTML/plain-text priority below.
    const itemFiles = filesFromItems(transfer);
    if (itemFiles.length) return { kind: 'files', files: itemFiles };

    const uriList = safeGetData(transfer, 'text/uri-list');
    if (uriList) {
        if (exceedsUTF8ByteLimit(uriList, MAX_URL_IMPORT_TEXT_BYTES)) {
            return { kind: 'unsupported', reason: 'too-large' };
        }
        const payload = fromCandidates(uriListValues(uriList), 'text/uri-list');
        if (payload) return payload;
    }

    const mozURL = safeGetData(transfer, 'text/x-moz-url');
    if (mozURL) {
        const payload = fromCandidates([mozURL.split(/\r?\n/, 1)[0] ?? ''], 'text/x-moz-url');
        if (payload) return payload;
    }

    const html = safeGetData(transfer, 'text/html');
    if (html) {
        const payload = fromCandidates(htmlMediaSources(html), 'text/html');
        if (payload) return payload;
    }

    const plain = safeGetData(transfer, 'text/plain');
    if (plain) {
        const payload = fromCandidates([plain], 'text/plain');
        if (payload) return payload;
    }

    const blobOnly = [uriList, mozURL, html, plain].some((value) => /\bblob:/i.test(value));
    return { kind: 'unsupported', reason: blobOnly ? 'blob' : 'empty' };
}

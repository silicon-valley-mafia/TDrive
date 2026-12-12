export type DropURLSource = 'text/uri-list' | 'text/x-moz-url' | 'text/html' | 'text/plain';

import { MAX_URL_IMPORT_ITEMS, MAX_URL_IMPORT_TEXT_BYTES, MAX_URL_IMPORT_URL_BYTES } from './url-import-model';

export type DropPayload =
    | { kind: 'files'; files: File[] }
    | { kind: 'urls'; urls: string[]; source: DropURLSource; oversizedURLs?: number }
    | { kind: 'data-uri'; uri: string; source: DropURLSource; oversizedURLs?: number }
    | { kind: 'unsupported'; reason: 'blob' | 'empty' | 'too-large' | 'url-too-large' };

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
    | { kind: 'url'; value: string; key: string }
    | { kind: 'data-uri'; value: string }
    | { kind: 'too-large' }
    | { kind: 'blob' }
    | null;

function candidate(value: string): Candidate {
    const trimmed = value.trim();
    if (!trimmed) return null;
    if (/^blob:/i.test(trimmed)) return { kind: 'blob' };
    if (/^data:/i.test(trimmed)) {
        // Inspect only the bounded header. The body is streamed later and the
        // authoritative decoded-byte limit is checked before staging in Go.
        const header = trimmed.slice(0, 518);
        if (/^data:(?:image|video)\/[a-z0-9.+-]+(?:;[^,]*)?,/i.test(header)) {
            return { kind: 'data-uri', value: trimmed };
        }
        return null;
    }
    // Enforce the same 8 KiB UTF-8 source limit as the shared URL parser
    // before constructing a URL object.
    if (!/^https?:\/\//i.test(trimmed)) return null;
    if (exceedsUTF8ByteLimit(trimmed, MAX_URL_IMPORT_URL_BYTES)) return { kind: 'too-large' };
    try {
        const parsed = new URL(trimmed);
        if (!['http:', 'https:'].includes(parsed.protocol) || !parsed.hostname || parsed.username || parsed.password) {
            return null;
        }
        parsed.hash = '';
        return { kind: 'url', value: trimmed, key: parsed.href };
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

type CandidatePayload = Extract<DropPayload, { kind: 'urls' | 'data-uri' }>;

interface CandidateParseResult {
    payload: CandidatePayload | null;
    oversizedURLs: number;
    sawBlob: boolean;
}

function fromCandidates(values: Iterable<string>, source: DropURLSource): CandidateParseResult {
    const urls: string[] = [];
    const seen = new Set<string>();
    let dataURI = '';
    let sawBlob = false;
    let oversizedURLs = 0;
    for (const value of values) {
        const item = candidate(value);
        if (!item) continue;
        if (item.kind === 'blob') {
            sawBlob = true;
        } else if (item.kind === 'too-large') {
            oversizedURLs += 1;
        } else if (item.kind === 'data-uri') {
            dataURI ||= item.value;
        } else if (!seen.has(item.key)) {
            seen.add(item.key);
            urls.push(item.value);
            if (urls.length >= MAX_BROWSER_DROP_URLS) break;
        }
    }
    const payload: CandidatePayload | null = urls.length
        ? { kind: 'urls', urls, source, ...(oversizedURLs ? { oversizedURLs } : {}) }
        : dataURI
            ? { kind: 'data-uri', uri: dataURI, source, ...(oversizedURLs ? { oversizedURLs } : {}) }
            : null;
    return { payload, oversizedURLs, sawBlob };
}

// A 32 MiB percent-encoded data URI can occupy up to 96 MiB of HTML
// source text. Keep a hard aggregate cap and scan only a bounded tag prefix.
const MAX_HTML_DROP_BYTES = (32 * 1024 * 1024 * 3) + (64 * 1024);
const MAX_HTML_DOM_PARSE_BYTES = 64 * 1024;
const MAX_HTML_MEDIA_SOURCES = MAX_URL_IMPORT_ITEMS + 1;
const MAX_HTML_MEDIA_TAGS_SCANNED = 1024;

// Small HTML fragments use the browser parser. Large fragments are scanned
// without DOMParser so a long data: image/video src can reach chunked staging
// without building a second, potentially huge, DOM tree.
function htmlMediaSources(html: string): string[] {
    if (!html || exceedsUTF8ByteLimit(html, MAX_HTML_DROP_BYTES)) return [];
    if (html.length <= MAX_HTML_DOM_PARSE_BYTES && typeof DOMParser !== 'undefined') {
        const document = new DOMParser().parseFromString(html, 'text/html');
        const elements = document.querySelectorAll('img[src], video[src], video source[src]');
        const sources: string[] = [];
        for (let index = 0; index < elements.length && sources.length < MAX_HTML_MEDIA_SOURCES; index += 1) {
            const value = elements[index].getAttribute('src') ?? '';
            if (value) sources.push(value);
        }
        return sources;
    }

    const sources: string[] = [];
    const tags = /<(img|video|source)\b([^>]*)>|<\/video\s*>/gi;
    let insideVideo = false;
    let scanned = 0;
    let match: RegExpExecArray | null;
    while (scanned < MAX_HTML_MEDIA_TAGS_SCANNED
        && sources.length < MAX_HTML_MEDIA_SOURCES
        && (match = tags.exec(html)) !== null) {
        scanned += 1;
        if (match[0].startsWith('</')) {
            insideVideo = false;
            continue;
        }
        const tag = (match[1] ?? '').toLowerCase();
        if (tag === 'video') insideVideo = true;
        if (tag === 'source' && !insideVideo) continue;
        const attributes = match[2] ?? '';
        const src = /\bsrc\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>\x60]+))/i.exec(attributes);
        const value = src?.[1] ?? src?.[2] ?? src?.[3] ?? '';
        if (value && value.length <= MAX_HTML_DROP_BYTES) sources.push(value);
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

    let oversizedURLs = 0;
    let sawBlob = false;
    const extract = (values: Iterable<string>, source: DropURLSource): CandidatePayload | null => {
        const result = fromCandidates(values, source);
        oversizedURLs += result.oversizedURLs;
        sawBlob ||= result.sawBlob;
        if (!result.payload) return null;
        return oversizedURLs > 0 && !result.payload.oversizedURLs
            ? { ...result.payload, oversizedURLs }
            : result.payload;
    };

    const uriList = safeGetData(transfer, 'text/uri-list');
    if (uriList) {
        if (exceedsUTF8ByteLimit(uriList, MAX_URL_IMPORT_TEXT_BYTES)) {
            return { kind: 'unsupported', reason: 'too-large' };
        }
        const payload = extract(uriListValues(uriList), 'text/uri-list');
        if (payload) return payload;
    }

    const mozURL = safeGetData(transfer, 'text/x-moz-url');
    if (mozURL) {
        const newline = mozURL.indexOf('\n');
        const firstLine = newline < 0 ? mozURL : mozURL.slice(0, newline);
        const payload = extract([firstLine], 'text/x-moz-url');
        if (payload) return payload;
    }

    const html = safeGetData(transfer, 'text/html');
    if (html) {
        const payload = extract(htmlMediaSources(html), 'text/html');
        if (payload) return payload;
    }

    const plain = safeGetData(transfer, 'text/plain');
    if (plain) {
        const payload = extract([plain], 'text/plain');
        if (payload) return payload;
    }

    if (oversizedURLs > 0) return { kind: 'unsupported', reason: 'url-too-large' };
    const blobOnly = sawBlob || [uriList, mozURL, html, plain].some((value) => /\bblob:/i.test(value));
    return { kind: 'unsupported', reason: blobOnly ? 'blob' : 'empty' };
}

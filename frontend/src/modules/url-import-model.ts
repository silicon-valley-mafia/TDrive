export const MAX_URL_IMPORT_ITEMS = 20;

export interface URLImportItem {
    id: string;
    url: string;
    displayName: string;
}

export interface URLImportParseResult {
    items: URLImportItem[];
    invalid: string[];
    duplicates: number;
    exceededLimit: boolean;
}

export function safeURLImportName(rawURL: string): string {
    try {
        const parsed = new URL(rawURL);
        const segment = parsed.pathname.split('/').filter(Boolean).pop();
        const decoded = segment ? decodeURIComponent(segment) : '';
        const clean = Array.from(decoded).filter((character) => {
            const code = character.codePointAt(0) ?? 0;
            return character !== '/' && character !== '\\' && code >= 0x20 && code !== 0x7f;
        }).join('').trim();
        return clean.slice(0, 160) || parsed.hostname;
    } catch {
        return 'URL import';
    }
}

export function parseURLImportList(value: string): URLImportParseResult {
    const lines = value.split(/\r?\n/).map((line) => line.trim()).filter(Boolean);
    const items: URLImportItem[] = [];
    const invalid: string[] = [];
    const seen = new Set<string>();
    let duplicates = 0;
    for (const line of lines) {
        let parsed: URL;
        try {
            parsed = new URL(line);
        } catch {
            invalid.push(line);
            continue;
        }
        if (!['http:', 'https:'].includes(parsed.protocol) || !parsed.hostname || parsed.username || parsed.password) {
            invalid.push(line);
            continue;
        }
        parsed.hash = '';
        const normalized = parsed.href;
        if (seen.has(normalized)) {
            duplicates += 1;
            continue;
        }
        seen.add(normalized);
        if (items.length >= MAX_URL_IMPORT_ITEMS) {
            return { items, invalid, duplicates, exceededLimit: true };
        }
        items.push({
            id: `url-${items.length + 1}`,
            url: line,
            displayName: safeURLImportName(line),
        });
    }
    return { items, invalid, duplicates, exceededLimit: false };
}

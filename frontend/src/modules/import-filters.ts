/** Kinds of file the review can limit an import to. */
export type ImportFileKind = 'video' | 'image' | 'audio' | 'document' | 'archive' | 'other';

export interface ImportFilter {
    /** Empty = every kind. */
    kinds: ImportFileKind[];
    /** Largest file to queue in bytes; 0 = no limit. Files of unknown size pass. */
    maxBytes: number;
}

export const NO_IMPORT_FILTER: ImportFilter = { kinds: [], maxBytes: 0 };

export function importFilterActive(filter: ImportFilter): boolean {
    return filter.kinds.length > 0 || filter.maxBytes > 0;
}

const EXTENSIONS: Record<Exclude<ImportFileKind, 'other'>, readonly string[]> = {
    video: ['mp4', 'm4v', 'mkv', 'webm', 'mov', 'avi', 'wmv', 'flv', 'mpg', 'mpeg', 'ts', 'ogv', '3gp'],
    image: ['jpg', 'jpeg', 'png', 'gif', 'webp', 'bmp', 'tif', 'tiff', 'heic', 'heif', 'avif', 'svg'],
    audio: ['mp3', 'm4a', 'aac', 'flac', 'wav', 'ogg', 'oga', 'opus', 'wma', 'aiff'],
    document: ['pdf', 'epub', 'mobi', 'djvu', 'txt', 'md', 'doc', 'docx', 'odt', 'rtf', 'xls', 'xlsx', 'ods', 'csv', 'ppt', 'pptx', 'odp', 'html', 'htm', 'xml', 'json'],
    archive: ['zip', '7z', 'rar', 'tar', 'gz', 'tgz', 'bz2', 'xz', 'iso', 'dmg'],
};

/** Classifies a file by MIME type first, then by extension. */
export function importFileKind(name: string, contentType = '', mediaKind?: 'video' | 'image' | 'audio'): ImportFileKind {
    if (mediaKind) return mediaKind;
    const type = contentType.toLowerCase().split(';')[0].trim();
    if (type.startsWith('video/')) return 'video';
    if (type.startsWith('image/')) return 'image';
    if (type.startsWith('audio/')) return 'audio';
    if (type === 'application/pdf' || type.startsWith('text/')) return 'document';
    if (type === 'application/zip' || type === 'application/x-7z-compressed' || type === 'application/vnd.rar' || type === 'application/gzip') return 'archive';
    const dot = name.lastIndexOf('.');
    const extension = dot >= 0 ? name.slice(dot + 1).toLowerCase() : '';
    for (const kind of Object.keys(EXTENSIONS) as Exclude<ImportFileKind, 'other'>[]) {
        if (EXTENSIONS[kind].includes(extension)) return kind;
    }
    return 'other';
}

export interface ImportFilterSubject {
    name: string;
    contentType?: string;
    mediaKind?: 'video' | 'image' | 'audio';
    /** -1 when unknown. */
    size: number;
}

/** True when the file passes the filter. Unknown sizes are never filtered out by size. */
export function matchesImportFilter(subject: ImportFilterSubject, filter: ImportFilter): boolean {
    if (filter.maxBytes > 0 && subject.size > filter.maxBytes) return false;
    if (!filter.kinds.length) return true;
    return filter.kinds.includes(importFileKind(subject.name, subject.contentType, subject.mediaKind));
}

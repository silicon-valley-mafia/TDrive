let lastNativeFileDrop: { at: number; x: number; y: number } | null = null;

const NATIVE_FILE_DROP_MATCH_MS = 1000;
const NATIVE_FILE_DROP_COORDINATE_TOLERANCE = 24;

export function noteNativeFileDrop(x: number, y: number): void {
    if (!Number.isFinite(x) || !Number.isFinite(y)) return;
    lastNativeFileDrop = { at: Date.now(), x, y };
}

export function consumeNativeFileDropMatch(x: number, y: number): boolean {
    const last = lastNativeFileDrop;
    lastNativeFileDrop = null;
    if (!last || Date.now() - last.at > NATIVE_FILE_DROP_MATCH_MS) return false;
    return Math.abs(last.x - x) <= NATIVE_FILE_DROP_COORDINATE_TOLERANCE
        && Math.abs(last.y - y) <= NATIVE_FILE_DROP_COORDINATE_TOLERANCE;
}

export function resetNativeFileDropState(): void {
    lastNativeFileDrop = null;
}

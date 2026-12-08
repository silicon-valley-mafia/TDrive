type NativeFileDrop = { at: number; x: number; y: number };

const pendingNativeFileDrops: NativeFileDrop[] = [];
const NATIVE_FILE_DROP_MATCH_MS = 1000;
const NATIVE_FILE_DROP_COORDINATE_TOLERANCE = 24;
const MAX_PENDING_NATIVE_FILE_DROPS = 20;

function discardExpired(now: number): void {
    while (pendingNativeFileDrops.length > 0
        && now - pendingNativeFileDrops[0].at > NATIVE_FILE_DROP_MATCH_MS) {
        pendingNativeFileDrops.shift();
    }
}

export function noteNativeFileDrop(x: number, y: number): void {
    if (!Number.isFinite(x) || !Number.isFinite(y)) return;
    const now = Date.now();
    discardExpired(now);
    if (pendingNativeFileDrops.length >= MAX_PENDING_NATIVE_FILE_DROPS) {
        pendingNativeFileDrops.shift();
    }
    pendingNativeFileDrops.push({ at: now, x, y });
}

export function consumeNativeFileDropMatch(x: number, y: number): boolean {
    const now = Date.now();
    discardExpired(now);
    const index = pendingNativeFileDrops.findIndex((drop) =>
        Math.abs(drop.x - x) <= NATIVE_FILE_DROP_COORDINATE_TOLERANCE
        && Math.abs(drop.y - y) <= NATIVE_FILE_DROP_COORDINATE_TOLERANCE
    );
    if (index >= 0) {
        pendingNativeFileDrops.splice(index, 1);
        return true;
    }
    // Preserve the previous one-shot behavior for an unmatched fallback event:
    // it consumes the oldest native notification instead of letting it suppress
    // a later, unrelated browser drop at a coincidentally similar position.
    if (pendingNativeFileDrops.length > 0) pendingNativeFileDrops.shift();
    return false;
}

export function resetNativeFileDropState(): void {
    pendingNativeFileDrops.length = 0;
}

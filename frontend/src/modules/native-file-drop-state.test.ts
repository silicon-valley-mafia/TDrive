import { afterEach, describe, expect, it, vi } from 'vitest';
import {
    consumeNativeFileDropMatch,
    noteNativeFileDrop,
    resetNativeFileDropState,
} from './native-file-drop-state';

describe('native file-drop precedence', () => {
    afterEach(() => resetNativeFileDropState());

    it('uses a matching Wails native path drop in preference to browser bytes', () => {
        noteNativeFileDrop(240, 180);
        expect(consumeNativeFileDropMatch(240, 180)).toBe(true);
        expect(consumeNativeFileDropMatch(240, 180)).toBe(false);
    });

    it('preserves another native notification when a browser drop does not match its coordinates', () => {
        noteNativeFileDrop(240, 180);
        noteNativeFileDrop(520, 340);

        expect(consumeNativeFileDropMatch(400, 300)).toBe(false);
        expect(consumeNativeFileDropMatch(520, 340)).toBe(true);
        expect(consumeNativeFileDropMatch(240, 180)).toBe(true);
        expect(consumeNativeFileDropMatch(240, 180)).toBe(false);
    });

    it('matches multiple native notifications independently even when callbacks arrive out of order', () => {
        noteNativeFileDrop(240, 180);
        noteNativeFileDrop(520, 340);

        expect(consumeNativeFileDropMatch(520, 340)).toBe(true);
        expect(consumeNativeFileDropMatch(240, 180)).toBe(true);
        expect(consumeNativeFileDropMatch(240, 180)).toBe(false);
    });

    it('expires a native marker after the one-second correlation window', () => {
        noteNativeFileDrop(240, 180);
        const now = Date.now();
        const clock = vi.spyOn(Date, 'now').mockReturnValue(now + 1001);

        expect(consumeNativeFileDropMatch(240, 180)).toBe(false);

        clock.mockRestore();
    });

    it('bounds the pending native marker queue to 20 entries', () => {
        for (let index = 0; index < 21; index += 1) {
            noteNativeFileDrop(index * 100, 0);
        }

        expect(consumeNativeFileDropMatch(0, 0)).toBe(false);
        for (let index = 1; index < 21; index += 1) {
            expect(consumeNativeFileDropMatch(index * 100, 0)).toBe(true);
        }
    });

    it('does not match when there is no native path event', () => {
        expect(consumeNativeFileDropMatch(240, 180)).toBe(false);
    });
});

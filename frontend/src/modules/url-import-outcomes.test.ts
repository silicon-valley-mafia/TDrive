import { describe, expect, it } from 'vitest';
import type { UploadFailure } from '../types';
import { normalizeURLImportFailures } from './url-import-outcomes';

const failure = (overrides: Partial<UploadFailure> = {}): UploadFailure => ({
    index: 0,
    name: 'video.mp4',
    message: 'transfer stopped',
    code: 'not_sent',
    retryable: true,
    ...overrides,
});

describe('URL import failure outcomes', () => {
    it('records a canceled acquisition as canceled and not retryable', () => {
        expect(normalizeURLImportFailures([failure()], true)).toEqual([
            failure({ code: 'canceled', retryable: false }),
        ]);
    });

    it('preserves ambiguous upload outcomes when cancellation occurs', () => {
        const unresolved = failure({ code: 'outcome_unknown', retryable: false });
        expect(normalizeURLImportFailures([unresolved], true)).toEqual([unresolved]);
    });

    it('keeps ordinary not-sent failures retryable when the operation was not canceled', () => {
        const notSent = failure();
        expect(normalizeURLImportFailures([notSent], false)).toEqual([notSent]);
    });
});

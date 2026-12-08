import type { UploadFailure } from '../types';

/**
 * A cancelled URL acquisition is known not to have reached the uploader.
 * The backend's generic pre-send classifier calls that `not_sent`; present it
 * as a cancellation and remove its retry affordance when the whole operation
 * was user-cancelled.
 *
 * Keep `outcome_unknown` and other upload-stage results unchanged: cancellation
 * does not prove Telegram failed to accept a send.
 */
export function normalizeURLImportFailures(
    failures: readonly UploadFailure[],
    operationCanceled: boolean,
): UploadFailure[] {
    return failures.map((failure) => (
        operationCanceled && failure.code === 'not_sent'
            ? { ...failure, code: 'canceled', retryable: false }
            : failure
    ));
}

import { createModalController } from './modal-store';
import type { ImportRetryFile, UploadFailure } from '../../types';
import { writable } from 'svelte/store';

/** One file of an Android folder import, by the document id the bridge copies it from. */
export interface AndroidRetryFile {
    id: string;
    rel: string;
    size: number;
}

/** What an Android folder retry needs to copy the same files into the same folders. Session only. */
export interface AndroidRetrySource {
    /** The picked tree these ids belong to; a later pick invalidates them. */
    tree: number;
    root: string;
    /** Parallel to paths. */
    files: AndroidRetryFile[];
    folderIds: ReadonlyMap<string, string>;
}

export interface FailedUploadsPayload {
    paths: string[];
    /** Original sources and per-file destinations for an import retry. Session only. */
    importFiles?: ImportRetryFile[];
    android?: AndroidRetrySource;
    importInterruption?: string;
    failures: UploadFailure[];
    parentId: string;
    encrypt: boolean;
    driveId: number | null;
    driveTitle: string;
    destination?: string;
    /** The session batch this report came from, so its detail page owns the review. */
    activityId?: string;
}

export const failedUploadsModal = createModalController<FailedUploadsPayload>();

/**
 * A send whose receipt was lost: Telegram may already have the file, so it is
 * only uploaded again when the reader asks for it, knowing it can duplicate.
 */
export function isUnconfirmedUploadFailure(failure: UploadFailure): boolean {
    return !failure.retryable && failure.code === 'outcome_unknown';
}

// Session-only sources and actions must never enter persisted notification history.
export const failedUploadReports = writable<FailedUploadsPayload[]>([]);

// Same bound as the import retries kept for Activity.
export const MAX_FAILED_UPLOAD_REPORTS = 20;
const retriedReports = new WeakSet<FailedUploadsPayload>();

/** Reports whose retry already started are the first to go when the list is full. */
export function setFailedUploadReportRetried(payload: FailedUploadsPayload, retried: boolean): void {
    if (retried) retriedReports.add(payload);
    else retriedReports.delete(payload);
}

export function rememberFailedUploadReport(payload: FailedUploadsPayload): void {
    failedUploadReports.update((reports) => {
        const next = [payload, ...reports];
        while (next.length > MAX_FAILED_UPLOAD_REPORTS) {
            let evict = next.length - 1;
            for (let index = next.length - 1; index > 0; index -= 1) {
                if (retriedReports.has(next[index])) { evict = index; break; }
            }
            next.splice(evict, 1);
        }
        return next;
    });
}

export function dismissFailedUploadReport(payload: FailedUploadsPayload): void {
    failedUploadReports.update((reports) => reports.filter((report) => report !== payload));
}

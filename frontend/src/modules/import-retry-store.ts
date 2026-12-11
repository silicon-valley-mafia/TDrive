import { writable, type Readable } from 'svelte/store';

/**
 * Activity ids of finished URL / Internet Archive imports whose failed links
 * can be queued again. Kept apart from the transfer module so Activity can
 * show the button without importing (or mocking) the whole upload pipeline.
 */
const retryable = writable<readonly string[]>([]);
export const retryableImports: Readable<readonly string[]> = { subscribe: retryable.subscribe };

let handler: ((activityId: string) => boolean) | null = null;

export function setRetryableImports(ids: readonly string[]): void {
    retryable.set([...ids]);
}

export function setImportRetryHandler(next: (activityId: string) => boolean): void {
    handler = next;
}

/** Queues the failed links of one import again; false when nothing was queued. */
export function retryImport(activityId: string): boolean {
    return handler ? handler(activityId) : false;
}

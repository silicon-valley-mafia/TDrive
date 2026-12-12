/**
 * Screenshot tour of the pages and dialogs added by the cache-location and
 * URL-import work (silicon-valley-mafia/TDrive#4). Not a contract test: every
 * journey saves its screenshots even when a later step fails.
 */
import type { Locator, Page } from '@playwright/test';
import { bootTDrive, byFirstArg, resolves, test } from './wails-mock';
import { openSettingsSection } from './settings-helpers';

const OUT = 'pr4-screenshots';
test.setTimeout(60_000);

async function shot(page: Page, name: string, target?: Locator): Promise<void> {
    await page.waitForTimeout(400);
    try {
        if (target && await target.isVisible()) {
            await target.screenshot({ path: `${OUT}/${name}.png`, animations: 'disabled' });
            await page.screenshot({ path: `${OUT}/${name}-full-window.png`, animations: 'disabled' });
            return;
        }
    } catch { /* fall through to a window screenshot */ }
    await page.screenshot({ path: `${OUT}/${name}.png`, animations: 'disabled' });
}

async function step(page: Page, name: string, action: () => Promise<void>): Promise<void> {
    try {
        await action();
    } catch (error) {
        console.log(`[pr4-screenshots] ${name} step failed: ${String(error)}`);
        await page.screenshot({ path: `${OUT}/${name}-step-failed.png` }).catch(() => undefined);
        throw error;
    }
}

const READY = 'https://files.example/report.pdf';
const CLOUD = 'https://drive.google.com/file/d/1AbCdEfGhIjKlMnOp/view?usp=sharing';
const BLOCKED = 'http://169.254.169.254/latest/meta-data';
const NO_SPACE = 'https://files.example/huge.iso';
const POST = 'https://t.me/durov/42';
const LIST = 'https://www.youtube.com/playlist?list=PLabcdef';
const ARCHIVE_ITEM = 'https://archive.org/details/lectures';
const ARCHIVE_COLLECTION = 'https://archive.org/details/talks';

const urlImportBase = {
    BeginURLImportPreflight: resolves('review-1'),
    EndURLImportPreflight: resolves(null),
    BeginURLImportBatch: resolves('batch-1'),
    BeginURLImportBatchFor: resolves('batch-1'),
    EndURLImportBatch: resolves(null),
    PrefetchURLImport: resolves(null),
    ImportURLToDriveFS: resolves({ result: { ok: true }, files: [], failures: [] }),
    ImportURLWithOptions: resolves({ result: { ok: true }, files: [], failures: [] }),
};

async function openURLDialog(page: Page): Promise<Locator> {
    await page.locator('#upload-btn').click();
    await page.locator('#upload-menu-url').click();
    const dialog = page.getByRole('dialog', { name: 'Import from URL' });
    await dialog.waitFor();
    return dialog;
}

function archiveEntry(path: string, size: number, group = 'original') {
    return { path, display_path: path, size, format: 'File', md5: '', group, warnings: [] };
}

const itemArchive = {
    identifier: 'lectures', kind: 'item', title: 'Lectures', manifest_version: 'v1',
    entries: [
        archiveEntry('Documents/book.pdf', 10_485_760),
        archiveEntry('Documents/notes/ch1.pdf', 524_288),
        archiveEntry('Documents/notes/ch2.pdf', 612_000),
        archiveEntry('Media/lecture-01.mp4', 734_003_200),
        archiveEntry('Media/lecture-02.mp4', 698_351_616),
        archiveEntry('Media/lecture-01.ogv', 400_000_000, 'derivative'),
        archiveEntry('lectures_meta.xml', 2048, 'metadata'),
    ],
    members: [], total_members: 0, truncated: false, preselect: '', rejected: 0, warnings: [],
};

test('01 upload menu: Import from URL entry', async ({ page }) => {
    await bootTDrive(page, urlImportBase);
    await step(page, '01-upload-menu', async () => {
        await page.locator('#upload-btn').click();
        await page.locator('#upload-menu-url').waitFor();
    });
    await shot(page, '01-upload-menu-import-from-url');
});

test('02 URL import dialog: empty', async ({ page }) => {
    await bootTDrive(page, { ...urlImportBase, ResolveURLImports: resolves([]) });
    const dialog = await openURLDialog(page);
    await shot(page, '02-url-import-dialog-empty', dialog);
});

test('03 URL import review: valid, cloud, blocked and no-space rows', async ({ page }) => {
    await bootTDrive(page, {
        ...urlImportBase,
        ResolveURLImports: resolves([
            { url: READY, state: 'valid', name: 'report.pdf', content_type: 'application/pdf', size: 2048 },
            { url: CLOUD, state: 'valid', name: 'slides.pptx', content_type: 'application/vnd.ms-powerpoint', size: 4096, provider: 'Google Drive' },
            { url: BLOCKED, state: 'unsafe', name: '', content_type: '', size: -1 },
            {
                url: NO_SPACE, state: 'no-space', name: 'huge.iso', content_type: 'application/octet-stream', size: 5368709120, insufficient_space: true,
                message: 'Needs 5.0 GiB, but only 1.0 GiB can be used in the cache folder (1 GiB is kept free). Free up space or move the cache folder in Settings.',
            },
        ]),
    });
    const dialog = await openURLDialog(page);
    await step(page, '03-review', async () => {
        await dialog.getByLabel('File URLs').fill([READY, CLOUD, BLOCKED, NO_SPACE].join('\n'));
        await dialog.locator('[data-state="no-space"]').waitFor();
    });
    await shot(page, '03-url-import-review-mixed-results', dialog);
    await step(page, '03-review-ready', async () => {
        await dialog.getByLabel('File URLs').fill([READY, CLOUD].join('\n'));
        await page.waitForTimeout(800);
    });
    await shot(page, '04-url-import-review-ready-to-queue', dialog);
});

test('05 URL import review: public Telegram post', async ({ page }) => {
    await bootTDrive(page, {
        ...urlImportBase,
        ResolveURLImports: resolves([{
            url: POST, state: 'telegram', name: 'lecture.mp4', content_type: 'video/mp4', size: 1048576, platform: 'Telegram',
            message: 'Copied inside Telegram from Durov into My Drive; nothing is re-uploaded.',
        }]),
    });
    const dialog = await openURLDialog(page);
    await step(page, '05-telegram', async () => {
        await dialog.getByLabel('File URLs').fill(POST);
        await dialog.locator('[data-state="telegram"]').waitFor();
    });
    await shot(page, '05-url-import-telegram-post', dialog);
});

test('06 URL import review: YouTube playlist', async ({ page }) => {
    const entry = (n: number) => ({ url: `https://www.youtube.com/watch?v=${`v${n}`.padEnd(11, 'x')}`, title: `Video ${n}`, duration_seconds: 60 * n });
    await bootTDrive(page, {
        ...urlImportBase,
        ResolveURLImports: resolves([{
            url: LIST, state: 'playlist', name: 'Course', content_type: '', size: -1, platform: 'YouTube',
            playlist: { title: 'Course', entries: Array.from({ length: 50 }, (_, i) => entry(i + 1)), total: 70, truncated: true, start: 1, next_start: 51 },
        }]),
        ListURLImportPlaylistPage: resolves({ title: 'Course', entries: Array.from({ length: 20 }, (_, i) => entry(i + 51)), total: 70, truncated: false, start: 51, next_start: 0 }),
    });
    const dialog = await openURLDialog(page);
    await step(page, '06-playlist', async () => {
        await dialog.getByLabel('File URLs').fill(LIST);
        await dialog.getByRole('list', { name: /^Videos in/ }).waitFor();
    });
    await shot(page, '06-url-import-youtube-playlist', dialog);
});

test('07 Internet Archive item review and file picker', async ({ page }) => {
    await bootTDrive(page, {
        ...urlImportBase,
        ResolveURLImports: resolves([{ url: ARCHIVE_ITEM, name: 'Lectures', content_type: '', size: -1, state: 'archive', platform: 'archive', archive: itemArchive }]),
    });
    const dialog = await openURLDialog(page);
    await step(page, '07-archive', async () => {
        await dialog.getByLabel('File URLs').fill(ARCHIVE_ITEM);
        await dialog.locator('[data-state="archive"]').waitFor();
    });
    await shot(page, '07-url-import-internet-archive-item', dialog);
    await step(page, '08-archive-picker', async () => {
        await page.getByRole('button', { name: /Choose files/ }).first().click();
        await page.getByText('Select entire item').waitFor();
    });
    await shot(page, '08-archive-import-picker-files');
});

test('09 Internet Archive collection picker', async ({ page }) => {
    const members = Array.from({ length: 12 }, (_, i) => ({ identifier: `talk${i + 1}`, title: `Talk ${i + 1}`, size: 104_857_600 * (i + 1), media_type: 'movies' }));
    await bootTDrive(page, {
        ...urlImportBase,
        ResolveURLImports: resolves([{
            url: ARCHIVE_COLLECTION, name: 'Talks', content_type: '', size: -1, state: 'archive', platform: 'archive',
            archive: { ...itemArchive, identifier: 'talks', kind: 'collection', title: 'Talks', entries: [], members, total_members: 340, truncated: true },
        }]),
        ResolveArchiveItem: resolves({ ...itemArchive, identifier: 'talk1', title: 'Talk 1', entries: [archiveEntry('talk.mp4', 104_857_600)] }),
    });
    const dialog = await openURLDialog(page);
    await step(page, '09-collection', async () => {
        await dialog.getByLabel('File URLs').fill(ARCHIVE_COLLECTION);
        await dialog.getByText('Collection of 340 items', { exact: false }).waitFor();
    });
    await shot(page, '09-url-import-internet-archive-collection', dialog);
    await step(page, '10-collection-picker', async () => {
        await page.getByRole('button', { name: /Choose items/ }).first().click();
        await page.getByText('Showing', { exact: false }).first().waitFor();
    });
    await shot(page, '10-archive-import-picker-collection');
});

test('11 Import destination picker', async ({ page }) => {
    await page.addInitScript(() => {
        localStorage.setItem('tdrive.import-choose-destination.v1', 'ask');
    });
    await bootTDrive(page, {
        ...urlImportBase,
        ResolveURLImports: resolves([{ url: READY, state: 'valid', name: 'report.pdf', content_type: 'application/pdf', size: 2048 }]),
        GetFolderContents: byFirstArg({
            '': resolves({ folders: [
                { id: 'projects', name: 'Projects', parent_id: '' },
                { id: 'inbox', name: 'Inbox', parent_id: '' },
                { id: 'photos', name: 'Photos', parent_id: '' },
            ], files: [] }),
            projects: resolves({ folders: [
                { id: 'y2025', name: '2025', parent_id: 'projects' },
                { id: 'y2026', name: '2026', parent_id: 'projects' },
            ], files: [] }),
        }, resolves({ folders: [], files: [] })),
    });
    const dialog = await openURLDialog(page);
    await step(page, '11-destination', async () => {
        await dialog.getByLabel('File URLs').fill(READY);
        await page.locator('#url-import-destination').waitFor();
    });
    await shot(page, '11-url-import-save-to-destination', dialog);
    await step(page, '12-destination-picker', async () => {
        await page.locator('#url-import-destination-change').click();
        await page.locator('#import-destination-crumbs').waitFor();
        const projects = page.getByRole('button', { name: 'Projects' });
        if (await projects.count()) await projects.first().click();
        await page.waitForTimeout(500);
    });
    await shot(page, '12-import-destination-picker');
});

const memoryLimit = {
    preference: { mode: 'auto', custom_mib: 0 },
    physical_mib: 8192, effective_mib: 819, max_mib: 1228, minimum_custom_mib: 128,
    mobile: false, ram_known: true, reason: 'Auto: 819 MiB of 8192 MiB physical RAM',
};

test('13 Settings > Storage: cache location, cache storage panel', async ({ page }) => {
    await bootTDrive(page, {
        GetCacheLocation: resolves({ directory: '/mnt/fast-cache/TDrive', base: '/mnt/fast-cache' }),
        GetCacheLocationStartupIssue: resolves(''),
        GetMemoryLimit: resolves(memoryLimit),
        SelectCacheLocation: resolves({ directory: '/mnt/new-cache/TDrive', base: '/mnt/new-cache' }),
        UseDefaultCacheLocation: resolves(undefined),
        OpenCacheLocation: resolves(undefined),
    });
    const settings = await openSettingsSection(page, 'Storage');
    await step(page, '13-storage', async () => {
        await settings.locator('#settings-cache-location-path').waitFor();
    });
    await shot(page, '13-settings-storage-top', settings);
    for (let index = 1; index <= 6; index += 1) {
        const moved = await page.evaluate((idx) => {
            const dialog = document.querySelector('#settings-modal [role="dialog"]');
            if (!dialog) return false;
            const candidates = [...dialog.querySelectorAll<HTMLElement>('*')].filter((node) => node.scrollHeight > node.clientHeight + 20 && getComputedStyle(node).overflowY !== 'visible');
            const target = candidates.sort((a, b) => b.scrollHeight - a.scrollHeight)[0];
            if (!target) return false;
            const before = target.scrollTop;
            target.scrollTop = Math.min(target.scrollHeight, target.clientHeight * 0.85 * idx);
            return target.scrollTop !== before;
        }, index);
        if (!moved) break;
        await shot(page, `14-settings-storage-scroll-${index}`, settings);
    }
    await step(page, '15-change-location', async () => {
        await page.evaluate(() => document.querySelector('#settings-cache-location-change')?.scrollIntoView({ block: 'center' }));
        await settings.locator('#settings-cache-location-change').click();
        await settings.locator('#settings-cache-location-status').waitFor();
    });
    await shot(page, '15-settings-cache-location-changed-restart-needed', settings);
});

test('16 Settings > Storage: cache health check', async ({ page }) => {
    await bootTDrive(page, { GetMemoryLimit: resolves(memoryLimit) });
    const settings = await openSettingsSection(page, 'Storage');
    await step(page, '16-health', async () => {
        await settings.locator('#settings-cache-usage-total').waitFor();
        await page.evaluate(() => document.querySelector('#settings-cache-health-run')?.scrollIntoView({ block: 'center' }));
        await settings.locator('#settings-cache-health-run').click();
        await settings.locator('#settings-cache-health').waitFor();
        await page.evaluate(() => document.querySelector('#settings-cache-usage-total')?.scrollIntoView({ block: 'start' }));
    });
    await shot(page, '16-settings-cache-usage-and-health', settings);
});

test('17 Startup notice: cache folder unavailable', async ({ page }) => {
    await bootTDrive(page, {
        GetCacheLocationStartupIssue: resolves('Cache folder /mnt/fast-cache/TDrive is unavailable: volume marker missing (drive not mounted?)'),
        SelectCacheLocation: resolves({ directory: '/mnt/new-cache/TDrive', base: '/mnt/new-cache' }),
        UseDefaultCacheLocation: resolves(undefined),
    });
    await step(page, '17-notice', async () => {
        await page.locator('.cache-location-notice').waitFor();
    });
    await shot(page, '17-startup-cache-folder-unavailable-notice');
    await shot(page, '17b-startup-cache-folder-unavailable-notice-closeup', page.locator('.cache-location-notice'));
});

test('08b Internet Archive file picker in a tall window', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 1400 });
    await bootTDrive(page, {
        ...urlImportBase,
        ResolveURLImports: resolves([{ url: ARCHIVE_ITEM, name: 'Lectures', content_type: '', size: -1, state: 'archive', platform: 'archive', archive: itemArchive }]),
    });
    const dialog = await openURLDialog(page);
    await step(page, '08b-archive-picker-tall', async () => {
        await dialog.getByLabel('File URLs').fill(ARCHIVE_ITEM);
        await dialog.locator('[data-state="archive"]').waitFor();
        await page.getByRole('button', { name: /Choose files/ }).first().click();
        await page.getByText('Select entire item').waitFor();
    });
    await shot(page, '08b-archive-import-picker-files-tall-window');
});

test('10b Internet Archive collection picker in a tall window', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 1400 });
    const members = Array.from({ length: 12 }, (_, i) => ({ identifier: `talk${i + 1}`, title: `Talk ${i + 1}`, size: 104_857_600 * (i + 1), media_type: 'movies' }));
    await bootTDrive(page, {
        ...urlImportBase,
        ResolveURLImports: resolves([{
            url: ARCHIVE_COLLECTION, name: 'Talks', content_type: '', size: -1, state: 'archive', platform: 'archive',
            archive: { ...itemArchive, identifier: 'talks', kind: 'collection', title: 'Talks', entries: [], members, total_members: 340, truncated: true },
        }]),
        ResolveArchiveItem: resolves({ ...itemArchive, identifier: 'talk1', title: 'Talk 1', entries: [archiveEntry('talk.mp4', 104_857_600)] }),
    });
    const dialog = await openURLDialog(page);
    await step(page, '10b-collection-picker-tall', async () => {
        await dialog.getByLabel('File URLs').fill(ARCHIVE_COLLECTION);
        await dialog.getByText('Collection of 340 items', { exact: false }).waitFor();
        await page.getByRole('button', { name: /Choose items/ }).first().click();
        await page.getByText('Showing', { exact: false }).first().waitFor();
    });
    await shot(page, '10b-archive-import-picker-collection-tall-window');
});

test('18 Settings > Account: import options', async ({ page }) => {
    await bootTDrive(page);
    const settings = await openSettingsSection(page, 'Account');
    await shot(page, '18-settings-account-top', settings);
    for (let index = 1; index <= 8; index += 1) {
        const moved = await page.evaluate((idx) => {
            const dialog = document.querySelector('#settings-modal [role="dialog"]');
            if (!dialog) return false;
            const candidates = [...dialog.querySelectorAll<HTMLElement>('*')].filter((node) => node.scrollHeight > node.clientHeight + 20 && getComputedStyle(node).overflowY !== 'visible');
            const target = candidates.sort((a, b) => b.scrollHeight - a.scrollHeight)[0];
            if (!target) return false;
            const before = target.scrollTop;
            target.scrollTop = Math.min(target.scrollHeight, target.clientHeight * 0.85 * idx);
            return target.scrollTop !== before;
        }, index);
        if (!moved) break;
        await shot(page, `18-settings-account-import-options-scroll-${index}`, settings);
    }
});

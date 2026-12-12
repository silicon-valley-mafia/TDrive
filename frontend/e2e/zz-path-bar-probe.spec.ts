import { bootTDrive, byFirstArg, expect, resolves, test } from './wails-mock';

const plan = { name: 'Plan.pdf', size: 1, msg_id: 41, parent_id: 'q4', upload_time: 1, uploader_id: 7, encrypted: false, plaintext_size: 0 };

function reportsDrive() {
    return {
        GetFolderContents: byFirstArg({
            '': resolves({ folders: [{ id: 'reports', name: 'Reports', parent_id: '' }], files: [] }),
            reports: resolves({ folders: [{ id: 'q4', name: 'Q4', parent_id: 'reports' }], files: [] }),
            q4: resolves({ folders: [], files: [plan] }),
        }, resolves({ folders: [], files: [] })),
    };
}

const describe = () => {
    const a = document.activeElement as HTMLElement | null;
    const vis = [...document.querySelectorAll<HTMLElement>('[role="menu"], [role="dialog"], [role="alertdialog"]')]
        .filter((el) => el.getClientRects().length > 0 && getComputedStyle(el).visibility !== 'hidden')
        .map((el) => `${el.getAttribute('role')}#${el.id || el.getAttribute('aria-label') || el.className}`);
    return `active=${a ? `${a.tagName}#${a.id}.${String(a.className).slice(0, 40)}` : 'null'} overlays=[${vis.join(',')}]`;
};

test('TEMP probe: repeated Ctrl/Cmd+L after typed navigation', async ({ page }) => {
    test.setTimeout(120_000);
    const report: string[] = [];
    for (let i = 0; i < 15; i++) {
        await bootTDrive(page, reportsDrive());
        await expect(page.getByRole('row', { name: 'Folder: Reports' })).toBeVisible();
        const apple = await page.evaluate(() => /Mac|iPhone|iPad|iPod/i.test(navigator.platform));
        const key = apple ? 'Meta+l' : 'Control+l';
        const field = page.getByRole('textbox', { name: 'Folder path' });
        await page.keyboard.press(key);
        await expect(field).toBeFocused();
        await field.fill('/reports/q4/');
        await field.press('Enter');
        await expect(field).toHaveCount(0);
        await expect(page.getByRole('row', { name: 'File: Plan.pdf' })).toBeVisible();
        const before = await page.evaluate(describe);
        await page.keyboard.press(key);
        const opened = await field.waitFor({ state: 'attached', timeout: 1500 }).then(() => true, () => false);
        const after = await page.evaluate(describe);
        // Field opened, then closed again?
        await page.waitForTimeout(300);
        const still = await field.count();
        if (!opened || !still) report.push(`#${i} opened=${opened} stillOpen=${still} BEFORE ${before} AFTER ${after}`);
    }
    throw new Error(`TEMP-PATHBAR drops=${report.length}/15 ${report.join(' | ')}`);
});

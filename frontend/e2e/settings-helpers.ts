import type { Locator, Page } from '@playwright/test';

/**
 * Opens the desktop Settings window on a section, the way a reader does. When
 * Settings is already open (a dialog it raised has just closed over it), it
 * moves to the section instead: the account menu sits behind the window.
 */
export async function openSettingsSection(page: Page, section: string): Promise<Locator> {
    // Use stable IDs rather than translated accessible names so this helper
    // remains usable after the workspace language changes.
    const settings = page.locator('#settings-modal [role="dialog"]');
    if (!(await settings.isVisible())) {
        await page.locator('#profile-trigger').click();
        await page.locator('#profile-menu-settings').click();
    }
    const sectionId = section === 'Photo backup' ? 'backup' : section.toLowerCase();
    await settings.locator(`#settings-nav-${sectionId}`).click();
    return settings;
}

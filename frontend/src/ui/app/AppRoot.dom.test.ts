import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import AppRoot from './AppRoot.svelte';
import { showStartupView, type AppLifecycle } from './app-store';
import { desktopCopyFor } from '../i18n/desktop-copy';
import { setLocalePreference } from '../i18n/locale-store';

const cacheLocationMocks = vi.hoisted(() => ({
    isMobilePlatform: vi.fn(() => false),
    getCacheLocationStartupIssue: vi.fn(),
    selectCacheLocation: vi.fn(),
    useDefaultCacheLocation: vi.fn(),
}));

vi.mock('../../api', async (importOriginal) => ({
    ...(await importOriginal<typeof import('../../api')>()),
    isMobilePlatform: cacheLocationMocks.isMobilePlatform,
    getCacheLocationStartupIssue: cacheLocationMocks.getCacheLocationStartupIssue,
    selectCacheLocation: cacheLocationMocks.selectCacheLocation,
    useDefaultCacheLocation: cacheLocationMocks.useDefaultCacheLocation,
}));

let host: HTMLElement;
let app: Record<string, unknown> | null = null;

function mountRoot(lifecycle: AppLifecycle): void {
    app = mount(AppRoot, { target: host, props: { lifecycle } });
    flushSync();
}

beforeEach(() => {
    cacheLocationMocks.getCacheLocationStartupIssue.mockReset();
    cacheLocationMocks.selectCacheLocation.mockReset();
    cacheLocationMocks.useDefaultCacheLocation.mockReset();
    cacheLocationMocks.isMobilePlatform.mockReturnValue(false);
    showStartupView();
    setLocalePreference('en');
    host = document.createElement('div');
    document.body.appendChild(host);
});

afterEach(async () => {
    if (app) await unmount(app);
    app = null;
    host.remove();
    showStartupView();
    setLocalePreference('system');
    vi.restoreAllMocks();
});

describe('persistent application root', () => {
    it('starts once and owns lifecycle cleanup when the root is destroyed', async () => {
        const lifecycle: AppLifecycle = {
            start: vi.fn(() => new Promise<void>(() => undefined)),
            stop: vi.fn(),
        };

        mountRoot(lifecycle);
        expect(lifecycle.start).toHaveBeenCalledOnce();
        expect(host.textContent).toContain('Starting TDrive');

        if (app) await unmount(app);
        app = null;
        expect(lifecycle.stop).toHaveBeenCalledOnce();
    });

    it('normalizes a boot failure into the fatal root view and cleans up once', async () => {
        const lifecycle: AppLifecycle = {
            start: vi.fn(async () => { throw new Error('native bridge failed'); }),
            stop: vi.fn(),
        };
        vi.spyOn(console, 'error').mockImplementation(() => undefined);

        mountRoot(lifecycle);
        await vi.waitFor(() => {
            expect(host.textContent).toContain('TDrive could not start');
            expect(host.textContent).toContain('Reload TDrive');
        });
        expect(lifecycle.stop).toHaveBeenCalledOnce();

        if (app) await unmount(app);
        app = null;
        expect(lifecycle.stop).toHaveBeenCalledOnce();
    });

    it('shows cache recovery actions after startup when the selected folder is unavailable', async () => {
        cacheLocationMocks.getCacheLocationStartupIssue.mockResolvedValue(
            'Cache folder /mnt/archive/TDrive is unavailable: device is missing',
        );
        cacheLocationMocks.selectCacheLocation.mockResolvedValue({
            base: '/mnt/recovered',
            directory: '/mnt/recovered/TDrive',
        });
        const lifecycle: AppLifecycle = { start: vi.fn(async () => undefined), stop: vi.fn() };

        mountRoot(lifecycle);
        await vi.waitFor(() => {
            expect(host.textContent).toContain('Cache folder unavailable');
            expect(host.textContent).toContain('The cache folder /mnt/archive/TDrive is unavailable.');
            expect(host.textContent).toContain('Choose again');
            expect(host.textContent).toContain('Use default location');
        });

        const choose = [...host.querySelectorAll('button')].find((button) =>
            button.textContent?.includes('Choose again'),
        );
        choose?.click();
        await vi.waitFor(() => expect(cacheLocationMocks.selectCacheLocation).toHaveBeenCalledOnce());
        await vi.waitFor(() => expect(host.textContent).toContain('Restart TDrive to use the selected cache location.'));
        expect(host.textContent).not.toContain('/mnt/archive/TDrive');
    });

    it('updates the unavailable cache notice when the desktop language changes', async () => {
        cacheLocationMocks.getCacheLocationStartupIssue.mockResolvedValue(
            'Cache folder /mnt/archive/TDrive is unavailable: device is missing',
        );
        const lifecycle: AppLifecycle = { start: vi.fn(async () => undefined), stop: vi.fn() };

        mountRoot(lifecycle);
        await vi.waitFor(() => expect(host.textContent).toContain('The cache folder /mnt/archive/TDrive is unavailable.'));

        setLocalePreference('hi');
        const translated = desktopCopyFor('hi')('The cache folder {folder} is unavailable.', { folder: '/mnt/archive/TDrive' });
        await vi.waitFor(() => expect(host.textContent).toContain(translated));
        const noticeLabels = [
            desktopCopyFor('hi')('Cache folder unavailable'),
            desktopCopyFor('hi')('Dismiss cache location notice'),
            desktopCopyFor('hi')('Details'),
            desktopCopyFor('hi')('Choose again'),
            desktopCopyFor('hi')('Use default location'),
            desktopCopyFor('hi')('Open Settings'),
        ];
        await vi.waitFor(() => {
            expect(host.textContent).toContain(noticeLabels[0]);
            expect(host.textContent).toContain(noticeLabels[2]);
            expect(host.textContent).toContain(noticeLabels[3]);
            expect(host.textContent).toContain(noticeLabels[4]);
            const notice = host.querySelector('.cache-location-notice');
            expect(notice).not.toBeNull();
            const dismiss = notice?.querySelector('.cache-location-notice-dismiss');
            expect(dismiss?.getAttribute('aria-label')).toBe(noticeLabels[1]);
            const openSettingsAction = [...(notice?.querySelectorAll('button') ?? [])].find((button) =>
                button.textContent?.trim() === noticeLabels[5],
            );
            expect(openSettingsAction).toBeDefined();
        });
    });
    it('offers the default-cache recovery action and confirms restart is required', async () => {
        cacheLocationMocks.getCacheLocationStartupIssue.mockResolvedValue(
            'Cache folder /mnt/archive/TDrive is unavailable: device is missing',
        );
        cacheLocationMocks.useDefaultCacheLocation.mockResolvedValue(undefined);
        const lifecycle: AppLifecycle = { start: vi.fn(async () => undefined), stop: vi.fn() };

        mountRoot(lifecycle);
        await vi.waitFor(() => expect(host.textContent).toContain('Use default location'));

        const useDefault = [...host.querySelectorAll('button')].find((button) =>
            button.textContent?.includes('Use default location'),
        );
        useDefault?.click();
        await vi.waitFor(() => expect(cacheLocationMocks.useDefaultCacheLocation).toHaveBeenCalledOnce());
        await vi.waitFor(() => expect(host.textContent).toContain('The default cache location will be used after TDrive restarts.'));
        expect(host.textContent).not.toContain('/mnt/archive/TDrive');
    });

    it('does not query or show desktop cache recovery UI on mobile', async () => {
        cacheLocationMocks.isMobilePlatform.mockReturnValue(true);
        cacheLocationMocks.getCacheLocationStartupIssue.mockResolvedValue(
            'Cache folder /mnt/archive/TDrive is unavailable: device is missing',
        );
        const lifecycle: AppLifecycle = { start: vi.fn(async () => undefined), stop: vi.fn() };

        mountRoot(lifecycle);
        await Promise.resolve();
        expect(cacheLocationMocks.getCacheLocationStartupIssue).not.toHaveBeenCalled();
        expect(host.textContent).not.toContain('Choose again');
    });

    it('allows dismissing an unavailable cache notice', async () => {
        cacheLocationMocks.getCacheLocationStartupIssue.mockResolvedValue(
            'Cache folder /mnt/archive/TDrive is unavailable: device is missing',
        );
        const lifecycle: AppLifecycle = { start: vi.fn(async () => undefined), stop: vi.fn() };

        mountRoot(lifecycle);
        await vi.waitFor(() => expect(host.textContent).toContain('The cache folder /mnt/archive/TDrive is unavailable.'));
        const dismiss = host.querySelector<HTMLButtonElement>('.cache-location-notice-dismiss');
        expect(dismiss).not.toBeNull();
        dismiss?.click();
        await vi.waitFor(() => expect(host.querySelector('.cache-location-notice')).toBeNull());
    });

    it('keeps the raw startup error behind Details and allows dismissing the notice in both states', async () => {
        cacheLocationMocks.getCacheLocationStartupIssue.mockResolvedValue(
            'Cache folder /mnt/archive/TDrive is unavailable: device is missing',
        );
        cacheLocationMocks.selectCacheLocation.mockResolvedValue({
            base: '/mnt/recovered',
            directory: '/mnt/recovered/TDrive',
        });
        const lifecycle: AppLifecycle = { start: vi.fn(async () => undefined), stop: vi.fn() };

        mountRoot(lifecycle);
        await vi.waitFor(() => expect(host.textContent).toContain('The cache folder /mnt/archive/TDrive is unavailable.'));
        const details = host.querySelector<HTMLDetailsElement>('.cache-location-notice-details');
        expect(details?.open).toBe(false);
        expect(details?.textContent).toContain('device is missing');

        const choose = [...host.querySelectorAll('button')].find((button) =>
            button.textContent?.includes('Choose again'),
        );
        choose?.click();
        await vi.waitFor(() => expect(host.textContent).toContain('Restart TDrive to use the selected cache location.'));

        const dismiss = host.querySelector<HTMLButtonElement>('.cache-location-notice-dismiss');
        dismiss?.click();
        await vi.waitFor(() => expect(host.querySelector('.cache-location-notice')).toBeNull());
    });


});

<script lang="ts">
    import { onMount } from 'svelte';
    import { formatAppErrorDiagnostic, toAppError } from '../../modules/errors';
    import { authScreenActions } from '../../modules/auth';
    import { getCacheLocationStartupIssue, isMobilePlatform, selectCacheLocation, useDefaultCacheLocation } from '../../api';
    import AppShell from '../AppShell.svelte';
    import MobileShell from '../mobile/MobileShell.svelte';
    import AuthScreens from '../auth/AuthScreens.svelte';
    import ErrorBoundary from '../errors/ErrorBoundary.svelte';
    import ErrorFallback from '../errors/ErrorFallback.svelte';
    import AppSkeleton from './AppSkeleton.svelte';
    import { appView, showFatalView, type AppLifecycle } from './app-store';
    import { desktopLocale, desktopText } from '../i18n/desktop-copy';
    import { localeDirection } from '../i18n/messages';
    import { openSettings } from '../settings/settings-store';
    import { notifyAppError } from '../../modules/notifications';
    interface Props {
        lifecycle: AppLifecycle;
    }

    let { lifecycle }: Props = $props();

    // Choose the shell the first time the view leaves startup and never flip
    // after: on iOS the platform is only known once the gateway hydrates, which
    // lands before the auth or dashboard view shows, so this reads true by then.
    // The cache latch is a plain memo, so desktop resolves synchronously with no
    // flash and mobile stays mobile for the session.
    let cacheLocationNotice = $state<{ kind: 'unavailable' | 'restart'; message: string } | null>(null);
    let cacheLocationActionBusy = $state(false);

    let frozenShell: 'mobile' | 'desktop' | null = null;
    const shell = $derived.by((): 'mobile' | 'desktop' | null => {
        if (frozenShell) return frozenShell;
        if ($appView.kind === 'startup') return null;
        frozenShell = isMobilePlatform() ? 'mobile' : 'desktop';
        return frozenShell;
    });

    onMount(() => {
        let mounted = true;
        let stopped = false;
        const stop = () => {
            if (stopped) return;
            stopped = true;
            lifecycle.stop();
        };

        void lifecycle.start().then(async () => {
            if (!mounted || isMobilePlatform()) return;
            try {
                const issue = await getCacheLocationStartupIssue();
                if (mounted && issue) cacheLocationNotice = { kind: 'unavailable', message: issue };
            } catch (cause) {
                if (mounted) notifyAppError(cause, { source: 'backend' });
            }
        }).catch((cause: unknown) => {
            if (!mounted) return;
            const error = toAppError(cause, { source: 'startup' });
            console.error(`Application startup failed\n${formatAppErrorDiagnostic(error)}`);
            stop();
            showFatalView(error);
        });

        return () => {
            mounted = false;
            stop();
        };
    });

    $effect(() => {
        const language = $desktopLocale;
        document.documentElement.lang = language;
        document.documentElement.dir = localeDirection(language);
    });

    async function chooseCacheAgain(): Promise<void> {
        if (cacheLocationActionBusy) return;
        cacheLocationActionBusy = true;
        try {
            const selected = await selectCacheLocation();
            if (!selected.base) return;
            cacheLocationNotice = {
                kind: 'restart',
                message: desktopText('Restart TDrive to use the selected cache location.'),
            };
        } catch (cause) {
            notifyAppError(cause, { source: 'backend' });
        } finally {
            cacheLocationActionBusy = false;
        }
    }

    async function useDefaultCache(): Promise<void> {
        if (cacheLocationActionBusy) return;
        cacheLocationActionBusy = true;
        try {
            await useDefaultCacheLocation();
            cacheLocationNotice = {
                kind: 'restart',
                message: desktopText('The default cache location will be used after TDrive restarts.'),
            };
        } catch (cause) {
            notifyAppError(cause, { source: 'backend' });
        } finally {
            cacheLocationActionBusy = false;
        }
    }

    function reload(): void {
        location.reload();
    }
</script>

{#if $appView.kind === 'startup'}
    <div class="app-state-screen app-state-startup">
        <AppSkeleton label="Starting TDrive" />
    </div>
{:else if $appView.kind === 'fatal'}
    <!-- The same screen the recoverable boundary shows, minus the recovery:
         startup latches after one attempt, so reloading is the only move left
         and offering anything else would be a dead button. -->
    <div class="app-state-screen app-state-fatal">
        <ErrorFallback
            error={$appView.error}
            onReload={reload}
            assurance="Nothing on Telegram has changed. Reload TDrive; if it keeps failing, the details below say where startup stopped."
        />
    </div>
{:else}
    <ErrorBoundary>
            <div
                id="auth-wrapper"
                lang="en"
                dir="ltr"
                hidden={$appView.kind !== 'auth'}
                aria-hidden={$appView.kind === 'auth' ? undefined : 'true'}
            >
                <AuthScreens {...authScreenActions} />
            </div>

            {#if shell === 'mobile'}
                <MobileShell dashboardVisible={$appView.kind === 'dashboard'} />
            {:else}
                <AppShell dashboardVisible={$appView.kind === 'dashboard'} />
            {/if}

            {#if $appView.kind === 'loading'}
                <div class="app-state-screen app-state-overlay">
                    <AppSkeleton label={$appView.message} compact />
                </div>
            {/if}
    </ErrorBoundary>
{/if}

{#if cacheLocationNotice}
    <section
        class="cache-location-notice"
        role={cacheLocationNotice.kind === 'unavailable' ? 'alert' : 'status'}
        aria-live={cacheLocationNotice.kind === 'unavailable' ? 'assertive' : 'polite'}
        aria-labelledby={cacheLocationNotice.kind === 'unavailable' ? 'cache-location-notice-title' : undefined}
    >
        {#if cacheLocationNotice.kind === 'unavailable'}
            <strong id="cache-location-notice-title">{desktopText('Cache folder unavailable')}</strong>
        {/if}
        <p>{cacheLocationNotice.message}</p>
        {#if cacheLocationNotice.kind === 'unavailable'}
            <div class="cache-location-notice-actions">
                <button type="button" disabled={cacheLocationActionBusy} onclick={() => void chooseCacheAgain()}>
                    {desktopText('Choose again')}
                </button>
                <button type="button" disabled={cacheLocationActionBusy} onclick={() => void useDefaultCache()}>
                    {desktopText('Use default location')}
                </button>
                <button type="button" onclick={() => openSettings('storage')}>
                    Open Settings
                </button>
            </div>
        {/if}
    </section>
{/if}

<style>
    #auth-wrapper[hidden] {
        display: none;
    }

    .app-state-screen {
        position: fixed;
        inset: 0;
        z-index: var(--z-app-state);
        display: grid;
        place-items: center;
        min-width: 0;
        min-height: 0;
        padding: var(--space-5);
        background: var(--bg-dark);
    }

    /* Always worn together with .app-state-screen, so it inherits that rung
       and only adds the scrim. */
    .app-state-overlay {
        background: var(--scrim);
        backdrop-filter: blur(4px);
    }

    .app-state-startup { padding: 0; }

    .app-state-fatal { padding: 0; display: block; overflow-y: auto; }

    .cache-location-notice {
        position: fixed;
        inset: auto 1rem 1rem auto;
        z-index: 1000;
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        justify-content: space-between;
        gap: 1rem;
        width: min(36rem, calc(100vw - 2rem));
        padding: 1rem;
        border: 1px solid var(--border, currentColor);
        border-radius: 0.75rem;
        background: var(--bg-panel, Canvas);
        color: var(--fg, CanvasText);
        box-shadow: 0 0.5rem 2rem rgb(0 0 0 / 18%);
    }

    .cache-location-notice p { min-width: 0; flex: 1 1 18rem; margin: 0; overflow-wrap: anywhere; }
    .cache-location-notice strong { flex-basis: 100%; }
    .cache-location-notice-actions { display: flex; flex-wrap: wrap; gap: 0.5rem; }
    .cache-location-notice-actions button { min-height: 2.75rem; padding: 0.5rem 0.8rem; }

</style>

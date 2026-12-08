<script lang="ts">
    import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
    import DownloadIcon from '@lucide/svelte/icons/download';
    import RotateCcwIcon from '@lucide/svelte/icons/rotate-ccw';
    import FolderIcon from '@lucide/svelte/icons/folder';
    import LogOutIcon from '@lucide/svelte/icons/log-out';
    import SettingsIcon from '@lucide/svelte/icons/settings';
    import { tick } from 'svelte';
    import { isMobilePlatform, selectCacheLocation, useDefaultCacheLocation } from '../../api';
    import { notify, notifyAppError } from '../../modules/notifications';
    import { isApplePlatform } from '../../utils';
    import { eventOccurredWithin } from '../event-path';
    import { desktopText } from '../i18n/desktop-copy';
    import { locale } from '../i18n/locale-store';
    import { translate } from '../i18n/messages';
    import { workspaceText } from '../i18n/workspace-messages';
    import { openSettings } from '../settings/settings-store';
    import { recoverThemeTransitionClick } from '../theme/theme-interaction';
    import { updateBadge, updatesPanelRequest } from '../updates/update-store';
    import Avatar from './Avatar.svelte';
    import { profileLoaded, profileUser } from './profile-store';

    interface Props {
        // Called when the menu opens, so the module can lazily fetch Me().
        onOpen: () => void;
        onLogout: () => void;
        // False on phones, which update through their app stores.
        updaterAvailable?: boolean;
    }

    let { onOpen, onLogout, updaterAvailable = true }: Props = $props();

    let open = $state(false);
    let triggerEl = $state<HTMLButtonElement | null>(null);
    let menuEl = $state<HTMLElement | null>(null);
    let cacheBusy = $state(false);

    const displayName = $derived(
        !$profileLoaded ? translate('loadingAccount', $locale) : $profileUser?.displayName || translate('telegramAccount', $locale),
    );
    const handle = $derived(($profileUser?.username || '').trim());
    const settingsShortcut = isApplePlatform() ? '⌘,' : 'Ctrl+,';

    // A request nonce (macOS "Check for Updates…", login-screen link) opens
    // Settings on its Updates section. Guarded so it only reacts to changes.
    let lastPanelRequest = 0;
    $effect(() => {
        if (!updaterAvailable) return;
        const nonce = $updatesPanelRequest;
        if (nonce === lastPanelRequest) return;
        lastPanelRequest = nonce;
        onOpen();
        closeMenu();
        openSettings('updates');
    });

    async function chooseCacheLocation(): Promise<void> {
        if (cacheBusy) return;
        cacheBusy = true;
        try {
            const selected = await selectCacheLocation();
            if (!selected.base) return;
            notify({
                level: 'success',
                title: desktopText('Restart needed'),
                body: desktopText('Saved to {path}', { path: selected.directory }),
            });
        } catch (error) {
            notifyAppError(error, { source: 'backend' });
        } finally {
            cacheBusy = false;
        }
    }

    async function resetCacheLocation(): Promise<void> {
        if (cacheBusy) return;
        cacheBusy = true;
        try {
            await useDefaultCacheLocation();
            notify({
                level: 'success',
                title: desktopText('Restart needed'),
                body: desktopText('The default cache location will be used after TDrive restarts.'),
            });
        } catch (error) {
            notifyAppError(error, { source: 'backend' });
        } finally {
            cacheBusy = false;
        }
    }

    function menuItems(): HTMLElement[] {
        if (!menuEl) return [];
        return Array.from(menuEl.querySelectorAll<HTMLElement>('[role="menuitem"]'))
            .filter((item) => !item.hidden && !item.hasAttribute('disabled'));
    }

    async function openMenu(): Promise<void> {
        open = true;
        onOpen();
        await tick();
        menuItems()[0]?.focus();
    }

    function closeMenu(returnFocus = false): void {
        open = false;
        if (returnFocus) triggerEl?.focus();
    }

    function toggleMenu(): void {
        if (open) closeMenu();
        else void openMenu();
    }

    function activate(action: () => void): void {
        closeMenu();
        action();
    }

    function onMenuKeydown(event: KeyboardEvent): void {
        if (!open) return;
        if (event.key === 'Escape') {
            event.preventDefault();
            event.stopPropagation();
            closeMenu(true);
            return;
        }
        if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return;

        const items = menuItems();
        if (!items.length) return;

        event.preventDefault();
        const current = document.activeElement as HTMLElement | null;
        const index = current ? items.indexOf(current) : -1;

        if (event.key === 'Home') {
            items[0].focus();
            return;
        }
        if (event.key === 'End') {
            items[items.length - 1].focus();
            return;
        }

        const direction = event.key === 'ArrowDown' ? 1 : -1;
        const next = index >= 0
            ? (index + direction + items.length) % items.length
            : direction > 0 ? 0 : items.length - 1;
        items[next].focus();
    }

    function onWindowKeydown(event: KeyboardEvent): void {
        if (event.key === 'Escape' && open) {
            closeMenu(true);
        }
    }

    function onDocumentClick(event: MouseEvent): void {
        if (!open) return;
        if (eventOccurredWithin(event, menuEl) || eventOccurredWithin(event, triggerEl)) return;
        if (recoverThemeTransitionClick(event, menuEl)
            || recoverThemeTransitionClick(event, triggerEl)) return;
        closeMenu();
    }
</script>

<svelte:window onkeydown={onWindowKeydown} />
<svelte:document onclickcapture={onDocumentClick} />

<button
    bind:this={triggerEl}
    id="profile-trigger"
    data-theme-hit-target
    class="profile-trigger"
    type="button"
    aria-haspopup="menu"
    aria-expanded={open ? 'true' : 'false'}
    aria-controls="profile-menu"
    title={translate('account', $locale)}
    lang={$locale}
    onclick={(event) => {
        event.stopPropagation();
        toggleMenu();
    }}
>
    <Avatar user={$profileUser} />
    {#if $updateBadge === 'ready'}
        <span class="profile-update-dot" aria-hidden="true"></span>
    {/if}
    <ChevronDownIcon class="profile-chevron" size={16} strokeWidth={2} aria-hidden="true" />
</button>

<div
    bind:this={menuEl}
    id="profile-menu"
    class="profile-menu"
    role="menu"
    aria-labelledby="profile-trigger"
    lang={$locale}
    tabindex="-1"
    hidden={!open}
    onkeydown={onMenuKeydown}
>
    <div class="profile-menu-header">
        <Avatar user={$profileUser} large />
        <div class="profile-menu-meta">
            <div id="profile-menu-name" class="profile-menu-name">{displayName}</div>
            {#if handle}
                <div id="profile-menu-handle" class="profile-menu-handle">@{handle}</div>
            {/if}
        </div>
    </div>
    <div class="profile-menu-divider" role="separator"></div>
    <button
        id="profile-menu-settings"
        class="profile-menu-item"
        type="button"
        role="menuitem"
        aria-keyshortcuts={isApplePlatform() ? 'Meta+Comma' : 'Control+Comma'}
        onclick={() => activate(() => openSettings())}
    >
        <SettingsIcon size={16} strokeWidth={2} aria-hidden="true" />
        <span>{translate('settings', $locale)}…</span>
        <span class="profile-menu-value" aria-hidden="true">{settingsShortcut}</span>
    </button>
    {#if updaterAvailable}
        <button
            id="profile-menu-updates"
            class="profile-menu-item"
            type="button"
            role="menuitem"
            onclick={() => activate(() => openSettings('updates'))}
        >
            <DownloadIcon size={16} strokeWidth={2} aria-hidden="true" />
            <span>{workspaceText('checkForUpdates', $locale)}</span>
            {#if $updateBadge === 'ready'}
                <span class="profile-menu-tag" aria-label={translate('updateReady', $locale)}>{workspaceText('ready', $locale)}</span>
            {/if}
        </button>
    {/if}
    {#if !isMobilePlatform()}
        <button
            id="profile-menu-cache-location"
            class="profile-menu-item"
            type="button"
            role="menuitem"
            disabled={cacheBusy}
            onclick={() => activate(() => void chooseCacheLocation())}
        >
            <FolderIcon size={16} strokeWidth={2} aria-hidden="true" />
            <span>{workspaceText('cacheLocation', $locale)}</span>
        </button>
    {/if}
    <button
        id="profile-menu-cache-location-default"
        class="profile-menu-item"
        type="button"
        role="menuitem"
        disabled={cacheBusy}
        onclick={() => activate(() => void resetCacheLocation())}
    >
        <RotateCcwIcon size={16} strokeWidth={2} aria-hidden="true" />
        <span>{desktopText('Use default location')}</span>
    </button>
    <div class="profile-menu-divider" role="separator"></div>
    <button
        id="profile-menu-logout"
        class="profile-menu-item danger-text"
        type="button"
        role="menuitem"
        onclick={() => activate(onLogout)}
    >
        <LogOutIcon size={16} strokeWidth={2} aria-hidden="true" />
        <span>{translate('logOut', $locale)}</span>
    </button>
</div>

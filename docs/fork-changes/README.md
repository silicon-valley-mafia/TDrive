# Fork changes against upstream

This folder lists everything on `silicon-valley-mafia/TDrive` branch `integration/pr2-pr3` (fork PR #4) that differs from upstream `jeetrex17/TDrive` `master`.

- Upstream base: `master` at `d1f8b257` ("fix: pass Homebrew mpv version to macOS release packaging", 2026-12-06). The fork's `master` points to the same commit.
- Compared head: `integration/pr2-pr3` at `05b54353` (2026-12-16).
- Size: 647 files changed, 79,266 lines added, 2,458 lines removed, 1,071 non-merge commits. 284 files are new and 363 are modified; none are deleted or renamed. 65 of the new files are screenshots.
- Upstream PR jeetrex17/TDrive#217 was opened from this branch and is closed. Features now go upstream one at a time, cut from this branch.

| File | Contents |
| --- | --- |
| [FEATURES.md](FEATURES.md) | Every user-visible feature added, with its settings, limits and behaviour, and its main files |
| [FIXES.md](FIXES.md) | Every bug fix, grouped by area, including the three review rounds |
| [FILES.md](FILES.md) | Every changed file (A = added, M = modified), grouped by area |
| [BUILD-AND-CI.md](BUILD-AND-CI.md) | Toolchain, dependency, CI, packaging and documentation changes |
| [FEATURE-REQUESTS.md](FEATURE-REQUESTS.md) | Features requested for this branch that are not built yet |

## Per-file details

`files/` has one entry for every changed file: why it changed (the feature or fix), every added or changed function, type, component and test, and the pros and cons / risks of the change. Line counts are `+added -removed` between `d1f8b257` and `05b54353`.

| File | Area | Entries |
| --- | --- | --- |
| [01-root-core-cli-build.md](files/01-root-core-cli-build.md) | Repository root, CI, backend core (auth, core, crypto, daemon, processlock), CLI, Android/iOS/Windows builds | 47 |
| [02-datadir-memorylimit.md](files/02-datadir-memorylimit.md) | Cache location, cleanup, staging and memory guard | 35 |
| [03-media-thumbnail-updater.md](files/03-media-thumbnail-updater.md) | Media, native player, thumbnails, updater | 55 |
| [04-mount-projection-sync.md](files/04-mount-projection-sync.md) | Mounted drive, projection (local index), sync | 56 |
| [05-services-tgclient.md](files/05-services-tgclient.md) | Auth, encryption and folder services, file transfers, Telegram client | 60 |
| [06-link-import-copy-to.md](files/06-link-import-copy-to.md) | Link import and Copy to | 54 |
| [07-internal-app.md](files/07-internal-app.md) | Desktop app services (internal/app) | 60 |
| [08-frontend-bindings-e2e-api-i18n.md](files/08-frontend-bindings-e2e-api-i18n.md) | Generated bindings, end-to-end tests, API layer, translations | 78 |
| [09-frontend-modules.md](files/09-frontend-modules.md) | Frontend modules | 74 |
| [10-frontend-ui-docs.md](files/10-frontend-ui-docs.md) | UI components, architecture docs, screenshots (one table for the 66 screenshot files) | 63 |

Together they cover all 647 files.

Regenerate the raw lists with:

```
git fetch origin master
git diff --name-status -M origin/master...integration/pr2-pr3
git diff --shortstat origin/master...integration/pr2-pr3
```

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

Regenerate the raw lists with:

```
git fetch origin master
git diff --name-status -M origin/master...integration/pr2-pr3
git diff --shortstat origin/master...integration/pr2-pr3
```

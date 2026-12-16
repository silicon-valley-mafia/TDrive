# Build, CI, dependencies and docs

## Toolchain and dependencies (`go.mod`, `go.sum`)

Same as fork PR #6. This fixes GO-2026-7051 and GO-2026-7052.

| Module | Upstream | Fork |
| --- | --- | --- |
| go | 1.26.11 | 1.26.12 |
| golang.org/x/crypto | v0.57.0 | v0.60.0 |
| golang.org/x/net | v0.60.0 | v0.64.0 |
| golang.org/x/sync | v0.23.0 | v0.25.0 |
| golang.org/x/sys | v0.48.0 | v0.50.0 |
| golang.org/x/term | v0.46.0 | v0.48.0 |
| golang.org/x/text | v0.42.0 | v0.44.0 |
| golang.org/x/mod (indirect) | v0.41.0 | v0.42.0 |
| golang.org/x/tools (indirect) | v0.49.0 | v0.52.0 |

No new modules.

## CI (`.github/workflows/ci.yml`)

- `concurrency` cancels a run when a newer commit lands on the same PR or ref.
- `./backend/datadir` and `./backend/thumbnail` are added to the race-tested packages.
- The race step tests `./internal/...` except `internal/app` first, then runs `internal/app` once with `-v` so it prints individual test names.
- The browser job uploads `cache-location-*.png` screenshots as the `cache-location-feature-demo` artifact (14 days).
- Every native desktop runner runs `go test ./backend/datadir ./backend/auth ./backend/thumbnail ./backend/media`, because cache storage uses `os.Root` and platform-specific filesystem behaviour.
- The AppImage smoke image is built with a short-lived BuildKit builder that has host networking for package installation. The image still runs with `--network none`.

## Packaging

- `.github/appimage-smoke.Dockerfile`: `apt-get update` retries 3 times with a 20 second timeout and fails on partial package indexes.
- `build/windows/Taskfile.yml`: the installer sign step uses `{{.ROOT_DIR}}/{{.BIN_DIR}}/{{.APP_NAME}}-{{.ARCH}}-installer.exe`.
- Android (`build/android/...`): manifest `configChanges`, backup and data extraction rules, and Java changes listed in FIXES.md.
- iOS (`build/ios/TDrivePhotoBridge.inc`): origin check.

## Repository tests and config

- `gofmt_test.go` (new): checks that five reviewed Go files stay gofmt-clean.
- `frontend/tsconfig.json`: includes `playwright.screenshots.config.ts`.
- `frontend/playwright.screenshots.config.ts` (new): config for the screenshot capture run.

## Documentation

- `README.md`: describes the temporary password reset and the mounted drive encryption setting.
- `docs/architecture/cache-storage.md` (new).
- Updated: `docs/architecture/README.md`, `desktop-updates.md`, `encryption.md`, `media-streaming.md`, `runtime-and-platforms.md`, `storage-and-sync.md`, `transfers-and-mounts.md`.
- `docs/screenshots/pr-217/` (new): 65 PNG plus `INDEX.md`.
- `docs/fork-changes/` (new): this folder.

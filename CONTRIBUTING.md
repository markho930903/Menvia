# Contributing to Menvia

Thank you for your interest in contributing to Menvia!

## Prerequisites

- **macOS 27 SDK** on **Apple Silicon** (`arm64`)
- **Xcode Command Line Tools** (`xcode-select --install`)
- **Go 1.27.3+**
- **Node.js & npm** (for the React + TypeScript dashboard bundle)
- **Google Chrome** (optional, required only for `make uitest`)

## Getting Started

1. Fork and clone the repository:
   ```sh
   git clone https://github.com/markho930903/Menvia.git
   cd Menvia
   ```
2. Build and run the development app bundle (shows the dashboard on launch):
   ```sh
   make run
   ```
3. Build the standard product bundle into `build/Products.noindex/Menvia.app`:
   ```sh
   make app
   ```

## Common Commands

| Command | Purpose |
| --- | --- |
| `make ui` | Type-check and bundle `frontend/` into `frontend/dist/index.html` |
| `make test` | Build UI, run `go test -race ./...`, and run `go vet ./...` |
| `make smoke` | Run hidden native window smoke checks (11 pages, panel, IPC, i18n) |
| `make uitest` | Run Playwright/Chrome layout and workflow tests (`MENVIA_CHROME` overrides path) |
| `make verify` | Run `test`, `smoke`, `uitest`, and build/sign `Menvia.app` |
| `make package` | Build and verify a zipped `.app` bundle under `build/Products.noindex/` |
| `MENVIA_TEST_PROBE=yes make live` | Opt-in live test using a temporary disposable menu bar probe app |

## Code Style & Formatting

Follow the repository's `.editorconfig` and formatter settings:

- **Go**: `gofmt -w .`
- **Objective-C (`internal/mac/*.m`, `tests/native/*.m`)**: `clang-format` (configured in `.clang-format`)
- **Frontend (`frontend/`)**: `cd frontend && npm run format`

## Guidelines

- **Local-first & privacy**: Do not introduce telemetry, cloud sync, or outbound network calls. Default builds must remain fully unlocked with no gating UI.
- **Safety for file operations**: Any deletion or cleanup logic must validate canonical paths, symlinks, volume boundaries, and running-app state before acting. Prefer moving user files to Trash.
- **Localization**: Source catalog keys are Simplified Chinese strings in `locales/*.json`. When adding or changing UI copy, update all 7 translation catalogs (`de`, `en`, `es`, `fr`, `ja`, `ko`, `zh-Hant`) and verify `go test -run TestBundledLanguages ./...`.
- **Tests**: Add or update unit tests alongside behavioral changes.

## Pull Request Checklist

- [ ] `make test` passes with zero warnings/errors.
- [ ] `make smoke` and `make app` pass (include `make uitest` if UI/layout changed).
- [ ] Translations updated across all bundled locales if UI text changed.
- [ ] Documentation updated if user-facing behavior or shortcuts changed.
- [ ] No personal paths, secrets, signing identities, or build artifacts committed.

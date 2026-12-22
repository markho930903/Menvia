# Menvia · 一隅

[English](README.md) | [简体中文](README.zh-CN.md)

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![CI](https://github.com/markho930903/Menvia/actions/workflows/ci.yml/badge.svg)](https://github.com/markho930903/Menvia/actions/workflows/ci.yml)
[![Platform: macOS 27](https://img.shields.io/badge/macOS-27%20%7C%20Apple%20Silicon-black.svg)](#prerequisites--compatibility)
[![Go: 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8.svg)](https://go.dev/)
[![Local-First](https://img.shields.io/badge/Privacy-100%25%20Local--First-success.svg)](#privacy--local-first)

**One quiet corner of your menu bar, everything at a glance.** Fold away menu bar icons you rarely check and bring them back by group whenever you need them. Menvia unifies menu bar organization, automation scenes, system monitoring, storage analysis, deep cleaning, and quick utilities in a single local-first macOS app.

> Current version: **0.1.3** (build 6) · Built with Go, Objective-C/purego, MyGo, and React + TypeScript.

---

## Features

| Feature | What it does |
| --- | --- |
| **Menu Bar Manager** | Group and fold icons per app, drag-and-drop sorting and cross-group moves, inline group renaming, timed auto-collapse (or keep expanded), original menu access, optional global shortcut (`⌘⌥M`), and startup group folding. |
| **Native Quick Panel** | Lightweight `NSPopover` rendered natively with MyGo UI (no WebView required). Left-click the tray icon to open/close the panel; right-click (or Control+click) to toggle folding. |
| **System Overview & Resources** | Live CPU, memory, GPU, temperature, and boot volume overview (up to 300 in-memory sample points). Inspect processes sorted by CPU or RSS, search by name/PID, and gently terminate current-user processes (`SIGTERM`) after confirmation. |
| **Storage Analyzer** | Read-only local directory analysis, large files, caches, and streaming SHA-256 duplicate detection. Move selected items to the Trash in confirmed batches of up to 100. |
| **8-Module Deep Cleaner** | Scans system/user junk, uninstalled app leftovers, LaunchAgents/Daemons, developer & package caches, browser/mail caches, local Time Machine snapshots, Trash & misc, and system maintenance. Auto-selects only low-risk trashable items, locks running-app caches, and uses on-demand administrator authorization (`--privileged-clean`) with no persistent root daemon. |
| **Network & Power** | Active interface transfer speeds, session totals, on-demand IPv4 default gateway latency check, battery charge, cycle count, estimated health, and battery wattage. |
| **App Manager** | View installed apps with icons, pin up to 6 quick-launch apps, manage conventional login items on demand, inspect bundle-matched related files and sizes, and uninstall safely (system/running apps are protected). |
| **Automations & Scenes** | Manual scenes (plus one pinned scene in the quick panel and non-persistent "Run Once") and automatic triggers based on Focus mode, power source, low battery, CPU threshold, or memory pressure. Reversible state restoration on stop or timer end. |
| **Toolbox** | Keep-awake timer, screen color picker (both accessible straight from the quick panel), and manual text snippet collection (cleared on exit by default, skips common secret markers). |
| **Appearance & Languages** | Liquid Glass, Clear Glass, and Solid modes with 0–100% background opacity, automatic light/dark adaptation, Reduced Transparency support, and 8 bundled languages (`en`, `zh-Hans`, `zh-Hant`, `ja`, `ko`, `fr`, `de`, `es`). |

---

## Privacy & Local-First

- **Zero accounts, zero telemetry**: No cloud sync, no analytics, no remote activation, and no outbound network requests during normal operation.
- **On-demand gateway check only**: The Network page sends a single ICMP ping to your local IPv4 default gateway only when you click to test latency.
- **Strict WebView CSP**: The embedded dashboard runs with `default-src 'none'`; all assets, styles, icons, and translations are bundled inside the binary.
- **Hashed cleanup exclusions**: Path-based exclusions in `clean.json` are stored as SHA-256 digests rather than plaintext paths.
- **No persistent root daemon**: Privileged cleanup, local snapshot actions, and maintenance tasks prompt for administrator authorization on demand (`--privileged-clean`).
- **Safe storage location**: Preferences and records live in `~/Library/Application Support/Menvia/` (`preferences.json`, `layout.json`, `rules.json`, `clean.json`, `restore.json`, `welcome.json`, and optional `clips.json`).

---

## Prerequisites & Compatibility

- **Platform**: macOS 27+ on **Apple Silicon** (`arm64`). Built and verified on macOS 27.2.1.
- **Toolchain (for building from source)**: macOS 27 SDK, Xcode Command Line Tools, Go **1.27.3+**, Node.js & npm.
- **Optional (for `make uitest`)**: Google Chrome (override path via `MENVIA_CHROME`).

### Permissions & Private APIs

- **Control Center preferences**: Managing menu bar visibility requires read/write access to `~/Library/Group Containers/group.com.apple.controlcenter/Library/Preferences/group.com.apple.controlcenter.plist` (grant via the permission prompt, Full Disk Access, or selecting the file to save a local security-scoped bookmark).
- **Accessibility**: Required to verify whether icons actually hid after folding and to open original menus temporarily. Not required for Screen Recording.
- **Automation (System Events)**: Requested only if you explicitly read or modify conventional login items for other apps.
- **Private macOS APIs**: Menu bar synchronization and certain temperature sensors rely on runtime-probed non-public macOS APIs; future OS updates may change their behavior.
- **Crash recovery**: Before changing visibility or icon positions, Menvia writes `restore.json` and runs a recovery helper that monitors the main process via a pipe. If a crash or unexpected exit leaves `restore.json` behind, the next launch prioritizes restoration over automatic folding.

---

## Building from Source

```sh
git clone https://github.com/markho930903/Menvia.git
cd Menvia
make app
open build/Products.noindex/Menvia.app
```

Build outputs are placed under `build/Products.noindex/` so Spotlight does not index duplicate copies alongside `/Applications/Menvia.app`.

### Development Commands

| Command | Description |
| --- | --- |
| `make app` | Build UI, compile `Menvia`, bundle resources, ad-hoc sign, and verify signature |
| `make package` | Build and verify `build/Products.noindex/Menvia-<version>.zip` |
| `make run` | Build and launch `build/Development.noindex/Menvia.app` with the dashboard open |
| `make test` | Build frontend (`tsc --noEmit` + esbuild), run `go test -race ./...`, and run `go vet ./...` |
| `make smoke` | Run hidden native window smoke checks (11 pages, panel, IPC, locale switching) |
| `make uitest` | Run Playwright/Chrome layout and workflow tests with mock data |
| `make verify` | Run `test`, `smoke`, `uitest`, and build/verify `Menvia.app` |
| `make check-tray` | Opt-in foreground tray interaction test against an installed running copy |
| `MENVIA_TEST_PROBE=yes make live` | Opt-in live test using a temporary disposable status item (requires Accessibility) |

Default open-source builds (`make app`) are **100% unlocked** with all features enabled and no licensing UI shown.

---

## Project Structure

```text
.
├── .github/                  # Issue/PR templates and CI workflow
├── brand/                    # App icon (.icns/.svg) and tray template SVGs
├── cmd/menvia-license/       # Optional offline Ed25519 license utility
├── docs/                     # Architecture & verification notes
├── frontend/                 # React 19 + TypeScript + esbuild dashboard
│   └── src/                  # Pages, components, styles, and embedded assets
├── internal/
│   ├── licensecode/          # Offline license code encoding/decoding
│   └── mac/                  # Objective-C/cgo & purego macOS system bridge
├── licenses/                 # Bundled third-party license texts
├── locales/                  # 8-language JSON catalogs & InfoPlist.strings
├── tests/native/             # Disposable native menu bar test probe & scripts
├── *.go                      # Go app core (main, menu, panel, clean, storage, scenes, etc.)
├── Info.plist                # macOS app bundle metadata
└── Makefile                  # Build, test, smoke, packaging, and verify targets
```

---

## Documentation

- [Architecture Overview](docs/ARCHITECTURE.md)
- [Verification Notes & Benchmarks](docs/VALIDATION.md)
- [Changelog](CHANGELOG.md)
- [Contributing Guide](CONTRIBUTING.md)
- [Security Policy](SECURITY.md)
- [Code of Conduct](CODE_OF_CONDUCT.md)

## Third-Party Notices

Menvia builds upon [MyGo](https://github.com/egoist/mygo), [PureGo](https://github.com/ebitengine/purego), [React](https://react.dev/), [Lucide](https://lucide.dev/), and the Go standard/extended libraries. Full third-party license texts are included in [`licenses/`](licenses/).

## License

Released under the [MIT License](LICENSE).

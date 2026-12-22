# Changelog

All notable changes to Menvia are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.1.3] - 2026-12-19

### Added
- Dual-state capsule menu bar template icons (`brand/tray-on.svg`, `brand/tray-off.svg`).
- Real-time `menu-refresh` event push from `menuEngine` to keep the dashboard synchronized with the quick panel and tray actions.
- Inline group renaming (`Control.RenameGroup`), updating `StartupGroups` and referencing automation rules together.
- Deep Clean shortcut inside the native quick panel overflow menu.
- Quick filter switch in the dashboard when an app search matches hidden/all records.

### Changed
- Left-clicking the tray icon opens/closes the native quick panel; right-clicking (or Control+clicking) toggles menu bar folding.
- When folding is active, newly added apps automatically fold immediately; disabling folding restores all managed icons and persists `FoldSwitch`.
- Crash-recovery records take priority on launch and skip automatic folding until restored.
- Native quick panel refreshes running status of managed apps every 3 seconds while open.
- Diagnostic summary reports the unified `appVersion` constant and current `SwitchOn` state.

## [0.1.2] - 2026-12-19

### Changed
- Read `LSMinimumSystemVersion` (`27.0`) directly from `Info.plist` for macOS deployment target verification during builds.
- Refined build and packaging pipeline checks in `Makefile`.

## [0.1.0] - 2026-12-16

### Added
- Initial public feature set for Apple Silicon & macOS 27:
  - Menu bar manager with drag-and-drop grouping, timed preview/expand, original menu access, global shortcut (`⌘⌥M`), and crash-recovery guardian.
  - Native `NSPopover` quick panel built with MyGo UI (no WebView required).
  - 11-page embedded React + TypeScript dashboard with Liquid Glass, Clear Glass, and Solid appearance modes plus automatic light/dark themes.
  - System overview, CPU/memory/GPU/temperature telemetry, and gentle process termination (`SIGTERM`).
  - Read-only storage analyzer with streaming SHA-256 duplicate detection and safe Trash batching.
  - 8-module deep cleaner with on-demand `--privileged-clean` helper (no persistent root daemon), SHA-256 hashed exclusions, and optional reminders.
  - Network monitor with on-demand IPv4 default gateway latency check, and power/battery view.
  - App manager with pins, login items integration, related-file inspection, and safe uninstall.
  - Toolbox with keep-awake timer, screen color picker, and privacy-guarded clipboard snippets.
  - Manual and trigger-based automation scenes with reversible state restoration.
  - Full localization across 8 languages (`en`, `zh-Hans`, `zh-Hant`, `ja`, `ko`, `fr`, `de`, `es`).

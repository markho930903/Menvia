# Architecture

Menvia is a local-first macOS desktop utility built with **Go**, **Objective-C / purego**, **MyGo**, and an embedded **React + TypeScript** dashboard. It has no backend server and performs no cloud telemetry.

## High-Level Overview

```text
┌────────────────────────────────────────────────────────────────┐
│                        macOS Desktop                           │
│  Menu Bar Tray (brand/tray-on.svg, brand/tray-off.svg)         │
│       ├── Left-click  → Native Quick Panel (NSPopover / MyGo)  │
│       └── Right-click → Toggle Menu Bar Folding                │
└─────────────────────────────┬──────────────────────────────────┘
                              │
┌─────────────────────────────▼──────────────────────────────────┐
│                  Go Application Core (root)                    │
│  launch.go / main.go      Window lifecycle, IPC, tray, prefs   │
│  panel*.go                Native quick panel (zero WebView)    │
│  menu*.go                 Grouping, folding, AX checks, undo   │
│  scenes.go                Manual & trigger-based automations   │
│  metrics_darwin.go        Mach CPU / memory sampling           │
│  telemetry.go             Snapshot history, processes, ping    │
│  storage.go               Read-only analyzer & SHA-256 dupes   │
│  clean*.go                8-module deep cleaner & watch rules  │
│  applications.go          Installed apps, pins, login items    │
│  tools.go                 Keep-awake, color picker, clip list  │
│  appearance.go            Glass/solid material & opacity       │
│  language.go              8-language embedded catalogs (i18n)  │
│  license.go               Optional build-time offline checks   │
└───────────┬─────────────────────────────────┬──────────────────┘
            │                                 │
┌───────────▼───────────┐         ┌───────────▼──────────────────┐
│   internal/mac/       │         │         frontend/            │
│  bridge.m (Obj-C/cgo) │         │  React 19 + TypeScript       │
│  native.go (purego)   │         │  Lucide + CSS + esbuild      │
│  positions.go         │         │  Single embedded index.html  │
│  menu_check.go        │         │  WKWebView dashboard (11 pp) │
└───────────────────────┘         └──────────────────────────────┘
```

## Key Subsystems

### 1. Native Quick Panel (`panel*.go`)

The menu bar popover (`NSPopover`) is rendered natively via MyGo's `ui.View` without spinning up a WebView or crossing JS IPC. Opening the dashboard hides the popover and vice versa to avoid overlapping windows.

- `panel.go`: Popover lifecycle, layout, search, overflow menu, and navigation into the dashboard.
- `panel_apps.go`: Folded app groups, pinned apps, icon caching, and quick actions.
- `panel_tools.go`: Keep-awake timer and screen color picker shortcuts.
- `panel_status.go`: Live CPU/memory/network/power summary (sampling pauses when the panel closes).
- `panel_icons.go`: Shared vector icon definitions matching Lucide artwork.

### 2. Dashboard (`frontend/`)

The 11-page main window runs inside a `WKWebView` powered by MyGo IPC. `frontend/build.mjs` compiles TypeScript with `tsc --noEmit`, bundles assets (`*.webp`, `*.svg`) as data URLs via `esbuild`, and outputs a single self-contained `frontend/dist/index.html` embedded at compile time with `//go:embed`.

No external web server is required at runtime, and a strict Content Security Policy (`default-src 'none'`) blocks external network loads.

### 3. Menu Bar Management & Recovery (`menu*.go`, `internal/mac/`)

- Reads and updates macOS Control Center app visibility preferences (`group.com.apple.controlcenter`) with optional security-scoped bookmark persistence when access is restricted.
- Uses Accessibility APIs (`AXUIElement`) when authorized to verify whether folded items are actually hidden and to open original menus temporarily (`TrailingItemPreferredPositions` in `com.apple.MenuBar`).
- **Crash-recovery guardian**: Before modifying system visibility or icon positions, Menvia writes the original state to `~/Library/Application Support/Menvia/restore.json` and monitors the main process via a pipe. If the main process exits unexpectedly, the helper attempts to restore managed icons. On next launch, any leftover `restore.json` takes priority over automatic folding.

### 4. Deep Cleaner & On-Demand Privilege Escalation (`clean*.go`)

The cleaner spans 8 modules (system/user junk, app leftovers, LaunchAgents/Daemons, developer caches, browser/mail caches, local Time Machine snapshots, Trash & misc, and system maintenance).

- `clean_scan.go`: Read-only scanning with running-app detection, symlink/cross-volume guards, and cloud-placeholder skips.
- `clean.go`: Batch execution (up to 500 items per batch), exclusion persistence (`clean.json`, storing SHA-256 digests of paths), and summary statistics.
- `clean_files.go`: Safe trash/file identity checks so stale scan entries cannot delete changed files.
- `clean_transport.go` & `clean_privileged.go`: One-shot privileged helper invoked as `--privileged-clean` only after explicit user confirmation via system administrator authorization. **No persistent root daemon or LaunchDaemon is installed.**
- `clean_watch.go`: Optional uninstall-leftover and periodic cleanup reminders (disabled by default).

### 5. Storage Analyzer (`storage.go`)

Read-only traversal of local volumes (rejecting non-local mounts and skipping symlinks, cross-volume directories, cloud placeholders, and duplicate hard links). Duplicate detection groups files by size first, then streams SHA-256 hashes for non-empty files. Users can move selected items to the Trash in confirmed batches of up to 100.

### 6. Automations & Scenes (`scenes.go`)

Supports manual scenes (including pinned quick-access scenes and non-persistent "Run Once") as well as trigger-based rules (Focus mode, power source, low battery, CPU threshold, memory pressure). Reversible scenes restore prior menu bar, indicator, and keep-awake states when deactivated or expired.

### 7. Localization (`language.go`, `locales/`)

Bundled catalogs for 8 languages: `en`, `zh-Hans` (source keys), `zh-Hant`, `ja`, `ko`, `fr`, `de`, `es`. Only the active catalog crosses the IPC bridge. Bundle permission prompts live in `locales/*.lproj/InfoPlist.strings`.

### 8. Optional Offline Licensing (`license.go`, `internal/licensecode/`, `cmd/menvia-license/`)

Default builds (`make app`) have no public key configured and run completely unlocked with all features available and no license UI shown. When an Ed25519 public key is explicitly injected at build time via `LICENSE_PUBLIC_KEY`, Menvia enables fully offline verification with zero network calls.

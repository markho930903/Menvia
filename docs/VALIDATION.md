# Menvia Verification Notes

This document summarizes technical verification results, test coverage, and micro-benchmarks for Menvia.

## Working tree performance checks

Measured on an Apple M1 Pro with Go 1.27.5. Each value is the median of three runs. To repeat the checks, build the UI and run the benchmarks from the repository root.

```sh
make ui
go test -run '^$' -bench '^Benchmark(SnapshotFullHistory|SnapshotJSON|CleanPolling|ScanTree|DirectorySummary|PanelItemsWarm)$' -benchmem -count=3 -benchtime=500ms .
```

| Workload | Reference | Optimized path |
| --- | ---: | ---: |
| Fresh sensor sample with 300 history points | 78.77 ms with temperature before this change | 1.65 ms when temperature is unused |
| Snapshot JSON, 300 points available | 32,455 B for the full response | 462 B for one additional point |
| Deep Clean JSON, 1,000 synthetic items | 349,494 B for the full response | 4 B for unchanged progress |
| Top 100 of 100,000 directory entries | 6.28 ms with the previous bounded sort | 0.75 ms with early rejection |
| Duplicate scan, 2,000 identical 32-byte files | 4.47 MB allocated per scan | 3.81 MB allocated per scan |

The sensor benchmark bypasses the 900 ms snapshot cache. The resource page and temperature indicator still request temperature, which took 73.46 ms for a fresh full sample. The dashboard requests full history on entry and resume. The cleaner returns full state when progress changes or a scan ends. JSON sizes exclude the IPC envelope and rendering. The directory ranking benchmark excludes traversal and hashing.

The duplicate scan took about 50 ms both before and after. Allocation totals measure Go heap traffic per scan. Peak process memory, sustained idle CPU, energy use and time to present the popover require separate measurements.

## 0.1.3 (build 6)

Verified on Apple Silicon running macOS 27.2.1 (`arm64`, minimum deployment target macOS 27.0):

- **Tray & quick panel interaction**: Added `brand/tray-on.svg` and `brand/tray-off.svg` (56×36 template icons rendered at 28×18pt @2x). Left-click opens/closes the native quick panel; right-click (or Control+click) toggles menu bar folding. When folding is active, newly added apps automatically fold; turning folding off restores all managed icons and persists `FoldSwitch`. Pending crash-recovery records still take priority on launch and skip automatic folding.
- **State synchronization & group management**: `menuEngine` pushes `menu-refresh` events over a non-blocking channel to the dashboard. Added `Control.RenameGroup` for inline group renaming while keeping `StartupGroups` and referencing automation rules in sync. The native quick panel syncs the folding switch, refreshes running state every 3 seconds, and exposes the Deep Clean entry under its overflow menu.
- **Verification suite**: `make verify package` passed:
  - Frontend `tsc --noEmit` and esbuild production bundle (version matches `Info.plist`).
  - `go test -race ./...` and `go vet ./...`.
  - `make smoke` (11 pages in a hidden WebKit window, tray icon state toggle, native quick panel creation, appearance switching, and locale switching).
  - `make uitest` (99 multilingual layout checks and 40 compact workflow checks, including auto-fold and group rename regressions, zero overflow/errors).
  - Ad-hoc code signature verification (`codesign --verify --deep --strict`) and archive integrity check.
- **Not verified in this run**: Apple notarization, foreground `make check-tray`, fresh-device permission prompts, and third-party login item modifications.

## 0.1.2 (build 5)

Verified on Apple Silicon with macOS 27.0 deployment target:

- Frontend type checking and bundle build, Go race tests, `go vet`, hidden native window smoke test, 99 layout checks, and 40 compact workflow checks passed.
- Verified `arm64` Mach-O minimum OS version matches `Info.plist` (`27.0`).
- Note: Apple notarization was not completed for this local candidate.

## 0.1.0 (build 4)

Verified on Apple Silicon, macOS 27.2.1, Go 1.27.5, Node.js 26.14.0:

- `make verify package` passed across all Go, native smoke, frontend layout/workflow, signing, and archive checks.
- `make uitest` covered 99 layout checks across 8 bundled languages and 40 compact-window workflows (permission-less walkthrough, first add, timed preview fold, action preview, icon click behaviors, startup group toggles, login/menu bar links, process sort jump, pinned manual scene, run-once scenes, draft preservation, and negative disk-delta display).
- `make smoke` verified all 11 pages, native popover panel, glass/solid materials, runtime locale switching, and `RunOnce` execution/restoration.
- `MENVIA_TEST_PROBE=yes make live` passed using a temporary disposable test status item (show, hide, restore, button interaction, stale executable repair, and recovery guardian pipe disconnect).
- Verified legacy group migration, recovery record priority, corrupt recovery record protection, partial-write rollback, independent position restoration, and hidden optional store UI on default open-source builds.

### Benchmark: Quick Panel Warm Icon Loading

Measured on M1 Pro using `go test -run '^$' -bench '^BenchmarkPanelItemsWarm$' -benchmem -count=4 -benchtime=600ms .` with 12 fixed system app identifiers:

| Revision | Time / op | Allocated bytes / op | Allocs / op |
| --- | --- | --- | --- |
| Baseline | 1.98–2.10 ms | 351,357–351,504 | 125 |
| Batched read & cached icons | 1.13–1.18 ms | 11,115–11,137 | 61 |

Median latency improved from ~2.01 ms to ~1.15 ms (warm-cache Go item resolution only; excludes window open, rendering, power, and Objective-C allocations).

## 0.1.0 (build 3)

- Added English fallback permission description in `Info.plist`, security-scoped bookmark persistence for the Control Center preferences file, Full Disk Access deep-link entry, and privacy-safe diagnostic summary export.
- Refined the native quick panel layout (fixed bottom clipping, removed accidental quit button from footer, added pinned app icons, promoted keep-awake and screen color picker tools).
- Wired gentle process termination (`QuitProcess`), safe trash batching for storage analyzer (`TrashScanItems`), app icons and related-file size inspection in App Manager, and one-click scene switching (`SwitchRule`).
- Verified 8-language catalog key and placeholder consistency (`TestBundledLanguages`).

## Benchmark: Directory Size Summary

Measured on M1 Pro using `go test -run '^$' -bench BenchmarkDirectorySummary -benchmem -count=2` over 100,000 directory entries, keeping the top 100 by logical size:

| Algorithm | Time / op | Allocated bytes / op | Allocs / op |
| --- | --- | --- | --- |
| Full sort | 13.73–13.93 ms | ~12,970,000 | 28 |
| Bounded top-100 heap/batch | 6.29–6.56 ms | 15,720 | 9 |

This benchmark isolates top-100 aggregation and excludes filesystem traversal, indexing, and SHA-256 hashing.

## Known Limitations & Unverified Scenarios

- Real-world third-party menu bar icon combinations vary; some custom status items expose non-standard Accessibility hierarchies.
- Not yet tested across fresh unconfigured macOS devices, multi-display hot-plugging, macOS major version upgrades, real uninstall/system-level cleanup flows, or native-speaker proofreading for all 8 locales.
- Available disk capacity, battery health, and temperature readings follow the definitions documented in the [README](../README.md).
- Default builds are ad-hoc signed locally; external distribution requires Developer ID signing and Apple notarization.

import { chromium } from "playwright-core";
import assert from "node:assert/strict";
import path from "node:path";
import fs from "node:fs/promises";

const out = path.resolve("../build/checks");
await fs.mkdir(out, { recursive: true });
const browser = await chromium.launch({
  headless: true,
  executablePath:
    process.env.MENVIA_CHROME ||
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
});
try {
  const errors = [];
  const p = await browser.newPage({
    viewport: { width: 1040, height: 714 },
    deviceScaleFactor: 1,
  });
  p.setDefaultTimeout(5000);
  await p.emulateMedia({ reducedMotion: "reduce" });
  p.on("pageerror", (e) => errors.push(String(e)));
  p.on("console", (m) => {
    if (m.type() === "error") errors.push(m.text());
  });
  const catalogs = Object.fromEntries(
    await Promise.all(
      ["en", "zh-Hant", "ja", "ko", "fr", "de", "es"].map(async (tag) => [
        tag,
        JSON.parse(await fs.readFile("../locales/" + tag + ".json", "utf8")),
      ]),
    ),
  );
  await p.addInitScript((catalogs) => {
    const rows = [
      "WeChat",
      "Calendar",
      "Telegram",
      "ChatGPT",
      "Notes",
      "Music",
      "Safari",
    ].map((n) => ({
      Name: n,
      Path: "/Applications/" + n + ".app",
      ID: "test." + n,
      Running: true,
      Allowed: true,
      Icon: "",
    }));
    const cpu = [
      16, 21, 18, 18, 25, 22, 31, 53, 38, 25, 28, 21, 27, 23, 34, 29, 25, 31,
      56, 78, 49, 37, 32, 35, 22, 25, 15, 21, 19, 27,
    ];
    const data = {
      Snapshot: {
        Sequence: cpu.length,
        History: cpu.map((v, i) => ({
          At: Date.now() / 1000 - (29 - i) * 2,
          CPU: v,
          Memory: 17 + v / 20,
          GPU: v / 2,
          Temp: 47,
          Up: 14000 * v,
          Down: 20000 * v,
          Level: 75,
          Watts: 14,
        })),
        Stats: {
          CPU: 27,
          Used: 18.4,
          RAM: 32,
          Pressure: "正常",
          Wired: 3.5,
          Compressed: 3.2,
          Disk: 494.4,
          Free: 183.7,
        },
        Sensors: {
          GPU: 14,
          Temperature: 48,
          Sensor: "PMU",
          Level: 75,
          AC: false,
          Battery: true,
          Health: 92,
          Cycles: 286,
          Watts: 14,
          Network: "en0",
          Thermal: "正常",
        },
        Down: 1830800,
        Up: 108000,
        Sent: 710020,
        Received: 9010000,
        Since: Date.now() / 1000 - 40,
      },
      Settings: { Mode: "icon", Pins: rows.slice(0, 6).map((a) => a.Path) },
      Apps: rows.map((a) => a.Path),
      AppCatalog: rows,
      MenuState: {
        Source: "preferences",
        Issue: "",
        Layout: {
          Groups: [{ Name: "收纳", IDs: ["test.Telegram", "test.Notes"] }],
          Delay: 15,
          Shortcut: false,
          Click: "menu",
          StartupGroups: [],
          FoldSwitch: false,
        },
        Managed: [],
        Folded: [],
        StillVisible: [],
        Repairable: [],
        Checking: false,
        SwitchOn: false,
        Apps: rows,
        Trusted: true,
      },
      Processes: [
        {
          Name: "WindowServer",
          CPU: 17,
          RSS: 70000000,
          PID: 13,
          CanQuit: false,
        },
        { Name: "Finder", CPU: 10, RSS: 80000000, PID: 12, CanQuit: true },
        { Name: "MemoryExample", CPU: 2, RSS: 120000000, PID: 14, CanQuit: false },
      ],
      ScanState: {
        Root: "/Users/demo/Downloads",
        Phase: "完成",
        Count: 40,
        Skipped: 1,
        Hashed: 15,
        Total: 2200000000,
        Directory: [{ Path: "/Users/demo/Downloads/Media", Size: 810000000 }],
        Largest: [],
        Cache: [],
        Reclaimable: 500,
        Duplicates: [{ Files: ["/test/a", "/test/b"], Size: 500 }],
      },
      Login: "off",
      Tools: { AwakeUntil: 0, Color: "", Clips: [] },
      Automations: { Rules: [] },
      CleanState: {
        Report: {
          Phase: "",
          Current: "",
          Error: "",
          ScannedAt: 0,
          DoneModules: 0,
          TotalModules: 0,
          SkippedProtected: 0,
          NeedFDA: false,
          TotalBytes: 0,
          SafeBytes: 0,
          Categories: [],
        },
        Settings: {
          WatchUninstall: false,
          PeriodicEnabled: false,
          PeriodicDays: 7,
          PeriodicEnabledAt: 0,
          LastCleanedAt: 0,
          LastRemindedAt: 0,
          Exclusions: ["/Users/demo/Library/Caches/com.ignored.Demo"],
          NotificationsSupported: true,
        },
        History: [
          {
            At: Math.floor(Date.now() / 1000) - 86400,
            TrashedCount: 3,
            TrashedBytes: 42000000,
            RemovedCount: 1,
            RemovedBytes: 12000000,
            MaintenanceCount: 1,
            FailedCount: 0,
          },
        ],
        Pending: {
          Kind: "uninstall",
          AppName: "DemoApp",
          BundleID: "com.example.DemoApp",
          Count: 2,
          Bytes: 24000000,
          Days: 0,
          CreatedAt: Math.floor(Date.now() / 1000) - 60,
        },
        LastResult: null,
      },
    };
    data.QuickSnapshot = data.Snapshot;
    data.Stats = data.Snapshot.Stats;
    data.ToolStatus = { AwakeUntil: 0, Color: "" };
    data.Language = { Locale: "zh-Hans", Choice: "", Messages: null };
    window.records = [];
    window.testMenu = data.MenuState;
    window.testScenes = data.Automations;
    window.testSnapshot = data.Snapshot;
    window.testLicense = { Tier: "local" };
    window.mygo = {
      on: (name, handler) => {
        window.addEventListener(name, (e) => handler(e.detail));
      },
      call: async (method, ...args) => {
        let k = method.split(".")[1];
        window.records.push([k, args]);
        if (k === "SetAppearance") {
          if (window.failAppearance) throw Error("无效的外观设置");
          window.savedAppearance = args[0];
          return;
        }
        if (k === "SetLanguage") {
          const tag = args[0];
          return (data.Language = {
            Locale: tag || "zh-Hans",
            Choice: tag,
            Messages: catalogs[tag] || null,
          });
        }
        if (k === "MenuState" && window.issue)
          return {
            ...structuredClone(data.MenuState),
            Issue: window.issue,
            Source: window.source,
            Trusted: window.source === "accessibility",
          };
        if (k === "RequestMenuAccess")
          throw Error("系统仍未允许读取控制中心列表");
        if (k === "GrantMenuFile") {
          if (window.cancelPicker) return false;
          window.issue = "";
          return true;
        }
        if (k === "SaveLayout") {
          const prevIds = new Set(
            data.MenuState.Layout.Groups.flatMap((g) => g.IDs),
          );
          const next = args[0];
          next.FoldSwitch = !!data.MenuState.Layout.FoldSwitch;
          const nextIds = next.Groups.flatMap((g) => g.IDs);
          data.MenuState.Layout = next;
          if (data.MenuState.SwitchOn && !data.MenuState.Preview) {
            const added = nextIds.filter((id) => !prevIds.has(id));
            for (const id of added) {
              if (!data.MenuState.Managed.includes(id)) {
                data.MenuState.Managed.push(id);
                if (!data.MenuState.Folded.includes(id))
                  data.MenuState.Folded.push(id);
              }
            }
          }
          data.MenuState.Managed = data.MenuState.Managed.filter((id) =>
            nextIds.includes(id),
          );
          data.MenuState.Folded = data.MenuState.Folded.filter((id) =>
            nextIds.includes(id),
          );
        }
        if (k === "RenameGroup") {
          const [oldName, newName] = args;
          for (const g of data.MenuState.Layout.Groups) {
            if (g.Name === oldName) g.Name = newName;
          }
          if (data.MenuState.Layout.StartupGroups) {
            data.MenuState.Layout.StartupGroups =
              data.MenuState.Layout.StartupGroups.map((n) =>
                n === oldName ? newName : n,
              );
          }
          for (const r of data.Automations.Rules) {
            if (r.Group === oldName) r.Group = newName;
          }
        }
        if (k === "MenuAction" && ["repair", "retry"].includes(args[0])) {
          const state = data.MenuState;
          state.StillVisible = state.StillVisible.filter((id) => id !== args[1]);
          state.Repairable = state.Repairable.filter((id) => id !== args[1]);
          state.Folded.push(args[1]);
          return;
        }
        if (k === "MenuAction" || k === "OpenOriginal") {
          let act = args[0];
          const state = data.MenuState;
          if (act === "switch") {
            act = state.Preview
              ? "restore"
              : state.SwitchOn || state.Managed.length
                ? "switchOff"
                : "switchOn";
          }
          const preview = act === "preview";
          state.Preview = preview ? args[1] : "";
          state.Remaining = preview ? 15 : 0;
          if (act === "switchOn") {
            state.SwitchOn = true;
            state.Layout.FoldSwitch = true;
            state.Managed = state.Layout.Groups.flatMap((g) => g.IDs);
          } else if (act === "switchOff" || act === "restore") {
            state.SwitchOn = false;
            state.Layout.FoldSwitch = false;
            state.Managed = [];
          } else if (act === "fold") {
            state.SwitchOn = true;
            state.Layout.FoldSwitch = true;
            state.Managed = state.Layout.Groups.flatMap((g) => g.IDs);
          } else {
            state.Managed = preview
              ? [args[1]]
              : act === "foldOne"
                ? [args[1]]
                : [];
          }
          state.StillVisible =
            act === "fold" ? ["test.Telegram", "test.Notes"] : [];
          state.Repairable = state.StillVisible.slice(0, 1);
          state.Folded = state.Managed.filter(
            (id) => !state.StillVisible.includes(id),
          );
        }
        if (k === "License") return structuredClone(window.testLicense);
        if (["SaveRules","RunOnce","RunRule","SwitchRule"].includes(k) &&
            window.testLicense.Tier !== "local" && !window.testLicense.Pro)
          throw Error("此功能需要 Pro 许可或开启 14 天免费试用");
        if (k === "StartTrial")
          window.testLicense = {
            Tier: "trial",
            Pro: true,
            DaysLeft: 14,
            TrialEnd: Math.floor(Date.now() / 1000) + 1209600,
          };
        if (k === "ActivateLicense") {
          window.testLicense = {
            Tier: "pro",
            Pro: true,
            Order: "MV-2026-DEMO",
            Major: 1,
          };
          return structuredClone(window.testLicense);
        }
        if (k === "RunRule" || k === "SwitchRule")
          data.Automations.Active = args[0] + 1;
        if (k === "RunOnce") {
          data.Automations.Rules.push(args[0]);
          data.Automations.Temporary = true;
          data.Automations.Active = data.Automations.Rules.length;
        }
        if (k === "StopScene") {
          if (data.Automations.Temporary) data.Automations.Rules.pop();
          data.Automations.Temporary = false;
          data.Automations.Active = 0;
        }
        if (k === "KeepClips") data.Tools.Keep = args[0];
        if (k === "SaveRules") data.Automations.Rules = args[0];
        if (k === "Save") data.Settings = { Mode: args[0], Pins: args[1] };
        if (k === "Latency") return 5.25;
        if (k === "CaptureText") data.Tools.Clips = ["普通测试文本"];
        if (k === "ClearClips") data.Tools.Clips = [];
        if (k === "CopyText" || k === "Open") return null;
        if (k === "Diagnostics")
          return "Menvia 0.1.3 (darwin)\nSource: preferences\nIssue: none";
        if (k === "QuitProcess") {
          data.Processes = data.Processes.filter((x) => x.PID !== args[0]);
          return null;
        }
        if (k === "ScanState" && window.largeGroup) {
          window.largeGroup = false;
          data.ScanState.Duplicates = [{
            Files: Array.from({length: 102}, (_, i) => "/test/extra-" + i),
            Size: 100,
          }];
        }
        if (k === "TrashScanItems") {
          if (args[0].length > 100) throw Error("oversized trash request");
          const rm = new Set(args[0]);
          data.ScanState.Duplicates = data.ScanState.Duplicates.map((g) => ({
            ...g,
            Files: g.Files.filter((f) => !rm.has(f)),
          })).filter((g) => g.Files.length > 1);
          data.ScanState.Reclaimable = 0;
          return rm.size;
        }
        if (k === "InspectApp")
          return {
            App: rows.find((x) => x.Path === args[0]),
            CanRemove: false,
            Files: ["/Users/demo/Library/Caches/test.WeChat"],
            Sizes: { "/Users/demo/Library/Caches/test.WeChat": 12400000 },
          };
        if (k === "ChangeLogin" || k === "RemoveApp")
          throw Error("unexpected action");
        if (k === "SnapshotSince") {
          const snap = data.Snapshot;
          if (args[1] !== snap.Sequence) throw Error("outdated snapshot cursor");
          const point = { ...snap.History.at(-1), At: snap.History.at(-1).At + 2 };
          snap.Sequence++;
          snap.History.push(point);
          return structuredClone({ ...snap, History: [point] });
        }
        if (k === "CleanScanUpdate") {
          if (args[0] !== 7) throw Error("unexpected scan progress token");
          if (window.pendingReads > 0) {
            window.pendingReads--;
            return null;
          }
          return structuredClone(data.CleanState);
        }
        if (k === "CleanState" && window.pendingReads > 0) {
          window.pendingReads--;
          return {
            ...structuredClone(data.CleanState),
            Progress: 7,
            Report: {
              Phase: "扫描中", Current: "junk", DoneModules: 0,
              TotalModules: 8, Categories: [], ScannedAt: 0,
            },
          };
        }
        if (k === "StartCleanScan") {
          // Exercise an unchanged progress response before completion.
          window.pendingReads = 2;
          const cats = [
            {
              ID: "junk",
              Status: "done",
              Error: "",
              Count: 2,
              Skipped: 0,
              TotalBytes: 72000000,
              SafeBytes: 72000000,
              Truncated: false,
              Items: [
                {
                  ID: "c-junk-user",
                  Category: "junk",
                  Name: "com.example.Foo",
                  Path: "/Users/demo/Library/Caches/com.example.Foo",
                  Target: "/Users/demo/Library/Caches/com.example.Foo",
                  ExcludeKey: "/Users/demo/Library/Caches/com.example.Foo",
                  Risk: "safe",
                  Confidence: "",
                  Scope: "user",
                  Action: "trash",
                  ReasonKey: "应用缓存",
                  Label: "",
                  Program: "",
                  LaunchState: "",
                  Size: 54000000,
                  ModTime: 0,
                  Count: 0,
                  Running: false,
                  Pro: false,
                  Privileged: false,
                  CanToggle: false,
                  Old: false,
                },
                {
                  ID: "c-junk-sys",
                  Category: "junk",
                  Name: "com.example.Sys",
                  Path: "/Library/Caches/com.example.Sys",
                  Target: "/Library/Caches/com.example.Sys",
                  ExcludeKey: "/Library/Caches/com.example.Sys",
                  Risk: "safe",
                  Confidence: "",
                  Scope: "system",
                  Action: "remove",
                  ReasonKey: "系统缓存",
                  Label: "",
                  Program: "",
                  LaunchState: "",
                  Size: 18000000,
                  ModTime: 0,
                  Count: 0,
                  Running: false,
                  Pro: true,
                  Privileged: true,
                  CanToggle: false,
                  Old: false,
                },
              ],
            },
            {
              ID: "leftovers",
              Status: "done",
              Error: "",
              Count: 2,
              Skipped: 0,
              TotalBytes: 34000000,
              SafeBytes: 0,
              Truncated: false,
              Items: [
                {
                  ID: "c-left-high",
                  Category: "leftovers",
                  Name: "com.removed.App",
                  Path: "/Users/demo/Library/Application Support/com.removed.App",
                  Target:
                    "/Users/demo/Library/Application Support/com.removed.App",
                  ExcludeKey:
                    "/Users/demo/Library/Application Support/com.removed.App",
                  Risk: "review",
                  Confidence: "high",
                  Scope: "user",
                  Action: "trash",
                  ReasonKey: "精确匹配已卸载应用",
                  Label: "",
                  Program: "",
                  LaunchState: "",
                  Size: 22000000,
                  ModTime: 0,
                  Count: 0,
                  Running: false,
                  Pro: true,
                  Privileged: false,
                  CanToggle: false,
                  Old: false,
                },
                {
                  ID: "c-left-low",
                  Category: "leftovers",
                  Name: "OldVendor",
                  Path: "/Users/demo/Library/Application Support/OldVendor",
                  Target: "/Users/demo/Library/Application Support/OldVendor",
                  ExcludeKey:
                    "/Users/demo/Library/Application Support/OldVendor",
                  Risk: "caution",
                  Confidence: "low",
                  Scope: "user",
                  Action: "trash",
                  ReasonKey: "疑似共享或厂商残留",
                  Label: "",
                  Program: "",
                  LaunchState: "",
                  Size: 12000000,
                  ModTime: 0,
                  Count: 0,
                  Running: false,
                  Pro: true,
                  Privileged: false,
                  CanToggle: false,
                  Old: false,
                },
              ],
            },
            {
              ID: "launch",
              Status: "done",
              Error: "",
              Count: 2,
              Skipped: 0,
              TotalBytes: 4096,
              SafeBytes: 2048,
              Truncated: false,
              Items: [
                {
                  ID: "c-launch-broken",
                  Category: "launch",
                  Name: "com.broken.agent",
                  Path: "/Users/demo/Library/LaunchAgents/com.broken.agent.plist",
                  Target:
                    "/Users/demo/Library/LaunchAgents/com.broken.agent.plist",
                  ExcludeKey:
                    "/Users/demo/Library/LaunchAgents/com.broken.agent.plist",
                  Risk: "safe",
                  Confidence: "",
                  Scope: "user",
                  Action: "trash",
                  ReasonKey: "指向的程序已不存在",
                  Label: "com.broken.agent",
                  Program: "/Applications/Missing.app/Contents/MacOS/Missing",
                  LaunchState: "broken",
                  Size: 2048,
                  ModTime: 0,
                  Count: 0,
                  Running: false,
                  Pro: true,
                  Privileged: false,
                  CanToggle: false,
                  Old: false,
                },
                {
                  ID: "c-launch-active",
                  Category: "launch",
                  Name: "com.example.agent",
                  Path: "/Users/demo/Library/LaunchAgents/com.example.agent.plist",
                  Target:
                    "/Users/demo/Library/LaunchAgents/com.example.agent.plist",
                  ExcludeKey:
                    "/Users/demo/Library/LaunchAgents/com.example.agent.plist",
                  Risk: "caution",
                  Confidence: "",
                  Scope: "user",
                  Action: "trash",
                  ReasonKey: "第三方后台代理",
                  Label: "com.example.agent",
                  Program: "/Applications/Example.app/Contents/MacOS/Helper",
                  LaunchState: "active",
                  Size: 2048,
                  ModTime: 0,
                  Count: 0,
                  Running: false,
                  Pro: true,
                  Privileged: false,
                  CanToggle: true,
                  Old: false,
                },
              ],
            },
            {
              ID: "developer",
              Status: "done",
              Error: "",
              Count: 1,
              Skipped: 0,
              TotalBytes: 240000000,
              SafeBytes: 240000000,
              Truncated: false,
              Items: [
                {
                  ID: "c-dev-dd",
                  Category: "developer",
                  Name: "Xcode DerivedData",
                  Path: "/Users/demo/Library/Developer/Xcode/DerivedData",
                  Target: "/Users/demo/Library/Developer/Xcode/DerivedData",
                  ExcludeKey: "/Users/demo/Library/Developer/Xcode/DerivedData",
                  Risk: "safe",
                  Confidence: "",
                  Scope: "user",
                  Action: "trash",
                  ReasonKey: "开发构建与包缓存",
                  Label: "",
                  Program: "",
                  LaunchState: "",
                  Size: 240000000,
                  ModTime: 0,
                  Count: 0,
                  Running: false,
                  Pro: true,
                  Privileged: false,
                  CanToggle: false,
                  Old: false,
                },
              ],
            },
            {
              ID: "browser",
              Status: "done",
              Error: "",
              Count: 1,
              Skipped: 0,
              TotalBytes: 96000000,
              SafeBytes: 0,
              Truncated: false,
              Items: [
                {
                  ID: "c-browser-chrome",
                  Category: "browser",
                  Name: "Chrome 缓存",
                  Path: "/Users/demo/Library/Caches/Google/Chrome",
                  Target: "/Users/demo/Library/Caches/Google/Chrome",
                  ExcludeKey: "/Users/demo/Library/Caches/Google/Chrome",
                  Risk: "safe",
                  Confidence: "",
                  Scope: "user",
                  Action: "trash",
                  ReasonKey: "浏览器缓存",
                  Label: "",
                  Program: "",
                  LaunchState: "",
                  Size: 96000000,
                  ModTime: 0,
                  Count: 0,
                  Running: true,
                  Pro: true,
                  Privileged: false,
                  CanToggle: false,
                  Old: false,
                },
              ],
            },
            {
              ID: "snapshots",
              Status: "done",
              Error: "",
              Count: 1,
              Skipped: 0,
              TotalBytes: 0,
              SafeBytes: 0,
              Truncated: false,
              Items: [
                {
                  ID: "c-snap-1",
                  Category: "snapshots",
                  Name: "com.apple.TimeMachine.2026-12-17-090000.local",
                  Path: "",
                  Target: "2026-12-17-090000",
                  ExcludeKey: "snapshot:2026-12-17-090000",
                  Risk: "caution",
                  Confidence: "",
                  Scope: "system",
                  Action: "snapshot",
                  ReasonKey: "本地时间机器快照",
                  Label: "",
                  Program: "",
                  LaunchState: "",
                  Size: -1,
                  ModTime: 0,
                  Count: 0,
                  Running: false,
                  Pro: true,
                  Privileged: true,
                  CanToggle: false,
                  Old: false,
                },
              ],
            },
            {
              ID: "trash_misc",
              Status: "done",
              Error: "",
              Count: 1,
              Skipped: 0,
              TotalBytes: 88000000,
              SafeBytes: 0,
              Truncated: false,
              Items: [
                {
                  ID: "c-misc-dmg",
                  Category: "trash_misc",
                  Name: "Installer.dmg",
                  Path: "/Users/demo/Downloads/Installer.dmg",
                  Target: "/Users/demo/Downloads/Installer.dmg",
                  ExcludeKey: "/Users/demo/Downloads/Installer.dmg",
                  Risk: "review",
                  Confidence: "",
                  Scope: "user",
                  Action: "trash",
                  ReasonKey: "下载目录安装包",
                  Label: "",
                  Program: "",
                  LaunchState: "",
                  Size: 88000000,
                  ModTime: 0,
                  Count: 0,
                  Running: false,
                  Pro: false,
                  Privileged: false,
                  CanToggle: false,
                  Old: true,
                },
              ],
            },
            {
              ID: "maintenance",
              Status: "done",
              Error: "",
              Count: 1,
              Skipped: 0,
              TotalBytes: 0,
              SafeBytes: 0,
              Truncated: false,
              Items: [
                {
                  ID: "c-maint-dns",
                  Category: "maintenance",
                  Name: "刷新 DNS 缓存",
                  Path: "",
                  Target: "flush_dns",
                  ExcludeKey: "",
                  Risk: "caution",
                  Confidence: "",
                  Scope: "system",
                  Action: "maintenance",
                  ReasonKey: "清除系统域名解析缓存",
                  Label: "",
                  Program: "",
                  LaunchState: "",
                  Size: -1,
                  ModTime: 0,
                  Count: 0,
                  Running: false,
                  Pro: true,
                  Privileged: true,
                  CanToggle: false,
                  Old: false,
                },
              ],
            },
          ];
          const target = args[0];
          const previous = data.CleanState.Report;
          data.CleanState.Report = {
            Generation: (previous.Generation ?? 0) + 1,
            Phase: "完成",
            Current: "",
            Error: "",
            ScannedAt: Math.floor(Date.now() / 1000),
            DoneModules: 8,
            TotalModules: 8,
            SkippedProtected: 0,
            NeedFDA: false,
            TotalBytes: 530004096,
            SafeBytes: 312002048,
            Categories: cats.map((cat) =>
              !target || cat.ID === target
                ? cat
                : (previous.Categories?.find((c) => c.ID === cat.ID) ?? {
                    ID: cat.ID,
                    Status: "unscanned",
                    Items: null,
                  }),
            ),
          };
          return null;
        }
        if (k === "StopCleanScan") {
          window.pendingReads = 0;
          data.CleanState.Report.Phase = "已取消";
          data.CleanState.Report.Categories =
            data.CleanState.Report.Categories.map(({ ID }) => ({
              ID,
              Status: "unscanned",
              Items: null,
            }));
          return null;
        }
        if (k === "RevealCleanItem") return null;
        if (k === "RunClean") {
          const ids = new Set(args[0]);
          const failures = [];
          if (window.failCleanItem && ids.delete(window.failCleanItem)) {
            failures.push({
              Name: "com.example.Foo",
              Path: "/Users/demo/Library/Caches/com.example.Foo",
              Error: "文件已变化，请重新扫描",
            });
          }
          const items = data.CleanState.Report.Categories.flatMap(
            (c) => c.Items ?? [],
          ).filter((it) => ids.has(it.ID));
          const isProNow =
            window.testLicense?.Tier === "local" ||
            window.testLicense?.Pro === true;
          if (!isProNow && items.some((it) => it.Pro))
            throw Error("此功能需要 Pro 许可或开启 14 天免费试用");
          let tc = 0,
            tb = 0,
            rc = 0,
            rb = 0,
            mc = 0;
          for (const it of items) {
            if (it.Action === "trash") {
              tc++;
              if (it.Size > 0) tb += it.Size;
            } else if (it.Action === "maintenance") mc++;
            else {
              rc++;
              if (it.Size > 0) rb += it.Size;
            }
          }
          for (const cat of data.CleanState.Report.Categories) {
            cat.Items = (cat.Items ?? []).filter((it) => !ids.has(it.ID));
            cat.Count = cat.Items.length;
            cat.TotalBytes = cat.Items.reduce(
              (s, x) => s + Math.max(0, x.Size),
              0,
            );
          }
          const res = {
            At: Math.floor(Date.now() / 1000),
            FreeChange: -1000000,
            TrashedCount: tc,
            TrashedBytes: tb,
            RemovedCount: rc,
            RemovedBytes: rb,
            MaintenanceCount: mc,
            FailedCount: failures.length,
            Failures: failures,
            Canceled: false,
          };
          data.CleanState.LastResult = res;
          return res;
        }
        if (k === "SaveCleanSettings") {
          data.CleanState.Settings.WatchUninstall = args[0];
          data.CleanState.Settings.PeriodicEnabled = args[1];
          data.CleanState.Settings.PeriodicDays = args[2];
          return null;
        }
        if (k === "IgnoreCleanItem") {
          for (const cat of data.CleanState.Report.Categories) {
            const found = cat.Items.find((x) => x.ID === args[0]);
            if (found?.ExcludeKey) {
              data.CleanState.Settings.Exclusions.push(found.ExcludeKey);
              cat.Items = cat.Items.filter((x) => x.ID !== args[0]);
              cat.Count = cat.Items.length;
            }
          }
          return null;
        }
        if (k === "RestoreCleanIgnore") {
          data.CleanState.Settings.Exclusions =
            data.CleanState.Settings.Exclusions.filter((x) => x !== args[0]);
          return null;
        }
        if (k === "ClearCleanHistory") {
          data.CleanState.History = [];
          data.CleanState.LastResult = null;
          return null;
        }
        if (k === "DismissCleanReminder") {
          data.CleanState.Pending = null;
          return null;
        }
        if (k === "ToggleLaunchItem") {
          for (const cat of data.CleanState.Report.Categories) {
            const it = cat.Items.find((x) => x.ID === args[0]);
            if (it) it.LaunchState = args[1] ? "active" : "disabled";
          }
          return null;
        }
        return structuredClone(data[k]);
      },
    };
  }, catalogs);
  const file = path.resolve("dist/index.html");
  await p.goto("file://" + file);
  const nav = async (i) => {
    const id = [
      "overview",
      "menu",
      "resource",
      "storage",
      "network",
      "energy",
      "apps",
      "tools",
      "auto",
      "settings",
      "clean",
    ][i];
    await p.locator('nav [data-view="' + id + '"]').click();
    assert.equal(
      await p.locator('nav [aria-current="page"]').getAttribute("data-view"),
      id,
    );
    await p.locator("main .card,main .hero").first().waitFor();
    await p.waitForTimeout(120);
  };
  const btn = (name) => p.getByRole("button", { name, exact: true }).first();
  for (const [w, h, theme] of [
    [1040, 714, "light"],
    [812, 570, "dark"],
  ]) {
    await p.setViewportSize({ width: w, height: h });
    await p.emulateMedia({ colorScheme: theme });
    for (let i = 0; i < 11; i++) {
      await nav(i);
      const dims = await p.evaluate(() =>
        [...document.querySelectorAll("main,.card,.stage,.shell")]
          .filter((e) => e.scrollWidth > e.clientWidth + 2)
          .map((e) => [e.className, e.scrollWidth, e.clientWidth]),
      );
      assert.deepEqual(
        dims,
        [],
        theme + " " + i + " overflow " + JSON.stringify(dims),
      );
      if (i === 1 || i === 8) {
        // Both photographs must decode from the offline bundle. In dark
        // appearance we use the vector artwork and icon-only presets instead.
        const panorama = await p.evaluate(async (menu) => {
          const target = document.querySelector(menu ? ".menuHero" : ".preset");
          const background = getComputedStyle(
            target,
            menu ? null : "::before",
          ).backgroundImage;
          const url = background.match(
            /url\("(data:image\/webp;base64,[^"]+)"\)/,
          )?.[1];
          if (!url) return false;
          const photo = new Image();
          photo.src = url;
          await photo.decode();
          return photo.naturalWidth === 3 * photo.naturalHeight;
        }, i === 1);
        assert.equal(
          panorama,
          theme === "light",
          "unexpected artwork on page " + i,
        );
      }
      await p.screenshot({ path: path.join(out, theme + i + ".png") });
      if (i === 0) {
        const chart = p.locator(".hero .chartWrap");
        const colors = new Set();
        for (const [metric, unit] of [
          ["memory", "GiB"],
          ["gpu", "%"],
          ["cpu", "%"],
        ]) {
          const tab = p.locator(`.metricPicker [data-metric="${metric}"]`);
          await tab.click();
          assert.equal(await tab.getAttribute("aria-pressed"), "true");
          await chart.hover();
          assert.ok(
            (await chart.locator(".chartTip b").innerText()).endsWith(unit),
          );
          colors.add(
            await chart
              .locator(".chartDot")
              .evaluate((el) => getComputedStyle(el).backgroundColor),
          );
        }
        assert.equal(
          colors.size,
          3,
          "Each chart metric needs a distinct color",
        );
        await p.locator(".chartInfo select").selectOption("150");
        assert.equal(await chart.locator(".chartTip").count(), 0);
        assert.equal(await p.locator(".chartInfo select").inputValue(), "150");
      }
    }
  }
  for (const [issue, source, title] of [
    ["format", "candidates", "控制中心列表格式无法识别"],
    ["readonly", "file", "菜单栏列表只读"],
    ["access", "accessibility", "检测到的菜单栏应用"],
    ["access", "candidates", "可能包含菜单栏图标的后台应用"],
  ]) {
    await p.evaluate(
      ([issue, source]) => Object.assign(window, { issue, source }),
      [issue, source],
    );
    await nav(1);
    await p.getByText(title, { exact: true }).waitFor();
    assert.equal(await p.locator(".preview .appRow").count(), 7);
    assert.equal(
      await p.locator(".group,.appRow button,[draggable=true]").count(),
      0,
    );
    assert.equal(
      await p
        .locator("main")
        .evaluate((e) => e.scrollWidth <= e.clientWidth + 1),
      true,
    );
    if (source === "candidates" && issue === "access") {
      await btn("辅助功能").waitFor();
      await p.screenshot({ path: path.join(out, "menu-access.png") });
      await p.emulateMedia({ colorScheme: "light" });
      await p.screenshot({
        path: path.join(out, "light-access.png"),
        animations: "disabled",
      });
      await btn("先看看效果").click();
      await btn("试收起一个图标").click();
      await p.getByText("已收起。点示例中的 M 找回图标。").waitFor();
      await btn("打开示例面板").click();
      assert.equal(await p.evaluate(() => window.records.some(([key]) => ["RequestMenuAccess","MenuAction","SaveLayout"].includes(key))), false);
      await p.screenshot({path:path.join(out,"menu-demo.png")});
      await btn("恢复图标").click();
      await btn("收起示例").click();
      await p.emulateMedia({ colorScheme: "dark" });
      await btn("允许读取").click();
      await p
        .getByRole("alert")
        .filter({ hasText: "系统仍未允许读取控制中心列表" })
        .waitFor();
      await p.evaluate(() => {
        window.cancelPicker = true;
      });
      await p.locator("details summary").click();
      await btn("选择应用列表文件").click();
      await p.locator(".preview").waitFor();
      await p.evaluate(() => {
        window.cancelPicker = false;
      });
      await btn("选择应用列表文件").click();
      await p.locator(".group").first().waitFor();
    }
    await nav(9);
  }
  assert.equal(
    await p.evaluate(() =>
      window.records.some(
        ([name]) => name === "MenuAction" || name === "SaveLayout",
      ),
    ),
    false,
  );
  assert.equal(await p.locator("nav button").count(), 11);
  const slider = p.getByRole("slider", { name: "背景透明度" });
  // Ask the browser to resolve color-mix() in its own color space.
  const backdropAlpha = () =>
    p.evaluate(() => {
      const ctx = document.createElement("canvas").getContext("2d");
      return [".stage", "aside", ".appearance"].map((selector) => {
        const style = getComputedStyle(document.querySelector(selector));
        if (style.opacity !== "1") throw Error("Unexpected content opacity");
        ctx.clearRect(0, 0, 1, 1);
        ctx.fillStyle = style.backgroundColor;
        ctx.fillRect(0, 0, 1, 1);
        return ctx.getImageData(0, 0, 1, 1).data[3];
      });
    });
  const opaque = [255, 255, 255];
  assert.ok((await backdropAlpha()).every((alpha) => alpha > 0 && alpha < 255));
  await btn("纯色").click();
  assert.equal(await slider.isDisabled(), true);
  assert.deepEqual(await backdropAlpha(), opaque);
  await btn("清透玻璃").click();
  await slider.press("Home");
  assert.deepEqual(await backdropAlpha(), opaque);
  await slider.press("End");
  assert.ok((await backdropAlpha()).every((alpha) => alpha > 0 && alpha < 255));
  await p.waitForFunction(() => window.savedAppearance?.Transparency === 100);
  await nav(0);
  await p.keyboard.press("Meta+,");
  await slider.waitFor();
  assert.equal(await slider.inputValue(), "100");
  await p.evaluate(() =>
    window.dispatchEvent(
      new CustomEvent("mygo:preferences", {
        detail: { reduceTransparency: true },
      }),
    ),
  );
  await p.getByText(/macOS 已开启/).waitFor();
  assert.deepEqual(await backdropAlpha(), opaque);
  assert.equal(await slider.isDisabled(), true);
  await p.evaluate(() =>
    window.dispatchEvent(
      new CustomEvent("mygo:preferences", {
        detail: { reduceTransparency: false },
      }),
    ),
  );
  await btn("恢复默认").click();
  await p.waitForFunction(
    () =>
      window.savedAppearance?.Material === "glass" &&
      window.savedAppearance?.Transparency === 55,
  );
  await p.evaluate(() => {
    window.failAppearance = true;
  });
  await btn("纯色").click();
  await p.getByText("无效的外观设置").waitFor();
  assert.equal(await btn("液态玻璃").getAttribute("aria-pressed"), "true");
  await p.evaluate(() => {
    window.failAppearance = false;
  });
  await p.locator(".toast").click();
  const { version } = JSON.parse(await fs.readFile("package.json", "utf8"));
  assert.equal(version, "0.1.3", "Expected Menvia 0.1.3");
  await p.getByText(version + " · macOS", { exact: true }).waitFor();
  await p.setViewportSize({ width: 1040, height: 714 });
  await p.emulateMedia({ colorScheme: "light" });
  await p.evaluate(() => {
    window.testMenu.Layout.Groups[0].IDs = [];
  });
  await nav(1);
  await p.locator(".pickFirst").waitFor();
  await p.screenshot({ path: path.join(out, "first-run.png") });
  await p.keyboard.press("Meta+f");
  assert.equal(
    await p
      .locator('input[type="search"]')
      .evaluate((el) => el === document.activeElement),
    true,
  );
  await p.locator('input[type="search"]').fill("Calendar");
  await btn("外观").click();
  await p.getByRole("dialog", { name: "外观" }).waitFor();
  await btn("清透玻璃").click();
  await slider.press("Home");
  await p.waitForFunction(() => window.savedAppearance?.Transparency === 0);
  const swatch = p.locator('[data-style="clear"] .miniWindow');
  const swatchColor = () =>
    swatch.evaluate((el) => getComputedStyle(el).backgroundColor);
  const solidSwatch = await swatchColor();
  const track = await slider.boundingBox();
  const centerY = track.y + track.height / 2;
  await p.mouse.move(track.x + 9, centerY);
  await p.mouse.down();
  await p.mouse.move(track.x + track.width * 0.78, centerY, { steps: 8 });
  const dragged = Number(await slider.inputValue());
  assert.ok(dragged >= 72 && dragged <= 83);
  assert.notEqual(await swatchColor(), solidSwatch);
  assert.equal(
    await p.locator(".transparency output").innerText(),
    dragged + "%",
  );
  await p.mouse.up();
  await p.waitForFunction(
    (v) => window.savedAppearance?.Transparency === v,
    dragged,
  );
  await p.screenshot({
    path: path.join(out, "appearance.png"),
    animations: "disabled",
  });
  await p.keyboard.press("Escape");
  await p.locator("#appearancePopover").waitFor({ state: "hidden" });
  assert.equal(
    await p.locator('input[type="search"]').inputValue(),
    "Calendar",
  );
  await btn("外观").click();
  await btn("恢复默认").click();
  await p.locator("h1").click();
  await p.locator("#appearancePopover").waitFor({ state: "hidden" });
  const foldSwitch = p.getByRole("switch", { name: "收纳开关" });
  await foldSwitch.click();
  await p.getByText("收纳已开启", { exact: true }).waitFor();
  await p.locator(".appRow button").first().click();
  await p.getByText(/已加入并自动折叠/).waitFor();
  assert.equal(await p.evaluate(() => window.testMenu.Managed.length), 1);
  await foldSwitch.click();
  await p.getByText("图标已展开", { exact: true }).waitFor();
  assert.equal(await p.evaluate(() => window.testMenu.Managed.length), 0);
  await btn("试收起 15 秒").click();
  await btn("展开并打开原菜单").waitFor();
  await p.getByText(/1[1-5] 秒后恢复/).waitFor();
  await p.screenshot({ path: path.join(out, "try-icon.png") });
  await btn("全部恢复").click();
  await btn("试收起 15 秒").click();
  await btn("展开并打开原菜单").click();
  await btn("试收起 15 秒").waitFor();
  await btn("保持收起").click();
  await btn("全部恢复").click();
  await p.getByLabel("点击收纳图标时").selectOption("app");
  await p.locator(".tile button").first().click();
  assert.equal(await p.evaluate(() => window.records.filter(([k])=>k==="ActivateCollected").at(-1)?.[1][0]),"test.Calendar");
  await p.getByLabel("点击收纳图标时").selectOption("menu");
  await p.locator(".tile button").first().click();
  await p.getByRole("switch",{name:"启动时收起 · 收纳"}).click();
  await p.waitForFunction(()=>window.testMenu.Layout.StartupGroups?.[0]==="收纳");
  await btn("登录时启动 Menvia").click();
  await p.waitForFunction(()=>document.activeElement?.getAttribute("aria-label")==="登录时启动");
  await btn("管理菜单栏").click();
  await p.waitForFunction(()=>document.activeElement?.getAttribute("aria-label")==="点击收纳图标时");
  assert.equal(await p.evaluate(()=>window.records.some(([key,values])=>key==="Login"&&values[0]!=="get")),false);
  await p.evaluate(() => {
    window.testMenu.Layout.Groups[0].IDs = ["test.Telegram", "test.Notes"];
  });
  await nav(9);
  await nav(1);
  await p.locator(".appRow").first().dragTo(p.locator(".group").first());
  await p.waitForFunction(
    () => document.querySelectorAll(".tile").length === 3,
  );
  await p.getByLabel("选择试收起的图标").selectOption("test.Notes");
  await btn("试收起 15 秒").click();
  await p.waitForFunction(()=>window.testMenu.Preview === "test.Notes");
  await btn("全部恢复").click();
  await p.locator(".tryMenu").getByTitle("关闭").click();
  await btn("全部折叠").click();
  await btn("暂时展开").waitFor();
  await p.getByText("已折叠 1", { exact: true }).waitFor();
  await p.locator(".menuIssues summary").click();
  await p.screenshot({ path: path.join(out, "menu-verification.png"), animations: "disabled" });
  assert.equal(await p.locator(".tile.folded").count(), 1);
  await btn("临时修复并折叠").click();
  await p.getByText("已折叠 2", { exact: true }).waitFor();
  assert.equal(await btn("临时修复并折叠").count(), 0);
  await btn("重试折叠").click();
  await p.getByText("已折叠 3", { exact: true }).waitFor();
  assert.deepEqual(await p.evaluate(() => window.records
    .filter(([method,args]) => method === "MenuAction" && ["retry","repair"].includes(args[0]))
    .map(([,args]) => args)), [["repair","test.Telegram"],["retry","test.Notes"]]);
  await btn("全部恢复").click();
  await btn("全部折叠").waitFor();
  await p.evaluate(() => {
    window.testMenu.Trusted = false;
    window.testMenu.Managed = ["test.Telegram"];
  });
  await p.getByTitle("刷新菜单栏").click();
  await p.getByText("部分图标尚未验证。", { exact: true }).waitFor();
  assert.equal(await p.locator(".tile.folded").count(), 0);
  assert.equal(await btn("重试折叠").count(), 0);
  await btn("全部恢复").click();
  await p.evaluate(() => { window.testMenu.Trusted = true; });
  await btn("新建分组").click();
  await p.getByPlaceholder("新分组名称").press("Escape");
  await btn("新建分组").click();
  await p.getByPlaceholder("新分组名称").fill("工作");
  await btn("新建分组").click();
  await p.locator(".group").nth(1).waitFor();
  await p.locator(".group").nth(1).getByTitle("重命名分组").click();
  await p.getByRole("textbox", { name: "重命名分组" }).press("Escape");
  await p.locator(".group").nth(1).getByText("工作").waitFor();
  await p.locator(".group").nth(1).getByTitle("重命名分组").click();
  await p.getByRole("textbox", { name: "重命名分组" }).fill("Team");
  await p.getByRole("button", { name: "保存", exact: true }).click();
  await p.locator(".group").nth(1).getByText("Team").waitFor();
  await p.locator(".group").nth(1).getByTitle("重命名分组").click();
  await p.getByRole("textbox", { name: "重命名分组" }).fill("工作");
  await p.getByRole("button", { name: "保存", exact: true }).click();
  await p.locator(".group").nth(1).getByText("工作").waitFor();
  await p.locator(".tile").first().dragTo(p.locator(".group").nth(1));
  await p.locator(".group").nth(1).locator(".tile").waitFor();
  await p.locator(".group").nth(1).locator(".moveGroup").selectOption("0");
  await p.waitForFunction(
    () =>
      document.querySelectorAll(".group")[0].querySelectorAll(".tile")
        .length === 3,
  );
  await nav(3);
  await btn("重复文件").click();
  await p.getByText("/test/b").waitFor();
  await btn("保留首份，其余选中").click();
  await btn("移到废纸篓 (1)").click();
  await p.getByText("当前没有已确认的重复文件。", { exact: true }).waitFor();
  await nav(0);
  await p.evaluate(() => { window.largeGroup = true; });
  await nav(3);
  await btn("重复文件").click();
  await btn("保留首份，其余选中").click();
  await btn("移到废纸篓 (101)").click();
  await p.getByText("当前没有已确认的重复文件。", { exact: true }).waitFor();
  assert.deepEqual(
    await p.evaluate(() => window.records.filter(([key]) => key === "TrashScanItems")
      .slice(-2).map(([, args]) => args[0].length)),
    [100, 1],
  );
  await nav(2);
  await p.keyboard.press("Meta+f");
  await p.keyboard.type("no-match");
  await p.getByText("没有匹配的进程").waitFor();
  await p.keyboard.press("Meta+f");
  await p.keyboard.type("Finder");
  await p.getByRole("button", { name: "结束进程" }).first().click();
  await nav(4);
  await btn("测试延迟").click();
  await p.getByText("5.25 ms", { exact: false }).first().waitFor();
  await nav(6);
  await p.locator(".appLine button").first().click();
  await p.getByText("可能的关联文件").waitFor();
  await nav(7);
  const keep = p.getByRole("switch", { name: "在本机保留收藏" });
  for (const value of ["true", "false"]) {
    p.once("dialog", (d) => d.accept());
    await keep.click();
    await p.locator("[role=switch][aria-checked=" + value + "]").waitFor();
  }
  await btn("收录当前文本").click();
  await p.getByText("普通测试文本").waitFor();
  p.once("dialog", (dialog) => dialog.accept());
  await btn("清空").click();
  await nav(8);
  await btn("新增规则").click();
  await btn("保存规则").click();
  await btn("执行").click();
  await btn("结束场景").click();
  await p.getByTitle("置顶到快捷面板").first().click();
  await p.getByTitle("取消置顶").waitFor();
  await p.locator(".preset").nth(2).click();
  await p.getByText("保持屏幕和系统唤醒，按计时结束，不检测任务进度。").waitFor();
  await btn("仅运行一次").click();
  await btn("结束场景").waitFor();
  assert.equal(await p.evaluate(()=>window.testScenes.Temporary),true);
  await btn("结束场景").click();
  await p.locator(".preset").first().waitFor();
  assert.equal(await p.evaluate(()=>window.testScenes.Rules.length),1);
  assert.equal(await p.evaluate(()=>window.testScenes.Rules[0].Pinned),true);
  await p.locator(".preset").nth(1).click();
  await p.getByRole("textbox", { name: "场景名称" }).fill("Demo");
  await p.getByLabel("目标分组").selectOption("收纳");
  await p.screenshot({ path: path.join(out, "scene-edit.png") });
  await btn("保存规则").click();
  await p.getByText("Demo", { exact: true }).waitFor();
  await p.getByRole("button", { name: "执行", exact: true }).last().click();
  await btn("结束场景").waitFor();
  await p.screenshot({ path: path.join(out, "scene-live.png") });
  await btn("结束场景").click();
  await p.evaluate(() => {
    window.testLicense = { Tier: "free", CanTrial: true, Price:"¥68" };
  });
  await nav(9);
  assert.equal(
    await p.evaluate(
      () => window.records.filter(([k]) => k === "StartTrial").length,
    ),
    0,
  );
  await nav(8);
  await p.locator(".preset").nth(2).click();
  const draftField = p.getByRole("textbox", { name:"场景名称" });
  await draftField.fill("今晚下载");
  await nav(1);
  await btn("继续编辑场景").click();
  await draftField.waitFor();
  assert.equal(await draftField.inputValue(),"今晚下载");
  await btn("保存规则").click();
  const offer = p.locator(".licenseOffer");
  await offer.waitFor();
  await offer.getByText("购买 Pro · ¥68",{exact:true}).waitFor();
  await offer.getByRole("button",{name:/购买 Pro/}).click();
  assert.equal(await p.evaluate(()=>window.records.some(([k,args])=>k==="Open" && args[0]==="purchase")),true);
  assert.equal(await p.evaluate(()=>window.records.some(([k])=>k==="StartTrial")),false);
  await p.keyboard.press("Escape");
  await offer.waitFor({state:"detached"});
  assert.equal(await draftField.inputValue(),"今晚下载");
  await btn("保存规则").click();
  await offer.waitFor();
  await p.screenshot({path:path.join(out,"scene-trial.png"),animations:"disabled"});
  await offer.getByRole("button",{name:"开始 14 天免费试用"}).click();
  await offer.waitFor({state:"detached"});
  assert.equal(await draftField.inputValue(),"今晚下载");
  assert.equal(await p.evaluate(()=>window.testScenes.Rules.length),2);
  await btn("保存规则").click();
  await p.getByText("今晚下载",{exact:true}).waitFor();
  await p.evaluate(()=>window.dispatchEvent(new CustomEvent("navigate",{detail:"license"})));
  await p.getByRole("heading",{name:"离线许可",exact:true}).waitFor();
  assert.ok((await p.locator(".tierGrid").boundingBox()).y < 400);
  await p.getByText("试用中 · 剩余 14 天", { exact: true }).waitFor();
  await p.getByPlaceholder("粘贴激活码或许可文本").fill("MENVIA1-DEMO");
  await btn("激活许可").click();
  await p.getByText("订单 MV-2026-DEMO · v1", { exact: true }).waitFor();
  await p.evaluate(() => {
    window.testLicense = { Tier: "local" };
  });
  await nav(0);
  await p.evaluate(() =>
    window.testSnapshot.History.slice(-6).forEach((v) => (v.CPU = 90)),
  );
  await btn("刷新数据").click();
  await p.getByText("CPU 持续高负载", { exact: true }).waitFor();
  const sequence = await p.evaluate(() => window.testSnapshot.Sequence);
  await p.waitForFunction((seq) => window.testSnapshot.Sequence > seq, sequence);
  await p.getByText("CPU 持续高负载", { exact: true }).waitFor();
  await p.locator(".insight button").click();
  await p.locator(".proc:not(.procHead)").first().waitFor();
  assert.equal(await p.locator('.procHead button[aria-pressed="true"]').textContent(),"CPU ↓");
  assert.equal(await p.locator(".proc:not(.procHead) b").first().textContent(),"WindowServer");
  await nav(0);
  await p.evaluate(()=>{window.testSnapshot.Stats.Pressure="高"});
  await btn("刷新数据").click();
  await p.locator(".insight").getByText("内存压力升高").waitFor();
  await p.locator(".insight button").click();
  await p.locator(".proc:not(.procHead)").first().waitFor();
  assert.equal(await p.locator('.procHead button[aria-pressed="true"]').textContent(),"常驻内存 ↓");
  assert.equal(await p.locator(".proc:not(.procHead) b").first().textContent(),"MemoryExample");
  await p.evaluate(()=>{window.testSnapshot.Stats.Pressure="正常"});
  await nav(9);
  await p.locator(".chooseMode button").nth(2).click();
  await p.waitForFunction(() =>
    document
      .querySelectorAll(".chooseMode button")[2]
      .classList.contains("selected"),
  );
  await p.setViewportSize({ width: 1040, height: 714 });
  await p.emulateMedia({ colorScheme: "light" });
  await nav(10);
  await p.getByText("覆盖 8 类深度清理模块", { exact: true }).waitFor();
  await p.getByText("DemoApp", { exact: false }).first().waitFor();
  await p.screenshot({ path: path.join(out, "clean-start.png") });
  await btn("扫描 开发者与包缓存").click();
  await p.getByRole("progressbar", { name: "扫描中" }).waitFor();
  await btn("取消扫描").click();
  await p.getByRole("heading", { name: "已取消" }).waitFor();
  assert.equal(await p.locator(".cleanBar").count(), 0);
  await btn("立即扫描").click();
  await p.getByText("com.removed.App", { exact: true }).waitFor();
  assert.ok(await p.evaluate(() =>
    window.records.filter(([k]) => k === "CleanScanUpdate").length >= 2,
  ), "unchanged progress must keep polling until completion");
  assert.equal(await p.getByText("未扫描", { exact: true }).count(), 7);
  assert.deepEqual(
    await p.evaluate(() =>
      window.records
        .filter(([k]) => k === "StartCleanScan")
        .slice(-2)
        .map(([, args]) => args[0]),
    ),
    ["developer", "leftovers"],
  );
  await btn("扫描全部").click();
  await btn("取消扫描").waitFor();
  await p.getByText("com.example.Foo", { exact: true }).waitFor();
  assert.equal(
    await p.getByRole("checkbox", { name: "选择 Chrome 缓存" }).isDisabled(),
    true,
  );
  assert.equal(
    await p.getByRole("checkbox", { name: "选择 com.example.Foo" }).isChecked(),
    true,
  );
  assert.equal(
    await p.getByRole("checkbox", { name: "选择 com.removed.App" }).isChecked(),
    false,
  );
  assert.equal(
    await p
      .locator(".cleanSub")
      .evaluate((el) => el instanceof HTMLDetailsElement && !el.open),
    true,
  );
  const checkItem = (name) =>
    p.getByRole("checkbox", { name: "选择 " + name, exact: true });
  assert.equal(await checkItem("com.example.Sys").isChecked(), false);
  assert.equal(await checkItem("com.broken.agent").isChecked(), false);
  assert.equal(await p.locator(".cleanAccordion input:checked").count(), 2);
  await p.keyboard.press("Meta+f");
  const search = p.getByRole("searchbox");
  assert.ok(await search.evaluate((el) => el === document.activeElement));
  await search.fill("/library/caches/COM.EXAMPLE.SYS");
  assert.equal(await p.locator(".cleanAccordion .cleanRow").count(), 1);
  await checkItem("com.example.Sys").check();
  await p.locator(".cleanBar").getByText("需管理员授权").waitFor();
  await btn("核对全部已选 (3)").click();
  assert.equal(await p.locator(".cleanAccordion .cleanRow").count(), 3);
  assert.equal(
    await p.evaluate(() => window.records.some(([k]) => k === "RunClean")),
    false,
  );
  await btn("清除筛选").click();
  await p.locator(".cleanBar").getByRole("button",{name:"仅选低风险项"}).click();
  assert.equal(await checkItem("com.example.Sys").isChecked(), false);
  await search.fill("missing match");
  await p.getByText("没有匹配的项目").waitFor();
  await btn("清除筛选").click();
  await btn("大项优先").click();
  assert.equal(
    await p.locator(".cleanGroupTitle").first().textContent(),
    "开发者与包缓存",
  );
  await btn("大项优先").click();
  await btn("折叠全部").click();
  await btn("展开全部").waitFor();
  await btn("展开全部").click();
  await btn("折叠全部").waitFor();
  await p.waitForTimeout(220);
  await p.locator("main").evaluate((main) => (main.scrollTop = 0));
  await p.screenshot({ path: path.join(out, "clean-light.png") });
  await p.emulateMedia({ colorScheme: "dark" });
  await p.waitForTimeout(220);
  await p.screenshot({ path: path.join(out, "clean-dark.png") });
  await p.emulateMedia({ colorScheme: "light" });
  await p.evaluate(() => {
    window.testLicense = { Tier: "free", Pro: false, CanTrial: true };
  });
  await nav(0);
  await nav(10);
  await p
    .locator(".cleanGroup")
    .nth(3)
    .getByRole("button", { name: "全选本组" })
    .click();
  await p
    .getByText("此功能需要 Pro", { exact: true })
    .waitFor();
  await p.evaluate(() => {
    window.testLicense = { Tier: "local" };
  });
  await nav(0);
  await nav(10);
  await p.evaluate(() => {
    window.failCleanItem = "c-junk-user";
  });
  await p.locator(".cleanBar button.danger").click();
  await p.getByText("最近一次清理结果", { exact: true }).waitFor();
  await p.locator(".spaceDelta").getByText(/磁盘可用空间变化.*−1/).waitFor();
  assert.deepEqual(
    await p.evaluate(
      () => window.records.find(([k]) => k === "RunClean")[1][0],
    ),
    ["c-junk-user", "c-dev-dd"],
  );
  await p
    .locator(".cleanFailList")
    .getByText(/文件已变化，请重新扫描/)
    .waitFor();
  assert.equal(await checkItem("com.example.Foo").isChecked(), false);
  assert.equal(await checkItem("Xcode DerivedData").count(), 0);
  await btn("忽略").click();
  await p.waitForFunction(() => !document.body.innerText.includes("DemoApp"));
  await p.setViewportSize({ width: 812, height: 570 });
  for (const [tag, messages] of Object.entries(catalogs)) {
    await nav(9);
    await p.locator("#language").selectOption(tag);
    await p.waitForFunction(
      (tag) => document.documentElement.lang === tag,
      tag,
    );
    await p
      .getByRole("heading", { name: messages["设置"], exact: true })
      .first()
      .waitFor();
    for (let i = 0; i < 11; i++) {
      await nav(i);
      if (tag === "de" && [1, 8, 9].includes(i)) {
        await p.screenshot({
          path: path.join(out, "compact-de-" + i + ".png"),
        });
      }
      if (i === 8) {
        const fits = await p.locator(".preset").evaluateAll(
          (cards) =>
            cards.length === 4 &&
            cards.every((card) => {
              const label = card.querySelector("b").getBoundingClientRect();
              const arrow = card.lastElementChild.getBoundingClientRect();
              return (
                parseFloat(getComputedStyle(card, "::before").width) >=
                  card.clientWidth - 1 &&
                label.right <= arrow.left + 1 &&
                arrow.top >= label.top &&
                arrow.bottom <= label.bottom
              );
            }),
        );
        assert.ok(fits, tag + " compact scene artwork and titles");
      }
      const issues = await p.evaluate(() => {
        const overflow = [
          ...document.querySelectorAll(
            "main,.card,.shell,nav button,.chooseMode button,.stage",
          ),
        ]
          .filter((e) => e.scrollWidth > e.clientWidth + 2)
          .map((e) => e.className + " " + e.textContent.slice(0, 45));
        const unexpected = /[一-龥]/.test(
          document
            .querySelector("main")
            .innerText.replaceAll("工作", "")
            .replaceAll("今晚下载", "")
            .replaceAll("收纳", "")
            .replaceAll("简体中文", "")
            .replaceAll("繁體中文", "")
            .replaceAll("日本語", ""),
        );
        return { overflow, unexpected };
      });
      assert.deepEqual(
        issues.overflow,
        [],
        tag + " " + i + " " + JSON.stringify(issues.overflow),
      );
      if (!["zh-Hant", "ja"].includes(tag))
        assert.equal(
          issues.unexpected,
          false,
          tag + " " + i + " unexpected source label",
        );
    }
  }
  await nav(9);
  const calls = () =>
    p.evaluate(() => window.records.filter(([k]) => ["Snapshot", "QuickSnapshot", "SnapshotSince"].includes(k)).length);
  const before = await calls();
  await p.waitForTimeout(2200);
  assert.equal(await calls(), before, "settings should be idle");
  await p.locator("#language").selectOption("");
  await p.getByRole("heading", { name: "设置", exact: true }).waitFor();
  // Compact workflows are longer than their landing pages. Exercise each
  // state in every locale, with the same layout minimum as the native app.
  const checkFlow = async (tag,step) => {
    const broken = await p.evaluate(() =>
      [...document.querySelectorAll("main,header,.card,.menuHero,.welcomeSteps,.scenePreview,.licenseOffer,.demoGroup,.menuDemo,.trialStart,.licenseForm")]
        .filter(el=>el.scrollWidth>el.clientWidth+2)
        .map(el=>el.className+" "+el.textContent.slice(0,45))
    );
    assert.deepEqual(broken,[],tag+" "+step+" overflow");
  };
  for (const [tag,messages] of Object.entries({"zh-Hans":{},...catalogs})) {
    const label = (key)=>messages[key]||key;
    await nav(9);
    await p.locator("#language").selectOption(tag);
    await p.waitForFunction((tag)=>document.documentElement.lang===tag,tag);
    await p.evaluate(()=>{
      window.testLicense = { Tier:"free", CanTrial:true, Price:"¥68" };
      window.testMenu.Layout.Groups=[{Name:"收纳",IDs:[]}];
      window.issue="access";
      window.source="candidates";
    });
    await nav(1);
    await btn(label("先看看效果")).click();
    await btn(label("试收起一个图标")).click();
    await btn(label("打开示例面板")).click();
    await checkFlow(tag,"demo");
    await p.evaluate(()=>{window.issue=""});
    await btn(label("重试")).click();
    await p.locator(".pickFirst").waitFor();
    await checkFlow(tag,"first icon");
    await p.locator(".appRow button").first().click();
    await btn(label("试收起 15 秒")).click();
    await p.locator(".tryMenu").waitFor();
    await checkFlow(tag,"preview");
    await btn(label("全部恢复")).click();
    await nav(8);
    await p.locator(".preset").nth(1).click();
    await p.locator(".scenePreview button.primary:enabled").waitFor();
    await checkFlow(tag,"meeting");
    await p.locator(".scenePreview button.primary").click();
    await p.locator(".licenseOffer .trialStart").first().waitFor();
    await checkFlow(tag,"trial");
    const trialButton=await p.locator(".licenseOffer .trialStart .primary").boundingBox();
    assert.ok(trialButton.y>=0&&trialButton.y+trialButton.height<=570,tag+" trial button outside viewport");
    if(tag==="de") await p.screenshot({path:path.join(out,"trial-de.png")});
    await p.keyboard.press("Escape");
    await p.locator(".licenseOffer").waitFor({state:"detached"});
    await p.locator(".sceneEditor .head button").click();
  }
  assert.equal(await p.evaluate(()=>window.records.filter(([k])=>k==="StartTrial").length),1);
  assert.deepEqual(errors, []);
  console.log(
    "99 layouts + 40 compact workflow checks, deep clean, material switching, transparency, first run, preview, group moves, privacy, scenes, trial, pressure, localization and idle polling passed",
  );
} finally {
  await browser.close();
}

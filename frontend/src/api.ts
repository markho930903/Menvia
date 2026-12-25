import { message, language } from "./i18n";
import { useCallback, useEffect, useRef, useState } from "react";
export type App = {
  Name: string;
  ID: string;
  Icon: string;
  Path: string;
  Running: boolean;
  Allowed: boolean;
};
export type Group = { Name: string; IDs: string[] };
export type Layout = {
  Groups: Group[];
  Shortcut: boolean;
  Delay: number;
  Click?: "app" | "menu";
  StartupGroups?: string[] | null;
  FoldSwitch?: boolean;
};
export type Menu = {
  Source: "preferences" | "accessibility" | "candidates" | "file";
  Issue: "" | "access" | "readonly" | "format";
  Apps: App[];
  Layout: Layout;
  Managed: string[] | null;
  Folded: string[] | null;
  StillVisible: string[] | null;
  Repairable: string[] | null;
  Checking: boolean;
  NeedsRestore?: boolean;
  SwitchOn?: boolean;
  Remaining: number;
  Preview?: string;
  Trusted: boolean;
  Warning: string;
};
export type Prefs = { Mode: string; Pins: string[] };
export type Row = { Path: string; Size: number };
export type Scan = {
  Root: string;
  Phase: string;
  Count: number;
  Total: number;
  Skipped: number;
  Hashed: number;
  Error: string;
  Largest: Row[];
  Directory: Row[];
  Cache: Row[];
  Reclaimable: number;
  Duplicates: { Files: string[]; Size: number }[];
};
export type Rule = {
  Pinned?: boolean;
  Name?: string;
  Group?: string;
  Revert?: boolean;
  Enabled: boolean;
  When: string;
  Mode: string;
  Menu: string;
  Minutes: number;
  Threshold: number;
};
export type Process = {
  Name: string;
  CPU: number;
  RSS: number;
  PID: number;
  CanQuit?: boolean;
};
export type LicenseInfo = {
  Tier: string;
  Pro?: boolean;
  CanTrial?: boolean;
  ClockIssue?: boolean;
  TrialEnd?: number;
  DaysLeft?: number;
  Order?: string;
  Major?: number;
  Price?: string;
};
export type ToolState = {
  Keep: boolean;
  Legacy: boolean;
  AwakeUntil: number;
  Clips: string[];
  Color: string;
};
export type Point = {
  At: number;
  CPU: number;
  Memory: number;
  GPU: number;
  Temp: number;
  Up: number;
  Down: number;
  Level: number;
  Watts: number;
};
export type Snapshot = {
  Stats: {
    CPU: number;
    RAM: number;
    Used: number;
    Compressed: number;
    Wired: number;
    Pressure: string;
    Disk: number;
    Free: number;
  };
  Sensors: {
    GPU: number;
    Temperature: number;
    Sensor: string;
    Thermal: string;
    Level: number;
    Cycles: number;
    Health: number;
    Charging: boolean;
    AC: boolean;
    Battery: boolean;
    Watts: number;
    Network: string;
  };
  Down: number;
  Up: number;
  History: Point[];
  Sequence: number;
  Received: number;
  Sent: number;
  Since: number;
  Warning: string;
};
export type CleanItem = {
  ID: string;
  Category: string;
  Name: string;
  Path: string;
  Target: string;
  ExcludeKey: string;
  Risk: "safe" | "review" | "caution";
  Confidence: "high" | "low" | "";
  Scope: "user" | "system";
  Action: "trash" | "remove" | "snapshot" | "empty_trash" | "maintenance";
  ReasonKey: string;
  Label: string;
  Program: string;
  LaunchState: "" | "broken" | "orphaned" | "active" | "disabled";
  Size: number;
  ModTime: number;
  Count: number;
  Running: boolean;
  Pro: boolean;
  Privileged: boolean;
  CanToggle: boolean;
  Old: boolean;
};
export type CleanCategory = {
  ID: string;
  Status: "unscanned" | "pending" | "scanning" | "done" | "error";
  ScannedAt: number;
  Error: string;
  Count: number;
  Skipped: number;
  TotalBytes: number;
  SafeBytes: number;
  Items: CleanItem[];
  Truncated: boolean;
};
export type CleanReport = {
  Phase: string;
  Current: string;
  Error: string;
  ScannedAt: number;
  Generation?: number;
  DoneModules: number;
  TotalModules: number;
  SkippedProtected: number;
  NeedFDA: boolean;
  TotalBytes: number;
  SafeBytes: number;
  Categories: CleanCategory[];
};
export type CleanSettings = {
  WatchUninstall: boolean;
  PeriodicEnabled: boolean;
  PeriodicDays: number;
  PeriodicEnabledAt: number;
  LastCleanedAt: number;
  LastRemindedAt: number;
  Exclusions: string[];
  NotificationsSupported: boolean;
};
export type CleanHistoryEntry = {
  At: number;
  TrashedCount: number;
  TrashedBytes: number;
  RemovedCount: number;
  RemovedBytes: number;
  MaintenanceCount: number;
  FailedCount: number;
};
export type CleanReminder = {
  Kind: "uninstall" | "periodic";
  AppName: string;
  BundleID: string;
  Count: number;
  Bytes: number;
  Days: number;
  CreatedAt: number;
};
export type CleanFailure = {
  Name: string;
  Path: string;
  Error: string;
};
export type CleanRunResult = {
  FreeChange?: number;
  At: number;
  TrashedCount: number;
  TrashedBytes: number;
  RemovedCount: number;
  RemovedBytes: number;
  MaintenanceCount: number;
  FailedCount: number;
  Failures: CleanFailure[];
  Canceled: boolean;
};
export type CleanState = {
  Progress?: number;
  Report: CleanReport;
  Settings: CleanSettings;
  History: CleanHistoryEntry[];
  Pending?: CleanReminder | null;
  LastResult?: CleanRunResult | null;
};
declare global {
  interface Window {
    mygo: {
      preferences?: { reduceTransparency: boolean };
      on?: {
        (name: "mygo:locale", listener: () => void): () => void;
        (
          name: "mygo:preferences",
          listener: (prefs: { reduceTransparency: boolean }) => void,
        ): () => void;
      };
      call: (method: string, ...args: unknown[]) => Promise<unknown>;
    };
  }
}
export function call<T = void>(method: string, ...args: unknown[]) {
  return window.mygo.call("Control." + method, ...args) as Promise<T>;
}
export function tell(text: string) {
  window.dispatchEvent(new CustomEvent("toast", { detail: text }));
}
export function report(e: unknown) {
  tell(message(e));
}
export async function run(f: () => Promise<unknown>, success = "") {
  try {
    await f();
    if (success) tell(success);
  } catch (e) {
    report(e);
  }
}
export function go(id: string) {
  window.dispatchEvent(new CustomEvent("navigate", { detail: id }));
}
function sameStrings(a?: string[] | null, b?: string[] | null): boolean {
  if (a === b) return true;
  if (!a || !b || a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) if (a[i] !== b[i]) return false;
  return true;
}
function sameLayout(a: Layout, b: Layout): boolean {
  if (
    a.Shortcut !== b.Shortcut ||
    a.FoldSwitch !== b.FoldSwitch ||
    a.Delay !== b.Delay ||
    a.Click !== b.Click ||
    !sameStrings(a.StartupGroups, b.StartupGroups) ||
    a.Groups.length !== b.Groups.length
  ) {
    return false;
  }
  for (let i = 0; i < a.Groups.length; i++) {
    const x = a.Groups[i];
    const y = b.Groups[i];
    if (x.Name !== y.Name || !sameStrings(x.IDs, y.IDs)) return false;
  }
  return true;
}
function samePayload(method: string, prev: unknown, next: unknown): boolean {
  if (Object.is(prev, next)) return true;
  if (prev == null || next == null) return false;
  if (method === "MenuState") {
    const a = prev as Menu;
    const b = next as Menu;
    if (
      a.Source !== b.Source ||
      a.Issue !== b.Issue ||
      a.Trusted !== b.Trusted ||
      a.Remaining !== b.Remaining ||
      a.Preview !== b.Preview ||
      a.Warning !== b.Warning ||
      a.Checking !== b.Checking ||
      a.NeedsRestore !== b.NeedsRestore ||
      a.SwitchOn !== b.SwitchOn ||
      !sameStrings(a.Managed, b.Managed) ||
      !sameStrings(a.StillVisible, b.StillVisible) ||
      !sameStrings(a.Repairable, b.Repairable) ||
      !sameStrings(a.Folded, b.Folded) ||
      a.Apps?.length !== b.Apps?.length ||
      !sameLayout(a.Layout, b.Layout)
    ) {
      return false;
    }
    if (a.Apps && b.Apps) {
      for (let i = 0; i < a.Apps.length; i++) {
        const x = a.Apps[i];
        const y = b.Apps[i];
        if (
          x.ID !== y.ID ||
          x.Name !== y.Name ||
          x.Path !== y.Path ||
          x.Running !== y.Running ||
          x.Allowed !== y.Allowed ||
          Boolean(x.Icon) !== Boolean(y.Icon)
        ) {
          return false;
        }
      }
    }
    return true;
  }
  if (method === "Processes") {
    const a = prev as Process[];
    const b = next as Process[];
    if (a.length !== b.length) return false;
    for (let i = 0; i < a.length; i++) {
      if (
        a[i].PID !== b[i].PID ||
        a[i].CPU !== b[i].CPU ||
        a[i].RSS !== b[i].RSS ||
        a[i].CanQuit !== b[i].CanQuit ||
        a[i].Name !== b[i].Name
      ) {
        return false;
      }
    }
    return true;
  }
  if (method === "Snapshot" || method === "QuickSnapshot") {
    const a = prev as Snapshot;
    const b = next as Snapshot;
    const ah = a.History?.at(-1);
    const bh = b.History?.at(-1);
    return (
      a.Sequence === b.Sequence &&
      a.History?.length === b.History?.length &&
      ah?.At === bh?.At &&
      ah?.CPU === bh?.CPU &&
      ah?.Memory === bh?.Memory &&
      ah?.GPU === bh?.GPU &&
      a.Down === b.Down &&
      a.Up === b.Up &&
      a.Received === b.Received &&
      a.Sent === b.Sent &&
      a.Since === b.Since &&
      a.Warning === b.Warning &&
      a.Stats.CPU === b.Stats.CPU &&
      a.Stats.RAM === b.Stats.RAM &&
      a.Stats.Used === b.Stats.Used &&
      a.Stats.Compressed === b.Stats.Compressed &&
      a.Stats.Wired === b.Stats.Wired &&
      a.Stats.Pressure === b.Stats.Pressure &&
      a.Stats.Free === b.Stats.Free &&
      a.Stats.Disk === b.Stats.Disk &&
      a.Sensors.GPU === b.Sensors.GPU &&
      a.Sensors.Temperature === b.Sensors.Temperature &&
      a.Sensors.Sensor === b.Sensors.Sensor &&
      a.Sensors.Thermal === b.Sensors.Thermal &&
      a.Sensors.Level === b.Sensors.Level &&
      a.Sensors.Cycles === b.Sensors.Cycles &&
      a.Sensors.Health === b.Sensors.Health &&
      a.Sensors.AC === b.Sensors.AC &&
      a.Sensors.Charging === b.Sensors.Charging &&
      a.Sensors.Battery === b.Sensors.Battery &&
      a.Sensors.Watts === b.Sensors.Watts &&
      a.Sensors.Network === b.Sensors.Network
    );
  }
  if (
    method === "ToolStatus" ||
    method === "Settings" ||
    method === "Stats" ||
    method === "Automations" ||
    method === "License" ||
    method === "Login"
  ) {
    return JSON.stringify(prev) === JSON.stringify(next);
  }
  return false;
}
export function useData<T>(
  method: string,
  period: number | ((data: T) => number) = 0,
  ...args: unknown[]
) {
  const [data, setData] = useState<T>(),
    [error, fail] = useState(""),
    [index, bump] = useState(0);
  const params = JSON.stringify(args);
  const next = useCallback(() => bump((n) => n + 1), []);
  const last = useRef(method + params);
  useEffect(() => {
    let alive = true,
      running = false,
      timer: number;
    if (last.current !== method + params) {
      setData(undefined);
      last.current = method + params;
    }
    let delay = typeof period === "number" ? period : 0;
    let previous: T | undefined;
    async function read(initial: boolean): Promise<T> {
      if (!initial && previous !== undefined) {
        if (method === "CleanState") {
          const { Progress } = previous as CleanState;
          if (Progress)
            return (await call<T | null>("CleanScanUpdate", Progress)) ?? previous;
        }
        if (method === "Snapshot" || method === "QuickSnapshot") {
          const last = previous as Snapshot;
          const update = await call<Snapshot>("SnapshotSince", method === "Snapshot", last.Sequence);
          if (update.Since === last.Since && update.Sequence - last.Sequence === update.History.length)
            update.History = last.History.concat(update.History).slice(-300);
          return update as T;
        }
      }
      return call<T>(method, ...args);
    }
    async function poll(initial = false) {
      if (!method || running || (!initial && document.hidden)) return;
      running = true;
      try {
        const r = await read(initial);
        if (alive) {
          if (typeof period === "function") delay = period(r);
          if (method === "Snapshot" || method === "QuickSnapshot" || method === "CleanState")
            previous = r;
          setData((prev) => (samePayload(method, prev, r) ? prev : r));
          fail((prev) => (prev === "" ? prev : ""));
        }
      } catch (e) {
        if (alive) fail(message(e));
      }
      running = false;
      if (alive && delay > 0 && !document.hidden)
        timer = window.setTimeout(poll, delay);
    }
    const visibility = () => {
      clearTimeout(timer);
      if (!document.hidden) void poll(true);
    };
    if (period) document.addEventListener("visibilitychange", visibility);
    if (method === "License") window.addEventListener("license-updated", next);
    if (method === "MenuState") window.addEventListener("menu-refresh", next);
    void poll(true);
    return () => {
      document.removeEventListener("visibilitychange", visibility);
      if (method === "License")
        window.removeEventListener("license-updated", next);
      if (method === "MenuState")
        window.removeEventListener("menu-refresh", next);
      alive = false;
      clearTimeout(timer);
    };
  }, [method, period, index, params]);
  return { data, error, next, setData };
}
export const modes: Record<string, string> = {
  icon: "仅图标",
  cpu: "CPU 使用率",
  memory: "已用内存",
  gpu: "GPU 使用率",
  temperature: "传感器温度",
  disk: "磁盘可用空间",
  network: "下载速度",
  cpu_net: "CPU + ↓",
  battery: "电池电量",
};
export const last = (s: string) =>
  s
    .split("/")
    .at(-1)
    ?.replace(/\.app$/, "") ?? s;
export const pct = (n: number) =>
  Number.isFinite(n) && n >= 0 ? Math.round(n) + "%" : "—";
export const fixed = (n: number, d = 1) =>
  Number.isFinite(n) && n >= 0 ? n.toFixed(d) : "—";
export function bytes(n: number) {
  if (n < 0 || !Number.isFinite(n)) return "—";
  let i = 0;
  while (n >= 1000 && i < 4) {
    i++;
    n /= 1000;
  }
  return (
    n.toFixed(i === 0 || n > 100 ? 0 : 1) +
    " " +
    ["B", "KB", "MB", "GB", "TB"][i]
  );
}
export const rate = (n: number) => bytes(n) + "/s";
const unitFormatters = new Map<string, Intl.NumberFormat>();
const dateFormatters = new Map<string, Intl.DateTimeFormat>();

function getUnitFormatter(unit: "second" | "minute" | "hour") {
  const key = language.Locale + ":" + unit;
  let fmt = unitFormatters.get(key);
  if (!fmt) {
    fmt = new Intl.NumberFormat(language.Locale, {
      style: "unit",
      unit,
      unitDisplay: "short",
    });
    unitFormatters.set(key, fmt);
  }
  return fmt;
}

export function formatTime(unixSeconds: number) {
  const key = language.Locale + ":time";
  let fmt = dateFormatters.get(key);
  if (!fmt) {
    fmt = new Intl.DateTimeFormat(language.Locale, {
      hour: "2-digit",
      minute: "2-digit",
    });
    dateFormatters.set(key, fmt);
  }
  return fmt.format(new Date(unixSeconds * 1000));
}

export function formatDateTime(unixSeconds: number) {
  const key = language.Locale + ":datetime";
  let fmt = dateFormatters.get(key);
  if (!fmt) {
    fmt = new Intl.DateTimeFormat(language.Locale, {
      dateStyle: "medium",
      timeStyle: "short",
    });
    dateFormatters.set(key, fmt);
  }
  return fmt.format(new Date(unixSeconds * 1000));
}

export function duration(sec: number) {
  const fmt = (unit: "second" | "minute" | "hour", n: number) =>
    getUnitFormatter(unit).format(Math.max(0, Math.floor(n)));
  return sec < 60
    ? fmt("second", sec)
    : sec < 3600
      ? fmt("minute", sec / 60)
      : fmt("hour", sec / 3600) + " " + fmt("minute", (sec % 3600) / 60);
}

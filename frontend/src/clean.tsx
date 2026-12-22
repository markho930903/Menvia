import { tr, message } from "./i18n";
import { useEffect, useMemo, useRef, useState } from "react";
import {
  Archive,
  Clock,
  Eraser,
  ChevronRight,
  Search,
  EyeOff,
  FolderOpen,
  Globe,
  HardDrive,
  Layers,
  Power,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
  Sparkles,
  Square,
  Terminal,
  Trash2,
  Wrench,
} from "lucide-react";
import {
  bytes,
  call,
  formatDateTime,
  report as reportError,
  tell,
  useData,
  type CleanItem,
  type CleanCategory,
  type CleanRunResult,
  type CleanState,
  type LicenseInfo,
  type Snapshot,
} from "./api";
import { permanent, recommended, selectable, summarize } from "./cleanReview";
import { Btn, Hint, Jump, Load, Open, Pair, Panel, Toggle } from "./common";

function cleanLabel(key: string): string {
  switch (key) {
    case "扫描中":
      return tr("扫描中");
    case "完成":
      return tr("完成");
    case "已取消":
      return tr("已取消");
    case "失败":
      return tr("失败");
    case "应用缓存":
      return tr("应用缓存");
    case "应用日志":
      return tr("应用日志");
    case "崩溃与诊断报告":
      return tr("崩溃与诊断报告");
    case "系统缓存":
      return tr("系统缓存");
    case "系统日志":
      return tr("系统日志");
    case "陈旧临时文件":
      return tr("陈旧临时文件");
    case "QuickLook 缩略图":
      return tr("QuickLook 缩略图");
    case "精确匹配已卸载应用":
      return tr("精确匹配已卸载应用");
    case "疑似共享或厂商残留":
      return tr("疑似共享或厂商残留");
    case "指向的程序已不存在":
      return tr("指向的程序已不存在");
    case "关联应用已卸载":
      return tr("关联应用已卸载");
    case "第三方后台代理":
      return tr("第三方后台代理");
    case "已停用的后台代理":
      return tr("已停用的后台代理");
    case "开发构建与包缓存":
      return tr("开发构建与包缓存");
    case "浏览器缓存":
      return tr("浏览器缓存");
    case "邮件离线附件":
      return tr("邮件离线附件");
    case "通讯应用缓存":
      return tr("通讯应用缓存");
    case "本地时间机器快照":
      return tr("本地时间机器快照");
    case "废纸篓现有内容":
      return tr("废纸篓现有内容");
    case "下载目录安装包":
      return tr("下载目录安装包");
    case "目录视图元数据":
      return tr("目录视图元数据");
    case "失效的替身或链接":
      return tr("失效的替身或链接");
    case "清除系统域名解析缓存":
      return tr("清除系统域名解析缓存");
    case "重置损坏或陈旧的字体缓存":
      return tr("重置损坏或陈旧的字体缓存");
    case "修复「打开方式」重复项":
      return tr("修复「打开方式」重复项");
    case "QuickLook 缩略图缓存":
      return tr("QuickLook 缩略图缓存");
    case "Xcode 缓存":
      return tr("Xcode 缓存");
    case "模拟器缓存":
      return tr("模拟器缓存");
    case "Homebrew 缓存":
      return tr("Homebrew 缓存");
    case "npm 缓存":
      return tr("npm 缓存");
    case "pnpm 缓存":
      return tr("pnpm 缓存");
    case "Yarn 缓存":
      return tr("Yarn 缓存");
    case "Bun 缓存":
      return tr("Bun 缓存");
    case "pip 缓存":
      return tr("pip 缓存");
    case "uv 缓存":
      return tr("uv 缓存");
    case "Go 构建缓存":
      return tr("Go 构建缓存");
    case "Go 模块下载缓存":
      return tr("Go 模块下载缓存");
    case "Cargo 注册表缓存":
      return tr("Cargo 注册表缓存");
    case "Cargo Git 检出缓存":
      return tr("Cargo Git 检出缓存");
    case "CocoaPods 缓存":
      return tr("CocoaPods 缓存");
    case "Gradle 缓存":
      return tr("Gradle 缓存");
    case "Maven 本地仓库缓存":
      return tr("Maven 本地仓库缓存");
    case "Safari 缓存":
      return tr("Safari 缓存");
    case "Safari 容器缓存":
      return tr("Safari 容器缓存");
    case "Chrome 缓存":
      return tr("Chrome 缓存");
    case "Chrome Canary 缓存":
      return tr("Chrome Canary 缓存");
    case "Edge 缓存":
      return tr("Edge 缓存");
    case "Arc 缓存":
      return tr("Arc 缓存");
    case "Arc 容器缓存":
      return tr("Arc 容器缓存");
    case "Brave 缓存":
      return tr("Brave 缓存");
    case "Firefox 缓存":
      return tr("Firefox 缓存");
    case "邮件下载缓存":
      return tr("邮件下载缓存");
    case "Slack 缓存":
      return tr("Slack 缓存");
    case "Slack 容器缓存":
      return tr("Slack 容器缓存");
    case "Telegram 缓存":
      return tr("Telegram 缓存");
    case "微信容器缓存":
      return tr("微信容器缓存");
    case "系统废纸篓":
      return tr("系统废纸篓");
    case "刷新 DNS 缓存":
      return tr("刷新 DNS 缓存");
    case "清理系统字体缓存":
      return tr("清理系统字体缓存");
    case "重建启动服务索引":
      return tr("重建启动服务索引");
    default:
      return key;
  }
}

const moduleMeta = [
  {
    id: "junk",
    icon: Sparkles,
    proOnly: false,
    title: () => tr("系统与用户垃圾"),
    desc: () => tr("缓存、日志、崩溃报告、临时文件与缩略图"),
  },
  {
    id: "leftovers",
    icon: Layers,
    proOnly: true,
    title: () => tr("已卸载应用残留"),
    desc: () => tr("孤立容器、偏好设置与支持文件"),
  },
  {
    id: "launch",
    icon: Power,
    proOnly: true,
    title: () => tr("启动项与后台代理"),
    desc: () => tr("第三方 LaunchAgents 与 LaunchDaemons"),
  },
  {
    id: "developer",
    icon: Terminal,
    proOnly: true,
    title: () => tr("开发者与包缓存"),
    desc: () => tr("Xcode、Homebrew、npm、Go、Cargo 等缓存"),
  },
  {
    id: "browser",
    icon: Globe,
    proOnly: true,
    title: () => tr("浏览器与通讯缓存"),
    desc: () => tr("浏览器缓存与邮件离线附件，不动历史与密码"),
  },
  {
    id: "snapshots",
    icon: Clock,
    proOnly: true,
    title: () => tr("本地时间机器快照"),
    desc: () => tr("释放 APFS 本地快照占用的空间"),
  },
  {
    id: "trash_misc",
    icon: Archive,
    proOnly: false,
    title: () => tr("废纸篓与杂项"),
    desc: () => tr("废纸篓、旧安装包、目录视图文件与失效替身"),
  },
  {
    id: "maintenance",
    icon: Wrench,
    proOnly: true,
    title: () => tr("系统维护任务"),
    desc: () => tr("刷新 DNS、字体缓存与启动服务索引"),
  },
] as const;

function CleanRow({
  item,
  checked,
  disabled,
  isPro,
  onToggle,
  onReveal,
  onIgnore,
  onToggleLaunch,
}: {
  item: CleanItem;
  checked: boolean;
  disabled: boolean;
  isPro: boolean;
  onToggle: (checked: boolean) => void;
  onReveal: () => void;
  onIgnore: () => void;
  onToggleLaunch: (enable: boolean) => void;
}) {
  const blocked = !selectable(item, isPro) || disabled;
  return (
    <div className="fileRow cleanRow">
      <input
        type="checkbox"
        aria-label={tr("选择 {0}", cleanLabel(item.Name))}
        disabled={blocked}
        checked={checked}
        onChange={(e) => onToggle(e.target.checked)}
      />
      <div className="cleanItemMain">
        <div className="cleanItemTitle">
          <span title={item.Path || cleanLabel(item.Name)}>
            {cleanLabel(item.Name)}
          </span>
          {item.Count > 0 && (
            <small className="metaBadge">{tr("{0} 项", item.Count)}</small>
          )}
          {item.Old && <small className="metaBadge">{tr("7 天前")}</small>}
          {item.Running && <small className="runBadge">{tr("正在运行")}</small>}
          {item.Privileged && (
            <small className="metaBadge">{tr("需授权")}</small>
          )}
          {item.Pro && !isPro && <small className="metaBadge">Pro</small>}
          {item.Action !== "trash" && (
            <small
              className={
                "riskBadge " + (permanent(item) ? "caution" : "review")
              }
            >
              {item.Action === "empty_trash"
                ? tr("永久清空原有废纸篓")
                : permanent(item)
                  ? tr("永久删除")
                  : tr("系统维护任务")}
            </small>
          )}
          {item.Action === "trash" && (
            <small
              className={
                "riskBadge " + (recommended(item, isPro) ? "safe" : "review")
              }
            >
              {!selectable(item, isPro)
                ? tr("仅预览")
                : recommended(item, isPro)
                  ? tr("可移入废纸篓")
                  : item.Risk === "caution"
                    ? tr("谨慎")
                    : tr("需核对")}
            </small>
          )}
        </div>
        <div className="cleanItemSub">
          <span>{cleanLabel(item.ReasonKey)}</span>
          {item.Path && (
            <span className="cleanPath" dir="ltr" title={item.Path}>
              {item.Path}
            </span>
          )}
        </div>
      </div>
      <b>{item.Size >= 0 ? bytes(item.Size) : "—"}</b>
      {item.CanToggle && (
        <Btn
          kind="plain"
          disabled={blocked}
          onClick={() => onToggleLaunch(item.LaunchState === "disabled")}
        >
          {item.LaunchState === "disabled" ? tr("启用") : tr("停用")}
        </Btn>
      )}
      {item.Path && (
        <Btn
          kind="plain"
          title={tr("在访达中显示")}
          disabled={disabled}
          onClick={onReveal}
        >
          <FolderOpen />
        </Btn>
      )}
      {item.ExcludeKey && (
        <Btn
          kind="plain"
          title={tr("不再提示此项")}
          disabled={disabled}
          onClick={onIgnore}
        >
          <EyeOff />
        </Btn>
      )}
    </div>
  );
}

function Outcome({ result }: { result: CleanState["History"][number] }) {
  return (
    <div className="row wrap cleanOutcome">
      {result.TrashedCount > 0 && (
        <span>
          {tr("已移入废纸篓 {0} 项", result.TrashedCount)} ·{" "}
          {bytes(result.TrashedBytes)}
        </span>
      )}
      {result.RemovedCount > 0 && (
        <span>
          {tr("永久删除")} · {tr("{0} 项", result.RemovedCount)}
          {result.RemovedBytes > 0 && ` · ${bytes(result.RemovedBytes)}`}
        </span>
      )}
      {result.MaintenanceCount > 0 && (
        <span>
          {tr("系统维护任务")} · {result.MaintenanceCount}
        </span>
      )}
      {result.FailedCount > 0 && (
        <strong className="cleanWarning">
          {tr("失败")} · {result.FailedCount}
        </strong>
      )}
    </div>
  );
}

function categoryStatus(
  status: CleanCategory["Status"],
  selected: number,
  count: number,
) {
  switch (status) {
    case "scanning":
      return tr("扫描中");
    case "pending":
      return tr("等待扫描");
    case "error":
      return tr("读取失败");
    case "done":
      return count ? tr("已选 {0}/{1}", selected, count) : tr("未发现");
    default:
      return tr("未扫描");
  }
}

const cleanInterval = (state: CleanState) =>
  state.Report.Phase === "扫描中" ? 450 : 0;

export function Clean({
  stats,
  refreshStats,
}: {
  stats: Snapshot["Stats"];
  refreshStats: () => void;
}) {
  const state = useData<CleanState>("CleanState", cleanInterval);
  const license = useData<LicenseInfo>("License");
  const [selected, setSelected] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState("all");
  const [largest, setLargest] = useState(false);
  const hero = useRef<HTMLElement>(null);
  const results = useRef<HTMLElement>(null);
  const [openGroups, setOpenGroups] = useState<Record<string, boolean>>({});
  const [errorMsg, setErrorMsg] = useState("");
  const lastScannedRef = useRef(0);
  const rescanCatRef = useRef("");

  const data = state.data;
  const rep = data?.Report;
  const isPro = license.data?.Tier === "local" || license.data?.Pro === true;
  const scanning = rep?.Phase === "扫描中";
  const hasReport = Boolean(rep?.Categories?.length);
  const complete = rep?.Phase === "完成";

  useEffect(() => {
    const refresh = () => state.next();
    window.addEventListener("clean-refresh", refresh);
    return () => window.removeEventListener("clean-refresh", refresh);
  }, [state.next]);

  const categories = rep?.Categories ?? [];
  const items = useMemo(
    () => rep?.Categories?.flatMap((c) => c.Items ?? []) ?? [],
    [rep?.Categories],
  );
  const overview = useMemo(() => summarize(items, isPro), [items, isPro]);
  const selectedSet = useMemo(() => new Set(selected), [selected]);
  const chosen = items.filter(
    (it) => selectedSet.has(it.ID) && selectable(it, isPro),
  );

  useEffect(() => {
    if (!rep || !license.data || scanning) return;
    const scanID = rep.Generation ?? rep.ScannedAt;
    const fresh = complete && scanID && scanID !== lastScannedRef.current;
    const target = rescanCatRef.current;
    if (fresh) {
      lastScannedRef.current = scanID;
      setOpenGroups((prev) =>
        Object.fromEntries(
          (rep.Categories ?? []).map((cat) => [
            cat.ID,
            cat.ID === target ||
              (target && prev[cat.ID] !== undefined
                ? prev[cat.ID]
                : (cat.Items?.length ?? 0) > 0),
          ]),
        ),
      );
    }
    rescanCatRef.current = "";
    setSelected((prev) => {
      const retained = new Set(prev);
      return items
        .filter((it) =>
          fresh && (!target || it.Category === target)
            ? recommended(it, isPro)
            : retained.has(it.ID) && selectable(it, isPro),
        )
        .map((it) => it.ID);
    });
  }, [rep, items, isPro, license.data, complete, scanning]);

  if (!data) {
    return <Load error={state.error} retry={state.next} />;
  }

  const totalItems = items.length;
  const completed = categories.filter((c) => c.Status === "done").length;
  const search = query.trim().toLowerCase();
  const filtering = complete && (filter !== "all" || Boolean(search));
  const views = moduleMeta.flatMap((meta) => {
    const cat = categories.find((c) => c.ID === meta.id);
    if (!cat) return [];
    const visible = (cat.Items ?? []).filter((it) => {
      if (!filtering) return true;
      if (
        search &&
        ![
          it.Path,
          cleanLabel(it.Name),
          cleanLabel(it.ReasonKey),
          meta.title(),
        ].some((s) => s.toLowerCase().includes(search))
      )
        return false;
      switch (filter) {
        case "selected":
          return selectedSet.has(it.ID);
        case "safe":
          return recommended(it, isPro);
        case "review":
          return !recommended(it, isPro) && selectable(it, isPro);
        case "direct":
          return permanent(it);
        case "locked":
          return !selectable(it, isPro);
        default:
          return true;
      }
    });
    if (filtering && !visible.length) return [];
    if (largest) visible.sort((a, b) => b.Size - a.Size);
    const size = visible.reduce((n, it) => n + Math.max(0, it.Size), 0);
    return [{ meta, cat, visible, size }];
  });
  if (largest) views.sort((a, b) => b.size - a.size);
  else if (complete && completed < categories.length) {
    views.sort(
      (a, b) =>
        Number(a.cat.Status === "unscanned") -
        Number(b.cat.Status === "unscanned"),
    );
  }
  const matches = views.flatMap((view) => view.visible);
  const hiddenCount =
    chosen.length -
    matches.filter((it) => selectedSet.has(it.ID) && selectable(it, isPro))
      .length;
  const allOpen =
    views.length > 0 && views.every(({ cat }) => Boolean(openGroups[cat.ID]));
  function showFilter(value: string, text = query) {
    setFilter(value);
    setQuery(text);
    if (value !== "all" || text.trim())
      setOpenGroups(Object.fromEntries(categories.map((c) => [c.ID, true])));
  }

  function scanTitle() {
    if (scanning) {
      const meta = moduleMeta.find((m) => m.id === rep?.Current);
      return tr("正在扫描 · {0}", meta?.title() ?? "");
    }
    if (rep?.Phase === "已取消") return tr("已取消");
    if (!hasReport) return tr("让 Mac 保持整洁轻快");
    if (overview.total) return tr("已扫描项目约占 {0}", bytes(overview.total));
    if (totalItems) return tr("{0} 项待核对", totalItems);
    return completed ? tr("未发现可清理项目") : tr("读取失败");
  }

  async function startScan(category = "") {
    setBusy(true);
    setErrorMsg("");
    rescanCatRef.current = category;
    try {
      await call("StartCleanScan", category);
      showFilter("all", "");
      hero.current?.scrollIntoView({ block: "start" });
      state.next();
    } catch (e) {
      rescanCatRef.current = "";
      setErrorMsg(message(e));
    } finally {
      setBusy(false);
    }
  }

  async function executeClean() {
    if (!chosen.length) return;
    if (hiddenCount) {
      showFilter("selected", "");
      results.current?.scrollIntoView({ block: "start" });
      return;
    }
    setBusy(true);
    setErrorMsg("");
    try {
      const res = await call<CleanRunResult>(
        "RunClean",
        chosen.map((it) => it.ID),
      );
      if (!res.Canceled) {
        refreshStats();
        setSelected([]);
        showFilter("all", "");
        hero.current?.scrollIntoView({ block: "start" });
        tell(
          res.FailedCount
            ? tr("部分项目未清理（{0}）", res.FailedCount)
            : tr("完成"),
        );
      }
      state.next();
    } catch (e) {
      const msg = message(e);
      if (msg === tr("此功能需要 Pro 许可或开启 14 天免费试用")) {
        tell(msg);
      } else {
        setErrorMsg(msg);
        hero.current?.scrollIntoView({ block: "start" });
      }
    } finally {
      setBusy(false);
    }
  }

  const toggleItem = (id: string, checked: boolean) => {
    setSelected((prev) =>
      checked
        ? prev.includes(id)
          ? prev
          : [...prev, id]
        : prev.filter((x) => x !== id),
    );
  };

  function selectSafe(scope: CleanItem[]) {
    const safe = scope.filter((it) => recommended(it, isPro));
    if (!safe.length && scope.some((it) => it.Pro && !isPro)) {
      tell(tr("此功能需要 Pro 许可或开启 14 天免费试用"));
      return;
    }
    const affected = new Set(scope.map((it) => it.ID));
    setSelected((prev) => [
      ...prev.filter((id) => !affected.has(id)),
      ...safe.map((it) => it.ID),
    ]);
  }

  const toggleAllGroups = () => {
    const nextVal = !allOpen;
    const next = { ...openGroups };
    for (const { cat } of views) next[cat.ID] = nextVal;
    setOpenGroups(next);
  };

  const lastRes = data?.LastResult;
  const pending = data?.Pending;

  return (
    <>
      <section className="card cleanHero" ref={hero}>
        <div className="between wrap cleanHeroTop">
          <div className="cleanHeroBody">
            <div className="eyebrow">
              <Eraser aria-hidden="true" />
              {complete
                ? tr(
                    "已完成 {0}/{1} 个模块 · 启动磁盘可用 {2}",
                    completed,
                    moduleMeta.length,
                    bytes(stats.Free * 1e9),
                  )
                : tr("整机深度清理")}
            </div>
            <h2 aria-live="polite">{scanTitle()}</h2>
            {!complete && (
              <p className="heroCaption">
                {hasReport || scanning
                  ? tr(
                      "已完成 {0}/{1} 个模块 · 启动磁盘可用 {2}",
                      rep?.DoneModules ?? 0,
                      rep?.TotalModules ?? 8,
                      bytes(stats.Free * 1e9),
                    )
                  : tr(
                      "扫描不会删除文件。默认仅选择可移入废纸篓的低风险项目。",
                    )}
              </p>
            )}
          </div>
          {scanning ? (
            <Btn
              disabled={busy}
              onClick={async () => {
                await call("StopCleanScan");
                state.next();
              }}
            >
              <Square />
              {tr("取消扫描")}
            </Btn>
          ) : (
            <Btn kind="primary" disabled={busy} onClick={() => startScan()}>
              <RefreshCw />
              {hasReport ? tr("扫描全部") : tr("开始扫描")}
            </Btn>
          )}
        </div>
        {scanning && (
          <progress
            aria-label={tr("扫描中")}
            max={rep?.TotalModules || 8}
            value={rep?.DoneModules || 0}
          />
        )}
        {!hasReport && !scanning && (
          <div className="heroActions">
            <span className="dim">
              {tr("磁盘可用空间")} · {bytes(stats.Free * 1e9)}
            </span>
            <Jump id="storage">{tr("大文件与重复文件")}</Jump>
            <Jump id="apps">{tr("应用管理")}</Jump>
          </div>
        )}
        {complete && overview.total > 0 && (
          <>
            <div className="cleanDistribution" aria-hidden="true">
              <i style={{ flexGrow: overview.safe }} />
              <i style={{ flexGrow: overview.review }} />
              <i style={{ flexGrow: overview.locked }} />
            </div>
            <div className="cleanLegend row wrap">
              {(
                [
                  ["safe", tr("可移入废纸篓"), overview.safe],
                  ["review", tr("需核对"), overview.review],
                  ["locked", tr("仅预览"), overview.locked],
                ] as const
              ).map(([key, label, size]) => (
                <button
                  key={key}
                  type="button"
                  className="plain"
                  data-type={key}
                  disabled={!size}
                  aria-pressed={filter === key}
                  onClick={() => showFilter(filter === key ? "all" : key, "")}
                >
                  {label} <b>{bytes(size)}</b>
                </button>
              ))}
            </div>
          </>
        )}
      </section>
      {(state.error || license.error) && (
        <div className="warn" role="alert">
          {state.error || license.error}{" "}
          <Btn
            onClick={() => {
              state.next();
              license.next();
            }}
          >
            {tr("重试")}
          </Btn>
        </div>
      )}
      {errorMsg && (
        <section className="card cleanNotice" role="alert">
          <div className="between wrap">
            <span>{errorMsg}</span>
            <Btn kind="plain" onClick={() => setErrorMsg("")}>
              {tr("关闭")}
            </Btn>
          </div>
        </section>
      )}

      {pending && (
        <section className="card cleanNotice">
          <div className="between wrap">
            <div>
              <strong>
                {pending.Kind === "uninstall"
                  ? tr("发现卸载残留")
                  : tr("定期清理提醒")}
              </strong>
              <p className="dim">
                {pending.Kind === "uninstall"
                  ? tr(
                      "{0} 已移出，发现 {1} 项关联残留（{2}）",
                      pending.AppName || pending.BundleID,
                      pending.Count,
                      bytes(pending.Bytes),
                    )
                  : tr(
                      "距上次深度清理已满 {0} 天，可按需扫描整机可清理项",
                      pending.Days,
                    )}
              </p>
            </div>
            <div className="row">
              <Btn
                kind="primary"
                disabled={busy || scanning}
                onClick={() =>
                  startScan(pending.Kind === "uninstall" ? "leftovers" : "")
                }
              >
                {tr("立即扫描")}
              </Btn>
              <Btn
                kind="plain"
                disabled={busy}
                onClick={async () => {
                  await call("DismissCleanReminder");
                  state.next();
                }}
              >
                {tr("忽略")}
              </Btn>
            </div>
          </div>
        </section>
      )}

      {hasReport &&
        !scanning &&
        (rep?.NeedFDA || (rep?.SkippedProtected ?? 0) > 0) && (
          <section className="card cleanNotice between wrap">
            <span className="dim">
              {rep?.SkippedProtected
                ? tr(
                    "已跳过 {0} 项，可能包含链接或受保护文件。",
                    rep.SkippedProtected,
                  )
                : tr("部分受保护位置已跳过")}
            </span>
            {rep?.NeedFDA && <Open id="files">{tr("完全磁盘访问权限")}</Open>}
          </section>
        )}

      {lastRes && !lastRes.Canceled && !scanning && (
        <section className="card cleanNotice">
          <div className="between wrap">
            <strong>{tr("最近一次清理结果")}</strong>
            <small>{formatDateTime(lastRes.At)}</small>
          </div>
          <Outcome result={lastRes} />
          {typeof lastRes.FreeChange === "number" && (
            <div className="spaceDelta">
              <b>
                {tr("磁盘可用空间变化")}　
                {lastRes.FreeChange > 0
                  ? "+"
                  : lastRes.FreeChange < 0
                    ? "−"
                    : ""}
                {bytes(Math.abs(lastRes.FreeChange))}
              </b>
              <small>
                {tr("对比操作前后的启动磁盘，包含其他应用和系统活动的影响。")}
              </small>
            </div>
          )}
          {lastRes.TrashedCount > 0 && (
            <div className="between wrap">
              <Hint>
                {tr(
                  "移入废纸篓的文件可在系统废纸篓中还原，或清空废纸篓释放空间。",
                )}
              </Hint>
              <Btn
                kind="plain"
                disabled={busy}
                onClick={() => startScan("trash_misc")}
              >
                <RefreshCw />
                {tr("重新扫描废纸篓与杂项")}
              </Btn>
            </div>
          )}
          {lastRes.FailedCount > 0 && (
            <details className="cleanSub" open>
              <summary>
                {tr("部分项目未清理（{0}）", lastRes.FailedCount)}
              </summary>
              <div className="cleanFailList">
                {lastRes.Failures?.map((f, idx) => (
                  <div key={idx} className="dim">
                    {f.Path || cleanLabel(f.Name)} — {message(f.Error)}
                  </div>
                ))}
              </div>
            </details>
          )}
        </section>
      )}

      {!hasReport && !scanning ? (
        <Panel title={tr("覆盖 8 类深度清理模块")}>
          <div className="grid two cleanPreviewGrid">
            {moduleMeta.map((m) => {
              const Icon = m.icon;
              return (
                <button
                  type="button"
                  key={m.id}
                  className="cleanPreviewCard"
                  disabled={busy}
                  aria-label={tr("扫描 {0}", m.title())}
                  onClick={() => startScan(m.id)}
                >
                  <Icon aria-hidden="true" />
                  <span>
                    <span className="cleanItemTitle">
                      <b>{m.title()}</b>
                      {m.proOnly && !isPro && (
                        <small className="metaBadge">Pro</small>
                      )}
                    </span>
                    <span className="dim">{m.desc()}</span>
                  </span>
                  <ChevronRight aria-hidden="true" />
                </button>
              );
            })}
          </div>
        </Panel>
      ) : (
        <section
          className="cleanAccordion"
          ref={results}
          aria-label={tr("清理模块")}
        >
          {complete && totalItems > 0 && (
            <>
              <search className="row wrap cleanFilters">
                <label>
                  <Search aria-hidden="true" />
                  <input
                    type="search"
                    spellCheck={false}
                    autoCorrect="off"
                    autoCapitalize="none"
                    value={query}
                    aria-label={tr("搜索名称、路径或类型")}
                    placeholder={tr("搜索名称、路径或类型")}
                    onChange={(e) => showFilter(filter, e.target.value)}
                  />
                </label>
                <select
                  aria-label={tr("筛选项目")}
                  value={filter}
                  onChange={(e) => showFilter(e.target.value)}
                >
                  <option value="all">{tr("全部项目")}</option>
                  <option value="selected">
                    {tr("已选项目")} ({chosen.length})
                  </option>
                  <option value="safe">{tr("可移入废纸篓")}</option>
                  <option value="review">{tr("需核对")}</option>
                  <option value="direct">{tr("永久删除")}</option>
                  <option value="locked">{tr("仅预览")}</option>
                </select>
                <button
                  type="button"
                  aria-pressed={largest}
                  className={largest ? "soft" : "plain"}
                  onClick={() => setLargest(!largest)}
                >
                  {tr("大项优先")}
                </button>
                <button
                  type="button"
                  aria-expanded={allOpen}
                  disabled={!views.length}
                  onClick={toggleAllGroups}
                >
                  {allOpen ? tr("折叠全部") : tr("展开全部")}
                </button>
                {filtering && (
                  <Btn kind="plain" onClick={() => showFilter("all", "")}>
                    {tr("清除筛选")}
                  </Btn>
                )}
              </search>
              <SelectionBar
                chosen={chosen}
                hiddenCount={hiddenCount}
                busy={busy || Boolean(state.error || license.error)}
                filtering={filtering}
                isPro={isPro}
                onRun={executeClean}
                onClear={() => setSelected([])}
                onSafe={
                  matches.some((it) => recommended(it, isPro))
                    ? () => selectSafe(matches)
                    : undefined
                }
              />
              {filtering && !matches.length && (
                <div className="card dim" role="status">
                  {tr("没有匹配的项目")}
                </div>
              )}
            </>
          )}
          {views.map(({ meta, cat, visible, size }) => {
            const Icon = meta.icon;
            const selectedInCat = visible.filter((it) =>
              selectedSet.has(it.ID),
            ).length;
            const lowItems = filtering
              ? []
              : visible.filter((it) => it.Confidence === "low");
            const highItems = filtering
              ? visible
              : visible.filter((it) => it.Confidence !== "low");
            const row = (it: CleanItem) => (
              <CleanRow
                key={it.ID}
                item={it}
                checked={selectedSet.has(it.ID)}
                disabled={busy || !complete}
                isPro={isPro}
                onToggle={(v) => toggleItem(it.ID, v)}
                onReveal={() => call("RevealCleanItem", it.ID)}
                onIgnore={async () => {
                  await call("IgnoreCleanItem", it.ID);
                  state.next();
                }}
                onToggleLaunch={async (en) => {
                  await call("ToggleLaunchItem", it.ID, en);
                  state.next();
                }}
              />
            );
            const done = cat.Status === "done";
            return (
              <details
                key={cat.ID}
                className="card cleanGroup"
                open={Boolean(openGroups[cat.ID])}
                onToggle={(e) => {
                  const open = e.currentTarget.open;
                  setOpenGroups((prev) =>
                    prev[cat.ID] === open ? prev : { ...prev, [cat.ID]: open },
                  );
                }}
              >
                <summary>
                  <Icon aria-hidden="true" />
                  <span className="cleanGroupTitle">{meta.title()}</span>
                  {meta.proOnly && !isPro && (
                    <small className="metaBadge">Pro</small>
                  )}
                  <span
                    className={
                      cat.Status === "error" ? "cleanWarning" : "cleanGroupMeta"
                    }
                  >
                    {categoryStatus(cat.Status, selectedInCat, visible.length)}
                  </span>
                  <b className="cleanGroupSize">
                    {!done ||
                    !visible.length ||
                    visible.every((it) => it.Size < 0)
                      ? "—"
                      : bytes(size)}
                  </b>
                </summary>
                {openGroups[cat.ID] && (
                  <div className="cleanGroupBody">
                    <div className="between wrap cleanGroupTools">
                      <span className="dim">
                        {meta.desc()}
                        {cat.ScannedAt > 0 &&
                          ` · ${formatDateTime(cat.ScannedAt)}`}
                      </span>
                      <div className="row wrap">
                        {complete && visible.length > 0 && (
                          <>
                            {visible.some((it) => recommended(it, true)) && (
                              <Btn
                                kind="plain"
                                disabled={busy}
                                onClick={() => selectSafe(visible)}
                              >
                                {visible.every((it) => recommended(it, true)) &&
                                !filtering
                                  ? tr("全选本组")
                                  : tr("仅选低风险项")}
                              </Btn>
                            )}
                            <Btn
                              kind="plain"
                              disabled={busy || !selectedInCat}
                              onClick={() => {
                                const ids = new Set(visible.map((it) => it.ID));
                                setSelected((prev) =>
                                  prev.filter((id) => !ids.has(id)),
                                );
                              }}
                            >
                              {tr("取消本组")}
                            </Btn>
                          </>
                        )}
                        <Btn
                          kind="plain"
                          disabled={busy || scanning}
                          onClick={() => startScan(meta.id)}
                        >
                          <RefreshCw />
                          {done ? tr("重新扫描") : tr("开始扫描")}
                        </Btn>
                        {meta.id === "launch" && (
                          <Open id="login">{tr("系统登录项")}</Open>
                        )}
                      </div>
                    </div>
                    {cat.Error && (
                      <div className="warn">{message(cat.Error)}</div>
                    )}
                    {cat.Truncated && (
                      <Hint>
                        {tr("已达到扫描上限，项目或大小可能不完整。")}
                      </Hint>
                    )}
                    {highItems.map(row)}
                    {lowItems.length > 0 && (
                      <details className="cleanSub">
                        <summary>
                          {tr("疑似残留（需核对，{0}）", lowItems.length)}
                        </summary>
                        {lowItems.map(row)}
                      </details>
                    )}
                    {done && !visible.length && (
                      <div className="cleanEmpty">
                        <ShieldCheck aria-hidden="true" />
                        <span>{tr("本模块当前没有需要清理的项目。")}</span>
                      </div>
                    )}
                  </div>
                )}
              </details>
            );
          })}
        </section>
      )}

      <CleanPreferences
        data={data}
        refresh={state.next}
        locked={busy || scanning}
      />
    </>
  );
}

function CleanPreferences({
  data,
  refresh,
  locked,
}: {
  data: CleanState;
  refresh: () => void;
  locked: boolean;
}) {
  const settings = data.Settings;
  const saveSettings = async (
    watch: boolean,
    periodic: boolean,
    days: number,
  ) => {
    try {
      await call("SaveCleanSettings", watch, periodic, days);
      refresh();
    } catch (e) {
      reportError(e);
    }
  };

  return (
    <>
      <Panel title={tr("后台提醒")}>
        <Pair label={tr("卸载残留提醒")}>
          <Toggle
            label={tr("卸载残留提醒")}
            on={Boolean(settings.WatchUninstall)}
            change={(v) =>
              saveSettings(
                v,
                Boolean(settings.PeriodicEnabled),
                settings.PeriodicDays || 7,
              )
            }
          />
        </Pair>
        <Pair label={tr("定期清理提醒")}>
          <Toggle
            label={tr("定期清理提醒")}
            on={Boolean(settings.PeriodicEnabled)}
            change={(v) =>
              saveSettings(
                Boolean(settings.WatchUninstall),
                v,
                settings.PeriodicDays || 7,
              )
            }
          />
        </Pair>
        <Pair label={tr("提醒周期")}>
          <select
            aria-label={tr("提醒周期")}
            value={settings.PeriodicDays || 7}
            onChange={(e) =>
              void saveSettings(
                Boolean(settings.WatchUninstall),
                Boolean(settings.PeriodicEnabled),
                +e.target.value,
              )
            }
          >
            {[7, 14, 30].map((d) => (
              <option key={d} value={d}>
                {tr("{0} 天", d)}
              </option>
            ))}
          </select>
        </Pair>
        <Hint>
          {settings.NotificationsSupported
            ? tr("默认关闭。开启后通过系统通知提醒，仍由你手动确认扫描与清理。")
            : tr(
                "仅在打包的 Menvia.app 中支持系统通知，当前将仅在应用内提醒。",
              )}
        </Hint>
      </Panel>

      <details className="card cleanGroup">
        <summary>
          <EyeOff aria-hidden="true" />
          <span className="cleanGroupTitle">
            {tr("忽略白名单 · {0}", settings.Exclusions?.length ?? 0)}
          </span>
        </summary>
        <div className="cleanGroupBody">
          {settings.Exclusions?.length ? (
            settings.Exclusions.map((key) => (
              <div className="fileRow cleanRow" key={key}>
                <span title={key}>
                  {key.startsWith("path:") ? "… " + key.slice(5, 17) : key}
                </span>
                <Btn
                  kind="plain"
                  disabled={locked}
                  onClick={async () => {
                    await call("RestoreCleanIgnore", key);
                    refresh();
                  }}
                >
                  <RotateCcw />
                  {tr("恢复")}
                </Btn>
              </div>
            ))
          ) : (
            <Hint>{tr("暂无已忽略的项目。")}</Hint>
          )}
        </div>
      </details>

      <details className="card cleanGroup">
        <summary>
          <HardDrive aria-hidden="true" />
          <span className="cleanGroupTitle">
            {tr("清理记录 · {0}", data.History?.length ?? 0)}
          </span>
        </summary>
        <div className="cleanGroupBody">
          {data.History?.length ? (
            <>
              <div className="between wrap cleanGroupTools">
                <Hint>{tr("仅保留汇总统计，不保存文件路径。")}</Hint>
                <Btn
                  kind="plain"
                  disabled={locked}
                  onClick={async () => {
                    await call("ClearCleanHistory");
                    refresh();
                  }}
                >
                  {tr("清空记录")}
                </Btn>
              </div>
              {data.History.map((h, idx) => (
                <div className="between wrap cleanRow" key={h.At + "-" + idx}>
                  <span>{formatDateTime(h.At)}</span>
                  <Outcome result={h} />
                </div>
              ))}
            </>
          ) : (
            <Hint>{tr("暂无清理记录。")}</Hint>
          )}
        </div>
      </details>
    </>
  );
}

function SelectionBar({
  chosen,
  hiddenCount,
  busy,
  filtering,
  isPro,
  onRun,
  onClear,
  onSafe,
}: {
  chosen: CleanItem[];
  hiddenCount: number;
  busy: boolean;
  filtering: boolean;
  isPro: boolean;
  onRun: () => Promise<void>;
  onClear: () => void;
  onSafe?: () => void;
}) {
  const summary = summarize(chosen, isPro);
  return (
    <div className="cleanBar card">
      <div className="between wrap">
        <Btn
          kind={hiddenCount ? "primary" : "danger"}
          disabled={
            busy || !chosen.length || (chosen.length > 500 && !hiddenCount)
          }
          onClick={onRun}
        >
          {hiddenCount ? (
            <>
              {tr("核对全部已选 ({0})", chosen.length)}
              <ChevronRight />
            </>
          ) : (
            <>
              <Trash2 />
              {tr("开始清理 ({0})…", chosen.length)}
            </>
          )}
        </Btn>
        <div className="row wrap cleanBarRight">
          <Btn disabled={busy || !onSafe} onClick={() => onSafe?.()}>
            {filtering ? tr("仅选结果中的低风险项") : tr("仅选低风险项")}
          </Btn>
          <Btn kind="plain" disabled={busy || !chosen.length} onClick={onClear}>
            {tr("取消选择")}
          </Btn>
        </div>
      </div>
      <div className="row wrap cleanOutcome" role="status">
        {chosen.length > 500 && (
          <strong className="cleanWarning">{tr("每次最多选择 500 项")}</strong>
        )}
        {hiddenCount > 0 && (
          <strong className="cleanWarning">
            {tr("筛选隐藏了 {0} 个已选项", hiddenCount)}
          </strong>
        )}
        {summary.trash > 0 && (
          <span>
            {tr("可从废纸篓还原")} · {tr("{0} 项", summary.trash)} ·{" "}
            {bytes(summary.trashBytes)}
          </span>
        )}
        {summary.remove > 0 && (
          <strong className="cleanWarning">
            {tr("永久删除")} · {tr("{0} 项", summary.remove)}
            {!summary.unknown && ` (${bytes(summary.removeBytes)})`}
          </strong>
        )}
        {summary.maintenance > 0 && (
          <span>
            {tr("系统维护任务")} · {summary.maintenance}
          </span>
        )}
        {summary.privileged && <strong>{tr("需管理员授权")}</strong>}
        {!chosen.length && <span>{tr("请选择要清理的项目")}</span>}
      </div>
      {summary.trash > 0 && (
        <small>{tr("移入废纸篓仍会占用空间，清空后才可能释放。")}</small>
      )}
    </div>
  );
}

import { LicensePanel } from "./license";
import { AppearancePanel, type AppearanceControl } from "./appearance";
import { tr, setLanguage, language, languages, type Language } from "./i18n";
import { useDeferredValue, useLayoutEffect, useMemo, useState } from "react";
import {
  Clipboard,
  Clock,
  Copy,
  FolderOpen,
  Power,
  Trash2,
  Plus,
  Pin,
  Palette,
  X,
  ChevronRight,
} from "lucide-react";
import {
  bytes,
  call,
  duration,
  last,
  modes,
  run,
  tell,
  useData,
  type App,
  type Prefs,
  type ToolState,
} from "./api";
import {
  AppIcon,
  Btn,
  Hint,
  Jump,
  Load,
  Open,
  Pair,
  Panel,
  Toggle,
} from "./common";
type Detail = {
  App: App;
  CanRemove: boolean;
  Files: string[];
  Sizes?: Record<string, number>;
};
type Login = { Name: string; Path: string };
function AppDetails({
  path,
  refresh,
  close,
}: {
  path: string;
  refresh: () => void;
  close: () => void;
}) {
  const d = useData<Detail>("InspectApp", 0, path),
    [pick, select] = useState<string[]>([]);
  const v = d.data;
  if (!v) return <Load error={d.error} retry={d.next} />;
  return (
    <Panel
      title={
        <>
          <AppIcon app={v.App} />
          {v.App.Name}
        </>
      }
      action={
        <Btn kind="plain" title={tr("关闭详情")} onClick={close}>
          <X />
        </Btn>
      }
    >
      <div className="row wrap">
        <span className="dim">{v.App.ID}</span>
        <Btn kind="plain" onClick={() => call("LocateApp", path, "")}>
          <FolderOpen />
          {tr("访达")}{" "}
        </Btn>
      </div>
      <p className="path">{v.App.Path}</p>
      <h4>{tr("可能的关联文件")}</h4>
      {v.Files?.map((p) => (
        <div className="fileRow" key={p}>
          <input
            type="checkbox"
            disabled={!v.CanRemove}
            aria-label={tr("选择 {0}", p)}
            checked={pick.includes(p)}
            onChange={(e) =>
              select(
                e.target.checked ? [...pick, p] : pick.filter((f) => f !== p),
              )
            }
          />
          <span title={p}>
            {p.startsWith("/Library/") ? p : p.split("/Library/").at(-1)}
          </span>
          {p.startsWith("/Library/") && (
            <small className="metaBadge">{tr("系统级")}</small>
          )}
          {v.Sizes && typeof v.Sizes[p] === "number" && (
            <small className="dim">{bytes(v.Sizes[p])}</small>
          )}
          <Btn
            kind="plain"
            title={tr("查看关联文件")}
            onClick={() => call("LocateApp", path, p)}
          >
            <FolderOpen />
          </Btn>
        </div>
      ))}
      {!v.Files?.length && (
        <Hint>{tr("未发现名称与应用标识符完全相符的关联文件。")}</Hint>
      )}
      {v.CanRemove ? (
        <>
          {pick.some((file) => file.startsWith("/Library/")) ? (
            <p className="warn">
              {tr("系统级")} · {tr("需要管理员授权直接删除")}
            </p>
          ) : (
            <Hint>
              {tr(
                "应用及勾选的数据将一起移入废纸篓。请先核对内容，尤其是 Application Support 下的个人文件。",
              )}
            </Hint>
          )}
          <Btn
            kind="danger"
            onClick={async () => {
              await call("RemoveApp", path, pick);
              refresh();
              close();
            }}
          >
            <Trash2 />
            {tr("卸载应用…")}{" "}
          </Btn>
        </>
      ) : (
        <Hint>
          {v.App.Running
            ? tr("请先退出应用，再重新打开详情。")
            : tr("此应用不支持在这里卸载。")}
        </Hint>
      )}
    </Panel>
  );
}
export function Applications() {
  const apps = useData<App[]>("AppCatalog"),
    prefs = useData<Prefs>("Settings"),
    [q, set] = useState(""),
    deferredQ = useDeferredValue(q),
    [path, inspect] = useState(""),
    [login, list] = useState<Login[] | null>(null),
    [busy, setBusy] = useState(false);
  async function load() {
    setBusy(true);
    try {
      list(await call<Login[]>("LoginItems"));
    } finally {
      setBusy(false);
    }
  }
  const pins = prefs.data?.Pins || [];
  const pinSet = useMemo(() => new Set(pins), [pins]);
  const loginSet = useMemo(
    () => (login ? new Set(login.map((x) => x.Path)) : null),
    [login],
  );
  const filteredApps = useMemo(() => {
    const query = deferredQ.trim().toLowerCase();
    return (apps.data ?? []).filter(
      (a) =>
        !query || (a.Name + " " + last(a.Path)).toLowerCase().includes(query),
    );
  }, [apps.data, deferredQ]);
  async function pin(p: string) {
    if (!prefs.data) return;
    if (!pinSet.has(p) && pins.length === 6)
      return tell(tr("最多固定 6 个应用，请先取消一个"));
    await call(
      "Save",
      prefs.data.Mode,
      pinSet.has(p) ? pins.filter((x) => x !== p) : [...pins, p],
    );
    prefs.next();
  }
  return (
    <>
      <Panel
        title={tr("登录时打开")}
        action={<Open id="login">{tr("系统登录项")}</Open>}
      >
        {login === null ? (
          <div className="between">
            <span className="dim">
              {tr(
                "按需读取登录项。首次使用可能需要允许自动化访问「系统事件」。",
              )}{" "}
            </span>
            <Btn disabled={busy} onClick={load}>
              {busy ? tr("正在读取") : tr("读取列表")}
            </Btn>
          </div>
        ) : (
          <>
            {login.map((a) => (
              <Pair key={a.Path + a.Name} label={a.Name}>
                <Btn
                  kind="plain"
                  onClick={async () => {
                    await call("ChangeLogin", a.Path, false);
                    await load();
                  }}
                >
                  {tr("移除")}{" "}
                </Btn>
              </Pair>
            ))}
            {!login.length && <Hint>{tr("未检测到常规登录项。")}</Hint>}
            <Hint>
              {tr(
                "在应用列表中点时钟可添加登录项。后台扩展由系统设置管理。",
              )}{" "}
            </Hint>
          </>
        )}
      </Panel>
      {path && (
        <AppDetails
          path={path}
          key={path}
          close={() => inspect("")}
          refresh={() => {
            apps.next();
            prefs.next();
          }}
        />
      )}
      <Panel
        title={tr("应用程序 · ") + (apps.data?.length ?? 0)}
        action={
          <input
            type="search"
            aria-label={tr("筛选应用")}
            placeholder={tr("按名称筛选")}
            value={q}
            onChange={(e) => set(e.target.value)}
          />
        }
      >
        <div className="between wrap">
          <Hint>
            {tr(
              "固定的应用会出现在菜单栏面板中，最多 6 个。点应用名称检查关联文件。",
            )}{" "}
          </Hint>
          <Jump id="clean">{tr("检查孤立残留")}</Jump>
        </div>
        {pins
          .filter((p) => apps.data && !apps.data.some((a) => a.Path === p))
          .map((p) => (
            <Pair key={p} label={tr("已失效 · ") + last(p)}>
              <Btn onClick={() => pin(p)}>{tr("取消固定")}</Btn>
            </Pair>
          ))}
        {!apps.data ? (
          <Load error={apps.error} retry={apps.next} />
        ) : !filteredApps.length ? (
          <Hint>{tr("没有匹配的应用")}</Hint>
        ) : (
          filteredApps.map((a) => (
            <div className="appLine" key={a.Path}>
              <button
                title={a.Path}
                onClick={() => {
                  inspect(a.Path);
                  document
                    .querySelector("main")
                    ?.scrollTo({ top: 0, behavior: "smooth" });
                }}
              >
                <AppIcon app={a} />
                <span className="appLabel">{a.Name || last(a.Path)}</span>
                {a.Running && (
                  <small className="runBadge">{tr("正在运行")}</small>
                )}
                <ChevronRight />
              </button>
              {loginSet !== null && !loginSet.has(a.Path) && (
                <Btn
                  title={tr("添加登录项")}
                  kind="plain"
                  onClick={async () => {
                    await call("ChangeLogin", a.Path, true);
                    await load();
                  }}
                >
                  <Clock />
                </Btn>
              )}
              <Btn
                title={pinSet.has(a.Path) ? tr("取消固定") : tr("固定到面板")}
                kind={pinSet.has(a.Path) ? "soft" : "plain"}
                onClick={() => pin(a.Path)}
              >
                <Pin />
              </Btn>
            </div>
          ))
        )}
      </Panel>
    </>
  );
}
export function Tools() {
  const t = useData<ToolState>("Tools"),
    status = useData<Omit<ToolState, "Clips">>("ToolStatus", 1200),
    [minutes, set] = useState(30);
  const d = t.data && { ...t.data, ...status.data };
  if (!d) return <Load error={t.error} retry={t.next} />;
  const left = d.AwakeUntil - Date.now() / 1000;
  async function act(method: string, ...args: unknown[]) {
    await call(method, ...args);
    if (
      ["CaptureText", "ClearClips", "RemoveClip", "KeepClips"].includes(method)
    )
      t.next();
    else status.next();
  }
  return (
    <>
      <div className="grid two">
        <Panel
          title={
            <>
              <Power />
              {tr("防止休眠")}{" "}
            </>
          }
        >
          <p>
            {left > 0
              ? tr("剩余 ") + duration(left)
              : tr("定时保持屏幕和系统唤醒")}
          </p>
          <div className="row wrap">
            <select
              value={minutes}
              aria-label={tr("唤醒时长")}
              disabled={left > 0}
              onChange={(e) => set(+e.target.value)}
            >
              {[15, 30, 60, 120, 240].map((n) => (
                <option key={n} value={n}>
                  {tr("{0} 分钟", n)}
                </option>
              ))}
            </select>
            <Btn
              kind="primary"
              onClick={() => act("Awake", left > 0 ? 0 : minutes)}
            >
              {left > 0 ? tr("停止") : tr("开始")}
            </Btn>
          </div>
        </Panel>
        <Panel
          title={
            <>
              <Palette />
              {tr("屏幕取色")}{" "}
            </>
          }
        >
          <p>{tr("用系统取色器获取 sRGB 色值")}</p>
          <div className="row wrap">
            <Btn onClick={() => act("PickColor")}>{tr("取色")}</Btn>
            {d.Color.startsWith("#") && (
              <Btn
                kind="plain"
                onClick={() =>
                  run(() => call("CopyText", d.Color), tr("颜色已复制"))
                }
              >
                <i className="swatch" style={{ background: d.Color }} />
                {d.Color}
                <Copy />
              </Btn>
            )}
          </div>
        </Panel>
      </div>
      <Panel
        title={
          <>
            <Clipboard />
            {tr("剪贴板收藏")}{" "}
          </>
        }
        action={
          <div className="row">
            <Btn
              kind="plain"
              disabled={!d.Clips?.length}
              onClick={() => {
                if (window.confirm(tr("清空所有收藏？")))
                  return act("ClearClips");
              }}
            >
              {tr("清空")}{" "}
            </Btn>
            <Btn
              kind="primary"
              disabled={d.Legacy}
              onClick={() => act("CaptureText")}
            >
              <Plus />
              {tr("收录当前文本")}{" "}
            </Btn>
          </div>
        }
      >
        <Pair label={tr("在本机保留收藏")}>
          <Toggle
            label={tr("在本机保留收藏")}
            on={d.Keep}
            change={(v) => {
              if (
                window.confirm(
                  v
                    ? tr("将收藏以明文保存在本机，直到你清空或关闭此选项。")
                    : tr("删除本地副本？当前收藏会保留到退出。"),
                )
              )
                return act("KeepClips", v);
            }}
          />
        </Pair>
        {!d.Legacy && (
          <Hint>
            {d.Keep
              ? tr("仅手动收录，退出后保留在本机。")
              : tr("仅手动收录，退出后清空。")}
          </Hint>
        )}
        {d.Legacy && (
          <div className="warn">
            {tr("请先选择是否保留已有收藏")}{" "}
            <Btn
              onClick={() => {
                if (window.confirm(tr("删除本地副本？当前收藏会保留到退出。")))
                  return act("KeepClips", false);
              }}
            >
              {tr("仅本次使用")}
            </Btn>
          </div>
        )}
        {d.Clips?.map((v, i) => (
          <div key={i} className="clip">
            <pre>{v}</pre>
            <Btn
              title={tr("复制这条文本")}
              kind="plain"
              onClick={() => run(() => call("CopyText", v), tr("已复制"))}
            >
              <Copy />
            </Btn>
            <Btn
              kind="plain"
              disabled={d.Legacy}
              title={tr("移除收藏")}
              onClick={() => {
                if (window.confirm(tr("移除收藏"))) return act("RemoveClip", i);
              }}
            >
              <Trash2 />
            </Btn>
          </div>
        ))}
        {!d.Clips?.length && (
          <div className="empty">
            <Clipboard />
            <b>{tr("还没有收录文本")}</b>
          </div>
        )}
      </Panel>
      <Panel title={tr("常用操作")}>
        <div className="row wrap">
          <Open id="activity">{tr("活动监视器")}</Open>
          <Open id="storage">{tr("存储空间")}</Open>
          <Open id="bar">{tr("菜单栏设置")}</Open>
          <Jump id="apps">{tr("固定常用应用")}</Jump>
        </div>
      </Panel>
    </>
  );
}
declare const __MENVIA_VERSION__: string;
export function Settings({
  appearance,
  licenseFirst = false,
  showLogin = false,
}: {
  appearance: AppearanceControl;
  licenseFirst?: boolean;
  showLogin?: boolean;
}) {
  const prefs = useData<Prefs>("Settings"),
    login = useData<string>("Login", 0, "get");
  const p = prefs.data;
  useLayoutEffect(() => {
    if (showLogin && p) {
      const control = document.querySelector<HTMLElement>(
        ".general [role=switch]",
      );
      control?.closest(".card")?.scrollIntoView({ block: "start" });
      control?.focus({ preventScroll: true });
    }
  }, [showLogin, !!p]);
  if (!p) return <Load error={prefs.error} retry={prefs.next} />;
  return (
    <>
      {licenseFirst && <LicensePanel />}
      <AppearancePanel control={appearance} />
      <Panel title={tr("菜单栏显示")}>
        <div className="chooseMode">
          {Object.entries(modes).map(([id, name]) => (
            <Btn
              key={id}
              kind={p.Mode === id ? "selected" : ""}
              onClick={async () => {
                await call("Save", id, p.Pins || []);
                prefs.next();
              }}
            >
              <b className="modePill">
                {
                  (
                    {
                      icon: "M",
                      cpu: "24%",
                      memory: "12G",
                      gpu: "16%",
                      temperature: "48°C",
                      disk: "85G",
                      network: "↓2.1M/s",
                      cpu_net: "24% ↓2M/s",
                      battery: "92%",
                    } as Record<string, string>
                  )[id]
                }
              </b>
              {tr(name)}
            </Btn>
          ))}
        </div>
        <Hint>{tr("示例数值仅用于预览样式，约每 2 秒更新。")} </Hint>
      </Panel>
      {!licenseFirst && <LicensePanel />}
      <Panel title={tr("通用")} cls="general">
        <Pair label={tr("语言")}>
          <select
            id="language"
            aria-label={tr("语言")}
            value={language.Choice}
            onChange={(e) => {
              const tag = e.target.value;
              void run(async () =>
                setLanguage(await call<Language>("SetLanguage", tag)),
              );
            }}
          >
            <option value="">{tr("跟随系统")}</option>
            {Object.entries(languages).map(([tag, name]) => (
              <option value={tag} key={tag}>
                {name}
              </option>
            ))}
          </select>
        </Pair>
        <Pair label={tr("登录时启动 Menvia")}>
          <Toggle
            label={tr("登录时启动")}
            on={login.data === "on"}
            change={async (v) => {
              await call("Login", v ? "on" : "off");
              login.next();
            }}
          />
        </Pair>
        {(login.error ||
          login.data === "approval" ||
          login.data === "unavailable") && (
          <Pair label={login.error || tr("请在系统设置中确认登录项")}>
            <Open id="login">{tr("登录项")}</Open>
          </Pair>
        )}
        <Pair label={tr("折叠快捷键与自动收起")}>
          <Jump id="menu-options">{tr("管理菜单栏")}</Jump>
        </Pair>
        <Pair label={tr("面板快捷入口")}>
          <Jump id="apps">{tr("固定应用")}</Jump>
        </Pair>
      </Panel>
      <Panel
        title={tr("Menvia · 一隅")}
        action={<span className="dim">{__MENVIA_VERSION__} · macOS</span>}
      >
        <p>{tr("只占一隅，一眼有数。")}</p>
        <Hint>{tr("配置与规则保存在本机。退出时会尝试恢复收起的图标。")} </Hint>
        <div className="row wrap">
          <Btn onClick={() => call("Quit")}>
            <Power />
            {tr("恢复图标并退出")}{" "}
          </Btn>
          <Btn
            kind="plain"
            onClick={async () => {
              const diag = await call<string>("Diagnostics");
              await call("CopyText", diag);
              tell(tr("诊断信息已复制"));
            }}
          >
            {tr("复制环境诊断")}
          </Btn>
        </div>
      </Panel>
    </>
  );
}

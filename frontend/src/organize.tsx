import { Landscape } from "./landscape";
import { tr, message } from "./i18n";
import {
  useDeferredValue,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type DragEvent,
} from "react";
import {
  Archive,
  Wifi,
  BatteryFull,
  SlidersHorizontal,
  ChevronLeft,
  ChevronRight,
  ArrowRight,
  AppWindow,
  MousePointerClick,
  ShieldCheck,
  Layers,
  Undo2,
  ChevronDown,
  Timer,
  FolderOpen,
  FolderPlus,
  GripVertical,
  HardDrive,
  Minus,
  PanelTop,
  Pencil,
  Check,
  Plus,
  RefreshCw,
  Trash2,
  X,
} from "lucide-react";
import {
  bytes,
  go,
  call,
  last,
  run,
  tell,
  useData,
  type Layout,
  type Menu,
  type Row,
  type Scan,
  type Snapshot,
} from "./api";
import {
  AppIcon,
  Logo,
  Btn,
  Disk,
  Hint,
  Jump,
  Load,
  Open,
  Pair,
  Panel,
  Progress,
  Toggle,
} from "./common";

// This example is deliberately independent of both the real app list and IPC.
function MenuDemo() {
  const [hidden, setHidden] = useState(false);
  const [opened, setOpened] = useState(false);
  return (
    <div className="menuDemo">
      <div className="between wrap">
        <b>{tr("示例 · 不会更改系统设置")}</b>
        <div className="demoBar">
          {!hidden && <FolderOpen />}
          <button
            type="button"
            disabled={!hidden}
            aria-expanded={opened}
            aria-label={tr("打开示例面板")}
            onClick={() => setOpened(!opened)}
          >
            <Logo />
          </button>
          <Wifi />
          <BatteryFull />
          <SlidersHorizontal />
        </div>
      </div>
      {opened && (
        <div className="demoGroup">
          <b>{tr("收纳")}</b>
          <Btn
            kind="soft"
            onClick={() => {
              setOpened(false);
              setHidden(false);
            }}
          >
            <FolderOpen /> {tr("恢复图标")}
          </Btn>
        </div>
      )}
      <div className="between wrap">
        <span role="status">
          {opened
            ? tr("点文件夹即可恢复。")
            : hidden
              ? tr("已收起。点示例中的 M 找回图标。")
              : tr("先试着收起文件夹图标。")}
        </span>
        {!hidden && (
          <Btn kind="soft" onClick={() => setHidden(true)}>
            <Archive />
            {tr("试收起一个图标")}
          </Btn>
        )}
      </div>
    </div>
  );
}

// A running agent is not proof that it owns an icon. Only the system
// registry can authorize folding and determine which switches are off.
function MenuAccess({ state, retry }: { state: Menu; retry: () => void }) {
  const [busy, setBusy] = useState(false);
  const [demo, setDemo] = useState(false);
  const [notice, show] = useState("");
  const ask = async (method: "RequestMenuAccess" | "GrantMenuFile") => {
    setBusy(true);
    show("");
    try {
      const ok = await call<boolean>(method);
      if (ok) retry();
      else if (method === "RequestMenuAccess")
        show(tr("系统仍未允许读取控制中心列表"));
    } catch (e) {
      show(message(e));
    } finally {
      setBusy(false);
    }
  };
  const candidates = state.Source === "candidates";
  const title = candidates
    ? tr("可能包含菜单栏图标的后台应用")
    : state.Source === "accessibility"
      ? tr("检测到的菜单栏应用")
      : tr("菜单栏应用");
  const list = state.Apps ?? [];
  return (
    <>
      <section className="card accessLead">
        <div className="accessMark">
          <ShieldCheck aria-hidden="true" />
        </div>
        <div className="accessBody">
          <h2>
            {state.Issue === "access"
              ? tr("允许读取菜单栏列表")
              : tr("菜单栏列表只读")}
          </h2>
          <p>
            {state.Issue === "access"
              ? tr(
                  "先读取图标列表，再由你选择要收起的应用。列表保留在本机，无需录屏。",
                )
              : state.Issue === "format"
                ? tr("控制中心列表格式无法识别")
                : tr("已读取列表，但系统未开放图标开关。可在系统设置中调整。")}
          </p>
          <div className="row wrap">
            {state.Issue === "access" ? (
              <Btn
                disabled={busy}
                kind="primary"
                onClick={() => ask("RequestMenuAccess")}
              >
                {tr("允许读取")}
                <ArrowRight />
              </Btn>
            ) : (
              <Open id="bar">{tr("系统菜单栏设置")}</Open>
            )}
            {state.Issue === "readonly" && (
              <Open id="files">{tr("完全磁盘访问权限")}</Open>
            )}
            <Btn onClick={() => setDemo(!demo)}>
              {demo ? tr("收起示例") : tr("先看看效果")}
            </Btn>
            <Btn kind="plain" disabled={busy} onClick={retry}>
              <RefreshCw />
              {tr("重试")}
            </Btn>
          </div>
          {demo && <MenuDemo />}
          {(state.NeedsRestore || !!state.Managed?.length) && (
            <div className="recovery row wrap">
              {!!state.Managed?.length && (
                <b>{tr("已关闭 {0} 个显示开关", state.Managed.length)}</b>
              )}
              <Btn
                disabled={busy}
                onClick={async () => {
                  try {
                    await call("MenuAction", "restore", "");
                  } finally {
                    retry();
                  }
                }}
              >
                {tr("全部恢复")}
              </Btn>
              <Open id="bar">{tr("系统菜单栏设置")}</Open>
              <small>
                {state.Managed?.map(
                  (id) => list.find((app) => app.ID === id)?.Name || id,
                ).join(" · ")}
              </small>
            </div>
          )}
          {(notice || state.Warning) && (
            <p role="alert" className="warn">
              {notice || tr(state.Warning)}
            </p>
          )}
          {state.Issue !== "format" && (
            <details className="advanced" key={state.Issue}>
              <summary>
                {tr("其他访问方式")}
                <ChevronDown />
              </summary>
              <p>
                {tr(
                  "若没有出现系统提示，请选择 group.com.apple.controlcenter.plist。",
                )}{" "}
                {tr("选择文件后仍可能只能查看。")}
              </p>
              <div className="row wrap">
                {state.Issue === "access" && (
                  <Open id="files">{tr("完全磁盘访问权限")}</Open>
                )}
                <Btn disabled={busy} onClick={() => ask("GrantMenuFile")}>
                  <FolderOpen />
                  {tr("选择应用列表文件")}
                </Btn>
                {state.Issue === "access" && (
                  <Open id="bar">{tr("系统菜单栏设置")}</Open>
                )}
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
            </details>
          )}
          <div className="accessSkip">
            <Jump id="overview">{tr("查看系统状态")}</Jump>
          </div>
        </div>
      </section>
      <Panel
        title={title}
        action={<span className="dim">{tr("应用数 {0}", list.length)}</span>}
      >
        {candidates && (
          <div className="between wrap">
            <span className="dim">
              {state.Trusted
                ? tr("仅供参考，未确认这些应用是否有菜单栏图标。")
                : tr(
                    "以下仅为候选应用。若要检测实际图标，可开启辅助功能后点重试。",
                  )}
            </span>
            {!state.Trusted && <Open id="access">{tr("辅助功能")}</Open>}
          </div>
        )}
        <div className="catalog preview">
          {list.map((a) => (
            <div className="appRow" key={a.ID}>
              <AppIcon app={a} />
              <span title={a.ID}>{a.Name}</span>
            </div>
          ))}
        </div>
        {!list.length && <Hint>{tr("暂未检测到可显示的应用。")}</Hint>}
      </Panel>
    </>
  );
}

const menuInterval = (state: Menu) =>
  state.Issue ? 0 : state.Checking ? 600 : 5000;
export function MenuPage({ showOptions = false }: { showOptions?: boolean }) {
  const m = useData<Menu>("MenuState", menuInterval),
    [q, search] = useState(""),
    [destination, choose] = useState(""),
    [busy, setBusy] = useState(false),
    [name, rename] = useState(""),
    [creating, setCreating] = useState(false),
    [renaming, setRenaming] = useState(""),
    [renameVal, setRenameVal] = useState(""),
    [tab, filter] = useState("running"),
    [target, hover] = useState(-2);
  const state = m.data;
  const options = useRef<HTMLSelectElement>(null);
  const ready = !!state && !state.Issue;
  useLayoutEffect(() => {
    if (!ready || !showOptions) return;
    options.current?.closest(".card")?.scrollIntoView({ block: "start" });
    options.current?.focus({ preventScroll: true });
  }, [showOptions, ready]);
  const deferredQ = useDeferredValue(q);
  const [remaining, countDown] = useState(0);
  const [picked, pick] = useState("");
  const preview = useRef("");
  const [finished, finish] = useState("");
  useEffect(() => {
    if (!state || state.Issue) return;
    if (state.Preview) {
      preview.current = state.Preview;
      finish("");
    } else if (preview.current) {
      if (!state.Warning && !state.Managed?.includes(preview.current))
        finish(preview.current);
      preview.current = "";
    }
  }, [state]);
  useLayoutEffect(() => {
    const seconds = state?.Issue ? 0 : (state?.Remaining ?? 0);
    countDown(seconds);
    if (!seconds) return;
    const until = Date.now() + seconds * 1000;
    const timer = window.setInterval(() => {
      const left = Math.max(0, Math.ceil((until - Date.now()) / 1000));
      countDown(left);
      if (!left) {
        clearInterval(timer);
        if (!document.hidden) m.next();
      }
    }, 1000);
    return () => clearInterval(timer);
  }, [state]);
  const groups = state?.Layout.Groups ?? [];
  const apps = state?.Apps ?? [];
  const managed = state?.Managed ?? [];
  const verified = state?.Folded ?? [];
  const visible = state?.StillVisible ?? [];
  const appMap = useMemo(() => {
    const map = new Map<string, (typeof apps)[number]>();
    for (const a of apps) map.set(a.ID, a);
    return map;
  }, [apps]);
  const managedSet = useMemo(() => new Set(managed), [managed]);
  const ids = useMemo(() => groups.flatMap((g) => g.IDs ?? []), [groups]);
  const idSet = useMemo(() => new Set(ids), [ids]);
  const available = useMemo(() => {
    const query = deferredQ.trim().toLowerCase();
    return apps
      .filter(
        (a) =>
          !idSet.has(a.ID) &&
          (tab === "all" || a.Running) &&
          (!query || (a.Name + " " + a.ID).toLowerCase().includes(query)),
      )
      .sort((a, b) => +b.Running - +a.Running || a.Name.localeCompare(b.Name));
  }, [apps, idSet, tab, deferredQ]);
  const hasHiddenMatches = useMemo(() => {
    if (tab !== "running" || available.length > 0) return false;
    const query = deferredQ.trim().toLowerCase();
    return apps.some(
      (a) =>
        !idSet.has(a.ID) &&
        (!query || (a.Name + " " + a.ID).toLowerCase().includes(query)),
    );
  }, [apps, idSet, tab, deferredQ, available.length]);
  if (!state || m.error)
    return (
      <Panel title={tr("菜单栏应用")}>
        <Load error={m.error} retry={m.next} />
        {m.error && (
          <div className="row wrap">
            <Btn
              onClick={async () => {
                try {
                  await call("MenuAction", "restore", "");
                } finally {
                  m.next();
                }
              }}
            >
              {tr("全部恢复")}
            </Btn>
            <Open id="bar">{tr("系统菜单栏设置")}</Open>
            <Btn onClick={() => go("overview")}>{tr("查看系统状态")}</Btn>
          </div>
        )}
      </Panel>
    );
  if (state.Issue) return <MenuAccess state={state} retry={m.next} />;
  const groupName = (name: string) => (name === "收纳" ? tr("收纳") : name);
  const layout = state.Layout;
  const action = async (method: string, ...args: unknown[]) => {
    if (busy) return;
    setBusy(true);
    try {
      await call(method, ...args);
    } finally {
      m.next();
      setBusy(false);
    }
  };
  const save = (patch: Partial<Layout>) => {
    const next = { ...layout, ...patch };
    next.StartupGroups = (next.StartupGroups ?? []).filter((name) =>
      next.Groups.some((group) => group.Name === name),
    );
    return action("SaveLayout", next);
  };
  const move = (id: string, group: number, before?: string) => {
    if (
      id === before ||
      (!idSet.has(id) && !apps.some((a) => a.ID === id && a.Allowed))
    )
      return;
    let next = groups.map((g) => ({
      ...g,
      IDs: (g.IDs ?? []).filter((k) => k !== id),
    }));
    if (group >= 0) {
      const into = next[group].IDs;
      into.splice(
        before && into.includes(before) ? into.indexOf(before) : into.length,
        0,
        id,
      );
    }
    return save({ Groups: next }).then(() => {
      if (group >= 0 && !idSet.has(id)) {
        pick(id);
        if (state.SwitchOn) {
          tell(tr("已加入并自动折叠「{0}」", appMap.get(id)?.Name || id));
        }
      }
      if (!ids.length) {
        search("");
        document.querySelector("main")?.scrollTo(0, 0);
      }
    });
  };
  function drop(e: DragEvent, idx: number, before?: string) {
    e.preventDefault();
    e.stopPropagation();
    hover(-2);
    const id = e.dataTransfer.getData("text/plain");
    run(async () => move(id, idx, before));
  }
  function zone(idx: number) {
    return {
      onDragOver: (e: DragEvent) => {
        e.preventDefault();
        hover(idx);
      },
      onDrop: (e: DragEvent) => drop(e, idx),
      onDragLeave: () => hover(-2),
    };
  }
  const has = ids.length > 0;
  const switchOn = !!state.SwitchOn;
  const previewable = ids.filter((id) => {
    const a = appMap.get(id);
    return a?.Running && a.Allowed && !managedSet.has(id);
  });
  const selected = previewable.includes(picked) ? picked : previewable[0];
  const canTry = !!selected && !remaining && !state.Preview;
  const menuFirst = layout.Click !== "app";
  const activate = (id: string, original: boolean) =>
    action(original ? "OpenOriginal" : "ActivateCollected", id);
  const into = Math.max(
    0,
    groups.findIndex((g) => g.Name === destination),
  );
  return (
    <>
      <section className={"menuHero" + (!has ? " welcome" : "")}>
        <div className="heroCopy">
          <div className="eyebrow">
            <Layers />
            {tr("收纳栏")}
            <span>·</span>
            {tr("应用数 {0}", ids.length)}
            <span className={"switchBadge" + (switchOn ? " on" : "")}>
              {switchOn ? tr("开关已开启") : tr("开关已关闭")}
            </span>
          </div>
          <h2>
            {!has
              ? switchOn
                ? tr("收纳已开启")
                : tr("先选一个不常用的图标")
              : state.Preview
                ? tr("正在试收起")
                : managed.length
                  ? state.Checking
                    ? tr("正在核对图标")
                    : verified.length || visible.length
                      ? tr("已折叠 {0}", verified.length)
                      : tr("已关闭 {0} 个显示开关", managed.length)
                  : switchOn
                    ? tr("收纳已开启")
                    : tr("图标已展开")}
          </h2>
          <div className="heroCaption" role="status">
            {state.Preview
              ? tr("{0} 秒后恢复", remaining)
              : remaining
                ? tr("{0} 秒后收起", remaining)
                : !has
                  ? switchOn
                    ? tr("点应用旁的「加入」，添加后将自动折叠。")
                    : tr("点应用旁的「加入」。这一步不会隐藏图标。")
                  : visible.length
                    ? tr("仍有 {0} 个图标可见", visible.length)
                    : switchOn
                      ? tr(
                          "新加入的应用会自动折叠 · 左键点菜单栏图标打开面板，右键切换折叠",
                        )
                      : menuFirst
                        ? tr("拖动排序 · 点击图标打开原菜单")
                        : tr("拖动排序 · 点击图标打开应用")}
          </div>
          <div className="heroActions">
            <div className="heroSwitch">
              <span>{tr("收纳开关")}</span>
              <Toggle
                label={tr("收纳开关")}
                on={switchOn}
                disabled={busy}
                change={(on) =>
                  action("MenuAction", on ? "switchOn" : "switchOff", "")
                }
              />
            </div>
            {has && !state.Preview && (!managed.length || layout.Delay > 0) && (
              <Btn
                kind={
                  ids.length === 1 && canTry && !managed.length
                    ? "heroSecondary"
                    : "primary"
                }
                disabled={busy}
                onClick={() =>
                  action("MenuAction", managed.length ? "peek" : "fold", "")
                }
              >
                <Archive />
                {managed.length ? tr("暂时展开") : tr("全部折叠")}
              </Btn>
            )}
            {(state.NeedsRestore || managed.length > 0 || remaining > 0) && (
              <Btn
                kind={
                  state.Preview || layout.Delay === 0
                    ? "primary"
                    : "heroSecondary"
                }
                disabled={busy}
                onClick={() => action("MenuAction", "restore", "")}
              >
                <Undo2 />
                {tr("全部恢复")}
              </Btn>
            )}
            {state.Preview && (
              <Btn
                disabled={busy}
                onClick={() => action("MenuAction", "foldOne", state.Preview)}
              >
                <Archive />
                {tr("保持收起")}
              </Btn>
            )}
            {ids.length === 1 && canTry && (
              <Btn
                kind="primary"
                disabled={busy}
                onClick={() => action("MenuAction", "preview", selected)}
              >
                <Timer />
                {tr("试收起 15 秒")}
              </Btn>
            )}
            {!has && (
              <div className="welcomeSteps">
                <span>
                  <Plus />
                  {tr("加入分组")}
                </span>
                <ChevronRight />
                <span>
                  <Timer />
                  {tr("试收起 15 秒")}
                </span>
                <ChevronRight />
                <span>{tr("从 M 找回")}</span>
              </div>
            )}
          </div>
        </div>
        <div className="menuArt" aria-hidden="true">
          <Landscape />
          <div className="barIllustration">
            {managed.length ? <ChevronRight /> : <ChevronLeft />}
            {ids
              .filter((id) => !verified.includes(id))
              .slice(0, 3)
              .map((id) => (
                <AppIcon key={id} app={appMap.get(id)} />
              ))}
            <Logo />
            <span
              className={"barSwitch" + (switchOn || managed.length ? " on" : "")}
            >
              <span className="barSwitchKnob" />
            </span>
            <Wifi />
            <BatteryFull />
            <SlidersHorizontal />
          </div>
        </div>
      </section>
      {state.Warning && (
        <div className="warn recovery" role="alert">
          {tr(state.Warning)} <Open id="bar">{tr("系统菜单栏设置")}</Open>
        </div>
      )}
      {visible.length > 0 && (
        <details className="menuIssues" open={visible.length === 1}>
          <summary>
            {tr("仍有 {0} 个图标可见", visible.length)} · {tr("查看详情")}
          </summary>
          {visible.map((id) => {
            const repair = state.Repairable?.includes(id);
            return (
              <div className="warn recovery row wrap" role="status" key={id}>
                <b>
                  {appMap.get(id)?.Name || id} · {tr("仍可见")}
                </b>
                {repair && (
                  <span>{tr("补充失效的菜单栏关联，恢复时撤销。")}</span>
                )}
                {repair && (
                  <Btn
                    disabled={busy}
                    onClick={() =>
                      run(() => action("MenuAction", "repair", id))
                    }
                  >
                    {tr("临时修复并折叠")}
                  </Btn>
                )}
                <Btn
                  disabled={busy}
                  onClick={() => run(() => action("MenuAction", "retry", id))}
                >
                  <RefreshCw />
                  {tr("重试折叠")}
                </Btn>
              </div>
            );
          })}
        </details>
      )}
      {!state.Checking && managed.length > verified.length + visible.length && (
        <div className="row wrap recovery" role="status">
          <small>{tr("部分图标尚未验证。")}</small>
          {!state.Trusted && (
            <small>
              {tr("辅助功能可核对图标并打开原菜单，也可手动点展开后的图标。")}
            </small>
          )}
          {!state.Trusted && <Open id="access">{tr("辅助功能")}</Open>}
        </div>
      )}
      {state.Preview && (
        <div className="row wrap tryMenu">
          <b>{appMap.get(state.Preview)?.Name || state.Preview}</b>
          <span>
            {menuFirst
              ? tr("点菜单栏的 M，在分组中找回这个图标。")
              : tr("点菜单栏的 M，再从图标的「…」打开原菜单。")}
          </span>
          <Btn
            disabled={busy}
            onClick={() =>
              state.Trusted
                ? action("OpenOriginal", state.Preview)
                : action("MenuAction", "cancelPreview", "")
            }
          >
            {state.Trusted ? tr("展开并打开原菜单") : tr("恢复图标")}
          </Btn>
          {!state.Trusted && (
            <>
              <small>{tr("未授权辅助功能时，点击图标会先展开")}</small>
              <Open id="access">{tr("辅助功能")}</Open>
            </>
          )}
        </div>
      )}
      {finished &&
        idSet.has(finished) &&
        !managedSet.has(finished) &&
        !remaining &&
        !state.Warning && (
          <div className="tryMenu row wrap" role="status">
            <span>
              {tr(
                "「{0}」已恢复，仍保留在分组中。",
                appMap.get(finished)?.Name || finished,
              )}
            </span>
            <Btn
              disabled={busy}
              onClick={async () => {
                await action("MenuAction", "foldOne", finished);
                finish("");
              }}
            >
              {tr("保持收起")}
            </Btn>
            <Btn kind="plain" title={tr("关闭")} onClick={() => finish("")}>
              <X />
            </Btn>
          </div>
        )}
      <Panel
        title={
          <>
            <PanelTop />
            {tr("收纳栏")}{" "}
          </>
        }
        action={
          <div className="row">
            {!creating && (
              <Btn
                kind="plain"
                disabled={busy || groups.length >= 12}
                onClick={() => setCreating(true)}
              >
                <FolderPlus />
                {tr("新建分组")}
              </Btn>
            )}
            <Btn kind="plain" title={tr("刷新菜单栏")} onClick={m.next}>
              <RefreshCw />
            </Btn>
          </div>
        }
      >
        {ids.length > 1 && canTry && (
          <div className="tryOne row wrap">
            <select
              aria-label={tr("选择试收起的图标")}
              value={selected}
              onChange={(e) => pick(e.target.value)}
            >
              {previewable.map((id) => (
                <option value={id} key={id}>
                  {appMap.get(id)?.Name || id}
                </option>
              ))}
            </select>
            <Btn
              kind="soft"
              disabled={busy}
              onClick={() => action("MenuAction", "preview", selected)}
            >
              <Timer />
              {tr("试收起 15 秒")}
            </Btn>
          </div>
        )}
        {creating && (
          <form
            className="row wrap newGroup"
            onKeyDown={(e) => {
              if (e.key === "Escape" && !e.nativeEvent.isComposing) {
                rename("");
                setCreating(false);
              }
            }}
            onSubmit={(e) => {
              e.preventDefault();
              if (!name.trim() || busy || groups.length >= 12) return;
              run(async () => {
                await save({
                  Groups: [...groups, { Name: name.trim(), IDs: [] }],
                });
                rename("");
                setCreating(false);
              });
            }}
          >
            <input
              aria-label={tr("新分组名称")}
              autoFocus
              name="group"
              autoComplete="off"
              placeholder={tr("新分组名称")}
              value={name}
              maxLength={20}
              onChange={(e) => rename(e.target.value)}
            />
            <button
              className="primary"
              disabled={!name.trim() || busy || groups.length >= 12}
            >
              <FolderPlus />
              {tr("新建分组")}{" "}
            </button>
            <button
              type="button"
              className="plain"
              onClick={() => {
                rename("");
                setCreating(false);
              }}
            >
              {tr("取消")}
            </button>
          </form>
        )}
        {groups.map((g, i) => (
          <div
            className={"group " + (target === i ? "over" : "")}
            key={g.Name}
            {...zone(i)}
          >
            <div className="between">
              {renaming === g.Name ? (
                <form
                  className="row renameGroup"
                  onKeyDown={(e) => {
                    if (e.key === "Escape" && !e.nativeEvent.isComposing) {
                      setRenaming("");
                      setRenameVal("");
                    }
                  }}
                  onSubmit={(e) => {
                    e.preventDefault();
                    const trimmed = renameVal.trim();
                    if (!trimmed || busy) return;
                    void run(async () => {
                      await action("RenameGroup", g.Name, trimmed);
                      setRenaming("");
                      setRenameVal("");
                    });
                  }}
                >
                  <input
                    autoFocus
                    maxLength={20}
                    aria-label={tr("重命名分组")}
                    value={renameVal}
                    onChange={(e) => setRenameVal(e.target.value)}
                  />
                  <button
                    className="primary"
                    type="submit"
                    disabled={!renameVal.trim() || busy}
                    aria-label={tr("保存")}
                    title={tr("保存")}
                  >
                    <Check />
                  </button>
                  <button
                    className="plain"
                    type="button"
                    aria-label={tr("取消")}
                    title={tr("取消")}
                    onClick={() => {
                      setRenaming("");
                      setRenameVal("");
                    }}
                  >
                    <X />
                  </button>
                </form>
              ) : (
                <b>
                  {groupName(g.Name)} <small>{g.IDs?.length ?? 0}</small>
                </b>
              )}
              <div className="row">
                {g.IDs?.length > 0 && (
                  <Btn
                    kind="plain"
                    disabled={busy || !!state.Preview}
                    onClick={() => action("MenuAction", "group", g.Name)}
                  >
                    {g.IDs.every((id) => managedSet.has(id))
                      ? tr("展开分组")
                      : tr("折叠分组")}
                  </Btn>
                )}
                {renaming !== g.Name && (
                  <Btn
                    kind="plain"
                    disabled={busy}
                    title={tr("重命名分组")}
                    onClick={() => {
                      setRenaming(g.Name);
                      setRenameVal(g.Name);
                    }}
                  >
                    <Pencil />
                  </Btn>
                )}
                {groups.length > 1 && (
                  <Btn
                    kind="plain"
                    title={tr("移除分组并恢复其中的图标")}
                    onClick={() => {
                      if (
                        !g.IDs?.length ||
                        window.confirm(tr("移除分组并恢复其中的图标"))
                      )
                        return save({
                          Groups: groups.filter((_, j) => j !== i),
                        });
                    }}
                  >
                    <X />
                  </Btn>
                )}
              </div>
            </div>
            <div className="tiles">
              {(g.IDs ?? []).map((id) => {
                const a = appMap.get(id);
                const showMenu = menuFirst && !!a?.Running;
                const title =
                  (showMenu ? tr("展开并打开原菜单") : tr("打开应用")) +
                  " · " +
                  (a?.Name || id);
                return (
                  <div
                    className={
                      "tile" + (verified.includes(id) ? " folded" : "")
                    }
                    draggable
                    onDragStart={(e) =>
                      e.dataTransfer.setData("text/plain", id)
                    }
                    onDrop={(e) => drop(e, i, id)}
                    key={id}
                    title={a?.Name || id}
                  >
                    <button
                      disabled={busy || !a}
                      title={title}
                      aria-label={title}
                      onClick={() => run(() => activate(id, showMenu))}
                    >
                      <AppIcon app={a} />
                      <span className="tileName">{a?.Name || id}</span>
                      <small>
                        {!a?.Running
                          ? tr("未运行")
                          : visible.includes(id)
                            ? tr("仍可见")
                            : verified.includes(id)
                              ? tr("已折叠")
                              : managedSet.has(id)
                                ? state.Checking
                                  ? tr("正在核对图标")
                                  : tr("未验证")
                                : a.Allowed
                                  ? tr("已展开")
                                  : tr("系统已隐藏")}
                      </small>
                    </button>
                    {a?.Running && (
                      <Btn
                        kind="tileAlternate"
                        title={
                          (showMenu ? tr("打开应用") : tr("展开并打开原菜单")) +
                          " · " +
                          a.Name
                        }
                        disabled={busy}
                        onClick={() => activate(id, !showMenu)}
                      >
                        {showMenu ? <AppWindow /> : <MousePointerClick />}
                      </Btn>
                    )}
                    {groups.length > 1 && (
                      <select
                        className="moveGroup"
                        value={i}
                        aria-label={tr("移动到分组") + " · " + (a?.Name || id)}
                        onChange={(e) =>
                          run(async () => move(id, +e.target.value))
                        }
                      >
                        {groups.map((dest, n) => (
                          <option key={dest.Name} value={n}>
                            {groupName(dest.Name)}
                          </option>
                        ))}
                      </select>
                    )}
                    <Btn
                      kind="remove"
                      title={tr("移出分组") + " · " + (a?.Name || id)}
                      onClick={() => move(id, -1)}
                    >
                      <Minus />
                    </Btn>
                  </div>
                );
              })}
              {!g.IDs?.length && (
                <span className="dim">
                  {tr("拖入应用，或点应用右侧的加号。")}{" "}
                </span>
              )}
            </div>
          </div>
        ))}
        <Hint>
          {tr(
            "折叠会修改所选应用的显示开关，同一应用的图标一起变化。退出时尝试恢复。",
          )}{" "}
          {tr("左键单击菜单栏中的 Menvia 图标打开快捷面板，右键单击切换折叠。")}
        </Hint>
      </Panel>
      <Panel
        cls={has ? "" : "pickFirst"}
        title={tr("可收纳的应用")}
        action={
          <div className="row">
            <select
              aria-label={tr("可见应用")}
              value={tab}
              onChange={(e) => filter(e.target.value)}
            >
              <option value="running">{tr("正在运行")}</option>
              <option value="all">{tr("全部记录")}</option>
            </select>
            <input
              type="search"
              name="application"
              aria-label={tr("搜索应用")}
              autoComplete="off"
              placeholder={tr("搜索应用") + "　⌘F"}
              value={q}
              onChange={(e) => search(e.target.value)}
            />
          </div>
        }
      >
        {groups.length > 1 && (
          <div className="row destination">
            <label htmlFor="destination">{tr("加入分组")}</label>
            <select
              id="destination"
              value={groups[into].Name}
              onChange={(e) => choose(e.target.value)}
            >
              {groups.map((g) => (
                <option key={g.Name} value={g.Name}>
                  {groupName(g.Name)}
                </option>
              ))}
            </select>
          </div>
        )}
        <div
          className={"catalog " + (target === -1 ? "over" : "")}
          {...zone(-1)}
        >
          {available.map((a) => (
            <div
              className="appRow"
              key={a.ID}
              draggable={a.Allowed}
              onDragStart={(e) => e.dataTransfer.setData("text/plain", a.ID)}
            >
              <GripVertical />
              <AppIcon app={a} />
              <span title={a.ID}>{a.Name}</span>
              {a.Allowed ? (
                <Btn
                  disabled={busy}
                  title={
                    tr("加入{0}", groupName(groups[into].Name)) + " · " + a.Name
                  }
                  onClick={() => move(a.ID, into)}
                >
                  <Plus />
                  {!has && tr("加入")}
                </Btn>
              ) : (
                <span className="dim">{tr("系统已隐藏")}</span>
              )}
            </div>
          ))}
        </div>
        {!available.length && (
          <div className="between wrap emptyMatch">
            <Hint>{tr("当前没有匹配项，试试切换到「全部记录」。")}</Hint>
            {hasHiddenMatches && (
              <Btn kind="soft" onClick={() => filter("all")}>
                {tr("切换到全部记录")}
              </Btn>
            )}
          </div>
        )}
      </Panel>
      <Panel
        title={tr("展开行为")}
        action={<Open id="bar">{tr("系统菜单栏设置")}</Open>}
      >
        <Pair label={tr("点击收纳图标时")}>
          <select
            aria-label={tr("点击收纳图标时")}
            ref={options}
            value={layout.Click || "menu"}
            onChange={(e) =>
              run(() =>
                save({ Click: e.target.value === "app" ? "app" : "menu" }),
              )
            }
          >
            <option value="menu">{tr("展开并打开原菜单")}</option>
            <option value="app">{tr("打开应用")}</option>
          </select>
        </Pair>
        <Hint>{tr("面板和工作台使用相同操作。未运行时会启动应用。")}</Hint>
        <Pair label={tr("暂时展开后自动收起")}>
          <select
            aria-label={tr("暂时展开后自动收起")}
            value={layout.Delay}
            onChange={(e) => run(() => save({ Delay: +e.target.value }))}
          >
            {[0, 5, 10, 15, 30, 60, 120].map((n) => (
              <option key={n} value={n}>
                {n ? tr("{0} 秒", n) : tr("保持展开")}
              </option>
            ))}
          </select>
        </Pair>
        <Pair label={tr("全局折叠快捷键　⌘ ⌥ M")}>
          <Toggle
            on={layout.Shortcut}
            label={tr("启用折叠快捷键")}
            change={(v) => save({ Shortcut: v })}
          />
        </Pair>
        <Pair
          label={
            state.Trusted
              ? tr("辅助功能已授权，可尝试直接打开原菜单")
              : tr("未授权辅助功能时，点击图标会先展开")
          }
        >
          <Open id="access">{tr("辅助功能")}</Open>
        </Pair>
      </Panel>
      {has && (
        <Panel
          title={tr("启动时收起")}
          action={<Jump id="login">{tr("登录时启动 Menvia")}</Jump>}
        >
          <Hint>
            {tr(
              "只在 Menvia 启动时收起选中的分组。退出时恢复，异常恢复后跳过一次。",
            )}
          </Hint>
          {groups.map((g) => {
            const selected = layout.StartupGroups ?? [];
            const enabled = selected.includes(g.Name);
            if (!enabled && !g.IDs?.length) return null;
            return (
              <Pair key={g.Name} label={groupName(g.Name)}>
                <Toggle
                  label={tr("启动时收起") + " · " + groupName(g.Name)}
                  on={enabled}
                  change={(on) =>
                    save({
                      StartupGroups: on
                        ? [...selected, g.Name]
                        : selected.filter((name) => name !== g.Name),
                    })
                  }
                />
              </Pair>
            );
          })}
        </Panel>
      )}
    </>
  );
}
export function Storage({ stats }: { stats: Snapshot["Stats"] }) {
  const [tab, set] = useState("Directory"),
    [dup, change] = useState(false),
    [busy, wait] = useState(false),
    [selected, setSelected] = useState<string[]>([]);
  const selectedSet = useMemo(() => new Set(selected), [selected]);
  const scan = useData<Scan>("ScanState"),
    d = scan.data;
  const active = d?.Phase === "扫描中" || d?.Phase === "校验重复文件";
  useEffect(() => {
    setSelected([]);
  }, [d?.Root, tab]);
  useEffect(() => {
    if (!active) return;
    let timer: number;
    const resume = () => {
      clearTimeout(timer);
      if (!document.hidden) timer = window.setTimeout(scan.next, 420);
    };
    document.addEventListener("visibilitychange", resume);
    resume();
    return () => {
      clearTimeout(timer);
      document.removeEventListener("visibilitychange", resume);
    };
  }, [d, active, scan.error]);
  async function start(kind: string) {
    wait(true);
    try {
      await call("ChooseScan", kind, dup);
      setSelected([]);
      set(kind === "cache" ? "Cache" : "Directory");
      scan.next();
    } finally {
      wait(false);
    }
  }
  const togglePick = (p: string, checked: boolean) => {
    setSelected((prev) =>
      checked
        ? prev.includes(p)
          ? prev
          : [...prev, p]
        : prev.filter((x) => x !== p),
    );
  };
  async function trashSelected() {
    if (!selected.length) return;
    wait(true);
    try {
      // The backend confirms each batch separately. Stop on cancellation
      // and keep the unprocessed paths selected for the next attempt.
      let total = 0;
      while (total < selected.length) {
        const batch = selected.slice(total, total + 100);
        const moved = await call<number>("TrashScanItems", batch);
        if (!moved) break;
        total += moved;
        setSelected(selected.slice(total));
        if (moved !== batch.length) break;
      }
      if (total) tell(tr("已移入废纸篓 {0} 项", total));
    } catch (error) {
      setSelected([]);
      throw error;
    } finally {
      scan.next();
      wait(false);
    }
  }
  const canSelect = d?.Phase === "完成" && tab !== "Directory";
  const tabs: Record<string, string> = {
    Directory: tr("目录占用"),
    Largest: tr("大文件"),
    Duplicates: tr("重复文件"),
    Cache: tr("缓存"),
  };
  const rows = d?.[tab as "Directory" | "Largest" | "Cache"] ?? [];
  const show = (p: string) => (
    <Btn
      title={tr("在访达中显示")}
      kind="plain"
      onClick={() => call("Reveal", p)}
    >
      <FolderOpen />
    </Btn>
  );
  return (
    <>
      <Panel
        title={tr("启动磁盘")}
        action={
          <div className="row wrap">
            <Jump id="clean">{tr("深度清理")}</Jump>
            <Open id="storage">{tr("系统存储设置")}</Open>
          </div>
        }
      >
        <Disk stats={stats} />
        <Progress n={1 - stats.Free / stats.Disk} />
        <div className="between dim">
          <span>
            {tr("已用和预留")} {bytes((stats.Disk - stats.Free) * 1e9)}
          </span>
          <span>{tr("数据卷即时可用容量")}</span>
        </div>
      </Panel>
      <Panel
        title={tr("文件分析")}
        action={
          <div className="row">
            {active ? (
              <Btn onClick={() => call("StopScan")}>{tr("取消扫描")}</Btn>
            ) : (
              <>
                <Btn disabled={busy} onClick={() => start("cache")}>
                  {tr("分析用户缓存")}{" "}
                </Btn>
                <Btn
                  kind="primary"
                  disabled={busy}
                  onClick={() => start("folder")}
                >
                  <FolderOpen />
                  {tr("选择文件夹")}{" "}
                </Btn>
              </>
            )}
          </div>
        }
      >
        <Pair label={tr("校验重复文件 · SHA-256")}>
          <Toggle label={tr("校验重复文件")} on={dup} change={change} />
        </Pair>
        {scan.error && <p className="warn">{scan.error}</p>}
        {!d?.Root ? (
          <div className="empty">
            <HardDrive />
            <b>{tr("选择一个目录开始分析")}</b>
            <p>{tr("文件只在本机读取，不跟随符号链接或下载云端占位文件。")}</p>
            <Jump id="clean">{tr("整机深度清理")}</Jump>
          </div>
        ) : (
          <>
            <p className="path" title={d.Root}>
              {d.Root}
            </p>
            <div className="row wrap">
              <span className="status">{tr(d.Phase)}</span>
              <b>{bytes(d.Total)}</b>
              <small>
                {tr(
                  "文件 {0} · 跳过 {1} · 已校验 {2}",
                  d.Count.toLocaleString(document.documentElement.lang),
                  d.Skipped,
                  d.Hashed,
                )}
              </small>
            </div>
            {d.Error && <p className="warn">{tr(d.Error)}</p>}
            <div className="seg wide">
              {Object.entries(tabs).map(([k, v]) => (
                <button key={k} aria-pressed={tab === k} onClick={() => set(k)}>
                  {v}
                </button>
              ))}
            </div>
            {canSelect &&
              (selected.length > 0 ||
                (tab === "Duplicates" && !!d.Duplicates?.length)) && (
                <div className="row wrap cleanBar">
                  {tab === "Duplicates" && !!d.Duplicates?.length && (
                    <Btn
                      disabled={busy}
                      onClick={() =>
                        setSelected(
                          d.Duplicates.flatMap((grp) => grp.Files.slice(1)),
                        )
                      }
                    >
                      {tr("保留首份，其余选中")}
                    </Btn>
                  )}
                  {selected.length > 0 && (
                    <>
                      <Btn
                        kind="danger"
                        disabled={busy}
                        onClick={trashSelected}
                      >
                        <Trash2 />
                        {tr("移到废纸篓 ({0})", selected.length)}
                      </Btn>
                      <Btn
                        kind="plain"
                        disabled={busy}
                        onClick={() => setSelected([])}
                      >
                        {tr("取消选择")}
                      </Btn>
                    </>
                  )}
                </div>
              )}
            {tab === "Duplicates" ? (
              <>
                <Hint>
                  {tr(
                    "重复内容共 {0}。可回收空间受 APFS 克隆和快照影响。",
                    bytes(d.Reclaimable),
                  )}
                </Hint>
                {d.Duplicates?.map((group) => (
                  <div className="dupe" key={group.Files[0]}>
                    <b>
                      {tr(
                        "{0} 份 · 每份 {1}",
                        group.Files.length,
                        bytes(group.Size),
                      )}
                    </b>
                    {group.Files.map((p) => (
                      <div className="fileRow" key={p}>
                        {canSelect && (
                          <input
                            type="checkbox"
                            aria-label={tr("选择 {0}", p)}
                            disabled={busy}
                            checked={selectedSet.has(p)}
                            onChange={(e) => togglePick(p, e.target.checked)}
                          />
                        )}
                        <span title={p}>{p}</span>
                        {show(p)}
                      </div>
                    ))}
                  </div>
                ))}
                {!d.Duplicates?.length && (
                  <Hint>
                    {active
                      ? tr("扫描结束后显示结果")
                      : tr("当前没有已确认的重复文件。")}
                  </Hint>
                )}
              </>
            ) : (
              <>
                {rows.map((r: Row) => (
                  <div className="fileRow" key={r.Path}>
                    {canSelect && (
                      <input
                        type="checkbox"
                        aria-label={tr("选择 {0}", r.Path)}
                        disabled={busy}
                        checked={selectedSet.has(r.Path)}
                        onChange={(e) => togglePick(r.Path, e.target.checked)}
                      />
                    )}
                    <span title={r.Path}>
                      {r.Path.slice(d.Root.length + 1) || last(r.Path)}
                    </span>
                    <Progress
                      n={r.Size / Math.max(1, rows[0].Size)}
                      color="var(--teal)"
                    />
                    <b>{bytes(r.Size)}</b>
                    {show(r.Path)}
                  </div>
                ))}
                {!rows.length && (
                  <Hint>
                    {active
                      ? tr("正在统计文件…")
                      : tr("未找到符合条件的文件。")}
                  </Hint>
                )}
              </>
            )}
            <Hint>
              {tr(
                "按逻辑大小排序，最多显示 100 项。点文件夹图标在访达中核对文件。",
              )}{" "}
            </Hint>
          </>
        )}
      </Panel>
    </>
  );
}

import { tr } from "./i18n";
import { useState } from "react";
import {
  Play,
  Moon,
  Presentation,
  Download,
  Square,
  Trash2,
  Plus,
  Pin,
  X,
  ChevronRight,
  Settings2,
  Zap,
} from "lucide-react";
import {
  call,
  formatTime,
  modes,
  tell,
  useData,
  type LicenseInfo,
  type Rule,
  type Menu,
} from "./api";
import { Btn, Hint, Jump, Open, Pair, Panel, Toggle } from "./common";

const triggers: Record<string, string> = {
  manual: "手动场景",
  focus: "开启专注模式",
  power: "接通电源",
  battery: "改用电池",
  cpu: "CPU 达到阈值",
  memory: "内存压力升高",
  low: "电池电量偏低",
};
const blank: Rule = {
  Enabled: false,
  When: "manual",
  Mode: "icon",
  Menu: "none",
  Minutes: 0,
  Threshold: 80,
  Revert: true,
  Group: "",
  Name: "",
};
const templates = [
  {
    icon: Moon,
    name: "专注工作",
    when: "focus",
    mode: "icon",
    menu: "fold",
    minutes: 0,
    revert: true,
    desc: "开启专注模式时收起图标，结束后恢复。",
  },
  {
    icon: Presentation,
    name: "会议演示",
    when: "manual",
    mode: "icon",
    menu: "fold",
    minutes: 60,
    revert: true,
    desc: "手动收起图标，保持唤醒 60 分钟。",
  },
  {
    icon: Download,
    name: "长时间下载",
    when: "manual",
    mode: "network",
    menu: "none",
    minutes: 120,
    revert: true,
    desc: "显示下载速度，保持唤醒 120 分钟。",
  },
  {
    icon: Zap,
    name: "接通电源显示网速",
    when: "power",
    mode: "cpu_net",
    menu: "none",
    minutes: 0,
    revert: false,
    desc: "接电时显示 CPU 和下载速度，拔电后仍保留。",
  },
];
export type SceneDraft = { rule: Rule; index: number; original?: Rule };
export function Automation({
  draft,
  setDraft,
}: {
  draft: SceneDraft | null;
  setDraft: (d: SceneDraft | null) => void;
}) {
  const edit = draft?.rule;
  const idx = draft?.index ?? -1;
  const [busy, setBusy] = useState(false);
  const license = useData<LicenseInfo>("License");
  const free =
    !!license.data && license.data.Tier !== "local" && !license.data.Pro;
  const menu = useData<Menu>(edit && edit.Menu !== "none" ? "MenuState" : "");
  const a = useData<{
    Rules: Rule[];
    Error: string;
    Last: string;
    Active: number;
    Until: number;
    Temporary: boolean;
  }>("Automations", 5000);
  const rules = a.data?.Rules ?? [];
  const active = a.data?.Active || 0;
  const groups = menu.data?.Layout?.Groups || [];
  const affected = groups
    .filter((g) => !edit?.Group || edit.Group === g.Name)
    .flatMap((g) => g.IDs || []);
  const blocked =
    !!edit &&
    edit.Menu !== "none" &&
    (!menu.data || !!menu.error || !!menu.data.Issue || !affected.length);
  const stale =
    !!a.data &&
    idx >= 0 &&
    JSON.stringify(draft?.original) !== JSON.stringify(rules[idx]);
  const canRun = edit?.When === "manual" && edit.Revert;
  const disabled = busy || !a.data || !!a.error || !!active || blocked || stale;
  const sceneName = (r: Rule) => r.Name || tr(triggers[r.When]);
  function begin(rule: Rule, index = -1) {
    setDraft({ rule, index, original: index === -1 ? undefined : rule });
    document.querySelector("main")?.scrollTo(0, 0);
  }
  async function execute(method: string, ...args: unknown[]) {
    if (busy) return;
    setBusy(true);
    try {
      await call(method, ...args);
      if (method === "RunOnce" || method === "SaveRules") setDraft(null);
    } finally {
      a.next();
      setBusy(false);
    }
  }
  async function save(next: Rule[]) {
    await execute("SaveRules", next);
  }
  const patch = (p: Partial<Rule>) => {
    if (draft) setDraft({ ...draft, rule: { ...draft.rule, ...p } });
  };
  return (
    <>
      {!edit && (
        <div className="between toolbar">
          <span className="dim">
            {tr("一次运行一个可恢复场景。手动更改优先。")}
          </span>
          <Btn
            kind="primary"
            disabled={!!active || busy || !a.data}
            onClick={() => begin({ ...blank })}
          >
            <Plus />
            {tr("新增规则")}{" "}
          </Btn>
        </div>
      )}
      {active > 0 && rules[active - 1] && (
        <section className="menuHero">
          <div className="heroCopy">
            <div className="eyebrow">{tr("正在运行")}</div>
            <h2>{sceneName(rules[active - 1])}</h2>
            {!!a.data?.Until && (
              <div className="heroCaption">
                {tr("结束时间")}　{formatTime(a.data.Until)}
              </div>
            )}
          </div>
          <Btn
            kind="primary"
            disabled={busy}
            onClick={() => execute("StopScene")}
          >
            <Square />
            {tr("结束场景")}
          </Btn>
        </section>
      )}
      {!edit && !active && (
        <div className="grid two presets">
          {templates.map(
            ({ icon: Icon, name, when, mode, menu, minutes, revert, desc }) => (
              <button
                key={name}
                className="card preset"
                onClick={() => {
                  begin({
                    ...blank,
                    Name: tr(name),
                    When: when,
                    Mode: mode,
                    Menu: menu,
                    Minutes: minutes,
                    Revert: revert,
                    Enabled: when !== "manual",
                  });
                }}
              >
                <Icon aria-hidden="true" />
                <b>
                  {tr(name)} {free && <small className="proTag">Pro</small>}
                </b>
                <span>{tr(desc)}</span>
                <ChevronRight aria-hidden="true" />
              </button>
            ),
          )}
        </div>
      )}
      {edit && (
        <Panel
          cls="sceneEditor"
          title={
            <>
              {idx < 0 ? tr("新建场景") : tr("编辑场景")}{" "}
              {free && <small className="proTag">Pro</small>}
            </>
          }
          action={
            <Btn
              kind="plain"
              title={tr("取消")}
              disabled={busy}
              onClick={() => setDraft(null)}
            >
              <X />
            </Btn>
          }
        >
          <div className="scenePreview">
            <div className="sceneSummary">
              <b>{sceneName(edit)}</b>
              <span>
                {tr(triggers[edit.When])} · {tr(modes[edit.Mode])}
                {edit.Minutes > 0 && " · " + tr("唤醒 {0} 分钟", edit.Minutes)}
              </span>
              {edit.Menu !== "none" && affected.length > 0 && !blocked && (
                <span>
                  {edit.Menu === "fold" ? tr("折叠分组") : tr("恢复图标")} ·{" "}
                  {affected
                    .map(
                      (id) =>
                        menu.data?.Apps?.find((app) => app.ID === id)?.Name ||
                        id,
                    )
                    .join("、")}
                </span>
              )}
              {edit.Menu === "fold" && (
                <small>
                  {tr("只收起菜单栏图标，不会关闭通知或隐藏窗口。")}
                </small>
              )}
              {edit.Minutes > 0 && (
                <small>
                  {tr("保持屏幕和系统唤醒，按计时结束，不检测任务进度。")}
                </small>
              )}
              {!edit.Revert && (
                <small>{tr("结束后不会自动恢复，指标将保存为默认值。")}</small>
              )}
              {stale && (
                <span role="alert">
                  {tr("原规则已更改，请取消后重新编辑。")}
                </span>
              )}
            </div>
            <div className="row wrap">
              {canRun && (
                <Btn
                  kind="primary"
                  disabled={disabled}
                  onClick={() =>
                    execute("RunOnce", {
                      ...edit,
                      Enabled: false,
                      Pinned: false,
                    })
                  }
                >
                  <Play />
                  {tr("仅运行一次")}
                </Btn>
              )}
              <Btn
                kind={canRun ? "soft" : "primary"}
                disabled={disabled}
                onClick={() =>
                  save(
                    idx < 0
                      ? [...rules, edit]
                      : rules.map((r, i) => (i === idx ? edit : r)),
                  )
                }
              >
                {tr("保存规则")}
              </Btn>
            </div>
          </div>
          {blocked && (menu.error || menu.data) && (
            <div className="warn row wrap">
              {menu.error ||
                (menu.data?.Issue
                  ? tr("菜单栏列表只读")
                  : tr("先把应用加入收纳分组"))}
              <Jump id="menu">{tr("管理菜单栏")}</Jump>
              <Btn kind="plain" onClick={menu.next}>
                {tr("重试")}
              </Btn>
            </div>
          )}
          {edit.When !== "manual" && edit.Enabled && (
            <Hint>{tr("条件已满足时，保存后会立即执行。")}</Hint>
          )}
          {edit.When === "focus" && (
            <Hint>{tr("跟随系统专注模式，不会主动开启专注。")}</Hint>
          )}
          <Pair label={tr("场景名称")}>
            <input
              autoComplete="off"
              name="scene"
              aria-label={tr("场景名称")}
              maxLength={40}
              value={edit.Name || ""}
              placeholder={tr(triggers[edit.When])}
              onChange={(e) => patch({ Name: e.target.value })}
            />
          </Pair>
          <Pair label={tr("触发条件")}>
            <select
              aria-label={tr("触发条件")}
              value={edit.When}
              onChange={(e) =>
                patch({
                  When: e.target.value,
                  Pinned: e.target.value === "manual" && !!edit.Pinned,
                  Enabled:
                    e.target.value !== "manual" &&
                    edit.When !== "manual" &&
                    edit.Enabled,
                  Threshold: e.target.value === "low" ? 20 : 80,
                })
              }
            >
              {Object.entries(triggers).map(([k, v]) => (
                <option value={k} key={k}>
                  {tr(v)}
                </option>
              ))}
            </select>
          </Pair>
          {["cpu", "low"].includes(edit.When) && (
            <Pair label={tr("阈值 (%)")}>
              <input
                type="number"
                min={1}
                max={100}
                value={edit.Threshold}
                onChange={(e) => patch({ Threshold: +e.target.value })}
              />
            </Pair>
          )}
          <Pair label={tr("切换菜单栏指标")}>
            <select
              aria-label={tr("规则指标")}
              value={edit.Mode}
              onChange={(e) => patch({ Mode: e.target.value })}
            >
              {Object.entries(modes).map(([k, v]) => (
                <option key={k} value={k}>
                  {tr(v)}
                </option>
              ))}
            </select>
          </Pair>
          <Pair label={tr("收纳分组")}>
            <select
              aria-label={tr("分组动作")}
              value={edit.Menu}
              onChange={(e) =>
                patch({
                  Menu: e.target.value,
                  Group: e.target.value === "none" ? "" : edit.Group,
                })
              }
            >
              <option value="none">{tr("保持原样")}</option>
              <option value="fold">{tr("全部折叠")}</option>
              <option value="restore">{tr("全部恢复")}</option>
            </select>
          </Pair>
          {edit.Menu !== "none" && (
            <Pair label={tr("目标分组")}>
              <select
                value={edit.Group || ""}
                aria-label={tr("目标分组")}
                onChange={(e) => patch({ Group: e.target.value })}
              >
                <option value="">{tr("全部分组")}</option>
                {groups.map((g) => (
                  <option key={g.Name} value={g.Name}>
                    {g.Name === "收纳" ? tr("收纳") : g.Name}
                  </option>
                ))}
              </select>
            </Pair>
          )}
          <Pair label={tr("保持唤醒")}>
            <select
              aria-label={tr("场景唤醒时长")}
              value={edit.Minutes}
              onChange={(e) => patch({ Minutes: +e.target.value })}
            >
              {[0, 15, 30, 60, 120].map((n) => (
                <option value={n} key={n}>
                  {n ? tr("{0} 分钟", n) : tr("不改变")}
                </option>
              ))}
            </select>
          </Pair>
          <Pair label={tr("结束时恢复原状态")}>
            <Toggle
              label={tr("结束时恢复原状态")}
              on={!!edit.Revert}
              change={(v) => patch({ Revert: v })}
            />
          </Pair>
          {edit.When !== "manual" && (
            <Pair label={tr("自动执行")}>
              <Toggle
                label={tr("自动执行")}
                on={edit.Enabled}
                change={(v) => patch({ Enabled: v })}
              />
            </Pair>
          )}
          {edit.Revert && (
            <Hint>
              {edit.Minutes
                ? tr("唤醒计时结束时也会结束场景。")
                : tr("可随时从面板结束场景。")}
            </Hint>
          )}
        </Panel>
      )}
      {a.error && <p className="warn">{a.error}</p>}
      {a.data?.Error && (
        <div className="warn row wrap">
          <span>{tr(a.data.Error)}</span>
          {(a.data.Error === "无法读取专注模式状态" ||
            a.data.Error === "系统专注模式数据不可用") && (
            <Open id="files">{tr("完全磁盘访问权限")}</Open>
          )}
        </div>
      )}
      {!edit &&
        rules.map((r, i) =>
          a.data?.Temporary && active === i + 1 ? null : (
            <Panel
              key={i}
              title={
                sceneName(r) +
                (["cpu", "low"].includes(r.When)
                  ? " · " + r.Threshold + "%"
                  : "")
              }
              action={
                <div className="row">
                  {!active && r.When === "manual" && (
                    <Btn
                      kind={r.Pinned ? "soft" : "plain"}
                      title={r.Pinned ? tr("取消置顶") : tr("置顶到快捷面板")}
                      disabled={busy}
                      onClick={() =>
                        save(
                          rules.map((item, n) => ({
                            ...item,
                            Pinned: n === i && !r.Pinned,
                          })),
                        )
                      }
                    >
                      <Pin />
                      {r.Pinned && tr("已置顶")}
                    </Btn>
                  )}
                  {!active && r.When !== "manual" && (
                    <Toggle
                      label={tr("启用规则")}
                      on={r.Enabled}
                      change={(v) =>
                        save(
                          rules.map((el, n) =>
                            n === i ? { ...el, Enabled: v } : el,
                          ),
                        )
                      }
                    />
                  )}
                  <Btn
                    kind="plain"
                    disabled={!!active || busy}
                    title={tr("编辑规则")}
                    onClick={() => {
                      begin(r, i);
                    }}
                  >
                    <Settings2 />
                  </Btn>
                  <Btn
                    kind="plain"
                    disabled={!!active || busy}
                    title={tr("删除规则")}
                    onClick={() => {
                      if (window.confirm(tr("删除规则")))
                        return save(rules.filter((_, n) => n !== i));
                    }}
                  >
                    <Trash2 />
                  </Btn>
                </div>
              }
            >
              <div className="between">
                <span className="dim">
                  {r.Name && tr(triggers[r.When]) + " · "}
                  {tr(modes[r.Mode])} ·{" "}
                  {r.Menu === "fold"
                    ? tr("折叠分组")
                    : r.Menu === "restore"
                      ? tr("恢复图标")
                      : tr("分组不变")}
                  {r.Group
                    ? " · " + (r.Group === "收纳" ? tr("收纳") : r.Group)
                    : ""}
                  {r.Minutes ? " · " + tr("唤醒 {0} 分钟", r.Minutes) : ""}
                  {r.Revert ? " · " + tr("结束时恢复原状态") : ""}
                </span>
                <Btn
                  disabled={busy || active === i + 1}
                  onClick={async () => {
                    await execute(active > 0 ? "SwitchRule" : "RunRule", i);
                    tell(tr("已执行场景"));
                  }}
                >
                  <Play />
                  {active > 0 && active !== i + 1
                    ? tr("切换场景")
                    : tr("执行")}{" "}
                </Btn>
              </div>
            </Panel>
          ),
        )}
      {a.data?.Last && <Hint>{a.data.Last}</Hint>}
    </>
  );
}

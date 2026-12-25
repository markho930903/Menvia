import { tr, setLanguage, type Language } from "./i18n";
import { useState, useEffect, useRef } from "react";
import { createRoot } from "react-dom/client";
import {
  PanelTop,
  Activity,
  Eraser,
  LayoutGrid,
  Cpu,
  HardDrive,
  Wifi,
  BatteryMedium,
  Wrench,
  Blend,
  Sparkles,
  Settings2,
  RefreshCw,
} from "lucide-react";
import { useData, type Snapshot, call, go } from "./api";
import { Btn, Load, Logo } from "./common";
import { Overview, Energy, Network, Resource } from "./overview";
import { Storage, MenuPage } from "./organize";
import { Applications, Tools, Settings } from "./extras";
import { Automation, type SceneDraft } from "./scenes";
import { LicenseOffer } from "./license";
import { Clean } from "./clean";
import { AppearancePanel, useAppearance } from "./appearance";
import "./style.css";

// Install before the first asynchronous language lookup. The native window
// may already be ready while React is still waiting for its initial catalog.
let startView = document.documentElement.dataset.start || "overview";
const rememberView = (event: Event) => {
  startView = (event as CustomEvent).detail;
};
window.addEventListener("navigate", rememberView);
// Keep the original command-number destinations and native deep links.
const links = [
  ["overview", "系统概览"],
  ["menu", "菜单栏"],
  ["resource", "系统资源"],
  ["storage", "存储空间"],
  ["network", "网络"],
  ["energy", "电源与电池"],
  ["apps", "应用管理"],
  ["tools", "工具箱"],
  ["auto", "场景"],
  ["settings", "设置"],
  ["clean", "深度清理"],
] as const;
const groups = [
  {
    name: "",
    entries: [
      ["menu", PanelTop],
      ["auto", Sparkles],
      ["tools", Wrench],
    ],
  },
  {
    name: "系统状态",
    entries: [
      ["overview", Activity],
      ["resource", Cpu],
      ["network", Wifi],
      ["energy", BatteryMedium],
    ],
  },
  {
    name: "空间与维护",
    entries: [
      ["storage", HardDrive],
      ["clean", Eraser],
      ["apps", LayoutGrid],
    ],
  },
  { name: "", entries: [["settings", Settings2]] },
] as const;
const label = (id: string) => tr(links.find(([k]) => k === id)?.[1] || "");
function Sidebar({ view }: { view: string }) {
  return (
    <aside>
      <div className="brand">
        <Logo />
        <span>Menvia</span>
      </div>
      <nav aria-label="Menvia">
        {groups.map(({ name, entries }) => (
          <div
            key={entries[0][0]}
            className={entries[0][0] === "settings" ? "bottom" : ""}
          >
            {name && <div className="navLabel">{tr(name)}</div>}
            {entries.map(([id, Icon]) => {
              const key =
                id === "settings"
                  ? ","
                  : id === "clean"
                    ? ""
                    : links.findIndex(([page]) => page === id) + 1;
              return (
                <button
                  key={id}
                  data-view={id}
                  aria-keyshortcuts={key ? `Meta+${key}` : undefined}
                  aria-current={view === id ? "page" : undefined}
                  onClick={() => go(id)}
                >
                  <Icon aria-hidden="true" />
                  <span>{label(id)}</span>
                  {key && <kbd aria-hidden="true">⌘{key}</kbd>}
                </button>
              );
            })}
          </div>
        ))}
      </nav>
    </aside>
  );
}
function App() {
  const appearance = useAppearance();
  const [draft, setDraft] = useState<SceneDraft | null>(null);
  const [offer, showOffer] = useState(false);
  const [destination, set] = useState(startView),
    processSort =
      destination === "processes-memory"
        ? "RSS"
        : destination === "processes-cpu"
          ? "CPU"
          : undefined,
    view = processSort
      ? "resource"
      : ["license", "login"].includes(destination)
        ? "settings"
        : destination === "menu-options"
          ? "menu"
          : destination,
    live = ["overview", "resource", "network", "energy"].includes(view),
    disk = view === "storage" || view === "clean",
    s = useData<Snapshot>(!live ? "" : view === "resource" ? "Snapshot" : "QuickSnapshot", 2000),
    storage = useData<Snapshot["Stats"]>(disk ? "Stats" : "", 15000);
  const [, update] = useState(0);
  const [msg, show] = useState(""),
    area = useRef<HTMLElement>(null),
    stage = useRef<HTMLDivElement>(null);
  useEffect(() => {
    let timer: number;
    const languageChanged = () => update((n) => n + 1);
    window.addEventListener("language-updated", languageChanged);
    const unsubscribe = window.mygo.on?.("mygo:locale", () => {
      void loadLanguage().catch(console.warn);
    });
    const nav = (e: Event) => {
      showOffer(false);
      set((e as CustomEvent).detail);
      area.current?.scrollTo(0, 0);
      stage.current?.removeAttribute("data-scrolled");
    };
    const toast = (e: Event) => {
      clearTimeout(timer);
      const text = (e as CustomEvent<string>).detail;
      if (text === tr("此功能需要 Pro 许可或开启 14 天免费试用")) {
        show("");
        showOffer(true);
        return;
      }
      show(text);
      timer = window.setTimeout(() => show(""), 3800);
    };
    const key = (e: KeyboardEvent) => {
      if (
        e.metaKey &&
        e.key.toLowerCase() === "f" &&
        area.current?.querySelector("input[type=search]")
      ) {
        e.preventDefault();
        document
          .querySelector<HTMLElement>("#appearancePopover:popover-open")
          ?.hidePopover();
        const field =
          area.current.querySelector<HTMLInputElement>("input[type=search]");
        field?.focus();
        field?.select();
        return;
      }
      if (e.metaKey && (e.key === "," || /^[1-9]$/.test(e.key))) {
        e.preventDefault();
        go(e.key === "," ? "settings" : links[+e.key - 1][0]);
      }
    };
    window.addEventListener("navigate", nav);
    window.removeEventListener("navigate", rememberView);
    set(startView);
    window.addEventListener("toast", toast);
    window.addEventListener("keydown", key);
    return () => {
      clearTimeout(timer);
      window.removeEventListener("navigate", nav);
      window.removeEventListener("language-updated", languageChanged);
      unsubscribe?.();
      window.removeEventListener("toast", toast);
      window.removeEventListener("keydown", key);
    };
  }, []);
  const data = s.data;
  const failed = (live && s.error) || (disk && storage.error);
  const body = () => {
    switch (view) {
      case "menu":
        return <MenuPage showOptions={destination === "menu-options"} />;

      case "storage":
        return storage.data ? (
          <Storage stats={storage.data} />
        ) : (
          <Load error={storage.error} retry={storage.next} />
        );
      case "clean":
        return storage.data ? (
          <Clean stats={storage.data} refreshStats={storage.next} />
        ) : (
          <Load error={storage.error} retry={storage.next} />
        );
      case "tools":
        return <Tools />;
      case "auto":
        return <Automation draft={draft} setDraft={setDraft} />;
      case "apps":
        return <Applications />;
      case "settings":
        return (
          <Settings
            appearance={appearance}
            licenseFirst={destination === "license"}
            showLogin={destination === "login"}
          />
        );
      case "resource":
        return data ? (
          <Resource s={data} initialSort={processSort} />
        ) : (
          <Load error={s.error} retry={s.next} />
        );
      default:
        if (!data) return <Load error={s.error} retry={s.next} />;
        const Page =
          view === "network" ? Network : view === "energy" ? Energy : Overview;
        return <Page s={data} />;
    }
  };
  return (
    <>
      <div className="shell">
        <a className="skip" href="#content">
          {tr("跳到内容")}
        </a>
        <Sidebar view={view} />
        <div className="stage" ref={stage}>
          <header className="between">
            <h1>{label(view)}</h1>
            <div className="row">
              {draft && view !== "auto" && (
                <Btn kind="soft" onClick={() => go("auto")}>
                  <Sparkles />
                  {tr("继续编辑场景")}
                </Btn>
              )}
              {(live || failed) && (
                <span className={failed ? "live failed" : "live"}>
                  {failed ? tr("读取失败") : tr("本机实时")}
                </span>
              )}
              {(live || disk) && (
                <Btn
                  kind="plain"
                  title={tr("刷新数据")}
                  onClick={disk ? storage.next : s.next}
                >
                  <RefreshCw />
                </Btn>
              )}
              {view !== "settings" && (
                <>
                  <button
                    className="plain appearanceTrigger"
                    title={tr("外观")}
                    aria-label={tr("外观")}
                    popoverTarget="appearancePopover"
                  >
                    <Blend />
                  </button>
                  <div
                    key={view}
                    id="appearancePopover"
                    popover="auto"
                    role="dialog"
                    aria-label={tr("外观")}
                  >
                    <AppearancePanel control={appearance} />
                  </div>
                </>
              )}
            </div>
          </header>
          <main
            id="content"
            tabIndex={-1}
            ref={area}
            onScroll={(e) => {
              stage.current?.toggleAttribute(
                "data-scrolled",
                e.currentTarget.scrollTop > 4,
              );
            }}
          >
            <div className="content" data-page={view} key={destination}>
              {live && data && (s.error || data.Warning) && (
                <div className="warn">{s.error || tr(data.Warning)}</div>
              )}
              {body()}
            </div>
          </main>
        </div>
      </div>
      {offer && <LicenseOffer close={() => showOffer(false)} />}
      {msg && (
        <button className="toast" role="status" onClick={() => show("")}>
          <span>{msg}</span>
        </button>
      )}
    </>
  );
}
async function loadLanguage() {
  setLanguage(await call<Language>("Language"));
}
const root = createRoot(document.getElementById("root")!);
loadLanguage()
  .catch(console.warn)
  .finally(() => root.render(<App />));

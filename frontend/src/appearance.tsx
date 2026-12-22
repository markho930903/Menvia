import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Check, RotateCcw, SunMoon } from "lucide-react";
import { call, report } from "./api";
import { tr } from "./i18n";
import { Panel } from "./common";
import { Landscape } from "./landscape";

type Appearance = {
  Material: "solid" | "glass" | "clear";
  Transparency: number;
};
const defaults: Appearance = { Material: "glass", Transparency: 55 };
const root = document.documentElement;

export function useAppearance() {
  const [value, setValue] = useState<Appearance>(() => ({
    Material:
      (root.dataset.material as Appearance["Material"]) || defaults.Material,
    Transparency: Number(root.dataset.transparency ?? defaults.Transparency),
  }));
  const [reduced, reduce] = useState(
    window.mygo.preferences?.reduceTransparency ??
      root.dataset.reduced === "true",
  );
  const saved = useRef(value);
  const latest = useRef(value);
  const pending = useRef(Promise.resolve());
  const timer = useRef<number | undefined>(undefined);

  useLayoutEffect(() => {
    root.dataset.material = value.Material;
    root.dataset.reduced = String(reduced);
    root.style.setProperty("--transparency", value.Transparency + "%");
  }, [value, reduced]);

  useEffect(
    () =>
      window.mygo.on?.("mygo:preferences", ({ reduceTransparency }) => {
        reduce(reduceTransparency);
      }),
    [],
  );

  // Serialize writes across rapid mode changes and keep the preview alive
  // when the user navigates away from Settings during a drag.
  function flush() {
    clearTimeout(timer.current);
    const next = latest.current;
    pending.current = pending.current.then(async () => {
      if (saved.current === next || latest.current !== next) return;
      try {
        await call("SetAppearance", next);
        saved.current = next;
      } catch (error) {
        if (latest.current === next) {
          latest.current = saved.current;
          setValue(saved.current);
          report(error);
        }
      }
    });
  }
  function change(next: Appearance, dragging = false) {
    latest.current = next;
    setValue(next);
    clearTimeout(timer.current);
    if (dragging) timer.current = window.setTimeout(flush, 180);
    else flush();
  }
  return { value, reduced, change, flush };
}
export type AppearanceControl = ReturnType<typeof useAppearance>;

export function AppearancePanel({ control }: { control: AppearanceControl }) {
  const { value, change, flush, reduced } = control;
  const { Material, Transparency } = value;
  return (
    <Panel
      cls="appearance"
      title={
        <>
          <SunMoon />
          {tr("外观")}
        </>
      }
      action={
        <button
          className="plain"
          disabled={
            Material === defaults.Material &&
            Transparency === defaults.Transparency
          }
          onClick={() => change(defaults)}
        >
          <RotateCcw />
          {tr("恢复默认")}
        </button>
      }
    >
      <div className="materials" role="group" aria-label={tr("窗口材质")}>
        {(
          [
            ["solid", tr("纯色")],
            ["glass", tr("液态玻璃")],
            ["clear", tr("清透玻璃")],
          ] as const
        ).map(([id, label]) => (
          <button
            key={id}
            data-style={id}
            aria-pressed={Material === id}
            onClick={() => change({ ...value, Material: id })}
          >
            <span className="sample" aria-hidden="true">
              <Landscape />
              <span className="miniWindow">
                <i />
                <i />
                <i />
              </span>
            </span>
            <span className="materialLabel">
              {label}
              {Material === id && <Check aria-hidden="true" />}
            </span>
          </button>
        ))}
      </div>
      <div className="transparency">
        <label htmlFor="transparency">{tr("背景透明度")}</label>
        <input
          id="transparency"
          type="range"
          min="0"
          max="100"
          step="1"
          value={Transparency}
          aria-valuetext={Transparency + "%"}
          disabled={Material === "solid" || reduced}
          onChange={(e) =>
            change(
              { ...value, Transparency: e.currentTarget.valueAsNumber },
              true,
            )
          }
          onPointerUp={flush}
          onBlur={flush}
          onKeyUp={flush}
        />
        <output htmlFor="transparency">
          {Material === "solid" || reduced ? "—" : Transparency + "%"}
        </output>
      </div>
      {reduced && (
        <p role="status">
          {tr("macOS 已开启“降低透明度”，当前使用纯色背景。")}
        </p>
      )}
    </Panel>
  );
}

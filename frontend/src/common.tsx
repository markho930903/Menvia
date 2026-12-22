import { tr } from "./i18n";
import {
  memo,
  useId,
  useMemo,
  useState,
  type CSSProperties,
  type PointerEvent,
  type ReactNode,
} from "react";
import {
  ArrowUpRight,
  Box,
  RefreshCw,
  LoaderCircle,
  ChevronRight,
} from "lucide-react";
import { call, duration, run, go, type App, type Snapshot, bytes } from "./api";

export const Logo = memo(function Logo() {
  return <span aria-hidden="true" className="brandMark" />;
});

export function Load({
  error = "",
  retry,
}: {
  error?: string;
  retry?: () => void;
}) {
  return (
    <div className="loading">
      {error ? (
        <>
          {error}
          {retry && (
            <button onClick={retry}>
              <RefreshCw />
              {tr("重试")}{" "}
            </button>
          )}
        </>
      ) : (
        <>
          <LoaderCircle className="spin" />
          {tr("正在读取…")}{" "}
        </>
      )}
    </div>
  );
}

export function Btn({
  children,
  onClick,
  kind = "",
  disabled = false,
  title,
}: {
  children: ReactNode;
  onClick: () => unknown;
  kind?: string;
  disabled?: boolean;
  title?: string;
}) {
  return (
    <button
      title={title}
      aria-label={title}
      disabled={disabled}
      className={kind}
      onClick={() => run(async () => onClick())}
    >
      {children}
    </button>
  );
}

export function Open({ id, children }: { id: string; children: ReactNode }) {
  return (
    <Btn kind="soft" onClick={() => call("Open", id)}>
      {children}
      <ArrowUpRight />
    </Btn>
  );
}

export function Jump({ id, children }: { id: string; children: ReactNode }) {
  return (
    <Btn kind="plain" onClick={() => go(id)}>
      {children}
      <ChevronRight />
    </Btn>
  );
}

export const Toggle = memo(function Toggle({
  on,
  change,
  label,
  disabled = false,
}: {
  on: boolean;
  change: (x: boolean) => unknown;
  label: string;
  disabled?: boolean;
}) {
  return (
    <button
      className="toggle"
      type="button"
      role="switch"
      aria-checked={on}
      aria-label={label}
      disabled={disabled}
      onClick={() => run(async () => change(!on))}
    >
      <i />
    </button>
  );
});

export const AppIcon = memo(function AppIcon({ app }: { app?: App }) {
  return app?.Icon ? (
    <img
      width="32"
      height="32"
      className="appIcon"
      alt=""
      src={app.Icon}
      draggable={false}
      decoding="async"
    />
  ) : app?.Name ? (
    <span
      aria-hidden="true"
      className="appIcon monogram"
      data-color={app.Name.codePointAt(0)! % 5}
    >
      {Array.from(app.Name)[0].toUpperCase()}
    </span>
  ) : (
    <Box className="appIcon" />
  );
});

export const Progress = memo(function Progress({
  n,
  color = "var(--accent)",
}: {
  n: number;
  color?: string;
}) {
  const ratio = Math.min(1, Number.isFinite(n) ? Math.max(0, n) : 0);
  return (
    <div className="track">
      <i
        style={{
          background: color,
          transform: `translateX(${(ratio - 1) * 100}%)`,
        }}
      />
    </div>
  );
});

export const Panel = memo(function Panel({
  title,
  children,
  action,
  cls = "",
}: {
  title: ReactNode;
  children: ReactNode;
  action?: ReactNode;
  cls?: string;
}) {
  return (
    <section className={"card " + cls}>
      <div className="between head">
        <h3>{title}</h3>
        {action}
      </div>
      {children}
    </section>
  );
});

export const Pair = memo(function Pair({
  label,
  children,
}: {
  label: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="between pair">
      <span>{label}</span>
      {children}
    </div>
  );
});

export const Hint = memo(function Hint({ children }: { children: ReactNode }) {
  return <div className="hint">{children}</div>;
});

function smoothPath(pts: [number, number][], minY: number, maxY: number) {
  const n = pts.length;
  if (n === 0) return "";
  if (n === 1) return `M${pts[0][0].toFixed(2)} ${pts[0][1].toFixed(2)}`;
  if (n === 2)
    return `M${pts[0][0].toFixed(2)} ${pts[0][1].toFixed(2)} L${pts[1][0].toFixed(2)} ${pts[1][1].toFixed(2)}`;
  const d = new Array<number>(n - 1);
  const m = new Array<number>(n);
  for (let i = 0; i < n - 1; i++) {
    const dx = pts[i + 1][0] - pts[i][0];
    d[i] = dx > 0 ? (pts[i + 1][1] - pts[i][1]) / dx : 0;
  }
  m[0] = d[0];
  m[n - 1] = d[n - 2];
  for (let i = 1; i < n - 1; i++) {
    m[i] = d[i - 1] * d[i] <= 0 ? 0 : (d[i - 1] + d[i]) * 0.5;
  }
  for (let i = 0; i < n - 1; i++) {
    if (d[i] === 0) {
      m[i] = 0;
      m[i + 1] = 0;
    } else {
      const a = m[i] / d[i];
      const b = m[i + 1] / d[i];
      const s = a * a + b * b;
      if (s > 9) {
        const t = 3 / Math.sqrt(s);
        m[i] = t * a * d[i];
        m[i + 1] = t * b * d[i];
      }
    }
  }
  let out = `M${pts[0][0].toFixed(2)} ${pts[0][1].toFixed(2)}`;
  for (let i = 0; i < n - 1; i++) {
    const dx = (pts[i + 1][0] - pts[i][0]) / 3;
    const c1y = Math.min(maxY, Math.max(minY, pts[i][1] + m[i] * dx));
    const c2y = Math.min(maxY, Math.max(minY, pts[i + 1][1] - m[i + 1] * dx));
    out += ` C${(pts[i][0] + dx).toFixed(2)} ${c1y.toFixed(2)},${(pts[i + 1][0] - dx).toFixed(2)} ${c2y.toFixed(2)},${pts[i + 1][0].toFixed(2)} ${pts[i + 1][1].toFixed(2)}`;
  }
  return out;
}

export const Chart = memo(function Chart({
  points,
  ceiling = 100,
  color = "var(--accent)",
  tall = false,
  limit = 30,
  timestamps,
  format,
}: {
  points: number[];
  ceiling?: number;
  color?: string;
  tall?: boolean;
  limit?: number;
  timestamps?: number[];
  format?: (v: number) => string;
}) {
  const key = "f" + useId().replaceAll(":", "");
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);
  const h = tall ? 140 : 78;
  const minY = 6;
  const maxY = h - 5;
  const interactive = Boolean(tall && format && timestamps?.length);

  const { visible, times, coords, line, end } = useMemo(() => {
    const winPts = points.slice(-limit);
    const cut = winPts.findLastIndex((n) => n < 0 || !Number.isFinite(n)) + 1;
    const vis = winPts.slice(cut);
    const winTs = timestamps ? timestamps.slice(-limit).slice(cut) : [];
    const maxVal = Math.max(ceiling, ...vis, 1);
    // During warm-up the horizontal scale covers the available samples.
    // Use time when supplied so a delayed sample keeps its true position.
    const last = winTs.at(-1) ?? 0;
    const elapsed = last - (winTs[0] ?? last);
    const pts: [number, number][] = vis.map((n, i, a) => [
      594 -
        588 *
          (elapsed > 0
            ? (last - winTs[i]) / elapsed
            : (a.length - 1 - i) / Math.max(1, a.length - 1)),
      maxY - (Math.max(n, 0) * (maxY - minY)) / maxVal,
    ]);
    return {
      visible: vis,
      times: winTs,
      coords: pts,
      line: smoothPath(pts, minY, maxY),
      end: pts.at(-1),
    };
  }, [points, ceiling, limit, timestamps, maxY]);

  const activeIdx =
    interactive && hoverIdx !== null && coords[hoverIdx] ? hoverIdx : null;
  const activePt = activeIdx !== null ? coords[activeIdx] : undefined;
  const endPt = activePt ?? end;
  const tipPct = endPt ? (endPt[0] / 600) * 100 : 0;
  const lastTs = times.at(-1) ?? 0;
  const activeAge =
    activeIdx !== null && times[activeIdx] ? lastTs - times[activeIdx] : 0;

  function onMove(e: PointerEvent<HTMLDivElement>) {
    if (!interactive || !coords.length) return;
    const rect = e.currentTarget.getBoundingClientRect();
    if (rect.width <= 0) return;
    const xSvg = ((e.clientX - rect.left) / rect.width) * 600;
    let best = 0;
    let bestDist = Infinity;
    for (let i = 0; i < coords.length; i++) {
      const dist = Math.abs(coords[i][0] - xSvg);
      if (dist < bestDist) {
        bestDist = dist;
        best = i;
      }
    }
    setHoverIdx((prev) => (prev === best ? prev : best));
  }

  return (
    <div
      className={
        "chartWrap" +
        (tall ? " tall" : "") +
        (interactive ? " interactive" : "")
      }
      style={{ "--chart-color": color } as CSSProperties}
      onPointerMove={interactive ? onMove : undefined}
      onPointerLeave={interactive ? () => setHoverIdx(null) : undefined}
    >
      <svg
        className="chart"
        aria-label={tr("近期变化曲线")}
        viewBox={"0 0 600 " + h}
        preserveAspectRatio="none"
      >
        <defs>
          <linearGradient id={key} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={color} stopOpacity=".24" />
            <stop offset="68%" stopColor={color} stopOpacity=".06" />
            <stop offset="100%" stopColor={color} stopOpacity=".0" />
          </linearGradient>
        </defs>
        {[0, 0.25, 0.5, 0.75, 1].map((x) => (
          <path
            key={x}
            d={"M0 " + (minY + x * (maxY - minY)).toFixed(1) + "H600"}
            stroke="currentColor"
            opacity={x === 1 ? ".16" : ".09"}
            strokeDasharray={x === 1 ? undefined : "3 5"}
            vectorEffect="non-scaling-stroke"
          />
        ))}
        {end && (
          <>
            <path
              d={
                line +
                ` L${end[0].toFixed(2)} ${h} L${coords[0][0].toFixed(2)} ${h} Z`
              }
              fill={"url(#" + key + ")"}
            />
            <path
              d={line}
              stroke={color}
              strokeWidth="2.1"
              vectorEffect="non-scaling-stroke"
              strokeLinejoin="round"
              strokeLinecap="round"
              fill="none"
            />
          </>
        )}
      </svg>
      {tall && !end && <span className="chartEmpty">{tr("暂无读数")}</span>}
      {activePt && (
        <span
          className="chartGuide"
          aria-hidden="true"
          style={{ left: `${(activePt[0] / 600) * 100}%` }}
        />
      )}
      {endPt && (
        <span
          className={"chartDot" + (activePt ? " active" : "")}
          aria-hidden="true"
          style={{
            left: `${(endPt[0] / 600) * 100}%`,
            top: `${(endPt[1] / h) * 100}%`,
          }}
        />
      )}
      {activeIdx !== null && activePt && format && (
        <span
          className="chartTip"
          aria-hidden="true"
          style={{
            left: `${Math.min(88, Math.max(12, tipPct))}%`,
          }}
        >
          <b>{format(visible[activeIdx])}</b>
          <span>
            {activeAge > 0 ? tr("{0}前", duration(activeAge)) : tr("现在")}
          </span>
        </span>
      )}
    </div>
  );
});

export const Disk = memo(function Disk({
  stats,
}: {
  stats: Snapshot["Stats"];
}) {
  const { Disk: total, Free } = stats;
  const gradId = "g" + useId().replaceAll(":", "");
  const ratio = total > 0 ? Math.min(1, Math.max(0, Free / total)) : 0;
  const r = 34;
  const c = 2 * Math.PI * r;
  return (
    <div className="diskSummary">
      <div className="ring" aria-hidden="true">
        <svg viewBox="0 0 84 84" width="84" height="84">
          <defs>
            <linearGradient id={gradId} x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stopColor="var(--teal)" />
              <stop
                offset="100%"
                stopColor="color-mix(in oklab, var(--teal), white 22%)"
              />
            </linearGradient>
          </defs>
          <circle
            className="ringTrack"
            cx="42"
            cy="42"
            r={r}
            fill="none"
            strokeWidth="7"
          />
          <circle
            className="ringArc"
            cx="42"
            cy="42"
            r={r}
            fill="none"
            stroke={`url(#${gradId})`}
            strokeWidth="7"
            strokeLinecap="round"
            strokeDasharray={c}
            strokeDashoffset={c * (1 - ratio)}
          />
        </svg>
        <b>{total ? Math.round(ratio * 100) + "%" : "—"}</b>
      </div>
      <div className="stack">
        <h2>{total ? bytes(Free * 1e9) : "—"}</h2>
        <span className="dim">
          {tr("可用空间 · 共")} {bytes(total * 1e9)}
        </span>
      </div>
    </div>
  );
});

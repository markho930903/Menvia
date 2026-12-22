import { tr } from "./i18n";
import {
  useDeferredValue,
  useState,
  useMemo,
  useLayoutEffect,
  useRef,
} from "react";
import {
  ArrowDown,
  ArrowUp,
  Cpu,
  CircuitBoard,
  MemoryStick,
  HardDrive,
  BatteryCharging,
  Wifi,
  ChevronRight,
  PanelTop,
  X,
} from "lucide-react";
import {
  bytes,
  call,
  duration,
  fixed,
  go,
  pct,
  rate,
  useData,
  type Process,
  type Snapshot,
} from "./api";
import {
  Btn,
  Chart,
  Disk,
  Hint,
  Jump,
  Load,
  Open,
  Pair,
  Panel,
  Progress,
} from "./common";
const formatMem = (v: number) => fixed(v) + " GiB";
const formatWatts = (v: number) => fixed(v) + " W";
export function Overview({ s }: { s: Snapshot }) {
  const [metric, setMetric] = useState<"CPU" | "Memory" | "GPU">("CPU"),
    [range, setRange] = useState(30);
  const { Sensors: a, Stats: b, History: h } = s;
  const windowPoints = h.slice(-range);
  const firstValid =
    windowPoints.findLastIndex((point) => point[metric] < 0) + 1;
  const elapsed =
    firstValid < windowPoints.length
      ? windowPoints.at(-1)!.At - windowPoints[firstValid].At
      : 0;
  const recent = h.slice(-6);
  const hot =
    recent.length === 6 &&
    recent.every((p) => p.CPU >= 85) &&
    recent[5].At - recent[0].At >= 9;
  const pressure = ["偏高", "高"].includes(b.Pressure);
  const values = {
    CPU: pct(b.CPU),
    Memory: fixed(b.Used) + " GiB",
    GPU: pct(a.GPU),
  };
  const heroPoints = useMemo(() => h.map((p) => p[metric]), [h, metric]);
  const heroTimestamps = useMemo(() => h.map((p) => p.At), [h]);
  const heroColor = "var(--metric)";
  const heroFormat = metric === "Memory" ? formatMem : pct;
  const memRatio = b.RAM > 0 ? b.Used / b.RAM : 0;
  const memColor = pressure
    ? "var(--red)"
    : memRatio > 0.8
      ? "var(--accent)"
      : "var(--indigo)";
  return (
    <>
      {(hot || pressure) && (
        <section className="card between wrap insight" role="status">
          <b>{pressure ? tr("内存压力升高") : tr("CPU 持续高负载")}</b>
          <Jump id={pressure ? "processes-memory" : "processes-cpu"}>
            {tr("查看进程")}
          </Jump>
        </section>
      )}
      <div className="card hero" data-metric={metric.toLowerCase()}>
        <div className="metricPicker" role="group" aria-label={tr("系统资源")}>
          {(
            [
              ["CPU", Cpu, tr("CPU 使用率")],
              ["Memory", MemoryStick, tr("已用内存")],
              ["GPU", CircuitBoard, tr("GPU 使用率")],
            ] as const
          ).map(([id, Icon, name]) => (
            <button
              key={id}
              data-metric={id.toLowerCase()}
              aria-pressed={metric === id}
              onClick={() => setMetric(id)}
            >
              <span>
                <Icon />
                {name}
              </span>
              <strong>{values[id]}</strong>
            </button>
          ))}
        </div>
        <div className="between chartInfo">
          <span>
            {metric === "Memory"
              ? tr("内存压力") + " · " + tr(b.Pressure)
              : tr("散热状态") + " · " + tr(a.Thermal)}
          </span>
          <select
            aria-label={tr("显示时长")}
            value={range}
            onChange={(e) => setRange(+e.target.value)}
          >
            <option value={30}>{tr("近 1 分钟")}</option>
            <option value={150}>{tr("近 5 分钟")}</option>
            <option value={300}>{tr("近 10 分钟")}</option>
          </select>
        </div>
        <Chart
          key={metric + range}
          points={heroPoints}
          timestamps={heroTimestamps}
          format={heroFormat}
          ceiling={metric === "Memory" ? b.RAM : 100}
          tall
          limit={range}
          color={heroColor}
        />
        <div className="between scale">
          <span>
            {elapsed ? tr("{0}前", duration(elapsed)) : tr("等待采样")}
          </span>
          <span>{tr("现在")}</span>
        </div>
      </div>
      <div className="grid two">
        <Panel
          title={
            <>
              <MemoryStick />
              {tr("内存")}{" "}
            </>
          }
          action={<Jump id="processes-memory">{tr("查看进程")}</Jump>}
        >
          <div className="big">
            {fixed(b.Used)} <small>/ {b.RAM} GiB</small>
          </div>
          <Progress n={memRatio} color={memColor} />
          <div className="between muted">
            <span>
              {tr("已压缩")} {fixed(b.Compressed)} GiB
            </span>
            <span>
              {tr("压力")} · {tr(b.Pressure)}
            </span>
          </div>
        </Panel>
        <Panel
          title={
            <>
              <HardDrive />
              {tr("存储空间")}{" "}
            </>
          }
          action={<Jump id="storage">{tr("分析")}</Jump>}
        >
          <Disk stats={s.Stats} />
        </Panel>
      </div>
      <div className="quickLinks">
        {[
          ["menu", PanelTop, tr("整理菜单栏"), tr("收纳图标与快捷入口")],
          [
            "network",
            Wifi,
            tr("网络"),
            rate(s.Down) + " ↓　" + rate(s.Up) + " ↑",
          ],
          [
            "energy",
            BatteryCharging,
            tr("电源"),
            a.Battery
              ? pct(a.Level) + " · " + (a.AC ? tr("外接电源") : tr("电池供电"))
              : tr("外接电源"),
          ],
        ].map(([id, I, n, t]) => {
          const Icon = I as typeof Wifi;
          return (
            <button
              className="navRow"
              key={String(id)}
              onClick={() => go(String(id))}
            >
              <Icon />
              {String(n)}
              <span>{String(t)}</span>
              <ChevronRight />
            </button>
          );
        })}
      </div>
    </>
  );
}
export function Resource({
  s,
  initialSort,
}: {
  s: Snapshot;
  initialSort?: "CPU" | "RSS";
}) {
  const { data, error, next } = useData<Process[]>("Processes", 5000),
    [sort, setSort] = useState<"CPU" | "RSS">(initialSort ?? "CPU"),
    [q, setQ] = useState(""),
    deferredQ = useDeferredValue(q);
  const searchField = useRef<HTMLInputElement>(null);
  const loaded = !!data || !!error;
  useLayoutEffect(() => {
    if (!initialSort || !loaded) return;
    const field = searchField.current;
    field?.closest(".card")?.scrollIntoView({ block: "start" });
    field?.focus({ preventScroll: true });
  }, [initialSort, loaded]);
  const a = s.Sensors,
    b = s.Stats;
  const cpuPoints = useMemo(() => s.History.map((p) => p.CPU), [s.History]);
  const gpuPoints = useMemo(() => s.History.map((p) => p.GPU), [s.History]);
  const memPoints = useMemo(() => s.History.map((p) => p.Memory), [s.History]);
  const processes = useMemo(() => {
    const query = deferredQ.trim().toLowerCase();
    return (data ?? [])
      .filter(
        (p) => !query || (p.Name + " " + p.PID).toLowerCase().includes(query),
      )
      .sort((x, y) => y[sort] - x[sort])
      .slice(0, 50);
  }, [data, deferredQ, sort]);
  return (
    <>
      <div className="grid three">
        {(
          [
            [
              tr("CPU 使用率"),
              pct(b.CPU),
              "CPU",
              cpuPoints,
              100,
              "var(--accent)",
            ],
            [
              tr("图形处理器"),
              pct(a.GPU),
              "GPU",
              gpuPoints,
              100,
              "var(--teal)",
            ],
            [
              tr("已用内存"),
              fixed(b.Used) + " GiB",
              "Memory",
              memPoints,
              b.RAM,
              "var(--indigo)",
            ],
          ] as const
        ).map(([n, v, k, pts, lim, color]) => (
          <Panel key={k} title={n}>
            <h2>{v}</h2>
            <Chart points={pts} ceiling={lim} color={color} />
          </Panel>
        ))}
      </div>
      <Panel
        title={tr("温度与内存")}
        action={<Open id="activity">{tr("活动监视器")}</Open>}
      >
        <div className="grid three splitNumbers">
          <div>
            {tr("最高传感器温度")}{" "}
            <strong>
              {a.Temperature > 0
                ? fixed(a.Temperature) + " °C"
                : tr("暂无读数")}
            </strong>
            <small>{a.Sensor || tr(a.Thermal)}</small>
          </div>
          <div>
            {tr("有线内存")}
            <strong>{fixed(b.Wired)} GiB</strong>
            <small>
              {tr("总计")} {b.RAM} GiB
            </small>
          </div>
          <div>
            {tr("已压缩")}
            <strong>{fixed(b.Compressed)} GiB</strong>
            <small>
              {tr("内存压力")} · {tr(b.Pressure)}
            </small>
          </div>
        </div>
      </Panel>
      <Panel
        title={
          <>
            <Cpu />
            {tr("运行进程")}{" "}
          </>
        }
        action={
          <input
            type="search"
            ref={searchField}
            aria-label={tr("搜索进程或 PID")}
            value={q}
            placeholder={tr("搜索进程或 PID")}
            onChange={(e) => setQ(e.target.value)}
          />
        }
      >
        <div className="proc procHead">
          <span>{tr("进程名称")}</span>
          <span>PID</span>
          <button aria-pressed={sort === "CPU"} onClick={() => setSort("CPU")}>
            CPU {sort === "CPU" ? "↓" : ""}
          </button>
          <button aria-pressed={sort === "RSS"} onClick={() => setSort("RSS")}>
            {tr("常驻内存")} {sort === "RSS" ? "↓" : ""}
          </button>
          <span />
        </div>
        {data ? (
          !processes.length ? (
            <Hint>{tr("没有匹配的进程")}</Hint>
          ) : (
            processes.map((p) => (
              <div key={p.PID} className="proc">
                <b title={p.Name}>{p.Name}</b>
                <span>{p.PID}</span>
                <span>{fixed(p.CPU)}%</span>
                <span>{bytes(p.RSS)}</span>
                <span className="procAct">
                  {p.CanQuit && (
                    <Btn
                      kind="plain"
                      title={tr("结束进程")}
                      onClick={async () => {
                        await call("QuitProcess", p.PID);
                        next();
                      }}
                    >
                      <X />
                    </Btn>
                  )}
                </span>
              </div>
            ))
          )
        ) : (
          <Load error={error} retry={next} />
        )}
        <Hint>
          {tr(
            "每 5 秒更新，最多显示 50 项。多核进程的 CPU 占用可以超过 100%。",
          )}{" "}
        </Hint>
      </Panel>
    </>
  );
}
export function Network({ s }: { s: Snapshot }) {
  const [latency, set] = useState(""),
    [busy, pending] = useState(false);
  const downPoints = useMemo(() => s.History.map((p) => p.Down), [s.History]);
  const upPoints = useMemo(() => s.History.map((p) => p.Up), [s.History]);
  const timestamps = useMemo(() => s.History.map((p) => p.At), [s.History]);
  async function test() {
    pending(true);
    try {
      set(fixed(await call<number>("Latency"), 2) + " ms");
    } finally {
      pending(false);
    }
  }
  return (
    <>
      <div className="grid two">
        {(["Down", "Up"] as const).map((k) => (
          <Panel
            key={k}
            title={
              k === "Down" ? (
                <>
                  <ArrowDown />
                  {tr("下载速度")}{" "}
                </>
              ) : (
                <>
                  <ArrowUp />
                  {tr("上传速度")}{" "}
                </>
              )
            }
          >
            <h2>{rate(s[k])}</h2>
            <Chart
              tall
              points={k === "Down" ? downPoints : upPoints}
              timestamps={timestamps}
              format={rate}
              ceiling={1}
              color={k === "Down" ? "var(--teal)" : "var(--accent)"}
            />
            <Pair label={tr("本次监测累计")}>
              {bytes(k === "Down" ? s.Received : s.Sent)}
            </Pair>
          </Panel>
        ))}
      </div>
      <Panel title={tr("网络连接")}>
        <Pair label={tr("活动接口")}>{s.Sensors.Network || tr("未连接")}</Pair>
        <Pair label={tr("已监测")}>
          {duration(Date.now() / 1000 - s.Since)}
        </Pair>
        <Pair label={tr("本地网关延迟")}>
          <span className="row">
            {latency}
            <Btn onClick={test} disabled={busy}>
              {busy ? tr("正在测试…") : tr("测试延迟")}
            </Btn>
          </span>
        </Pair>
        <Hint>
          {tr(
            "统计活动物理接口的收发字节。测试只向当前 IPv4 默认网关发送一次回显请求。",
          )}{" "}
        </Hint>
      </Panel>
    </>
  );
}
export function Energy({ s }: { s: Snapshot }) {
  const a = s.Sensors;
  const wattPoints = useMemo(
    () => s.History.map((p) => Math.abs(p.Watts)),
    [s.History],
  );
  const timestamps = useMemo(() => s.History.map((p) => p.At), [s.History]);
  if (!a.Battery)
    return (
      <Panel title={tr("电源")}>
        <p>{tr("未检测到内置电池。散热状态为{0}。", tr(a.Thermal))}</p>
      </Panel>
    );
  return (
    <>
      <Panel
        title={
          a.Charging
            ? tr("正在充电")
            : a.AC
              ? tr("外接电源 · 未充电")
              : tr("正在使用电池")
        }
      >
        <div className="big">{pct(a.Level)}</div>
        <Progress n={a.Level / 100} color="var(--teal)" />
        <div className="grid three splitNumbers">
          <div>
            {tr("估算健康度")}
            <strong>{pct(a.Health)}</strong>
          </div>
          <div>
            {tr("循环次数")}
            <strong>{a.Cycles >= 0 ? a.Cycles : "—"}</strong>
          </div>
          <div>
            {tr("电池瞬时功率")}
            <strong>{fixed(Math.abs(a.Watts))} W</strong>
          </div>
        </div>
      </Panel>
      <Panel
        title={tr("电池充放电功率")}
        action={<span className="dim">{tr("绝对值 · W")}</span>}
      >
        <Chart
          tall
          points={wattPoints}
          timestamps={timestamps}
          format={formatWatts}
          ceiling={5}
          color="var(--teal)"
        />
        <Hint>
          {tr(
            "按电池电流和电压计算。外接电源时，电池功率可能为零。健康度由当前满充容量与设计容量估算，可能与系统校准值有差异。",
          )}{" "}
        </Hint>
      </Panel>
    </>
  );
}

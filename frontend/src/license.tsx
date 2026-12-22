import { useEffect, useRef, useState } from "react";
import { X } from "lucide-react";
import { tr, message } from "./i18n";
import {
  call,
  formatDateTime,
  run,
  tell,
  useData,
  type LicenseInfo,
} from "./api";
import { Btn, Load, Panel, Open } from "./common";

export function LicenseOffer({ close }: { close: () => void }) {
  const popover = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = popover.current!;
    const previous = document.activeElement;
    el.showPopover();
    el.querySelector("button")?.focus({ preventScroll: true });
    return () => {
      if (
        previous instanceof HTMLElement &&
        previous.isConnected &&
        document.activeElement === document.body
      )
        previous.focus({ preventScroll: true });
    };
  }, []);
  return (
    <div
      className="licenseOffer"
      ref={popover}
      popover="auto"
      role="dialog"
      aria-label={tr("离线许可")}
      onToggle={(e) => {
        if (e.newState === "closed") close();
      }}
    >
      <div className="between">
        <strong>{tr("此功能需要 Pro")}</strong>
        <Btn kind="plain" title={tr("关闭")} onClick={close}>
          <X />
        </Btn>
      </div>
      <LicensePanel onEnabled={close} />
    </div>
  );
}

export function LicensePanel({ onEnabled }: { onEnabled?: () => void }) {
  const license = useData<LicenseInfo>("License");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const data = license.data;
  const [error, setError] = useState("");
  if (license.error || (!data && onEnabled))
    return <Load error={license.error} retry={license.next} />;
  if (!data || data.Tier === "local") return null;
  async function act(method: string, ...args: unknown[]) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const result = await call<LicenseInfo>(method, ...args);
      if (
        method === "StartTrial" ||
        method === "ActivateLicense" ||
        (method === "ImportLicenseFile" && result?.Tier === "pro")
      ) {
        setCode("");
        onEnabled?.();
        tell(
          method === "StartTrial"
            ? tr("试用已开启，请继续刚才的操作。")
            : tr("Pro 许可已激活"),
        );
      }
      window.dispatchEvent(new Event("license-updated"));
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  const badge =
    data.Tier === "pro"
      ? "Pro"
      : data.Tier === "trial"
        ? data.DaysLeft
          ? tr("试用中 · 剩余 {0} 天", data.DaysLeft)
          : tr("试用中")
        : tr("免费版");
  return (
    <Panel title={tr("离线许可")} action={<b>{badge}</b>}>
      {error && (
        <p role="alert" className="warn">
          {error}
        </p>
      )}
      {data.ClockIssue && (
        <p role="alert" className="warn">
          {tr("请检查系统时间")}
        </p>
      )}
      {data.Tier === "pro" && data.Order && (
        <p>{tr("订单 {0} · v{1}", data.Order, data.Major || 1)}</p>
      )}
      {data.CanTrial && (
        <p>{tr("无需绑卡，到期不扣款。图标会恢复，分组与场景配置会保留。")}</p>
      )}
      {data.Tier === "expired" && (
        <p>{tr("试用已结束，分组与场景配置已保留。")}</p>
      )}
      {data.TrialEnd && data.TrialEnd > 0 && data.Tier !== "pro" ? (
        <p>
          {tr("结束时间")}　{formatDateTime(data.TrialEnd)}
        </p>
      ) : null}
      {data.CanTrial && (
        <div className="row wrap trialStart">
          <Btn kind="primary" disabled={busy} onClick={() => act("StartTrial")}>
            {tr("开始 14 天免费试用")}
          </Btn>
          {onEnabled && (
            <Btn kind="plain" disabled={busy} onClick={onEnabled}>
              {tr("稍后再说")}
            </Btn>
          )}
        </div>
      )}
      {data.Tier !== "pro" && data.Price && (
        <div className="row wrap trialStart">
          <Open id="purchase">
            {tr("购买 Pro")} · {data.Price}
          </Open>
          <small>{tr("当前大版本买断，在浏览器中购买。")}</small>
        </div>
      )}
      {!onEnabled && (
        <div className="grid two tierGrid">
          <div className="tierBox">
            <b>{tr("免费能力")}</b>
            <small>
              {tr(
                "单组手动收纳、原生面板快捷工具、CPU/内存概览、基础目录分析、基础深度清理预览与用户垃圾、最多 5 条剪贴板。",
              )}
            </small>
          </div>
          <div className="tierBox proBox">
            <b>{tr("Pro 能力")}</b>
            <small>
              {tr(
                "多分组与全局快捷键、自定义自动收起、场景自动化、多维常驻指标、SHA-256 重复文件清理、整机深度清理与后台提醒、关联数据卸载。",
              )}
            </small>
          </div>
        </div>
      )}
      {data.Tier !== "pro" && (
        <div className="row wrap licenseForm">
          <input
            aria-label={tr("粘贴激活码或许可文本")}
            placeholder={tr("粘贴激活码或许可文本")}
            autoComplete="off"
            value={code}
            onChange={(e) => setCode(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && code.trim() && !busy) {
                e.preventDefault();
                void run(() => act("ActivateLicense", code.trim()));
              }
            }}
          />
          <Btn
            kind="primary"
            disabled={!code.trim() || busy}
            onClick={() => act("ActivateLicense", code.trim())}
          >
            {tr("激活许可")}
          </Btn>
        </div>
      )}
      <div className="row wrap">
        <Btn disabled={busy} onClick={() => act("ImportLicenseFile")}>
          {tr("导入 Menvia 许可文件")}
        </Btn>
        {data.Tier === "pro" && (
          <Btn
            disabled={busy}
            onClick={() => {
              if (window.confirm(tr("移除本机许可？")))
                return act("RemoveLicense");
            }}
          >
            {tr("移除本机许可")}
          </Btn>
        )}
      </div>
    </Panel>
  );
}

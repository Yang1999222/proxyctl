import { useEffect, useState } from "react";
import {
  api,
  type BrowserProfileView,
  type ExitGateResult,
  type NegativeProbeResult,
  type NegativeProbeStatus,
  type ProfileAuditReportResponse,
} from "../../api";
import { saveMarkdownFile } from "../../lib/saveFile";
import { formatBrowserKind, formatShortTime } from "./types";

const NEGATIVE_PROBE_LABELS: Record<string, string> = {
  ipv6_direct_leak: "IPv6 直连泄漏",
  udp53_dns_direct: "UDP/53 DNS 直连",
  stun_udp_direct: "STUN/WebRTC UDP 直连",
  proxy_auth_fail_closed: "代理强制认证",
  non_loopback_exposure: "非回环地址暴露",
};

const NEGATIVE_STATUS_STYLE: Record<NegativeProbeStatus, { label: string; className: string }> = {
  blocked: { label: "已阻断", className: "border-secondary/30 bg-secondary-container/25 text-secondary" },
  exposed: { label: "暴露", className: "border-danger/40 bg-danger/10 text-danger" },
  unknown: { label: "未知", className: "border-outline-variant bg-surface-container-low text-on-surface-variant" },
};

const actionButtonClass =
  "inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-md text-label-md text-on-surface transition-colors hover:bg-surface-container disabled:opacity-50";

function errorText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

/**
 * Side drawer for a redacted per-profile audit summary (P8.3d/P8.3e).
 * Never shows proxy passwords; egress IPs come only from last_gate if already present.
 * Negative probes and the Markdown report run only when the user clicks the buttons.
 */
export function ProfileAuditDrawer({
  profile,
  gate,
  open,
  onClose,
}: {
  profile: BrowserProfileView | null;
  gate?: ExitGateResult;
  open: boolean;
  onClose: () => void;
}) {
  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  const profileId = profile?.id;
  const [probes, setProbes] = useState<NegativeProbeResult[] | null>(null);
  const [report, setReport] = useState<ProfileAuditReportResponse | null>(null);
  const [busy, setBusy] = useState<"probes" | "report" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [savedPath, setSavedPath] = useState<string | null>(null);

  useEffect(() => {
    setProbes(null);
    setReport(null);
    setError(null);
    setCopied(false);
    setSavedPath(null);
  }, [profileId]);

  async function runProbes() {
    if (!profileId) return;
    setBusy("probes");
    setError(null);
    try {
      const res = await api.runProfileNegativeProbes(profileId);
      setProbes(res.results ?? []);
      setReport(null);
    } catch (e) {
      setError(`负向探测失败：${errorText(e)}`);
    } finally {
      setBusy(null);
    }
  }

  async function generateReport() {
    if (!profileId) return;
    setBusy("report");
    setError(null);
    setCopied(false);
    setSavedPath(null);
    try {
      setReport(await api.profileAuditReport(profileId));
    } catch (e) {
      setError(`生成审计报告失败：${errorText(e)}`);
    } finally {
      setBusy(null);
    }
  }

  async function copyReport() {
    if (!report) return;
    try {
      await navigator.clipboard.writeText(report.markdown);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      setError("复制失败：剪贴板不可用");
    }
  }

  async function downloadReport() {
    if (!report) return;
    setError(null);
    setSavedPath(null);
    try {
      const res = await saveMarkdownFile(report.filename, report.markdown);
      if (res.kind === "saved") setSavedPath(res.path);
    } catch (e) {
      setError(`保存报告失败：${errorText(e)}`);
    }
  }

  if (!open || !profile) return null;

  const ep = profile.exit_policy ?? { enabled: true };
  const fp = profile.fingerprint ?? {};
  const running = !!profile.runtime?.running;

  return (
    <div
      className="fixed inset-0 z-50 flex justify-end bg-on-surface/25 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="profile-audit-title"
      onClick={onClose}
    >
      <aside
        className="flex h-full w-full max-w-md flex-col border-l border-outline-variant bg-surface-container-lowest shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-3 border-b border-outline-variant px-5 py-4">
          <div className="min-w-0">
            <h3 id="profile-audit-title" className="font-title-lg text-title-lg text-on-surface">
              审计摘要
            </h3>
            <p className="mt-0.5 truncate font-body-sm text-body-sm text-on-surface-variant" title={profile.name}>
              {profile.name}
              <span className="ml-1 font-mono-sm text-mono-sm text-outline">· {profile.id}</span>
            </p>
          </div>
          <button
            type="button"
            aria-label="关闭审计抽屉"
            onClick={onClose}
            className="rounded-lg p-1 text-on-surface-variant transition-colors hover:bg-surface-container-low hover:text-on-surface"
          >
            <span className="material-symbols-outlined text-[20px]">close</span>
          </button>
        </div>

        <div className="flex-1 space-y-4 overflow-y-auto px-5 py-4">
          <section className="space-y-1.5">
            <h4 className="font-label-md text-label-md font-semibold text-on-surface">链路与监听</h4>
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              链路：{profile.chain_name || profile.chain_id || "未绑定"}{" "}
              {profile.chain_valid ? (
                <span className="text-secondary">（有效）</span>
              ) : (
                <span className="text-danger">（失效 · REJECT）</span>
              )}
            </p>
            <p className="font-mono-sm text-mono-sm text-on-surface">
              {profile.listen || "127.0.0.1"}:{profile.port} · 用户 {profile.username}
            </p>
            <p className="font-label-sm text-label-sm text-on-surface-variant">
              浏览器：{formatBrowserKind(running ? profile.runtime?.browser : profile.browser)}
              {running && profile.runtime?.pid ? ` · PID ${profile.runtime.pid}` : ""}
            </p>
          </section>

          <section className="space-y-1.5">
            <h4 className="font-label-md text-label-md font-semibold text-on-surface">出口门禁</h4>
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              {ep.enabled ? "Fail-Closed 开启" : "门禁关闭"}
              {ep.allowed_countries && ep.allowed_countries.length > 0
                ? ` · 国家 ${ep.allowed_countries.join(", ")}`
                : " · 国家不限"}
            </p>
            {gate ? (
              <div
                className={[
                  "rounded-md border px-2.5 py-2 font-label-sm text-label-sm",
                  gate.allowed
                    ? "border-secondary/30 bg-secondary-container/25 text-secondary"
                    : "border-danger/40 bg-danger/10 text-danger",
                ].join(" ")}
              >
                <div className="flex justify-between gap-2">
                  <span>{gate.allowed ? "预检放行" : "门禁拦截"}</span>
                  {gate.checked_at && (
                    <span className="font-mono-sm text-mono-sm opacity-80">
                      {formatShortTime(gate.checked_at)}
                    </span>
                  )}
                </div>
                {(gate.probe.country || gate.probe.latency_ms) && (
                  <p className="mt-0.5 font-mono-sm text-mono-sm">
                    {gate.probe.country || "—"}
                    {gate.probe.latency_ms ? ` · ${gate.probe.latency_ms}ms` : ""}
                    {/* full egress_ip intentionally omitted in audit drawer */}
                  </p>
                )}
                {!gate.allowed && (gate.reason || gate.probe.error) && (
                  <p className="mt-0.5 break-words opacity-95">{gate.reason || gate.probe.error}</p>
                )}
              </div>
            ) : (
              <p className="font-label-sm text-label-sm text-outline">尚未执行出口预检</p>
            )}
          </section>

          <section className="space-y-1.5">
            <h4 className="font-label-md text-label-md font-semibold text-on-surface">指纹</h4>
            <p className="font-mono-sm text-mono-sm text-on-surface-variant">
              {fp.lang || "en-US"} · {fp.window_width || 1366}×{fp.window_height || 860}
              {fp.timezone ? ` · ${fp.timezone}` : ""}
              {fp.user_agent ? " · 自定义 UA" : ""}
            </p>
          </section>

          <section className="space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <h4 className="font-label-md text-label-md font-semibold text-on-surface">负向探测</h4>
              <button
                type="button"
                disabled={busy !== null}
                onClick={() => void runProbes()}
                className={actionButtonClass}
              >
                <span className="material-symbols-outlined text-[15px]">shield</span>
                <span>{busy === "probes" ? "探测中…" : probes ? "重新探测" : "运行探测"}</span>
              </button>
            </div>
            {probes ? (
              <div className="overflow-hidden rounded-md border border-outline-variant">
                <table className="w-full text-left">
                  <tbody>
                    {probes.map((r) => {
                      const st = NEGATIVE_STATUS_STYLE[r.status] ?? NEGATIVE_STATUS_STYLE.unknown;
                      return (
                        <tr key={r.id} className="border-b border-outline-variant/60 last:border-b-0">
                          <td className="px-2.5 py-1.5 align-top">
                            <p className="font-body-sm text-body-sm text-on-surface">
                              {NEGATIVE_PROBE_LABELS[r.id] ?? r.id}
                            </p>
                            {r.detail && (
                              <p className="break-words font-mono-sm text-mono-sm text-on-surface-variant">
                                {r.detail}
                              </p>
                            )}
                          </td>
                          <td className="w-16 px-2.5 py-1.5 text-right align-top">
                            <span
                              className={[
                                "inline-block rounded-md border px-1.5 py-0.5 font-label-sm text-label-sm",
                                st.className,
                              ].join(" ")}
                            >
                              {st.label}
                            </span>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            ) : (
              <p className="font-label-sm text-label-sm text-outline">
                尚未执行负向探测（仅在点击后于本机运行，不会自动执行）
              </p>
            )}
          </section>

          <section className="space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <h4 className="font-label-md text-label-md font-semibold text-on-surface">审计报告</h4>
              <button
                type="button"
                disabled={busy !== null}
                onClick={() => void generateReport()}
                className={actionButtonClass}
              >
                <span className="material-symbols-outlined text-[15px]">description</span>
                <span>{busy === "report" ? "生成中…" : report ? "重新生成" : "生成报告"}</span>
              </button>
            </div>
            {report ? (
              <div className="space-y-1.5">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-label-sm text-label-sm text-on-surface-variant">
                    评分 {report.score}/100 · {formatShortTime(report.generated_at)}
                  </span>
                  <div className="flex gap-1.5">
                    <button type="button" onClick={() => void copyReport()} className={actionButtonClass}>
                      <span className="material-symbols-outlined text-[15px]">
                        {copied ? "check" : "content_copy"}
                      </span>
                      <span>{copied ? "已复制" : "复制"}</span>
                    </button>
                    <button type="button" onClick={() => void downloadReport()} className={actionButtonClass}>
                      <span className="material-symbols-outlined text-[15px]">download</span>
                      <span>下载 .md</span>
                    </button>
                  </div>
                </div>
                {savedPath && (
                  <p className="break-all font-label-sm text-label-sm text-secondary">已保存到 {savedPath}</p>
                )}
                <pre className="max-h-72 overflow-auto whitespace-pre-wrap break-words rounded-md border border-outline-variant bg-surface-container-low px-2.5 py-2 font-mono-sm text-mono-sm text-on-surface">
                  {report.markdown}
                </pre>
              </div>
            ) : (
              <p className="font-label-sm text-label-sm text-outline">
                报告包含最近一次负向探测结果与本次浏览器运行的时区/语言自检；生成报告本身不会触发探测
              </p>
            )}
          </section>

          {error && (
            <p className="rounded-md border border-danger/40 bg-danger/10 px-2.5 py-2 font-label-sm text-label-sm text-danger">
              {error}
            </p>
          )}

          <p className="rounded-lg border border-outline-variant/60 bg-surface-container-low px-3 py-2 font-label-sm text-label-sm text-on-surface-variant">
            本抽屉仅展示脱敏摘要：不含代理密码，审计报告中的 IP 仅保留网段前缀。
          </p>
        </div>
      </aside>
    </div>
  );
}

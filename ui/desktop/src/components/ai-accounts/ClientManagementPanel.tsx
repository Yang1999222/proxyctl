import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { StatusBadge, type StatusTone } from "../StatusBadge";
import { api, type AIClientCapability, type AIClientView } from "../../api";

function capTone(value: string): StatusTone {
  if (value === "detected" || value === "available") return "ok";
  if (value === "pending" || value === "adapting" || value === "unknown") return "warn";
  return "idle";
}

function statusTone(status: string): StatusTone {
  if (status === "available") return "ok";
  if (status === "pending_verify" || status === "pending_adapt") return "warn";
  return "idle";
}

function CapabilityCell({ cap }: { cap: AIClientCapability }) {
  const tone = capTone(cap.value);
  const valueClass =
    tone === "ok" ? "text-secondary" : tone === "warn" ? "text-amber-700 dark:text-amber-300" : "text-on-surface";
  return (
    <div>
      <div className="font-label-sm text-label-sm text-on-surface-variant">{cap.label}</div>
      <div className={`mt-1 font-label-md text-label-md ${valueClass}`}>{cap.value_label}</div>
    </div>
  );
}

export function ClientManagementPanel({ onUseBrowser }: { onUseBrowser?: () => void }) {
  const [clients, setClients] = useState<AIClientView[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [scanning, setScanning] = useState(false);
  const [err, setErr] = useState("");
  const [verifyOpen, setVerifyOpen] = useState(false);

  const load = useCallback(async (scan: boolean) => {
    setScanning(true);
    setErr("");
    try {
      const res = scan ? await api.scanAIClients() : await api.aiClients();
      setClients(Array.isArray(res.clients) ? res.clients : []);
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : String(ex));
    } finally {
      setLoaded(true);
      setScanning(false);
    }
  }, []);

  useEffect(() => {
    void load(false);
  }, [load]);

  return (
    <section aria-labelledby="ai-client-mgmt-title">
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <p id="ai-client-mgmt-title" className="font-body-sm text-body-sm text-on-surface-variant">
          检查本机客户端安装情况，并确认各启动方式支持的环境能力。
        </p>
        <button
          type="button"
          disabled={scanning}
          onClick={() => void load(true)}
          className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-label-md text-label-md text-on-surface hover:bg-surface-container disabled:opacity-50"
        >
          <span className="material-symbols-outlined text-[16px]">search</span>
          <span>{scanning ? "扫描中…" : "扫描本机"}</span>
        </button>
      </div>

      {err ? (
        <p className="mb-3 rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 font-body-sm text-body-sm text-danger">{err}</p>
      ) : null}

      {!loaded ? (
        <p className="py-4 font-body-sm text-body-sm text-on-surface-variant">正在扫描本机客户端…</p>
      ) : (
        <div className="space-y-3">
          {clients.map((client) => (
            <article key={client.id} className="rounded-xl border border-outline-variant bg-surface-container-lowest px-4 py-3">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <div className="font-label-md text-label-md text-on-surface">{client.name}</div>
                  <div className="font-label-sm text-label-sm text-on-surface-variant">{client.summary}</div>
                </div>
                <StatusBadge tone={statusTone(client.status)} label={client.status_label} />
              </div>

              {client.capabilities && client.capabilities.length > 0 ? (
                <div className="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-4">
                  {client.capabilities.map((cap) => (
                    <CapabilityCell key={cap.id} cap={cap} />
                  ))}
                </div>
              ) : null}

              {client.id === "claude_desktop" && !client.launch_allowed ? (
                <div className="mt-3 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-amber-400/40 bg-amber-500/10 px-3 py-2">
                  <p className="font-body-sm text-body-sm text-amber-800 dark:text-amber-200">
                    {client.reason || "未确认独立代理和会话隔离前，无法按指定账号启动。可改用独立浏览器。"}
                  </p>
                  <div className="flex flex-wrap gap-2">
                    <button
                      type="button"
                      onClick={() => setVerifyOpen((v) => !v)}
                      className="rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container"
                    >
                      查看验证示例
                    </button>
                    {onUseBrowser ? (
                      <button
                        type="button"
                        onClick={onUseBrowser}
                        className="rounded-lg bg-primary-container px-2.5 py-1 font-label-md text-label-md text-on-primary hover:bg-primary"
                      >
                        改用独立浏览器
                      </button>
                    ) : (
                      <Link
                        to="/ai-accounts"
                        className="rounded-lg bg-primary-container px-2.5 py-1 font-label-md text-label-md text-on-primary hover:bg-primary"
                      >
                        改用独立浏览器
                      </Link>
                    )}
                  </div>
                </div>
              ) : client.reason ? (
                <p className="mt-3 font-body-sm text-body-sm text-on-surface-variant">{client.reason}</p>
              ) : null}

              {client.id === "isolated_browser" ? (
                <div className="mt-3 flex justify-end">
                  <Link
                    to="/profiles"
                    className="rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container"
                  >
                    查看环境
                  </Link>
                </div>
              ) : null}

              {client.linked_accounts && client.linked_accounts.length > 0 ? (
                <div className="mt-2 font-label-sm text-label-sm text-outline">
                  关联账号 · {client.linked_accounts.join(" · ")}
                </div>
              ) : null}
            </article>
          ))}
        </div>
      )}

      {verifyOpen ? (
        <div className="mt-3 rounded-lg border border-outline-variant bg-surface-container-low px-3 py-2 font-body-sm text-body-sm text-on-surface-variant">
          验证示例只说明待确认项：独立代理是否走绑定环境、登录会话是否按账号隔离、多实例是否互不影响。在这些项确认通过前，Claude Desktop 与 Claude Code 仍拒绝按账号启动。
        </div>
      ) : null}

      <section className="mt-4 rounded-xl border border-secondary/25 bg-secondary-container/20 px-4 py-3">
        <div className="flex items-start gap-2">
          <span className="material-symbols-outlined mt-0.5 text-[18px] text-secondary" aria-hidden="true">
            info
          </span>
          <p className="font-body-sm text-body-sm text-on-surface-variant">
            不展示本地路径，也不读取登录邮箱、密码或令牌。
          </p>
        </div>
      </section>
    </section>
  );
}

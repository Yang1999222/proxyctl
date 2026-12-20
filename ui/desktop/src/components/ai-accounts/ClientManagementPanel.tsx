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

function iconFor(id: string): string {
  if (id === "claude_desktop") return "desktop_windows";
  if (id === "claude_code") return "code";
  return "language";
}

function CapabilityCell({ cap }: { cap: AIClientCapability }) {
  const tone = capTone(cap.value);
  return (
    <div>
      <div className="font-label-sm text-label-sm text-on-surface-variant">{cap.label}</div>
      <div className="mt-1">
        <StatusBadge tone={tone} label={cap.value_label} />
      </div>
    </div>
  );
}

export function ClientManagementPanel() {
  const [clients, setClients] = useState<AIClientView[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [scanning, setScanning] = useState(false);
  const [err, setErr] = useState("");
  const [verifyOpen, setVerifyOpen] = useState(false);
  const [detailOpen, setDetailOpen] = useState(false);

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
    <section className="rounded-xl border border-outline-variant bg-surface-container-lowest p-4" aria-labelledby="ai-client-mgmt-title">
      <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 id="ai-client-mgmt-title" className="font-title-lg text-title-lg text-on-surface">
            客户端管理
          </h2>
          <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
            检查本机安装情况，并确认各启动方式支持的环境能力。不展示本地路径，也不读取登录邮箱、密码或令牌。
          </p>
        </div>
        <button
          type="button"
          disabled={scanning}
          onClick={() => void load(true)}
          className="inline-flex items-center gap-1.5 rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary disabled:opacity-50"
        >
          <span className="material-symbols-outlined text-[16px]">search</span>
          <span>{scanning ? "扫描中…" : "扫描本机"}</span>
        </button>
      </div>

      {err ? (
        <p className="mb-3 rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 font-body-sm text-body-sm text-danger">{err}</p>
      ) : null}

      <h3 className="mb-2 font-label-md text-label-md text-on-surface">已检测到的客户端</h3>

      {!loaded ? (
        <p className="py-4 font-body-sm text-body-sm text-on-surface-variant">正在扫描本机客户端…</p>
      ) : (
        <div className="space-y-3">
          {clients.map((client) => {
            const expanded = client.id === "claude_desktop";
            return (
              <article key={client.id} className="rounded-xl border border-outline-variant px-4 py-3">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="flex min-w-0 items-start gap-3">
                    <span className="mt-0.5 flex h-8 w-8 items-center justify-center rounded-lg bg-surface-container text-on-surface-variant">
                      <span className="material-symbols-outlined text-[18px]">{iconFor(client.id)}</span>
                    </span>
                    <div>
                      <div className="font-label-md text-label-md text-on-surface">{client.name}</div>
                      <div className="font-label-sm text-label-sm text-on-surface-variant">{client.summary}</div>
                    </div>
                  </div>
                  <StatusBadge tone={statusTone(client.status)} label={client.status_label} />
                </div>

                {expanded && client.capabilities && client.capabilities.length > 0 ? (
                  <div className="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-4">
                    {client.capabilities.map((cap) => (
                      <CapabilityCell key={cap.id} cap={cap} />
                    ))}
                  </div>
                ) : null}

                {client.reason ? (
                  <p className="mt-3 rounded-lg border border-amber-400/40 bg-amber-500/10 px-3 py-2 font-body-sm text-body-sm text-amber-800 dark:text-amber-200">
                    {client.reason}
                  </p>
                ) : null}

                <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap gap-2">
                    {client.id === "claude_desktop" ? (
                      <>
                        <button
                          type="button"
                          onClick={() => setVerifyOpen((v) => !v)}
                          className="rounded-lg bg-on-surface px-2.5 py-1 font-label-md text-label-md text-surface"
                        >
                          查看验证示例
                        </button>
                        <span className="rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md text-on-surface-variant">
                          选择其他方式：独立浏览器
                        </span>
                      </>
                    ) : null}
                    {client.id === "isolated_browser" ? (
                      <Link
                        to="/profiles"
                        className="rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container"
                      >
                        查看环境
                      </Link>
                    ) : null}
                  </div>
                  {client.linked_accounts && client.linked_accounts.length > 0 ? (
                    <div className="font-label-sm text-label-sm text-outline">
                      关联账号 · {client.linked_accounts.join(" · ")}
                    </div>
                  ) : null}
                </div>
              </article>
            );
          })}
        </div>
      )}

      {verifyOpen ? (
        <div className="mt-3 rounded-lg border border-outline-variant bg-surface-container-low px-3 py-2 font-body-sm text-body-sm text-on-surface-variant">
          验证示例只说明待确认项：独立代理是否走绑定环境、登录会话是否按账号隔离、多实例是否互不影响。在这些项确认通过前，Claude Desktop 与 Claude Code 仍拒绝按账号启动。
        </div>
      ) : null}

      <div className="mt-4 flex flex-wrap items-start justify-between gap-3 rounded-xl border border-secondary/25 bg-secondary-container/20 px-4 py-3">
        <div>
          <div className="font-label-md text-label-md text-on-surface">客户端启动与账号登录分开确认</div>
          <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
            应用启动后，请在官方界面核对当前账号。proxyctl 不读取登录令牌。
          </p>
          {detailOpen ? (
            <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
              扫描只报告本机是否装有对应客户端，以及独立代理与会话隔离是否已经验证。结果不含本地路径、邮箱、密码或令牌。
            </p>
          ) : null}
        </div>
        <button
          type="button"
          onClick={() => setDetailOpen((v) => !v)}
          className="rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container"
        >
          查看详情
        </button>
      </div>
    </section>
  );
}

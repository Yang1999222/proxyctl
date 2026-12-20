import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api, type AIClientView } from "../../api";

function capValue(client: AIClientView, id: string, fallback: string): string {
  const cap = client.capabilities?.find((item) => item.id === id);
  return cap?.value_label || fallback;
}

function installLabel(client: AIClientView): string {
  return capValue(client, "program", client.detected ? "已检测" : "未检测");
}

function nextAction(client: AIClientView): { kind: "compat" | "limit" | "env"; label: string } {
  if (client.id === "isolated_browser") return { kind: "env", label: "查看环境" };
  if (client.id === "claude_code" || client.status === "pending_adapt" || client.status === "missing") {
    return { kind: "limit", label: "查看限制" };
  }
  return { kind: "compat", label: "检查兼容性" };
}

export function ClientManagementPanel({ onUseBrowser }: { onUseBrowser?: () => void }) {
  const [clients, setClients] = useState<AIClientView[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [scanning, setScanning] = useState(false);
  const [err, setErr] = useState("");
  const [detail, setDetail] = useState<AIClientView | null>(null);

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

  useEffect(() => {
    if (!detail) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setDetail(null);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [detail]);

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
      ) : clients.length === 0 ? (
        <p className="py-6 text-center font-body-sm text-body-sm text-on-surface-variant">还没有客户端检测结果。可重新扫描本机。</p>
      ) : (
        <div className="overflow-x-auto rounded-xl border border-outline-variant">
          <table className="w-full min-w-[44rem] text-left font-body-sm text-body-sm">
            <thead className="border-b border-outline-variant bg-surface-container-low font-label-md text-label-md text-on-surface-variant">
              <tr>
                <th className="px-3 py-2">客户端</th>
                <th className="px-3 py-2">安装</th>
                <th className="px-3 py-2">独立代理</th>
                <th className="px-3 py-2">会话隔离</th>
                <th className="px-3 py-2">多实例</th>
                <th className="px-3 py-2 text-right">下一步</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-outline-variant bg-surface-container-lowest">
              {clients.map((client) => {
                const action = nextAction(client);
                return (
                  <tr key={client.id}>
                    <td className="px-3 py-3 font-medium text-on-surface">{client.name}</td>
                    <td className="px-3 py-3">{installLabel(client)}</td>
                    <td className="px-3 py-3">{capValue(client, "independent_proxy", "待验证")}</td>
                    <td className="px-3 py-3">{capValue(client, "session_isolation", "待验证")}</td>
                    <td className="px-3 py-3">{capValue(client, "multi_instance", "未知")}</td>
                    <td className="px-3 py-3 text-right">
                      {action.kind === "env" ? (
                        <Link
                          to="/profiles"
                          className="inline-flex rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container"
                        >
                          {action.label}
                        </Link>
                      ) : (
                        <button
                          type="button"
                          onClick={() => setDetail(client)}
                          className="rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container"
                        >
                          {action.label}
                        </button>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}

      <section className="mt-4 rounded-xl border border-secondary/25 bg-secondary-container/20 px-4 py-3">
        <div className="flex items-start gap-2">
          <span className="material-symbols-outlined mt-0.5 text-[18px] text-secondary" aria-hidden="true">
            info
          </span>
          <p className="font-body-sm text-body-sm text-on-surface-variant">
            安装状态来自本机扫描。实际出口、进程状态和登录身份分别核对。不展示本地路径，也不读取登录邮箱、密码或令牌。
          </p>
        </div>
      </section>

      {detail ? (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4"
          role="dialog"
          aria-modal="true"
          aria-labelledby="ai-client-compat-title"
          onClick={() => setDetail(null)}
        >
          <div
            className="w-full max-w-md rounded-xl border border-outline-variant bg-surface-container-lowest p-5 shadow-lg"
            onClick={(event) => event.stopPropagation()}
          >
            <h3 id="ai-client-compat-title" className="font-title-lg text-title-lg text-on-surface">
              {detail.name}
            </h3>
            <dl className="mt-3 space-y-2 font-body-sm text-body-sm">
              <div className="flex justify-between gap-3">
                <dt className="text-on-surface-variant">安装</dt>
                <dd>{installLabel(detail)}</dd>
              </div>
              <div className="flex justify-between gap-3">
                <dt className="text-on-surface-variant">独立代理</dt>
                <dd>{capValue(detail, "independent_proxy", "待验证")}</dd>
              </div>
              <div className="flex justify-between gap-3">
                <dt className="text-on-surface-variant">会话隔离</dt>
                <dd>{capValue(detail, "session_isolation", "待验证")}</dd>
              </div>
              <div className="flex justify-between gap-3">
                <dt className="text-on-surface-variant">多实例</dt>
                <dd>{capValue(detail, "multi_instance", "未知")}</dd>
              </div>
            </dl>
            {detail.reason ? (
              <p className="mt-3 font-body-sm text-body-sm text-on-surface-variant">{detail.reason}</p>
            ) : null}
            <p className="mt-3 font-body-sm text-body-sm text-on-surface-variant">
              仍需在目标设备实测。当前不会启动程序，也不会自动改走浏览器。
            </p>
            <div className="mt-4 flex flex-wrap justify-end gap-2">
              {onUseBrowser ? (
                <button
                  type="button"
                  onClick={() => {
                    setDetail(null);
                    onUseBrowser();
                  }}
                  className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md"
                >
                  改用独立浏览器
                </button>
              ) : (
                <Link
                  to="/ai-accounts"
                  className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container"
                >
                  改用独立浏览器
                </Link>
              )}
              <button
                type="button"
                onClick={() => setDetail(null)}
                className="rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary"
              >
                知道了
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </section>
  );
}

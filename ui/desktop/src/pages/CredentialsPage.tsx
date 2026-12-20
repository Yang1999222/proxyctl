import { useCallback, useEffect, useState } from "react";
import { StitchLayout } from "../components/StitchLayout";
import { api, type AIAccountView } from "../api";
import { platformLabel } from "../components/ai-accounts/labels";
import { sanitizeRunText, sessionOwnerLabel, vaultLabel } from "../lib/aiRunRecords";

const POLL_INTERVAL_MS = 5000;

/** Standalone credential custody page for the /credentials shell route. */
export function CredentialsPage() {
  const [accounts, setAccounts] = useState<AIAccountView[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [err, setErr] = useState("");
  const [vault, setVault] = useState("系统凭据库");
  const [custodyOpen, setCustodyOpen] = useState(false);

  const fetchAll = useCallback(async (opts?: { silent?: boolean }) => {
    try {
      const [acctRes, appRes] = await Promise.allSettled([api.aiAccounts(), api.desktopApp()]);
      if (acctRes.status === "fulfilled") {
        setAccounts(Array.isArray(acctRes.value.accounts) ? acctRes.value.accounts : []);
        if (!opts?.silent) setErr("");
      } else if (!opts?.silent) {
        setErr(acctRes.reason instanceof Error ? acctRes.reason.message : String(acctRes.reason));
      }
      if (appRes.status === "fulfilled") {
        setVault(vaultLabel(appRes.value.goos));
      }
    } finally {
      setLoaded(true);
    }
  }, []);

  useEffect(() => {
    let active = true;
    void fetchAll();
    const timer = window.setInterval(() => {
      if (active) void fetchAll({ silent: true });
    }, POLL_INTERVAL_MS);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [fetchAll]);

  useEffect(() => {
    if (!custodyOpen) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setCustodyOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [custodyOpen]);

  return (
    <div>
      <StitchLayout
        icon="lock"
        title="凭据管理"
        actions={
          <button
            type="button"
            onClick={() => setCustodyOpen(true)}
            className="rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-label-md text-label-md text-on-surface hover:bg-surface-container"
          >
            登录与保管
          </button>
        }
      >
        <p className="mb-4 font-body-sm text-body-sm text-on-surface-variant">
          会话由官方应用或专属浏览器目录管理
        </p>

        {err ? (
          <p className="mb-3 rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 font-body-sm text-body-sm text-danger">{err}</p>
        ) : null}

        {!loaded ? (
          <p className="py-6 font-body-sm text-body-sm text-on-surface-variant">加载账号会话…</p>
        ) : accounts.length === 0 ? (
          <p className="rounded-xl border border-outline-variant bg-surface-container-lowest px-4 py-6 text-center font-body-sm text-body-sm text-on-surface-variant">
            还没有本地账号。添加账号后，这里只显示会话管理方。
          </p>
        ) : (
          <div className="overflow-x-auto rounded-xl border border-outline-variant">
            <table className="w-full min-w-[36rem] text-left font-body-sm text-body-sm">
              <thead className="border-b border-outline-variant bg-surface-container-low font-label-md text-label-md text-on-surface-variant">
                <tr>
                  <th className="px-3 py-2">账号</th>
                  <th className="px-3 py-2">平台</th>
                  <th className="px-3 py-2">环境</th>
                  <th className="px-3 py-2">会话管理方</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-outline-variant bg-surface-container-lowest">
                {accounts.map((account) => (
                  <tr key={account.id}>
                    <td className="px-3 py-3 font-medium text-on-surface">{sanitizeRunText(account.name) || "未命名"}</td>
                    <td className="px-3 py-3">{platformLabel(account.platform)}</td>
                    <td className="px-3 py-3">
                      {account.profile_bound ? sanitizeRunText(account.profile_name) || "已绑定" : "未绑定"}
                    </td>
                    <td className="px-3 py-3">{sessionOwnerLabel(account)}</td>
                  </tr>
                ))}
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
              {vault}未接入。请在官方界面完成登录。本页只显示会话管理方，不保存也不展示密码、令牌或邮箱。
            </p>
          </div>
        </section>
      </StitchLayout>

      {custodyOpen ? (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4"
          role="dialog"
          aria-modal="true"
          aria-labelledby="credential-custody-title"
          onClick={() => setCustodyOpen(false)}
        >
          <div
            className="w-full max-w-md rounded-xl border border-outline-variant bg-surface-container-lowest p-5 shadow-lg"
            onClick={(event) => event.stopPropagation()}
          >
            <h3 id="credential-custody-title" className="font-title-lg text-title-lg text-on-surface">
              登录与保管
            </h3>
            <dl className="mt-3 space-y-2 font-body-sm text-body-sm">
              <div className="flex justify-between gap-3">
                <dt className="text-on-surface-variant">独立浏览器</dt>
                <dd>专属用户目录</dd>
              </div>
              <div className="flex justify-between gap-3">
                <dt className="text-on-surface-variant">原生客户端</dt>
                <dd>官方应用管理</dd>
              </div>
              <div className="flex justify-between gap-3">
                <dt className="text-on-surface-variant">{vault}</dt>
                <dd>未接入</dd>
              </div>
            </dl>
            <p className="mt-3 font-body-sm text-body-sm text-on-surface-variant">
              移除本地记录不会注销官方账户。系统凭据库不可用时禁止明文保存。
            </p>
            <div className="mt-4 flex justify-end">
              <button
                type="button"
                onClick={() => setCustodyOpen(false)}
                className="rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary"
              >
                知道了
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </div>
  );
}

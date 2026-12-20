import { type FormEvent, useCallback, useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
import { StatusBadge } from "../components/StatusBadge";
import { AddAccountWizard } from "../components/ai-accounts/AddAccountWizard";
import { AccountDetailDrawer } from "../components/ai-accounts/AccountDetailDrawer";
import { AccountRowMenu } from "../components/ai-accounts/AccountRowMenu";
import { ClientManagementPanel } from "../components/ai-accounts/ClientManagementPanel";
import { AIAccountWorkbench } from "../components/ai-accounts/AIAccountWorkbench";
import { CredentialCustodyNote } from "../components/ai-accounts/CredentialCustodyNote";
import {
  LaunchBlockedDialog,
  fallbackLaunchSteps,
  stepsFromErrorData,
} from "../components/ai-accounts/LaunchBlockedDialog";
import {
  STATUS_FILTERS,
  accountTitle,
  emptyAccountForm,
  formFromAccount,
  launchLabel,
  primaryAction,
  statusBadge,
  type AccountForm,
} from "../components/ai-accounts/labels";
import {
  ApiError,
  api,
  type AIAccountInput,
  type AIAccountLaunchStep,
  type AIAccountView,
  type BrowserProfileView,
} from "../api";

const POLL_INTERVAL_MS = 5000;

const PAGE_TABS = [
  ["list", "账号列表"],
  ["workbench", "工作台"],
  ["clients", "客户端管理"],
  ["records", "运行记录"],
  ["custody", "凭据保管"],
] as const;

type PageTab = (typeof PAGE_TABS)[number][0];

function parseTab(raw: string | null): PageTab {
  if (raw === "workbench" || raw === "clients" || raw === "records" || raw === "custody") return raw;
  return "list";
}

export function AIAccountsPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const pageTab = parseTab(searchParams.get("tab"));
  const [accounts, setAccounts] = useState<AIAccountView[]>([]);
  const [profiles, setProfiles] = useState<BrowserProfileView[]>([]);
  const [coreAlive, setCoreAlive] = useState<boolean | null>(null);
  const [loaded, setLoaded] = useState(false);
  const [err, setErr] = useState("");
  const [notice, setNotice] = useState("");
  const [query, setQuery] = useState("");
  const [platformFilter, setPlatformFilter] = useState("all");
  const [statusFilter, setStatusFilter] = useState("all");
  const [busyById, setBusyById] = useState<Record<string, string>>({});
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<AIAccountView | null>(null);
  const [form, setForm] = useState<AccountForm>(emptyAccountForm);
  const [formErr, setFormErr] = useState("");
  const [saving, setSaving] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<AIAccountView | null>(null);
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [detailId, setDetailId] = useState<string | null>(null);
  const [blocked, setBlocked] = useState<{
    title: string;
    subtitle: string;
    reason: string;
    steps: AIAccountLaunchStep[];
    accountId: string;
  } | null>(null);

  const fetchAll = useCallback(async (opts?: { silent?: boolean }) => {
    try {
      const [acctRes, profRes, stRes] = await Promise.allSettled([
        api.aiAccounts(),
        api.profiles(),
        api.status(),
      ]);
      if (acctRes.status === "fulfilled") {
        setAccounts(Array.isArray(acctRes.value.accounts) ? acctRes.value.accounts : []);
        if (typeof acctRes.value.core_alive === "boolean") {
          setCoreAlive(acctRes.value.core_alive);
        }
        if (!opts?.silent) setErr("");
      } else if (!opts?.silent) {
        setErr(acctRes.reason instanceof Error ? acctRes.reason.message : String(acctRes.reason));
      }
      if (profRes.status === "fulfilled") {
        setProfiles(Array.isArray(profRes.value.profiles) ? profRes.value.profiles : []);
      }
      if (stRes.status === "fulfilled") {
        setCoreAlive(!!stRes.value.core?.controller_alive);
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

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return accounts.filter((a) => {
      if (platformFilter !== "all" && a.platform !== platformFilter) return false;
      if (statusFilter !== "all" && a.status !== statusFilter) return false;
      if (!q) return true;
      const hay = `${a.name} ${a.platform} ${a.plan ?? ""} ${a.profile_name ?? ""} ${a.chain_name ?? ""}`.toLowerCase();
      return hay.includes(q);
    });
  }, [accounts, query, platformFilter, statusFilter]);

  const detail = accounts.find((a) => a.id === detailId) ?? null;

  function setPageTab(next: PageTab) {
    const nextParams = new URLSearchParams(searchParams);
    if (next === "list") nextParams.delete("tab");
    else nextParams.set("tab", next);
    setSearchParams(nextParams, { replace: true });
  }

  function setBusy(id: string, action: string) {
    setBusyById((prev) => {
      if (!action) {
        const next = { ...prev };
        delete next[id];
        return next;
      }
      return { ...prev, [id]: action };
    });
  }

  function openCreate() {
    setEditing(null);
    setForm(emptyAccountForm());
    setFormErr("");
    setModalOpen(true);
  }

  function openEdit(account: AIAccountView) {
    setEditing(account);
    setForm(formFromAccount(account));
    setFormErr("");
    setModalOpen(true);
  }

  async function handleSave(e: FormEvent) {
    e.preventDefault();
    const name = form.name.trim();
    if (!name) {
      setFormErr("请填写账号名称");
      return;
    }
    const payload: AIAccountInput = {
      name,
      platform: form.platform,
      plan: form.plan.trim() || undefined,
      notes: form.notes.trim() || undefined,
      profile_id: form.profile_id || "",
      launch_method: form.launch_method,
    };
    setSaving(true);
    setFormErr("");
    try {
      if (editing) {
        await api.updateAIAccount(editing.id, payload);
        setNotice(`已更新账号「${name}」`);
      } else {
        await api.createAIAccount(payload);
        setNotice(`已添加账号「${name}」`);
      }
      setModalOpen(false);
      await fetchAll({ silent: true });
    } catch (ex) {
      setFormErr(ex instanceof Error ? ex.message : String(ex));
    } finally {
      setSaving(false);
    }
  }

  async function handlePreflight(account: AIAccountView) {
    setErr("");
    setNotice("");
    setBusy(account.id, "preflight");
    try {
      const res = await api.preflightAIAccount(account.id);
      if (res.gate.allowed) {
        setNotice(`「${account.name}」网络与出口预检通过。预检只代表网络路径，请在对应应用内确认登录账号。`);
      } else {
        setBlocked({
          title: "预检未通过",
          subtitle: `${account.name} / ${account.profile_name || "未绑定"} / ${launchLabel(account.launch_method)}`,
          reason: res.gate.reason || "网络与出口预检未通过",
          steps: res.steps && res.steps.length > 0 ? res.steps : fallbackLaunchSteps(res.gate.reason || "网络与出口预检未通过"),
          accountId: account.id,
        });
      }
      await fetchAll({ silent: true });
    } catch (ex) {
      const steps = ex instanceof ApiError ? stepsFromErrorData(ex.data) : [];
      const msg = ex instanceof Error ? ex.message : String(ex);
      if (steps.length > 0) {
        setBlocked({
          title: "预检未通过",
          subtitle: `${account.name} / ${account.profile_name || "未绑定"} / ${launchLabel(account.launch_method)}`,
          reason: msg,
          steps,
          accountId: account.id,
        });
      } else {
        setErr(msg);
      }
      await fetchAll({ silent: true });
    } finally {
      setBusy(account.id, "");
    }
  }

  async function handleLaunch(account: AIAccountView) {
    setErr("");
    setNotice("");
    if (account.launch_method !== "browser" || !account.launch_ready) {
      setBlocked({
        title: "已阻止启动",
        subtitle: `${account.name} / ${account.profile_name || "未绑定"} / ${launchLabel(account.launch_method)}`,
        reason: "Claude Desktop 与 Claude Code 仍拒绝按账号启动。可改用独立浏览器。",
        steps: fallbackLaunchSteps("客户端隔离尚未验证，拒绝按账号启动"),
        accountId: account.id,
      });
      return;
    }
    setBusy(account.id, "launch");
    try {
      await api.launchAIAccount(account.id);
      setNotice(`已启动「${account.name}」的独立浏览器。请在应用内确认登录账号。`);
      await fetchAll({ silent: true });
    } catch (ex) {
      const msg = ex instanceof Error ? ex.message : String(ex);
      const steps = ex instanceof ApiError ? stepsFromErrorData(ex.data) : [];
      const gateReason =
        ex instanceof ApiError && ex.data.gate && typeof ex.data.gate === "object"
          ? String((ex.data.gate as { reason?: string }).reason ?? "")
          : "";
      setBlocked({
        title: "已阻止启动",
        subtitle: `${account.name} / ${account.profile_name || "未绑定"} / ${launchLabel(account.launch_method)}`,
        reason: gateReason || msg,
        steps: steps.length > 0 ? steps : fallbackLaunchSteps(gateReason || msg),
        accountId: account.id,
      });
      await fetchAll({ silent: true });
    } finally {
      setBusy(account.id, "");
    }
  }

  async function handleStop(account: AIAccountView) {
    setErr("");
    setNotice("");
    setBusy(account.id, "stop");
    try {
      await api.stopAIAccount(account.id);
      setNotice(`已停止「${account.name}」`);
      await fetchAll({ silent: true });
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : String(ex));
    } finally {
      setBusy(account.id, "");
    }
  }

  async function handleDelete() {
    if (!deleteTarget) return;
    setDeleteBusy(true);
    setErr("");
    try {
      await api.deleteAIAccount(deleteTarget.id);
      setNotice(`已移除账号「${deleteTarget.name}」。绑定的环境仍保留。`);
      if (detailId === deleteTarget.id) setDetailId(null);
      setDeleteTarget(null);
      await fetchAll({ silent: true });
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : String(ex));
    } finally {
      setDeleteBusy(false);
    }
  }

  function runPrimary(account: AIAccountView) {
    const action = primaryAction(account);
    if (action.id === "launch") void handleLaunch(account);
    else if (action.id === "compat") setPageTab("clients");
    else if (action.id === "bind" || action.id === "browser") openEdit(account);
    else if (action.id === "blocked") void handleLaunch(account);
    else setDetailId(account.id);
  }

  const workbenchActions = {
    accounts,
    busyById,
    onView: (account: AIAccountView) => setDetailId(account.id),
    onLaunch: (account: AIAccountView) => void handleLaunch(account),
    onCheckCompat: () => setPageTab("clients"),
    onBind: (account: AIAccountView) => openEdit(account),
    onBlocked: (account: AIAccountView) => void handleLaunch(account),
  };

  return (
    <div>
      <StitchLayout
        icon="person"
        title="AI 账号"
        actions={
          <button
            type="button"
            onClick={openCreate}
            className="inline-flex items-center gap-1.5 rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary transition-colors hover:bg-primary"
          >
            <span className="material-symbols-outlined text-[16px]">add</span>
            <span>添加账号</span>
          </button>
        }
      >
        {err && (
          <div className="mb-4 flex items-start justify-between gap-3 rounded-xl border border-danger/40 bg-danger/10 px-3.5 py-2.5 font-body-sm text-body-sm text-danger">
            <span className="break-words">{err}</span>
            <button type="button" aria-label="关闭错误提示" onClick={() => setErr("")} className="shrink-0 rounded p-0.5">
              <span className="material-symbols-outlined text-[16px]">close</span>
            </button>
          </div>
        )}
        {notice && (
          <div className="mb-4 flex items-start justify-between gap-3 rounded-xl border border-secondary/30 bg-secondary-container/30 px-3.5 py-2.5 font-body-sm text-body-sm text-secondary">
            <span className="break-words">{notice}</span>
            <button type="button" aria-label="关闭通知" onClick={() => setNotice("")} className="shrink-0 rounded p-0.5">
              <span className="material-symbols-outlined text-[16px]">close</span>
            </button>
          </div>
        )}
        {coreAlive === false && (
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-amber-400/40 bg-amber-500/10 px-3.5 py-2.5 font-body-sm text-body-sm text-amber-700 dark:text-amber-300">
            <span>代理核心当前未运行。启动账号前请先启动 Mihomo 核心；预检失败时不会打开浏览器。</span>
            <Link to="/overview" className="shrink-0 font-label-md text-label-md underline hover:opacity-80">
              前往概览启动 →
            </Link>
          </div>
        )}

        <div className="mb-5 flex flex-wrap items-center gap-4 border-b border-outline-variant" role="tablist" aria-label="AI 账号页内页签">
          {PAGE_TABS.map(([id, label]) => (
            <button
              key={id}
              type="button"
              role="tab"
              aria-selected={pageTab === id}
              onClick={() => setPageTab(id)}
              className={[
                "-mb-px border-b-2 px-0.5 pb-2 font-label-md text-label-md",
                pageTab === id ? "border-secondary text-secondary" : "border-transparent text-on-surface-variant hover:text-on-surface",
              ].join(" ")}
            >
              {label}
            </button>
          ))}
        </div>

        {pageTab === "list" ? (
          <>
            <div className="mb-4 flex flex-wrap items-center gap-2">
              <label className="relative min-w-[16rem] flex-1">
                <span className="material-symbols-outlined pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-[18px] text-outline">
                  search
                </span>
                <input
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="搜索账号或环境"
                  className="w-full rounded-lg border border-outline-variant bg-surface-container-lowest py-1.5 pl-9 pr-3 font-body-sm text-body-sm"
                />
              </label>
              <select
                value={platformFilter}
                aria-label="全部平台"
                onChange={(e) => setPlatformFilter(e.target.value)}
                className="rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-body-sm text-body-sm"
              >
                <option value="all">全部平台</option>
                <option value="claude">Claude</option>
                <option value="chatgpt">ChatGPT</option>
                <option value="gemini">Gemini</option>
                <option value="cursor">Cursor</option>
                <option value="other">其他</option>
              </select>
              <select
                value={statusFilter}
                aria-label="全部状态"
                onChange={(e) => setStatusFilter(e.target.value)}
                className="rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-body-sm text-body-sm"
              >
                {STATUS_FILTERS.map((item) => (
                  <option key={item.value} value={item.value}>
                    {item.label}
                  </option>
                ))}
              </select>
            </div>

            {!loaded ? (
              <p className="py-6 font-body-sm text-body-sm text-on-surface-variant">加载账号列表…</p>
            ) : accounts.length === 0 ? (
              <section className="rounded-xl border border-dashed border-outline-variant bg-surface-container-lowest p-8 text-center">
                <h2 className="font-title-lg text-title-lg text-on-surface">还没有 AI 账号</h2>
                <p className="mx-auto mt-1.5 max-w-md font-body-sm text-body-sm text-on-surface-variant">
                  按平台、资料、环境和启动方式分步添加。请勿在此输入密码、令牌或邮箱。
                </p>
                <div className="mt-5 flex flex-wrap items-center justify-center gap-2.5">
                  <button
                    type="button"
                    onClick={openCreate}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-primary-container px-3.5 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary"
                  >
                    添加第一个账号
                  </button>
                  <Link
                    to="/profiles"
                    className="inline-flex items-center gap-1 rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md text-on-surface-variant hover:bg-surface-container"
                  >
                    先去环境页创建环境
                  </Link>
                </div>
              </section>
            ) : (
              <div className="overflow-x-auto rounded-xl border border-outline-variant">
                <table className="w-full min-w-[44rem] text-left font-body-sm text-body-sm">
                  <thead className="border-b border-outline-variant bg-surface-container-low font-label-md text-label-md text-on-surface-variant">
                    <tr>
                      <th className="px-3 py-2">账号 / 平台</th>
                      <th className="px-3 py-2">绑定环境</th>
                      <th className="px-3 py-2">启动方式</th>
                      <th className="px-3 py-2">状态</th>
                      <th className="px-3 py-2">操作</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-outline-variant bg-surface-container-lowest">
                    {filtered.map((account) => {
                      const badge = statusBadge(account);
                      const busy = busyById[account.id] ?? "";
                      const action = primaryAction(account);
                      const running = account.status === "running";
                      return (
                        <tr key={account.id} className="cursor-pointer hover:bg-surface-container-low" onClick={() => setDetailId(account.id)}>
                          <td className="px-3 py-2 font-medium text-on-surface">{accountTitle(account)}</td>
                          <td className="px-3 py-2">
                            {account.profile_bound ? account.profile_name || "已绑定" : <span className="text-outline">未绑定</span>}
                          </td>
                          <td className="px-3 py-2">{launchLabel(account.launch_method)}</td>
                          <td className="px-3 py-2">
                            <StatusBadge tone={badge.tone} label={badge.label} />
                          </td>
                          <td className="px-3 py-2" onClick={(e) => e.stopPropagation()}>
                            <div className="flex flex-wrap items-center justify-end gap-1.5">
                              <button
                                type="button"
                                disabled={!!busy}
                                onClick={() => runPrimary(account)}
                                className={
                                  action.id === "launch"
                                    ? "rounded-lg bg-primary-container px-2.5 py-1 font-label-md text-label-md text-on-primary hover:bg-primary disabled:opacity-50"
                                    : "rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container disabled:opacity-50"
                                }
                              >
                                {busy === "launch" ? "启动中…" : action.label}
                              </button>
                              <AccountRowMenu
                                items={[
                                  { id: "detail", label: "详情", onSelect: () => setDetailId(account.id) },
                                  ...(account.profile_bound && account.launch_method === "browser"
                                    ? [{ id: "preflight", label: busy === "preflight" ? "预检中…" : "预检", disabled: !!busy, onSelect: () => void handlePreflight(account) }]
                                    : []),
                                  ...(running
                                    ? [{ id: "stop", label: busy === "stop" ? "停止中…" : "停止", disabled: !!busy, onSelect: () => void handleStop(account) }]
                                    : []),
                                  { id: "edit", label: "编辑", onSelect: () => openEdit(account) },
                                  { id: "delete", label: "删除", danger: true, onSelect: () => setDeleteTarget(account) },
                                ]}
                              />
                            </div>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
                {filtered.length === 0 ? (
                  <p className="px-3 py-4 font-body-sm text-body-sm text-on-surface-variant">没有符合筛选条件的账号。</p>
                ) : null}
              </div>
            )}

            <section className="mt-4 rounded-xl border border-secondary/25 bg-secondary-container/20 px-4 py-3">
              <div className="flex items-start gap-2">
                <span className="material-symbols-outlined mt-0.5 text-[18px] text-secondary" aria-hidden="true">
                  info
                </span>
                <p className="font-body-sm text-body-sm text-on-surface-variant">
                  启动前检查环境和出口。打开应用后仍需确认登录状态。核心不读取或托管登录令牌。
                </p>
              </div>
            </section>
          </>
        ) : null}

        {pageTab === "workbench" ? <AIAccountWorkbench mode="workbench" actions={workbenchActions} /> : null}
        {pageTab === "clients" ? <ClientManagementPanel onUseBrowser={() => setPageTab("list")} /> : null}
        {pageTab === "records" ? <AIAccountWorkbench mode="records" actions={workbenchActions} /> : null}
        {pageTab === "custody" ? <CredentialCustodyNote /> : null}
      </StitchLayout>

      <AddAccountWizard
        open={modalOpen}
        editingName={editing?.name ?? null}
        form={form}
        profiles={profiles}
        formErr={formErr}
        saving={saving}
        onChange={setForm}
        onClose={() => !saving && setModalOpen(false)}
        onSubmit={(e) => void handleSave(e)}
      />

      <AccountDetailDrawer
        account={detail}
        busy={detail ? busyById[detail.id] ?? "" : ""}
        onClose={() => setDetailId(null)}
        onEdit={() => detail && openEdit(detail)}
        onPreflight={() => detail && void handlePreflight(detail)}
        onLaunch={() => detail && void handleLaunch(detail)}
        onStop={() => detail && void handleStop(detail)}
        onDelete={() => detail && setDeleteTarget(detail)}
      />

      {blocked ? (
        <LaunchBlockedDialog
          title={blocked.title}
          subtitle={blocked.subtitle}
          steps={blocked.steps}
          reason={blocked.reason}
          onClose={() => setBlocked(null)}
          onCheckEnv={() => {
            setBlocked(null);
            navigate("/profiles");
          }}
        />
      ) : null}

      {deleteTarget ? (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4"
          role="dialog"
          aria-modal="true"
          aria-labelledby="ai-account-delete-title"
        >
          <div className="w-full max-w-md rounded-xl border border-outline-variant bg-surface-container-lowest p-5 shadow-lg">
            <h3 id="ai-account-delete-title" className="font-title-lg text-title-lg text-on-surface">
              移除账号关联
            </h3>
            <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
              删除「{deleteTarget.name}」只会移除本地账号标识，不会删除绑定的隔离环境或浏览器数据。
            </p>
            <div className="mt-4 flex justify-end gap-2">
              <button
                type="button"
                disabled={deleteBusy}
                onClick={() => setDeleteTarget(null)}
                className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md"
              >
                取消
              </button>
              <button
                type="button"
                disabled={deleteBusy}
                onClick={() => void handleDelete()}
                className="rounded-lg bg-danger px-3 py-1.5 font-label-md text-label-md text-white disabled:opacity-50"
              >
                {deleteBusy ? "删除中…" : "删除账号"}
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </div>
  );
}

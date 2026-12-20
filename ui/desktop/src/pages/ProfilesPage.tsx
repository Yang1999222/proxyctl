import { type FormEvent, useCallback, useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
import { StatusBadge, type StatusTone } from "../components/StatusBadge";
import {
  ConfirmDialog,
  ProfileAuditDrawer,
  ProfileBlockedPanel,
  ProfileFormModal,
  ProfileImpactNotes,
  ProfileSelectedPanel,
  defaultFormState,
  formStateFromProfile,
  formatBrowserKind,
  isValidIPv4,
  parseCountries,
  profileStartBlock,
  type ConfirmAction,
  type ProfileFormState,
} from "../components/profiles";
import {
  ApiError,
  api,
  type BrowserBinaryInfo,
  type BrowserProfileInput,
  type BrowserProfileView,
  type ChainView,
  type ExitAnchor,
  type ExitGateResult,
} from "../api";

const POLL_INTERVAL_MS = 5000;

function isExitGateResult(v: unknown): v is ExitGateResult {
  return (
    !!v &&
    typeof v === "object" &&
    "allowed" in v &&
    "probe" in v &&
    typeof (v as { allowed?: unknown }).allowed === "boolean"
  );
}

function preflightBadge(
  profile: BrowserProfileView,
  gate: ExitGateResult | undefined,
  broken: boolean,
): { tone: StatusTone; label: string } {
  if (broken) {
    const reason =
      profile.circuit_break?.reason?.trim() ||
      gate?.reason?.trim() ||
      "固定落地缺失";
    return { tone: "fail", label: `被拦截：${reason} (REJECT)` };
  }
  if (!gate) return { tone: "idle", label: "未预检" };
  if (gate.allowed) {
    const ms = gate.probe.latency_ms ? ` (${gate.probe.latency_ms} ms)` : "";
    return { tone: "ok", label: `通过${ms}` };
  }
  const reason = gate.reason?.trim() || gate.probe.error?.trim();
  return { tone: "fail", label: reason ? `被拦截：${reason}` : "拦截" };
}

function runtimeBadge(
  running: boolean,
  broken: boolean,
  blocked: boolean,
): { tone: StatusTone; label: string } {
  if (broken || blocked) return { tone: "fail", label: "启动受阻" };
  if (running) return { tone: "ok", label: "运行中" };
  return { tone: "idle", label: "已停止" };
}

/** Kernel status for the page strip. Never include a local install path. */
function detectedKernelLabel(loaded: boolean, browsers: BrowserBinaryInfo[]): string {
  if (!loaded) return "正在检测…";
  const kinds = [
    ...new Set(
      browsers
        .map((b) => formatBrowserKind(b.kind))
        .filter((label) => label && label !== "自动检测"),
    ),
  ];
  if (kinds.length === 0) return "本地浏览器内核 · 未检测到";
  return `本地浏览器内核 · ${kinds.join(" / ")} · 已检测到`;
}

const rowActionClass =
  "inline-flex items-center rounded-md px-1.5 py-0.5 font-label-sm text-label-sm text-on-surface-variant transition-colors hover:bg-surface-container hover:text-on-surface disabled:opacity-40";

export function ProfilesPage() {
  const [profiles, setProfiles] = useState<BrowserProfileView[]>([]);
  const [browsers, setBrowsers] = useState<BrowserBinaryInfo[]>([]);
  const [chains, setChains] = useState<ChainView[]>([]);
  const [activeChainId, setActiveChainId] = useState("");
  const [coreAlive, setCoreAlive] = useState<boolean | null>(null);

  const [loaded, setLoaded] = useState(false);
  const [busyById, setBusyById] = useState<Record<string, string>>({});
  const [copiedId, setCopiedId] = useState("");
  const [localGates, setLocalGates] = useState<Record<string, ExitGateResult>>({});

  const [err, setErr] = useState("");
  const [notice, setNotice] = useState("");

  const [modalOpen, setModalOpen] = useState(false);
  const [editingProfile, setEditingProfile] = useState<BrowserProfileView | null>(null);
  const [form, setForm] = useState<ProfileFormState>(() => defaultFormState([], ""));
  const [formErr, setFormErr] = useState("");
  const [saving, setSaving] = useState(false);

  const [confirmAction, setConfirmAction] = useState<ConfirmAction | null>(null);
  const [confirmBusy, setConfirmBusy] = useState(false);
  const [auditProfile, setAuditProfile] = useState<BrowserProfileView | null>(null);
  const [preflightAllBusy, setPreflightAllBusy] = useState(false);
  const [selectedId, setSelectedId] = useState("");
  const [launchErrors, setLaunchErrors] = useState<Record<string, string>>({});
  const [reasonId, setReasonId] = useState("");
  const selectionLockedRef = useRef(false);

  function lockSelection(id: string, showReason: boolean) {
    selectionLockedRef.current = true;
    setSelectedId(id);
    setReasonId(showReason ? id : "");
  }

  const fetchAll = useCallback(async (opts?: { silent?: boolean }) => {
    try {
      const [profRes, chRes, stRes] = await Promise.allSettled([
        api.profiles(),
        api.chains(),
        api.status(),
      ]);

      if (profRes.status === "fulfilled") {
        setProfiles(Array.isArray(profRes.value.profiles) ? profRes.value.profiles : []);
        setBrowsers(Array.isArray(profRes.value.browsers) ? profRes.value.browsers : []);
        if (typeof profRes.value.core_alive === "boolean") {
          setCoreAlive(profRes.value.core_alive);
        }
        if (!opts?.silent) {
          setErr("");
        }
      } else if (!opts?.silent) {
        const msg =
          profRes.reason instanceof Error ? profRes.reason.message : String(profRes.reason);
        setErr(msg);
      }

      if (chRes.status === "fulfilled") {
        setChains(Array.isArray(chRes.value.chains) ? chRes.value.chains : []);
        setActiveChainId(chRes.value.active_chain_id ?? "");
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
      if (active) {
        void fetchAll({ silent: true });
      }
    }, POLL_INTERVAL_MS);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [fetchAll]);

  function setCardBusy(id: string, action: string) {
    setBusyById((prev) => {
      if (!action) {
        const next = { ...prev };
        delete next[id];
        return next;
      }
      return { ...prev, [id]: action };
    });
  }

  function openCreateModal() {
    setEditingProfile(null);
    setForm(defaultFormState(chains, activeChainId));
    setFormErr("");
    setModalOpen(true);
  }

  function openEditModal(profile: BrowserProfileView) {
    setEditingProfile(profile);
    setForm(formStateFromProfile(profile));
    setFormErr("");
    setModalOpen(true);
  }

  const closeModal = useCallback(() => {
    if (saving) return;
    setModalOpen(false);
    setEditingProfile(null);
    setFormErr("");
  }, [saving]);

  async function handleSaveModal(e: FormEvent) {
    e.preventDefault();
    setFormErr("");

    const name = form.name.trim();
    if (!name) {
      setFormErr("请填写环境名称");
      return;
    }
    if (new TextEncoder().encode(name).length > 100) {
      setFormErr("环境名称不能超过 100 字节");
      return;
    }

    const notes = form.notes.trim();
    if (new TextEncoder().encode(notes).length > 500) {
      setFormErr("备注不能超过 500 字节");
      return;
    }

    let portNum: number | undefined;
    if (form.port.trim() !== "") {
      const parsed = Number(form.port.trim());
      if (!Number.isInteger(parsed) || parsed < 1024 || parsed > 65535) {
        setFormErr("本地监听端口必须在 1024–65535 之间");
        return;
      }
      portNum = parsed;
    }

    const countriesRes = parseCountries(form.allowed_countries);
    if (countriesRes.error) {
      setFormErr(countriesRes.error);
      return;
    }

    const boundIP = form.bound_ipv4.trim();
    if (boundIP && !isValidIPv4(boundIP)) {
      setFormErr("绑定固定 IPv4 格式不正确（示例：203.0.113.10）");
      return;
    }

    let maxLatency = 0;
    if (form.max_latency_ms.trim() !== "") {
      const parsed = Number(form.max_latency_ms.trim());
      if (!Number.isInteger(parsed) || parsed < 0) {
        setFormErr("最大延迟必须为非负整数（ms）");
        return;
      }
      maxLatency = parsed;
    }

    let timeoutSec = 10;
    if (form.timeout_sec.trim() !== "") {
      const parsed = Number(form.timeout_sec.trim());
      if (!Number.isInteger(parsed) || parsed < 3 || parsed > 30) {
        setFormErr("探活超时必须在 3–30 秒之间");
        return;
      }
      timeoutSec = parsed;
    }

    let winW = 1366;
    if (form.window_width.trim() !== "") {
      const parsed = Number(form.window_width.trim());
      if (!Number.isInteger(parsed) || parsed < 640 || parsed > 3840) {
        setFormErr("窗口宽度必须在 640–3840 之间");
        return;
      }
      winW = parsed;
    }

    let winH = 860;
    if (form.window_height.trim() !== "") {
      const parsed = Number(form.window_height.trim());
      if (!Number.isInteger(parsed) || parsed < 480 || parsed > 2160) {
        setFormErr("窗口高度必须在 480–2160 之间");
        return;
      }
      winH = parsed;
    }

    const ua = form.user_agent.trim();
    if (ua && (/[\r\n]/.test(ua) || new TextEncoder().encode(ua).length > 512)) {
      setFormErr("User-Agent 不能包含换行符，且不超过 512 字节");
      return;
    }

    const payload: BrowserProfileInput = {
      name,
      notes: notes || undefined,
      preset: editingProfile ? undefined : form.preset || undefined,
      chain_id: form.chain_id,
      browser: form.browser || "auto",
      port: portNum,
      exit_policy: {
        // Keep P8 fields this form does not edit (anchor, monitor interval, …).
        ...(editingProfile?.exit_policy ?? {}),
        enabled: form.exit_enabled,
        require_supported_area:
          editingProfile || form.preset === "ai" || form.require_supported_area
            ? form.require_supported_area
            : undefined,
        allowed_countries: countriesRes.list.length > 0 ? countriesRes.list : undefined,
        bound_ipv4: boundIP || undefined,
        max_latency_ms: maxLatency > 0 ? maxLatency : undefined,
        timeout_sec: timeoutSec,
      },
      fingerprint: {
        lang: form.lang.trim() || "en-US",
        timezone: form.timezone.trim() || undefined,
        window_width: winW,
        window_height: winH,
        user_agent: ua || undefined,
      },
      apply: true,
    };

    setSaving(true);
    setErr("");
    setNotice("");
    try {
      const res = editingProfile
        ? await api.updateProfile(editingProfile.id, payload)
        : await api.createProfile(payload);
      if (editingProfile) {
        const updatedId = editingProfile.id;
        setLocalGates((prev) => {
          if (!(updatedId in prev)) return prev;
          const next = { ...prev };
          delete next[updatedId];
          return next;
        });
      }
      setModalOpen(false);
      setEditingProfile(null);
      if (res.reload_error) {
        setErr(`环境已保存，但核心热重载失败：${res.reload_error}`);
      } else {
        setNotice(
          editingProfile
            ? `已更新环境「${res.profile.name}」`
            : `已创建环境「${res.profile.name}」（端口 ${res.profile.port}）`,
        );
      }
      await fetchAll({ silent: true });
    } catch (ex) {
      setFormErr(ex instanceof Error ? ex.message : String(ex));
    } finally {
      setSaving(false);
    }
  }

  async function handlePreflight(profile: BrowserProfileView) {
    setErr("");
    setNotice("");
    setCardBusy(profile.id, "preflight");
    try {
      const res = await api.preflightProfile(profile.id);
      if (res.gate) {
        setLocalGates((prev) => ({ ...prev, [profile.id]: res.gate }));
        if (res.gate.allowed) {
          setLaunchErrors((prev) => {
            if (!(profile.id in prev)) return prev;
            const next = { ...prev };
            delete next[profile.id];
            return next;
          });
          const cc = res.gate.probe.country ? ` · ${res.gate.probe.country}` : "";
          const ms = res.gate.probe.latency_ms ? ` · ${res.gate.probe.latency_ms} ms` : "";
          setNotice(`环境「${profile.name}」预检通过${cc}${ms}`);
        } else {
          setErr(
            `环境「${profile.name}」预检拦截：${res.gate.reason || res.gate.probe.error || "出口策略未通过"}`,
          );
        }
      }
      await fetchAll({ silent: true });
    } catch (ex) {
      if (ex instanceof ApiError && isExitGateResult(ex.data.gate)) {
        setLocalGates((prev) => ({ ...prev, [profile.id]: ex.data.gate as ExitGateResult }));
      }
      setErr(ex instanceof Error ? ex.message : String(ex));
    } finally {
      setCardBusy(profile.id, "");
    }
  }

  async function handlePreflightAll() {
    setPreflightAllBusy(true);
    setErr("");
    setNotice("");
    let ok = 0;
    let fail = 0;
    try {
      for (const profile of profiles) {
        setCardBusy(profile.id, "preflight");
        try {
          const res = await api.preflightProfile(profile.id);
          if (res.gate) {
            setLocalGates((prev) => ({ ...prev, [profile.id]: res.gate }));
            if (res.gate.allowed) ok += 1;
            else fail += 1;
          }
        } catch (ex) {
          fail += 1;
          if (ex instanceof ApiError && isExitGateResult(ex.data.gate)) {
            setLocalGates((prev) => ({ ...prev, [profile.id]: ex.data.gate as ExitGateResult }));
          }
        } finally {
          setCardBusy(profile.id, "");
        }
      }
      setNotice(`全部预检完成：通过 ${ok}，拦截 ${fail}`);
      await fetchAll({ silent: true });
    } finally {
      setPreflightAllBusy(false);
    }
  }

  async function handleLaunch(profile: BrowserProfileView) {
    setErr("");
    setNotice("");
    setCardBusy(profile.id, "launch");
    try {
      const res = await api.launchProfile(profile.id);
      if (res.gate) {
        setLocalGates((prev) => ({ ...prev, [profile.id]: res.gate! }));
      }
      const pidLabel = res.runtime?.pid ? `（PID ${res.runtime.pid}）` : "";
      setLaunchErrors((prev) => {
        if (!(profile.id in prev)) return prev;
        const next = { ...prev };
        delete next[profile.id];
        return next;
      });
      setReasonId((cur) => (cur === profile.id ? "" : cur));
      setNotice(`已启动环境「${profile.name}」${pidLabel}`);
      await fetchAll({ silent: true });
    } catch (ex) {
      if (ex instanceof ApiError && isExitGateResult(ex.data.gate)) {
        setLocalGates((prev) => ({ ...prev, [profile.id]: ex.data.gate as ExitGateResult }));
      }
      const message = ex instanceof Error ? ex.message : String(ex);
      setLaunchErrors((prev) => ({ ...prev, [profile.id]: message }));
      lockSelection(profile.id, true);
      setErr(`启动「${profile.name}」被拒绝：${message}`);
    } finally {
      setCardBusy(profile.id, "");
    }
  }

  async function handleStop(profile: BrowserProfileView) {
    setErr("");
    setNotice("");
    setCardBusy(profile.id, "stop");
    try {
      await api.stopProfile(profile.id);
      setNotice(`已停止环境「${profile.name}」`);
      await fetchAll({ silent: true });
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : String(ex));
    } finally {
      setCardBusy(profile.id, "");
    }
  }

  async function handleCopyProxyURL(profile: BrowserProfileView) {
    setErr("");
    setNotice("");
    setCardBusy(profile.id, "copy");
    try {
      const res = await api.profileProxyURL(profile.id);
      const url = res.proxy_url || res.http_proxy_url || "";
      if (!url) {
        throw new Error("未获取到代理地址");
      }
      await navigator.clipboard.writeText(url);
      setCopiedId(profile.id);
      setNotice(`已复制环境「${profile.name}」的认证代理地址到剪贴板`);
      window.setTimeout(() => {
        setCopiedId((cur) => (cur === profile.id ? "" : cur));
      }, 2200);
    } catch (ex) {
      setErr(`复制代理地址失败：${ex instanceof Error ? ex.message : String(ex)}`);
    } finally {
      setCardBusy(profile.id, "");
    }
  }

  function confirmAnchorPayload(profile: BrowserProfileView): { anchor?: ExitAnchor } {
    const cb = profile.circuit_break;
    const mode = (profile.exit_policy?.anchor_mode ?? "").toLowerCase();
    if (mode === "static" && cb?.observed_exit) {
      return { anchor: cb.observed_exit };
    }
    return {};
  }

  async function handleConfirmExecute() {
    if (!confirmAction) return;
    const { kind, profile } = confirmAction;
    setConfirmBusy(true);
    setErr("");
    setNotice("");
    try {
      if (kind === "confirmAnchor") {
        setCardBusy(profile.id, "confirmAnchor");
        const res = await api.confirmProfileAnchor(profile.id, confirmAnchorPayload(profile));
        if (res.reload_error) {
          setNotice(
            `已解除「${profile.name}」的出口熔断，但核心重载失败：${res.reload_error}`,
          );
        } else {
          setNotice(`已解除「${profile.name}」的出口熔断并解锁桥接`);
        }
      } else if (kind === "reset") {
        await api.resetProfile(profile.id);
        setLocalGates((prev) => {
          if (!(profile.id in prev)) return prev;
          const next = { ...prev };
          delete next[profile.id];
          return next;
        });
        setNotice(`已重置环境「${profile.name}」的浏览器数据目录`);
      } else {
        await api.deleteProfile(profile.id);
        setLocalGates((prev) => {
          const next = { ...prev };
          delete next[profile.id];
          return next;
        });
        setNotice(`已删除环境「${profile.name}」`);
      }
      setConfirmAction(null);
      await fetchAll({ silent: true });
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : String(ex));
      setConfirmAction(null);
    } finally {
      if (kind === "confirmAnchor") {
        setCardBusy(profile.id, "");
      }
      setConfirmBusy(false);
    }
  }

  const selectedProfile = profiles.find((p) => p.id === (reasonId || selectedId));
  const selectedGate = selectedProfile
    ? localGates[selectedProfile.id] ?? selectedProfile.last_gate
    : undefined;
  const selectedBlock = selectedProfile
    ? profileStartBlock(
        selectedProfile,
        selectedGate,
        coreAlive,
        launchErrors[selectedProfile.id],
      )
    : null;
  const showBlockedPanel = !!selectedProfile && !!selectedBlock && reasonId === selectedProfile.id;

  useEffect(() => {
    if (!loaded || profiles.length === 0) return;
    if (selectionLockedRef.current) {
      if (selectedId && !profiles.some((p) => p.id === selectedId)) {
        selectionLockedRef.current = false;
        setSelectedId("");
        setReasonId("");
      }
      return;
    }
    if (selectedId && profiles.some((p) => p.id === selectedId)) {
      selectionLockedRef.current = true;
      return;
    }
    const circuit = profiles.find((p) => p.circuit_break?.active);
    const blocked = profiles.find((p) =>
      profileStartBlock(
        p,
        localGates[p.id] ?? p.last_gate,
        coreAlive,
        launchErrors[p.id],
      ),
    );
    const pick = circuit ?? blocked ?? profiles[0];
    selectionLockedRef.current = true;
    setSelectedId(pick.id);
    if (
      profileStartBlock(
        pick,
        localGates[pick.id] ?? pick.last_gate,
        coreAlive,
        launchErrors[pick.id],
      )
    ) {
      setReasonId(pick.id);
    }
  }, [loaded, profiles, selectedId, localGates, coreAlive, launchErrors]);

  useEffect(() => {
    if (!reasonId || !showBlockedPanel) return;
    document.getElementById(`profile-block-${reasonId}`)?.scrollIntoView({
      behavior: "smooth",
      block: "nearest",
    });
  }, [reasonId, showBlockedPanel]);

  return (
    <div>
      <StitchLayout
        icon="workspaces"
        title="环境"
        subtitle="隔离浏览器环境与出口绑定管理"
        actions={
          <>
            <button
              type="button"
              disabled={preflightAllBusy || profiles.length === 0}
              onClick={() => void handlePreflightAll()}
              className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-label-md text-label-md text-on-surface transition-colors hover:bg-surface-container disabled:opacity-50"
            >
              {preflightAllBusy ? "预检中…" : "全部预检"}
            </button>
            <button
              type="button"
              onClick={openCreateModal}
              className="inline-flex items-center gap-1.5 rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary transition-colors hover:bg-primary"
            >
              <span className="material-symbols-outlined text-[16px]">add</span>
              <span>新建环境</span>
            </button>
          </>
        }
      >
        {/* Status / Error / Notice Banners */}
        {err && (
          <div className="mb-4 flex items-start justify-between gap-3 rounded-xl border border-danger/40 bg-danger/10 px-3.5 py-2.5 font-body-sm text-body-sm text-danger">
            <span className="break-words">{err}</span>
            <button
              type="button"
              aria-label="关闭错误提示"
              onClick={() => setErr("")}
              className="shrink-0 rounded p-0.5 opacity-80 hover:opacity-100"
            >
              <span className="material-symbols-outlined text-[16px]">close</span>
            </button>
          </div>
        )}

        {notice && (
          <div className="mb-4 flex items-start justify-between gap-3 rounded-xl border border-secondary/30 bg-secondary-container/30 px-3.5 py-2.5 font-body-sm text-body-sm text-secondary">
            <span className="break-words">{notice}</span>
            <button
              type="button"
              aria-label="关闭通知"
              onClick={() => setNotice("")}
              className="shrink-0 rounded p-0.5 opacity-80 hover:opacity-100"
            >
              <span className="material-symbols-outlined text-[16px]">close</span>
            </button>
          </div>
        )}

        {coreAlive === false && (
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-amber-400/40 bg-amber-500/10 px-3.5 py-2.5 font-body-sm text-body-sm text-amber-700 dark:text-amber-300">
            <div className="flex items-center gap-2">
              <span className="material-symbols-outlined text-[18px]">warning</span>
              <span>代理核心当前未运行，预检与启动隔离浏览器前请先启动 Mihomo 核心。</span>
            </div>
            <Link
              to="/overview"
              className="shrink-0 font-label-md text-label-md underline hover:opacity-80"
            >
              前往概览启动 →
            </Link>
          </div>
        )}

        {/* Detected Local Browsers Indicator Strip — kind only, never a local path */}
        <section
          aria-label="已检测到的本地浏览器"
          className="mb-6 flex items-center gap-2 rounded-xl border border-outline-variant bg-surface-container-lowest px-4 py-3"
        >
          <span
            className={[
              "material-symbols-outlined text-[18px]",
              loaded && browsers.length > 0 ? "text-secondary" : "text-outline",
            ].join(" ")}
          >
            {loaded && browsers.length > 0 ? "verified" : "web"}
          </span>
          <p className="font-label-md text-label-md text-on-surface">
            {detectedKernelLabel(loaded, browsers)}
          </p>
        </section>

        {/* Profile table + cards */}
        {!loaded ? (
          <p className="py-6 font-body-sm text-body-sm text-on-surface-variant">加载环境列表…</p>
        ) : profiles.length === 0 ? (
          <section className="rounded-xl border border-dashed border-outline-variant bg-surface-container-lowest p-8 text-center">
            <div className="mx-auto mb-3 flex h-10 w-10 items-center justify-center rounded-xl bg-surface-container text-on-surface-variant">
              <span className="material-symbols-outlined text-[22px]">workspaces</span>
            </div>
            <h2 className="font-title-lg text-title-lg text-on-surface">还没有隔离浏览器环境</h2>
            <p className="mx-auto mt-1.5 max-w-md font-body-sm text-body-sm text-on-surface-variant">
              创建环境后，proxyctl 会为其分配独立的 127.0.0.1 认证端口与隔离 Chrome/Edge 数据目录，启动前自动通过出口门禁校验真实出口 IP 与国家。
            </p>
            <div className="mt-5 flex flex-wrap items-center justify-center gap-2.5">
              <button
                type="button"
                onClick={openCreateModal}
                className="inline-flex items-center gap-1.5 rounded-lg bg-primary-container px-3.5 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary"
              >
                <span className="material-symbols-outlined text-[16px]">add</span>
                <span>新建第一个环境</span>
              </button>
              {chains.length === 0 && (
                <Link
                  to="/routes"
                  className="inline-flex items-center gap-1 rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md text-on-surface-variant hover:bg-surface-container"
                >
                  <span>先去链路页创建链路</span>
                  <span className="material-symbols-outlined text-[15px]">arrow_forward</span>
                </Link>
              )}
            </div>
          </section>
        ) : (
          <>
          <div className="mb-4 overflow-x-auto rounded-xl border border-outline-variant">
            <div className="flex items-center justify-between gap-2 border-b border-outline-variant bg-surface-container-low px-3 py-2">
              <h2 className="font-label-md text-label-md text-on-surface">隔离浏览器环境列表</h2>
              <span className="font-label-sm text-label-sm text-on-surface-variant">
                共 {profiles.length} 个环境
              </span>
            </div>
            <table className="w-full min-w-[52rem] text-left font-body-sm text-body-sm">
              <thead className="border-b border-outline-variant bg-surface-container-low font-label-md text-label-md text-on-surface-variant">
                <tr>
                  <th className="px-3 py-2">环境名称</th>
                  <th className="px-3 py-2">绑定链路</th>
                  <th className="px-3 py-2">出口预检结果</th>
                  <th className="px-3 py-2">浏览器运行状态</th>
                  <th className="px-3 py-2 text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-outline-variant">
                {profiles.map((profile) => {
                  const gate = localGates[profile.id] ?? profile.last_gate;
                  const running = !!profile.runtime?.running;
                  const broken = !!profile.circuit_break?.active;
                  const busy = busyById[profile.id] ?? "";
                  const block = profileStartBlock(
                    profile,
                    gate,
                    coreAlive,
                    launchErrors[profile.id],
                  );
                  return (
                    <tr
                      key={profile.id}
                      className={[
                        "cursor-pointer hover:bg-surface-container-low/80",
                        selectedId === profile.id || reasonId === profile.id
                          ? broken
                            ? "bg-danger/5"
                            : "bg-surface-container-low"
                          : "",
                      ].join(" ")}
                      onClick={() => {
                        lockSelection(profile.id, !!block);
                        document.getElementById(`profile-detail-${profile.id}`)?.scrollIntoView({
                          behavior: "smooth",
                          block: "nearest",
                        });
                      }}
                    >
                      <td className="px-3 py-2 font-medium">{profile.name}</td>
                      <td className="px-3 py-2">{profile.chain_name || profile.chain_id || "—"}</td>
                      <td className="px-3 py-2">
                        <StatusBadge {...preflightBadge(profile, gate, broken)} />
                      </td>
                      <td className="px-3 py-2">
                        <StatusBadge {...runtimeBadge(running, broken, !!block)} />
                      </td>
                      <td className="px-3 py-2">
                        <div
                          className="flex flex-wrap items-center justify-end gap-1"
                          onClick={(e) => e.stopPropagation()}
                        >
                          <button
                            type="button"
                            disabled={!!busy}
                            onClick={() => void handlePreflight(profile)}
                            className={rowActionClass}
                          >
                            {busy === "preflight" ? "预检中…" : "预检"}
                          </button>
                          {running ? (
                            <button
                              type="button"
                              disabled={!!busy}
                              onClick={() => void handleStop(profile)}
                              className={rowActionClass}
                            >
                              {busy === "stop" ? "停止中…" : "停止"}
                            </button>
                          ) : !broken ? (
                            <button
                              type="button"
                              disabled={!!busy}
                              onClick={() => void handleLaunch(profile)}
                              className={rowActionClass}
                            >
                              {busy === "launch" ? "启动中…" : "启动"}
                            </button>
                          ) : null}
                          {block && (
                            <button
                              type="button"
                              disabled={!!busy}
                              onClick={() => {
                                lockSelection(profile.id, true);
                              }}
                              className={rowActionClass}
                            >
                              查看原因
                            </button>
                          )}
                          {!broken && (
                            <button
                              type="button"
                              disabled={!!busy || running}
                              title={
                                running
                                  ? "请先停止运行中的浏览器，再重置用户数据目录"
                                  : "清空该环境的浏览器 Cookie 与缓存"
                              }
                              onClick={() => setConfirmAction({ kind: "reset", profile })}
                              className={rowActionClass}
                            >
                              重置
                            </button>
                          )}
                          {broken && (
                            <button
                              type="button"
                              disabled={!!busy}
                              onClick={() => setConfirmAction({ kind: "delete", profile })}
                              className={`${rowActionClass} text-danger hover:text-danger`}
                            >
                              删除
                            </button>
                          )}
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          {profiles
            .filter((p) => p.circuit_break?.active && p.id !== selectedProfile?.id)
            .map((profile) => {
              const gate = localGates[profile.id] ?? profile.last_gate;
              const block = profileStartBlock(
                profile,
                gate,
                coreAlive,
                launchErrors[profile.id],
              );
              if (!block) return null;
              return (
                <ProfileBlockedPanel
                  key={`break-${profile.id}`}
                  profile={profile}
                  block={block}
                  busy={!!busyById[profile.id]}
                  onPreflight={() => void handlePreflight(profile)}
                  onConfirmAnchor={() =>
                    setConfirmAction({ kind: "confirmAnchor", profile })
                  }
                />
              );
            })}
          {selectedProfile ? (
            <div id={`profile-detail-${selectedProfile.id}`}>
              {showBlockedPanel && selectedBlock ? (
                <ProfileBlockedPanel
                  profile={selectedProfile}
                  block={selectedBlock}
                  busy={!!busyById[selectedProfile.id]}
                  onPreflight={() => void handlePreflight(selectedProfile)}
                  onConfirmAnchor={() =>
                    setConfirmAction({ kind: "confirmAnchor", profile: selectedProfile })
                  }
                />
              ) : null}
              <ProfileSelectedPanel
                profile={selectedProfile}
                gate={localGates[selectedProfile.id] ?? selectedProfile.last_gate}
                busyAction={busyById[selectedProfile.id] ?? ""}
                copied={copiedId === selectedProfile.id}
                blocked={showBlockedPanel}
                onPreflight={() => void handlePreflight(selectedProfile)}
                onLaunch={() => void handleLaunch(selectedProfile)}
                onStop={() => void handleStop(selectedProfile)}
                onCopyProxyURL={() => void handleCopyProxyURL(selectedProfile)}
                onEdit={() => openEditModal(selectedProfile)}
                onReset={() => setConfirmAction({ kind: "reset", profile: selectedProfile })}
                onDelete={() => setConfirmAction({ kind: "delete", profile: selectedProfile })}
                onAudit={() => setAuditProfile(selectedProfile)}
                onConfirmAnchor={() =>
                  setConfirmAction({ kind: "confirmAnchor", profile: selectedProfile })
                }
              />
            </div>
          ) : null}
          </>
        )}

        <ProfileImpactNotes />
        <p className="mb-2 font-body-sm text-body-sm text-on-surface-variant">
          状态说明：若环境列表为空可点击右上角「+ 新建环境」初始化；预检加载中将自动锁定启动操作；若链路异常或预检失败，可通过「前往链路修复」或「重新预检」恢复。
        </p>
      </StitchLayout>

      {/* Create / Edit Modal */}
      <ProfileFormModal
        open={modalOpen}
        editing={editingProfile}
        form={form}
        chains={chains}
        error={formErr}
        saving={saving}
        onChange={setForm}
        onSubmit={(e) => void handleSaveModal(e)}
        onClose={closeModal}
      />

      {/* Reset / Delete Confirm Modal */}
      <ConfirmDialog
        action={confirmAction}
        busy={confirmBusy}
        onCancel={() => !confirmBusy && setConfirmAction(null)}
        onConfirm={() => void handleConfirmExecute()}
      />

      <ProfileAuditDrawer
        open={!!auditProfile}
        profile={auditProfile}
        gate={
          auditProfile
            ? localGates[auditProfile.id] ?? auditProfile.last_gate
            : undefined
        }
        onClose={() => setAuditProfile(null)}
      />
    </div>
  );
}

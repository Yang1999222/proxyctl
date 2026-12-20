import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  api,
  type ChainView,
  type DiagnosticsPrefs,
  type NodeRow,
  type ResidentialSlotsResponse,
  type Status,
} from "../api";
import {
  buildFullYamlPreview,
  buildNodeIndex,
  buildRuleRows,
  chainToDraft,
  classifyChainHealth,
  createEmptyDraft,
  DEFAULT_MIXED_PORT,
  draftToRouteHops,
  filterEntryCandidates,
  isFailedChainHealth,
  pickAutoResidentialDraft,
  runningAppliedRouteLabel,
  type ChainDraft,
  type EntryFilterState,
  type EntryMode,
  type NodeDelayMap,
  type RuleRowView,
} from "../lib/chainBuilder";
import { chunkNodeIds, DEFAULT_DELAY_BATCH_CONCURRENCY } from "../lib/delayBatch";
import { ChainRulesModal } from "../components/chain-builder/ChainRulesModal";
import { ChainSwitchModal } from "../components/chain-builder/ChainSwitchModal";
import {
  NodePickerModal,
  type NodePickerMode,
} from "../components/chain-builder/NodePickerModal";
import { YamlPreviewModal } from "../components/chain-builder/YamlPreviewModal";
import { useAdvanced } from "../lib/advanced";
import { formatAppliedAt } from "../lib/format";
import { regionForNodeName } from "../lib/region";
import { Link } from "react-router-dom";

const DEFAULT_FILTER: EntryFilterState = {
  maxDelayMs: 200,
  regions: [],
  onlyAlive: false,
  onlyUnlocked: false,
  strategy: "url-test",
  sourceId: "",
};

const REGION_CHIPS = ["HK", "JP", "SG", "US", "TW"] as const;

function emptyNamedDraft(nodes: NodeRow[], defaultSourceId: string, dirty: boolean): ChainDraft {
  return {
    ...createEmptyDraft(nodes, defaultSourceId),
    name: "未命名链路",
    entryMode: "single",
    entryNodeId: "",
    entrySourceId: "",
    dirty,
  };
}

function delayLabel(delays: NodeDelayMap, nodeId: string): string {
  const d = delays[nodeId];
  if (d?.ok && typeof d.delay_ms === "number") return `${d.delay_ms} ms`;
  if (d?.ok === false) return "超时";
  return "未测";
}

export function RoutesPage() {
  const { enabled: advanced, loaded: advancedLoaded } = useAdvanced();
  const [chains, setChains] = useState<ChainView[]>([]);
  const [activeChainId, setActiveChainId] = useState("");
  const [selectedChainId, setSelectedChainId] = useState("");
  const [status, setStatus] = useState<Status | null>(null);
  const [nodes, setNodes] = useState<NodeRow[]>([]);
  const [diagnostics, setDiagnostics] = useState<DiagnosticsPrefs | null>(null);
  const [residential, setResidential] = useState<ResidentialSlotsResponse | null>(null);

  const [draft, setDraft] = useState<ChainDraft>(() => emptyNamedDraft([], "", false));
  const initializedRef = useRef(false);

  const [filter, setFilter] = useState<EntryFilterState>(DEFAULT_FILTER);
  const [delays, setDelays] = useState<NodeDelayMap>({});
  const [chainDelays, setChainDelays] = useState<NodeDelayMap>({});
  const [pickerMode, setPickerMode] = useState<NodePickerMode | null>(null);
  const [yamlOpen, setYamlOpen] = useState(false);
  const [switchOpen, setSwitchOpen] = useState(false);
  const [rulesOpen, setRulesOpen] = useState(false);
  const [editingName, setEditingName] = useState(false);
  const [nameInput, setNameInput] = useState("");

  const [applyBusy, setApplyBusy] = useState(false);
  const [saveBusy, setSaveBusy] = useState(false);
  const [probeBusy, setProbeBusy] = useState(false);
  const [dnsBusy, setDnsBusy] = useState(false);
  const [rulesBusy, setRulesBusy] = useState(false);

  const [err, setErr] = useState("");
  const [notice, setNotice] = useState("");

  const defaultSourceId = useMemo(() => nodes[0]?.source_id ?? "", [nodes]);
  const nodeIndex = useMemo(() => buildNodeIndex(nodes), [nodes]);
  const handleClosePicker = useCallback(() => setPickerMode(null), []);
  const handleCloseYaml = useCallback(() => setYamlOpen(false), []);
  const handleCloseSwitch = useCallback(() => setSwitchOpen(false), []);
  const handleCloseRules = useCallback(() => setRulesOpen(false), []);

  const load = useCallback(async (selectChainIdAfter?: string) => {
    setErr("");
    const [chRes, stRes, ndRes, diagRes, resSlots] = await Promise.allSettled([
      api.chains(),
      api.status(),
      api.nodes(),
      api.diagnostics(),
      advanced
        ? api.residentialSlots()
        : Promise.resolve(null as ResidentialSlotsResponse | null),
    ]);

    const nextChains =
      chRes.status === "fulfilled" && Array.isArray(chRes.value?.chains)
        ? chRes.value.chains
        : [];
    const nextActiveId =
      chRes.status === "fulfilled" && typeof chRes.value?.active_chain_id === "string"
        ? chRes.value.active_chain_id
        : "";
    const nextStatus =
      stRes.status === "fulfilled" &&
      stRes.value &&
      typeof stRes.value === "object" &&
      "core" in stRes.value
        ? stRes.value
        : null;
    const nextNodes =
      ndRes.status === "fulfilled" && Array.isArray(ndRes.value) ? ndRes.value : [];
    const nextDiag =
      diagRes.status === "fulfilled" && diagRes.value && typeof diagRes.value === "object"
        ? diagRes.value
        : (nextStatus?.diagnostics ?? null);
    const nextRes =
      advanced &&
      resSlots.status === "fulfilled" &&
      resSlots.value &&
      Array.isArray(resSlots.value.slots)
        ? resSlots.value
        : null;

    if (chRes.status === "rejected" && ndRes.status === "rejected") {
      const reason = chRes.reason instanceof Error ? chRes.reason.message : String(chRes.reason);
      setErr(reason);
    }

    setChains(nextChains);
    setActiveChainId(nextActiveId);
    setStatus(nextStatus);
    setNodes(nextNodes);
    setDiagnostics(nextDiag);
    setResidential(nextRes);

    const fallbackSource = nextNodes[0]?.source_id ?? "";
    if (!initializedRef.current || selectChainIdAfter) {
      initializedRef.current = true;
      const targetId = selectChainIdAfter || nextActiveId;
      const chosen =
        nextChains.find((c) => c.id === targetId) ??
        nextChains.find((c) => c.active) ??
        nextChains[0];
      if (chosen) {
        setSelectedChainId(chosen.id);
        setDraft(chainToDraft(chosen, nextNodes, fallbackSource));
      } else {
        setSelectedChainId("");
        setDraft(emptyNamedDraft(nextNodes, fallbackSource, false));
      }
    }
  }, [advanced]);

  useEffect(() => {
    if (!advancedLoaded) return;
    void load();
  }, [load, advancedLoaded]);

  useEffect(() => {
    setNameInput(draft.name);
    setEditingName(false);
  }, [draft.id, draft.name]);

  const effectiveFilter = useMemo<EntryFilterState>(
    () => ({
      ...filter,
      sourceId: draft.entrySourceId,
      strategy: draft.entryStrategy,
    }),
    [filter, draft.entrySourceId, draft.entryStrategy],
  );

  const filteredEntryCandidates = useMemo(
    () => filterEntryCandidates(nodes, delays, effectiveFilter),
    [nodes, delays, effectiveFilter],
  );

  const landingReady =
    !!draft.landingNodeId.trim() && nodes.some((r) => r.node.id === draft.landingNodeId);

  const ruleRows = useMemo(
    () => buildRuleRows(diagnostics, draft.name, landingReady),
    [diagnostics, draft.name, landingReady],
  );

  const fullYaml = useMemo(
    () =>
      buildFullYamlPreview(
        draft,
        nodes,
        filteredEntryCandidates,
        diagnostics,
        status,
        advanced,
      ),
    [draft, nodes, filteredEntryCandidates, diagnostics, status, advanced],
  );

  const selectedChain = useMemo(
    () => chains.find((c) => c.id === selectedChainId),
    [chains, selectedChainId],
  );

  const isApplied =
    !draft.dirty &&
    !!selectedChain &&
    (selectedChain.id === activeChainId || selectedChain.active) &&
    selectedChain.route_matching;
  const isNewDraft = !selectedChainId && (draft.dirty || !selectedChain);
  const lastAppliedLabel = formatAppliedAt(status?.applied_at);
  const dnsProtectionOn = (diagnostics?.dns_policy ?? "off") !== "off";

  function handleSelectChain(chain: ChainView) {
    setErr("");
    setNotice("");
    setSelectedChainId(chain.id);
    setDraft(chainToDraft(chain, nodes, defaultSourceId));
  }

  function handleNewChain() {
    setErr("");
    setNotice("");
    setSelectedChainId("");
    setDraft(emptyNamedDraft(nodes, defaultSourceId, true));
  }

  function handleRepairChain(chain: ChainView) {
    setErr("");
    setNotice("");
    setSelectedChainId(chain.id);
    setDraft(chainToDraft(chain, nodes, defaultSourceId));
    setPickerMode("landing");
  }

  async function handleDeleteChain(chain: ChainView) {
    setErr("");
    setNotice("");
    try {
      await api.deleteChain(chain.id);
      setNotice(`已删除链路「${chain.name}」`);
      if (chain.id === selectedChainId) {
        initializedRef.current = false;
      }
      await load();
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    }
  }

  function handleAutoGenerate() {
    setErr("");
    setNotice("");
    if (!advanced) return;
    const generated = pickAutoResidentialDraft(nodes, delays, residential);
    if (!generated) {
      setErr("暂无可用节点，请先在「来源」页导入订阅后再一键生成住宅链");
      return;
    }
    setSelectedChainId("");
    setDraft(generated);
    setNotice("已自动匹配入口与落地节点，点击「应用配置」保存并生效");
  }

  function commitName() {
    const trimmed = nameInput.trim();
    if (trimmed && trimmed !== draft.name) {
      setDraft((prev) => ({ ...prev, name: trimmed, dirty: true }));
    } else {
      setNameInput(draft.name);
    }
    setEditingName(false);
  }

  async function persistDraft(applyAfter: boolean) {
    setErr("");
    setNotice("");
    const chainName = draft.name.trim();
    if (!chainName) {
      setErr("请填写链路名称");
      return;
    }
    if (!draft.landingNodeId.trim()) {
      setErr("请先选择固定落地节点");
      setPickerMode("landing");
      return;
    }

    const hops = draftToRouteHops(draft);
    if (hops.length === 0) {
      setErr("链路至少需要 1 个有效节点");
      return;
    }

    if (applyAfter) setApplyBusy(true);
    else setSaveBusy(true);
    try {
      await api.upsertChainHops(chainName, hops);
      const refreshed = await api.chains();
      const refreshedChains = Array.isArray(refreshed?.chains) ? refreshed.chains : [];
      const saved =
        refreshedChains.find((c) => c.name === chainName) ??
        refreshedChains.find((c) => c.id === draft.id);
      if (saved) {
        setSelectedChainId(saved.id);
      }
      if (applyAfter) {
        if (saved) {
          await api.activateChain(saved.id);
        }
        await api.apply();
        await load(saved?.id);
        setNotice(`链路「${chainName}」已保存并应用`);
        if (saved && status?.core.controller_alive) {
          void api
            .chainDelay(saved.id)
            .then((res) => {
              setChainDelays((prev) => ({
                ...prev,
                [saved.id]: {
                  ok: res.ok ?? (typeof res.delay_ms === "number" && res.delay_ms > 0),
                  delay_ms: res.delay_ms,
                  error: res.error,
                },
              }));
            })
            .catch(() => {
              /* non-fatal background probe */
            });
        }
      } else {
        await load(saved?.id);
        setNotice(`链路「${chainName}」草稿已保存`);
      }
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setApplyBusy(false);
      setSaveBusy(false);
    }
  }

  function handleChangeEntryMode(mode: EntryMode) {
    setDraft((prev) => {
      if (prev.entryMode === mode) return prev;
      let nextEntryNodeId = prev.entryNodeId;
      let nextSourceId = prev.entrySourceId;
      if (mode === "single" && !nextEntryNodeId) {
        const candidate =
          filteredEntryCandidates.find((r) => r.node.id !== prev.landingNodeId) ??
          nodes.find((r) => r.node.id !== prev.landingNodeId);
        if (candidate) nextEntryNodeId = candidate.node.id;
      }
      if (mode === "group" && !nextSourceId) {
        nextSourceId = defaultSourceId;
      }
      return {
        ...prev,
        entryMode: mode,
        entryNodeId: nextEntryNodeId,
        entrySourceId: nextSourceId,
        dirty: true,
      };
    });
  }

  function handleRemoveEntryHop() {
    setDraft((prev) => ({
      ...prev,
      entryMode: "single",
      entryNodeId: "",
      entrySourceId: "",
      dirty: true,
    }));
  }

  function handleAddEntryHop() {
    if (defaultSourceId) {
      setDraft((prev) => ({
        ...prev,
        entryMode: "group",
        entrySourceId: defaultSourceId,
        dirty: true,
      }));
    } else {
      setPickerMode("entry-single");
    }
  }

  async function handleProbeEntry() {
    setErr("");
    const targetIds =
      draft.entryMode === "single" && draft.entryNodeId.trim()
        ? [draft.entryNodeId.trim()]
        : (filteredEntryCandidates.length > 0
            ? filteredEntryCandidates
            : nodes.filter(
                (r) => !draft.entrySourceId || r.source_id === draft.entrySourceId,
              )
          ).map((r) => r.node.id);

    const uniqueIds = [...new Set(targetIds)];
    if (uniqueIds.length === 0) {
      setNotice("暂无可测活的入口候选节点");
      return;
    }

    setProbeBusy(true);
    try {
      const next: NodeDelayMap = {};
      for (const chunk of chunkNodeIds(uniqueIds)) {
        const res = await api.nodesDelayBatch(chunk, DEFAULT_DELAY_BATCH_CONCURRENCY);
        for (const row of res.results) {
          if (!row.node_id) continue;
          next[row.node_id] = {
            ok: row.ok ?? (typeof row.delay_ms === "number" && row.delay_ms > 0),
            delay_ms: row.delay_ms,
            error: row.error,
          };
        }
      }
      setDelays((prev) => ({ ...prev, ...next }));
      setNotice(`已完成 ${uniqueIds.length} 个入口节点测速`);
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setProbeBusy(false);
    }
  }

  function handleChangeStrategy(strategy: "url-test" | "fallback") {
    setDraft((prev) => {
      if (prev.entryMode === "group" && prev.entryStrategy === strategy) return prev;
      return {
        ...prev,
        entryMode: "group",
        entrySourceId: prev.entrySourceId || defaultSourceId,
        entryStrategy: strategy,
        dirty: true,
      };
    });
  }

  function handleChangeStrategyMode(mode: "single" | "url-test" | "fallback") {
    if (mode === "single") {
      handleChangeEntryMode("single");
      return;
    }
    handleChangeStrategy(mode);
  }

  async function handleToggleDnsProtection(next: boolean) {
    setErr("");
    setDnsBusy(true);
    try {
      const res = await api.applyRulesFast({
        dns_policy: next ? "cloudflare" : "off",
        apply: true,
      });
      setDiagnostics(res.diagnostics);
      setNotice(next ? "已开启防 DNS 泄露（1.1.1.1）" : "已关闭远端 DNS 策略");
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setDnsBusy(false);
    }
  }

  async function handleAddRule(domain: string, target: "fixed" | "reject") {
    setErr("");
    setRulesBusy(true);
    try {
      const cleaned = domain.trim().toLowerCase().replace(/^\*\./, "");
      const curRoute = diagnostics?.route_domains ?? [];
      const nextRoute =
        target === "fixed"
          ? [...new Set([...curRoute, cleaned])]
          : curRoute.filter((d) => d.toLowerCase() !== cleaned);
      const res = await api.applyRulesFast({
        route_domains: nextRoute,
        apply: true,
      });
      setDiagnostics(res.diagnostics);
      setNotice(
        target === "fixed"
          ? `已添加分流规则 ${cleaned} → 固定落地`
          : `已将 ${cleaned} 保持为未匹配，兜底 MATCH,REJECT`,
      );
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setRulesBusy(false);
    }
  }

  async function handleDeleteRule(row: RuleRowView) {
    if (!row.domain) return;
    setErr("");
    setRulesBusy(true);
    try {
      const target = row.domain.toLowerCase();
      const nextRoute = (diagnostics?.route_domains ?? []).filter(
        (d) => d.toLowerCase() !== target,
      );
      const res = await api.applyRulesFast({
        route_domains: nextRoute,
        apply: true,
      });
      setDiagnostics(res.diagnostics);
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setRulesBusy(false);
    }
  }

  const listenPort = status?.port && status.port > 0 ? status.port : DEFAULT_MIXED_PORT;
  const runningChain = chains.find((c) => c.id === activeChainId || c.active);
  // Current run is the last applied runtime route. Named chains are optional:
  // Nodes-page 使用 applies hops without leaving an active_chain_id.
  const runningName = runningAppliedRouteLabel(status?.applied_hops, runningChain?.name);
  const runningPill = runningName
    ? `当前运行：${runningName}（已应用）`
    : "当前运行：无链路（MATCH,REJECT）";
  const selectedHealth = selectedChain
    ? classifyChainHealth(
        selectedChain,
        nodes,
        activeChainId,
        !!status?.core.controller_alive,
        nodeIndex,
        chainDelays[selectedChain.id]?.ok === false,
      )
    : null;
  const selectedFailed = !!selectedHealth && isFailedChainHealth(selectedHealth.status);
  const statusChip = applyBusy
    ? "应用中"
    : isNewDraft
      ? "草稿"
      : draft.dirty
        ? "待应用"
        : isApplied
          ? "已应用"
          : selectedFailed || !landingReady
            ? "失败"
            : "已保存";
  const canvasStatus = applyBusy
    ? "状态：应用中"
    : isNewDraft
      ? "状态：草稿"
      : draft.dirty
        ? "状态：待应用"
        : isApplied
          ? "状态：已应用（与当前运行一致）"
          : !landingReady
            ? "状态：失败（固定落地不可用，MATCH,REJECT）"
            : "状态：已保存";

  const entryNode = nodes.find((r) => r.node.id === draft.entryNodeId);
  const landingNode = nodes.find((r) => r.node.id === draft.landingNodeId);
  const landingMissing = !!draft.landingNodeId.trim() && !landingNode;
  const hasEntryHop =
    (draft.entryMode === "group" && !!draft.entrySourceId.trim()) ||
    (draft.entryMode === "single" && !!draft.entryNodeId.trim());
  const entrySourceName =
    nodeIndex.sourceDisplayNames.get(draft.entrySourceId) ?? draft.entrySourceId;
  const entryDetail = !hasEntryHop
    ? "选择用于中转的节点"
    : draft.entryMode === "group"
      ? `${entrySourceName || "入口组"} · ${draft.entryStrategy}`
      : `${entryNode?.node.name ?? "未选择入口"} · ${
          entryNode ? delayLabel(delays, entryNode.node.id) : "未测"
        }`;
  const landingDetail = landingNode
    ? `${landingNode.node.name} · ${regionForNodeName(landingNode.node.name).key} · 固定 IP`
    : landingMissing
      ? "固定落地缺失"
      : "选择固定 IP 出口";
  const activeResidentialSlot = (() => {
    if (!advanced || !residential) return null;
    const active = residential.slots.find((s) => s.index === residential.active_slot);
    if (active?.uri_configured) return active;
    return residential.slots.find((s) => s.uri_configured) ?? null;
  })();
  const dnsSummary = dnsProtectionOn ? "远程解析 · 兜底拒绝" : "未强制远程解析 · 兜底拒绝";
  const coreAlive = !!status?.core.controller_alive;
  const routeRuleCount = (diagnostics?.route_domains ?? []).length;
  const strategyMode: "single" | "url-test" | "fallback" =
    draft.entryMode === "single"
      ? "single"
      : draft.entryStrategy === "fallback"
        ? "fallback"
        : "url-test";

  return (
    <div
      className="mx-auto flex min-h-screen w-full max-w-[940px] flex-col px-6 py-8"
      data-layout="single-column"
    >
      <div className="mb-5 flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            {editingName ? (
              <input
                type="text"
                autoFocus
                value={nameInput}
                onChange={(e) => setNameInput(e.target.value)}
                onBlur={commitName}
                onKeyDown={(e) => {
                  if (e.key === "Enter") commitName();
                  if (e.key === "Escape") {
                    setNameInput(draft.name);
                    setEditingName(false);
                  }
                }}
                aria-label="链路名称"
                className="w-64 max-w-full rounded border border-secondary bg-surface-container-lowest px-2 py-0.5 font-headline-sm text-headline-sm text-on-surface focus:outline-none"
              />
            ) : (
              <h1 className="font-headline-sm text-headline-sm text-on-surface">
                {draft.name || "未命名链路"}
              </h1>
            )}
            <button
              type="button"
              onClick={() => setEditingName(true)}
              aria-label="重命名链路"
              className="rounded p-1 text-on-surface-variant hover:bg-surface-container-low hover:text-on-surface"
            >
              <span className="material-symbols-outlined text-[18px]">edit</span>
            </button>
            <span
              className={[
                "inline-flex items-center rounded-full px-2.5 py-0.5 font-label-sm text-label-sm",
                statusChip === "已应用"
                  ? "bg-secondary-container/50 text-secondary"
                  : statusChip === "待应用"
                    ? "bg-amber-500/10 text-amber-800"
                    : statusChip === "失败"
                      ? "bg-danger/15 text-danger"
                      : "bg-surface-container text-on-surface-variant",
              ].join(" ")}
            >
              {statusChip}
            </span>
          </div>
          <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">{runningPill}</p>
          <p className="mt-1 font-label-sm text-label-sm text-on-surface-variant">
            {canvasStatus}
            {runningName ? ` · ${runningName}` : ""}
            {" · 最近应用时间 "}
            {lastAppliedLabel}
          </p>
        </div>
        <div className="flex shrink-0 flex-wrap items-center justify-end gap-2">
          <button
            type="button"
            onClick={() => setYamlOpen(true)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-label-md text-label-md text-on-surface hover:bg-surface-container-low"
          >
            <span className="material-symbols-outlined text-[16px]">code</span>
            配置摘要
          </button>
          {chains.length > 0 || selectedChainId || isNewDraft ? (
            <button
              type="button"
              onClick={() => setSwitchOpen(true)}
              className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-label-md text-label-md text-on-surface hover:bg-surface-container-low"
            >
              <span className="material-symbols-outlined text-[16px]">swap_horiz</span>
              切换链路
            </button>
          ) : null}
          <button
            type="button"
            onClick={handleNewChain}
            className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-label-md text-label-md text-on-surface hover:bg-surface-container-low"
          >
            <span className="material-symbols-outlined text-[16px]">add</span>
            新建链路
          </button>
        </div>
      </div>

      {(err || notice) && (
        <div
          className={[
            "mb-4 flex items-center justify-between gap-3 rounded-lg px-3 py-2 font-body-sm text-body-sm",
            err ? "bg-danger/10 text-danger" : "bg-secondary-container/20 text-secondary",
          ].join(" ")}
        >
          <span>{err || notice}</span>
          <button
            type="button"
            onClick={() => {
              setErr("");
              setNotice("");
            }}
            aria-label="关闭提示"
            className="rounded p-0.5 opacity-75 hover:opacity-100"
          >
            <span className="material-symbols-outlined text-[16px]">close</span>
          </button>
        </div>
      )}
      {err ? (
        <div className="mb-4 flex flex-wrap gap-2 font-body-sm text-body-sm">
          <Link className="text-secondary underline" to="/nodes">
            前往节点
          </Link>
          {advanced ? (
            <Link className="text-secondary underline" to="/residential">
              前往住宅槽
            </Link>
          ) : null}
        </div>
      ) : null}

      <section className="rounded-2xl border border-outline-variant bg-surface-container-lowest shadow-sm">
        <div className="flex items-center justify-between gap-3 border-b border-outline-variant px-5 py-3.5">
          <h2 className="font-body-md text-body-md font-semibold text-on-surface">连接路径</h2>
          {advanced ? (
            <button
              type="button"
              onClick={handleAutoGenerate}
              className="inline-flex items-center gap-1.5 font-label-md text-label-md text-secondary hover:underline"
            >
              <span className="material-symbols-outlined text-[16px]">auto_fix_high</span>
              一键生成住宅链
            </button>
          ) : null}
        </div>

        <div className="px-5">
          <div className="relative grid grid-cols-[40px_minmax(0,1fr)_auto] items-center gap-4 py-4">
            <span className="relative z-10 grid h-10 w-10 place-items-center rounded-full border border-transparent bg-secondary-container/50 text-secondary">
              <span className="material-symbols-outlined text-[20px]">desktop_windows</span>
            </span>
            <div className="min-w-0">
              <div className="font-body-md text-body-md font-semibold text-on-surface">本机 Mihomo</div>
              <div className="mt-1 font-mono-sm text-mono-sm text-on-surface-variant">
                127.0.0.1:{listenPort}
              </div>
            </div>
            <span
              className={[
                "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 font-label-sm text-label-sm",
                coreAlive
                  ? "bg-secondary-container/50 text-secondary"
                  : "bg-surface-container text-on-surface-variant",
              ].join(" ")}
            >
              <span className={`h-1.5 w-1.5 rounded-full ${coreAlive ? "bg-secondary" : "bg-outline"}`} />
              {coreAlive ? "监听中" : "未监听"}
            </span>
          </div>

          <div className="relative grid grid-cols-[40px_minmax(0,1fr)_auto] items-center gap-4 py-4">
            <span
              className={[
                "relative z-10 grid h-10 w-10 place-items-center rounded-full border",
                hasEntryHop
                  ? "border-transparent bg-secondary-container/50 text-secondary"
                  : "border-secondary bg-surface-container-lowest text-secondary",
              ].join(" ")}
            >
              <span className="material-symbols-outlined text-[20px]">change_history</span>
            </span>
            <div className="min-w-0">
              <div className="font-body-md text-body-md font-semibold text-on-surface">入口节点</div>
              <div className="mt-1 font-body-sm text-body-sm text-on-surface-variant">{entryDetail}</div>
            </div>
            <div className="flex flex-wrap items-center justify-end gap-2">
              {hasEntryHop ? (
                <button
                  type="button"
                  onClick={handleRemoveEntryHop}
                  className="rounded-lg border border-outline-variant px-2.5 py-1 font-label-sm text-label-sm text-on-surface-variant hover:text-danger"
                >
                  移除入口
                </button>
              ) : (
                <button
                  type="button"
                  onClick={handleAddEntryHop}
                  className="rounded-lg border border-outline-variant px-2.5 py-1 font-label-sm text-label-sm text-on-surface"
                >
                  配置入口组
                </button>
              )}
              <button
                type="button"
                onClick={() =>
                  setPickerMode(draft.entryMode === "group" ? "entry-group" : "entry-single")
                }
                className={[
                  "rounded-lg px-3 py-1.5 font-label-md text-label-md",
                  hasEntryHop
                    ? "border border-outline-variant bg-surface-container-lowest text-on-surface"
                    : "bg-primary-container text-on-primary",
                ].join(" ")}
              >
                {hasEntryHop ? "更换入口" : "选择入口"}
              </button>
            </div>
          </div>

          {draft.extraMiddleHops.map((hop, idx) => {
            const mid = hop.node_id ? nodes.find((r) => r.node.id === hop.node_id) : undefined;
            const label = hop.relay
              ? `${hop.relay.strategy === "fallback" ? "故障转移" : "自动选择"}组`
              : (mid?.node.name ?? hop.node_id ?? `中间跳 ${idx + 1}`);
            return (
              <div
                key={`mid-${idx}`}
                className="relative grid grid-cols-[40px_minmax(0,1fr)_auto] items-center gap-4 py-4"
              >
                <span className="relative z-10 grid h-10 w-10 place-items-center rounded-full border border-transparent bg-secondary-container/50 text-secondary">
                  <span className="material-symbols-outlined text-[20px]">hub</span>
                </span>
                <div className="min-w-0">
                  <div className="font-body-md text-body-md font-semibold text-on-surface">中间跳</div>
                  <div className="mt-1 font-body-sm text-body-sm text-on-surface-variant">{label}</div>
                </div>
              </div>
            );
          })}

          <div className="relative grid grid-cols-[40px_minmax(0,1fr)_auto] items-center gap-4 py-4">
            <span
              className={[
                "relative z-10 grid h-10 w-10 place-items-center rounded-full border",
                landingReady
                  ? "border-transparent bg-secondary-container/50 text-secondary"
                  : hasEntryHop
                    ? "border-secondary bg-surface-container-lowest text-secondary"
                    : "border-outline-variant bg-surface-container text-on-surface-variant",
              ].join(" ")}
            >
              <span className="material-symbols-outlined text-[20px]">link</span>
            </span>
            <div className="min-w-0">
              <div className="font-body-md text-body-md font-semibold text-on-surface">固定落地</div>
              <div className="mt-1 flex flex-wrap items-center gap-2 font-body-sm text-body-sm text-on-surface-variant">
                <span>{landingDetail}</span>
                {!landingReady ? (
                  <span className="rounded bg-danger/15 px-1.5 py-0.5 font-mono-sm text-mono-sm text-danger">
                    REJECT
                  </span>
                ) : null}
                {activeResidentialSlot ? (
                  <span className="rounded bg-secondary-container/60 px-1.5 py-0.5 font-label-sm text-label-sm text-secondary">
                    {activeResidentialSlot.label || `住宅槽 ${activeResidentialSlot.index}`}
                  </span>
                ) : null}
              </div>
            </div>
            <button
              type="button"
              onClick={() => setPickerMode("landing")}
              className={[
                "rounded-lg px-3 py-1.5 font-label-md text-label-md",
                hasEntryHop && !landingReady
                  ? "bg-primary-container text-on-primary"
                  : "border border-outline-variant bg-surface-container-lowest text-on-surface",
              ].join(" ")}
            >
              {landingReady ? "更换落地" : "选择落地"}
            </button>
          </div>
        </div>

        <div className="mx-5 mb-4 flex items-start gap-2 rounded-lg bg-secondary-container/35 px-3.5 py-3 font-body-sm text-body-sm text-secondary">
          <span className="material-symbols-outlined mt-0.5 text-[18px]">verified_user</span>
          <span>未匹配或落地不可用时阻断连接，不回退直连。无链路时保持 MATCH,REJECT。</span>
        </div>
      </section>

      <section className="mt-4 rounded-2xl border border-outline-variant bg-surface-container-lowest p-4">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 className="font-body-md text-body-md font-semibold text-on-surface">入口策略与节点选择</h3>
          <button
            type="button"
            disabled={probeBusy}
            onClick={() => void handleProbeEntry()}
            className="inline-flex items-center gap-1 rounded-lg border border-outline-variant px-2.5 py-1 font-label-sm text-label-sm text-on-surface disabled:opacity-50"
          >
            {probeBusy ? "测活中…" : "测活"}
          </button>
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="block font-label-sm text-label-sm text-on-surface-variant">
            策略模式
            <select
              value={strategyMode}
              onChange={(e) => {
                const next = e.target.value;
                handleChangeStrategyMode(
                  next === "fallback" ? "fallback" : next === "single" ? "single" : "url-test",
                );
              }}
              className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-body-sm text-body-sm text-on-surface"
            >
              <option value="url-test">url-test（自动最低延迟）</option>
              <option value="fallback">fallback（故障转移）</option>
              <option value="single">固定节点</option>
            </select>
          </label>
          <label className="block font-label-sm text-label-sm text-on-surface-variant">
            最大延迟 &lt; {filter.maxDelayMs}ms
            <input
              type="range"
              min={50}
              max={500}
              step={10}
              value={filter.maxDelayMs}
              onChange={(e) => {
                const nextVal = Number(e.target.value);
                setFilter((prev) => ({ ...prev, maxDelayMs: nextVal }));
              }}
              aria-label="最大延迟"
              className="mt-2 h-1.5 w-full cursor-pointer accent-[var(--pc-secondary)]"
            />
          </label>
        </div>
        <div className="mt-3 flex flex-wrap gap-1.5">
          {REGION_CHIPS.map((code) => {
            const active = filter.regions.includes(code);
            return (
              <button
                key={code}
                type="button"
                onClick={() =>
                  setFilter((prev) => ({
                    ...prev,
                    regions: prev.regions.includes(code)
                      ? prev.regions.filter((r) => r !== code)
                      : [...prev.regions, code],
                  }))
                }
                className={[
                  "rounded border px-2.5 py-0.5 font-mono-sm text-mono-sm",
                  active
                    ? "border-secondary bg-secondary-container/35 font-medium text-secondary"
                    : "border-outline-variant text-on-surface-variant",
                ].join(" ")}
              >
                {code}
              </button>
            );
          })}
        </div>
        <div className="mt-3 flex flex-wrap gap-4">
          <label className="flex cursor-pointer items-center gap-2 font-body-sm text-body-sm">
            <input
              type="checkbox"
              checked={filter.onlyAlive}
              onChange={(e) => {
                const checked = e.target.checked;
                setFilter((prev) => ({ ...prev, onlyAlive: checked }));
              }}
            />
            仅已通过测活
          </label>
          <label className="flex cursor-pointer items-center gap-2 font-body-sm text-body-sm">
            <input
              type="checkbox"
              checked={filter.onlyUnlocked}
              onChange={(e) => {
                const checked = e.target.checked;
                setFilter((prev) => ({ ...prev, onlyUnlocked: checked }));
              }}
            />
            按解锁情况筛选
          </label>
          <label className="flex cursor-pointer items-center gap-2 font-body-sm text-body-sm">
            <input
              type="checkbox"
              role="switch"
              aria-checked={dnsProtectionOn}
              aria-label="防 DNS 泄露"
              checked={dnsProtectionOn}
              disabled={dnsBusy}
              onChange={(e) => void handleToggleDnsProtection(e.target.checked)}
            />
            防 DNS 泄露
          </label>
        </div>
      </section>

      <button
        type="button"
        onClick={() => setRulesOpen(true)}
        className="mt-4 grid w-full grid-cols-[18px_auto_1fr_16px] items-center gap-3 rounded-2xl border border-outline-variant bg-surface-container-lowest px-5 py-4 text-left"
      >
        <span className="material-symbols-outlined text-[18px] text-on-surface-variant">rule</span>
        <span className="font-body-md text-body-md font-semibold text-on-surface">规则与 DNS</span>
        <span className="text-right font-label-sm text-label-sm text-on-surface-variant">
          {routeRuleCount > 0 ? `${routeRuleCount} 条规则 · ` : ""}
          {dnsSummary}
        </span>
        <span className="material-symbols-outlined text-[16px] text-on-surface-variant">chevron_right</span>
      </button>
      <div className="mt-2 text-right">
        <Link to="/rules-dns" className="font-label-sm text-label-sm text-secondary underline">
          打开规则与 DNS 页
        </Link>
      </div>

      <div className="mt-6 flex flex-wrap items-center justify-between gap-3 border-t border-outline-variant pt-4">
        <div className="font-body-sm text-body-sm text-on-surface-variant">
          {!hasEntryHop
            ? "还需选择入口和落地"
            : !landingReady
              ? "还需选择落地"
              : isApplied
                ? "当前配置已生效"
                : "确认后应用当前草稿"}
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={!draft.dirty || saveBusy || applyBusy}
            onClick={() => void persistDraft(false)}
            className="rounded-lg border border-outline-variant bg-surface-container-lowest px-3.5 py-1.5 font-label-md text-label-md text-on-surface disabled:opacity-50"
          >
            {saveBusy ? "保存中…" : "保存草稿"}
          </button>
          <button
            type="button"
            disabled={applyBusy || saveBusy || !landingReady}
            onClick={() => void persistDraft(true)}
            className="rounded-lg bg-primary-container px-3.5 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary disabled:opacity-50"
          >
            {applyBusy ? "应用中…" : "应用配置"}
          </button>
        </div>
      </div>

      <ChainSwitchModal
        open={switchOpen}
        chains={chains}
        nodes={nodes}
        nodeIndex={nodeIndex}
        activeChainId={activeChainId}
        selectedChainId={selectedChainId}
        coreAlive={coreAlive}
        chainDelays={chainDelays}
        selectedDirty={draft.dirty}
        selectedIsNew={!selectedChainId}
        applying={applyBusy}
        onSelectChain={handleSelectChain}
        onRepairChain={handleRepairChain}
        onDeleteChain={(c) => void handleDeleteChain(c)}
        onClose={handleCloseSwitch}
      />

      <ChainRulesModal
        open={rulesOpen}
        ruleRows={ruleRows}
        dnsLabel={dnsProtectionOn ? "强制远程解析" : "未强制远程解析"}
        rulesBusy={rulesBusy}
        onAddRule={handleAddRule}
        onDeleteRule={handleDeleteRule}
        onClose={handleCloseRules}
      />

      <NodePickerModal
        open={pickerMode !== null}
        mode={pickerMode}
        nodes={nodes}
        delays={delays}
        selectedNodeId={
          pickerMode === "landing" ? draft.landingNodeId : draft.entryNodeId
        }
        selectedSourceId={draft.entrySourceId}
        selectedStrategy={draft.entryStrategy}
        onSelectNode={(nodeId) => {
          if (pickerMode === "landing") {
            setDraft((prev) => ({ ...prev, landingNodeId: nodeId, dirty: true }));
          } else {
            setDraft((prev) => ({
              ...prev,
              entryMode: "single",
              entryNodeId: nodeId,
              dirty: true,
            }));
          }
        }}
        onSelectGroup={(sourceId, strategy) => {
          setDraft((prev) => ({
            ...prev,
            entryMode: "group",
            entrySourceId: sourceId,
            entryStrategy: strategy,
            dirty: true,
          }));
        }}
        onClose={handleClosePicker}
      />

      <YamlPreviewModal
        open={yamlOpen}
        yaml={fullYaml}
        onClose={handleCloseYaml}
      />
    </div>
  );
}

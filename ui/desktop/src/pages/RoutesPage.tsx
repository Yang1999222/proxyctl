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
  buildDialerProxySnippet,
  buildFullYamlPreview,
  buildNodeIndex,
  buildRuleRows,
  chainToDraft,
  createEmptyDraft,
  DEFAULT_MIXED_PORT,
  draftToRouteHops,
  filterEntryCandidates,
  pickAutoResidentialDraft,
  runningAppliedRouteLabel,
  type ChainDraft,
  type EntryFilterState,
  type EntryMode,
  type NodeDelayMap,
  type RuleRowView,
} from "../lib/chainBuilder";
import { chunkNodeIds, DEFAULT_DELAY_BATCH_CONCURRENCY } from "../lib/delayBatch";
import { ChainListSidebar } from "../components/chain-builder/ChainListSidebar";
import { FlowchartCanvas } from "../components/chain-builder/FlowchartCanvas";
import { ChainPropertiesPanel } from "../components/chain-builder/ChainPropertiesPanel";
import {
  NodePickerModal,
  type NodePickerMode,
} from "../components/chain-builder/NodePickerModal";
import { YamlPreviewModal } from "../components/chain-builder/YamlPreviewModal";
import { useAdvanced } from "../lib/advanced";
import { formatAppliedAt } from "../lib/format";
import { Link } from "react-router-dom";

const DEFAULT_FILTER: EntryFilterState = {
  maxDelayMs: 200,
  regions: [],
  onlyAlive: false,
  onlyUnlocked: false,
  strategy: "url-test",
  sourceId: "",
};

export function RoutesPage() {
  const { enabled: advanced, loaded: advancedLoaded } = useAdvanced();
  const [chains, setChains] = useState<ChainView[]>([]);
  const [activeChainId, setActiveChainId] = useState("");
  const [selectedChainId, setSelectedChainId] = useState("");
  const [status, setStatus] = useState<Status | null>(null);
  const [nodes, setNodes] = useState<NodeRow[]>([]);
  const [diagnostics, setDiagnostics] = useState<DiagnosticsPrefs | null>(null);
  const [residential, setResidential] = useState<ResidentialSlotsResponse | null>(null);

  const [draft, setDraft] = useState<ChainDraft>(() => createEmptyDraft([], ""));
  const initializedRef = useRef(false);

  const [filter, setFilter] = useState<EntryFilterState>(DEFAULT_FILTER);
  const [delays, setDelays] = useState<NodeDelayMap>({});
  const [chainDelays, setChainDelays] = useState<NodeDelayMap>({});
  const [pickerMode, setPickerMode] = useState<NodePickerMode | null>(null);
  const [yamlOpen, setYamlOpen] = useState(false);

  const [applyBusy, setApplyBusy] = useState(false);
  const [probeBusy, setProbeBusy] = useState(false);
  const [dnsBusy, setDnsBusy] = useState(false);
  const [rulesBusy, setRulesBusy] = useState(false);

  const [err, setErr] = useState("");
  const [notice, setNotice] = useState("");

  const defaultSourceId = useMemo(() => nodes[0]?.source_id ?? "", [nodes]);
  const nodeIndex = useMemo(() => buildNodeIndex(nodes), [nodes]);
  const handleClosePicker = useCallback(() => setPickerMode(null), []);
  const handleCloseYaml = useCallback(() => setYamlOpen(false), []);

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
        setDraft(createEmptyDraft(nextNodes, fallbackSource));
      }
    }
  }, [advanced]);

  useEffect(() => {
    if (!advancedLoaded) return;
    void load();
  }, [load, advancedLoaded]);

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

  const ruleRows = useMemo(
    () =>
      buildRuleRows(
        diagnostics,
        draft.name,
        !!draft.landingNodeId.trim() && nodes.some((r) => r.node.id === draft.landingNodeId),
      ),
    [diagnostics, draft.name, draft.landingNodeId, nodes],
  );

  const snippet = useMemo(
    () => buildDialerProxySnippet(draft, nodes),
    [draft, nodes],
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
    setDraft({
      ...createEmptyDraft(nodes, defaultSourceId),
      dirty: true,
    });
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

  async function handleApplyConfig() {
    setErr("");
    setNotice("");
    const chainName = draft.name.trim();
    if (!chainName) {
      setErr("请填写链路名称");
      return;
    }
    if (!draft.landingNodeId.trim()) {
      setErr("请先在「02 落地跳」选择固定 IP 落地节点");
      setPickerMode("landing");
      return;
    }

    const hops = draftToRouteHops(draft);
    if (hops.length === 0) {
      setErr("链路至少需要 1 个有效节点");
      return;
    }

    setApplyBusy(true);
    try {
      await api.upsertChainHops(chainName, hops);
      const refreshed = await api.chains();
      const refreshedChains = Array.isArray(refreshed?.chains) ? refreshed.chains : [];
      const saved =
        refreshedChains.find((c) => c.name === chainName) ??
        refreshedChains.find((c) => c.id === draft.id);
      if (saved) {
        await api.activateChain(saved.id);
        setSelectedChainId(saved.id);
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
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setApplyBusy(false);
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

  async function handleAddRule(domain: string, target: "fixed" | "direct") {
    setErr("");
    setRulesBusy(true);
    try {
      const cleaned = domain.trim().toLowerCase().replace(/^\*\./, "");
      const curRoute = diagnostics?.route_domains ?? [];
      const curDirect = diagnostics?.direct_domains ?? [];
      const nextRoute =
        target === "fixed"
          ? [...new Set([...curRoute, cleaned])]
          : curRoute.filter((d) => d.toLowerCase() !== cleaned);
      const nextDirect =
        target === "direct"
          ? [...new Set([...curDirect, cleaned])]
          : curDirect.filter((d) => d.toLowerCase() !== cleaned);

      const res = await api.applyRulesFast({
        route_domains: nextRoute,
        direct_domains: advanced ? nextDirect : undefined,
        apply: true,
      });
      setDiagnostics(res.diagnostics);
      setNotice(`已添加分流规则 ${cleaned}`);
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
      const nextDirect = (diagnostics?.direct_domains ?? []).filter(
        (d) => d.toLowerCase() !== target,
      );
      const res = await api.applyRulesFast({
        route_domains: nextRoute,
        direct_domains: advanced ? nextDirect : undefined,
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
  const landingReady = !!draft.landingNodeId.trim() && nodes.some((r) => r.node.id === draft.landingNodeId);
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
  const panelCandidates =
    draft.entryMode === "single" && draft.entryNodeId
      ? nodes.filter((r) => r.node.id === draft.entryNodeId)
      : filteredEntryCandidates;

  return (
    <div className="flex min-h-screen flex-col bg-surface lg:h-screen lg:overflow-hidden">
      <header className="shrink-0 border-b border-outline-variant bg-surface px-6 py-4">
        <div className="flex items-center justify-between gap-4">
          <div className="flex min-w-0 items-center gap-3">
            <h1 className="font-headline-sm text-headline-sm text-on-surface">链路</h1>
            <div className="inline-flex min-w-0 items-center gap-1.5 rounded-full border border-secondary/20 bg-secondary-container/40 px-2.5 py-1 font-label-md text-label-md text-secondary">
              <span className="material-symbols-outlined text-[14px]">
                {runningName ? "check_circle" : "block"}
              </span>
              <span className="truncate">{runningPill}</span>
            </div>
          </div>
          <div className="flex shrink-0 flex-wrap items-center justify-end gap-2">
            <button
              type="button"
              onClick={() => setYamlOpen(true)}
              className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-label-md text-label-md text-on-surface hover:bg-surface-container-low"
            >
              <span className="material-symbols-outlined text-[16px]">code</span>
              预览 YAML
            </button>
            <button
              type="button"
              onClick={handleNewChain}
              className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-label-md text-label-md text-on-surface hover:bg-surface-container-low"
            >
              <span className="material-symbols-outlined text-[16px]">edit_note</span>
              草稿
            </button>
            {advanced ? (
              <button
                type="button"
                onClick={handleAutoGenerate}
                className="inline-flex items-center gap-1.5 rounded-lg border border-secondary/50 bg-surface-container-lowest px-3 py-1.5 font-label-md text-label-md text-secondary hover:bg-secondary-container/20"
              >
                <span className="material-symbols-outlined text-[16px]">auto_fix_high</span>
                一键生成住宅链
              </button>
            ) : null}
            <Link
              to="/rules-dns"
              className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-label-md text-label-md text-on-surface hover:bg-surface-container-low"
            >
              <span className="material-symbols-outlined text-[16px]">rule</span>
              规则与 DNS
            </Link>
            <button
              type="button"
              disabled={applyBusy}
              onClick={() => void handleApplyConfig()}
              className="inline-flex items-center gap-1.5 rounded-lg bg-primary-container px-3.5 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary disabled:opacity-50"
            >
              <span className="material-symbols-outlined text-[16px]">publish</span>
              {applyBusy ? "应用中…" : "应用配置"}
            </button>
          </div>
        </div>
        <div className="mt-3 flex items-center justify-between gap-4 border-t border-outline-variant/60 pt-2.5">
          <div className="flex flex-wrap items-center gap-4">
            <span className="font-label-sm text-label-sm text-on-surface-variant">状态图例：</span>
            <span className="inline-flex items-center gap-1 font-label-sm text-label-sm text-on-surface-variant">草稿</span>
            <span className="inline-flex items-center gap-1 font-label-sm text-label-sm text-amber-800">待应用</span>
            <span className="inline-flex items-center gap-1 font-label-sm text-label-sm text-on-surface">应用中</span>
            <span className="inline-flex items-center gap-1 font-label-sm text-label-sm text-secondary">已应用</span>
            <span className="inline-flex items-center gap-1 font-label-sm text-label-sm text-danger">失败</span>
          </div>
          <div className="font-mono-sm text-mono-sm text-on-surface-variant">
            本地监听 127.0.0.1:{listenPort}
          </div>
        </div>
        {err ? (
          <div className="mt-2 flex flex-wrap gap-2 font-body-sm text-body-sm">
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
      </header>

      {(err || notice) && (
        <div
          className={[
            "flex shrink-0 items-center justify-between gap-3 border-b border-outline-variant px-8 py-2 font-body-sm text-body-sm",
            err
              ? "bg-danger/10 text-danger"
              : "bg-secondary-container/20 text-secondary",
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

      {/* 3-Column Workspace */}
      <div className="flex min-h-0 min-w-0 flex-1 overflow-hidden">
        <ChainListSidebar
          chains={chains}
          nodes={nodes}
          nodeIndex={nodeIndex}
          activeChainId={activeChainId}
          selectedChainId={selectedChainId}
          coreAlive={!!status?.core.controller_alive}
          chainDelays={chainDelays}
          selectedDirty={draft.dirty}
          selectedIsNew={!selectedChainId}
          applying={applyBusy}
          onSelectChain={handleSelectChain}
          onNewChain={handleNewChain}
          onRepairChain={handleRepairChain}
          onDeleteChain={(c) => void handleDeleteChain(c)}
        />

        <FlowchartCanvas
          draft={draft}
          nodes={nodes}
          filteredEntryCandidates={filteredEntryCandidates}
          delays={delays}
          status={status}
          residential={residential}
          dnsProtectionOn={dnsProtectionOn}
          dnsBusy={dnsBusy}
          entryProbeBusy={probeBusy}
          statusLabel={canvasStatus}
          chainIdLabel={selectedChainId || "未保存"}
          onRenameDraft={(name) =>
            setDraft((prev) => ({ ...prev, name, dirty: true }))
          }
          onChangeEntryMode={handleChangeEntryMode}
          onChangeStrategy={handleChangeStrategy}
          onRemoveEntryHop={handleRemoveEntryHop}
          onAddEntryHop={handleAddEntryHop}
          onOpenPicker={(mode) => setPickerMode(mode)}
          onTestEntryBatch={() => void handleProbeEntry()}
          onToggleDnsProtection={(next) => void handleToggleDnsProtection(next)}
        />

        <ChainPropertiesPanel
          filter={effectiveFilter}
          draft={draft}
          ruleRows={ruleRows}
          snippet={snippet}
          probeBusy={probeBusy}
          rulesBusy={rulesBusy}
          selectedName={draft.name || "未命名链路"}
          runningName={runningName}
          lastAppliedLabel={lastAppliedLabel}
          candidates={panelCandidates}
          delays={delays}
          onChangeFilter={setFilter}
          onProbeEntry={() => void handleProbeEntry()}
          onChangeStrategyMode={handleChangeStrategyMode}
          onAddRule={handleAddRule}
          onDeleteRule={handleDeleteRule}
          allowDirect={advanced}
        />
      </div>

      {/* Modals */}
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

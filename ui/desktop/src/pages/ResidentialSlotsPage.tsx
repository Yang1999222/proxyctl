import { useCallback, useEffect, useMemo, useState } from "react";
import { SecretLinkField } from "../components/SecretLinkField";
import { StitchLayout } from "../components/StitchLayout";
import { StatusBadge, type StatusTone } from "../components/StatusBadge";
import {
  api,
  type ResidentialSlotPublic,
  type ResidentialSlotPut,
} from "../api";
import { displaySlotEndpoint, loadResidentialSlots, maskUri } from "../lib/residentialSlots";

type SlotDraft = ResidentialSlotPublic & { uri?: string };

const FAIL_CLOSED =
  "保存或轮换失败。流量保持拒绝（REJECT），不会回退直连。";

const COUNTRIES = ["JP", "US", "UK", "SG", "DE", "FR", "CA", "AU", "HK", "TW", "KR", "IN"];

const DETECT_UNAVAILABLE = "槽位页不提供独立检测，测速仍在测速页进行";

function toPut(slots: SlotDraft[]): ResidentialSlotPut[] {
  return slots.map((s) => ({
    index: s.index,
    label: s.label,
    uri: s.uri,
    is_dynamic: s.is_dynamic,
    session_mode: s.session_mode,
    country: s.country,
  }));
}

function slotStatus(
  slot: SlotDraft,
  selected: boolean,
  applied: boolean,
  failed: boolean,
): { tone: StatusTone; label: string } {
  if (failed) return { tone: "fail", label: "不可用（保存失败）" };
  if (selected && !applied) return { tone: "warn", label: "已选 · 待应用" };
  if (applied && slot.uri_configured) return { tone: "ok", label: "可用 · 实际运行中（已生效）" };
  if (applied) return { tone: "idle", label: "当前使用 · 未配置" };
  if (slot.uri_configured) return { tone: "ok", label: "已配置" };
  return { tone: "idle", label: "未配置" };
}

function slotsDirty(a: SlotDraft[], b: SlotDraft[]): boolean {
  if (a.length !== b.length) return true;
  return a.some((sl, i) => {
    const other = b[i];
    if (!other) return true;
    return (
      sl.label !== other.label ||
      sl.country !== other.country ||
      sl.session_mode !== other.session_mode ||
      sl.is_dynamic !== other.is_dynamic ||
      (sl.uri ?? "") !== (other.uri ?? "") ||
      sl.uri_configured !== other.uri_configured
    );
  });
}

export function ResidentialSlotsPage() {
  const [appliedSlot, setAppliedSlot] = useState<1 | 2 | 3>(1);
  const [selectedSlot, setSelectedSlot] = useState<1 | 2 | 3>(1);
  const [slots, setSlots] = useState<SlotDraft[]>([]);
  const [savedSlots, setSavedSlots] = useState<SlotDraft[]>([]);
  const [editing, setEditing] = useState<1 | 2 | 3 | null>(null);
  const [editUri, setEditUri] = useState<Record<number, string>>({});
  const [err, setErr] = useState("");
  const [failedIndex, setFailedIndex] = useState<1 | 2 | 3 | null>(null);
  const [busy, setBusy] = useState(false);
  const [loaded, setLoaded] = useState(false);

  const dirty = selectedSlot !== appliedSlot || slotsDirty(slots, savedSlots);

  const persist = useCallback(
    async (nextActive: 1 | 2 | 3, nextSlots: SlotDraft[], failIndex: 1 | 2 | 3 = nextActive) => {
      setBusy(true);
      setErr("");
      try {
        const out = await api.saveResidentialSlots({
          active_slot: nextActive,
          slots: toPut(nextSlots),
        });
        setAppliedSlot(out.active_slot);
        setSelectedSlot(out.active_slot);
        setSlots(out.slots);
        setSavedSlots(out.slots);
        setFailedIndex(null);
        setEditing(null);
        setEditUri({});
      } catch (e) {
        setFailedIndex(failIndex);
        setErr(`${FAIL_CLOSED} ${e instanceof Error ? e.message : String(e)}`);
      } finally {
        setBusy(false);
      }
    },
    [],
  );

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      try {
        let out = await api.residentialSlots();
        const local = loadResidentialSlots();
        const needsMigrate = out.slots.every((s) => !s.uri_configured);
        const localHasUri = local.slots.some((s) => s.uri.trim());
        if (needsMigrate && localHasUri) {
          out = await api.saveResidentialSlots({
            active_slot: local.active_slot,
            slots: local.slots.map((s) => ({
              index: s.index,
              label: s.label,
              uri: s.uri,
              is_dynamic: s.is_dynamic,
              session_mode: s.session_mode,
              country: s.country,
            })),
          });
        }
        if (!cancelled) {
          setAppliedSlot(out.active_slot);
          setSelectedSlot(out.active_slot);
          setSlots(out.slots);
          setSavedSlots(out.slots);
          setLoaded(true);
        }
      } catch (e) {
        if (!cancelled) {
          setErr(e instanceof Error ? e.message : String(e));
          setLoaded(true);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  function selectSlot(index: 1 | 2 | 3) {
    setSelectedSlot(index);
  }

  function cancelSelect() {
    setSelectedSlot(appliedSlot);
  }

  function patchSlot(index: 1 | 2 | 3, patch: Partial<SlotDraft>) {
    setSlots((cur) => cur.map((sl) => (sl.index === index ? { ...sl, ...patch } : sl)));
  }

  function saveUri(index: 1 | 2 | 3) {
    const uri = (editUri[index] ?? "").trim();
    setSlots((cur) =>
      cur.map((sl) =>
        sl.index === index
          ? {
              ...sl,
              uri,
              endpoint_summary: uri ? maskUri(uri) : sl.endpoint_summary,
              uri_configured: uri ? true : sl.uri_configured,
            }
          : sl,
      ),
    );
    setEditUri((e) => ({ ...e, [index]: "" }));
    setEditing(null);
  }

  async function applyConfig() {
    await persist(selectedSlot, slots, selectedSlot);
  }

  async function rotate(index: 1 | 2 | 3) {
    setBusy(true);
    setErr("");
    try {
      if (dirty) {
        setErr("请先应用配置，再轮换会话。");
        setBusy(false);
        return;
      }
      const out = await api.rotateResidentialSlot(index);
      setSlots(out.slots);
      setSavedSlots(out.slots);
      setAppliedSlot(out.active_slot);
      setSelectedSlot(out.active_slot);
      setFailedIndex(null);
    } catch (e) {
      setFailedIndex(index);
      setErr(`${FAIL_CLOSED} ${e instanceof Error ? e.message : String(e)}`);
    } finally {
      setBusy(false);
    }
  }

  const ordered = useMemo(() => [...slots].sort((a, b) => a.index - b.index), [slots]);

  return (
    <div>
      <StitchLayout
        icon="cottage"
        title="住宅槽"
        subtitle="仅高级模式显示 · 管理固定住宅出口槽位与当前运行绑定"
        actions={
          <>
            <button
              type="button"
              disabled
              title={DETECT_UNAVAILABLE}
              className="rounded-lg border border-outline-variant px-3.5 py-1.5 font-label-md text-label-md text-on-surface-variant disabled:opacity-40"
            >
              检测全部槽位
            </button>
            <button
              type="button"
              disabled={busy || !dirty}
              className="rounded-lg bg-primary px-3.5 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary-container disabled:opacity-40"
              onClick={() => void applyConfig()}
            >
              应用配置
            </button>
          </>
        }
      />

      <p className="mb-6 rounded-xl border border-outline-variant/80 bg-[#f7f4ea] px-4 py-3 font-body-sm text-body-sm text-on-surface-variant">
        已选槽位要由「应用配置」后才会在运行核心生效；若链路绑定的固定落地槽位不可用，将触发
        Fail-Closed 阻断（返回 REJECT），不会自动绕过或回退直连。
      </p>

      {err && (
        <p className="mb-4 rounded-xl border border-danger/40 px-3 py-2 font-body-sm text-danger">{err}</p>
      )}

      {!loaded ? (
        <p className="font-body-sm text-on-surface-variant">加载槽位…</p>
      ) : (
        <div className="space-y-3">
          {ordered.map((slot) => (
            <SlotRow
              key={slot.index}
              slot={slot}
              selected={selectedSlot === slot.index}
              applied={appliedSlot === slot.index}
              failed={failedIndex === slot.index}
              editing={editing === slot.index}
              draftUri={editUri[slot.index] ?? ""}
              disabled={busy}
              onDraftUri={(v) => setEditUri((e) => ({ ...e, [slot.index]: v }))}
              onSelect={() => selectSlot(slot.index)}
              onCancelSelect={cancelSelect}
              onToggleEdit={() => setEditing((cur) => (cur === slot.index ? null : slot.index))}
              onSaveUri={() => saveUri(slot.index)}
              onPatch={(p) => patchSlot(slot.index, p)}
              onRotate={() => void rotate(slot.index)}
            />
          ))}
        </div>
      )}

      <section className="mt-6 rounded-xl border border-outline-variant bg-surface-container-lowest p-5">
        <h2 className="mb-4 flex items-center gap-2 font-title-lg text-title-lg text-on-surface">
          <span className="material-symbols-outlined text-[18px] text-on-surface-variant">menu_book</span>
          状态边界与异常恢复说明
        </h2>
        <div className="grid gap-4 md:grid-cols-2">
          <LegendItem
            tone="idle"
            title="未配置"
            body="尚未填写出口地址与凭据，无法被链路选中或应用。"
          />
          <LegendItem
            tone="busy"
            title="检测加载中"
            body="正在通过本地核心探测握手与 RTT 延迟，期间保留上次状态。"
          />
          <LegendItem
            tone="fail"
            title="不可用阻断"
            body="绑定槽位离线时严格执行 Fail-Closed（返回 REJECT），防止流量意外直连。"
          />
          <LegendItem
            tone="ok"
            title="恢复路径"
            body="点击「重新检测」确认连通，或在「节点」更换上游后重新点击「应用配置」。"
          />
        </div>
      </section>
    </div>
  );
}

function LegendItem({
  tone,
  title,
  body,
}: {
  tone: StatusTone;
  title: string;
  body: string;
}) {
  return (
    <div>
      <div className="mb-1">
        <StatusBadge tone={tone} label={title} />
      </div>
      <p className="font-body-sm text-body-sm text-on-surface-variant">{body}</p>
    </div>
  );
}

function SlotRow({
  slot,
  selected,
  applied,
  failed,
  editing,
  draftUri,
  disabled,
  onDraftUri,
  onSelect,
  onCancelSelect,
  onToggleEdit,
  onSaveUri,
  onPatch,
  onRotate,
}: {
  slot: SlotDraft;
  selected: boolean;
  applied: boolean;
  failed: boolean;
  editing: boolean;
  draftUri: string;
  disabled: boolean;
  onDraftUri: (v: string) => void;
  onSelect: () => void;
  onCancelSelect: () => void;
  onToggleEdit: () => void;
  onSaveUri: () => void;
  onPatch: (p: Partial<SlotDraft>) => void;
  onRotate: () => void;
}) {
  const status = slotStatus(slot, selected, applied, failed);
  const endpoint = displaySlotEndpoint(slot.endpoint_summary);
  const configured = slot.uri_configured;
  return (
    <article
      className={[
        "rounded-xl border p-4",
        failed
          ? "border-danger/40 bg-danger/5"
          : selected
            ? "border-outline-variant bg-surface-container-lowest shadow-sm"
            : "border-outline-variant bg-surface-container-lowest",
      ].join(" ")}
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <span className="rounded-md border border-outline-variant px-2 py-0.5 font-label-sm text-label-sm text-on-surface-variant">
            槽位 {slot.index}
          </span>
          <p className="font-body-md text-body-md font-medium text-on-surface">{slot.label}</p>
          {!configured && (
            <span className="rounded-full border border-outline-variant px-2 py-0.5 font-label-sm text-label-sm text-outline">
              未配置
            </span>
          )}
        </div>
        <StatusBadge tone={status.tone} label={status.label} />
      </div>

      {failed && (
        <p className="mt-3 rounded-lg border border-danger/30 bg-danger/10 px-3 py-2 font-body-sm text-body-sm text-danger">
          作为固定落地时将阻断链路（REJECT），请更换槽位或前往「节点」恢复
        </p>
      )}

      <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
        <p className="min-w-0 truncate rounded-lg bg-surface-container px-2.5 py-1.5 font-mono-sm text-mono-sm text-on-surface-variant">
          {endpoint}
        </p>
        <div className="flex flex-wrap items-center gap-2">
          {configured ? (
            <>
              <RowButton disabled={disabled} onClick={onToggleEdit}>
                编辑
              </RowButton>
              <RowButton disabled title={DETECT_UNAVAILABLE}>
                {failed ? "重新检测" : "检测"}
              </RowButton>
            </>
          ) : (
            <>
              <RowButton disabled title={DETECT_UNAVAILABLE}>
                重新检测
              </RowButton>
              <RowButton disabled={disabled} onClick={onToggleEdit}>
                配置
              </RowButton>
            </>
          )}
          {!selected && (
            <RowButton disabled={disabled} onClick={onSelect}>
              选择
            </RowButton>
          )}
          {selected && !applied && (
            <RowButton disabled={disabled} onClick={onCancelSelect}>
              取消选择
            </RowButton>
          )}
        </div>
      </div>

      {editing && (
        <div className="mt-4 space-y-3 border-t border-outline-variant/60 pt-3">
          {slot.is_dynamic ? (
            <>
              <label className="block font-label-md text-label-md text-on-surface-variant">
                国家
                <select
                  className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2 py-1.5 font-body-sm"
                  value={slot.country}
                  disabled={disabled}
                  onChange={(e) => onPatch({ country: e.target.value })}
                >
                  {COUNTRIES.map((c) => (
                    <option key={c} value={c}>
                      {c}
                    </option>
                  ))}
                </select>
              </label>
              <label className="block font-label-md text-label-md text-on-surface-variant">
                会话
                <select
                  className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2 py-1.5 font-body-sm"
                  value={slot.session_mode}
                  disabled={disabled}
                  onChange={(e) =>
                    onPatch({ session_mode: e.target.value as "sticky" | "rotating" })
                  }
                >
                  <option value="sticky">粘性</option>
                  <option value="rotating">轮换</option>
                </select>
              </label>
              <SecretLinkField
                className="block font-label-md text-label-md text-on-surface-variant"
                inputClassName="w-full rounded-lg border border-outline-variant bg-surface px-2 py-1.5 font-mono-sm text-mono-sm"
                label="更新 URI"
                placeholder="粘贴代理链接"
                value={draftUri}
                disabled={disabled}
                onChange={onDraftUri}
              />
              <div className="flex flex-wrap gap-2">
                <RowButton disabled={disabled} onClick={onSaveUri}>
                  保存到槽位
                </RowButton>
                <RowButton disabled={disabled} onClick={onRotate}>
                  轮换会话
                </RowButton>
              </div>
            </>
          ) : (
            <>
              <SecretLinkField
                className="block font-label-md text-label-md text-on-surface-variant"
                inputClassName="w-full rounded-lg border border-outline-variant bg-surface px-2 py-1.5 font-mono-sm text-mono-sm"
                label="更新 URI"
                placeholder="粘贴代理链接"
                value={draftUri}
                disabled={disabled}
                onChange={onDraftUri}
              />
              <RowButton disabled={disabled} onClick={onSaveUri}>
                保存到槽位
              </RowButton>
            </>
          )}
          <p className="font-body-sm text-body-sm text-on-surface-variant">
            更改写入草稿后，点击「应用配置」才会生效。页面不显示会话号或明文地址。
          </p>
        </div>
      )}
    </article>
  );
}

function RowButton({
  children,
  disabled,
  title,
  onClick,
}: {
  children: string;
  disabled?: boolean;
  title?: string;
  onClick?: () => void;
}) {
  return (
    <button
      type="button"
      disabled={disabled}
      title={title}
      className="rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container-high disabled:opacity-50"
      onClick={onClick}
    >
      {children}
    </button>
  );
}

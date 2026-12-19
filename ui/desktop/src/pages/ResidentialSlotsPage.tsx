import { useCallback, useEffect, useState } from "react";
import { StitchLayout } from "../components/StitchLayout";
import { StatusBadge, type StatusTone } from "../components/StatusBadge";
import {
  api,
  type ResidentialSlotPublic,
  type ResidentialSlotPut,
} from "../api";
import { loadResidentialSlots, maskUri } from "../lib/residentialSlots";

type SlotDraft = ResidentialSlotPublic & { uri?: string };

const FAIL_CLOSED =
  "保存或轮换失败。流量保持拒绝，不会回退 DIRECT。";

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
  active: boolean,
  failed: boolean,
): { tone: StatusTone; label: string } {
  if (failed) return { tone: "fail", label: "Fail-Closed" };
  if (active) return { tone: "current", label: "当前使用" };
  if (slot.uri_configured) return { tone: "ok", label: "已配置" };
  return { tone: "idle", label: "未配置" };
}

export function ResidentialSlotsPage() {
  const [activeSlot, setActiveSlot] = useState<1 | 2 | 3>(1);
  const [slots, setSlots] = useState<SlotDraft[]>([]);
  const [editUri, setEditUri] = useState<Record<number, string>>({});
  const [err, setErr] = useState("");
  const [failedIndex, setFailedIndex] = useState<1 | 2 | 3 | null>(null);
  const [busy, setBusy] = useState(false);
  const [loaded, setLoaded] = useState(false);

  const persist = useCallback(
    async (nextActive: 1 | 2 | 3, nextSlots: SlotDraft[], failIndex: 1 | 2 | 3 = nextActive) => {
      setBusy(true);
      setErr("");
      try {
        const out = await api.saveResidentialSlots({
          active_slot: nextActive,
          slots: toPut(nextSlots),
        });
        setActiveSlot(out.active_slot);
        setSlots(out.slots);
        setFailedIndex(null);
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
          setActiveSlot(out.active_slot);
          setSlots(out.slots);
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

  function activate(index: 1 | 2 | 3) {
    setActiveSlot(index);
    void persist(index, slots);
  }

  function patchSlot(index: 1 | 2 | 3, patch: Partial<SlotDraft>) {
    const next = slots.map((sl) => (sl.index === index ? { ...sl, ...patch } : sl));
    setSlots(next);
    void persist(activeSlot, next, index);
  }

  async function saveUri(index: 1 | 2 | 3) {
    const uri = (editUri[index] ?? "").trim();
    const next = slots.map((sl) =>
      sl.index === index ? { ...sl, uri, endpoint_summary: maskUri(uri), uri_configured: !!uri } : sl,
    );
    setSlots(next);
    setEditUri((e) => ({ ...e, [index]: "" }));
    await persist(activeSlot, next, index);
  }

  async function rotate(index: 1 | 2 | 3) {
    setBusy(true);
    setErr("");
    try {
      const out = await api.rotateResidentialSlot(index);
      setSlots(out.slots);
      setActiveSlot(out.active_slot);
      setFailedIndex(null);
    } catch (e) {
      setFailedIndex(index);
      setErr(`${FAIL_CLOSED} ${e instanceof Error ? e.message : String(e)}`);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      <StitchLayout
        icon="cottage"
        title="住宅槽"
        subtitle="三槽住宅出口。页面只显示脱敏 endpoint_summary。打开「高级」后才出现本页。"
      />

      {err && (
        <p className="mb-4 rounded-xl border border-danger/40 px-3 py-2 font-body-sm text-danger">{err}</p>
      )}

      <ul className="mb-4 flex flex-wrap gap-2 font-label-sm text-label-sm text-on-surface-variant">
        <li>
          <StatusBadge tone="current" label="当前使用" />
        </li>
        <li>
          <StatusBadge tone="ok" label="已配置" />
        </li>
        <li>
          <StatusBadge tone="idle" label="未配置" />
        </li>
        <li>
          <StatusBadge tone="fail" label="Fail-Closed" />
        </li>
      </ul>

      {!loaded ? (
        <p className="font-body-sm text-on-surface-variant">加载槽位…</p>
      ) : (
        <div className="grid gap-4 md:grid-cols-3">
          {slots.map((slot) => (
            <SlotCard
              key={slot.index}
              slot={slot}
              active={activeSlot === slot.index}
              failed={failedIndex === slot.index}
              draftUri={editUri[slot.index] ?? ""}
              disabled={busy}
              onDraftUri={(v) => setEditUri((e) => ({ ...e, [slot.index]: v }))}
              onActivate={() => activate(slot.index)}
              onSaveUri={() => void saveUri(slot.index)}
              onPatch={(p) => patchSlot(slot.index, p)}
              onRotate={() => void rotate(slot.index)}
            />
          ))}
        </div>
      )}
    </div>
  );
}

function SlotCard({
  slot,
  active,
  failed,
  draftUri,
  disabled,
  onDraftUri,
  onActivate,
  onSaveUri,
  onPatch,
  onRotate,
}: {
  slot: SlotDraft;
  active: boolean;
  failed: boolean;
  draftUri: string;
  disabled: boolean;
  onDraftUri: (v: string) => void;
  onActivate: () => void;
  onSaveUri: () => void;
  onPatch: (p: Partial<SlotDraft>) => void;
  onRotate: () => void;
}) {
  const status = slotStatus(slot, active, failed);
  return (
    <article
      className={[
        "flex flex-col rounded-xl border p-4",
        failed
          ? "border-danger/40 bg-danger/5"
          : active
            ? "border-secondary bg-surface-container-low shadow-sm"
            : "border-outline-variant bg-surface-container-lowest",
      ].join(" ")}
    >
      <div className="mb-3 flex items-start justify-between gap-2">
        <div>
          <p className="font-body-md text-body-md font-medium">{slot.label}</p>
          <p className="mt-1 font-mono-sm text-mono-sm text-on-surface-variant">
            {slot.endpoint_summary || "未配置"}
          </p>
          {slot.rotated_session_id && (
            <p className="mt-1 font-label-sm text-label-sm text-outline">
              会话 {slot.rotated_session_id}
            </p>
          )}
        </div>
        <StatusBadge tone={status.tone} label={status.label} />
      </div>

      {!active && (
        <button
          type="button"
          disabled={disabled}
          className="mb-3 self-start rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container-high disabled:opacity-50"
          onClick={onActivate}
        >
          激活
        </button>
      )}

      {failed && (
        <p className="mb-3 font-body-sm text-body-sm text-danger">{FAIL_CLOSED}</p>
      )}

      {slot.is_dynamic ? (
        <div className="mt-auto space-y-2 border-t border-outline-variant/60 pt-3">
          <label className="block font-label-md text-label-md text-on-surface-variant">
            国家
            <select
              className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2 py-1.5 font-body-sm"
              value={slot.country}
              disabled={disabled}
              onChange={(e) => onPatch({ country: e.target.value })}
            >
              {["JP", "US", "UK", "SG", "DE", "FR", "CA", "AU", "HK", "TW", "KR", "IN"].map((c) => (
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
          <button
            type="button"
            disabled={disabled}
            className="w-full rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary disabled:opacity-50"
            onClick={onRotate}
          >
            轮换会话
          </button>
        </div>
      ) : (
        <div className="mt-auto border-t border-outline-variant/60 pt-3">
          <label className="block font-label-md text-label-md text-on-surface-variant">
            更新 URI
            <input
              className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2 py-1.5 font-mono-sm text-mono-sm"
              placeholder="socks5h://user:pass@host:port"
              value={draftUri}
              disabled={disabled}
              onChange={(e) => onDraftUri(e.target.value)}
            />
          </label>
          <button
            type="button"
            disabled={disabled}
            className="mt-2 w-full rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high disabled:opacity-50"
            onClick={onSaveUri}
          >
            保存到槽位
          </button>
        </div>
      )}
    </article>
  );
}

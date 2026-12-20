import type { DelayResult } from "../api";
import { formatDelayLabel } from "./format";

/** Keep in sync with `internal/api/delay_batch.go`. */
export const MAX_DELAY_BATCH_IDS = 50;
export const DEFAULT_DELAY_BATCH_CONCURRENCY = 8;

export type NodeDelayResult = DelayResult & { node_id?: string };

export type DelayBatchFn = (
  ids: string[],
  concurrency?: number,
  signal?: AbortSignal,
) => Promise<{ results: NodeDelayResult[] }>;

export type DelayBatchOptions = {
  signal?: AbortSignal;
  onChunk?: (labels: Record<string, string>) => void;
};

export function chunkNodeIds(ids: string[], chunkSize = MAX_DELAY_BATCH_IDS): string[][] {
  if (chunkSize < 1) chunkSize = MAX_DELAY_BATCH_IDS;
  const out: string[][] = [];
  for (let i = 0; i < ids.length; i += chunkSize) {
    out.push(ids.slice(i, i + chunkSize));
  }
  return out;
}

/** Map batch API rows to node-id → latency label for the nodes table. */
export function latencyLabelsFromDelayResults(
  results: NodeDelayResult[],
): Record<string, string> {
  const next: Record<string, string> = {};
  for (const row of results) {
    const id = row.node_id;
    if (!id) continue;
    if (row.ok === false) {
      next[id] = row.error?.trim() || "失败";
      continue;
    }
    next[id] = formatDelayLabel(row);
  }
  return next;
}

export function isAbortError(err: unknown): boolean {
  if (typeof DOMException !== "undefined" && err instanceof DOMException && err.name === "AbortError") {
    return true;
  }
  return err instanceof Error && err.name === "AbortError";
}

function abortError(): Error {
  if (typeof DOMException !== "undefined") {
    return new DOMException("Aborted", "AbortError");
  }
  const err = new Error("Aborted");
  err.name = "AbortError";
  return err;
}

/** Run `POST /api/nodes/delay-batch` in ≤50-id chunks (filtered list may be long). */
export async function fetchLatencyLabelsForNodeIds(
  nodeIds: string[],
  batch: DelayBatchFn,
  concurrency = DEFAULT_DELAY_BATCH_CONCURRENCY,
  onProgress?: (done: number, total: number) => void,
  options?: DelayBatchOptions,
): Promise<Record<string, string>> {
  const merged: Record<string, string> = {};
  const total = nodeIds.length;
  let done = 0;
  const signal = options?.signal;
  onProgress?.(0, total);
  for (const chunk of chunkNodeIds(nodeIds)) {
    if (signal?.aborted) {
      options?.onChunk?.({ ...merged });
      throw abortError();
    }
    try {
      const r = await batch(chunk, concurrency, signal);
      Object.assign(merged, latencyLabelsFromDelayResults(r.results));
      done += chunk.length;
      onProgress?.(Math.min(done, total), total);
      options?.onChunk?.({ ...merged });
    } catch (err) {
      if (signal?.aborted || isAbortError(err)) {
        options?.onChunk?.({ ...merged });
        throw abortError();
      }
      throw err;
    }
  }
  return merged;
}

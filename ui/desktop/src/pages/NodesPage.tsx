import { useEffect, useMemo, useState } from "react";
import { api, type NodeRow } from "../api";
import { StitchLayout } from "../components/StitchLayout";

export function NodesPage() {
  const [nodes, setNodes] = useState<NodeRow[]>([]);
  const [filter, setFilter] = useState("");
  const [err, setErr] = useState("");
  const [q, setQ] = useState("");

  async function load() {
    setErr("");
    try {
      setNodes(await api.nodes(filter || undefined));
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    }
  }

  useEffect(() => {
    void load();
  }, [filter]);

  const sources = useMemo(() => {
    const m = new Map<string, string>();
    nodes.forEach((n) => m.set(n.source_id, n.source_name));
    return [...m.entries()];
  }, [nodes]);

  const filtered = useMemo(() => {
    const needle = q.trim().toLowerCase();
    if (!needle) return nodes;
    return nodes.filter(
      (n) =>
        n.node.name.toLowerCase().includes(needle) ||
        n.node.type.toLowerCase().includes(needle) ||
        String(n.node.config.server ?? "").toLowerCase().includes(needle),
    );
  }, [nodes, q]);

  return (
    <StitchLayout icon="hub" title="节点">
      <p className="mb-6 font-body-sm text-body-sm text-on-surface-variant">
        选择单跳出口（对应 CLI select）
      </p>

      {err && (
        <p className="mb-4 rounded-xl border border-outline-variant bg-surface-container px-3 py-2 font-body-sm text-body-sm">
          {err}
        </p>
      )}

      <div className="mb-4 flex flex-wrap gap-2">
        <input
          placeholder="搜索节点…"
          className="min-w-[200px] flex-1 rounded-lg border border-outline-variant px-3 py-1.5 font-body-md text-body-md outline-none focus:border-secondary"
          value={q}
          onChange={(e) => setQ(e.target.value)}
        />
        <select
          className="rounded-lg border border-outline-variant px-2 py-1.5 font-body-md text-body-md"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
        >
          <option value="">全部来源</option>
          {sources.map(([id, name]) => (
            <option key={id} value={id}>
              {name}
            </option>
          ))}
        </select>
        <button
          type="button"
          className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container"
          onClick={() => void api.apply().then(load)}
        >
          应用配置
        </button>
      </div>

      <div className="overflow-hidden rounded-xl border border-outline-variant">
        <table className="w-full text-left">
          <thead className="bg-surface-container-low font-label-md text-label-md text-on-surface-variant">
            <tr>
              <th className="px-4 py-2 font-medium">出口</th>
              <th className="px-4 py-2 font-medium">名称</th>
              <th className="px-4 py-2 font-medium">类型</th>
              <th className="px-4 py-2 font-medium">服务器</th>
              <th className="px-4 py-2 font-medium">来源</th>
            </tr>
          </thead>
          <tbody className="font-body-md text-body-md">
            {filtered.map((row) => (
              <tr
                key={row.node.id}
                className="border-t border-outline-variant hover:bg-surface-container-low"
              >
                <td className="px-4 py-2.5">
                  <input
                    type="radio"
                    name="selected"
                    checked={row.selected}
                    onChange={() =>
                      void api.select(row.node.id).then(load).catch((e) => setErr(String(e)))
                    }
                  />
                </td>
                <td className="px-4 py-2.5 font-medium">{row.node.name}</td>
                <td className="px-4 py-2.5 font-mono-sm text-mono-sm">{row.node.type}</td>
                <td className="px-4 py-2.5 font-mono-sm text-mono-sm text-on-surface-variant">
                  {String(row.node.config.server ?? "—")}
                </td>
                <td className="px-4 py-2.5 font-body-sm text-body-sm">{row.source_name}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </StitchLayout>
  );
}
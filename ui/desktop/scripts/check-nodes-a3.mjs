/**
 * A3: nodes page can filter by the five named states, sort by delay / name /
 * source, stop a batch speed test, keep Clash scan import, and keep manual
 * region labels separate from measured delay.
 */
import { createServer } from "vite";
import { Window } from "happy-dom";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import * as React from "react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");

const NODES = [
  {
    node: { id: "n-jp", name: "东京 日本", type: "vless", config: { server: "203.0.113.9" } },
    source_id: "src-a",
    source_name: "airport-a",
    selected: true,
  },
  {
    node: { id: "n-us", name: "纽约 美国", type: "trojan", config: {} },
    source_id: "src-b",
    source_name: "airport-b",
    selected: false,
  },
  {
    node: { id: "n-hk", name: "香港 01", type: "ss", config: {} },
    source_id: "src-a",
    source_name: "airport-a",
    selected: false,
  },
];

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function installDom() {
  const window = new Window({ url: "http://127.0.0.1/nodes" });
  const assign = [
    "window",
    "document",
    "navigator",
    "location",
    "history",
    "HTMLElement",
    "HTMLAnchorElement",
    "HTMLButtonElement",
    "HTMLInputElement",
    "HTMLSelectElement",
    "Node",
    "Element",
    "DocumentFragment",
    "Event",
    "CustomEvent",
    "MouseEvent",
    "KeyboardEvent",
    "MutationObserver",
    "getComputedStyle",
    "requestAnimationFrame",
    "cancelAnimationFrame",
    "localStorage",
    "sessionStorage",
    "DOMException",
    "AbortController",
    "AbortSignal",
  ];
  for (const key of assign) {
    if (window[key] === undefined) continue;
    try {
      globalThis[key] = window[key];
    } catch {
      Object.defineProperty(globalThis, key, {
        configurable: true,
        writable: true,
        value: window[key],
      });
    }
  }
  for (const key of ["window", "document", "self"]) {
    try {
      globalThis[key] = key === "self" ? window : window[key];
    } catch {
      Object.defineProperty(globalThis, key, {
        configurable: true,
        writable: true,
        value: key === "self" ? window : window[key],
      });
    }
  }
  document.body.innerHTML = '<div id="root"></div>';
  return window;
}

function mockFetch() {
  let delayBatchCalls = 0;
  const fetchImpl = async (input, init) => {
    const url = String(input);
    if (url.includes("/api/nodes/delay-batch")) {
      delayBatchCalls += 1;
      const signal = init?.signal;
      return await new Promise((resolve, reject) => {
        const timer = setTimeout(() => {
          resolve(
            jsonResponse({
              count: 3,
              results: [
                { node_id: "n-jp", ok: true, delay_ms: 48 },
                { node_id: "n-us", ok: false, error: "超时" },
                { node_id: "n-hk", ok: true, delay_ms: 20 },
              ],
            }),
          );
        }, 2500);
        const onAbort = () => {
          clearTimeout(timer);
          const err = new Error("Aborted");
          err.name = "AbortError";
          reject(err);
        };
        if (signal?.aborted) {
          onAbort();
          return;
        }
        signal?.addEventListener("abort", onAbort, { once: true });
      });
    }
    if (url.includes("/api/nodes") && !url.includes("/delay") && !url.includes("/rank") && !url.includes("/unlock")) {
      return jsonResponse({ nodes: NODES });
    }
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: true, message: "running" },
        selected: "n-jp",
        selected_node: { id: "n-jp", name: "东京 日本", type: "vless", config: {} },
        port: 52183,
        revision: 1,
        sources: 2,
      });
    }
    if (url.includes("/api/import/candidates")) {
      return jsonResponse({
        candidates: [
          {
            id: "c1",
            label: "Clash Verge",
            path: "C:\\\\clash\\\\config.yaml",
            supported: true,
            node_count: 3,
            location: "本地",
          },
        ],
      });
    }
    if (url.includes("/api/desktop/session")) {
      return jsonResponse({ restore_core_on_launch: false, advanced_features: false });
    }
    if (url.includes("/api/desktop/setup")) {
      return jsonResponse({ windows: true, needs_init: false, core: "missing" });
    }
    if (url.includes("/api/desktop/shortcut")) {
      return jsonResponse({ windows: true, present: false });
    }
    return jsonResponse({});
  };
  globalThis.fetch = fetchImpl;
  if (globalThis.window) globalThis.window.fetch = fetchImpl;
  return {
    delayBatchCalls: () => delayBatchCalls,
  };
}

async function waitFor(predicate, timeoutMs = 5000, label = "condition") {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (predicate()) return;
    await new Promise((r) => setTimeout(r, 40));
  }
  throw new Error(`timed out waiting for ${label}: ${(document.body.textContent || "").slice(0, 240)}`);
}

function selectByLabel(label) {
  const el = document.querySelector(`select[aria-label="${label}"]`);
  if (!el) throw new Error(`missing select ${label}`);
  return el;
}

function setSelect(label, value) {
  const el = selectByLabel(label);
  el.value = value;
  el.dispatchEvent(new Event("change", { bubbles: true }));
}

const NODE_NAMES = ["东京 日本", "纽约 美国", "香港 01"];

function visibleNodeNames() {
  return [...document.querySelectorAll("[data-node-name]")].map((el) => el.getAttribute("data-node-name") || "");
}

function clickButton(text) {
  const btn = [...document.querySelectorAll("button")].find((b) => (b.textContent || "").includes(text));
  if (!btn) throw new Error(`missing button ${text}`);
  btn.click();
  return btn;
}

const window = installDom();
const fetchState = mockFetch();

const errors = [];
window.addEventListener("error", (ev) => {
  errors.push(String(ev.error || ev.message || ev));
});
const origError = console.error;
console.error = (...args) => {
  errors.push(args.map(String).join(" "));
  origError(...args);
};

let reactRoot;
const vite = await createServer({
  root,
  server: { middlewareMode: true },
  appType: "custom",
  logLevel: "error",
});

try {
  const { fetchLatencyLabelsForNodeIds, isAbortError } = await vite.ssrLoadModule("/src/lib/delayBatch.ts");
  const { nodeUiState, nodeMatchesStateFilter } = await vite.ssrLoadModule("/src/lib/nodeStatus.ts");
  const { sortNodeRows, parseDelayMs } = await vite.ssrLoadModule("/src/lib/nodeList.ts");

  if (parseDelayMs("42 ms") !== 42) throw new Error("parseDelayMs should read ms labels");
  if (parseDelayMs("超时") != null) throw new Error("timeout labels are not numeric delays");

  const current = nodeUiState(NODES[0], { alive: true });
  const pending = nodeUiState(NODES[0], { alive: false });
  const testing = nodeUiState(NODES[1], { alive: true, testing: true });
  const timeout = nodeUiState(NODES[1], { alive: true, latency: "超时" });
  const untested = nodeUiState(NODES[2], { alive: true });
  if (current.key !== "current" || pending.key !== "pending") throw new Error("selected node states");
  if (testing.key !== "testing" || timeout.key !== "timeout" || untested.key !== "untested") {
    throw new Error("delay/testing node states");
  }
  if (!nodeMatchesStateFilter(NODES[2], "untested", { alive: true })) {
    throw new Error("untested filter should match untested nodes");
  }
  if (nodeMatchesStateFilter(NODES[0], "untested", { alive: true })) {
    throw new Error("current node should not match untested");
  }

  const byName = sortNodeRows(NODES, "name", {});
  const expectedByName = [...NODES].sort((a, b) => a.node.name.localeCompare(b.node.name, "zh")).map((r) => r.node.id);
  if (byName.map((r) => r.node.id).join("|") !== expectedByName.join("|")) {
    throw new Error(`name sort order ${byName.map((r) => r.node.id).join("|")}`);
  }
  const byDelay = sortNodeRows(NODES, "delay", { "n-hk": "20 ms", "n-jp": "48 ms", "n-us": "超时" });
  if (byDelay.map((r) => r.node.id).join("|") !== "n-hk|n-jp|n-us") {
    throw new Error(`delay sort order ${byDelay.map((r) => r.node.id).join("|")}`);
  }
  const bySource = sortNodeRows(NODES, "source", {});
  if (bySource[0].source_name !== "airport-a" || bySource[2].source_name !== "airport-b") {
    throw new Error("source sort should group airport-a before airport-b");
  }

  const ac = new AbortController();
  const hung = fetchLatencyLabelsForNodeIds(
    ["n-jp", "n-us"],
    async (_ids, _c, signal) =>
      new Promise((resolve, reject) => {
        const t = setTimeout(() => resolve({ results: [{ node_id: "n-jp", ok: true, delay_ms: 10 }] }), 2000);
        signal?.addEventListener("abort", () => {
          clearTimeout(t);
          const err = new Error("Aborted");
          err.name = "AbortError";
          reject(err);
        });
      }),
    8,
    undefined,
    { signal: ac.signal },
  );
  setTimeout(() => ac.abort(), 30);
  let aborted = false;
  try {
    await hung;
  } catch (err) {
    aborted = isAbortError(err);
  }
  if (!aborted) throw new Error("batch helper should abort");

  const { ThemeProvider } = await vite.ssrLoadModule("/src/theme/ThemeProvider.tsx");
  const { default: App } = await vite.ssrLoadModule("/src/App.tsx");

  const rootEl = document.getElementById("root");
  reactRoot = createRoot(rootEl);
  reactRoot.render(
    React.createElement(
      React.StrictMode,
      null,
      React.createElement(
        MemoryRouter,
        { initialEntries: ["/nodes"] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );

  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("东京 日本") && text.includes("当前出口") && text.includes("全部节点");
  }, 5000, "nodes page with sample nodes");

  let text = document.body.textContent || "";
  if (!text.includes("当前出口") || !text.includes("从 Clash 导入") || !text.includes("配置连接方式")) {
    throw new Error("current-exit bar is missing Clash import or connection mode");
  }
  if (text.includes("从 Clash 配置导入") && text.includes("导入此配置")) {
    throw new Error("Clash import should stay collapsed until the current-exit entry is opened");
  }
  const headerCells = [...document.querySelectorAll("table thead th")].map((el) => (el.textContent || "").trim());
  if (!document.querySelector("table") || !headerCells.includes("节点") || !headerCells.includes("地区") || !headerCells.includes("延迟")) {
    throw new Error("nodes table is missing redesigned columns");
  }
  if (!text.includes("vless") || !text.includes("airport-a")) {
    throw new Error("nodes page lost protocol or source labels");
  }
  if (!text.includes("NF±") || !text.includes("批量测速")) {
    throw new Error("nodes page lost unlock marks or batch tests");
  }
  if (!text.includes("JP") || !text.includes("US") || !text.includes("HK")) {
    throw new Error("nodes page should show region codes");
  }
  if (text.includes("203.0.113.9")) {
    throw new Error("nodes page leaked a node server address");
  }
  if (text.includes("C:\\\\clash\\\\config.yaml") || text.includes("clash\\config.yaml")) {
    throw new Error("nodes page leaked a local Clash config path");
  }
  if (!text.includes("MATCH,REJECT")) {
    throw new Error("nodes footer should mention MATCH,REJECT");
  }

  clickButton("从 Clash 导入");
  await waitFor(() => (document.body.textContent || "").includes("导入此配置"), 2000, "clash import panel");
  text = document.body.textContent || "";
  if (!text.includes("Clash Verge") || !text.includes("导入此配置")) {
    throw new Error("Clash scan import is missing");
  }
  if (text.includes("C:\\\\clash\\\\config.yaml")) {
    throw new Error("expanded Clash import leaked a local path");
  }

  clickButton("配置连接方式");
  await waitFor(() => (document.body.textContent || "").includes("单节点"), 2000, "connection mode panel");

  text = document.body.textContent || "";
  if (!text.includes("人工地区标记")) throw new Error("manual region filter missing");
  if (!text.includes("日本（人工标记）") || !text.includes("美国（人工标记）")) {
    throw new Error("manual region labels should stay separate from measured delay");
  }
  if (text.includes("实测 日本") || text.includes("实测 美国")) {
    throw new Error("region must not be shown as measured delay");
  }

  const stateSelect = selectByLabel("状态");
  const stateLabels = [...stateSelect.options].map((o) => o.textContent);
  for (const label of ["全部状态", "当前使用", "待应用", "测试中", "超时", "未测"]) {
    if (!stateLabels.includes(label)) throw new Error(`missing state filter ${label}`);
  }
  const sortSelect = selectByLabel("排序");
  const sortLabels = [...sortSelect.options].map((o) => o.textContent);
  for (const label of ["延迟从低到高", "名称", "来源"]) {
    if (!sortLabels.some((text) => (text || "").includes(label))) throw new Error(`missing sort ${label}`);
  }

  setSelect("状态", "current");
  await waitFor(() => visibleNodeNames().join("|") === "东京 日本", 2000, "filter current");
  setSelect("状态", "untested");
  await waitFor(
    () => {
      const names = visibleNodeNames();
      return names.includes("纽约 美国") && names.includes("香港 01") && !names.includes("东京 日本");
    },
    2000,
    "filter untested",
  );
  setSelect("状态", "ALL");
  await waitFor(() => visibleNodeNames().includes("东京 日本"), 2000, "clear state filter");

  setSelect("排序", "name");
  await waitFor(() => {
    const names = visibleNodeNames().filter((n) => ["东京 日本", "纽约 美国", "香港 01"].includes(n));
    return names.length === 3;
  }, 2000, "sort by name");
  setSelect("排序", "source");
  await waitFor(() => (document.body.textContent || "").includes("来源"), 2000, "sort by source");

  clickButton("批量测速");
  await waitFor(() => (document.body.textContent || "").includes("停止测速"), 2000, "stop control");
  if (fetchState.delayBatchCalls() < 1) throw new Error("batch delay request was not started");
  clickButton("停止测速");
  await waitFor(() => (document.body.textContent || "").includes("已停止批量测速"), 3000, "batch stopped");
  if ((document.body.textContent || "").includes("停止测速")) {
    throw new Error("stop control should hide after batch stops");
  }

  if (errors.find((e) => e.includes("Cannot read properties"))) {
    throw new Error(errors.join(" | "));
  }
  console.log("nodes page A3 filters, sort, stop, clash import, and region/delay split ok");
} catch (err) {
  console.error(err);
  process.exitCode = 1;
} finally {
  try {
    reactRoot?.unmount();
  } catch {}
  await vite.close();
  window.close();
  process.exit(process.exitCode ?? 0);
}

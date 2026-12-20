/**
 * A6: /speedtest splits batch latency and bandwidth, supports per-row retry/stop,
 * never auto-switches exit, warns about temporary routing, and does not request
 * residential slots while advanced features are off.
 */
import { createServer } from "vite";
import { Window } from "happy-dom";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import * as React from "react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function installDom() {
  const window = new Window({ url: "http://127.0.0.1/speedtest" });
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
    "AbortController",
    "AbortSignal",
    "DOMException",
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

const requested = [];
let hangDelay = false;
let hangBandwidth = false;

function abortError() {
  const err = new Error("aborted");
  err.name = "AbortError";
  return err;
}

function mockFetch() {
  const fetchImpl = async (input, init = {}) => {
    const url = String(input);
    requested.push({ url, method: (init.method || "GET").toUpperCase() });
    const signal = init.signal;
    if (signal?.aborted) throw abortError();

    if (url.includes("/api/residential/slots")) {
      throw new Error("speedtest must not request residential slots while advanced is off");
    }
    if (url.includes("/api/benchmark/switch-relay") || url.includes("/api/select") || url.includes("/api/route")) {
      throw new Error(`speedtest must not change exit: ${url}`);
    }
    if (url.includes("/api/nodes") && !url.includes("/delay") && !url.includes("/bandwidth") && !url.includes("/rank") && !url.includes("/unlock")) {
      return jsonResponse({
        nodes: [
          {
            source_id: "s1",
            source_name: "airport1",
            selected: true,
            node: { id: "n1", name: "新加坡 01", type: "ss", config: {} },
          },
          {
            source_id: "s1",
            source_name: "airport1",
            selected: false,
            node: { id: "n2", name: "日本 01", type: "ss", config: {} },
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
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: false, message: "stopped" },
        selected: "n1",
        port: 52183,
        revision: 1,
        sources: 1,
      });
    }
    if (url.includes("/api/nodes/delay-batch")) {
      if (hangDelay) {
        await new Promise((resolve, reject) => {
          const t = setTimeout(() => resolve(undefined), 8000);
          signal?.addEventListener("abort", () => {
            clearTimeout(t);
            reject(abortError());
          });
        });
      }
      return jsonResponse({
        count: 2,
        results: [
          { node_id: "n1", ok: true, delay_ms: 48 },
          { node_id: "n2", ok: false, error: "timeout" },
        ],
      });
    }
    if (url.includes("/bandwidth")) {
      if (hangBandwidth) {
        await new Promise((resolve, reject) => {
          const t = setTimeout(() => resolve(undefined), 8000);
          signal?.addEventListener("abort", () => {
            clearTimeout(t);
            reject(abortError());
          });
        });
      }
      const id = url.includes("/n2/") ? "n2" : "n1";
      if (id === "n2") {
        return jsonResponse({ node_id: "n2", ok: false, error: "bandwidth_sample_failed:reset" });
      }
      return jsonResponse({ node_id: "n1", ok: true, speed_mb_s: 86.4, route_restored: true });
    }
    return jsonResponse({});
  };
  globalThis.fetch = fetchImpl;
  if (globalThis.window) globalThis.window.fetch = fetchImpl;
}

async function waitFor(predicate, timeoutMs = 4000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (predicate()) return;
    await new Promise((r) => setTimeout(r, 40));
  }
  throw new Error(`timed out: ${(document.body.textContent || "").slice(0, 240)}`);
}

function clickButton(label) {
  const buttons = [...document.querySelectorAll("button")];
  const btn = buttons.find((b) => (b.textContent || "").trim() === label);
  if (!btn) throw new Error(`missing button ${label}`);
  btn.click();
}

const window = installDom();
mockFetch();

let reactRoot;
const vite = await createServer({
  root,
  server: { middlewareMode: true },
  appType: "custom",
  logLevel: "error",
});

try {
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
        { initialEntries: ["/speedtest"] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );

  await waitFor(() => (document.body.textContent || "").includes("批量延迟测速"));
  await waitFor(() => (document.body.textContent || "").includes("新加坡 01"));
  const text = document.body.textContent || "";
  for (const needle of [
    "批量带宽测速",
    "临时切换测试路由",
    "不会自动更改当前已生效的出口节点",
    "测延迟",
    "测带宽",
    "新加坡 01",
    "未测",
    "状态说明",
  ]) {
    if (!text.includes(needle)) throw new Error(`missing ${needle}`);
  }
  if (requested.some((r) => r.url.includes("/api/residential/slots"))) {
    throw new Error("requested residential slots while advanced is off");
  }
  const tableWrap = document.querySelector("[data-speedtest-table]");
  const table = tableWrap?.querySelector("table");
  if (!tableWrap || !table) throw new Error("missing speedtest table");
  if ((table.className || "").includes("min-w-") || (tableWrap.className || "").includes("overflow-x-auto")) {
    throw new Error("speedtest table must stay inside the content width without horizontal overflow");
  }
  if (!(table.className || "").includes("table-fixed")) {
    throw new Error("speedtest table should use fixed layout so columns fit the content width");
  }

  hangDelay = true;
  clickButton("批量延迟测速");
  await waitFor(() => (document.body.textContent || "").includes("停止测速"));
  clickButton("停止测速");
  await waitFor(() => !(document.body.textContent || "").includes("停止测速"));
  hangDelay = false;

  clickButton("批量延迟测速");
  await waitFor(() => (document.body.textContent || "").includes("48 ms"));
  await waitFor(() => (document.body.textContent || "").includes("重试延迟"));

  clickButton("批量带宽测速");
  await waitFor(() => (document.body.textContent || "").includes("86.4 MB/s"));
  await waitFor(() => (document.body.textContent || "").includes("重试带宽"));
  await waitFor(() => (document.body.textContent || "").includes("失败"));

  if (requested.some((r) => r.url.includes("/api/benchmark/switch-relay") || r.url.includes("/api/select"))) {
    throw new Error("finishing a test changed the exit");
  }
  if (requested.some((r) => r.url.includes("/api/residential/slots"))) {
    throw new Error("requested residential slots after tests");
  }
  console.log("speedtest page split tests, stop, retry, and advanced gate ok");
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

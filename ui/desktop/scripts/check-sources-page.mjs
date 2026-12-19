/**
 * UI regression: sources page refresh-all, failed retry, skip details, masked URLs.
 */
import { createServer } from "vite";
import { Window } from "happy-dom";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import * as React from "react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const SECRET = "sources-page-token-must-stay-hidden";

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function installDom() {
  const window = new Window({ url: "http://127.0.0.1/sources" });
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

const calls = [];

function mockSources() {
  return [
    {
      id: "s-ok",
      name: "airport",
      kind: "url",
      fetch_via: "route",
      interval: 0,
      updated_at: "2026-12-20T02:00:00Z",
      nodes: [{ id: "n1", name: "hk", type: "ss", config: {} }],
    },
    {
      id: "s-skip",
      name: "airport2",
      kind: "url",
      fetch_via: "direct",
      interval: 0,
      updated_at: "2026-12-20T02:01:00Z",
      nodes: [{ id: "n2", name: "jp", type: "ss", config: {} }],
      skipped: [
        { index: 2, name: "dup-node", type: "ss", kind: "duplicate", reason: "与节点 hk 重复，已去重" },
        { index: 3, name: "bad-port", type: "ss", kind: "invalid", reason: "节点端口无效" },
        { index: 4, name: "snell-node", type: "snell", kind: "unsupported", reason: "节点协议暂不支持" },
      ],
    },
    {
      id: "s-fail",
      name: "backup-sub",
      kind: "url",
      fetch_via: "route",
      interval: 0,
      error: "订阅下载失败：连接超时",
      updated_at: "2026-12-20T02:02:00Z",
      nodes: [{ id: "n3", name: "us", type: "ss", config: {} }],
    },
  ];
}

function mockFetch() {
  const fetchImpl = async (input, init = {}) => {
    const url = String(input);
    const method = String(init.method || "GET").toUpperCase();
    const body = typeof init.body === "string" ? init.body : "";
    calls.push({ url, method, body });
    if (url.includes("/api/sources/refresh-all") && method === "POST") {
      return jsonResponse({
        count: 3,
        refreshed: [
          { id: "s-ok", name: "airport", ok: true },
          { id: "s-skip", name: "airport2", ok: true },
          { id: "s-fail", name: "backup-sub", ok: false, error: "订阅下载失败：连接超时" },
        ],
      });
    }
    if (url.includes("/update") && method === "POST") {
      return jsonResponse({ error: "订阅默认经链路抓取，但核心未运行或尚无链路" }, 400);
    }
    if (url.includes("/api/sources") && method === "GET") {
      return jsonResponse({ sources: mockSources() });
    }
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: false, message: "stopped" },
        selected: "",
        port: 52183,
        revision: 1,
        sources: 3,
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
}

async function waitFor(predicate, timeoutMs = 4000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (predicate()) return;
    await new Promise((r) => setTimeout(r, 50));
  }
  throw new Error("timed out waiting for sources page");
}

function buttonByText(text) {
  return [...document.querySelectorAll("button")].find((el) => (el.textContent || "").includes(text));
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
        { initialEntries: ["/sources"] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );

  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("来源") && text.includes("airport") && text.includes("全部刷新") && text.includes("重试");
  });

  let text = document.body.textContent || "";
  if (!text.includes("编辑") || !text.includes("经链路") || !text.includes("直连")) {
    throw new Error("sources page lost edit or fetch-mode display");
  }
  if (!text.includes("订阅链接已隐藏")) {
    throw new Error("subscription URL is not masked on the sources list");
  }
  if (text.includes(SECRET) || text.includes("https://")) {
    throw new Error("sources page rendered a subscription URL");
  }
  if (!buttonByText("更新")) {
    throw new Error("successful subscription row is missing the update action");
  }

  const expandBtn = [...document.querySelectorAll("button")].find((el) => (el.textContent || "").includes("airport2"));
  if (!expandBtn) throw new Error("skippable source row missing");
  expandBtn.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
  await waitFor(() => {
    const body = document.body.textContent || "";
    return body.includes("重复") && body.includes("参数") && body.includes("原因");
  });
  text = document.body.textContent || "";
  if (!text.includes("与节点 hk 重复") || !text.includes("节点端口无效") || !text.includes("节点协议暂不支持")) {
    throw new Error("skip details did not expand duplicate / invalid / reason rows");
  }

  const retryBtn = buttonByText("重试");
  if (!retryBtn) throw new Error("failed source row is missing retry");
  retryBtn.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
  await waitFor(() => calls.some((c) => c.url.includes("/api/sources/s-fail/update") && c.method === "POST"));
  const retryCall = calls.find((c) => c.url.includes("/api/sources/s-fail/update"));
  if (!retryCall || retryCall.body.includes("direct")) {
    throw new Error(`retry must keep stored fetch mode, body=${retryCall?.body}`);
  }

  const refreshAllBtn = buttonByText("全部刷新");
  if (!refreshAllBtn) throw new Error("refresh-all button missing");
  refreshAllBtn.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
  await waitFor(() => calls.some((c) => c.url.includes("/api/sources/refresh-all") && c.method === "POST"));
  const refreshCall = calls.find((c) => c.url.includes("/api/sources/refresh-all"));
  if (!refreshCall || refreshCall.body.includes("direct")) {
    throw new Error(`refresh-all must not request direct fetch, body=${refreshCall?.body}`);
  }

  text = document.body.textContent || "";
  if (text.includes(SECRET) || /https?:\/\//.test(text)) {
    throw new Error("sources page leaked a URL after refresh actions");
  }
  console.log("sources page refresh-all, retry, skip details, and masked URLs ok");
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

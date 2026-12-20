/**
 * UI regression: overview separates the running chain from the selected node,
 * shows a pending-apply banner, and keeps proxy credentials off the page.
 */
import { createServer } from "vite";
import { Window } from "happy-dom";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import * as React from "react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const SECRET_USER = "overview-user-must-not-render";
const SECRET_PASS = "overview-pass-must-not-render";

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function installDom() {
  const window = new Window({ url: "http://127.0.0.1/overview" });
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

const copied = [];
let proxyURLPosts = 0;

function mockFetch() {
  const fetchImpl = async (input, init) => {
    const url = String(input);
    const method = String(init?.method || "GET").toUpperCase();
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: true, message: "running", version: "v1.19.0" },
        selected: "n2",
        selected_node: { id: "n2", name: "东京 01", type: "vless", config: {} },
        port: 17890,
        revision: 4,
        sources: 2,
        pending_apply: true,
        applied_selected: "n1",
        applied_hops: [{ id: "n1", name: "新加坡 01", type: "ss", source_name: "airport1", role: "exit" }],
        masked_socks_url: "socks5h://***@127.0.0.1:17890",
        masked_http_url: "http://***@127.0.0.1:17890",
      });
    }
    if (url.includes("/api/proxy-url")) {
      if (method !== "POST") {
        return jsonResponse({ error: "method not allowed" }, 405);
      }
      proxyURLPosts += 1;
      return jsonResponse({
        proxy_url: `socks5h://${SECRET_USER}:${SECRET_PASS}@127.0.0.1:17890`,
        http_proxy_url: `http://${SECRET_USER}:${SECRET_PASS}@127.0.0.1:17890`,
      });
    }
    if (url.includes("/api/desktop/session")) {
      return jsonResponse({ restore_core_on_launch: false, advanced_features: false });
    }
    if (url.includes("/api/desktop/setup")) {
      return jsonResponse({ windows: true, needs_init: false, core: "missing" });
    }
    if (url.includes("/api/desktop/shortcut")) {
      return jsonResponse({ windows: true, present: false, owned: false });
    }
    if (url.includes("/api/apply") || url.includes("/api/start") || url.includes("/api/stop") || url.includes("/api/init")) {
      return jsonResponse({ ok: true });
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
  throw new Error("timed out waiting for overview page to render");
}

const window = installDom();
mockFetch();
Object.defineProperty(globalThis.navigator, "clipboard", {
  configurable: true,
  value: {
    writeText: async (text) => {
      copied.push(String(text));
    },
  },
});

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
        { initialEntries: ["/overview"] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );

  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("概览") && text.includes("实际运行链路") && text.includes("已选目标节点");
  });
  await new Promise((r) => setTimeout(r, 200));

  const text = document.body.textContent || "";
  const required = [
    "WINDOWS · 首次设置",
    "立即应用",
    "新加坡 01",
    "东京 01",
    "SOCKS5",
    "HTTP",
    "socks5h://***@127.0.0.1:17890",
    "http://***@127.0.0.1:17890",
    "初始化本地配置",
    "导入来源",
    "选择节点",
    "应用并启动",
    "检查连接",
  ];
  for (const item of required) {
    if (!text.includes(item)) {
      throw new Error(`overview missing ${JSON.stringify(item)}: ${text.slice(0, 400)}`);
    }
  }
  if (text.includes("P10-01") || text.includes("工作台")) {
    throw new Error("overview switched to a held dashboard layout");
  }
  if (text.includes(SECRET_USER) || text.includes(SECRET_PASS)) {
    throw new Error("overview rendered plaintext proxy credentials before copy");
  }
  if (proxyURLPosts !== 0) {
    throw new Error("overview fetched proxy credentials without an explicit copy");
  }

  const copyButtons = [...document.querySelectorAll("button")].filter((el) => (el.textContent || "").trim() === "复制地址");
  if (copyButtons.length < 2) {
    throw new Error(`expected SOCKS5 and HTTP copy buttons, got ${copyButtons.length}`);
  }
  copyButtons[0].dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
  await waitFor(() => copied.length > 0 && proxyURLPosts > 0);
  if (!copied[0].includes(SECRET_PASS)) {
    throw new Error("explicit copy did not write the plaintext proxy URL");
  }
  const after = document.body.textContent || "";
  if (after.includes(SECRET_PASS) || after.includes(SECRET_USER)) {
    throw new Error("overview rendered plaintext proxy credentials after copy");
  }
  console.log("overview page shows pending apply, masked proxy rows, and copy-only plaintext");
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

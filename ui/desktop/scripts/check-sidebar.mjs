/**
 * UI regression: shared sidebar IA, advanced-only 住宅槽, footer links, status dot.
 * Reverse: 高级关闭时不得出现住宅槽；不得把工作台/客户端/运行记录/凭据做成一级导航。
 */
import { createServer } from "vite";
import { Window } from "happy-dom";
import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import * as React from "react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const sidebarSrc = readFileSync(resolve(root, "src/components/Sidebar.tsx"), "utf8");
const appSrc = readFileSync(resolve(root, "src/App.tsx"), "utf8");

const PRIMARY = ["概览", "来源", "节点", "测速", "链路", "环境", "AI 账号", "连接", "诊断"];
const FOOTER = ["外观与配色", "更新记录", "关于"];
const FORBIDDEN_NAV = ["工作台", "客户端管理", "运行记录", "凭据保管", "凭据管理"];

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function installDom(url) {
  const window = new Window({ url });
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

function mockFetch(advanced) {
  const fetchImpl = async (input) => {
    const url = String(input);
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: true, message: "running", version: "v1.19.34" },
        selected: "",
        port: 50390,
        revision: 1,
        sources: 0,
      });
    }
    if (url.includes("/api/desktop/session")) {
      return jsonResponse({ restore_core_on_launch: false, advanced_features: advanced });
    }
    if (url.includes("/api/desktop/setup")) {
      return jsonResponse({ windows: true, needs_init: false, core: "verified" });
    }
    if (url.includes("/api/desktop/shortcut")) {
      return jsonResponse({ windows: true, present: false, owned: false });
    }
    if (url.includes("/changelog.md")) {
      return new Response("# UI\n", { status: 200, headers: { "Content-Type": "text/markdown" } });
    }
    if (url.includes("/api/desktop/app")) {
      return jsonResponse({
        app_version: "0.1.0",
        goos: "windows",
        goarch: "amd64",
        core_compat: "v1.19.34",
      });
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
  const snippet = (globalThis.document?.body?.textContent || "").slice(0, 240);
  throw new Error(`timed out waiting for sidebar render: ${snippet}`);
}

function navLabels() {
  const nav = document.querySelector('nav[aria-label="主导航"]');
  if (!nav) throw new Error("missing 主导航");
  return [...nav.querySelectorAll("a")].map((el) => (el.textContent || "").replace(/\s+/g, " ").trim());
}

async function renderPath(vite, path, advanced) {
  const window = installDom(`http://127.0.0.1${path}`);
  mockFetch(advanced);
  const { ThemeProvider } = await vite.ssrLoadModule("/src/theme/ThemeProvider.tsx");
  const { default: App } = await vite.ssrLoadModule("/src/App.tsx");
  const rootEl = document.getElementById("root");
  const reactRoot = createRoot(rootEl);
  reactRoot.render(
    React.createElement(
      React.StrictMode,
      null,
      React.createElement(
        MemoryRouter,
        { initialEntries: [path] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );
  return { window, reactRoot };
}

if (!sidebarSrc.includes("advanced: true") || !sidebarSrc.includes("!item.advanced || advanced")) {
  throw new Error("sidebar must hide 住宅槽 unless 高级 is on");
}
if (sidebarSrc.includes("DIRECT") || appSrc.includes("MATCH,DIRECT")) {
  throw new Error("sidebar must not introduce DIRECT fallback");
}
for (const label of FORBIDDEN_NAV) {
  if (sidebarSrc.includes(`label: "${label}"`)) {
    throw new Error(`sidebar must not add top-level ${label}`);
  }
}

const vite = await createServer({
  root,
  server: { middlewareMode: true },
  appType: "custom",
  logLevel: "error",
});

let closed;
try {
  closed = await renderPath(vite, "/overview", false);
  await waitFor(() => {
    try {
      const labels = navLabels();
      return labels.some((item) => item.includes("概览")) && labels.some((item) => item.includes("AI 账号"));
    } catch {
      return false;
    }
  });
  await waitFor(() => (document.body.textContent || "").includes("运行中"));

  const closedLabels = navLabels();
  for (const label of PRIMARY) {
    if (!closedLabels.some((item) => item.includes(label))) {
      throw new Error(`default sidebar missing ${label}: ${closedLabels.join(" | ")}`);
    }
  }
  if (closedLabels.some((item) => item.includes("住宅槽"))) {
    throw new Error("住宅槽 must stay hidden while 高级 is off");
  }
  const closedText = document.body.textContent || "";
  for (const label of FOOTER) {
    if (!closedText.includes(label)) throw new Error(`sidebar footer missing ${label}`);
  }
  if (!closedText.includes("SOCKS5 / HTTP") || !closedText.includes("proxyctl")) {
    throw new Error("sidebar missing brand");
  }
  if (closedText.includes("socks5h://") && closedText.includes("@") && /socks5h:\/\/[^:*]+:[^@]+@/.test(closedText)) {
    throw new Error("sidebar leaked plaintext proxy credentials");
  }
  closed.reactRoot.unmount();
  closed.window.close();

  closed = await renderPath(vite, "/overview", true);
  await waitFor(() => {
    try {
      return navLabels().some((item) => item.includes("住宅槽"));
    } catch {
      return false;
    }
  });
  const openLabels = navLabels();
  if (!openLabels.some((item) => item.includes("住宅槽") && item.includes("高级"))) {
    throw new Error(`advanced sidebar must mark 住宅槽 as 高级: ${openLabels.join(" | ")}`);
  }
  const overviewIndex = openLabels.findIndex((item) => item.includes("概览"));
  const slotsIndex = openLabels.findIndex((item) => item.includes("住宅槽"));
  const sourcesIndex = openLabels.findIndex((item) => item.includes("来源"));
  if (!(overviewIndex === 0 && slotsIndex === 1 && sourcesIndex === 2)) {
    throw new Error(`advanced sidebar order mismatch: ${openLabels.join(" | ")}`);
  }
  closed.reactRoot.unmount();
  closed.window.close();

  closed = await renderPath(vite, "/appearance", false);
  await waitFor(() => (document.body.textContent || "").includes("外观与配色"));
  await waitFor(() => (document.body.textContent || "").includes("跟随系统"));
  const appearance = document.body.textContent || "";
  for (const needle of ["浅色", "深色", "#37352f", "本机桌面控制面"]) {
    if (!appearance.includes(needle)) {
      throw new Error(`appearance page missing ${JSON.stringify(needle)}`);
    }
  }
  console.log("sidebar keeps 12-page IA, hides 住宅槽 until 高级, and shows footer plus status");
} catch (err) {
  console.error(err);
  process.exitCode = 1;
} finally {
  try {
    closed?.reactRoot?.unmount();
  } catch {}
  try {
    closed?.window?.close();
  } catch {}
  await vite.close();
  process.exit(process.exitCode ?? 0);
}

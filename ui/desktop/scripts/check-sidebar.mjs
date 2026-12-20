/**
 * UI regression: grouped sidebar IA, top bar, footer, advanced-only 住宅槽.
 * Reverse: 高级关闭时不得出现住宅槽；页脚三项必须能到达外观、关于、更新记录、规则与 DNS。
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
const tokensSrc = readFileSync(resolve(root, "src/theme/tokens.ts"), "utf8");

const GROUPS = ["工作空间", "网络管理", "监控与诊断"];
const PRIMARY = [
  "工作台",
  "AI 账号",
  "运行环境",
  "客户端管理",
  "凭据管理",
  "来源",
  "节点",
  "测速",
  "链路",
  "连接",
  "诊断",
  "运行记录",
];
const FOOTER = ["运行与保护", "外观切换", "帮助与关于"];
const OLD_PRIMARY = ["概览"];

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
  try {
    localStorage.removeItem("proxyctl-ui-sidebar-collapsed");
  } catch {
    /* ignore */
  }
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
    if (url.includes("/api/ai-accounts/clients")) {
      return jsonResponse({ clients: [] });
    }
    if (url.includes("/api/ai-accounts/workbench")) {
      return jsonResponse({
        account_count: 0,
        bound_count: 0,
        attention_count: 0,
        profile_count: 0,
        frequent_accounts: [],
        recent_records: [],
        records: [],
      });
    }
    if (url.includes("/api/ai-accounts")) {
      return jsonResponse({ accounts: [] });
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
if (!tokensSrc.includes('primary: "#0067c0"') || !tokensSrc.includes('id: "windows"')) {
  throw new Error("windows design tokens must use primary #0067c0");
}
for (const route of ["/workbench", "/clients", "/credentials", "/records", "/rules-dns", "/residential", "/appearance", "/history", "/about", "/overview"]) {
  if (!appSrc.includes(`path="${route}"`)) {
    throw new Error(`App must keep route ${route}`);
  }
}
for (const label of OLD_PRIMARY) {
  if (sidebarSrc.includes(`label: "${label}"`)) {
    throw new Error(`sidebar still uses old label ${label}`);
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
  closed = await renderPath(vite, "/workbench", false);
  await waitFor(() => {
    try {
      const labels = navLabels();
      return labels.some((item) => item.includes("工作台")) && labels.some((item) => item.includes("AI 账号"));
    } catch {
      return false;
    }
  });
  await waitFor(() => (document.body.textContent || "").includes("核心运行中"));

  const closedText = document.body.textContent || "";
  for (const group of GROUPS) {
    if (!closedText.includes(group)) throw new Error(`sidebar missing group ${group}`);
  }
  const closedLabels = navLabels();
  for (const label of PRIMARY) {
    if (!closedLabels.some((item) => item.includes(label))) {
      throw new Error(`default sidebar missing ${label}: ${closedLabels.join(" | ")}`);
    }
  }
  if (closedLabels.some((item) => item.includes("住宅槽"))) {
    throw new Error("住宅槽 must stay hidden while 高级 is off");
  }
  if (closedLabels.some((item) => item.includes("概览"))) {
    throw new Error("sidebar must not keep 概览 as a primary item");
  }
  for (const label of FOOTER) {
    if (!closedText.includes(label)) throw new Error(`sidebar footer missing ${label}`);
  }
  if (!closedText.includes("proxyctl")) {
    throw new Error("sidebar missing brand");
  }
  if (!closedText.includes("工作空间") || !document.querySelector('nav[aria-label="面包屑"]')) {
    throw new Error("top bar missing breadcrumb");
  }
  if (closedText.includes("仅使用模拟数据") || closedText.includes("美国住宅") || closedText.includes("香港 01")) {
    throw new Error("shell copied mock sample data");
  }
  if (closedText.includes("socks5h://") && closedText.includes("@") && /socks5h:\/\/[^:*]+:[^@]+@/.test(closedText)) {
    throw new Error("sidebar leaked plaintext proxy credentials");
  }

  const collapse = [...document.querySelectorAll("button")].find((el) => (el.getAttribute("aria-label") || "") === "切换侧栏");
  if (!collapse) throw new Error("top bar missing sidebar collapse");
  collapse.dispatchEvent(new MouseEvent("click", { bubbles: true }));
  await waitFor(() => !document.querySelector('[data-testid="app-sidebar"]'));
  const expand = [...document.querySelectorAll("button")].find((el) => (el.getAttribute("aria-label") || "") === "切换侧栏");
  if (!expand) throw new Error("collapsed shell lost the expand control");
  expand.dispatchEvent(new MouseEvent("click", { bubbles: true }));
  await waitFor(() => !!document.querySelector('[data-testid="app-sidebar"]'));

  const helpBtn = [...document.querySelectorAll("button")].find((el) => (el.textContent || "").includes("帮助与关于"));
  if (!helpBtn) throw new Error("missing 帮助与关于");
  helpBtn.dispatchEvent(new MouseEvent("click", { bubbles: true }));
  await waitFor(() => (document.body.textContent || "").includes("更新记录") && (document.body.textContent || "").includes("规则与 DNS"));
  const aboutLink = [...document.querySelectorAll("a")].find((el) => (el.textContent || "").trim() === "关于");
  const historyLink = [...document.querySelectorAll("a")].find((el) => (el.textContent || "").includes("更新记录"));
  const rulesLink = [...document.querySelectorAll("a")].find((el) => (el.textContent || "").includes("规则与 DNS"));
  if (!aboutLink || aboutLink.getAttribute("href") !== "/about") throw new Error("帮助与关于 must keep 关于 reachable");
  if (!historyLink || historyLink.getAttribute("href") !== "/history") throw new Error("帮助与关于 must keep 更新记录 reachable");
  if (!rulesLink || rulesLink.getAttribute("href") !== "/rules-dns") throw new Error("规则与 DNS must stay reachable");

  const appearanceBtn = [...document.querySelectorAll("button")].find((el) => (el.textContent || "").includes("外观切换"));
  if (!appearanceBtn) throw new Error("missing 外观切换");

  const protectionBtn = [...document.querySelectorAll("button")].find((el) => (el.textContent || "").includes("运行与保护"));
  if (!protectionBtn) throw new Error("missing 运行与保护");
  protectionBtn.dispatchEvent(new MouseEvent("click", { bubbles: true }));
  await waitFor(() => (document.body.textContent || "").includes("MATCH,REJECT") && (document.body.textContent || "").includes("127.0.0.1:50390"));
  const protectionText = document.body.textContent || "";
  if (/socks5h:\/\/[^:*]+:[^@]+@/.test(protectionText) || protectionText.includes("socks5h://user")) {
    throw new Error("运行与保护 leaked plaintext proxy credentials");
  }
  if (!protectionText.includes("命名管道") && !protectionText.includes("Unix socket") && !protectionText.includes("本机通道")) {
    throw new Error("运行与保护 must describe the local control channel");
  }

  closed.reactRoot.unmount();
  closed.window.close();

  closed = await renderPath(vite, "/workbench", true);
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
  const routesIndex = openLabels.findIndex((item) => item.includes("链路"));
  const slotsIndex = openLabels.findIndex((item) => item.includes("住宅槽"));
  if (!(routesIndex >= 0 && slotsIndex === routesIndex + 1)) {
    throw new Error(`advanced sidebar order mismatch: ${openLabels.join(" | ")}`);
  }
  closed.reactRoot.unmount();
  closed.window.close();

  closed = await renderPath(vite, "/appearance", false);
  await waitFor(() => (document.body.textContent || "").includes("外观与配色"));
  closed.reactRoot.unmount();
  closed.window.close();

  closed = await renderPath(vite, "/clients", false);
  await waitFor(() => (document.body.textContent || "").includes("客户端管理") && (document.body.textContent || "").includes("扫描本机"));
  closed.reactRoot.unmount();
  closed.window.close();

  closed = await renderPath(vite, "/credentials", false);
  await waitFor(() => (document.body.textContent || "").includes("凭据管理") && (document.body.textContent || "").includes("会话管理方"));
  const credText = document.body.textContent || "";
  if (credText.includes("password") || credText.includes("登录邮箱：") || document.querySelector('input[type="password"]') || document.querySelector('input[type="email"]')) {
    throw new Error("credentials page leaked secrets");
  }
  closed.reactRoot.unmount();
  closed.window.close();

  closed = await renderPath(vite, "/records", false);
  await waitFor(() => (document.body.textContent || "").includes("运行记录"));
  console.log("sidebar uses grouped IA, hides 住宅槽 until 高级, and keeps footer routes reachable");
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

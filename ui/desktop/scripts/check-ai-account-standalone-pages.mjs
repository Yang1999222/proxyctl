/**
 * UI regression: standalone 客户端管理 / 凭据管理 / 运行记录 pages.
 * Reverse: credentials stay session-owner only; records hide secrets, paths,
 * and full IPs; client scan/detect stays; pages are exportable without this
 * check requiring App/Sidebar routes.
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
const files = [
  "src/pages/ClientsPage.tsx",
  "src/pages/CredentialsPage.tsx",
  "src/pages/RecordsPage.tsx",
  "src/components/ai-accounts/ClientManagementPanel.tsx",
  "src/components/ai-accounts/RunRecordsPanel.tsx",
  "src/lib/aiRunRecords.ts",
];
const sources = files.map((rel) => ({
  rel,
  text: readFileSync(resolve(root, rel), "utf8"),
}));
const joined = sources.map((f) => f.text).join("\n");

const clientsPage = sources.find((f) => f.rel === "src/pages/ClientsPage.tsx")?.text ?? "";
const credentialsPage = sources.find((f) => f.rel === "src/pages/CredentialsPage.tsx")?.text ?? "";
const recordsPage = sources.find((f) => f.rel === "src/pages/RecordsPage.tsx")?.text ?? "";

if (!clientsPage.includes("export function ClientsPage")) {
  throw new Error("ClientsPage must be exported for the /clients shell route");
}
if (!credentialsPage.includes("export function CredentialsPage")) {
  throw new Error("CredentialsPage must be exported for the /credentials shell route");
}
if (!recordsPage.includes("export function RecordsPage")) {
  throw new Error("RecordsPage must be exported for the /records shell route");
}

const required = [
  "客户端管理",
  "扫描本机",
  "独立代理",
  "会话隔离",
  "多实例",
  "凭据管理",
  "会话管理方",
  "登录与保管",
  "请在官方界面完成登录",
  "运行记录",
  "本次会话",
  "只看异常",
  "检查运行环境",
  "记录不含凭据、邮箱、完整 IP 或本地路径",
];
for (const needle of required) {
  if (!joined.includes(needle)) {
    throw new Error(`standalone AI account pages missing required copy: ${needle}`);
  }
}

const forbidden = [
  'type="password"',
  'type="email"',
  "login_email",
  "user-data-dir",
  "browser_dir",
  "profile_path",
  "密码库",
  "password vault",
];
for (const file of sources) {
  for (const needle of forbidden) {
    if (file.text.includes(needle)) {
      throw new Error(`${file.rel} must not collect or display ${needle}`);
    }
  }
}

if (credentialsPage.includes('type="email"') || credentialsPage.includes("login_email") || credentialsPage.includes("access_token")) {
  throw new Error("credentials page must not collect email or tokens");
}

const SECRET_EMAIL = "hidden-login@example.test";
const SECRET_TOKEN = "tok_must_stay_hidden_ai";
const SECRET_IP = "203.0.113.88";
const SECRET_PATH = "C:\\\\Users\\\\hidden\\\\AppData\\\\Claude";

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

const accounts = [
  {
    id: "acc-work",
    name: "工作主账号",
    platform: "claude",
    profile_id: "env-work",
    profile_name: "工作环境 A",
    profile_bound: true,
    launch_method: "claude_desktop",
    launch_ready: false,
    status: "pending_client",
    login_email: SECRET_EMAIL,
    token: SECRET_TOKEN,
    profile_path: SECRET_PATH,
    created_at: "2026-12-20T00:00:00Z",
    updated_at: "2026-12-20T00:00:00Z",
  },
  {
    id: "acc-research",
    name: "产品研究",
    platform: "claude",
    profile_id: "env-research",
    profile_name: "研究环境 B",
    profile_bound: true,
    launch_method: "browser",
    launch_ready: true,
    status: "precheck_ok",
    created_at: "2026-12-20T00:00:00Z",
    updated_at: "2026-12-20T00:00:00Z",
  },
  {
    id: "acc-unbound",
    name: "资料整理",
    platform: "gemini",
    profile_bound: false,
    launch_method: "browser",
    launch_ready: false,
    status: "unbound",
    created_at: "2026-12-20T00:00:00Z",
    updated_at: "2026-12-20T00:00:00Z",
  },
];

const clients = [
  {
    id: "claude_desktop",
    name: "Claude Desktop",
    summary: "官方桌面应用 / 已检测到安装",
    detected: true,
    status: "pending_verify",
    status_label: "待验证",
    launch_allowed: false,
    reason: "未确认独立代理和会话隔离前，无法按指定账号启动。",
    capabilities: [
      { id: "program", label: "程序路径", value: "detected", value_label: "已检测" },
      { id: "independent_proxy", label: "独立代理", value: "pending", value_label: "待验证" },
      { id: "session_isolation", label: "登录会话隔离", value: "pending", value_label: "待验证" },
      { id: "multi_instance", label: "多实例运行", value: "unknown", value_label: "未知" },
    ],
    install_path: SECRET_PATH,
  },
  {
    id: "claude_code",
    name: "Claude Code",
    summary: "CLI 工具 / 未检测到安装",
    detected: false,
    status: "missing",
    status_label: "未检测到",
    launch_allowed: false,
    reason: "在完成客户端检测与能力验证前，暂无法按指定账号启动。",
    capabilities: [
      { id: "program", label: "程序路径", value: "not_detected", value_label: "未检测" },
      { id: "independent_proxy", label: "独立代理", value: "adapting", value_label: "待适配" },
      { id: "session_isolation", label: "登录会话隔离", value: "adapting", value_label: "待适配" },
      { id: "multi_instance", label: "多实例运行", value: "unknown", value_label: "未知" },
    ],
  },
  {
    id: "isolated_browser",
    name: "独立浏览器",
    summary: "Chrome / Edge 隔离配置",
    detected: true,
    status: "available",
    status_label: "可用",
    launch_allowed: true,
    capabilities: [
      { id: "program", label: "程序路径", value: "detected", value_label: "已检测" },
      { id: "independent_proxy", label: "独立代理", value: "available", value_label: "可用" },
      { id: "session_isolation", label: "登录会话隔离", value: "available", value_label: "可用" },
      { id: "multi_instance", label: "多实例运行", value: "available", value_label: "可用" },
    ],
  },
];

const records = [
  {
    id: "run_aaaaaaaaaaaa",
    kind: "blocked_launch",
    status: "blocked",
    title: "启动已拦截",
    reason: `出口不一致 ${SECRET_EMAIL} ${SECRET_TOKEN} ${SECRET_IP} ${SECRET_PATH}`,
    account_id: "acc-work",
    account_name: "工作主账号",
    profile_name: "创作环境 E",
    created_at: "2026-12-21T02:47:00Z",
  },
  {
    id: "run_bbbbbbbbbbbb",
    kind: "start",
    status: "ok",
    title: "独立浏览器已启动",
    account_id: "acc-research",
    account_name: "产品研究",
    profile_name: "日常环境 C",
    created_at: "2026-12-21T02:32:00Z",
  },
];

const calls = { launch: 0, scan: 0 };

function mockFetch() {
  const fetchImpl = async (input, init) => {
    const url = String(input);
    const method = String(init?.method || "GET").toUpperCase();
    if (url.includes("/api/ai-accounts/workbench")) {
      return jsonResponse({
        account_count: 3,
        running_count: 0,
        attention_count: 2,
        bound_count: 2,
        profile_count: 2,
        core_alive: true,
        frequent_accounts: [],
        recent_records: records,
        records,
      });
    }
    if (url.includes("/api/ai-accounts/clients/scan") && method === "POST") {
      calls.scan += 1;
      return jsonResponse({ clients });
    }
    if (url.includes("/api/ai-accounts/clients")) {
      return jsonResponse({ clients });
    }
    if (url.includes("/launch") && method === "POST") {
      calls.launch += 1;
      return jsonResponse({ error: "must not launch from client page" }, 400);
    }
    if (url.includes("/api/ai-accounts") && !url.includes("/api/ai-accounts/")) {
      return jsonResponse({ accounts, core_alive: true });
    }
    if (url.includes("/api/desktop/app")) {
      return jsonResponse({
        app_version: "0.1.0",
        goos: "windows",
        goarch: "amd64",
        manifest_default_url: "",
        core_compat: "v1.19.34",
      });
    }
    return jsonResponse({});
  };
  globalThis.fetch = fetchImpl;
  if (globalThis.window) globalThis.window.fetch = fetchImpl;
}

async function waitFor(predicate, timeoutMs = 8000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (predicate()) return;
    await new Promise((r) => setTimeout(r, 50));
  }
  const text = (document.body.textContent || "").slice(0, 800);
  throw new Error(`timed out waiting for standalone page: ${text}`);
}

function buttons() {
  return [...document.querySelectorAll("button")];
}

function buttonNamed(name) {
  return buttons().find((el) => (el.textContent || "").replace(/\s+/g, " ").trim().includes(name));
}

function click(el) {
  el.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
}

function assertNoSecrets(text, where) {
  for (const secret of [SECRET_EMAIL, SECRET_TOKEN, SECRET_IP, SECRET_PATH, "hidden-login@", "AppData"]) {
    if (text.includes(secret)) {
      throw new Error(`${where} rendered a secret or local path: ${secret}`);
    }
  }
}

async function renderPage(vite, modulePath, exportName, url) {
  const window = installDom(url);
  mockFetch();
  const { ThemeProvider } = await vite.ssrLoadModule("/src/theme/ThemeProvider.tsx");
  const mod = await vite.ssrLoadModule(modulePath);
  const Page = mod[exportName];
  if (typeof Page !== "function") {
    throw new Error(`${exportName} is not exported from ${modulePath}`);
  }
  const rootEl = document.getElementById("root");
  const reactRoot = createRoot(rootEl);
  reactRoot.render(
    React.createElement(
      React.StrictMode,
      null,
      React.createElement(
        MemoryRouter,
        { initialEntries: [url.replace("http://127.0.0.1", "")] },
        React.createElement(ThemeProvider, null, React.createElement(Page)),
      ),
    ),
  );
  return { window, reactRoot };
}

const vite = await createServer({
  root,
  server: { middlewareMode: true },
  appType: "custom",
  logLevel: "error",
});

let closed;
try {
  closed = await renderPage(vite, "/src/pages/ClientsPage.tsx", "ClientsPage", "http://127.0.0.1/clients");
  await waitFor(() => (document.body.textContent || "").includes("Claude Desktop") && (document.body.textContent || "").includes("扫描本机"));
  let text = document.body.textContent || "";
  assertNoSecrets(text, "clients page");
  if (!text.includes("客户端管理") || !text.includes("独立代理") || !text.includes("会话隔离") || !text.includes("多实例")) {
    throw new Error("clients page is missing redesign table columns");
  }
  if (!text.includes("已检测") || !text.includes("未检测") || !text.includes("检查兼容性") || !text.includes("查看限制") || !text.includes("查看环境")) {
    throw new Error("clients page is missing scan results or next actions");
  }
  const beforeScan = calls.scan;
  click(buttonNamed("扫描本机"));
  await waitFor(() => calls.scan > beforeScan && !!(buttonNamed("检查兼容性")));
  click(buttonNamed("检查兼容性"));
  await waitFor(() => (document.body.textContent || "").includes("不会启动程序"));
  if (calls.launch > 0) {
    throw new Error("client compatibility check must not launch a program");
  }
  closed.reactRoot.unmount();
  closed.window.close();

  closed = await renderPage(vite, "/src/pages/CredentialsPage.tsx", "CredentialsPage", "http://127.0.0.1/credentials");
  await waitFor(() => (document.body.textContent || "").includes("工作主账号") && (document.body.textContent || "").includes("会话管理方"));
  text = document.body.textContent || "";
  assertNoSecrets(text, "credentials page");
  if (!text.includes("Claude Desktop") || !text.includes("独立浏览器") || !text.includes("未配置")) {
    throw new Error("credentials page must list session owners only");
  }
  if (!text.includes("Windows 凭据管理器未接入") && !text.includes("Windows 凭据管理器")) {
    throw new Error("credentials page missing vault-not-connected note");
  }
  if (document.querySelector('input[type="password"]') || document.querySelector('input[type="email"]')) {
    throw new Error("credentials page must not collect passwords or email");
  }
  click(buttonNamed("登录与保管"));
  await waitFor(() => (document.body.textContent || "").includes("专属用户目录") && (document.body.textContent || "").includes("未接入"));
  text = document.body.textContent || "";
  assertNoSecrets(text, "credentials custody dialog");
  closed.reactRoot.unmount();
  closed.window.close();

  closed = await renderPage(vite, "/src/pages/RecordsPage.tsx", "RecordsPage", "http://127.0.0.1/records");
  await waitFor(() => (document.body.textContent || "").includes("本次会话") && (document.body.textContent || "").includes("创作环境 E"));
  text = document.body.textContent || "";
  assertNoSecrets(text, "records page");
  if (!text.includes("已拦截") || !text.includes("浏览器已打开，登录待确认") || !text.includes("检查运行环境")) {
    throw new Error("records page missing session results or environment action");
  }
  click(buttonNamed("只看异常"));
  await waitFor(() => (document.body.textContent || "").includes("查看全部") && !(document.body.textContent || "").includes("浏览器已打开"));
  text = document.body.textContent || "";
  if (!text.includes("已拦截")) {
    throw new Error("records exception filter hid the blocked event");
  }
  assertNoSecrets(text, "records exception filter");

  console.log("check-ai-account-standalone-pages: ok");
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

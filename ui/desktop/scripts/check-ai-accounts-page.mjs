/**
 * UI regression: AI accounts page uses in-page tabs and stays free of secrets,
 * login email, tokens, full IPs, and local paths. Claude Desktop / Claude Code
 * per-account launch stays blocked.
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
  "src/pages/AIAccountsPage.tsx",
  "src/components/ai-accounts/AddAccountWizard.tsx",
  "src/components/ai-accounts/AccountDetailDrawer.tsx",
  "src/components/ai-accounts/AccountRowMenu.tsx",
  "src/components/ai-accounts/ClientManagementPanel.tsx",
  "src/components/ai-accounts/AIAccountWorkbench.tsx",
  "src/components/ai-accounts/CredentialCustodyNote.tsx",
  "src/components/ai-accounts/LaunchBlockedDialog.tsx",
  "src/components/ai-accounts/labels.ts",
];
const navFiles = ["src/components/Sidebar.tsx", "src/App.tsx"];

const sources = files.map((rel) => ({
  rel,
  text: readFileSync(resolve(root, rel), "utf8"),
}));
const joined = sources.map((f) => f.text).join("\n");

const required = [
  "请在客户端内确认",
  "全部状态",
  "绑定链路",
  "启动方式",
  "平台",
  "资料",
  "绑定环境",
  "凭据保管",
  "登录状态由官方客户端或独立浏览器数据目录保管",
  "客户端管理",
  "扫描本机",
  "Claude Desktop",
  "Claude Code",
  "独立浏览器",
  "待验证",
  "账号列表",
  "工作台",
  "运行记录",
  "已配置账号",
  "预检",
  "拦截",
  "启动",
  "检查兼容性",
  "记录不含凭据、邮箱、完整 IP 或本地路径",
  "不展示本地路径，也不读取登录邮箱、密码或令牌",
];
for (const needle of required) {
  if (!joined.includes(needle)) {
    throw new Error(`AI accounts UI missing required copy: ${needle}`);
  }
}

const page = sources.find((f) => f.rel === "src/pages/AIAccountsPage.tsx")?.text ?? "";
if (!page.includes("CredentialCustodyNote")) {
  throw new Error("AI accounts page must show the read-only credential custody note");
}
if (!page.includes("ClientManagementPanel")) {
  throw new Error("AI accounts page must mount client management");
}
if (!page.includes("AIAccountWorkbench")) {
  throw new Error("AI accounts page must mount the in-page workbench and run records");
}
if (!page.includes('["list", "账号列表"]') || !page.includes('["custody", "凭据保管"]')) {
  throw new Error("AI accounts page must keep workbench, clients, records, and custody as in-page tabs");
}

for (const rel of navFiles) {
  const text = readFileSync(resolve(root, rel), "utf8");
  if (text.includes("凭据管理") || text.includes("/credentials")) {
    throw new Error(`${rel} must not add a top-level credentials sidebar item`);
  }
  if (text.includes("客户端管理") || text.includes("/clients")) {
    throw new Error(`${rel} must not add a top-level client management sidebar item`);
  }
  if (text.includes("运行记录") || text.includes("/run-records") || text.includes("工作台")) {
    throw new Error(`${rel} must not add a top-level workbench or run-records sidebar item`);
  }
}

const forbidden = [
  'type="password"',
  'type="email"',
  "login_email",
  "user-data-dir",
  "browser_dir",
  "profile_path",
  "C:\\\\",
];
for (const file of sources) {
  for (const needle of forbidden) {
    if (file.text.includes(needle)) {
      throw new Error(`${file.rel} must not collect or display ${needle}`);
    }
  }
}

if (joined.includes("~/proxyctl") || joined.includes("AppData")) {
  throw new Error("AI accounts UI must not display local profile paths");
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

function installDom() {
  const window = new Window({ url: "http://127.0.0.1/ai-accounts" });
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
    id: "acc-chat",
    name: "研究助手",
    platform: "chatgpt",
    profile_id: "env-lab",
    profile_name: "研究环境",
    profile_bound: true,
    chain_name: "实验链路",
    chain_valid: true,
    launch_method: "browser",
    launch_ready: true,
    status: "precheck_ok",
    created_at: "2026-12-20T00:00:00Z",
    updated_at: "2026-12-20T00:00:00Z",
    login_email: SECRET_EMAIL,
    token: SECRET_TOKEN,
    egress_ip: SECRET_IP,
    profile_path: SECRET_PATH,
  },
  {
    id: "acc-claude",
    name: "工作主账号",
    platform: "claude",
    profile_id: "env-work",
    profile_name: "工作环境",
    profile_bound: true,
    chain_name: "工作链路",
    chain_valid: true,
    launch_method: "claude_desktop",
    launch_ready: false,
    status: "pending_client",
    reason: "客户端隔离待验证",
    created_at: "2026-12-20T00:00:00Z",
    updated_at: "2026-12-20T00:00:00Z",
  },
  {
    id: "acc-gemini",
    name: "资料整理",
    platform: "gemini",
    profile_bound: false,
    launch_method: "browser",
    launch_ready: false,
    status: "unbound",
    created_at: "2026-12-20T00:00:00Z",
    updated_at: "2026-12-20T00:00:00Z",
  },
  {
    id: "acc-run",
    name: "日常助理",
    platform: "chatgpt",
    profile_id: "env-daily",
    profile_name: "日常环境",
    profile_bound: true,
    launch_method: "browser",
    launch_ready: true,
    status: "running",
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
    reason: "未确认独立代理和会话隔离前，无法按指定账号启动。可改用独立浏览器。",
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
    kind: "preflight",
    status: "ok",
    title: "完成网络预检",
    account_id: "acc-chat",
    account_name: "研究助手",
    profile_name: "研究环境",
    created_at: new Date(Date.now() - 10 * 60 * 1000).toISOString(),
  },
  {
    id: "run_bbbbbbbbbbbb",
    kind: "blocked_launch",
    status: "blocked",
    title: "启动已拦截",
    reason: "固定落地不可用",
    account_id: "acc-claude",
    account_name: "工作主账号",
    profile_name: "创作环境",
    created_at: new Date(Date.now() - 35 * 60 * 1000).toISOString(),
  },
];

const calls = { launch: [], scan: 0 };

function mockFetch() {
  const fetchImpl = async (input, init) => {
    const url = String(input);
    const method = String(init?.method || "GET").toUpperCase();
    if (url.includes("/api/ai-accounts/workbench")) {
      return jsonResponse({
        account_count: 4,
        running_count: 1,
        attention_count: 2,
        bound_count: 3,
        profile_count: 3,
        core_alive: true,
        frequent_accounts: [
          { id: "acc-claude", name: "工作主账号", platform: "claude", event_count: 3 },
          { id: "acc-chat", name: "研究助手", platform: "chatgpt", event_count: 2 },
          { id: "acc-run", name: "日常助理", platform: "chatgpt", event_count: 1 },
        ],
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
      const id = decodeURIComponent(url.split("/api/ai-accounts/")[1].replace("/launch", ""));
      calls.launch.push(id);
      if (id === "acc-claude") {
        return jsonResponse(
          {
            error: "客户端隔离尚未验证，拒绝按账号启动",
            gate: { allowed: false, reason: "客户端隔离尚未验证" },
          },
          400,
        );
      }
      return jsonResponse({
        account_id: id,
        runtime: { profile_id: "env-lab", running: true },
      });
    }
    if (url.includes("/api/ai-accounts") && !url.includes("/api/ai-accounts/")) {
      return jsonResponse({ accounts, core_alive: true });
    }
    if (url.includes("/api/profiles")) {
      return jsonResponse({
        profiles: [
          { id: "env-lab", name: "研究环境", chain_name: "实验链路" },
          { id: "env-work", name: "工作环境", chain_name: "工作链路" },
          { id: "env-daily", name: "日常环境", chain_name: "日常链路" },
        ],
      });
    }
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: true, message: "running" },
        selected: "",
        port: 50390,
        revision: 1,
        sources: 1,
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

async function waitFor(predicate, timeoutMs = 8000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (predicate()) return;
    await new Promise((r) => setTimeout(r, 50));
  }
  const text = (document.body.textContent || "").slice(0, 800);
  throw new Error(`timed out waiting for AI accounts page: ${text}`);
}

function buttons() {
  return [...document.querySelectorAll("button")];
}

function buttonNamed(name) {
  return buttons().find((el) => (el.textContent || "").trim() === name);
}

function tabNamed(name) {
  return [...document.querySelectorAll('[role="tab"]')].find((el) => (el.textContent || "").trim() === name);
}

function rowFor(name) {
  return [...document.querySelectorAll("tr")].find((el) => (el.textContent || "").includes(name));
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
        { initialEntries: ["/ai-accounts"] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );

  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("账号列表") && text.includes("研究助手") && text.includes("工作主账号");
  });

  const listText = document.body.textContent || "";
  assertNoSecrets(listText, "account list");
  if (!listText.includes("账号 / 平台") || !listText.includes("绑定环境")) {
    throw new Error("account list is missing design table columns");
  }
  if (listText.includes("客户端管理") && listText.includes("扫描本机") && listText.includes("核心保管边界")) {
    throw new Error("account list tab still stacks clients and custody on the same view");
  }

  const chatRow = rowFor("研究助手");
  const claudeRow = rowFor("工作主账号");
  const geminiRow = rowFor("资料整理");
  if (!chatRow || !claudeRow || !geminiRow) {
    throw new Error("account list is missing expected rows");
  }
  const chatActions = [...chatRow.querySelectorAll("button")].map((el) => (el.textContent || "").trim());
  const claudeActions = [...claudeRow.querySelectorAll("button")].map((el) => (el.textContent || "").trim());
  if (!chatActions.includes("启动")) {
    throw new Error(`browser account missing launch action: ${chatActions.join(",")}`);
  }
  if (!claudeActions.includes("检查兼容性")) {
    throw new Error(`Claude Desktop account missing compatibility check: ${claudeActions.join(",")}`);
  }
  if (claudeActions.includes("启动")) {
    throw new Error("Claude Desktop per-account launch must stay blocked");
  }

  click(buttonNamed("检查兼容性"));
  await waitFor(() => (document.body.textContent || "").includes("扫描本机"));
  const clientsText = document.body.textContent || "";
  assertNoSecrets(clientsText, "client management");
  if (!clientsText.includes("Claude Desktop") || !clientsText.includes("独立浏览器")) {
    throw new Error("client management tab did not render client cards");
  }
  if (!clientsText.includes("已检测") || !clientsText.includes("未检测")) {
    throw new Error("client cards must show detected/undetected without local paths");
  }
  if (calls.launch.includes("acc-claude")) {
    throw new Error("compatibility check must not launch Claude Desktop");
  }

  click(tabNamed("工作台"));
  await waitFor(() => (document.body.textContent || "").includes("已配置账号") && (document.body.textContent || "").includes("常用账号"));
  const workbenchText = document.body.textContent || "";
  assertNoSecrets(workbenchText, "workbench");
  if (!workbenchText.includes("最近事件") || !workbenchText.includes("记录不含凭据")) {
    throw new Error("workbench is missing recent events or redaction note");
  }

  click(tabNamed("运行记录"));
  await waitFor(() => (document.body.textContent || "").includes("全部记录") && (document.body.textContent || "").includes("查看详情"));
  const recordsText = document.body.textContent || "";
  assertNoSecrets(recordsText, "run records");
  if (!recordsText.includes("启动已拦截") || !recordsText.includes("预检通过")) {
    throw new Error("run records missing expected result labels");
  }

  click(tabNamed("凭据保管"));
  await waitFor(() => (document.body.textContent || "").includes("核心保管边界"));
  const custodyText = document.body.textContent || "";
  assertNoSecrets(custodyText, "credential custody");
  if (!custodyText.includes("不提供密码托管") || !custodyText.includes("官方客户端")) {
    throw new Error("credential custody tab is missing read-only boundary copy");
  }

  const navText = document.querySelector("nav")?.textContent || "";
  if (navText.includes("客户端管理") || navText.includes("运行记录") || navText.includes("凭据保管") || navText.includes("工作台")) {
    throw new Error("AI account tabs must stay in-page and not become sidebar items");
  }

  click(tabNamed("账号列表"));
  await waitFor(() => !!(rowFor("工作主账号")));
  click(rowFor("工作主账号"));
  await waitFor(() => (document.body.textContent || "").includes("账号详情"));
  const drawerText = document.body.textContent || "";
  if (drawerText.includes("启动") && [...document.querySelectorAll("aside button")].some((el) => (el.textContent || "").trim() === "启动")) {
    throw new Error("Claude Desktop detail drawer must not offer per-account launch");
  }
  assertNoSecrets(drawerText, "account detail");

  console.log("check-ai-accounts-page: ok");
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

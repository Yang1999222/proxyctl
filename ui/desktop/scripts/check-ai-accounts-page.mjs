/**
 * UI regression: AI accounts page shows the account list and stays free of secrets,
 * login email, tokens, full IPs, and local paths. Claude Desktop / Claude Code
 * per-account launch stays blocked. Client, custody, and run-record panels remain
 * in the codebase for other routes.
 */
import { createServer } from "vite";
import { Window } from "happy-dom";
import { existsSync, readFileSync } from "node:fs";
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
  "src/pages/ClientsPage.tsx",
  "src/pages/CredentialsPage.tsx",
  "src/pages/RecordsPage.tsx",
];
const sources = files.map((rel) => {
  const abs = resolve(root, rel);
  if (!existsSync(abs)) throw new Error(`missing ${rel}`);
  return { rel, text: readFileSync(abs, "utf8") };
});
const joined = sources.map((f) => f.text).join("\n");

const required = [
  "请在官方应用内确认",
  "账号 / 订阅",
  "运行环境",
  "绑定链路",
  "启动方式",
  "下一步",
  "全部",
  "需处理",
  "可预检",
  "运行中",
  "选择平台",
  "账号资料",
  "绑定环境",
  "账号别名",
  "订阅方案",
  "凭据保管",
  "登录状态由官方客户端或独立浏览器数据目录保管",
  "客户端管理",
  "扫描本机",
  "Claude Desktop",
  "Claude Code",
  "独立浏览器",
  "待验证",
  "待适配",
  "未绑定",
  "已拦截",
  "工作台",
  "运行记录",
  "已配置账号",
  "预检",
  "拦截",
  "启动",
  "检查兼容性",
  "启动前检查",
  "查看原因",
  "查看运行",
  "去绑定",
  "记录不含凭据、邮箱、完整 IP 或本地路径",
  "不展示本地路径，也不读取登录邮箱、密码或令牌",
];
for (const needle of required) {
  if (!joined.includes(needle)) {
    throw new Error(`AI accounts UI missing required copy: ${needle}`);
  }
}

const page = sources.find((f) => f.rel === "src/pages/AIAccountsPage.tsx")?.text ?? "";
if (page.includes("ClientManagementPanel") || page.includes("AIAccountWorkbench") || page.includes("CredentialCustodyNote")) {
  throw new Error("AI accounts page must show the account list and leave sibling panels for other routes");
}
if (page.includes('role="tablist"') || page.includes("PAGE_TABS")) {
  throw new Error("AI accounts page must not keep in-page tabs");
}
if (!page.includes("AccountRowMenu") || !page.includes("handleLaunch") || !page.includes("handleStop") || !page.includes("handlePreflight")) {
  throw new Error("AI accounts page must keep preflight, launch, stop, and row actions");
}

const appSrc = readFileSync(resolve(root, "src/App.tsx"), "utf8");
for (const route of ["/workbench", "/clients", "/credentials", "/records"]) {
  if (!appSrc.includes(`path="${route}"`)) {
    throw new Error(`App must expose first-level route ${route}`);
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
    plan: "Plus",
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
    plan: "Max",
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
    id: "acc-code",
    name: "编程助手",
    platform: "claude",
    plan: "Pro",
    profile_id: "env-dev",
    profile_name: "开发环境",
    profile_bound: true,
    chain_name: "开发链路",
    chain_valid: true,
    launch_method: "claude_code",
    launch_ready: false,
    status: "pending_client",
    reason: "Claude Code 的环境变量与会话隔离待适配",
    created_at: "2026-12-20T00:00:00Z",
    updated_at: "2026-12-20T00:00:00Z",
  },
  {
    id: "acc-gemini",
    name: "资料整理",
    platform: "gemini",
    plan: "Pro",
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
    plan: "Plus",
    profile_id: "env-daily",
    profile_name: "日常环境",
    profile_bound: true,
    chain_name: "日常链路",
    launch_method: "browser",
    launch_ready: true,
    status: "running",
    created_at: "2026-12-20T00:00:00Z",
    updated_at: "2026-12-20T00:00:00Z",
  },
  {
    id: "acc-block",
    name: "文案工作室",
    platform: "claude",
    plan: "Pro",
    profile_id: "env-copy",
    profile_name: "创作环境",
    profile_bound: true,
    chain_name: "创作链路",
    chain_valid: true,
    launch_method: "browser",
    launch_ready: true,
    status: "blocked",
    reason: "出口校验未通过",
    created_at: "2026-12-20T00:00:00Z",
    updated_at: "2026-12-20T00:00:00Z",
  },
];

const calls = { launch: [], preflight: [], stop: [] };

function mockFetch() {
  const fetchImpl = async (input, init) => {
    const url = String(input);
    const method = String(init?.method || "GET").toUpperCase();
    if (url.includes("/preflight") && method === "POST") {
      const id = decodeURIComponent(url.split("/api/ai-accounts/")[1].replace("/preflight", ""));
      calls.preflight.push(id);
      return jsonResponse({
        account_id: id,
        gate: { allowed: true, probe: { country: "US" } },
        steps: [{ id: "exit", label: "出口校验", status: "ok" }],
      });
    }
    if (url.includes("/api/ai-accounts/clients/scan") && method === "POST") {
      return jsonResponse({
        clients: [
          { id: "claude_desktop", name: "Claude Desktop", summary: "官方桌面应用", detected: true, status: "pending_verify", status_label: "待验证", launch_allowed: false, capabilities: [] },
          { id: "isolated_browser", name: "独立浏览器", summary: "隔离配置", detected: true, status: "available", status_label: "可用", launch_allowed: true, capabilities: [] },
        ],
      });
    }
    if (url.includes("/api/ai-accounts/clients")) {
      return jsonResponse({
        clients: [
          { id: "claude_desktop", name: "Claude Desktop", summary: "官方桌面应用", detected: true, status: "pending_verify", status_label: "待验证", launch_allowed: false, capabilities: [] },
          { id: "isolated_browser", name: "独立浏览器", summary: "隔离配置", detected: true, status: "available", status_label: "可用", launch_allowed: true, capabilities: [] },
        ],
      });
    }
    if (url.includes("/launch") && method === "POST") {
      const id = decodeURIComponent(url.split("/api/ai-accounts/")[1].replace("/launch", ""));
      calls.launch.push(id);
      if (id === "acc-claude" || id === "acc-code") {
        return jsonResponse(
          {
            error: "客户端隔离尚未验证，拒绝按账号启动",
            gate: { allowed: false, reason: "客户端隔离尚未验证" },
          },
          400,
        );
      }
      if (id === "acc-block") {
        return jsonResponse(
          {
            error: "出口校验未通过",
            gate: { allowed: false, reason: "出口校验未通过" },
            steps: [{ id: "exit", label: "出口校验", status: "blocked", detail: "出口校验未通过" }],
          },
          400,
        );
      }
      return jsonResponse({
        account_id: id,
        runtime: { profile_id: "env-lab", running: true },
      });
    }
    if (url.includes("/stop") && method === "POST") {
      const id = decodeURIComponent(url.split("/api/ai-accounts/")[1].replace("/stop", ""));
      calls.stop.push(id);
      return jsonResponse({ account_id: id, runtime: { running: false } });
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
          { id: "env-dev", name: "开发环境", chain_name: "开发链路" },
          { id: "env-copy", name: "创作环境", chain_name: "创作链路" },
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

function buttonIncludes(name) {
  return buttons().find((el) => (el.textContent || "").includes(name));
}

function rowFor(name) {
  return [...document.querySelectorAll("tr")].find((el) => (el.textContent || "").includes(name));
}

function click(el) {
  el.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
}

function rowButtons(row) {
  return [...row.querySelectorAll("button")].map((el) => (el.textContent || "").trim());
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
    return text.includes("研究助手") && text.includes("工作主账号") && text.includes("账号 / 订阅");
  });

  const listText = document.body.textContent || "";
  assertNoSecrets(listText, "account list");
  for (const col of ["账号 / 订阅", "运行环境", "绑定链路", "启动方式", "状态", "下一步"]) {
    if (!listText.includes(col)) throw new Error(`account list is missing design table column: ${col}`);
  }
  for (const filter of ["全部", "需处理", "可预检", "运行中", "全部平台"]) {
    if (!listText.includes(filter)) throw new Error(`account list is missing filter: ${filter}`);
  }
  if (!listText.includes("ChatGPT · Plus") || !listText.includes("实验链路")) {
    throw new Error("account list must show subscription and bound chain");
  }
  if (listText.includes("扫描本机") || listText.includes("核心保管边界") || listText.includes("已配置账号")) {
    throw new Error("AI accounts page must show the account list only");
  }
  if (document.querySelector('[role="tablist"]')) {
    throw new Error("AI accounts page must not render in-page tabs");
  }

  const chatRow = rowFor("研究助手");
  const claudeRow = rowFor("工作主账号");
  const codeRow = rowFor("编程助手");
  const geminiRow = rowFor("资料整理");
  const runRow = rowFor("日常助理");
  const blockRow = rowFor("文案工作室");
  if (!chatRow || !claudeRow || !codeRow || !geminiRow || !runRow || !blockRow) {
    throw new Error("account list is missing expected rows");
  }
  const chatActions = rowButtons(chatRow);
  const claudeActions = rowButtons(claudeRow);
  const codeActions = rowButtons(codeRow);
  const geminiActions = rowButtons(geminiRow);
  const runActions = rowButtons(runRow);
  const blockActions = rowButtons(blockRow);
  if (!chatActions.includes("启动前检查")) {
    throw new Error(`browser account missing preflight next step: ${chatActions.join(",")}`);
  }
  if (!claudeActions.includes("检查兼容性") || !(claudeRow.textContent || "").includes("待验证")) {
    throw new Error(`Claude Desktop account missing compatibility next step: ${claudeActions.join(",")}`);
  }
  if (!codeActions.includes("查看客户端") || !(codeRow.textContent || "").includes("待适配")) {
    throw new Error(`Claude Code account missing client next step: ${codeActions.join(",")}`);
  }
  if (!geminiActions.includes("去绑定") || !(geminiRow.textContent || "").includes("未绑定")) {
    throw new Error(`unbound account missing bind next step: ${geminiActions.join(",")}`);
  }
  if (!runActions.includes("查看运行") || !(runRow.textContent || "").includes("运行中")) {
    throw new Error(`running account missing view next step: ${runActions.join(",")}`);
  }
  if (!blockActions.includes("查看原因") || !(blockRow.textContent || "").includes("已拦截")) {
    throw new Error(`blocked account missing reason next step: ${blockActions.join(",")}`);
  }
  if (claudeActions.includes("启动") || codeActions.includes("启动")) {
    throw new Error("Claude Desktop / Claude Code per-account launch must stay blocked");
  }

  click(buttonNamed("需处理"));
  await waitFor(() => !rowFor("研究助手") && !!rowFor("工作主账号") && !!rowFor("资料整理") && !rowFor("日常助理"));
  click(buttonNamed("可预检"));
  await waitFor(() => !!rowFor("研究助手") && !rowFor("工作主账号"));
  click(buttonNamed("运行中"));
  await waitFor(() => !!rowFor("日常助理") && !rowFor("研究助手"));
  click(buttonNamed("全部"));
  await waitFor(() => !!rowFor("研究助手") && !!rowFor("工作主账号"));

  click([...rowFor("研究助手").querySelectorAll("button")].find((el) => (el.textContent || "").trim() === "启动前检查"));
  await waitFor(() => calls.preflight.includes("acc-chat") && (document.body.textContent || "").includes("预检通过"));

  click(buttonNamed("检查兼容性"));
  await waitFor(() => (document.body.textContent || "").includes("扫描本机") && (document.body.textContent || "").includes("客户端管理"));
  const clientsText = document.body.textContent || "";
  assertNoSecrets(clientsText, "client management");
  if (!clientsText.includes("Claude Desktop") || !clientsText.includes("独立浏览器")) {
    throw new Error("compatibility check must open the clients route without launching");
  }
  if (calls.launch.includes("acc-claude")) {
    throw new Error("compatibility check must not launch Claude Desktop");
  }
  const accountsNav = [...document.querySelectorAll("a")].find((el) => (el.textContent || "").includes("AI 账号"));
  if (!accountsNav) throw new Error("missing AI 账号 nav link after opening clients");
  click(accountsNav);
  await waitFor(() => !!rowFor("研究助手") && !!rowFor("工作主账号"));

  const menuBtn = [...rowFor("研究助手").querySelectorAll("button")].find((el) => (el.getAttribute("aria-label") || "") === "更多操作");
  if (!menuBtn) throw new Error("account row must keep the overflow menu");
  click(menuBtn);
  await waitFor(() => !!buttonNamed("启动") && !!buttonNamed("预检") && !!buttonNamed("编辑") && !!buttonNamed("删除"));
  click(buttonNamed("启动"));
  await waitFor(() => calls.launch.includes("acc-chat"));

  click(rowFor("工作主账号"));
  await waitFor(() => (document.body.textContent || "").includes("账号详情") && (document.body.textContent || "").includes("登录身份"));
  const drawerText = document.body.textContent || "";
  if (!drawerText.includes("请在官方应用内确认") || !drawerText.includes("订阅 · 手动记录")) {
    throw new Error("account detail drawer is missing redesign fields");
  }
  if ([...document.querySelectorAll("aside button")].some((el) => (el.textContent || "").trim() === "启动")) {
    throw new Error("Claude Desktop detail drawer must not offer per-account launch");
  }
  assertNoSecrets(drawerText, "account detail");
  click(document.querySelector('[aria-label="关闭详情"]'));
  await waitFor(() => !(document.body.textContent || "").includes("订阅 · 手动记录"));

  const addBtn = buttonIncludes("添加账号");
  if (!addBtn) throw new Error("missing add account button");
  click(addBtn);
  await waitFor(() => (document.body.textContent || "").includes("选择平台") && (document.body.textContent || "").includes("第 1 步"));
  const wizardText = document.body.textContent || "";
  if (!wizardText.includes("邮箱") || !wizardText.includes("密码")) {
    throw new Error("add wizard must keep the no-secrets reminder");
  }
  if (document.querySelector('input[type="email"], input[type="password"]')) {
    throw new Error("add wizard must not collect email or password");
  }
  click(buttonNamed("下一步"));
  await waitFor(() => (document.body.textContent || "").includes("账号别名") && (document.body.textContent || "").includes("订阅方案"));
  const closeWizard = document.querySelector('[aria-label="关闭弹窗"]');
  if (!closeWizard) throw new Error("add wizard missing close button");
  click(closeWizard);

  const navText = document.querySelector('nav[aria-label="主导航"]')?.textContent || document.querySelector("nav")?.textContent || "";
  if (!navText.includes("客户端管理") || !navText.includes("运行记录") || !navText.includes("凭据管理") || !navText.includes("工作台")) {
    throw new Error("grouped sidebar must expose workbench, clients, credentials, and records");
  }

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

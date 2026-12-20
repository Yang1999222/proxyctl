/**
 * UI regression: workbench home shows the running path, pending-apply banner,
 * masked proxy rows, and copy-only plaintext. Advanced off hides residential landing.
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
const SECRET_USER = "overview-user-must-not-render";
const SECRET_PASS = "overview-pass-must-not-render";
const RESIDENTIAL_NAME = "美国住宅 A";
const SAMPLE_ACCOUNTS = ["产品研究", "日常助理", "工作主账号", "文案工作室", "编程助手", "资料整理"];

const homeSrc = readFileSync(resolve(root, "src/pages/HomePage.tsx"), "utf8");
if (!homeSrc.includes("工作台")) {
  throw new Error("HomePage must title the page 工作台");
}
if (!homeSrc.includes("复制代理地址") || !homeSrc.includes("proxyURLs") || !homeSrc.includes("clipboard.writeText")) {
  throw new Error("HomePage must keep explicit 复制代理地址 clipboard path");
}
if (homeSrc.includes(RESIDENTIAL_NAME) || SAMPLE_ACCOUNTS.some((name) => homeSrc.includes(name))) {
  throw new Error("HomePage must not hardcode Stitch sample accounts or residential names");
}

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
        applied_hops: [
          { id: "n1", name: "新加坡 01", type: "ss", source_name: "airport1", role: "transit" },
          { id: "n-res", name: RESIDENTIAL_NAME, type: "socks5", source_name: "slot", role: "exit" },
        ],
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
    if (url.includes("/api/desktop/app")) {
      return jsonResponse({ app_version: "0.1.0", goos: "windows", goarch: "amd64", core_compat: "v1.19.34" });
    }
    if (url.includes("/api/desktop/setup")) {
      return jsonResponse({ windows: true, needs_init: false, core: "missing" });
    }
    if (url.includes("/api/check")) {
      return jsonResponse({ ok: true, delay_ms: 48, method: "mihomo" });
    }
    if (url.includes("/api/desktop/shortcut")) {
      return jsonResponse({ windows: true, present: false, owned: false });
    }
    if (url.includes("/api/ai-accounts/workbench")) {
      return jsonResponse({
        account_count: 1,
        running_count: 0,
        attention_count: 1,
        bound_count: 0,
        profile_count: 1,
        frequent_accounts: [{ id: "acc-local", name: "本地账号甲", platform: "claude", event_count: 2 }],
        recent_records: [
          {
            id: "rec-1",
            kind: "blocked_launch",
            status: "blocked",
            title: "启动已拦截",
            profile_name: "本地环境甲",
            created_at: "2026-12-21T02:47:00Z",
          },
        ],
        records: [],
      });
    }
    if (url.includes("/api/ai-accounts")) {
      return jsonResponse({
        accounts: [
          {
            id: "acc-local",
            name: "本地账号甲",
            platform: "claude",
            profile_bound: false,
            launch_method: "browser",
            launch_ready: false,
            created_at: "2026-12-21T02:00:00Z",
            updated_at: "2026-12-21T02:00:00Z",
            status: "unbound",
          },
        ],
      });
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
    return text.includes("工作台") && text.includes("当前运行") && text.includes("本机 Mihomo");
  });
  await new Promise((r) => setTimeout(r, 200));

  const text = document.body.textContent || "";
  const required = [
    "工作台",
    "WINDOWS · 首次设置",
    "核心运行中",
    "有 1 项待应用变更",
    "立即应用",
    "可将当前程序添加到当前用户开始菜单",
    "当前运行",
    "本机 Mihomo",
    "127.0.0.1:17890",
    "新加坡 01",
    "MATCH,REJECT",
    "个账号",
    "个环境",
    "个进程运行中",
    "常用账号",
    "需要处理",
    "最近活动",
    "本地账号甲",
    "本地环境甲",
    "启动已拦截",
    "SOCKS5",
    "HTTP",
    "socks5h://***@127.0.0.1:17890",
    "http://***@127.0.0.1:17890",
    "停止核心",
    "检查连接",
    "初始化",
    "安全基线",
    "仅回环监听",
    "强制认证",
    "断链拒绝（不能回退直连）",
    "控制面 named pipe",
    "127.0.0.1",
    "复制代理地址",
  ];
  for (const item of required) {
    if (!text.includes(item)) {
      throw new Error(`overview missing ${JSON.stringify(item)}: ${text.slice(0, 400)}`);
    }
  }
  const overviewMain = document.querySelector(".pc-page")?.textContent || text;
  if (overviewMain.includes("P10-01") || overviewMain.includes("仪表盘")) {
    throw new Error("overview switched to a held dashboard layout");
  }
  if (text.includes(RESIDENTIAL_NAME) || text.includes("固定落地") || text.includes("住宅")) {
    throw new Error("overview showed residential landing while Advanced is off");
  }
  for (const name of SAMPLE_ACCOUNTS) {
    if (text.includes(name)) {
      throw new Error(`overview rendered Stitch sample account ${name}`);
    }
  }
  if (text.includes("DIRECT") || (text.includes("回退直连") && !text.includes("不能回退直连"))) {
    throw new Error("overview offered DIRECT or a fallback to direct");
  }
  if (text.includes(SECRET_USER) || text.includes(SECRET_PASS)) {
    throw new Error("overview rendered plaintext proxy credentials before copy");
  }
  if (/\b(?:\d{1,3}\.){3}\d{1,3}\b/.test(text.replaceAll("127.0.0.1", ""))) {
    throw new Error("overview rendered a non-loopback IP");
  }
  if (proxyURLPosts !== 0) {
    throw new Error("overview fetched proxy credentials without an explicit copy");
  }

  const copyButtons = [...document.querySelectorAll("button")].filter((el) => (el.textContent || "").trim() === "复制代理地址");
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

  const recheck = [...document.querySelectorAll("button")].find((el) => (el.textContent || "").trim() === "重新检查");
  const checkBtn = recheck || [...document.querySelectorAll("button")].find((el) => (el.textContent || "").trim() === "检查连接");
  if (!checkBtn) {
    throw new Error("overview missing check button");
  }
  checkBtn.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
  await waitFor(() => (document.body.textContent || "").includes("连通性正常"));
  const checked = document.body.textContent || "";
  if (!checked.includes("延迟 48 ms") || !checked.includes("上次检查")) {
    throw new Error("overview check result did not show latency and last-check time");
  }
  if (checked.includes(SECRET_PASS) || checked.includes(SECRET_USER)) {
    throw new Error("overview rendered plaintext proxy credentials after check");
  }
  console.log("workbench page shows running path, masked proxy rows, and copy-only plaintext");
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

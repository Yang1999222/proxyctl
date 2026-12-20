/**
 * UI regression: /profiles is the 运行环境 table. Rows can preflight, start,
 * stop, and reset. Port is visible. Bound accounts show without emails.
 * A blocked start shows the reason and a link to /routes. Circuit-break,
 * confirm-anchor, audit, browser type, and country/IP policy stay available.
 * Proxy usernames must not appear. Local browser install paths and profile
 * data directories must not render.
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
const SECRET_USER = "pc_profile_user_must_stay_hidden";
const CHAIN_REASON = "绑定链路无效或缺失。无链路时监听器保持 REJECT，不会回退直连。请前往链路页修复。";
const EDGE_INSTALL_PATH =
  "C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe";
const CHROME_INSTALL_PATH = "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe";
const PROFILE_DATA_DIR =
  "C:\\Users\\Docker\\AppData\\Roaming\\proxyctl\\profiles\\env-work-us";
const BOUND_IPV4 = "203.0.113.10";

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function installDom() {
  const window = new Window({ url: "http://127.0.0.1/profiles" });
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

const runningProfile = {
  id: "env-work",
  name: "env-work-us",
  chain_id: "chain-us",
  chain_name: "美国住宅",
  chain_valid: true,
  browser: "chrome",
  listen: "127.0.0.1",
  port: 17891,
  username: SECRET_USER,
  password: "should-not-render",
  exit_policy: { enabled: true, allowed_countries: ["US"], bound_ipv4: BOUND_IPV4 },
  fingerprint: { lang: "en-US" },
  data_dir: PROFILE_DATA_DIR,
  created_at: "2026-12-20T00:00:00Z",
  updated_at: "2026-12-20T00:00:00Z",
  runtime: { profile_id: "env-work", running: true, pid: 4242, browser: "chrome" },
  last_gate: {
    allowed: true,
    enforced: true,
    checked_at: "2026-12-20T00:00:00Z",
    probe: { ok: true, country: "US", latency_ms: 48, checked_at: "2026-12-20T00:00:00Z" },
  },
};

const blockedProfile = {
  id: "env-shop",
  name: "env-shop-jp",
  chain_id: "chain-missing",
  chain_name: "日本中转",
  chain_valid: false,
  browser: "auto",
  listen: "127.0.0.1",
  port: 17892,
  username: SECRET_USER,
  exit_policy: { enabled: true },
  fingerprint: { lang: "ja-JP" },
  created_at: "2026-12-20T00:00:00Z",
  updated_at: "2026-12-20T00:00:00Z",
  runtime: { profile_id: "env-shop", running: false },
};

const brokenProfile = {
  id: "env-test",
  name: "env-test-eu",
  chain_id: "chain-eu",
  chain_name: "欧洲备用",
  chain_valid: true,
  browser: "edge",
  listen: "127.0.0.1",
  port: 17893,
  username: SECRET_USER,
  exit_policy: { enabled: true },
  fingerprint: { lang: "en-GB" },
  created_at: "2026-12-20T00:00:00Z",
  updated_at: "2026-12-20T00:00:00Z",
  runtime: { profile_id: "env-test", running: false },
  last_gate: {
    allowed: false,
    enforced: true,
    reason: "出口国家不匹配",
    checked_at: "2026-12-20T00:00:00Z",
    probe: { ok: true, country: "CN", latency_ms: 90, checked_at: "2026-12-20T00:00:00Z" },
  },
  circuit_break: {
    active: true,
    triggered_at: "2026-12-20T00:00:00Z",
    violation: "country_drift",
    reason: "固定落地缺失",
  },
};

const calls = {
  preflight: [],
  launch: [],
  stop: [],
  reset: [],
  probes: [],
};

function mockFetch() {
  const fetchImpl = async (input, init) => {
    const url = String(input);
    const method = String(init?.method || "GET").toUpperCase();
    if (url.includes("/api/profiles") && url.endsWith("/preflight") && method === "POST") {
      const id = decodeURIComponent(url.split("/api/profiles/")[1].replace("/preflight", ""));
      calls.preflight.push(id);
      return jsonResponse({
        profile_id: id,
        gate: {
          allowed: true,
          enforced: true,
          checked_at: "2026-12-20T00:01:00Z",
          probe: { ok: true, country: "US", latency_ms: 41, checked_at: "2026-12-20T00:01:00Z" },
        },
      });
    }
    if (url.includes("/api/profiles") && url.endsWith("/launch") && method === "POST") {
      const id = decodeURIComponent(url.split("/api/profiles/")[1].replace("/launch", ""));
      calls.launch.push(id);
      if (id === "env-shop") {
        return jsonResponse({ error: "环境绑定的链路无效，拒绝启动：链路不存在" }, 400);
      }
      return jsonResponse({
        profile_id: id,
        runtime: { profile_id: id, running: true, pid: 9 },
      });
    }
    if (url.includes("/api/profiles") && url.endsWith("/stop") && method === "POST") {
      const id = decodeURIComponent(url.split("/api/profiles/")[1].replace("/stop", ""));
      calls.stop.push(id);
      return jsonResponse({
        profile_id: id,
        runtime: { profile_id: id, running: false },
      });
    }
    if (url.includes("/api/profiles") && url.endsWith("/reset") && method === "POST") {
      const id = decodeURIComponent(url.split("/api/profiles/")[1].replace("/reset", ""));
      calls.reset.push(id);
      return jsonResponse({ profile_id: id, reset: true });
    }
    if (url.includes("/api/profiles") && url.endsWith("/negative-probes") && method === "POST") {
      const id = decodeURIComponent(url.split("/api/profiles/")[1].replace("/negative-probes", ""));
      calls.probes.push(id);
      return jsonResponse({
        profile_id: id,
        results: [
          {
            id: "proxy_auth_fail_closed",
            status: "blocked",
            detail: "loopback auth required",
            checked_at: "2026-12-20T00:02:00Z",
          },
        ],
      });
    }
    if (url.includes("/api/profiles") && !url.includes("/api/profiles/")) {
      return jsonResponse({
        profiles: [runningProfile, blockedProfile, brokenProfile],
        browsers: [
          { kind: "edge", path: EDGE_INSTALL_PATH },
          { kind: "chrome", path: CHROME_INSTALL_PATH },
        ],
        core_alive: true,
      });
    }
    if (url.includes("/api/ai-accounts") && !url.includes("/api/ai-accounts/")) {
      return jsonResponse({
        accounts: [
          {
            id: "acc-work",
            name: "工作主账号",
            platform: "claude",
            profile_id: "env-work",
            profile_name: "env-work-us",
            profile_bound: true,
            launch_method: "browser",
            launch_ready: true,
            status: "idle",
          },
        ],
        core_alive: true,
      });
    }
    if (url.includes("/api/chains")) {
      return jsonResponse({
        chains: [
          { id: "chain-us", name: "美国住宅", hops: [], active: true, route_matching: true },
          { id: "chain-eu", name: "欧洲备用", hops: [], active: false, route_matching: true },
        ],
        active_chain_id: "chain-us",
      });
    }
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: true, message: "running" },
        selected: "",
        port: 52183,
        revision: 1,
        sources: 1,
        user: SECRET_USER,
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
  const text = (document.body.textContent || "").slice(0, 500);
  throw new Error(`timed out waiting for profiles page: ${text}`);
}

function buttons() {
  return [...document.querySelectorAll("button")];
}

function buttonNamed(name) {
  return buttons().find((el) => (el.textContent || "").trim() === name);
}

function rowFor(name) {
  return [...document.querySelectorAll("tr")].find((el) => (el.textContent || "").includes(name));
}

function rowButtons(name) {
  const row = rowFor(name);
  if (!row) throw new Error(`missing table row for ${name}`);
  return [...row.querySelectorAll("button")];
}

function click(el) {
  if (!el) throw new Error("cannot click a missing element");
  el.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
}

function collectRenderedText() {
  const chunks = [document.body?.textContent || "", document.body?.innerHTML || ""];
  for (const el of document.querySelectorAll("*")) {
    for (const attr of el.attributes) {
      chunks.push(attr.value);
    }
  }
  return chunks.join("\n");
}

function assertNoLocalBrowserPath(stage) {
  const rendered = collectRenderedText();
  const forbidden = [
    EDGE_INSTALL_PATH,
    CHROME_INSTALL_PATH,
    PROFILE_DATA_DIR,
    "Program Files",
    "msedge.exe",
    "chrome.exe",
    "Microsoft\\Edge",
    "Google\\Chrome",
    "AppData\\Roaming\\proxyctl",
    "profiles\\env-work-us",
  ];
  for (const needle of forbidden) {
    if (rendered.includes(needle)) {
      throw new Error(`profiles page rendered a local path at ${stage}: ${needle}`);
    }
  }
}

function assertSourceOmitsBrowserPath() {
  const files = [
    "src/pages/ProfilesPage.tsx",
    "src/components/profiles/ProfileBlockedPanel.tsx",
    "src/components/profiles/ProfileSelectedPanel.tsx",
    "src/components/profiles/ProfileImpactNotes.tsx",
  ];
  for (const rel of files) {
    const text = readFileSync(resolve(root, rel), "utf8");
    if (/\bb\.path\b/.test(text) || /title=\{b\.path\}/.test(text) || /\{b\.path\}/.test(text)) {
      throw new Error(`${rel} still renders a local browser path`);
    }
    if (/\bdata_dir\b/.test(text) || /\buser_data_dir\b/.test(text) || /\buser-data-dir\b/.test(text)) {
      throw new Error(`${rel} still renders a local profile data directory`);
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
        { initialEntries: ["/profiles"] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );

  await waitFor(() => {
    const text = document.body.textContent || "";
    return (
      text.includes("运行环境") &&
      text.includes("端口") &&
      text.includes("env-work-us") &&
      text.includes("env-shop-jp") &&
      text.includes("工作主账号") &&
      text.includes("出口国家") &&
      text.includes("固定 IPv4") &&
      text.includes("审计")
    );
  });

  const pageText = document.body.textContent || "";
  if (pageText.includes(SECRET_USER) || pageText.includes("should-not-render")) {
    throw new Error("profiles page rendered a proxy username or password");
  }
  if (pageText.includes("用户:")) {
    throw new Error("profiles page rendered a proxy username label");
  }

  assertNoLocalBrowserPath("after load");
  if (pageText.includes(BOUND_IPV4)) {
    throw new Error("profiles page rendered a full bound IPv4");
  }
  const headers = [...document.querySelectorAll("th")].map((el) => (el.textContent || "").trim());
  for (const need of ["运行环境", "绑定账号", "链路", "端口", "操作"]) {
    if (!headers.includes(need)) {
      throw new Error(`runtime table missing column ${need}: ${headers.join(",")}`);
    }
  }
  if (!pageText.includes("独立目录与专属端口")) {
    throw new Error("page subtitle should match 运行环境 copy");
  }
  if (!pageText.includes("同一个环境仅供一个账号绑定") || !pageText.includes("解绑不会清空原目录")) {
    throw new Error("account binding note missing");
  }
  for (const port of ["17891", "17892", "17893"]) {
    if (!pageText.includes(port)) {
      throw new Error(`profiles page should show port ${port}`);
    }
  }
  const workRow = rowFor("env-work-us");
  if (!workRow || !(workRow.textContent || "").includes("工作主账号")) {
    throw new Error("bound account name missing from running row");
  }
  const shopRow = rowFor("env-shop-jp");
  if (!shopRow || !(shopRow.textContent || "").includes("未绑定")) {
    throw new Error("unbound account label missing");
  }
  if (!pageText.includes("本地浏览器内核") || !pageText.includes("已检测到")) {
    throw new Error("kernel strip should report detected browsers without a path");
  }
  if (!pageText.includes("Edge") || !pageText.includes("Chrome")) {
    throw new Error("kernel strip should name detected browser kinds");
  }
  if (!pageText.includes("分级确认与影响说明") || !pageText.includes("删除环境（高危确认）")) {
    throw new Error("graded confirmation notes missing");
  }
  const readyText = document.body.textContent || "";
  if (!readyText.includes("出口国家") || !readyText.includes("固定 IPv4")) {
    throw new Error("country/IP policy summary missing");
  }

  const workActions = rowButtons("env-work-us").map((el) => (el.textContent || "").trim());
  for (const need of ["预检", "停止", "重置"]) {
    if (!workActions.includes(need)) {
      throw new Error(`running row missing ${need}: ${workActions.join(",")}`);
    }
  }

  const shopActions = rowButtons("env-shop-jp").map((el) => (el.textContent || "").trim());
  for (const need of ["预检", "启动", "查看原因", "重置"]) {
    if (!shopActions.includes(need)) {
      throw new Error(`blocked row missing ${need}: ${shopActions.join(",")}`);
    }
  }

  const viewReason = rowButtons("env-shop-jp").find((el) => (el.textContent || "").trim() === "查看原因");
  click(viewReason);
  await waitFor(() => (document.body.textContent || "").includes(CHAIN_REASON));
  const afterReason = document.body.textContent || "";
  if (!afterReason.includes("启动受阻") || !afterReason.includes(CHAIN_REASON)) {
    throw new Error(`blocked reason missing: ${afterReason.slice(0, 400)}`);
  }
  const routesLink = [...document.querySelectorAll("a")].find(
    (el) => (el.textContent || "").includes("前往链路修复") && el.getAttribute("href") === "/routes",
  );
  if (!routesLink) {
    throw new Error("blocked start is missing the routes repair link");
  }

  const brokenText = document.body.textContent || "";
  if (!brokenText.includes("熔断") || !brokenText.includes("确认出口锚点") || !brokenText.includes("审计")) {
    throw new Error("circuit-break, confirm-anchor, or audit controls disappeared");
  }

  click(rowButtons("env-work-us").find((el) => (el.textContent || "").trim() === "预检"));
  await waitFor(() => calls.preflight.includes("env-work"));
  await waitFor(() => {
    const stopBtn = rowButtons("env-work-us").find((el) => (el.textContent || "").trim() === "停止");
    return !!stopBtn && !stopBtn.disabled;
  });

  click(rowButtons("env-work-us").find((el) => (el.textContent || "").trim() === "停止"));
  await waitFor(() => calls.stop.includes("env-work"));
  await waitFor(() => {
    const resetBtn = rowButtons("env-shop-jp").find((el) => (el.textContent || "").trim() === "重置");
    return !!resetBtn && !resetBtn.disabled;
  });

  click(rowButtons("env-shop-jp").find((el) => (el.textContent || "").trim() === "重置"));
  await waitFor(() => (document.body.textContent || "").includes("确认重置"));
  click(buttonNamed("确认重置"));
  await waitFor(() => calls.reset.includes("env-shop"));

  const editBtn = buttons().find((el) => (el.textContent || "").trim() === "编辑");
  if (!editBtn) throw new Error("edit button missing");
  click(editBtn);
  await waitFor(() => (document.body.textContent || "").includes("编辑运行环境"));
  const formText = document.body.textContent || "";
  if (
    !formText.includes("浏览器内核") ||
    !formText.includes("允许出口国家") ||
    !formText.includes("绑定固定 IPv4") ||
    !formText.includes("出口门禁")
  ) {
    throw new Error("browser type, exit gate, or country/IP policy controls disappeared");
  }
  const closeBtn = [...document.querySelectorAll("button")].find(
    (el) => el.getAttribute("aria-label") === "关闭弹窗",
  );
  click(closeBtn);
  await waitFor(() => !(document.body.textContent || "").includes("编辑运行环境"));

  const auditBtn = buttons().find((el) => (el.textContent || "").includes("审计"));
  if (!auditBtn) throw new Error("audit button missing");
  click(auditBtn);
  await waitFor(() => (document.body.textContent || "").includes("审计摘要"));
  const probeBtn = buttons().find((el) => {
    const t = el.textContent || "";
    return t.includes("运行探测") || t.includes("重新探测");
  });
  if (!probeBtn) throw new Error("negative probe control missing");
  click(probeBtn);
  await waitFor(() => calls.probes.length > 0);
  assertNoLocalBrowserPath("after audit");
  assertSourceOmitsBrowserPath();

  console.log("runtime environments table, ports, retained controls, and path redaction passed");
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

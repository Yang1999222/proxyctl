/**
 * Routes page: single-column chains layout. Applied-route status follows
 * applied_hops; empty hops stay MATCH,REJECT. Residential landing and
 * 一键生成住宅链 only when advanced is on. Rules never offer DIRECT.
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
  const window = new Window({ url: "http://127.0.0.1/routes" });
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
      globalThis[key] = window[key];
    } catch {
      Object.defineProperty(globalThis, key, {
        configurable: true,
        writable: true,
        value: key === "window" ? window : key === "self" ? window : window[key],
      });
    }
  }
  document.body.innerHTML = '<div id="root"></div>';
  return window;
}

const NODES = [
  {
    source_id: "src1",
    source_name: "机场订阅",
    node: {
      id: "n-entry",
      name: "HK-Entry",
      type: "ss",
      config: { server: "203.0.113.8", port: 443, password: "node-secret-must-stay-hidden" },
    },
  },
  {
    source_id: "src1",
    source_name: "机场订阅",
    node: {
      id: "n-land",
      name: "US-Land",
      type: "socks5",
      config: { server: "198.51.100.20", port: 1080, password: "land-secret-must-stay-hidden" },
    },
  },
];

const NAMED_CHAIN_STATUS = {
  core: { controller_alive: true, message: "ok" },
  selected: "n-land",
  port: 17890,
  revision: 3,
  sources: 1,
  active_chain_id: "ch-ok",
  applied_selected: "n-land",
  applied_hops: [
    { id: "n-entry", name: "HK-Entry", type: "ss", source_name: "机场订阅", role: "transit" },
    { id: "n-land", name: "US-Land", type: "socks5", source_name: "机场订阅", role: "exit" },
  ],
  applied_at: "2026-12-20T06:32:08Z",
  diagnostics: { static_ip: false, dns_policy: "off", rule_presets: { google: true } },
};

const NODE_APPLIED_STATUS = {
  core: { controller_alive: true, message: "ok" },
  selected: "n-land",
  port: 17890,
  revision: 4,
  sources: 1,
  active_chain_id: "",
  applied_selected: "n-land",
  applied_hops: [
    { id: "n-land", name: "local-test-node", type: "ss", source_name: "clash", role: "exit" },
  ],
  applied_at: "2026-12-21T06:03:53Z",
  diagnostics: { static_ip: false, dns_policy: "off", rule_presets: { google: true } },
};

const EMPTY_ROUTE_STATUS = {
  core: { controller_alive: true, message: "ok" },
  selected: "",
  port: 17890,
  revision: 1,
  sources: 1,
  active_chain_id: "",
  applied_selected: "",
  applied_hops: [],
  applied_at: "2026-12-21T06:00:00Z",
  diagnostics: { static_ip: false, dns_policy: "off", rule_presets: { google: true } },
};

function mockFetch(advanced, scenario = "named-chain") {
  const fetchImpl = async (input) => {
    const url = String(input);
    if (url.includes("/api/chains") && !url.includes("/delay") && !url.includes("/resolve")) {
      if (scenario === "named-chain") {
        return jsonResponse({
          active_chain_id: "ch-ok",
          chains: [
            {
              id: "ch-ok",
              name: "美国住宅链",
              hops: [{ node_id: "n-entry" }, { node_id: "n-land" }],
              active: true,
              route_matching: true,
            },
            {
              id: "ch-fail",
              name: "欧洲备用链",
              hops: [{ node_id: "n-entry" }, { node_id: "missing-land" }],
              active: false,
              route_matching: false,
            },
          ],
        });
      }
      return jsonResponse({ active_chain_id: "", chains: [] });
    }
    if (url.includes("/api/status")) {
      if (scenario === "node-applied") return jsonResponse(NODE_APPLIED_STATUS);
      if (scenario === "empty-route") return jsonResponse(EMPTY_ROUTE_STATUS);
      return jsonResponse(NAMED_CHAIN_STATUS);
    }
    if (url.includes("/api/nodes") && !url.includes("/delay")) {
      return jsonResponse({ nodes: NODES });
    }
    if (url.includes("/api/diagnostics") && !url.includes("/rules")) {
      return jsonResponse({
        static_ip: false,
        dns_policy: "off",
        rule_presets: { google: true },
        route_domains: ["openai.com"],
        direct_domains: ["cn.example"],
      });
    }
    if (url.includes("/api/desktop/session")) {
      return jsonResponse({ restore_core_on_launch: false, advanced_features: advanced });
    }
    if (url.includes("/api/desktop/setup")) {
      return jsonResponse({ windows: true, needs_init: false, core: "verified" });
    }
    if (url.includes("/api/desktop/shortcut")) {
      return jsonResponse({ windows: true, present: false });
    }
    if (url.includes("/api/residential")) {
      return jsonResponse({
        active_slot: 1,
        slots: [{ index: 1, label: "美国住宅", uri_configured: true, country: "US" }],
      });
    }
    return jsonResponse({});
  };
  globalThis.fetch = fetchImpl;
  if (globalThis.window) globalThis.window.fetch = fetchImpl;
}

async function waitFor(predicate, timeoutMs = 5000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (predicate()) return;
    await new Promise((r) => setTimeout(r, 50));
  }
  throw new Error("timed out waiting for routes page to render");
}

function findClickable(label) {
  const nodes = [...document.querySelectorAll("button, a, [role='button']")];
  return nodes.find((el) => (el.textContent || "").includes(label));
}

function click(el) {
  el.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
}

function assertNoDirect(text, html, advanced) {
  if (text.includes("MATCH,DIRECT") || html.includes("MATCH,DIRECT")) {
    throw new Error("MATCH,DIRECT appeared on routes page");
  }
  if (text.includes("geosite:cn") && /geosite:cn[\s\S]{0,40}DIRECT/.test(text)) {
    throw new Error("CN rule rendered as DIRECT");
  }
  if (text.includes("DIRECT 直连") || html.includes("DIRECT 直连")) {
    throw new Error("routes page offered DIRECT as a rule target");
  }
  const ruleSelect = [...document.querySelectorAll("select")].find(
    (el) => (el.getAttribute("aria-label") || "") === "规则出口",
  );
  if (ruleSelect && /\bDIRECT\b/.test(ruleSelect.innerHTML || "")) {
    throw new Error("rules overlay offered DIRECT");
  }
  if (!advanced && (/\bDIRECT\b/.test(text) || /\bDIRECT\b/.test(html))) {
    throw new Error("routes page rendered DIRECT while advanced is off");
  }
}

function assertRunningPill(expected) {
  const text = document.body.textContent || "";
  if (!text.includes(expected)) {
    throw new Error(`running chain pill missing ${JSON.stringify(expected)}: ${text.slice(0, 280)}`);
  }
}

function assertPage(advanced) {
  const text = document.body.textContent || "";
  const html = document.body.innerHTML || "";
  if (!html.includes('data-layout="single-column"')) {
    throw new Error("routes page is not the single-column chains layout");
  }
  if (text.includes("链路列表") || html.includes("three-column")) {
    throw new Error("routes page still rendered the three-column builder");
  }
  for (const label of [
    "连接路径",
    "本机 Mihomo",
    "入口节点",
    "固定落地",
    "规则与 DNS",
    "配置摘要",
    "保存草稿",
    "应用配置",
    "切换链路",
    "新建链路",
    "127.0.0.1:17890",
    "不回退直连",
    "MATCH,REJECT",
    "最近应用时间",
    "入口策略与节点选择",
  ]) {
    if (!text.includes(label)) {
      throw new Error(`routes single-column missing ${JSON.stringify(label)}`);
    }
  }
  assertRunningPill("当前运行：美国住宅链（已应用）");
  if (text.includes("当前运行：无链路（MATCH,REJECT）")) {
    throw new Error("named applied chain still showed MATCH,REJECT");
  }
  for (const label of ["草稿", "待应用", "应用中", "已应用", "失败"]) {
    if (!text.includes(label) && label !== "草稿" && label !== "待应用" && label !== "应用中" && label !== "失败") {
      throw new Error(`status chip missing ${label}`);
    }
  }
  if (!text.includes("已应用")) {
    throw new Error("applied status chip missing");
  }
  const rulesLink = [...document.querySelectorAll("a")].find((el) =>
    (el.getAttribute("href") || "").includes("/rules-dns"),
  );
  if (!rulesLink) {
    throw new Error("rules-dns route is no longer reachable from the chains page");
  }
  if (text.includes("203.0.113.8") || text.includes("198.51.100.20")) {
    throw new Error("routes page rendered a full node IP");
  }
  if (text.includes("node-secret-must-stay-hidden") || text.includes("land-secret-must-stay-hidden")) {
    throw new Error("routes page rendered a node password");
  }
  assertNoDirect(text, html, advanced);
  if (advanced) {
    if (!text.includes("一键生成住宅链")) {
      throw new Error("residential entry missing while advanced is on");
    }
    if (!text.includes("美国住宅")) {
      throw new Error("residential landing missing while advanced is on");
    }
  } else {
    if (text.includes("一键生成住宅链") || text.includes("前往住宅槽")) {
      throw new Error("residential entry shown while advanced is off");
    }
    if (text.includes("住宅槽")) {
      throw new Error("residential landing shown while advanced is off");
    }
    if (text.includes("cn.example")) {
      throw new Error("direct whitelist shown while advanced is off");
    }
  }
}

async function assertSwitchAndRepair() {
  const switcher = findClickable("切换链路");
  if (!switcher) throw new Error("switch chain button missing");
  click(switcher);
  await waitFor(() => (document.body.textContent || "").includes("欧洲备用链"));
  const text = document.body.textContent || "";
  if (!text.includes("去修复")) {
    throw new Error("failed chain missing repair action");
  }
}

async function assertIncompleteReject() {
  await assertSwitchAndRepair();
  const failed = [...document.querySelectorAll("[role='button']")].find((el) =>
    (el.textContent || "").includes("欧洲备用链"),
  );
  if (!failed) throw new Error("failed chain card missing");
  click(failed);
  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("固定落地缺失") && text.includes("REJECT");
  });
  const text = document.body.textContent || "";
  const html = document.body.innerHTML || "";
  if (!text.includes("MATCH") || !text.includes("REJECT")) {
    throw new Error("incomplete chain did not show MATCH,REJECT");
  }
  if (!text.includes("MATCH,REJECT") && !/MATCH[\s\S]{0,40}REJECT/.test(text)) {
    throw new Error("incomplete MATCH row did not resolve to REJECT");
  }
  assertNoDirect(text, html, false);

  const preview = findClickable("配置摘要");
  if (!preview) throw new Error("YAML preview button missing");
  click(preview);
  await waitFor(() => (document.body.textContent || "").includes("已隐藏密码"));
  const yamlText = document.body.textContent || "";
  if (!yamlText.includes("MATCH,REJECT")) {
    throw new Error("incomplete YAML preview missing MATCH,REJECT");
  }
  if (yamlText.includes("MATCH,DIRECT") || /\bDIRECT\b/.test(yamlText)) {
    throw new Error("incomplete YAML preview rendered DIRECT");
  }
  if (
    yamlText.includes("203.0.113.8") ||
    yamlText.includes("198.51.100.20") ||
    yamlText.includes("node-secret-must-stay-hidden") ||
    yamlText.includes("land-secret-must-stay-hidden")
  ) {
    throw new Error("YAML preview leaked a full IP or password");
  }
}

async function assertRulesNeverDirect() {
  const row = findClickable("规则与 DNS");
  if (!row) throw new Error("rules row missing");
  click(row);
  await waitFor(() => (document.body.textContent || "").includes("规则出口") || !!document.querySelector("[aria-label='规则出口']"));
  const html = document.body.innerHTML || "";
  const text = document.body.textContent || "";
  if (!text.includes("MATCH") || !text.includes("REJECT")) {
    throw new Error("rules overlay missing MATCH,REJECT");
  }
  const ruleSelect = document.querySelector("[aria-label='规则出口']");
  const options = [...(ruleSelect?.querySelectorAll("option") ?? [])].map((o) => o.textContent || "");
  if (!options.includes("固定落地") || !options.includes("REJECT")) {
    throw new Error(`rules overlay targets ${JSON.stringify(options)}`);
  }
  if (options.some((o) => /\bDIRECT\b/.test(o))) {
    throw new Error("rules overlay offered DIRECT");
  }
  assertNoDirect(text, html, false);
}

async function renderRoutes(vite, advanced, scenario = "named-chain") {
  mockFetch(advanced, scenario);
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
        { initialEntries: ["/routes"] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );
  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("连接路径") && text.includes("当前运行");
  });
  await new Promise((r) => setTimeout(r, 200));
  if (scenario === "node-applied") {
    const text = document.body.textContent || "";
    const html = document.body.innerHTML || "";
    assertRunningPill("当前运行：local-test-node（已应用）");
    if (text.includes("当前运行：无链路（MATCH,REJECT）")) {
      throw new Error("node-page apply still showed MATCH,REJECT on chains page");
    }
    if (!text.includes("local-test-node")) {
      throw new Error("chains page did not show the applied node route");
    }
    const newBtn = findClickable("新建链路");
    if (!newBtn) throw new Error("new chain button missing");
    click(newBtn);
    await waitFor(() => (document.body.textContent || "").includes("未命名链路"));
    const draftText = document.body.textContent || "";
    if (draftText.includes("local · url-test") || /入口节点[\s\S]{0,40}url-test/.test(draftText)) {
      throw new Error("new draft prefilled a group entry before the user chose one");
    }
    if (!draftText.includes("选择用于中转的节点") && !draftText.includes("选择入口")) {
      throw new Error("new draft did not ask the user to choose an entry");
    }
    assertNoDirect(text, html, advanced);
    reactRoot.unmount();
    return;
  }
  if (scenario === "empty-route") {
    const text = document.body.textContent || "";
    const html = document.body.innerHTML || "";
    assertRunningPill("当前运行：无链路（MATCH,REJECT）");
    if (text.includes("（已应用）")) {
      throw new Error("empty applied route claimed a chain was applied");
    }
    assertNoDirect(text, html, advanced);
    reactRoot.unmount();
    return;
  }
  assertPage(advanced);
  if (!advanced) {
    await assertIncompleteReject();
    document.body.innerHTML = '<div id="root"></div>';
    reactRoot.unmount();
    mockFetch(false, "named-chain");
    const reactRoot2 = createRoot(document.getElementById("root"));
    reactRoot2.render(
      React.createElement(
        React.StrictMode,
        null,
        React.createElement(
          MemoryRouter,
          { initialEntries: ["/routes"] },
          React.createElement(ThemeProvider, null, React.createElement(App)),
        ),
      ),
    );
    await waitFor(() => (document.body.textContent || "").includes("连接路径"));
    await new Promise((r) => setTimeout(r, 200));
    await assertRulesNeverDirect();
    reactRoot2.unmount();
    return;
  }
  await assertSwitchAndRepair();
  reactRoot.unmount();
}

const window = installDom();
const vite = await createServer({
  root,
  server: { middlewareMode: true },
  appType: "custom",
  logLevel: "error",
});

try {
  await renderRoutes(vite, false);
  document.body.innerHTML = '<div id="root"></div>';
  await renderRoutes(vite, true);
  document.body.innerHTML = '<div id="root"></div>';
  await renderRoutes(vite, false, "node-applied");
  document.body.innerHTML = '<div id="root"></div>';
  await renderRoutes(vite, false, "empty-route");
  console.log("routes page single-column checks passed");
} catch (err) {
  console.error(err);
  process.exitCode = 1;
} finally {
  await vite.close();
  window.close();
  process.exit(process.exitCode ?? 0);
}

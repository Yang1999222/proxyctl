/**
 * Routes page A4: legend includes 草稿/应用中, last-applied time, failed-chain
 * repair, residential entry only when advanced is on, and no CN→DIRECT rule.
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

const NODES = [
  {
    source_id: "src1",
    source_name: "机场订阅",
    node: {
      id: "n-entry",
      name: "HK-Entry",
      type: "ss",
      config: { server: "203.0.113.8", port: 443 },
    },
  },
  {
    source_id: "src1",
    source_name: "机场订阅",
    node: {
      id: "n-land",
      name: "US-Land",
      type: "socks5",
      config: { server: "198.51.100.20", port: 1080 },
    },
  },
];

function mockFetch(advanced) {
  const fetchImpl = async (input) => {
    const url = String(input);
    if (url.includes("/api/chains") && !url.includes("/delay") && !url.includes("/resolve")) {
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
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: true, message: "ok" },
        selected: "n-land",
        port: 17890,
        revision: 3,
        sources: 1,
        active_chain_id: "ch-ok",
        applied_at: "2026-12-20T06:32:08Z",
        diagnostics: { static_ip: false, dns_policy: "off", rule_presets: { google: true } },
      });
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

function assertPage(advanced) {
  const text = document.body.textContent || "";
  const html = document.body.innerHTML || "";
  if (!text.includes("链路") || !text.includes("链路列表")) {
    throw new Error(`routes page missing chain builder: ${text.slice(0, 240)}`);
  }
  if (!text.includes("入口筛选条件") || !text.includes("分流规则指向")) {
    throw new Error("routes page lost the three-column builder");
  }
  for (const label of ["草稿", "待应用", "应用中", "已应用", "失败"]) {
    if (!text.includes(label)) {
      throw new Error(`status legend missing ${label}`);
    }
  }
  if (!text.includes("最近应用")) {
    throw new Error("routes page missing last-applied time");
  }
  if (!text.includes("欧洲备用链") || !text.includes("去修复")) {
    throw new Error("failed chain missing repair action");
  }
  if (text.includes("geosite:cn") && /geosite:cn[\s\S]{0,40}DIRECT/.test(text)) {
    throw new Error("CN rule rendered as DIRECT");
  }
  if (html.includes("geosite:cn") && html.includes("DIRECT")) {
    throw new Error("CN DIRECT appeared in routes HTML");
  }
  if (advanced) {
    if (!text.includes("一键生成住宅链")) {
      throw new Error("residential entry missing while advanced is on");
    }
  } else if (text.includes("一键生成住宅链") || text.includes("前往住宅槽")) {
    throw new Error("residential entry shown while advanced is off");
  }
}

async function renderRoutes(vite, advanced) {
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
        { initialEntries: ["/routes"] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );
  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("链路列表") && text.includes("欧洲备用链");
  });
  await new Promise((r) => setTimeout(r, 200));
  assertPage(advanced);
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
  console.log("routes page A4 checks passed");
} catch (err) {
  console.error(err);
  process.exitCode = 1;
} finally {
  await vite.close();
  window.close();
  process.exit(process.exitCode ?? 0);
}

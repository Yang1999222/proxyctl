/**
 * UI regression: /connections search, transport, duration, details, and redaction.
 */
import { createServer } from "vite";
import { Window } from "happy-dom";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import * as React from "react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const FULL_IP = "203.0.113.45";
const PROCESS_PATH = "C:\\\\Program Files\\\\Secret Browser\\\\browser.exe";
const USERNAME = "proxy-user-must-not-render";

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function installDom() {
  const window = new Window({ url: "http://127.0.0.1/connections" });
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

function mockFetch({ failConnections = false, coreAlive = true } = {}) {
  const started = new Date(Date.now() - 125000).toISOString();
  const fetchImpl = async (input) => {
    const url = String(input);
    if (url.includes("/api/connections") && !url.includes("/api/chain-map")) {
      if (!coreAlive) {
        return jsonResponse({ error: "core not running" }, 400);
      }
      if (failConnections) {
        return jsonResponse({ error: "controller unavailable" }, 502);
      }
      return jsonResponse({
        downloadTotal: 2048,
        uploadTotal: 1024,
        connections: [
          {
            id: "conn-demo-01",
            upload: 1024,
            download: 2048,
            start: started,
            chains: ["新加坡 01"],
            rule: "GeoSite",
            rulePayload: "openai",
            username: USERNAME,
            metadata: {
              host: "api.example.com",
              network: "tcp",
              destinationPort: "443",
              destinationIP: FULL_IP,
              processPath: PROCESS_PATH,
            },
          },
          {
            id: "conn-demo-02",
            upload: 512,
            download: 256,
            start: started,
            chains: ["REJECT"],
            rule: "Match",
            metadata: {
              host: FULL_IP,
              network: "udp",
              destinationPort: "53",
            },
          },
        ],
      });
    }
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: coreAlive, message: coreAlive ? "running" : "stopped", version: "test" },
        selected: "n1",
        port: 50390,
        revision: 1,
        sources: 1,
      });
    }
    if (url.includes("/api/chain-map")) {
      return jsonResponse({ hops: [], hop_count: 0, egress_mihomo_name: "" });
    }
    if (url.includes("/api/desktop/session")) {
      return jsonResponse({ restore_core_on_launch: false, advanced_features: false });
    }
    if (url.includes("/api/desktop/setup")) {
      return jsonResponse({ windows: true, needs_init: false, core: "ok" });
    }
    if (url.includes("/api/desktop/shortcut")) {
      return jsonResponse({ windows: true, present: false });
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
  const text = (globalThis.document?.body?.textContent || "").slice(0, 500);
  throw new Error(`timed out waiting for connections page: ${JSON.stringify(text)}`);
}

async function renderApp(opts = {}) {
  const window = installDom();
  mockFetch(opts);
  const errors = [];
  window.addEventListener("error", (ev) => {
    errors.push(String(ev.error || ev.message || ev));
  });
  const origError = console.error;
  console.error = (...args) => {
    errors.push(args.map(String).join(" "));
    origError(...args);
  };
  const vite = await createServer({
    root,
    server: { middlewareMode: true },
    appType: "custom",
    logLevel: "error",
  });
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
        { initialEntries: ["/connections"] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );
  return { window, vite, reactRoot, errors, origError };
}

async function cleanup(ctx) {
  try {
    ctx.reactRoot?.unmount();
  } catch {}
  console.error = ctx.origError;
  await ctx.vite.close();
  ctx.window.close();
}

const success = await renderApp({ failConnections: false, coreAlive: true });
try {
  await waitFor(() => {
    const text = document.body.textContent || "";
    return (
      text.includes("api.example.com:443") &&
      text.includes("传输") &&
      text.includes("时长") &&
      text.includes("会话 ID") &&
      text.includes("conn-demo-01")
    );
  });

  const beforeSearch = document.body.textContent || "";
  for (const need of [
    "TCP",
    "UDP",
    "会话 ID",
    "conn-demo-01",
    "实际出口链路",
    "目标",
    "规则与出口",
    "geosite:openai",
    "match → REJECT",
    "127.0.0.1:50390",
    "断开全部",
  ]) {
    if (!beforeSearch.includes(need)) {
      throw new Error(`missing ${need} in ${JSON.stringify(beforeSearch.slice(0, 600))}`);
    }
  }
  if (!/00:02:\d{2}/.test(beforeSearch)) {
    throw new Error(`missing duration column: ${JSON.stringify(beforeSearch.slice(0, 400))}`);
  }
  for (const leak of [FULL_IP, "Secret Browser", "browser.exe", USERNAME, "DIRECT", "processPath", "来源进程"]) {
    if (beforeSearch.includes(leak)) {
      throw new Error(`connections page leaked ${leak}`);
    }
  }
  if (beforeSearch.includes(PROCESS_PATH)) {
    throw new Error("connections page leaked process path");
  }
  if (!beforeSearch.includes("203.0.113.0/24")) {
    throw new Error("expected masked destination IP in table");
  }
  const search = document.querySelector('input[type="search"]');
  if (!search) throw new Error("missing search box");
  if ((search.getAttribute("placeholder") || "").includes("进程")) {
    throw new Error("search placeholder must not invite process-path lookup");
  }

  const detailBtn = [...document.querySelectorAll("button")].find((b) => b.textContent === "详情");
  if (!detailBtn) throw new Error("missing details button");
  detailBtn.click();
  await waitFor(() => (document.body.textContent || "").includes("连接详情"));
  const afterDetail = document.body.textContent || "";
  for (const leak of [FULL_IP, "Secret Browser", "browser.exe", USERNAME, PROCESS_PATH]) {
    if (afterDetail.includes(leak)) {
      throw new Error(`connection detail leaked ${leak}`);
    }
  }

  const valueSetter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value")?.set;
  if (!valueSetter) throw new Error("missing input value setter");
  valueSetter.call(search, "openai");
  const propsKey = Object.keys(search).find((k) => k.startsWith("__reactProps"));
  const props = propsKey ? search[propsKey] : null;
  if (props?.onChange) {
    props.onChange({ target: search, currentTarget: search });
  } else {
    search.dispatchEvent(new window.Event("input", { bubbles: true }));
  }
  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("当前 1 条活跃连接") && text.includes("api.example.com:443") && !text.includes("203.0.113.0/24");
  });
  console.log("connections page rendered search, transport, duration, and details");
} catch (err) {
  console.error(err);
  process.exitCode = 1;
} finally {
  await cleanup(success);
}

const failed = await renderApp({ failConnections: true, coreAlive: true });
try {
  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("获取失败") && text.includes("前往「诊断」");
  });
  const diag = [...document.querySelectorAll("a")].find((a) => (a.textContent || "").includes("诊断"));
  if (!diag || diag.getAttribute("href") !== "/diagnostics") {
    throw new Error("load failure must link to diagnostics");
  }
  console.log("connections load failure links to diagnostics");
} catch (err) {
  console.error(err);
  process.exitCode = 1;
} finally {
  await cleanup(failed);
}

const stopped = await renderApp({ coreAlive: false });
try {
  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("核心未运行") && text.includes("前往「概览」启动核心");
  });
  const overview = [...document.querySelectorAll("a")].find((a) => (a.textContent || "").includes("概览"));
  if (!overview || overview.getAttribute("href") !== "/overview") {
    throw new Error("stopped core must link to overview");
  }
  const text = document.body.textContent || "";
  if (text.includes("api.example.com:443") || text.includes(FULL_IP) || text.includes("browser.exe")) {
    throw new Error("stopped core must not render connection rows or leaks");
  }
  console.log("connections stopped-core empty state links to overview");
} catch (err) {
  console.error(err);
  process.exitCode = 1;
} finally {
  await cleanup(stopped);
  process.exit(process.exitCode ?? 0);
}

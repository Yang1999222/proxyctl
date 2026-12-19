/**
 * A8 diagnostics page: stop checks, copy a redacted summary, retry one failed step.
 * Reverse checks: copied summary must not contain credentials or full IPs.
 */
import { createServer } from "vite";
import { Window } from "happy-dom";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import * as React from "react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const SECRET_USER = "diag-user-must-not-leak";
const SECRET_PASS = "diag-pass-must-not-leak";
const SECRET_TOKEN = "diag-token-must-not-leak";
const FULL_IPV4 = "203.0.113.77";
const FULL_IPV6 = "2001:db8:abcd:12:3456:789a:bcde:f012";
const LOOPBACK = "127.0.0.1";

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function installDom() {
  const window = new Window({ url: "http://127.0.0.1/diagnostics" });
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
    "AbortController",
    "AbortSignal",
    "DOMException",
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

function clickButton(label) {
  const buttons = [...document.querySelectorAll("button")];
  const btn = buttons.find((b) => (b.textContent || "").trim() === label);
  if (!btn) throw new Error(`button not found: ${label}`);
  btn.click();
  return btn;
}

function buttonLabels() {
  return [...document.querySelectorAll("button")].map((b) => (b.textContent || "").trim());
}

async function waitFor(predicate, timeoutMs = 5000, label = "condition") {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (predicate()) return;
    await new Promise((r) => setTimeout(r, 40));
  }
  throw new Error(`timed out waiting for ${label}: ${JSON.stringify((document.body.textContent || "").slice(0, 400))}`);
}

function assertNoSecrets(text, where) {
  const leaks = [SECRET_USER, SECRET_PASS, SECRET_TOKEN, FULL_IPV4, FULL_IPV6, LOOPBACK].filter((s) =>
    text.includes(s),
  );
  if (leaks.length) {
    throw new Error(`${where} leaked ${leaks.join(", ")}: ${JSON.stringify(text)}`);
  }
}

const window = installDom();
let copied = "";
const clipboard = {
  writeText: async (text) => {
    copied = String(text);
  },
};
try {
  Object.defineProperty(globalThis.navigator, "clipboard", { configurable: true, value: clipboard });
} catch {
  globalThis.navigator.clipboard = clipboard;
}

const state = {
  coreAlive: false,
  hangStatus: false,
  leakOnCheck: false,
  statusCalls: 0,
  checkCalls: 0,
};

function mockFetch() {
  const fetchImpl = async (input, init = {}) => {
    const url = String(input);
    const signal = init.signal;
    const abortError = () => {
      const err = new Error("aborted");
      err.name = "AbortError";
      throw err;
    };
    if (signal?.aborted) abortError();

    const waitOrAbort = (ms) =>
      new Promise((resolveWait, reject) => {
        const t = setTimeout(resolveWait, ms);
        signal?.addEventListener("abort", () => {
          clearTimeout(t);
          const err = new Error("aborted");
          err.name = "AbortError";
          reject(err);
        });
      });

    if (url.includes("/api/desktop/session")) {
      return jsonResponse({ restore_core_on_launch: false, advanced_features: false });
    }
    if (url.includes("/api/desktop/setup")) {
      return jsonResponse({ windows: true, needs_init: false, core: "missing" });
    }
    if (url.includes("/api/desktop/shortcut")) {
      return jsonResponse({ windows: true, present: false });
    }
    if (url.includes("/api/diagnostics/presets") && !url.includes("/run")) {
      return jsonResponse({
        presets: [
          { id: "site_unreachable", title: "站点打不开", description: "" },
          { id: "ip_drift", title: "出口 IP 异常", description: "" },
          { id: "stale_tunnel", title: "换节点后仍像旧线路", description: "" },
        ],
      });
    }
    if (url.includes("/api/tun/capabilities")) {
      return jsonResponse({ notes: "" });
    }
    if (url.includes("/api/diagnostics") && (!init.method || init.method === "GET")) {
      return jsonResponse({
        static_ip: true,
        bound_ipv4: "",
        dns_policy: "off",
        flush_connections_after_reload: false,
        tun_enabled: false,
      });
    }
    if (url.includes("/api/diagnostics") && init.method === "POST") {
      return jsonResponse({ static_ip: true, dns_policy: "off" });
    }
    if (url.includes("/api/status")) {
      state.statusCalls += 1;
      if (state.hangStatus) await waitOrAbort(8000);
      return jsonResponse({
        core: {
          controller_alive: state.coreAlive,
          message: state.coreAlive ? "mihomo 控制接口就绪" : "mihomo 未运行",
        },
        selected: "",
        port: 17890,
        revision: 1,
        sources: 0,
      });
    }
    if (url.includes("/api/check")) {
      state.checkCalls += 1;
      if (state.leakOnCheck) {
        return jsonResponse({
          ok: false,
          fetch_error: `socks5://${SECRET_USER}:${SECRET_PASS}@${LOOPBACK}:17890 password=${SECRET_PASS} token=${SECRET_TOKEN} egress ${FULL_IPV4} via ${FULL_IPV6}`,
        });
      }
      if (!state.coreAlive) {
        return jsonResponse({ error: "核心未运行" }, 400);
      }
      return jsonResponse({ ok: true, delay_ms: 42 });
    }
    return jsonResponse({});
  };
  globalThis.fetch = fetchImpl;
  if (globalThis.window) globalThis.window.fetch = fetchImpl;
}

mockFetch();

  const vite = await createServer({
    root,
    server: { middlewareMode: true, hmr: false, watch: null },
    appType: "custom",
    logLevel: "error",
  });

let reactRoot;
try {
  const summary = await vite.ssrLoadModule("/src/lib/diagnosticSummary.ts");
  const dirty = [
    {
      title: "出口",
      state: "fail",
      detail: `socks5://${SECRET_USER}:${SECRET_PASS}@${LOOPBACK}:17890 password=${SECRET_PASS} token=${SECRET_TOKEN} ${FULL_IPV4} ${FULL_IPV6} Authorization: Bearer ${SECRET_TOKEN}`,
    },
  ];
  const built = summary.buildDiagnosticSummary(dirty);
  if (!built.includes("proxyctl 诊断摘要")) {
    throw new Error(`summary missing header: ${built}`);
  }
  assertNoSecrets(built, "buildDiagnosticSummary");
  const once = summary.redactDiagnosticText(dirty[0].detail);
  const twice = summary.redactDiagnosticText(once);
  if (once !== twice) throw new Error(`redaction not idempotent: ${once} vs ${twice}`);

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
        { initialEntries: ["/diagnostics"] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );

  await waitFor(() => (document.body.textContent || "").includes("复制诊断摘要"), 5000, "diagnostics page");
  const text0 = document.body.textContent || "";
  for (const keep of ["症状排查", "高级功能", "开始诊断"]) {
    if (!text0.includes(keep)) throw new Error(`missing ${keep}`);
  }
  if (text0.includes("启用 TUN")) throw new Error("TUN visible while advanced is off");

  state.hangStatus = true;
  clickButton("开始诊断");
  await waitFor(() => buttonLabels().includes("停止检查"), 3000, "stop button");
  clickButton("停止检查");
  await waitFor(() => (document.body.textContent || "").includes("检查已停止"), 3000, "stopped state");
  state.hangStatus = false;

  state.coreAlive = false;
  state.leakOnCheck = false;
  clickButton("开始诊断");
  await waitFor(
    () =>
      buttonLabels().includes("开始诊断") &&
      buttonLabels().includes("重试此项") &&
      (document.body.textContent || "").includes("完成步骤 4/4"),
    5000,
    "failed retry",
  );
  const afterFail = document.body.textContent || "";
  if (!afterFail.includes("失败")) throw new Error("expected a failed step");

  const statusBeforeRetry = state.statusCalls;
  const checkBeforeRetry = state.checkCalls;
  state.coreAlive = true;
  const retryButtons = [...document.querySelectorAll("button")].filter((b) => (b.textContent || "").trim() === "重试此项");
  if (!retryButtons.length) throw new Error("retry button missing");
  retryButtons[0].click();
  await waitFor(() => state.statusCalls > statusBeforeRetry, 4000, "retry status call");
  await waitFor(() => !(document.body.textContent || "").includes("检查中"), 4000, "retry finished");
  if (state.checkCalls !== checkBeforeRetry) {
    throw new Error(`retrying core should not rerun egress check: before=${checkBeforeRetry} after=${state.checkCalls}`);
  }

  state.leakOnCheck = true;
  state.coreAlive = true;
  clickButton("开始诊断");
  await waitFor(() => (document.body.textContent || "").includes("失败"), 5000, "leaky check failed");
  copied = "";
  clickButton("复制诊断摘要");
  await waitFor(() => copied.includes("proxyctl 诊断摘要"), 3000, "clipboard summary");
  assertNoSecrets(copied, "copied diagnostic summary");
  if (copied.includes("socks5://diag-user")) {
    throw new Error(`proxy userinfo leaked in summary: ${copied}`);
  }

  const pageText = document.body.textContent || "";
  if (!pageText.includes("症状排查") || !pageText.includes("高级功能")) {
    throw new Error("symptom or advanced sections missing after checks");
  }
  if (pageText.includes("启用 TUN")) throw new Error("TUN expanded on diagnostics page");

  console.log("diagnostics page stop/copy/retry and summary redaction passed");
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

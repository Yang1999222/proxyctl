/**
 * A8 diagnostics page: stop checks, copy a redacted summary, retry one failed step.
 * Reverse checks: copied summary must not contain credentials or full IPs.
 * Ordinary socks5 hops stay named; residential wording stays behind Advanced.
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
const RESIDENTIAL_HOP = "美国住宅 A";
const ENTRY_HOP = "香港 01";
const ORDINARY_HOP = "local-test-node";
const LOCAL_CORE_PATH = "C:\\\\Program Files\\\\proxyctl\\\\mihomo.exe";
const DEV_COPY = ["P5.3", "Workbench", "mihomo", "Mihomo"];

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

function buttonText(el) {
  return (el.textContent || "").replace(/\s+/g, "");
}

function clickButton(label) {
  const buttons = [...document.querySelectorAll("button")];
  const btn = buttons.find((b) => {
    const text = buttonText(b);
    const aria = (b.getAttribute("aria-label") || "").trim();
    return text === label || text.endsWith(label) || aria === label;
  });
  if (!btn) throw new Error(`button not found: ${label}; have ${buttons.map(buttonText).join(" | ")}`);
  btn.click();
  return btn;
}

function buttonLabels() {
  return [...document.querySelectorAll("button")].map((b) => buttonText(b));
}

function hasButton(label) {
  return buttonLabels().some((text) => text === label || text.endsWith(label));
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
  advanced: false,
  ordinaryHop: false,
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
      return jsonResponse({ restore_core_on_launch: false, advanced_features: !!state.advanced });
    }
    if (url.includes("/api/desktop/setup")) {
      return jsonResponse({ windows: true, needs_init: false, core: "verified" });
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
          version: state.coreAlive ? "v1.19.34" : "",
          message: state.coreAlive ? "mihomo 控制接口就绪" : "mihomo 未运行",
        },
        selected: "",
        port: 17890,
        revision: 1,
        sources: 0,
        applied_hops: state.coreAlive
          ? state.ordinaryHop
            ? [{ name: ORDINARY_HOP, type: "socks5", role: "exit" }]
            : [
                { name: ENTRY_HOP, type: "ss", role: "transit" },
                { name: RESIDENTIAL_HOP, type: "socks5", role: "exit" },
              ]
          : [],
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
  const chain = await vite.ssrLoadModule("/src/lib/diagnosticChain.ts");
  const ordinarySocks = [{ name: ORDINARY_HOP, type: "socks5", role: "exit" }];
  const ordinaryHttp = [{ name: "office-http", type: "http", role: "exit" }];
  const residentialHops = [
    { name: ENTRY_HOP, type: "ss", role: "transit" },
    { name: RESIDENTIAL_HOP, type: "socks5", source_name: "slot", role: "exit" },
  ];
  const ordinaryOff = chain.formatDiagnosticChain(ordinarySocks, false, true);
  if (ordinaryOff !== ORDINARY_HOP) {
    throw new Error(`ordinary socks5 should show the exit node name, got ${ordinaryOff}`);
  }
  if (ordinaryOff.includes("住宅落地") || ordinaryOff.includes("住宅")) {
    throw new Error(`ordinary socks5 must not use residential wording: ${ordinaryOff}`);
  }
  const ordinaryOn = chain.formatDiagnosticChain(ordinarySocks, true, true);
  if (ordinaryOn !== ORDINARY_HOP || ordinaryOn.includes("住宅落地")) {
    throw new Error(`ordinary socks5 must stay the exit node when advanced is on, got ${ordinaryOn}`);
  }
  const httpOff = chain.formatDiagnosticChain(ordinaryHttp, false, true);
  if (httpOff !== "office-http" || httpOff.includes("住宅落地")) {
    throw new Error(`ordinary http hop should show the exit node name, got ${httpOff}`);
  }
  const residentialOff = chain.formatDiagnosticChain(residentialHops, false, true);
  if (residentialOff.includes(RESIDENTIAL_HOP) || residentialOff.includes("住宅落地") || residentialOff.includes("住宅")) {
    throw new Error(`advanced-off residential chain leaked residential wording: ${residentialOff}`);
  }
  if (!residentialOff.includes(ENTRY_HOP) || !residentialOff.includes("出口节点")) {
    throw new Error(`advanced-off residential chain should keep the entry hop and a generic exit: ${residentialOff}`);
  }
  const residentialOn = chain.formatDiagnosticChain(residentialHops, true, true);
  if (!residentialOn.includes(RESIDENTIAL_HOP) || !residentialOn.includes(ENTRY_HOP)) {
    throw new Error(`advanced-on residential chain should show the residential hop name: ${residentialOn}`);
  }
  if (chain.hopLooksResidential({ name: ORDINARY_HOP, type: "socks5" })) {
    throw new Error("ordinary socks5 hop was classified as residential");
  }
  if (!chain.hopLooksResidential({ name: RESIDENTIAL_HOP, type: "socks5" })) {
    throw new Error("named residential hop was not classified as residential");
  }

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
  for (const keep of [
    "本机与环境",
    "本机核心",
    "认证监听",
    "随包核心 SHA-256",
    "MATCH,REJECT",
    "DNS 路径",
    "症状排查",
    "系统代理提示",
    "高级功能",
    "开始检查",
    "无法连接",
    "异常时链路默认 REJECT 阻断",
    "不会回退直连",
  ]) {
    if (!text0.includes(keep)) throw new Error(`missing ${keep}`);
  }
  if (text0.includes("启用 TUN")) throw new Error("TUN visible while advanced is off");
  if (text0.includes("直连模式") || text0.includes("MATCH,DIRECT")) {
    throw new Error("diagnostics page must not offer a direct mode");
  }
  if (text0.includes(RESIDENTIAL_HOP)) {
    throw new Error("residential hop name visible while advanced is off");
  }
  if (text0.includes("住宅落地")) {
    throw new Error("residential landing wording visible while advanced is off");
  }
  for (const phrase of DEV_COPY) {
    if (text0.includes(phrase)) throw new Error(`developer copy still on diagnostics: ${phrase}`);
  }
  if (/\bapply\b/i.test(text0)) throw new Error("developer copy still on diagnostics: apply");
  if (text0.includes(LOCAL_CORE_PATH) || text0.includes("mihomo.exe") || text0.includes("Program Files")) {
    throw new Error("diagnostics page leaked a local core path");
  }

  function clickCheck() {
    if (hasButton("开始检查")) return clickButton("开始检查");
    return clickButton("重新检查");
  }

  state.hangStatus = true;
  clickCheck();
  await waitFor(() => hasButton("停止检查"), 3000, "stop button");
  const mid = document.body.textContent || "";
  if (!mid.includes("检查进行中")) throw new Error("expected in-progress copy");
  if (!mid.includes("等待前置连通性检查完成后执行")) {
    throw new Error("later steps should wait while the current step runs");
  }
  clickButton("停止检查");
  await waitFor(() => (document.body.textContent || "").includes("检查已停止"), 3000, "stopped state");
  state.hangStatus = false;

  state.coreAlive = false;
  state.leakOnCheck = false;
  clickCheck();
  await waitFor(
    () =>
      (hasButton("开始检查") || hasButton("重新检查")) &&
      hasButton("重试此项") &&
      (document.body.textContent || "").includes("已完成 4 / 4"),
    5000,
    "failed retry",
  );
  const afterFail = document.body.textContent || "";
  if (!afterFail.includes("失败")) throw new Error("expected a failed step");
  if (!afterFail.includes("REJECT")) throw new Error("failed steps must mention REJECT");
  if (!afterFail.includes("前往「链路」排查")) throw new Error("failed chain step should offer 前往「链路」排查");
  assertNoSecrets(afterFail.replaceAll("127.0.0.1", ""), "failed diagnostics page");

  const statusBeforeRetry = state.statusCalls;
  const checkBeforeRetry = state.checkCalls;
  state.coreAlive = true;
  const retryButtons = [...document.querySelectorAll("button")].filter((b) => buttonText(b).endsWith("重试此项"));
  if (!retryButtons.length) throw new Error("retry button missing");
  retryButtons[0].click();
  await waitFor(() => state.statusCalls > statusBeforeRetry, 4000, "retry status call");
  await waitFor(() => !(document.body.textContent || "").includes("检查中"), 4000, "retry finished");
  if (state.checkCalls !== checkBeforeRetry) {
    throw new Error(`retrying core should not rerun egress check: before=${checkBeforeRetry} after=${state.checkCalls}`);
  }
  const afterCoreRetry = document.body.textContent || "";
  if (!afterCoreRetry.includes("仅回环监听 · 127.0.0.1:17890")) {
    throw new Error(`core success should show the loopback listen address: ${afterCoreRetry.slice(0, 500)}`);
  }
  if (afterCoreRetry.includes("127.0.0.0/24")) {
    throw new Error("loopback listen address was masked on the diagnostics page");
  }

  state.leakOnCheck = true;
  state.coreAlive = true;
  clickCheck();
  await waitFor(() => (document.body.textContent || "").includes("失败"), 5000, "leaky check failed");
  copied = "";
  clickButton("复制诊断摘要");
  await waitFor(() => copied.includes("proxyctl 诊断摘要"), 3000, "clipboard summary");
  assertNoSecrets(copied, "copied diagnostic summary");
  if (copied.includes("socks5://diag-user")) {
    throw new Error(`proxy userinfo leaked in summary: ${copied}`);
  }

  const pageText = document.body.textContent || "";
  if (!pageText.includes("症状排查") || !pageText.includes("高级功能") || !pageText.includes("系统代理提示")) {
    throw new Error("symptom, proxy hint, or advanced sections missing after checks");
  }
  if (pageText.includes("启用 TUN")) throw new Error("TUN expanded on diagnostics page");
  assertNoSecrets(pageText.replaceAll("127.0.0.1", ""), "diagnostics page after leaky check");
  if (pageText.includes("socks5://diag-user")) {
    throw new Error(`proxy userinfo leaked on page: ${pageText}`);
  }
  if (pageText.includes(RESIDENTIAL_HOP)) {
    throw new Error("residential hop name visible after checks while advanced is off");
  }
  if (pageText.includes("住宅落地")) {
    throw new Error("advanced-off diagnostics must not show residential landing wording");
  }
  if (!pageText.includes(ENTRY_HOP) || !pageText.includes("出口节点")) {
    throw new Error("advanced-off chain should hide the residential hop name and keep the entry hop");
  }
  for (const phrase of DEV_COPY) {
    if (pageText.includes(phrase)) throw new Error(`developer copy still on diagnostics after checks: ${phrase}`);
  }
  if (/\bapply\b/i.test(pageText)) throw new Error("developer copy still on diagnostics after checks: apply");

  console.log("diagnostics page stop/copy/retry and summary redaction passed");

  try {
    reactRoot?.unmount();
  } catch {}
  document.body.innerHTML = '<div id="root"></div>';
  state.coreAlive = true;
  state.advanced = true;
  state.leakOnCheck = false;
  reactRoot = createRoot(document.getElementById("root"));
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
  await waitFor(() => (document.body.textContent || "").includes(RESIDENTIAL_HOP), 5000, "advanced-on hop name");
  const advancedText = document.body.textContent || "";
  if (!advancedText.includes(ENTRY_HOP) || !advancedText.includes("已开启")) {
    throw new Error("advanced-on diagnostics should show the applied chain and enabled advanced flag");
  }
  console.log("diagnostics shows residential hop names when advanced is on");

  try {
    reactRoot?.unmount();
  } catch {}
  document.body.innerHTML = '<div id="root"></div>';
  state.coreAlive = true;
  state.advanced = false;
  state.ordinaryHop = true;
  state.leakOnCheck = false;
  reactRoot = createRoot(document.getElementById("root"));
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
  await waitFor(() => (document.body.textContent || "").includes("复制诊断摘要"), 5000, "ordinary hop diagnostics");
  clickButton("开始检查");
  await waitFor(() => (document.body.textContent || "").includes(ORDINARY_HOP), 5000, "ordinary socks5 hop name");
  const ordinaryText = document.body.textContent || "";
  if (ordinaryText.includes("住宅落地")) {
    throw new Error("ordinary socks5 exit was labeled as residential landing");
  }
  if (!ordinaryText.includes("已关闭")) {
    throw new Error("ordinary hop check should run with advanced off");
  }
  console.log("diagnostics shows ordinary socks5 hops as the exit node");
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

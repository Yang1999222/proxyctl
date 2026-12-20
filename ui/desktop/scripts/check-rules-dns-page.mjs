/**
 * UI regression for /rules-dns: draft banner, no direct mode, advanced-only
 * direct_domains, and per-line syntax checks.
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
  const window = new Window({ url: "http://127.0.0.1/rules-dns" });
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
    "HTMLTextAreaElement",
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

function mockFetch(advanced) {
  const fetchImpl = async (input) => {
    const url = String(input);
    if (url.includes("/api/diagnostics") && !url.includes("/rules/apply") && !url.includes("/presets")) {
      return jsonResponse({
        static_ip: false,
        dns_policy: "off",
        route_domains: ["example-proxy.test"],
        direct_domains: ["localhost.example"],
        rule_mode: "rule",
        rule_presets: {},
      });
    }
    if (url.includes("/api/desktop/session")) {
      return jsonResponse({ restore_core_on_launch: false, advanced_features: advanced });
    }
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: false, message: "stopped" },
        selected: "",
        port: 52183,
        revision: 1,
        sources: 0,
      });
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

async function waitFor(predicate, timeoutMs = 4000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (predicate()) return;
    await new Promise((r) => setTimeout(r, 50));
  }
  throw new Error("timed out waiting for rules-dns page");
}

async function renderPage(advanced) {
  const window = installDom();
  mockFetch(advanced);
  const vite = await createServer({
    root,
    server: { middlewareMode: true },
    appType: "custom",
    logLevel: "error",
  });
  const { ThemeProvider } = await vite.ssrLoadModule("/src/theme/ThemeProvider.tsx");
  const { AdvancedProvider } = await vite.ssrLoadModule("/src/lib/advanced.tsx");
  const { default: App } = await vite.ssrLoadModule("/src/App.tsx");
  const rootEl = document.getElementById("root");
  const reactRoot = createRoot(rootEl);
  reactRoot.render(
    React.createElement(
      React.StrictMode,
      null,
      React.createElement(
        MemoryRouter,
        { initialEntries: ["/rules-dns"] },
        React.createElement(
          ThemeProvider,
          null,
          React.createElement(AdvancedProvider, null, React.createElement(App)),
        ),
      ),
    ),
  );
  await waitFor(() => (document.body.textContent || "").includes("规则与 DNS"));
  await waitFor(() => {
    const route = document.querySelector('[data-testid="route-domains"]');
    return route && String(route.value || "").includes("example-proxy.test");
  });
  return { window, vite, reactRoot };
}

function setTextarea(el, value) {
  const proto = Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, "value");
  proto.set.call(el, value);
  const tracker = el._valueTracker;
  if (tracker) tracker.setValue("");
  el.dispatchEvent(new window.Event("input", { bubbles: true }));
  // happy-dom does not deliver textarea input events through React 19's delegated listener.
  const propsKey = Object.keys(el).find((k) => k.startsWith("__reactProps"));
  if (propsKey && typeof el[propsKey].onChange === "function") {
    el[propsKey].onChange({ target: el, currentTarget: el });
  }
}

const first = await renderPage(false);
try {
  const text = document.body.textContent || "";
  if (!text.includes("规则模式") || !text.includes("全局代理")) {
    throw new Error("missing rule/global mode cards");
  }
  if (!text.includes("MATCH,REJECT") || !text.includes("不回退直连")) {
    throw new Error("page must state fail-closed MATCH,REJECT");
  }
  if (
    document.querySelector('[data-testid="mode-direct"]') ||
    text.includes("直连模式") ||
    text.includes("绕过所有代理")
  ) {
    throw new Error("direct mode must not appear");
  }
  if (document.querySelector('[data-testid="direct-domains"]') || text.includes("直连域名列表")) {
    throw new Error("direct_domains must stay hidden when advanced is off");
  }
  const listen = document.querySelector('[data-testid="dns-listen"]');
  if (!listen || !listen.readOnly || /0\.0\.0\.0/.test(listen.value) || /:1053\b/.test(listen.value)) {
    throw new Error("DNS listen must stay read-only and must not claim a DNS port");
  }
  const dnsPolicy = document.querySelector('[data-testid="dns-policy"]');
  const dnsChoices = dnsPolicy ? Array.from(dnsPolicy.options).map((opt) => opt.textContent || "") : [];
  if (dnsChoices.some((label) => label.includes("自定义") || label.includes("dns.example.test"))) {
    throw new Error("DNS policy must not offer unsupported custom resolvers");
  }

  document.querySelector('[data-testid="mode-global"]').click();
  await waitFor(() => document.querySelector('[data-testid="pending-banner"]'));
  const pendingText = document.querySelector('[data-testid="pending-banner"]').textContent || "";
  if (!pendingText.includes("待应用") || !pendingText.includes("应用配置")) {
    throw new Error("pending banner must explain draft apply");
  }

  const route = document.querySelector('[data-testid="route-domains"]');
  setTextarea(route, "*.example-proxy.test\napi.dev-cluster.local\ninvalid..domain_syntax\n*.registry.example.org");
  await waitFor(() => document.querySelector('[data-testid="syntax-issues"]'));
  const issueText = document.querySelector('[data-testid="syntax-issues"]').textContent || "";
  if (!issueText.includes("第 3 行") || !issueText.includes("invalid..domain_syntax")) {
    throw new Error("syntax error must name the invalid line");
  }
  const apply = document.querySelector('[data-testid="apply-config"]');
  if (!apply.disabled) {
    throw new Error("apply must stay blocked while syntax is invalid");
  }

  document.querySelector('[data-testid="reset-changes"]').click();
  await waitFor(() => !document.querySelector('[data-testid="pending-banner"]'));
  const restored = document.querySelector('[data-testid="route-domains"]').value;
  if (!restored.includes("example-proxy.test")) {
    throw new Error("reset did not restore saved domains");
  }
  console.log("rules-dns page draft flow ok (advanced off)");
} finally {
  first.reactRoot.unmount();
  await first.vite.close();
  first.window.close();
}

const second = await renderPage(true);
try {
  await waitFor(() => document.querySelector('[data-testid="direct-domains"]'));
  const advancedText = document.body.textContent || "";
  if (advancedText.includes("直连模式") || document.querySelector('[data-testid="mode-direct"]')) {
    throw new Error("advanced mode must still omit direct routing mode");
  }
  console.log("rules-dns shows direct_domains when advanced is on");
} finally {
  second.reactRoot.unmount();
  await second.vite.close();
  second.window.close();
}

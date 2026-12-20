/**
 * UI regression: /nodes must keep rendering when GET /api/nodes returns
 * {"nodes":null} (Go nil slice). That payload previously threw
 * "Cannot read properties of null (reading 'forEach')" and blanked the window.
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
  const window = new Window({ url: "http://127.0.0.1/nodes" });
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

function mockFetch() {
  const fetchImpl = async (input) => {
    const url = String(input);
    if (url.includes("/api/nodes") && !url.includes("/delay") && !url.includes("/rank") && !url.includes("/unlock")) {
      return jsonResponse({ nodes: null });
    }
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: false, message: "stopped" },
        selected: "",
        port: 52183,
        revision: 1,
        sources: 0,
        user: "pc_test",
      });
    }
    if (url.includes("/api/import/candidates")) {
      return jsonResponse({
        candidates: [
          {
            id: "c-secret",
            label: "Clash Verge",
            path: "C:\\\\Users\\\\secret\\\\clash\\\\config.yaml",
            supported: true,
            node_count: 1,
            location: "本地",
          },
        ],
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

async function waitFor(predicate, timeoutMs = 4000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (predicate()) return;
    await new Promise((r) => setTimeout(r, 50));
  }
  throw new Error("timed out waiting for nodes page to render");
}

const window = installDom();
mockFetch();

const errors = [];
window.addEventListener("error", (ev) => {
  errors.push(String(ev.error || ev.message || ev));
});
const origError = console.error;
console.error = (...args) => {
  errors.push(args.map(String).join(" "));
  origError(...args);
};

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
        { initialEntries: ["/nodes"] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );

  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("节点") && text.includes("当前出口") && text.includes("从 Clash 导入") && text.includes("全部节点");
  });
  // The crash happens after GET /api/nodes resolves, not on first paint.
  await new Promise((r) => setTimeout(r, 400));

  const importBtn = [...document.querySelectorAll("button")].find((b) =>
    (b.textContent || "").includes("从 Clash 导入"),
  );
  if (!importBtn) throw new Error("missing Clash import entry");
  importBtn.click();
  await waitFor(() => (document.body.textContent || "").includes("从 Clash 配置导入"));

  const text = document.body.textContent || "";
  const htmlLen = rootEl.innerHTML.length;
  const crash = errors.find((e) => e.includes("forEach") || e.includes("Cannot read properties of null"));
  if (crash || htmlLen === 0 || !text.includes("工作台") || !text.includes("从 Clash 配置导入")) {
    throw new Error(
      `nodes page blanked after {"nodes":null}: htmlLen=${htmlLen} text=${JSON.stringify(text.slice(0, 200))} errors=${errors.join(" | ")}`,
    );
  }
  if (text.includes("Users\\secret") || text.includes("secret\\clash")) {
    throw new Error("nodes page leaked a local Clash config path");
  }
  if (!text.includes("MATCH,REJECT")) {
    throw new Error("empty exit should mention MATCH,REJECT");
  }
  console.log("nodes page rendered with null /api/nodes payload");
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

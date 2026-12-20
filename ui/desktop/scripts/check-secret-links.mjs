/**
 * UI regression: subscription URLs and proxy links stay hidden while typing.
 */
import { createServer } from "vite";
import { Window } from "happy-dom";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import * as React from "react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const SECRET = "typed-subscription-token-must-stay-hidden";

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function installDom() {
  const window = new Window({ url: "http://127.0.0.1/sources" });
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
    if (url.includes("/api/sources") && !url.includes("/update") && !url.includes("/interval")) {
      return jsonResponse({
        sources: [
          {
            id: "s1",
            name: "paid-sub",
            kind: "url",
            interval: 0,
            nodes: [],
          },
        ],
      });
    }
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: false, message: "stopped" },
        selected: "",
        port: 52183,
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

async function waitFor(predicate, timeoutMs = 4000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (predicate()) return;
    await new Promise((r) => setTimeout(r, 50));
  }
  throw new Error("timed out waiting for sources page to render");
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
        { initialEntries: ["/sources"] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );

  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("来源") && text.includes("paid-sub") && text.includes("添加订阅");
  });

  if ((document.body.textContent || "").includes("订阅 URL")) {
    throw new Error("subscription URL field is visible before opening 添加订阅");
  }
  const addBtn = [...document.querySelectorAll("button")].find((el) => (el.textContent || "").includes("添加订阅"));
  if (!addBtn) throw new Error("add subscription button missing");
  addBtn.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
  await waitFor(() => (document.body.textContent || "").includes("订阅 URL"));

  const inputs = [...document.querySelectorAll("input")];
  const secretInputs = inputs.filter((el) => {
    const label = el.closest("label")?.textContent || "";
    return label.includes("订阅 URL") || label.includes("socks5") || label.includes("更新 URI");
  });
  if (secretInputs.length < 2) {
    throw new Error(`expected hidden link inputs, got ${secretInputs.length}`);
  }
  for (const el of secretInputs) {
    if (el.getAttribute("type") !== "password") {
      throw new Error(`link input is not password-masked: type=${el.getAttribute("type")}`);
    }
  }

  const urlInput = secretInputs.find((el) => (el.closest("label")?.textContent || "").includes("订阅 URL"));
  if (!urlInput) throw new Error("subscription URL input missing");
  urlInput.value = `https://sub.example/subscribe?token=${SECRET}`;
  urlInput.dispatchEvent(new window.Event("input", { bubbles: true }));
  await new Promise((r) => setTimeout(r, 50));

  const text = document.body.textContent || "";
  if (text.includes(SECRET) || text.includes("https://sub.example")) {
    throw new Error("subscription URL rendered in page text");
  }
  if (urlInput.getAttribute("type") !== "password") {
    throw new Error("subscription URL became visible without the reveal control");
  }

  const editBtn = [...document.querySelectorAll("button")].find((el) => (el.textContent || "").trim() === "编辑");
  if (!editBtn) throw new Error("edit button missing");
  editBtn.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
  await waitFor(() => (document.body.textContent || "").includes("编辑来源"));
  const editInputs = [...document.querySelectorAll("input")].filter((el) =>
    (el.closest("label")?.textContent || "").includes("订阅 URL"),
  );
  const editUrlInput = editInputs[editInputs.length - 1];
  if (!editUrlInput || editUrlInput.getAttribute("type") !== "password") {
    throw new Error("edit subscription URL is not password-masked");
  }
  if ((editUrlInput.value || "").trim() !== "") {
    throw new Error("edit dialog prefilled the subscription URL");
  }
  console.log("sources page keeps subscription and proxy links hidden");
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

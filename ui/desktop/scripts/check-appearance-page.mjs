/**
 * Render /appearance and assert the Stitch appearance page: theme modes,
 * charcoal primary display, no color picker, and no credentials or paths.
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

function installDom(url) {
  const window = new Window({ url });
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
    "matchMedia",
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
  try {
    localStorage.setItem("proxyctl-ui-appearance", "light");
  } catch {
    /* ignore */
  }
  return window;
}

function mockFetch() {
  const fetchImpl = async (input) => {
    const url = String(input);
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: false, message: "stopped" },
        selected: "",
        port: 0,
        revision: 1,
        sources: 0,
      });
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
  throw new Error("timed out waiting for page render");
}

function pageText() {
  return document.body.textContent || "";
}

function findModeButton(label) {
  return [...document.querySelectorAll('[role="radio"]')].find((el) =>
    (el.textContent || "").includes(label),
  );
}

async function renderPath(vite, path) {
  const window = installDom(`http://127.0.0.1${path}`);
  mockFetch();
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
        { initialEntries: [path] },
        React.createElement(ThemeProvider, null, React.createElement(App)),
      ),
    ),
  );
  return { window, reactRoot, rootEl };
}

const vite = await createServer({
  root,
  server: { middlewareMode: true },
  appType: "custom",
  logLevel: "error",
});

let view;
try {
  view = await renderPath(vite, "/appearance");
  await waitFor(() => pageText().includes("界面主题与显示偏好设置"));
  const text = pageText();
  for (const needle of [
    "外观与配色",
    "界面主题与显示偏好设置",
    "主题模式",
    "跟随系统",
    "浅色",
    "深色",
    "产品默认采用 Notion 浅色主题",
    "主色调",
    "当前主色",
    "炭黑主色",
    "#37352f",
    "外观与配色偏好仅作用于本机桌面控制面显示。",
  ]) {
    if (!text.includes(needle)) {
      throw new Error(`appearance page missing ${JSON.stringify(needle)}: ${text.slice(0, 500)}`);
    }
  }

  const light = findModeButton("浅色");
  if (!light || light.getAttribute("aria-checked") !== "true") {
    throw new Error("light mode should be selected when stored as light");
  }

  if (document.querySelector('input[type="color"]')) {
    throw new Error("appearance page must not include a color picker");
  }
  for (const forbidden of [
    "password",
    "socks5://",
    "socks5h://",
    "DIRECT",
    "allow-lan",
    "Cage 暗色",
    "取色器",
    "住宅槽",
    "TUN",
  ]) {
    if (text.includes(forbidden)) {
      throw new Error(`appearance page leaked or added out-of-scope text ${JSON.stringify(forbidden)}`);
    }
  }
  if (/[A-Za-z]:\\/.test(text) || text.includes("/Users/") || text.includes("/home/")) {
    throw new Error("appearance page leaked a local path");
  }

  const dark = findModeButton("深色");
  if (!dark) throw new Error("missing dark mode button");
  dark.dispatchEvent(new MouseEvent("click", { bubbles: true }));
  await waitFor(() => findModeButton("深色")?.getAttribute("aria-checked") === "true");
  if (localStorage.getItem("proxyctl-ui-appearance") !== "dark") {
    throw new Error("selecting dark did not persist appearance");
  }
  if (document.documentElement.dataset.theme !== "dark") {
    throw new Error("selecting dark did not apply the dark theme");
  }

  const system = findModeButton("跟随系统");
  if (!system) throw new Error("missing system mode button");
  system.dispatchEvent(new MouseEvent("click", { bubbles: true }));
  await waitFor(() => findModeButton("跟随系统")?.getAttribute("aria-checked") === "true");
  if (localStorage.getItem("proxyctl-ui-appearance") !== "system") {
    throw new Error("selecting system did not persist appearance");
  }

  const appearanceLink = [...document.querySelectorAll("a")].find((a) =>
    (a.textContent || "").includes("外观与配色"),
  );
  if (appearanceLink && appearanceLink.getAttribute("href") !== "/appearance") {
    throw new Error("appearance nav link should point to /appearance");
  }

  console.log("appearance page rendered Stitch copy and theme controls");
} catch (err) {
  console.error(err);
  process.exitCode = 1;
} finally {
  try {
    view?.reactRoot?.unmount();
  } catch {}
  try {
    view?.window?.close();
  } catch {}
  await vite.close();
  process.exit(process.exitCode ?? 0);
}

/**
 * Render /history and /about and assert A10 copy: grouped changelog,
 * version header, app name / run mode / core engine, pending feedback.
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
const changelog = readFileSync(resolve(root, "public/changelog.md"), "utf8");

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
    if (url.includes("/changelog.md")) {
      return new Response(changelog, { status: 200, headers: { "Content-Type": "text/markdown" } });
    }
    if (url.includes("/api/desktop/app")) {
      return jsonResponse({
        app_version: "0.0.0-dev",
        goos: "windows",
        goarch: "amd64",
        manifest_default_url: "https://example.invalid/manifest.json",
        core_compat: "v1.19.34",
      });
    }
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: false, message: "stopped" },
        selected: "",
        port: 0,
        revision: 1,
        sources: 0,
      });
    }
    if (url.includes("/api/desktop/session")) {
      return jsonResponse({ restore_core_on_launch: false, update_reminders: false });
    }
    if (url.includes("/api/desktop/shortcut")) {
      return jsonResponse({ windows: true, present: false, owned: false, conflict: false });
    }
    if (url.includes("/api/desktop/setup")) {
      return jsonResponse({ windows: true, needs_init: false, core: "missing" });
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

let history;
let about;
try {
  history = await renderPath(vite, "/history");
  await waitFor(() => (document.body.textContent || "").includes("当前安装版本"));
  await waitFor(() => (document.body.textContent || "").includes("新增"));
  // App info arrives after the first paint. "当前安装版本" is already on screen
  // with "—" and the v1.19.x fallback, so wait for the mocked /api/desktop/app values.
  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("0.0.0-dev") && text.includes("v1.19.34");
  });
  const historyText = document.body.textContent || "";
  for (const needle of [
    "更新记录",
    "当前安装版本",
    "v0.0.0-dev",
    "Mihomo 核心兼容",
    "v1.19.34",
    "新增",
    "优化",
    "修复",
    "当前版本",
    "不是网络访问历史",
    "本地记录",
    "记录不含网络流量或访问历史",
  ]) {
    if (!historyText.includes(needle)) {
      throw new Error(`history page missing ${JSON.stringify(needle)}: ${historyText.slice(0, 400)}`);
    }
  }
  if (historyText.includes("password") || historyText.includes("socks5://")) {
    throw new Error("history page leaked credential-like text");
  }
  if (historyText.includes("v0.0.9") || historyText.includes("v0.0.8") || historyText.includes("2025-03-18")) {
    throw new Error("history page rendered Stitch sample versions instead of the local changelog");
  }
  const latestTitle = changelog
    .split(/\r?\n/)
    .find((line) => line.startsWith("## "))
    ?.replace(/^##\s+\d{4}-\d{2}-\d{2}\s*[—–-]\s*/, "")
    .trim();
  if (latestTitle && !historyText.includes(latestTitle)) {
    throw new Error(`history page missing latest local changelog title ${JSON.stringify(latestTitle)}`);
  }
  history.reactRoot.unmount();
  history.window.close();

  about = await renderPath(vite, "/about");
  await waitFor(() => (document.body.textContent || "").includes("应用名称"));
  // "应用名称" is static. Core compat, OS, and arch stay on the fallback until
  // /api/desktop/app resolves (core shows Mihomo v1.19.x, version/OS/arch show "—").
  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("v1.19.34") && text.includes("windows") && text.includes("amd64");
  });
  const aboutText = document.body.textContent || "";
  for (const needle of [
    "关于",
    "应用名称",
    "proxyctl",
    "运行模式",
    "本机桌面控制面",
    "核心引擎",
    "Mihomo",
    "v1.19.34",
    "windows",
    "amd64",
    "检查更新",
    "开始菜单快捷方式",
    "仅回环监听",
    "allow-lan=false",
    "强制认证与本地存储",
    "Fail-Closed",
    "MATCH,REJECT",
    "127.0.0.1",
    "控制面隔离",
    "named pipe",
    "开源协议",
    "MIT",
    "https://github.com/Yang1999222/proxyctl",
    "问题反馈方式",
    "待确认",
    "复制版本信息",
  ]) {
    if (!aboutText.includes(needle)) {
      throw new Error(`about page missing ${JSON.stringify(needle)}: ${aboutText.slice(0, 500)}`);
    }
  }
  if (
    aboutText.includes("password") ||
    aboutText.includes("socks5://") ||
    /[A-Za-z]:\\/.test(aboutText) ||
    aboutText.includes("AppData") ||
    aboutText.includes("Program Files")
  ) {
    throw new Error("about page leaked credential or local path");
  }
  if (aboutText.includes("兼容核心")) {
    throw new Error("about page still shows the old core compatibility badge");
  }
  console.log("history and about pages rendered A10 copy");
} catch (err) {
  console.error(err);
  process.exitCode = 1;
} finally {
  try {
    history?.reactRoot?.unmount();
  } catch {}
  try {
    about?.reactRoot?.unmount();
  } catch {}
  try {
    history?.window?.close();
  } catch {}
  try {
    about?.window?.close();
  } catch {}
  await vite.close();
  process.exit(process.exitCode ?? 0);
}

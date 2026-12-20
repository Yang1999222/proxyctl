/**
 * UI regression: 住宅槽 stays behind 高级, uses the polish layout, and never
 * renders plaintext addresses, credentials, full IPs, or session ids.
 */
import { createServer } from "vite";
import { Window } from "happy-dom";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import * as React from "react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const SECRET_USER = "slot-user-must-not-render";
const SECRET_PASS = "slot-pass-must-not-render";
const FULL_IP = "203.0.113.77";
const SESSION_ID = "sessFullIdMustNotRender9f3a";
const RAW_URI = `socks5h://${SECRET_USER}:${SECRET_PASS}@${FULL_IP}:1080`;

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

function slotPayload() {
  return {
    active_slot: 1,
    revision: 3,
    slots: [
      {
        index: 1,
        label: "美国静态住宅",
        endpoint_summary: `socks5h://***@${FULL_IP}:1080`,
        uri_configured: true,
        is_dynamic: false,
        session_mode: "sticky",
        country: "US",
      },
      {
        index: 2,
        label: "日本住宅",
        endpoint_summary: "socks5h://***@slot-2.example:1080",
        uri_configured: true,
        is_dynamic: false,
        session_mode: "sticky",
        country: "JP",
      },
      {
        index: 3,
        label: "欧洲备用住宅",
        endpoint_summary: "未配置",
        uri_configured: false,
        is_dynamic: true,
        session_mode: "rotating",
        country: "DE",
        rotated_session_id: SESSION_ID,
        uri: RAW_URI,
      },
    ],
  };
}

function mockFetch({ advanced, residentialGets }) {
  const fetchImpl = async (input, init) => {
    const url = String(input);
    const method = String(init?.method || "GET").toUpperCase();
    if (url.includes("/api/desktop/session")) {
      if (method === "PATCH") {
        return jsonResponse({ restore_core_on_launch: false, advanced_features: advanced });
      }
      return jsonResponse({ restore_core_on_launch: false, advanced_features: advanced });
    }
    if (url.includes("/api/status")) {
      return jsonResponse({
        core: { controller_alive: false, message: "stopped" },
        selected: "",
        port: 50390,
        revision: 3,
        sources: 0,
      });
    }
    if (url.includes("/api/desktop/setup")) {
      return jsonResponse({ windows: true, needs_init: false, core: "missing" });
    }
    if (url.includes("/api/desktop/shortcut")) {
      return jsonResponse({ windows: true, present: false });
    }
    if (url.includes("/api/residential/slots")) {
      residentialGets.count += 1;
      if (!advanced) {
        return jsonResponse({ error: "advanced features disabled" }, 403);
      }
      if (method === "PUT") {
        return jsonResponse(slotPayload());
      }
      return jsonResponse(slotPayload());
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
  throw new Error("timed out waiting for residential slots page");
}

function assertNoSecrets(text, where) {
  for (const secret of [SECRET_USER, SECRET_PASS, FULL_IP, SESSION_ID, RAW_URI, "u:p@", `${SECRET_USER}:`]) {
    if (text.includes(secret)) {
      throw new Error(`${where} leaked ${JSON.stringify(secret)}`);
    }
  }
}

async function renderApp(vite, path) {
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
  return reactRoot;
}

const vite = await createServer({
  root,
  server: { middlewareMode: true },
  appType: "custom",
  logLevel: "error",
});

let window;
let reactRoot;
try {
  window = installDom("http://127.0.0.1/residential");
  const gatedGets = { count: 0 };
  mockFetch({ advanced: false, residentialGets: gatedGets });
  reactRoot = await renderApp(vite, "/residential");
  await waitFor(() => (document.body.textContent || "").includes("属于高级功能"));
  const gatedText = document.body.textContent || "";
  if (!gatedText.includes("高级功能默认关闭")) {
    throw new Error("advanced-off gate copy missing");
  }
  if (gatedText.includes("检测全部槽位") || gatedText.includes("槽位 1")) {
    throw new Error("residential slots rendered while advanced is off");
  }
  if ([...document.querySelectorAll("nav a")].some((el) => (el.textContent || "").includes("住宅槽"))) {
    throw new Error("sidebar showed 住宅槽 while advanced is off");
  }
  if (gatedGets.count !== 0) {
    throw new Error(`gated page fetched residential slots ${gatedGets.count} times`);
  }
  assertNoSecrets(gatedText, "gated page");
  reactRoot.unmount();
  window.close();

  window = installDom("http://127.0.0.1/residential");
  const openGets = { count: 0 };
  mockFetch({ advanced: true, residentialGets: openGets });
  reactRoot = await renderApp(vite, "/residential");
  await waitFor(() => {
    const text = document.body.textContent || "";
    return text.includes("住宅槽") && text.includes("槽位 1") && text.includes("应用配置");
  });
  await new Promise((r) => setTimeout(r, 200));

  const text = document.body.textContent || "";
  const required = [
    "仅高级模式显示",
    "检测全部槽位",
    "应用配置",
    "Fail-Closed",
    "REJECT",
    "槽位 1",
    "槽位 2",
    "槽位 3",
    "美国静态住宅",
    "日本住宅",
    "欧洲备用住宅",
    "可用 · 实际运行中（已生效）",
    "socks5h://***@",
    "状态边界与异常恢复说明",
    "未配置",
    "检测加载中",
    "不可用阻断",
    "恢复路径",
  ];
  for (const item of required) {
    if (!text.includes(item)) {
      throw new Error(`slots page missing ${JSON.stringify(item)}: ${text.slice(0, 500)}`);
    }
  }
  if (text.includes("DIRECT")) {
    throw new Error("slots page mentioned DIRECT");
  }
  assertNoSecrets(text, "slots page");
  if (!text.includes("socks5h://***@203.0.113.0/24:1080") && !text.includes("socks5h://***@")) {
    throw new Error("masked endpoint missing");
  }
  if (openGets.count < 1) {
    throw new Error("advanced-on page did not load slots");
  }

  const detectAll = [...document.querySelectorAll("button")].find(
    (el) => (el.textContent || "").trim() === "检测全部槽位",
  );
  if (!detectAll || !detectAll.disabled) {
    throw new Error("检测全部槽位 should stay disabled without a slots-page probe API");
  }

  const selectBtn = [...document.querySelectorAll("button")].find((el) => (el.textContent || "").trim() === "选择");
  if (!selectBtn) throw new Error("select button missing");
  selectBtn.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
  await waitFor(() => (document.body.textContent || "").includes("已选 · 待应用"));
  const afterSelect = document.body.textContent || "";
  if (!afterSelect.includes("取消选择")) {
    throw new Error("pending slot missing 取消选择");
  }
  assertNoSecrets(afterSelect, "pending selection");

  const editBtn = [...document.querySelectorAll("button")].find((el) => (el.textContent || "").trim() === "编辑");
  if (!editBtn) throw new Error("edit button missing");
  editBtn.dispatchEvent(new window.MouseEvent("click", { bubbles: true }));
  await waitFor(() => (document.body.textContent || "").includes("更新 URI"));
  const uriInputs = [...document.querySelectorAll("input")].filter((el) =>
    (el.closest("label")?.textContent || "").includes("更新 URI"),
  );
  if (!uriInputs.length) throw new Error("URI editor missing");
  for (const el of uriInputs) {
    if (el.getAttribute("type") !== "password") {
      throw new Error(`slot URI input is not password-masked: type=${el.getAttribute("type")}`);
    }
  }
  const uriInput = uriInputs[0];
  uriInput.value = RAW_URI;
  uriInput.dispatchEvent(new window.Event("input", { bubbles: true }));
  await new Promise((r) => setTimeout(r, 50));
  const typed = document.body.textContent || "";
  assertNoSecrets(typed, "typed URI");
  if (uriInput.getAttribute("type") !== "password") {
    throw new Error("slot URI became visible without the reveal control");
  }

  console.log("residential slots page stays gated, masked, and fail-closed");
} catch (err) {
  console.error(err);
  process.exitCode = 1;
} finally {
  try {
    reactRoot?.unmount();
  } catch {}
  await vite.close();
  try {
    window?.close();
  } catch {}
  process.exit(process.exitCode ?? 0);
}

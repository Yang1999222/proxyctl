/**
 * UI regression: AI accounts wizard/detail stay free of secrets, email, and local paths.
 */
import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const files = [
  "src/pages/AIAccountsPage.tsx",
  "src/components/ai-accounts/AddAccountWizard.tsx",
  "src/components/ai-accounts/AccountDetailDrawer.tsx",
  "src/components/ai-accounts/ClientManagementPanel.tsx",
  "src/components/ai-accounts/AIAccountWorkbench.tsx",
  "src/components/ai-accounts/CredentialCustodyNote.tsx",
  "src/components/ai-accounts/LaunchBlockedDialog.tsx",
  "src/components/ai-accounts/labels.ts",
];
const navFiles = ["src/components/Sidebar.tsx", "src/App.tsx"];

const sources = files.map((rel) => ({
  rel,
  text: readFileSync(resolve(root, rel), "utf8"),
}));
const joined = sources.map((f) => f.text).join("\n");

const required = [
  "请在客户端内确认",
  "全部状态",
  "绑定链路",
  "启动方式",
  "平台",
  "资料",
  "绑定环境",
  "凭据保管",
  "登录状态由官方客户端或独立浏览器数据目录保管",
  "客户端管理",
  "扫描本机",
  "已检测到的客户端",
  "Claude Desktop",
  "Claude Code",
  "独立浏览器",
  "待验证",
  "工作台与运行记录",
  "运行记录",
  "已配置账号",
  "预检",
  "拦截",
  "启动",
];
for (const needle of required) {
  if (!joined.includes(needle)) {
    throw new Error(`AI accounts UI missing required copy: ${needle}`);
  }
}

const page = sources.find((f) => f.rel === "src/pages/AIAccountsPage.tsx")?.text ?? "";
if (!page.includes("CredentialCustodyNote")) {
  throw new Error("AI accounts page must show the read-only credential custody note");
}
if (!page.includes("ClientManagementPanel")) {
  throw new Error("AI accounts page must mount client management");
}
if (!page.includes("AIAccountWorkbench")) {
  throw new Error("AI accounts page must mount the in-page workbench and run records");
}

for (const rel of navFiles) {
  const text = readFileSync(resolve(root, rel), "utf8");
  if (text.includes("凭据管理") || text.includes("/credentials")) {
    throw new Error(`${rel} must not add a top-level credentials sidebar item`);
  }
  if (text.includes("客户端管理") || text.includes("/clients")) {
    throw new Error(`${rel} must not add a top-level client management sidebar item`);
  }
  if (text.includes("运行记录") || text.includes("/run-records") || text.includes("工作台")) {
    throw new Error(`${rel} must not add a top-level workbench or run-records sidebar item`);
  }
}

const forbidden = [
  'type="password"',
  'type="email"',
  "login_email",
  "user-data-dir",
  "browser_dir",
  "profile_path",
  "C:\\\\",
];
for (const file of sources) {
  for (const needle of forbidden) {
    if (file.text.includes(needle)) {
      throw new Error(`${file.rel} must not collect or display ${needle}`);
    }
  }
}

if (joined.includes("~/proxyctl") || joined.includes("AppData")) {
  throw new Error("AI accounts UI must not display local profile paths");
}

console.log("check-ai-accounts-page: ok");

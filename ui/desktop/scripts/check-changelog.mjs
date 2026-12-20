/**
 * Changelog parser: ## cards group items into 新增 / 优化 / 修复.
 */
import { createServer } from "vite";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");

const sample = `# UI 变更记录

## 2026-12-20 — 分组示例

### 新增
- 新增页头版本
- 含 \`code\` 与 **粗体**

### 优化
- 优化卡片排版

### 修复
- 修复空白页

## 2026-12-19 — 旧条目

- 修复「环境」页切换失败的问题
- 优化「测速」进度条
- 新增「诊断」分步检查
`;

const vite = await createServer({
  root,
  server: { middlewareMode: true },
  appType: "custom",
  logLevel: "error",
});

try {
  const { parseChangelog, changelogInlineParts } = await vite.ssrLoadModule("/src/lib/changelog.ts");
  const cards = parseChangelog(sample);
  if (cards.length !== 2) throw new Error(`expected 2 cards, got ${cards.length}`);

  const grouped = cards[0];
  const labels = grouped.groups.map((g) => g.label).join(",");
  if (labels !== "新增,优化,修复") throw new Error(`grouped labels ${labels}`);
  if (grouped.date !== "2026-12-20" || grouped.headline !== "分组示例") {
    throw new Error(`title parse ${grouped.date} ${grouped.headline}`);
  }
  if (grouped.groups[0].items.length !== 2) throw new Error("added items");

  const legacy = cards[1];
  const legacyMap = Object.fromEntries(legacy.groups.map((g) => [g.label, g.items.length]));
  if (legacyMap["修复"] !== 1 || legacyMap["优化"] !== 1 || legacyMap["新增"] !== 1) {
    throw new Error(`legacy grouping ${JSON.stringify(legacyMap)}`);
  }

  const parts = changelogInlineParts("含 `code` 与 **粗体**");
  if (!parts.some((p) => p.kind === "code" && p.value === "code")) throw new Error("code part");
  if (!parts.some((p) => p.kind === "strong" && p.value === "粗体")) throw new Error("strong part");
  if (parts.some((p) => p.value.includes("<"))) throw new Error("parser must not emit HTML");

  console.log("changelog parser grouped 新增/优化/修复");
} catch (err) {
  console.error(err);
  process.exitCode = 1;
} finally {
  await vite.close();
  process.exit(process.exitCode ?? 0);
}

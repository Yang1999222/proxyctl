# Google Stitch — proxyctl 桌面 UI

| 字段 | 值 |
|------|-----|
| 项目 | `projects/5361420927868697464` |
| 标题 | proxyctl 桌面 UI（Notion 风格） |
| 编辑器 | https://stitch.withgoogle.com |
| 设计系统 | Notion 经典亮色（主）+ Obsidian Proxy 暗色（参考） |

## 屏幕（Notion v2 · 与 main React 侧栏一致 · 2026-12-12）

Stitch MCP `update_screen` 已推送；本地备份在 **`notion/`**。

| 屏 | Screen ID | 本地文件 |
|----|-----------|----------|
| proxyctl - 概览 | `f35b851f52f847dbb3f8d940eae4fb8e` | `notion/overview.html` |
| proxyctl - 节点 | `27695440e35648499cff8382a43cd742` | `notion/nodes.html` |
| proxyctl - 来源（订阅管道） | `c4ade577deb34a26b70f490ff511e9a9` | `notion/sources.html` |
| proxyctl - 链路 | `7910dcab02454967960a9fddbd6d43d1` | `notion/routes.html` |
| proxyctl - 连接 | `1ddd14831d174e84838bd4620c42efa7` | `notion/connections.html` |
| proxyctl - 诊断 | `f56758b68fe74f1297177d5fafdfa9d6` | `notion/diagnostics.html` |
| proxyctl - 住宅三槽 | **`a7cb6a816c394648b6714c79d22612cd`**（STI-10；原 `006e8e3a…`） | `notion/residential.html` |
| proxyctl - 测速选跳板 | **`097cb198212b4855b82012c4e7dd7122`**（STI-10；原 `bb5c81d…`） | `notion/speedtest.html` |
| proxyctl - 规则与 DNS（极速） | **`913ab0c7a8e047f4927a5212198878d9`**（STI-10；原 `dc394e13…`） | `notion/rules_dns.html` |

侧栏（路线图 §5）：概览 / **住宅槽** / 来源 / 节点 / **测速** / 链路 / 连接 / 诊断；底栏 **外观与配色**、**更新记录**、运行状态。重建：`python3 scripts/build-stitch-notion-screens.py` → `notion/*.html`

## 屏幕（亮色初稿 → 本地 HTML）

| 文件 | Screen ID | 标题 |
|------|-----------|------|
| `overview.html` | `d0a56442bab24b58bece39234233a005` | 概览（旧） |
| `sources.html` | `1cda4e3909b545568ff2d8b4e30c5d09` | 来源（旧） |
| `nodes.html` | `d10eaef4ef4a4bb6aa8545c45e31cce3` | 节点（旧） |
| `routes.html` | `2779d41fc2634c8c87db0a16ecb0cdf6` | 链路（旧） |

## 屏幕（深色 Clash Cage · Stitch MCP 2026-12-11）

| Screen ID | 标题 |
|-----------|------|
| `aba2821b3f4e43798e2fbc599b79c421` | Clash Cage - 内置代理（深色） |
| `b2991d1924b14d239e2675dd316b73f8` | Clash Cage - 订阅（深色） |
| `f56758b68fe74f1297177d5fafdfa9d6` | Clash Cage - 诊断（深色） |
| `1ddd14831d174e84838bd4620c42efa7` | Clash Cage - 连接（深色） |
| `70c2a10232a449bea076966c67d7c00d` | Clash Cage - 链路（深色） |

## 设计 token（Obsidian Proxy）

| 文件 | 说明 |
|------|------|
| `obsidian-proxy-dark.tokens.json` | Stitch 设计系统 `assets/7a80c8b13fd941d99e7969a3a3fc2ef2` 暗色快照 |
| `../src/theme/stitchObsidian.ts` | 映射为 React `ThemeTokens`（**Cage 暗色** 配色） |

CI：`bash scripts/check-stitch-tokens.sh` 校验 token 与 `stitchObsidian.ts` / `tokens.ts` 一致。

## 本地 HTML 备份

| 目录 | 说明 |
|------|------|
| 根目录 `*.html` | 早期 Notion 亮色稿 |
| **`dark/`** | 深色五屏（节点 / 订阅 / **链路** / 连接 / 诊断），Stitch MCP `download_file` 落盘 |

运行时以 **React + 主题系统** 为准；可用 MCP `download_file` 拉取 HTML 到本目录。变更记 [docs/UI-CHANGELOG.md](../../docs/UI-CHANGELOG.md)。
# proxyctl 桌面 UI（Notion 风格 + Google Stitch）

P3 本地桌面壳：**React + Vite + Tailwind v4**。

现网桌面 UI 按 12 页 Notion 说明组织侧栏与页面（概览、住宅槽、来源、节点、测速、链路、环境、连接、诊断、规则与 DNS、更新记录、关于）。P9 确认后增加「AI 账号」页，绑定既有隔离环境；客户端管理放在该页内，不改写为 Stitch 稿中的工作台 / 客户端管理 / 凭据管理侧栏。链路页为单栏连接路径（本机 Mihomo → 入口节点 → 固定落地）；当前运行跟随已应用 hops，无链路时 MATCH,REJECT。规则与 DNS 仍是独立子页：草稿横幅、应用配置、重置更改与逐行语法校验；只提供规则模式与全局代理，不提供直连模式。住宅槽、TUN、直连白名单仍在「高级」开关后，默认关闭。安全红线不变：仅回环、强制认证、无链路 MATCH,REJECT、失败不回退直连、控制面只用命名管道 / Unix socket。

- **当前默认主题：** Notion 经典配色，明暗跟随系统（无本地偏好时为 `notion` + `system`）。本机系统为浅色时，界面为 Notion 亮色侧栏布局。Cage 暗色仍是可选配色，见 [UI-THEMES.md](./UI-THEMES.md)、[UI-DARK-CAGE.md](./UI-DARK-CAGE.md) 与 [UI-CHANGELOG.md](./UI-CHANGELOG.md)。
- **Stitch 源稿：** 项目 **proxyctl 桌面 UI（Notion 风格）**（`projects/5361420927868697464`），亮色 HTML 在 `ui/desktop/stitch/`；Notion 同步多屏在 `ui/desktop/stitch/notion/`；暗色 Obsidian Proxy 五屏在 `ui/desktop/stitch/dark/`（含 **链路**）。
- **Token 同步：** `ui/desktop/stitch/obsidian-proxy-dark.tokens.json` → `src/theme/stitchObsidian.ts` → 配色 **Cage 暗色**；`bash scripts/check-stitch-tokens.sh`。

## Stitch 屏幕补充登记

| 屏幕名称 | Screen ID | 导出参考 HTML | 说明 |
|----------|-----------|---------------|------|
| `proxyctl - 链路（流程图构建器）` | `1d1b75c7be7849598f63d0e72a5e9a09` | `ui/desktop/stitch/chain-builder-notion.html` | 链路流程图构建器 Notion 亮色参考稿（项目 `5361420927868697464`） |

## 运行

```bash
# 终端 1：API + 静态 UI（需先 build UI）
go run ./cmd/proxyctl serve

# 终端 2（开发）：热更新前端，代理到 API
cd ui/desktop && npm install && npm run dev
# 另开：proxyctl serve --api-only
```

- 默认地址：`http://127.0.0.1:8765`（仅本机）
- 环境变量 `PROXYCTL_UI_ROOT` 可指向任意 `dist` 目录

## 从 Stitch 替换界面

1. 在 Stitch 用提示词生成 **桌面代理客户端 / Notion 风格** 界面（侧栏：概览、来源、节点；主区卡片）。
2. 导出 **Code（Tailwind HTML）**。
3. 把各屏 HTML 拆成 `ui/desktop/src/pages/*.tsx` 中的 JSX（保留 `api.ts` 的数据调用）。
4. 或安装 [stitch-skills](https://github.com/google-labs-code/stitch-skills) 的 `react-components` skill，用 MCP 从 Stitch 项目拉屏并生成组件。

## API（与 CLI 等价）

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/init` | 初始化 store |
| GET | `/api/status` | 核心与 revision |
| GET/POST/DELETE | `/api/sources` | 订阅列表、添加、删除 |
| PUT | `/api/sources/{id}` | 编辑已导入来源（名称；订阅还可改 URL 与抓取方式） |
| POST | `/api/sources/refresh-all` | 刷新全部订阅；沿用已保存抓取方式，失败不改直连 |
| GET | `/api/nodes` | 节点列表（已脱敏） |
| POST | `/api/select` | 选出口 |
| POST | `/api/apply` `/api/start` `/api/stop` | 编译与核心 |
| POST | `/api/proxy-url` | socks5h URL（显式复制；GET 405） |
| POST | `/api/check` | delay + 可选 URL |

## 构建产物

```bash
cd ui/desktop && npm run build
# 输出 ui/desktop/dist，由 proxyctl serve 挂载
```
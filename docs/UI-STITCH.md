# proxyctl 桌面 UI（Notion 风格 + Google Stitch）

P3 本地桌面壳：**React + Vite + Tailwind v4**。

- **当前默认主题：** 暗色 Cage 布局（顶栏 节点/订阅/连接/诊断），见 [UI-DARK-CAGE.md](./UI-DARK-CAGE.md) 与 [UI-CHANGELOG.md](./UI-CHANGELOG.md)。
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
| GET/POST/DELETE | `/api/sources` | 订阅 CRUD |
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
# 暗色 Cage 风格桌面 UI

proxyctl 桌面壳对齐用户提供的 **暗色、顶栏选项卡、卡片分区** 参考（Clash Cage / Verge 类），在 **P0 单跳** 能力范围内 honest 标注 P1 占位。

## 入口

```bash
cd ui/desktop && npm ci && npm run build
go run ./cmd/proxyctl serve
```

浏览器：`http://127.0.0.1:8765`（仅本机）。

## 选项卡

| 选项卡 | 路由 | 作用 |
|--------|------|------|
| 节点 | `/` | 导入、连接方式、节点列表 |
| 订阅 | `/sources` | 订阅 URL CRUD |
| 链路 | `/routes` | 命名链、多跳、relay |
| 连接 | `/connections` | 端口、socks5h、出口检测 |
| 诊断 | `/diagnostics` | IP 规则 / DNS（UI 占位） |

顶栏右侧显示 **运行中 / 已停止**（轮询 `/api/status`）。

## 节点页流程

1. **重新检测** → `GET /api/import/candidates`
2. **导入此配置** → `POST /api/import/local`
3. 在列表中 **设为出口** → `POST /api/select`
4. **重新应用** → `POST /api/apply`；**启动核心** → `POST /api/start`
5. **测速** → `POST /api/check`

## 扫描目录（Linux）

`internal/importx/detect.go` 当前扫描：

- `~/.config/clash-verge-rev/profiles`
- `~/.config/clash-verge/profiles`
- `~/.config/clash`
- `~/.config/mihomo/profiles`

解析失败或 0 节点时按钮禁用并显示原因。

## 与 Stitch 的关系

- 亮色 Notion 四屏 HTML 仍在 `ui/desktop/stitch/`
- 运行时以 **暗色 React 实现** 为准；Stitch **Obsidian Proxy** token 已同步至配色 **Cage 暗色**（见 `ui/desktop/stitch/obsidian-proxy-dark.tokens.json`）

## 变更记录

见 [UI-CHANGELOG.md](./UI-CHANGELOG.md)。
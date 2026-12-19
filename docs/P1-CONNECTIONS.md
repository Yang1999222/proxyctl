# P1：活动连接（mihomo /connections）

## API

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/connections` | 代理 mihomo `GET /connections`（需核心运行） |
| DELETE | `/api/connections/{id}` | 关闭单条连接 |
| DELETE | `/api/connections` | 关闭全部活动连接 |

## P1.2：热重载后清空连接

- Store：`diagnostics.flush_connections_after_reload`（诊断页开关）
- `apply` / `proxyctl apply` 在 **热重载成功** 后若开启，则调用 `CloseAllConnections`
- 响应字段：`connections_closed`（仅 `reloaded=true` 时）

## UI

`ConnectionsPage` 每 3 秒轮询列表，可搜索目标 / 规则 / 链路，展示传输、时长、上下行，点选后显示会话详情，可断开单条或全部。`GET /api/connections` 去掉完整 IP 与进程路径；主机若是 IP 则只返回脱敏前缀。加载失败可前往诊断。

## 验收

- `go test ./internal/core -run FetchConnections`
- 核心运行且有流量时，桌面「连接」Tab 出现行项目
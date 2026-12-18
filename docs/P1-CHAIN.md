# P1：链式代理（dialer-proxy）

## 范围

- **单跳**：`route_hops` 长度 1，P0 行为。
- **多跳**：最多 **8** 跳固定 `node_id`；编译为 namespaced 代理名链（P2.5 `<source>:<name>`），每跳 `dialer-proxy` 指向前一跳。
- **命名链路（P1.1）**：`store.chains[]` 持久化模板；`active_chain_id` 标记当前选用的命名链；`ActivateChain` 写入 `route_hops`。
- **条件跳（P2.4）**：`RouteHop.filter` + 激活时解析，见 [P2-CHAIN-FILTER.md](./P2-CHAIN-FILTER.md)。
- **Relay 组（P1.5）**：`RouteHop.relay`（`url-test` / `fallback`）见 [P1-RELAY.md](./P1-RELAY.md)。
- **UDP 说明**：[P1-UDP.md](./P1-UDP.md)。

连接列表见 [P1-CONNECTIONS.md](./P1-CONNECTIONS.md)。外部对照见 [REFERENCE-EXTERNAL-APPS.md](./REFERENCE-EXTERNAL-APPS.md)。

## Store

- `NormalizeRoute`：1–8 跳；相邻跳不得相同 node；末跳与 `selected` 一致。
- `SetRoute(transit, exit)` / `SetRouteHops([]string)`：手动路由会清空 `active_chain_id`。
- `UpsertChain` / `DeleteChain` / `ActivateChain` / `PruneChainsAfterNodeRemoval`。

## API

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/route` | `{ exit_id, transit_id }` 或 `{ hop_ids: ["n1","n2",…] }` |
| GET | `/api/chains` | 列表 + `active_chain_id` |
| POST | `/api/chains` | `{ name, hop_ids }` 创建/覆盖 |
| DELETE | `/api/chains/{id}` | 删除 |
| POST | `/api/chains/{id}/activate` | 激活到 `route_hops` |
| POST | `/api/chains/{id}/delay` | 链路端到端 delay（需 route 与链一致且核心运行） |

## CLI

```bash
proxyctl route --hops n1,n2,n3
proxyctl chain list
proxyctl chain add "住宅双跳" <hop> <hop> …
proxyctl chain activate <name|id>
proxyctl chain rm <name|id>
```

## 测速 / check

- 活跃出口代理名为最后一跳的 namespaced 名（`compiler.ExitProxyName`）。
- 命名链测速：`POST /api/chains/{id}/delay` 走 mihomo 对末跳 delay。

## 验收

- `go test ./internal/compiler ./internal/store ./...`
- e2e：`TestP1_TwoHopConfigDialerProxy`、`TestP1_TwoHopCoreStarts`
- 手工：链路页保存命名链 → 激活 → apply → `config.yaml` 含对应 `dialer-proxy` 链
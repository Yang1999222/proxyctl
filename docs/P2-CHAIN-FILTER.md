# P2.4：链跳条件筛选

对标 SublinkPro / subs-check：命名链路某一跳可不绑定固定 `node_id`，而用 **标签 / 地区 / 类型 / 最大 TCP 延迟** 从全库节点中解析。

## Store

`RouteHop` 增加 `filter`：

| 字段 | 含义 |
|------|------|
| `tags` | 节点名子串，任一命中即可 |
| `region` | `HK`/`US`/…/`OTHER`（与节点页地区规则一致） |
| `types` | 协议类型 |
| `source_id` | 限定订阅来源 |
| `max_delay_ms` | TCP 延迟上限（需测速数据） |

激活时 `ResolveHops` 选材：有延迟数据时优先选延迟最低；有 `max_delay_ms` 时丢弃超时节点。解析结果写入 `last_resolved_ids` 便于 `route_matching`。

## API

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/chains` | `{ "name", "hops": [{ "node_id" }, { "filter": {…} }] }` |
| POST | `/api/chains/resolve` | 预览 TCP 解析 → `resolved_ids` |
| POST | `/api/chains/{id}/activate` | 自动探测筛选候选并解析 |

## UI

链路页：**最后一跳用条件筛选** + **预览解析**。

## CLI

`proxyctl chain add` 仍为固定节点；带 `max_delay_ms` 的条件链请走 API/UI 激活（会触发 TCP 探测）。

## 验收

- `go test ./internal/store -run Filter`
- 保存「固定入口 + 条件落地」→ 预览 → 激活 → apply 后 compiler 为具体 dialer-proxy 链
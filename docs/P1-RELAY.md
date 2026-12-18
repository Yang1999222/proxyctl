# P1.5：Relay 策略组（url-test / fallback）

对标 SublinkPro「中转组」与 Stitch 链路页 `url-test` 跳：中间跳可为 **自动优选组**，末跳仍为固定出口。

## Store

`RouteHop.relay`（与 `node_id` 互斥，**不能作为末跳**）：

```json
{
  "strategy": "url-test",
  "source_id": "s_airport1"
}
```

或显式成员：

```json
{ "strategy": "fallback", "node_ids": ["n_a", "n_b"] }
```

命名链模板支持 relay；`ActivateChain` 将 relay 原样写入 `route_hops`。

## Compiler

- 组名：`pc_relay_<index>`（0-based）
- `url-test` 默认 `http://www.gstatic.com/generate_204`，`interval: 300`
- 组 `dialer-proxy` 指向前一跳（与固定节点相同）
- 末跳固定节点 `dialer-proxy` 指向上一跳（组名或代理名）

## API

```http
POST /api/route
{ "hops": [
  { "relay": { "strategy": "url-test", "source_id": "s1" } },
  { "node_id": "n_exit" }
]}
```

`hop_ids` 仍仅支持全固定跳。

## UI

桌面 **链路** 页：「+ url-test 跳 / + fallback 跳」按订阅来源插入中间跳；末跳须「+ 追加跳」固定节点。

## 验收

- `go test ./internal/compiler -run Relay`
- `go test ./internal/store -run Relay`
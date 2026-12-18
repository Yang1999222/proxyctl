# P3.1：Chain Map

对标 LumaRoute 连接页 **Chain Map**：展示当前 `route_hops` 的 dialer-proxy 路径，并把 mihomo `/connections` 里的 `chains` 标签映射回 store 节点。

## API

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/chain-map` | `hops[]`（含 `mihomo_name`、`role`）、`egress_mihomo_name`；核心运行时附带 `connection_chain_samples` |

`compiler.ChainMap` / `LabelMihomoChain` 实现命名空间名反查（P2.5）。

## UI

连接页顶部 **Chain Map** 卡片：跳序卡片 + 活动连接链样本（节点友好名）。

## 验收

- `go test ./internal/compiler -run ChainMap`
- 核心运行、有 route、有流量时连接页展示跳图与链统计

## P3 余项

- **P3.2** TUN — 见 [P3-TUN.md](./P3-TUN.md)
- **P3.3** serve / Windows pipe — [P3-SERVE.md](./P3-SERVE.md)
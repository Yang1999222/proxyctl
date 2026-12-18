# P2 总览与验收

P2 在 P0 单跳与 P1 链式基础上，补齐 **DNS / 规则 / 测速 / 筛选 / 多订阅命名 / 分享链接 / 订阅刷新** 与对应桌面能力。

## 子项

| 编号 | 主题 | 文档 |
|------|------|------|
| P2.1 | DNS profile → compiler | [P2-DNS.md](./P2-DNS.md) |
| P2.2 | 直连域名白名单 | [P2-RULES.md](./P2-RULES.md) |
| P2.3 | 跨订阅测速排行 | [P2-SPEED-RANK.md](./P2-SPEED-RANK.md) |
| P2.4 | 链跳条件筛选 | [P2-CHAIN-FILTER.md](./P2-CHAIN-FILTER.md) |
| P2.5 | 节点 `<source>:<name>` | [P2-NAMESPACING.md](./P2-NAMESPACING.md) |
| P2.6 | 分享链接 importx | [P2-IMPORTX.md](./P2-IMPORTX.md) |
| P2.7 | 订阅定时刷新 | [P2-SOURCE-REFRESH.md](./P2-SOURCE-REFRESH.md) |
| P2.8 | 节点协议筛选 + trojan URI | 本文 §验收 |
| P2.9 | vmess / vless 分享链接 | [P2-IMPORTX.md](./P2-IMPORTX.md) |
| P2.10 | hysteria2 / tuic 分享链接 | [P2-IMPORTX.md](./P2-IMPORTX.md) |

矩阵见 [REFERENCE-EXTERNAL-APPS.md](./REFERENCE-EXTERNAL-APPS.md)。**unit / e2e / manual 总表**见 [TEST-PLAN.md](./TEST-PLAN.md)。

## 验收（自动化）

```bash
go test ./internal/compiler ./internal/store ./internal/importx ./...
npm --prefix ui/desktop run build
```

P2 各子项与 `importx` URI 用例映射见 [TEST-PLAN.md](./TEST-PLAN.md) §P2.6–P2.10。

## 验收（手工）

- 诊断页：DNS、直连域名、保存 → apply → `config.yaml` 含对应块
- 节点页：协议芯片筛选；排行表；粘贴 ss / socks5h / trojan / vmess / vless
- 订阅页：interval + `proxyctl serve` 或 `POST /api/sources/refresh-due`；CLI `source interval`
- 链路页：条件跳（P2.4）与 relay（P1.5）模板

## 明确不做（仍属 P3 / 可选）

- 远程 2000+ 规则集、GeoIP 全集自动下发
- 解锁检测 / SNI 检测流水线（subs-check 全量）→ P4.2 设计见 [P4-UNLOCK-PROBE.md](./P4-UNLOCK-PROBE.md)
- 分享链接全协议已覆盖 P0 YAML 白名单（P2.6–P2.10）
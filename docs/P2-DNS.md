# P2.1：DNS profile → compiler

诊断页 `dns_policy` 写入 `sources.json`，`apply` 时编译进 mihomo `dns` 段。

| `dns_policy` | compiler 行为 |
|--------------|----------------|
| `off`（默认） | `dns.enable: false`（P0：节点 `server` 走系统解析；访问目标用 `socks5h`） |
| `system` | `enable: true`，`nameserver: [system]`，`enhanced-mode: redir-host` |
| `cloudflare` | DoH `1.1.1.1` / `1.0.0.1` + `default-nameserver` |
| `google` | DoH `dns.google` + `8.8.8.8` bootstrap |

约束：

- 未监听 DNS 端口对外；`bind-address` / `allow-lan` 不变。
- 默认无 `direct_domains` 时规则仍为 `MATCH,ROUTE` / `MATCH,REJECT`；白名单见 [P2-RULES.md](./P2-RULES.md)。

验收：`go test ./internal/compiler -run DNS`
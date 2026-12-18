# P3.2：TUN 与系统代理提示

对标 LumaRoute「TUN + 系统代理」；proxyctl 仍以 **mixed 端口** 为 P0 默认，TUN 为可选编译项。

## Store

`diagnostics` 字段：

| 字段 | 说明 |
|------|------|
| `tun_enabled` | 写入 Mihomo `tun.enable` |
| `tun_stack` | `system` / `gvisor` |
| `tun_disable_auto_route` | 默认 auto-route + `dns-hijack: any:53` |
| `system_proxy_hint` | UI 提示手动配置 OS 代理（不自改 gsettings） |

启用 TUN 时 **必须先有有效 route**，否则 `Compile` 报错。

## API

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/tun/capabilities` | `/dev/net/tun` 等本机探测 |
| POST | `/api/diagnostics` | 与 DNS/直连等一并持久化 |

## Compiler

`compiler.TunBlock` → `tun:` 段；与 `mixed-port` 并存。

## 特权

Linux 下 Mihomo TUN 通常需要 **root 或 CAP_NET_ADMIN**。Cloud Agent CI 仅验证 YAML 编译，不实际拉起 TUN。

## 验收

- `go test ./internal/compiler -run Tun`
- 诊断页开关 → apply → `config.yaml` 含 `tun.enable: true`
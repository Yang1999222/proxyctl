# P2.6：importx 协议对照与分享链接

借鉴 **vpnkit** `uri.go` 与 **Sub-Store** parsers/producers 信息架构（不拷贝实现）。

## YAML 导入白名单

| type | Mihomo 字段要点 | URI 粘贴 |
|------|-----------------|----------|
| `ss` | cipher, password, server, port | ✅ `ss://` |
| `vmess` | uuid, server, port, … | ✅ `vmess://`（Base64 JSON） |
| `vless` | uuid, server, port, … | ✅ `vless://` |
| `trojan` | password, server, port, sni? | ✅ `trojan://` |
| `hysteria2` | password, server, port, sni? | ✅ `hysteria2://` / `hy2://` |
| `tuic` | uuid, password, server, … | ✅ `tuic://` |
| `socks5` | server, port, username?, password? | ✅ `socks5` / `socks5h` |

API/CLI：`importx.SupportedProxyTypes()` 与上表一致。

## URI `@` 启发（vpnkit）

在 `?` / `#` 之前取 **最后一个 `@`** 分隔 `userinfo` 与 `host:port`，避免密码中的 `@`、`/` 破坏 `net/url` 解析。

支持片段 `#节点名` 覆盖默认来源名。

## 入口

- `POST /api/import/uri` — `ParseProxyURI`
- 订阅 YAML — `ParseYAML`

## 验收

- `go test ./internal/importx -run 'ParseProxyURI|Fixtures'`
- `go test ./internal/compiler -run TestCompileFromImportURI`
- 用例表：[TEST-PLAN.md](./TEST-PLAN.md) §P2.6–P2.9
- 手工：P0 全系分享链接与 `#` 命名（无 URI e2e，见 TEST-PLAN）
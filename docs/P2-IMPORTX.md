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
| `anytls` | password, server, port, sni? | — （仅 YAML） |
| `ssr` | cipher, password, obfs, protocol, protocol-param? | — （仅 YAML；`protocol-param` 视为凭据脱敏） |

其余字段原样透传给 mihomo（如 `reality-opts`、`ws-opts`）。`wireguard` 等未列出类型跳过并在原因里注明类型。

API/CLI：`importx.SupportedProxyTypes()` 返回 URI 支持的类型（上表前 7 行）。

YAML 输入兼容 UTF-8 BOM、UTF-16（有/无 BOM）与 CRLF。只有 `proxy-providers` 的配置不会自动抓取，提示用户在「来源」页添加订阅链接（走既有订阅抓取路径，失败不回退直连）。

## 本机配置检测（`GET /api/import/candidates`）

按各客户端的索引文件列出节点配置，名称取自原软件：

| 客户端 | 目录 | 索引 → 文件 |
|--------|------|-------------|
| Clash for Windows | `~/.config/clash` | `profiles/list.yml` 的 `files[].time` |
| Clash Verge Rev / Verge / Nyanpasu | `%APPDATA%`（或 XDG / `~/.local/share`）下的 `io.github.clash-verge-rev.clash-verge-rev` 等 | `profiles.yaml` 中 `type: remote/local` 的 `file` |
| mihomo-party | `%APPDATA%/mihomo-party` | `profile.yaml` 的 `items[].id` + `.yaml` |
| FlClash / mihomo / 无索引时 | `profiles/*.yaml` | 仅列出含 `proxies` 或 `proxy-providers` 的文件 |

`cfw-settings.yaml`、`verge.yaml`、`profiles.yaml` 等软件设置文件不列出；只有端口/模式的基础 `config.yaml` 也不列出。有索引时不列出原软件遗留的旧订阅快照。索引中的文件名不得含路径分隔符。候选项只含名称、路径与计数，不含节点凭据或订阅链接。

## URI `@` 启发（vpnkit）

在 `?` / `#` 之前取 **最后一个 `@`** 分隔 `userinfo` 与 `host:port`，避免密码中的 `@`、`/` 破坏 `net/url` 解析。

支持片段 `#节点名` 覆盖默认来源名。查询值先做百分号解码（`path=%2Fws` → `/ws`）。

`trojan://` 与 `vless://` 共用的查询参数：`sni`/`peer`、`fp` → `client-fingerprint`、`alpn`（逗号分隔）、`allowInsecure`/`insecure`（仅 `1`/`true`/`yes` 时 `skip-cert-verify: true`）、`type=ws|grpc` + `path`/`host`/`serviceName` → `ws-opts`/`grpc-opts`。`vless` 的 `security=reality` 生成 `reality-opts`（`pbk` → `public-key`，`sid` → `short-id`），缺 `pbk` 时拒绝导入而不是降级成普通 TLS；未给 `fp` 时默认 `chrome`。

## 入口

- `POST /api/import/uri` — `ParseProxyURI`
- 订阅 YAML — `ParseYAML`

## 验收

- `go test ./internal/importx -run 'ParseProxyURI|Fixtures'`
- `go test ./internal/compiler -run TestCompileFromImportURI`
- 用例表：[TEST-PLAN.md](./TEST-PLAN.md) §P2.6–P2.9
- 手工：P0 全系分享链接与 `#` 命名（无 URI e2e，见 TEST-PLAN）
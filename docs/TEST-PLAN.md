# proxyctl 测试计划

与 [PLAN.md](./PLAN.md) §9、[ACCEPTANCE.md](./ACCEPTANCE.md) 对齐，覆盖已落地的 **P0–P3** 与 **P2.7–P2.10**。阶段验收细节仍以各 `P*-*.md` 为准；本文做 **unit / e2e / manual** 总表。

## 日常命令（与 CI 一致）

```bash
# 全量单元（不含 e2e）
go test ./internal/...

# P0 许可边界
bash scripts/check-no-metacubex.sh

# e2e（需 testdata/mihomo；GitHub Actions 跑 scripts/e2e-run.sh）
bash scripts/e2e-run.sh

# 桌面产物
npm --prefix ui/desktop run build

# Stitch Obsidian token 与暗色 HTML 落盘
bash scripts/check-stitch-tokens.sh
```

本地一次性冒烟：`go test ./...`（含 `test/e2e` 时需 `PROXYCTL_E2E=1` 与 mihomo，同 `scripts/e2e-run.sh`）。

## 矩阵总览

| 阶段 | 能力 | 单元 / 集成 | e2e | 手工 |
|------|------|-------------|-----|------|
| **P0** | 单跳、安全不变式、store、订阅 R10/R11 | `internal/store/*_test.go`、`internal/compiler/compiler_test.go`、`internal/importx/fetch_test.go`、`internal/core/*_test.go` | A1/A3/A4、R1–R7 → `test/e2e/e2e_test.go`、`a4_dns_test.go` | [ACCEPTANCE.md](./ACCEPTANCE.md) §冒烟 |
| **P1.1** | 命名链 ≤8 跳 | `store/chain_test.go`、`compiler/compiler_test.go`（TwoHop/ThreeHop） | `test/e2e/p1_chain_test.go` | 链路页保存 → apply |
| **P1.2** | reload 后清连接 | `store` diagnostics 字段 | — | 诊断开关 + 重载 |
| **P1.3** | 诊断预设 | `store/diagnostics` 单测 | — | `GET /api/diagnostics/presets` |
| **P1.4** | socks5h URI | `importx/uri_test.go` | — | 订阅/节点粘贴 |
| **P1.5** | relay url-test/fallback | `compiler/relay_test.go`、`store/relay_test.go` | — | 链路页 relay 跳 |
| **P2.1** | DNS → compiler | `compiler/dns_test.go` | — | 诊断页 DNS |
| **P2.2** | 直连域名规则 | `compiler/rules_test.go`、`store/routing_test.go` | — | 诊断页直连列表 |
| **P2.3** | 跨订阅排行 | `api/nodes_rank_test.go` | — | 节点页排行 |
| **P4.1** | 批量 delay | `api/delay_batch_test.go`（含 UI 常量对齐） | — | API + 节点页「测速」→ `delay-batch` |
| **P4.2** | 解锁手动标注 | `store/node_meta_test.go`、`api/node_unlock_test.go` | — | `PUT /api/nodes/{id}/unlock`、节点页 NF± |
| **P4.2** | 自动解锁探测 A1 | `unlockprobe/*_test.go`、`api/unlock_probe_test.go`、`api/unlock_probe_security_test.go`、`store/unlock_probe_test.go` | 默认跳过 `test/e2e/unlock_probe*` | 门控默认关；禁真流媒体域名入 CI；探测只经认证代理 |
| **P2.4** | 链跳筛选 | `store/hop_filter_test.go` | — | 命名链 + 区域/类型 |
| **P2.5** | `<source>:<name>` | `compiler/names_test.go` | — | 多订阅同名节点 |
| **P2.6–P2.10** | 分享链接 URI（P0 全协议） | `importx/uri_*_test.go`、`compiler/import_uri_compile_test.go` | 无全链路 mihomo（见下） | `POST /api/import/uri`、UI 粘贴 |
| **P2.7** | 订阅刷新 | `store/source_refresh_test.go` | — | serve + interval / `refresh-due` |
| **P2.8** | 协议筛选 UI | — | — | 节点页协议 chips |
| **P3.1** | Chain Map | `compiler/chain_map_test.go` | — | 连接页对照 |
| **P3.2** | TUN 块 | `compiler/tun_test.go`、`tun/capabilities_test.go` | — | 诊断 TUN 提示 |
| **P3.3** | serve / Windows pipe | `paths/paths_test.go`、`compiler/controller_test.go`（含 `IsPipeController`） | — | [P3-WINDOWS-MANUAL.md](./P3-WINDOWS-MANUAL.md) W1–W6 |

P0 用例与状态：[P0-STATUS.md](./P0-STATUS.md)。P2 子项索引：[P2-OVERVIEW.md](./P2-OVERVIEW.md)。

## P2.6–P2.10：`importx` URI 用例映射

| 协议 | 测试函数 | 文件 |
|------|----------|------|
| socks5h 基础 | `TestParseProxyURI` | `uri_test.go` |
| 密码含 `@` | `TestParseProxyURIPasswordWithAt` | `uri_test.go` |
| ss + `#` 名 | `TestParseProxyURISSPlain` | `uri_test.go` |
| trojan + sni | `TestParseProxyURITrojan` | `uri_test.go` |
| trojan ws/grpc/alpn/fp/allowInsecure | `TestParseProxyURITrojanWS`、`TestParseProxyURITrojanGRPC`、`TestParseProxyURIInsecureOnlyWhenTruthy` | `uri_transport_test.go` |
| vless REALITY（pbk/sid，缺 pbk 拒绝） | `TestParseProxyURIVLessReality*` | `uri_transport_test.go` |
| 查询值百分号解码 | `TestParseProxyURIVLessWSPercentDecoded` | `uri_transport_test.go` |
| YAML 传输/TLS 字段原样编译 | `TestCompileFromImportYAMLPreservesTransportFields` | `compiler/import_yaml_compile_test.go` |
| vmess Base64 JSON | `TestParseProxyURIVMess`、`TestParseProxyURIVMessWS` | `uri_test.go`、`uri_fixtures_test.go` |
| vless 查询串 | `TestParseProxyURIVLess`、`TestParseProxyURIVLessWS` | `uri_test.go`、`uri_fixtures_test.go` |
| hysteria2 / hy2 | `TestParseProxyURIHysteria2`、`TestParseProxyURIHy2Alias` | `uri_test.go`、`hysteria2_uri.go` |
| tuic | `TestParseProxyURITuic` | `uri_test.go`、`tuic_uri.go` |
| 回环拒绝 | `TestParseProxyURIRejectsLoopback` | `uri_test.go` |
| IPv6 host | `TestSplitProxyURIIPv6` | `uri_test.go` |
| 表驱动回归 | `TestParseProxyURIFixtures` | `uri_fixtures_test.go` |
| importx → compiler | `TestCompileFromImportURI`（含 hy2/tuic） | `compiler/import_uri_compile_test.go` |
| YAML 白名单 | `TestParseYAML` | `parse_test.go` |

运行：

```bash
go test ./internal/importx -run 'ParseProxyURI|Fixtures' -v
```

### URI 与 e2e 边界

分享链接 **不经** P0 假节点协议联调；e2e 仍以单跳 **shadowsocks** 验证出口与安全不变式。

**已在 CI 覆盖：** `ParseProxyURI` 单测 + **`importx → store → Compile`**（`TestCompileFromImportURI`），断言 runtime YAML 含 namespaced 节点且无 `DIRECT`。

**仍靠手工：** 对真实机场节点 `apply` / `start` / `check`：

1. `POST /api/import/uri` 或 UI 粘贴 → store 出现节点  
2. `proxyctl apply` + `start` → `check`（需可达节点，不入 CI）

## 文档交叉引用

| 文档 | 角色 |
|------|------|
| [ACCEPTANCE.md](./ACCEPTANCE.md) | P0 e2e 用例定义 |
| [P0-STATUS.md](./P0-STATUS.md) | P0 完成度 |
| [P2-OVERVIEW.md](./P2-OVERVIEW.md) | P2 功能与抽样验收命令 |
| [BACKLOG-STATUS.md](./BACKLOG-STATUS.md) | 阶段总览 |
| [CORE-LOCK.md](./CORE-LOCK.md) | mihomo 版本固定与升级 |
| [P3-WINDOWS-MANUAL.md](./P3-WINDOWS-MANUAL.md) | Windows pipe / serve 手工签收 |
| [P6.3-WINDOWS-UNINSTALL.md](./P6.3-WINDOWS-UNINSTALL.md) | Windows 安装版卸载、免安装快捷方式与数据保留手工签收 |
# P0 完成度（对照 ACCEPTANCE.md）

**状态：P0 已收口**（2026-12-11）。详见 [P0-A4.md](./P0-A4.md)。

| 类别 | 用例 | 状态 | 说明 |
|------|------|------|------|
| 正向 | A1 socks5h | ✅ | `test/e2e` |
| 正向 | A2 socks5 本地解析 | ⏭️ | Mihomo 可能在服务端解析；客户端应使用 socks5h（见 ACCEPTANCE） |
| 正向 | A3 HTTP 代理 | ✅ | `TestA3_HTTPProxy` |
| 正向 | A4 节点域名经系统解析 | ✅ | `TestA4_*` + [P0-A4.md](./P0-A4.md) |
| 反向 | R1 断链无 DIRECT | ✅ | e2e |
| 反向 | R2 无认证 | ✅ | e2e |
| 反向 | R3 非回环不可达 | ✅ | e2e（`10.200.0.1`） |
| 反向 | R4 空链路 REJECT | ✅ | e2e |
| 反向 | R5 控制面 | ✅ | e2e `TestR5_ControlPlane` |
| 反向 | R6 apply 失败不断流 | ✅ | e2e 编译失败不断流；热重载失败回写旧配置见 `core.PersistAndReload` 单测 |
| 反向 | R7 stop 安全 | ✅ | e2e + `internal/core/runner_test.go` |
| Store | R8 revision 冲突 | ✅ | `internal/store/store_test.go` |
| Store | R9 权限 0700/0600 | ✅ | `TestPermissions` |
| 订阅 | R10 无链路无 direct | ✅ | `internal/importx/fetch_test.go` |
| 订阅 | R11 失败不直连重试 | ✅ | `TestFetchDirectNoFallback` |
| 许可 | L1 无 metacubex | ✅ | CI `scripts/check-no-metacubex.sh` |
| 许可 | L2 sha 不符拒绝 | ✅ | `internal/core/lockfile_test.go` |

运行验收：

```bash
go test ./...
bash scripts/e2e-run.sh
```

P1–P3 与 P2.7–P2.9 测试矩阵：[TEST-PLAN.md](./TEST-PLAN.md)。

`core.lock` 策略见 [CORE-LOCK.md](./CORE-LOCK.md)。根目录固定 `v1.19.34` + sha256；`proxyctl core lock` / `core verify` / `start` 校验本机二进制。

`proxyctl init --auto-port`（API `auto_port: true`）在 `127.0.0.1:0` 分配 mixed-port，e2e 默认启用以避免端口冲突。
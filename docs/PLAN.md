# 本地代理客户端：P0 完整方案

## 0. 环境前提

- Go 1.22 或更高版本。
- mihomo 官方 release，linux-amd64。版本固定下来，SHA-256 记进仓库的 `core.lock`。
- P0 不捆绑核心。程序只负责校验，不负责下载。

## 1. 定位与边界

本机 SOCKS5/HTTP 出口管理器，流程是：导入节点 → 选链路 → 编译 mihomo 配置 → 拉起核心。

| P0 做 | P0 不做 |
|---|---|
| YAML 文件和订阅导入（只导入节点） | 全协议分享链接（P2.6 部分 URI） |
| `selected` → 单跳 `route_hops` → 编译 | 多跳、fallback、url-test（P1） |
| detach 启停、status、热重载 | TUN、系统代理、分流、GeoIP |
| 回环监听 + 强制认证 + 断链 REJECT | 捆绑核心 |

## 2. 许可

- 主程序用 MIT 许可。mihomo 只作为独立子进程运行。
- **主程序不直接或间接引入 `github.com/metacubex/*`。** CI 里加一条检查：`go list -deps ./... | grep -i metacubex` 必须为空。
- 固定核心版本，`core.lock` 记录版本、平台和 SHA-256。`start` 前校验，不匹配就拒绝启动。
- P0 不随 Release 分发核心。以后如果要分发，必须同时附上 GPL-3.0 许可证和与该二进制对应的完整源码，只放 NOTICE 不够。
- Claude Cage 的仓库和许可证已确认（MIT）。本仓库只参考其 Store / Source / Node / RouteHop 结构自行实现，不引入其任何代码。

## 3. 目录与文件

```
cmd/proxyctl/            CLI 入口
internal/store/          Store 模型、文件锁、revision、原子写
internal/importx/        YAML 解析、订阅抓取、节点校验
internal/compiler/       Store → mihomo runtime YAML
internal/core/           定位/校验核心、detach、pidfile、socket API
internal/cli/            命令与输出
test/e2e/                假节点与反向用例
docs/PLAN.md  docs/ACCEPTANCE.md
third_party/NOTICE       mihomo GPL 声明（暂不分发）
core.lock
```

运行时路径如下。目录权限都是 `0700`，含凭据的文件都是 `0600`：

| 路径 | 内容 |
|---|---|
| `~/.config/proxyctl/proxy/sources.json` | Store（含节点凭据和本地认证） |
| `~/.config/proxyctl/proxy/store.lock` | flock 锁文件 |
| `~/.local/state/proxyctl/runtime/config.yaml` | 编译产物（含凭据） |
| `~/.local/state/proxyctl/runtime/mihomo.sock` | 控制面 Unix socket |
| `~/.local/state/proxyctl/runtime/core.pid` | pidfile |
| `~/.local/state/proxyctl/runtime/core.log` | 核心日志 |

可通过 `PROXYCTL_HOME` 覆盖配置根（默认 `~/.config/proxyctl`），`PROXYCTL_STATE` 覆盖状态根（默认 `~/.local/state/proxyctl`）。

## 4. 数据模型（sources.json）

```json
{
  "version": 1,
  "revision": 7,
  "port": 17890,
  "auto_port": false,
  "auth": { "username": "pc_x8k2", "password": "<随机 32 字节 base64>" },
  "selected": "n_3f9a1c",
  "route_hops": [ { "node_id": "n_3f9a1c" } ],
  "sources": [
    {
      "id": "s_airport1",
      "name": "airport1",
      "kind": "url",
      "url": "https://…",
      "fetch_via": "route",
      "interval": 0,
      "updated_at": "2026-12-10T10:00:00Z",
      "nodes": [
        { "id": "n_3f9a1c", "name": "HK-01", "type": "ss",
          "config": { "server": "…", "port": 8388, "cipher": "…", "password": "…" } }
      ],
      "skipped": [ { "name": "local", "reason": "server 是回环地址" } ]
    }
  ]
}
```

规则：

- **节点 id** 取 `sha256(type|server|port|身份字段)` 的前 6 字节，前缀 `n_`。重复导入同一节点时 id 不变，可以去重。
- **`selected` 只是语法糖。** `select <node>` 直接写成 `route_hops = [{node_id}]`，编译器只认 `route_hops`。P0 只接受长度为 1 的 `route_hops`，P1 再放开。
- **写入流程**：加 flock 排他锁 → 读文件 → 比对调用方持有的 `revision`，不一致就报冲突 → `revision+1` → 写临时文件并 fsync → rename → fsync 目录 → 解锁。
- **API/CLI 输出一律不回显密码**，`config` 中的 password、uuid、private-key 等字段都打码。

## 5. 导入

**本地 YAML**：`proxyctl import file <path|->`

- 只读取顶层 `proxies:`，忽略 `rules`、`proxy-groups` 等其他字段。
- 每个节点必须有 `name`、`type`、`server`、`port`。`type` 必须在白名单里，白名单为 `ss`、`vmess`、`vless`、`trojan`、`hysteria2`、`tuic`、`socks5`（含 `socks5h://` 粘贴导入，见 P1.4），其他类型跳过并写明原因。
- 下面这些 server 直接拒绝入库并记录原因：回环地址（`127.0.0.0/8`、`::1`、`localhost`）、链路本地地址（`169.254/16`、`fe80::/10`）、`0.0.0.0`、`::`。私网地址只警告，仍然入库。

**订阅**：`proxyctl source add <name> --url <url> [--direct]`，以及 `proxyctl source update <name>`

- 请求头带 `User-Agent: clash.meta`。设 30s 超时，响应体上限 10 MiB，只接受 https，用 http 需要加 `--insecure-http`。
- **默认经现有链路抓取**：客户端通过本机 SOCKS（带认证）请求。核心没有运行或没有链路时，命令直接报错，提示用户显式加 `--direct`。
- `--direct` 是单次显式选择。它会记录到 `fetch_via`，但每次 update 都要重新确认，除非 source 上设置了 `fetch_via: direct`。
- **抓取失败绝不自动切换到直连**，只报错，同时保留旧的节点列表。

## 6. 编译器（Store → runtime YAML）

```yaml
mixed-port: 17890
bind-address: 127.0.0.1
allow-lan: false
ipv6: false
authentication: ["pc_x8k2:<password>"]
skip-auth-prefixes: []
external-controller: ""
external-controller-unix: mihomo.sock
external-ui: ""
geodata-mode: false
geo-auto-update: false
find-process-mode: off
unified-delay: false
profile: { store-selected: false, store-fake-ip: false }
dns: 见 diagnostics.dns_policy（P2.1，[P2-DNS.md](./P2-DNS.md)）；默认 `off` 等同 P0
mode: rule
log-level: info

proxies:
  - { name: "hop0", type: ss, server: …, port: …, … }   # 原样 config，name 改写

proxy-groups:
  - { name: "ROUTE", type: select, proxies: ["hop0"] }

rules:
  - MATCH,ROUTE
```

说明：

- **没有链路时**，`proxies` 和 `proxy-groups` 为空，规则只有 `MATCH,REJECT`。
- **节点异常时**，mihomo 对选中的出站不会回退到 DIRECT，连接会直接失败。编译产物禁止 `MATCH,DIRECT` 与出站引用 DIRECT；**P2.2** 仅允许白名单 `DOMAIN(-SUFFIX),*,DIRECT`（见 [P2-RULES.md](./P2-RULES.md)）。
- 节点名统一改写为 `hop<i>`，以免原名里的特殊字符或重名影响配置。
- 编译器做成纯函数，用 golden 文件做测试。

## 7. 核心运行

**定位核心**：按顺序查找 `--core` 参数、`PROXYCTL_CORE` 环境变量、`~/.local/share/proxyctl/bin/mihomo`、`PATH`。找到后先校验 `core.lock` 里的 SHA-256，再运行 `mihomo -v`，确认版本一致。

| 命令 | 行为 |
|---|---|
| `start` | 编译 → 用 `mihomo -t -d <dir> -f config.yaml` 预检 → setsid 后台启动，重定向日志 → 写 pidfile（pid、启动时间、exe 路径、home 目录）→ 轮询 socket `GET /version`，5s 内不就绪则判定失败并清理 |
| `status` | 只查询 socket，不依赖 PID：返回版本、监听端口、当前链路、`/proxies/ROUTE` 的状态，凭据打码 |
| `stop` | 先读 pidfile，再用 `/proc/<pid>/exe` 和 `/proc/<pid>/cmdline` 核对确实是该 mihomo、带该 `-d` 参数，**并且** socket 能响应，才发 SIGTERM，等 5s 后发 SIGKILL，最后清理 pidfile 和 sock。核对不通过就拒绝操作，并提示可能是残留文件 |
| `apply` | 编译并预检。核心运行时：备份旧配置 → `PUT /configs?force=true`（payload 为新 YAML）→ 失败则报错、回写旧配置文件，再用 `GET /configs` 和一次带认证的本地握手确认旧配置仍在生效。核心未运行时只写文件 |
| `check [--url]` | 用 `/proxies/hop0/delay` 测试连通性，带 `--url` 时再经本机 SOCKS 实际请求一次 |

`auto_port` 的做法：在 `127.0.0.1:0` 上监听拿到一个空闲端口后释放，写进 Store。`start` 之后再确认端口确实在监听，冲突就报错。

## 8. CLI 一览（P0）

```
proxyctl init                         生成目录、随机认证、空 Store
proxyctl import file <path|->
proxyctl source add|update|list|rm
proxyctl node list [--source s]       凭据打码
proxyctl select <node_id|name>        写入单跳 route_hops
proxyctl apply
proxyctl start | stop | status | check
proxyctl core verify                  校验核心版本与 SHA-256
proxyctl proxy-url                    输出 socks5h://user:pass@127.0.0.1:port（仅本机终端）
```

## 9. 实施顺序

1. 写 `docs/PLAN.md` 和 `docs/ACCEPTANCE.md`（即本文）→ 模块骨架。
2. store：锁、revision、原子写、权限，并写好 R8 和 R9 的单元测试。
3. importx：YAML 解析和地址校验，跳过的节点附原因。
4. compiler：golden 测试，并断言产物不含 `DIRECT`。
5. core：定位和校验、detach、pidfile、socket 客户端、热重载与回滚。
6. cli：把各模块串起来。
7. e2e：`test/e2e` + `scripts/e2e-run.sh`（**完成**：A1/A3/A4、R1–R7；A2 skip；见 [P0-STATUS.md](./P0-STATUS.md)、[P0-A4.md](./P0-A4.md)）。P1–P3 与导入 URI 的测试矩阵见 [TEST-PLAN.md](./TEST-PLAN.md)。
8. 订阅抓取：包括 R10 和 R11。

## 10. 后续阶段（已落地）

P1–P3 矩阵项已收口，见 [BACKLOG-STATUS.md](./BACKLOG-STATUS.md) 与 [REFERENCE-EXTERNAL-APPS.md](./REFERENCE-EXTERNAL-APPS.md)。

未定项：应用正式名称（暂用 `proxyctl`）。mihomo 固定与升级流程见 [CORE-LOCK.md](./CORE-LOCK.md)（根 `core.lock` 当前 v1.19.34）。

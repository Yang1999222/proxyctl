# proxyctl P0 验收清单

> P1–P3 与分享链接（P2.6–P2.9）的 unit/e2e/手工总表：[TEST-PLAN.md](./TEST-PLAN.md)。

## 环境

e2e 测试在 `unshare -rn` 隔离的网络命名空间里运行，里面创建一个 dummy 网卡 `10.200.0.1/24`，充当“非回环的本机地址”，即模拟局域网入口。这样测试不依赖真实网络。

## 组件

- **假节点**：第二个 mihomo 实例，用 `listeners` 起一个 shadowsocks 入站，监听 `10.200.0.1:18388`，出站为 DIRECT。它带有 `hosts: { hop-only.invalid: 10.200.0.1 }`（仅假节点能解析）。
- **目标服务**：Go 写的 HTTP 服务，监听 `10.200.0.1:18080`，返回请求计数和对端地址。

客户端一侧无法解析 `egress.test`，只有经过节点才能解析。所以 A1 能同时证明两件事：流量确实走了代理，域名确实由远端解析。

## 用例

| # | 用例 | 期望 |
|---|---|---|
| A1 | 单跳：`curl -x socks5h://u:p@127.0.0.1:P http://egress.test:18080` | 200，目标计数 +1 |
| A2 | 对照：`curl -x socks5://…` 访问同一 URL | 失败，因为本地无法解析，证明 socks5 在客户端本地解析（**Mihomo 可能对无 h 的 SOCKS 仍做远端解析** → e2e 中记为 skip，客户端应使用 `socks5h`） |
| A3 | HTTP 代理：`curl -x http://u:p@…` | 200 |
| A4 | 节点域名解析：把节点的 server 写成在 `/etc/hosts`（命名空间内）里映射的域名 | 连接成功，并记录该解析发生在系统解析器上（[P0-A4.md](./P0-A4.md)，`TestA4_NodeHostnameSystemResolver`） |
| **R1** | **断链**：停掉假节点，再分别访问 `egress.test` 和 IP 直连 `10.200.0.1:18080` | **两者都失败，目标计数不变**（证明没有回退到 DIRECT） |
| **R2** | **无认证**：不带凭据、带错误凭据各访问一次，分别走 SOCKS 和 HTTP | **SOCKS 握手失败，HTTP 返回 407** |
| **R3** | **局域网不可达**：连接 `10.200.0.1:P` 和 `[::1]:P` | **connection refused** |
| R4 | 空链路：`route_hops=[]` 时 apply，再访问 | 失败（REJECT），目标计数不变 |
| R5 | 控制面：`ss -ltn` 中只有 `127.0.0.1:P` 在监听，没有 9090 之类的 TCP 控制端口；socket 文件权限为 0600 | 满足 |
| R6 | 热重载失败：apply 一份核心会拒绝的配置 | 命令报错，A1 仍然通过 |
| R7 | stop 安全：pidfile 里写入一个不相关进程的 PID | stop 拒绝执行，那个进程不受影响 |
| R8 | Store 并发：两个进程用同一个 revision 写入 | 一个成功，另一个报冲突，文件完整 |
| R9 | 权限：检查各目录和文件权限 | 目录 0700，sources.json 和 config.yaml 0600 |
| R10 | 订阅：没有链路也没加 `--direct` 时执行 add | 报错，不发出任何请求 |
| R11 | 订阅失败：URL 返回 500 | 报错，旧节点保留，没有直连重试 |
| L1 | 许可：`go list -deps ./... \| grep metacubex` | 为空 |
| L2 | 核心校验：替换一个 SHA 不符的二进制后执行 start | 拒绝启动 |

**R1、R2、R3 是必须通过的反向用例，CI 里任何一条失败都阻断合并。**

## 手工冒烟（无 e2e 命名空间时）

```bash
go test ./...
go list -deps ./... | grep -i metacubex   # 必须无输出
proxyctl init
proxyctl import file nodes.yaml
proxyctl select <node>
proxyctl apply
proxyctl core verify
proxyctl start
proxyctl status
proxyctl check
# 反向：无认证 curl、从非 127.0.0.1 访问端口、断链后 curl 不得直连成功
proxyctl stop
```

# P8 真实节点验收套件（出口漂移 → 熔断 → 确认锚点解锁）

> **状态**：真实节点验收全自动通过（US → JP，不支持地区 HK：72 PASS / 0 FAIL / 0 MANUAL / 1 SKIP，见 §8.1）；浏览器内检查经 CDP 自动完成（§4.1）；`-SelfTest` 见 §6。  
> **脚本**：[`scripts/p8-real-node-acceptance.ps1`](../scripts/p8-real-node-acceptance.ps1)（Windows PowerShell 5.1 兼容，纯 ASCII）。  
> **对照**：[P8-DESIGN.md](./P8-DESIGN.md) §3–§5、§9；[P8-VERIFICATION-REPORT.md](./P8-VERIFICATION-REPORT.md) §5「本次未覆盖的场景」；[CORE-LOCK.md](./CORE-LOCK.md)；[P3-WINDOWS-MANUAL.md](./P3-WINDOWS-MANUAL.md)。

真实 mihomo 核心下的监听/认证/REJECT/pipe/出口门/启动已在真机验收通过。本套件补齐剩下的一块：**两个不同国家/地区的真实上游**下，出口漂移、熔断、桥接锁与 `confirm-anchor` 解锁的闭环。

---

## 1. 隔离边界

脚本每次运行都会新建一个沙箱，结束时（含失败、Ctrl+C）在 `finally` 中清理：

| 项 | 取值 |
|----|------|
| 沙箱根 | `%TEMP%\proxyctl-p8acc-<随机>`，下设 `home` / `state` / `data` |
| 环境变量 | `PROXYCTL_HOME` / `PROXYCTL_STATE` / `PROXYCTL_DATA` 指向沙箱；`PROXYCTL_CONTROLLER_PIPE=\\.\pipe\proxyctl-p8acc-<随机>`；`PROXYCTL_CORE` / `PROXYCTL_CORE_LOCK` 指向沙箱内核心与 Windows `core.lock` 副本；`PROXYCTL_SERVE_TOKEN` 为一次性随机值 |
| 服务 | 沙箱内构建的 `proxyctl.exe serve --api-only`，仅 `127.0.0.1:<随机端口>`，Bearer 鉴权 |
| 核心 | 按 `desktop/windows/mihomo.json` 下载官方 ZIP 到沙箱，校验 ZIP 与 EXE 的 SHA-256（`desktop/windows/core.lock`），并核对与根 `core.lock` 同版本；或用 `-CorePath` 指定已有 `mihomo.exe`（同样校验，复制进沙箱） |
| 不触碰 | `%APPDATA%\proxyctl`、`%LOCALAPPDATA%\proxyctl`、默认管道 `\\.\pipe\proxyctl-mihomo`；脚本在开始/结束时对前两者做指纹比对（`C.real_data_untouched`） |

清理顺序：逐个 `POST /api/profiles/{id}/stop` → `POST /api/stop` → 结束 serve → 结束任何可执行路径或命令行含本次随机标记的残留进程（含受管浏览器）→ 恢复环境变量 → 确认管道消失 → 删除沙箱。

---

## 2. 前置条件

- Windows 10/11 amd64，Windows PowerShell 5.1（或 PowerShell 7）。
- Go（`go` 在 PATH，或位于 `%ProgramFiles%\Go\bin\go.exe`），或用 `-ProxyctlExe` 提供已构建的 `proxyctl.exe`。
- 能访问 GitHub Releases 下载固定版本核心；否则用 `-CorePath` 指向与 `desktop/windows/core.lock` 摘要一致的 `mihomo.exe`。
- 已安装 Chrome 或 Edge（S1/S3 真实启动隔离浏览器）；没有则加 `-SkipBrowserLaunch`。
- **两个真实上游节点**，出口在**不同国家/地区**（节点 A = 国家 X，节点 B = 国家 Y）。支持 `proxyctl import uri` 能解析的分享链接（`socks5` / `ss` / `trojan` / `vless` / `vmess` / `hysteria2` / `tuic` 等），或单个 Clash 代理映射（以 `{` 开头的 JSON / YAML 行内映射，如 `{name: x, type: vless, server: ..., reality-opts: {...}}`），后者经 `POST /api/import/yaml` 导入，适合 Clash Verge Rev 配置里的 vless REALITY 节点。
- 可选：一个出口在中国大陆 CIDR 内的节点（S4 CN 一票否决）；一个出口在「支持清单」之外的节点（S4 不支持地区）。

---

## 3. 运行方式

在仓库根目录执行。**推荐用环境变量或 `-PromptNodes` 传节点**，避免节点链接进入 PowerShell 历史记录（PSReadLine 会把命令行写入历史文件）。

```powershell
# 方式一：环境变量（仅当前会话）
$env:PROXYCTL_ACCEPT_NODE_A = '<节点A分享链接，出口国家 X>'
$env:PROXYCTL_ACCEPT_NODE_B = '<节点B分享链接，出口国家 Y>'
# 可选
# $env:PROXYCTL_ACCEPT_NODE_CN = '<出口在中国大陆的节点>'
# $env:PROXYCTL_ACCEPT_NODE_UNSUPPORTED = '<出口在不支持地区的节点>'
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\p8-real-node-acceptance.ps1 -CountryA XX -CountryB YY
Remove-Item Env:PROXYCTL_ACCEPT_NODE_A, Env:PROXYCTL_ACCEPT_NODE_B

# 方式二：交互式粘贴（不回显）
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\p8-real-node-acceptance.ps1 -PromptNodes

# 不开浏览器调试端口，浏览器内三项改为人工确认
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\p8-real-node-acceptance.ps1 -NoBrowserCdp -Interactive

# 无节点自检（只验证管线）
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\p8-real-node-acceptance.ps1 -SelfTest
```

| 参数 | 说明 |
|------|------|
| `-NodeA` / `-NodeB` | 节点链接；默认取 `PROXYCTL_ACCEPT_NODE_A` / `_B` |
| `-NodeCN` / `-NodeUnsupported` | 可选；默认取 `PROXYCTL_ACCEPT_NODE_CN` / `_UNSUPPORTED` |
| `-CountryA` / `-CountryB` | 期望出口国家（ISO-3166 alpha-2）；给出则校验，省略则采用探针观测值 |
| `-PromptNodes` | 以 `Read-Host -AsSecureString` 输入节点 A/B |
| `-SelfTest` | 不用真实节点：A/B 改为 RFC 5737 文档地址（不可路由），验证沙箱、核心校验、API、熔断执行面、清理 |
| `-CorePath` | 使用已有 `mihomo.exe`（校验摘要后复制进沙箱）；默认按锁文件下载 |
| `-ProxyctlExe` | 使用已构建的 `proxyctl.exe`；默认 `go build ./cmd/proxyctl` 到沙箱 |
| `-MonitorIntervalSec` | 锚定环境的 `monitor_interval_sec`（30–600，默认 30），决定 S2/S5 的等待窗口 |
| `-ProbeTimeoutSec` | 出口探针超时（3–30，默认 10） |
| `-NoBrowserCdp` | 不开浏览器调试端口，浏览器内三项（`S1.browser_exit`、`S2.bridge_lock`、`S3.browser_exit`）退回人工确认 |
| `-Interactive` | 仅与 `-NoBrowserCdp` 合用：人工确认项提问 y/N 并记为 PASS/FAIL；否则记 `MANUAL` |
| `-SkipBrowserLaunch` | 不启动隔离浏览器（S1/S3 只做预检与监听器流量校验） |
| `-NoInjectFallback` | S2 监督器未合闸时**不**注入熔断，直接跳过 S2 执行面与 S3 |
| `-SkipSupervisorWait` | 跳过 S5 的监督器等待（快速回归用） |
| `-SkipNegativeProbes` | 不跑五项负向探测（审计报告照常生成） |
| `-OutDir` | 脱敏报告目录；默认 `%TEMP%\proxyctl-p8-accept-report-<时间>` |

退出码：`0` 无 FAIL；`1` 有 FAIL；`2` 参数缺失（未提供节点 A/B）。

---

## 4. 场景与预期

每一步输出 `[PASS] / [FAIL] / [MANUAL] / [SKIP] / [INFO] <id> :: <证据>`。证据中的 IP 一律掩码为 `/24`（IPv4）或 `/48`（IPv6），节点地址、凭据、令牌替换为 `***`。

### P：沙箱、隔离与核心

| ID | 预期 |
|----|------|
| `P.sandbox.isolated` | 三个根目录都在本次沙箱内，管道名唯一且不是 `proxyctl-mihomo` |
| `P.build` | `go build ./cmd/proxyctl` 成功 |
| `P.core.lock_versions` / `archive_sha256` / `exe_sha256` / `version` | 锁文件版本一致，ZIP 与 EXE 摘要匹配，`mihomo -v` 含锁定版本 |
| `P.core.proxyctl_verify` / `tampered_rejected` | `proxyctl core verify` 通过；追加 1 字节的副本被拒（L2 反向用例） |
| `P.serve.up` / `auth_required` | serve 健康；无令牌访问 `/api/status` 返回 401 |
| `P.core.start` | `POST /api/start` 成功 |
| `P.redline.config` | `external-controller-pipe` 为沙箱管道；`external-controller`、`external-ui` 为空；`allow-lan` 非 true |
| `P.redline.loopback_only` / `no_tcp_controller` | 全局与各环境端口只监听 `127.0.0.1`；核心进程无其他 TCP 监听 |
| `P.redline.auth_required` | 无认证 CONNECT → 407；错误凭据 → 407/403 |

### S1：节点 A + 国家锚点，启动放行

1. 环境 `acc-anchored` 绑定链路 A，`exit_policy = {enabled, anchor_mode: country, monitor_interval_sec, timeout_sec}`；辅助环境 `acc-probe-b` 绑定链路 B，仅用于获知 B 的出口国家。
2. 预检 A：`gate.allowed = true`；A、B 观测国家不同（否则判前置条件失败并中止）。
3. 经 A 的环境监听器独立访问 `https://www.cloudflare.com/cdn-cgi/trace`：成功（证明链路真实承载流量）。
4. 通过 `PUT /api/profiles/{id}` 写入 `anchor.country_code = X`（脚本显式绑定，不依赖监督器首次绑定）。
5. `POST /api/profiles/{id}/launch` → 200，浏览器启动；`S1.cdp_endpoint` 确认调试端口只监听 `127.0.0.1`，`S1.browser_exit` 在该浏览器内打开 trace 页，`loc` 应为 X（见 §4.1）。
6. 负向探测 + 审计报告（见下文「每个场景附带」）。

### S2：把锚定环境的链路换成 B → 漂移 → 熔断

1. `PUT` 将 `chain_id` 换为链路 B（不带 `exit_policy`，锚点保持 X）。
2. 在 `ceil(1.1 × interval) + timeout + 20s` 内轮询 `GET /api/profiles`：期望 `circuit_break.active = true`、`violation = country_drift`（`S2.supervisor_drift`）。
3. 若监督器未合闸：记 FAIL；默认随后在**沙箱**写入 `circuit-break.json`（`country_drift`）并 `POST /api/apply`（`S2.injected_break`，INFO），以便继续验证执行面。加 `-NoInjectFallback` 则不注入。
4. 熔断执行面：
   - `S2.api_break_active`：API 投影 `circuit_break.active = true`。
   - `S2.listener_reject`：沙箱 `config.yaml` 中该环境 listener 的 `proxy` 为 `REJECT`。
   - `S2.listener_traffic_blocked`：经环境监听器访问 trace 失败。
   - `S2.preflight_refused`：预检 403。
   - `S2.bridge_lock`：桥接只接受受管浏览器进程树的连接，外部进程无法直接观察 503；真实合闸后在浏览器内重新打开 trace 页，导航必须失败（如 `ERR_TUNNEL_CONNECTION_FAILED`）。CDP 本身出错（导航未执行）记 FAIL，不算“已阻断”。注入熔断时 `S2.bridge_lock` 记 SKIP（注入不会调用 `Bridge.Lock`），改由 `S2.browser_blocked` 校验浏览器内加载失败。
   - 停止浏览器后 `S2.launch_refused`：启动 403，且响应不含 `gate`（在探测前即拒绝）。
   - `S2.put_keeps_break`：不带确认的 `PUT` 不得清除熔断。

### S3：`confirm-anchor` 清除熔断并解锁

1. `POST /api/profiles/{id}/confirm-anchor`，`{"anchor":{"country_code":"Y"}}` → 200，熔断消失，锚点变为 Y。
2. `S3.listener_restored`：listener `proxy` 恢复为 `PROF_<id>`。
3. 预检放行且国家为 Y；经监听器 trace 成功；重新启动浏览器 → 200，`S3.cdp_endpoint` + `S3.browser_exit`：浏览器内 trace 的 `loc` 为 Y。

### 4.1 浏览器内检查（CDP）

- 脚本给沙箱 serve 设置 `PROXYCTL_ACCEPTANCE_BROWSER_CDP=1`。只有 `proxyctl serve`（开发/调试用）读取它，并让受管浏览器多带一个 `--remote-debugging-port=0`：Chromium 自选端口，只绑 `127.0.0.1`，端口写入沙箱内 `<user-data-dir>\DevToolsActivePort`。
- 桌面版进程内服务器拒绝开启（`EnableAcceptanceBrowserCDP` 返回错误），桌面代码不引用该开关；仅设环境变量不会开启；默认启动参数不含任何 `remote-debugging`。以上均有反向测试（`internal/api/acceptance_cdp_test.go`、`internal/browserlaunch/remote_debug_test.go`）。
- 脚本用 PowerShell 自带的 `ClientWebSocket` 连接浏览器级 CDP：`Target.createTarget` 新开标签页 → `Page.navigate` 到 `https://www.cloudflare.com/cdn-cgi/trace` → `Runtime.evaluate` 读页面正文 → 关闭标签页。页面请求走浏览器自己的代理路径（桥接 → 环境监听器 → 链路），与用户标签页一致。
- 只比较、只输出国家代码；页面里的出口 IP 只进屏蔽词表，不打印。
- 启动前删除旧的 `DevToolsActivePort`，避免读到上一次浏览器的端口。

### S4：CN 一票否决 / 不支持地区（可选）

- 提供 `-NodeCN`：新环境预检应 `allowed = false` 且 `reason` 含 `mainland_cn`，启动 403。节点出口若不在 CN CIDR 内则记 SKIP（节点不适用）。
- 提供 `-NodeUnsupported`：新环境 `require_supported_area = true`，预检应拒绝。

### S5：链路内探针不可达 → 连续 3 次 unknown → 熔断

1. 保持 S3 重新启动的隔离浏览器运行（监督器只巡检运行中的浏览器），将锚定环境的链路换成一个 RFC 5737 文档地址（`192.0.2.1`，不可路由）的单跳链路——无需真实节点，因此自检模式也会跑。真实节点运行中若没有浏览器在运行（`-SkipBrowserLaunch` 或 S3 重启失败），`S5.unknown_streak_break` 记 SKIP 并说明原因。
2. `S5.no_direct_fallback`：经监听器访问 trace **必须失败**（成功即说明回退了 DIRECT，违反红线）。
3. `S5.single_unknown_refuses`：单次 unknown 预检即拒绝（P7 fail-closed）。
4. 在 `3 × ceil(1.1 × interval) + 3 × timeout + 30s` 内期望 `violation = probe_unknown` 的熔断，且 listener 变为 `REJECT`。真实节点运行中未熔断记 FAIL；`-SelfTest` 下此项记 SKIP（监督器只巡检运行中的隔离浏览器，而自检无真实出口，启动被 fail-closed 拒绝，无环境可监督），由真实节点运行验证。

### 每个场景附带：负向探测 + 审计报告

- `POST /api/profiles/{id}/negative-probes`：`proxy_auth_fail_closed` 必须为 `blocked`；`non_loopback_exposure` 不得为 `exposed`；其余三项（IPv6 直连、UDP/53、STUN）取决于本机防火墙，记 INFO。
- `POST /api/profiles/{id}/audit-report`：报告中不得出现节点链接、节点地址、上游凭据或完整出口 IP（`*.audit.redacted`）；熔断状态与预期一致（`*.audit.break_state`）。报告经脚本再次脱敏后保存为 `audit-<场景>.md`。

### C：清理

`C.no_processes`、`C.pipe_gone`、`C.sandbox_removed`、`C.real_data_untouched` 全部 PASS。

---

## 5. 失败解读

| 失败项 | 常见原因 | 处理 |
|--------|----------|------|
| `P.core.archive_sha256` / `exe_sha256` | 下载被篡改/截断；`-CorePath` 版本不对 | 对照 [CORE-LOCK.md](./CORE-LOCK.md)，换网络或换正确版本的 `mihomo.exe` |
| `P.core.start` | 节点配置被 `mihomo -t` 拒绝；端口被占 | 看证据中的错误（已脱敏），换节点或重跑（端口每次随机） |
| `S1.gate_a_allowed` | 节点 A 不通、出口命中 CN 否决、探针端点被墙 | 先用 `-SelfTest` 排除环境问题，再换节点；探针超时可调 `-ProbeTimeoutSec` |
| `S1.countries_differ` | A、B 出口同国 | 换一个不同国家的节点 B；这是 S2 的前提 |
| `S2.supervisor_drift` / `S5.unknown_streak_break` | 周期监督器未运行或间隔过长 | 监督器只巡检运行中的隔离浏览器：确认浏览器已启动且 `monitor_interval_sec` 未设为 -1；`-SelfTest` 下 S5 该项记 SKIP（见 §6.2） |
| `S2.listener_reject` | 熔断未触发编译 `REJECT` | P8.1c 回归，阻断合并 |
| `S2.listener_traffic_blocked` / `S5.no_direct_fallback` | 熔断/断链后仍有流量出去 | **安全红线失败**，立即停止发布 |
| `S2.launch_refused` / `S2.preflight_refused` | 熔断状态下仍放行 | 安全回归，阻断合并 |
| `S3.confirm_anchor` / `S3.listener_restored` | 确认锚点未清侧车或未重载 | 查 `confirm-anchor` 处理链路 |
| `S4.cn_veto` | CN 出口未被否决 | 检查 CN CIDR 数据与 `Evaluate` |
| `S4.unsupported_region` | 支持清单未在预检/启动生效 | 检查 `internal/exitgate/regions.go` 与 `Evaluate`（#7） |
| `*.audit.redacted` | 报告含节点地址/凭据/完整 IP | 安全回归，阻断合并 |
| `C.*` | 残留进程/管道/目录 | 手动结束含 `proxyctl-p8acc-` 的进程并删除 `%TEMP%\proxyctl-p8acc-*` |

---

## 6. 自检结果与已知差距（`main@33cd4b6`）

`-SelfTest` 本机结果：**53 PASS / 1 FAIL / 3 SKIP / 11 INFO / 0 MANUAL**，清理四项全部 PASS。

| 项 | 结论 |
|----|------|
| 沙箱、核心下载与双重摘要校验、篡改拒绝、serve 鉴权、导入/链路/环境、核心启动、红线配置、回环监听、代理认证 | PASS |
| 注入熔断后：API 投影、listener `REJECT`、预检 403、启动 403、`PUT` 不清熔断 | PASS |
| `confirm-anchor`：清熔断、锚点更新、listener 恢复 `PROF_<id>` | PASS |
| 断链无 DIRECT 回退、单次 unknown 拒绝 | PASS |
| 负向探测（鉴权 blocked、非回环未暴露）、审计报告脱敏与熔断状态 | PASS |
| **`S5.unknown_streak_break`** | **FAIL**：`exitgate.Supervisor` 只在桌面电源唤醒钩子里惰性创建，生产路径从未调用 `Supervisor.Start`，周期巡检不运行。因此真实节点下 `S2.supervisor_drift` 也会 FAIL，桥接也不会因漂移被锁 |
| `S4.unsupported_region` | 预期 FAIL：`require_supported_area` 目前只在存储层，预检/启动未校验（无 `regions.go`） |
| 审计报告 | INFO：报告对已掩码前缀重复掩码（如 `x.y.z.0/24/24`），无泄漏，仅外观问题 |

### 6.1 修复合入后复跑（`main@241682b`）

上述三项已修复：监督器在 serve/桌面启动（#6）、`require_supported_area` 在 Preflight / Launch / Supervisor 生效（#7）、报告掩码幂等（#7）。`-SelfTest` 复跑：**53 PASS / 1 FAIL / 3 SKIP / 7 INFO / 0 MANUAL**，清理四项与 `C.real_data_untouched` 全部 PASS。

仍 FAIL 的 `S5.unknown_streak_break` 不是接入问题：监督范围只含**运行中的隔离浏览器**，而 SelfTest 无真实出口，启动因 unknown 被 fail-closed 拒绝（`S1.launch_refused_unknown` PASS），没有可监督的环境。S2/S5 的真实闭环（含桥接 503 人工项）需用真实节点验证。

### 6.2 自检期望调整

已确认：`-SelfTest` 下 `S5.unknown_streak_break` 记 **SKIP**（附原因），真实节点运行中未熔断仍记 FAIL；S5 其余检查（无 DIRECT 回退、单次 unknown 拒绝）不变。`-SelfTest` 期望结果：**0 FAIL**。本机复跑：**53 PASS / 0 FAIL / 4 SKIP / 7 INFO / 0 MANUAL**，清理四项与 `C.real_data_untouched` 全部 PASS。

### 6.3 不依赖 WMI

WMI 服务卡死时，`Get-CimInstance` / `Get-NetTCPConnection`（同样走 CIM）会无限阻塞，脚本因此挂起。现在脚本不再调用任何 WMI/CIM：

- 监听表：直接调用 `GetExtendedTcpTable`（iphlpapi，与 netstat 同源）；失败时退回解析 `netstat -ano`（20 秒超时）。两者都不可用时，`P.redline.loopback_only` / `no_tcp_controller` 记 **FAIL（UNVERIFIED，fail-closed）**，不会静默放行。
- 进程枚举：`Process.GetProcesses()` + `QueryFullProcessImageName` + `NtQueryInformationProcess`（命令行）。辅助类型编译失败时只按映像路径匹配，并追加 `C.no_processes_cmdline`（MANUAL）。
- 核心 PID：`runtime\core.pid` 是 JSON（`{"pid":...}`），此前按整数解析失败，`no_tcp_controller` 被静默跳过；现在按 JSON 解析，取不到 PID 时记 FAIL。

本机（WMI 卡死）复跑 `-SelfTest`：**53 PASS / 0 FAIL / 4 SKIP / 8 INFO / 0 MANUAL**，`P.redline.no_tcp_controller` 实际执行并 PASS。

---

## 7. 隐私说明

- **不要提交任何输出**（`%TEMP%\proxyctl-p8-accept-report-*`）。输出已脱敏，但包含国家代码、掩码后的出口前缀与时间线，仍属运维信息。
- 节点链接只存在于当前进程内存与沙箱（运行结束即删除）；脚本把链接、主机名、用户名、密码、UUID、SNI、公钥等注册为屏蔽词，日志、`results.json`、审计报告副本在写盘前统一替换。
- 输出中的本机路径替换为 `%TEMP%` / `%LOCALAPPDATA%` / `%APPDATA%` / `%USERPROFILE%`。
- 环境监听器的明文代理凭据只通过 `POST /api/profiles/{id}/proxy-url`（唯一允许返回明文的接口）取到内存，用于本机连通性校验，不落盘、不打印。
- 运行结束后建议清掉会话里的 `PROXYCTL_ACCEPT_NODE_*` 变量。

---

## 8. 真实节点验收结果

2026-12-19，Windows，`main@0e36dfc` 起的脚本，非交互运行，`monitor_interval_sec=30`、`timeout_sec=10`。节点 A 出口 **US**，节点 B 出口 **MX**（均经本工具预检探针确认；节点身份不记录）。

首轮：61 PASS / 1 FAIL（`S5.unknown_streak_break`）。原因是脚本在 S5 前停止了浏览器，监督范围内没有环境，属于脚本问题，不是出口守卫缺陷；改为保留 S3 浏览器后复跑：

| 场景 | PASS | FAIL | MANUAL | SKIP | INFO |
|------|------|------|--------|------|------|
| P 沙箱/核心/红线 | 17 | 0 | 0 | 0 | 1 |
| S1 US 锚点启动 | 11 | 0 | 1 | 0 | 2 |
| S2 漂移 → 熔断 | 12 | 0 | 1 | 0 | 4 |
| S3 confirm-anchor → MX | 10 | 0 | 1 | 0 | 1 |
| S4 CN / 不支持地区 | 0 | 0 | 0 | 2 | 0 |
| S5 连续 unknown | 9 | 0 | 0 | 0 | 1 |
| C 清理 | 4 | 0 | 0 | 0 | 0 |
| **合计** | **63** | **0** | **3** | **2** | **9** |

要点：`S2.supervisor_drift` 由真实监督器在 33s 内以 `country_drift`（观测 MX）合闸，listener 编译为 `REJECT`、经监听器流量被阻断、预检/启动 403；`S5.unknown_streak_break` 在 90s 内以 `probe_unknown` 合闸并编译 `REJECT`，断链期间无 DIRECT 回退；各场景审计报告无泄漏。

剩余人工项：`S1.browser_exit`（浏览器出口 US）、`S2.bridge_lock`（真实合闸后刷新页面应失败）、`S3.browser_exit`（重启后出口 MX）——用 `-Interactive` 复跑确认。S4 两项 SKIP：本次无出口在中国大陆或不支持地区的可用节点。主机层负向探测（IPv6 直连、UDP/53、STUN）取决于本机防火墙，记 INFO。

### 8.1 浏览器内检查自动化后复跑

2026-12-19，Windows，本 PR 分支（基于 `main@3f63309`），非交互运行，`monitor_interval_sec=30`、`timeout_sec=10`。节点 A 出口 **US**、节点 B 出口 **JP**、不支持地区节点出口 **HK**（三者均为 Clash Verge Rev 配置中的 vless REALITY 节点，经 `POST /api/import/yaml` 导入；节点数据只在内存与沙箱中，运行后删除；节点身份不记录）。浏览器内三项经 CDP 自动校验（§4.1），连续两次运行结果相同：

| 场景 | PASS | FAIL | MANUAL | SKIP | INFO |
|------|------|------|--------|------|------|
| P 沙箱/核心/红线 | 18 | 0 | 0 | 0 | 0 |
| S1 US 锚点启动 | 11 | 0 | 0 | 0 | 2 |
| S2 漂移 → 熔断 | 13 | 0 | 0 | 0 | 4 |
| S3 confirm-anchor → JP | 12 | 0 | 0 | 0 | 1 |
| S4 CN / 不支持地区 | 5 | 0 | 0 | 1 | 1 |
| S5 连续 unknown | 9 | 0 | 0 | 0 | 1 |
| C 清理 | 4 | 0 | 0 | 0 | 0 |
| **合计** | **72** | **0** | **0** | **1** | **9** |

- `S1.browser_exit`：浏览器内 trace `loc=US`；`S1.cdp_endpoint` / `S3.cdp_endpoint`：调试端口只监听 `127.0.0.1`。
- `S2.supervisor_drift`：监督器 33s 内以 `country_drift`（观测 JP）合闸；`S2.bridge_lock`：随后浏览器内导航失败（`ERR_TUNNEL_CONNECTION_FAILED`）。
- `S3.browser_exit`：`confirm-anchor` 后重启的浏览器内 trace `loc=JP`。
- `S4.unsupported_region`：HK 出口在 `require_supported_area=true` 下预检被拒（`unsupported_region`），附带负向探测与审计报告通过；`S4.cn_veto` 记 SKIP：可用节点中没有出口在中国大陆的。
- `S5.unknown_streak_break`：97s 内以 `probe_unknown` 合闸并编译 `REJECT`。
- 主机层负向探测（IPv6 直连、UDP/53、STUN）取决于本机防火墙，仍记 INFO。

# proxyctl 目标演进架构蓝图（参考 EnvGuardCC）

> **目标仓库**：`proxyctl`（`proxyctl`，Go 1.22 + Wails v2 + React 19 / Vite 6 / Stitch + Mihomo 子进程，当前分支 `feat/p7-isolated-browsers`，P0–P6 已合并，P7.1–P7.4 已实现）  
> **参考项目**：`AACS111/EnvGuardCC` v0.3.7  
> **约束基线**：严格遵守 [`proxyctl.mdc`](../.cursor/rules/proxyctl.mdc) 全部硬边界——**本文档仅为架构设计蓝图，未修改仓库任何代码**；实际实施前需先在 [`docs/BACKLOG-STATUS.md`](./BACKLOG-STATUS.md) 登记确认并按「一任务一 PR」落地。

---

## 1. 架构定位对比：为什么以 proxyctl 为底座

`EnvGuardCC` 的核心价值在于**纵深防漏流与自检复盘方法论**（离线 CN 网段否决、出口锚定与漂移熔断、主动负向探测、休眠/唤醒自锁、结构化审计报告），但它的工程实现采用 **Tauri + Node.js 边车 + 提权系统服务 + 本地多 TCP 端口 + CDP WebSocket**，在攻击面与复杂度上远高于 `proxyctl`。

`proxyctl` 已经拥有更安全、更内聚的底座（Go 单二进制 + Wails 进程内 `AssetServer` + Mihomo 多 `listeners` 强制认证隔离 + Windows Job Object / `GetExtendedTcpTable` 进程级代理桥接），因此应采取 **「架构底座不动，能力吸收重铸」** 策略：

### 借鉴 / 改造 / 明确不采纳对照矩阵

| EnvGuardCC 能力 / 设计 | 决策 | `proxyctl` 对应落地与理由（对照 `proxyctl.mdc`） |
|---|---|---|
| `CN_IPV4_CIDRS` + 混用段覆写逻辑 | **直接借鉴** | 在 `internal/exitgate/cn_cidrs.go` 用标准库 `net/netip.Prefix` 实现纯离线 CIDR 否决（含 `::ffff:` 映射解包），零网络成本防 GeoIP 投毒/失灵。 |
| 出口多级锚定 (`any/country/region/city/static`) + 48h 历史 & 重置 IP 防碰撞 | **改造吸收** | 摒弃 EnvGuardCC 全局单例，按 `BrowserProfile` 粒度接入 `internal/store` 与 `internal/exitgate`，每配置独立原子持久化（`0600`）。 |
| `ProtectionSession` 连续监测 + 漂移硬熔断 | **改造吸收** | 不采用 EnvGuardCC 的 `AUTO_ADAPT`（中途自动改时区易导致指纹关联），在 `proxyctl` 中任何确认漂移直接触发 **Fail-Closed 熔断**（锁定 `Bridge` + 编译 `REJECT` + 清理活跃隧道）。 |
| 主动负向探测（IPv6 直连、UDP/53 DNS、STUN、未鉴权暴露） | **改造吸收** | 用纯 Go `internal/probe/negative.go` 实现，并新增 `proxy_auth_fail_closed` 与 `non_loopback_exposure` 检验，严格输出 `blocked \| exposed \| unknown` 三态。 |
| 休眠/唤醒自锁（`src-tauri/src/power.rs`） | **改造吸收** | 利用 `internal/wintray/native_windows.go` 现有的隐藏顶层窗口 `ProxyctlTrayWindow` 监听 `WM_POWERBROADCAST` / `WM_WTSSESSION_CHANGE`，唤醒时先锁桥接再复验。 |
| 本地 Markdown 健康/审计报告导出 | **改造吸收** | 在 `internal/diag/report.go` 仅消费 `RedactProfile` / `RedactNode` 后的数据并做二次兜底脱敏，严禁泄露任何明文凭据。 |
| 元数据清洗（PNG/JPEG/PDF） | **可选轻量采纳** | 若用户确认纳入范围，仅作为纯 Go 按需工具（`POST /api/tools/scrub-file`，≤20 MiB）；**坚决拒绝**常驻 PowerShell 剪贴板轮询和 TLS MITM 改写请求体。 |
| CDP 注入（`--remote-debugging-port`）与多本地 HTTP 控制端口 | **明确不采纳** | CDP 会暴露无鉴权的 `127.0.0.1` WebSocket；本地控制端口违反 `proxyctl.mdc`（「桌面版不监听任何 TCP 端口」）。改用 CLI 参数 + `Preferences` + 可选无网络权限本地 MV3 扩展。 |
| 接管系统代理、`hosts` 阻断、WFP 驱动级全局拦截、TUN 扩展 | **明确不采纳** | 违反 `proxyctl.mdc`（「TUN 不再扩展」）；`proxyctl` 靠隔离浏览器 + 每配置专属认证监听器 + `MATCH,REJECT` 已实现进程级硬隔离，无需破坏宿主系统配置。 |
| 第三方更新中继遥测（`updates.zhengfp.cn:8448`）、`google-oauth` 死代码、未接入 CI 的测试 | **明确避坑** | 保留 `internal/updatecheck` 静态 GitHub Raw 清单 + 手动触发；新增功能必须伴随前端/后端连通与 100% CI 覆盖门禁。 |

---

## 2. 总体目标架构图

### 2.1 控制面、数据面与隔离浏览器拓扑

```mermaid
flowchart TD
    UI["Wails WebView2 (ui/desktop)<br/>无控制面 TCP 端口"] -->|"InProcess AssetServer (/api/*)"| API["internal/api.Server<br/>profiles / diagnostics / tools"]
    Tray["internal/wintray<br/>WM_POWERBROADCAST / WTSSESSION_CHANGE"] -->|"OnSuspend / OnWake"| Sup["internal/exitgate.Supervisor<br/>周期巡检 + 唤醒重验"]

    API --> Store["internal/store (sources.json 0600 CAS)<br/>BrowserProfile / ExitPolicy / CircuitBreak"]
    API --> Probe["internal/probe & internal/diag<br/>负向探测 / 自检评分 / Markdown 审计"]
    API --> Sup

    Sup -->|"1. 锁断/停桥"| Bridge["internal/browserlaunch.Bridge<br/>127.0.0.1:0 + JobObject/PID 校验<br/>Lock() 503 Fail-Closed"]
    Sup -->|"2. 熔断写 REJECT"| Compiler["internal/compiler<br/>BuildProfileListeners (无 DIRECT)"]
    Compiler -->|"config.yaml 热重载"| Core["internal/core (Pinned Mihomo)<br/>仅 Named Pipe / Unix Socket 控制面"]
    Sup -->|"3. 断旧隧道"| Core

    Browser["受管 Chromium / Edge<br/>--user-data-dir + CLI 防泄漏 + Preferences + 可选零网络 MV3 扩展"] -->|"HTTP/CONNECT (无明文密码)"| Bridge
    Bridge -->|"注入 Basic Proxy-Auth"| Listener["Mihomo Profile Listener<br/>127.0.0.1:port (强制认证 / 独立 PROF_id 链 / 失败 REJECT)"]
```

### 2.2 休眠唤醒与出口漂移 Fail-Closed 时序

```mermaid
sequenceDiagram
    participant OS as Windows Power/Session
    participant Tray as wintray (ProxyctlTrayWindow)
    participant Sup as exitgate.Supervisor
    participant Br as browserlaunch.Bridge
    participant Core as compiler + core (Mihomo)

    OS->>Tray: WM_POWERBROADCAST (PBT_APMSUSPEND)
    Tray->>Sup: OnPowerSuspend()
    Sup->>Br: LockAll("system_suspend") (拒绝新连接/切断活跃套接字)

    OS->>Tray: PBT_APMRESUMESUSPEND / WTS_SESSION_UNLOCK
    Tray->>Sup: OnPowerWake() (1s 防抖合并)
    Sup->>Core: 检查 core 存活状态
    Sup->>Sup: 对运行中配置重跑 exitgate.CheckProfile (经对应认证端口探测)
    alt 出口有效且未漂移
        Sup->>Br: Unlock(profileID)
    else 核心掉线 / CN 兜底触发 / 地区或 IP 漂移
        Sup->>Br: Lock(profileID, "drift") (+ CloseBrowserOnBreak 时终止 Job Object)
        Sup->>Core: 持久化 CircuitBreakState -> Compile(proxy: REJECT) -> PersistAndReload -> CloseConnectionsByChainPrefix
        Sup-->>Tray: 通知托盘告警气泡，等待用户显式确认新锚点
    end
```

---

## 3. 四大核心模块详细设计（已交叉核验兼容）

### 3.1 持续出口守卫与漂移硬熔断（`internal/store`, `internal/exitgate`, `internal/compiler`, `internal/core`）

1. **统一配置与熔断状态模型（`internal/store/profile.go`）**
   - 扩展 `ExitPolicy`：
     - `AnchorMode string`（`any` | `country` | `region` | `city` | `static`，默认 `any`）
     - `RequireSupportedArea *bool`（**已拍板**：以 `preset: "ai"` 创建的配置由后端默认 `true`（可按配置显式关闭，已有配置不迁移），其他配置默认 `false`，可显式开启；而离线 `CN_IPV4_CIDRS` 一票否决对所有启用 `ExitPolicy` 的配置均生效）
     - `MonitorIntervalSec int`（`-1` 禁用，`0` 使用默认 `60s`，正数钳制在 `30..600s`）
     - `CloseBrowserOnBreak bool`（**已拍板**：默认 `false`；熔断时仅锁定 `Bridge` 返回 503 并切断 Mihomo 隧道，不强制杀浏览器进程，保留标签页与表单状态）
     - `Anchor *ExitAnchor`（`IP`, `CountryCode`, `Region`, `City`, `Org`, `ASN`, `BoundAt`）
   - **关键核验修正**：将 `CircuitBreak *CircuitBreakState`（`Active`, `TriggeredAt`, `Violation`, `Reason`, `ObservedExit`）**作为 `BrowserProfile` 顶层只读运维状态或由 `UpdateProfile` 服务端强制保留**，确保前端编辑配置提交 `PUT /api/profiles/{id}` 时绝不会因未传该字段而静默清除活跃熔断锁。
   - **路径扩展（`internal/paths/paths.go`）**：每个配置独立落盘 `profiles/<id>/exit-history.json`（48 小时出口变化历史）与 `profiles/<id>/pre-reset-exits.json`（重置浏览器目录前快照，用于检测重置后 IP 碰撞），均 `0600` 原子写入，损坏历史文件隔离为 `.corrupted.<ts>.bak`，策略损坏直接 Fail-Closed。

2. **离线兜底与扩展探测（`internal/exitgate/`）**
   - `cn_cidrs.go`：预编译 `CN_IPV4_CIDRS`（194 条）与 `MIXED_ALLOCATION_CIDRS`（`116.192.0.0/10`）为 `[]netip.Prefix`；解析时统一 `addr.Unmap()` 防止 `::ffff:x.x.x.x` 绕过；非混用段命中即一票否决（即使 GeoIP 声称 US）。
   - `regions.go`：内置静态 `ClaudeSupportedRegions`（176+ ISO-3166-1 alpha-2 代码，按高风控目标目录管理）。
   - `gate.go`：扩展 `ProbeResult` 同时保留 `Region`, `City`, `Org`, `ASN`, `Timezone`, `Hosting`（当 `AnchorMode` 为 `region`/`city` 时优先请求能返回细粒度地理信息的探测源）；严格按顺序执行：`CircuitBreak.Active` → `probe.OK` → `ValidIP` → `CNVetoApplies` → `AllowedCountries` / `RegionSupport` → `BoundIPv4` → `MaxLatencyMS` → `Anchor` 漂移判定。

3. **编译器与 Mihomo 选择性断流（`internal/compiler/profiles.go`, `internal/core/connections.go`）**
   - `BuildProfileListeners` 检查 `p.IsCircuitBroken()`：为真时跳过节点克隆，直接将该监听器编译为 `makeProfileListener(p, "REJECT")`，**零影响其他隔离配置与全局路由**。
   - `internal/core/connections.go` 新增 `CloseConnectionsByChainPrefix(ctx, c, "PROF_"+profileID)`：通过 Named Pipe / Unix Socket 调用 `GET /connections` 并仅对包含该配置链路前缀的连接执行 `DELETE /connections/{id}`，彻底切断已建立的 HTTP/2 / WebSocket 长连接。

4. **持续监督器（`internal/exitgate/supervisor.go`）**
   - 通过窄接口（`ProfileRuntimeControl`、`CoreEnforcer`）解耦 `api` 与 `browserlaunch`，每个运行中的浏览器持有带 `generation uint64` 的监控协程（防止停止/重置后旧定时器回写状态）。
   - 确认出口漂移（`mainland_cn`、`unsupported_region`、`*_drift`）或 `Core` 掉线（`chain_dropped`）时 **0 容忍立即合闸**；连续网络超时（如连续 2 次或唤醒重验失败）同样合闸；仅当用户显式调用 `POST /api/profiles/{id}/confirm-anchor`（或更新有效链路并通过预检）后解除熔断。

---

### 3.2 隔离浏览器指纹加固、桥接安全与生命周期（`internal/browserlaunch`, `internal/wintray`, `desktop/`）

1. **两层零 TCP 防泄漏栈（Phase 1 不做 MV3 扩展，彻底弃用 CDP）**
   - **第 1 层（CLI 启动参数与 `Preferences` 加固 `internal/browserlaunch/prefs.go`，前置至 P7.5.5）**：
     - **P8.2 仅锁 `Bridge` 不杀进程的三个硬前提**：
       1. **WebRTC 非代理 UDP 已关闭**：`webrtc.ip_handling_policy=disable_non_proxied_udp` + `--force-webrtc-ip-handling-policy`（已有，需持续保留校验）；
       2. **本地 DNS 已彻底禁止**：`--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1`（已有，需补充严格断言测试；注意浏览器设了 `--proxy-server` 后正常请求与 DoH 均经代理解析，而 Chromium 并无有效的 `--dns-over-https-mode=off` 命令行开关且 `dns_over_https.mode` 属 `Local State`/企业策略而非 `Preferences`，故不写入无效参数）；
       3. **无绕过代理列表**：审计并断言 `--proxy-bypass-list=<-loopback>`（结合 `Bridge.handleConnect` 拒绝回环/未指定目标地址），确保不存在绕过本地认证桥接的列表项。
     - **纵深保险与语言对齐**：补齐 `--disable-quic`（HTTP/SOCKS 代理下 Chromium 本就不走 QUIC，作为额外纵深防御）、`--accept-lang=<fp.Lang>` 与 `Preferences` 内 `intl.accept_languages`，以及 `--disable-domain-reliability`、`--no-pings`。
   - **第 2 层（Profile 卫生与环境变量隔离 `prefs.go` & `manager.go`）**：
     - 启动前清理 `Default/Current Session`、`Current Tabs`、`Last Session`、`Last Tabs`，防止崩溃恢复残留页；
     - `sanitizeLaunchEnv` 剥离宿主环境中的 `HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY`/`PROXYCTL_*`；
     - 启动前检查 `<runtimeDir>/browser-<profileID>.pid` 与命令行 `--user-data-dir=` 匹配，防止 Chromium 把启动参数转发给残留旧实例（避免 `~NOTFOUND` 被当成标签页 URL 打开）。
     - **Windows `TZ` 实测校验**：Windows 上的 Chromium 不一定认 `TZ` 环境变量，Phase 1 不强行通过扩展 Hook `Intl`，而是在 P8.3 自检/负向探测中实测页面 `Intl.DateTimeFormat().resolvedOptions().timeZone` 诚实提示偏差。
   - **暂缓项（Deferred — 本地零网络 MV3 扩展）**：因 Chrome 137+ 品牌版已限制 `--load-extension`，Phase 1 暂不做 MV3 扩展，留作后续按配置开启的独立可选项。

2. **`Bridge` 可逆锁定与 `WailsApp.Shutdown` 修复**
   - `browserlaunch.Bridge` 新增 `Lock(reason)` / `Unlock()`：锁定时关闭当前活跃隧道 `conns`，新到达请求直接返回 `503 Service Unavailable`（无需销毁 `ln` 监听句柄，从而在 `CloseBrowserOnBreak == false` 时允许用户恢复出口并 `Unlock` 继续使用）。
   - 修复 `desktop/app_wails.go` & `internal/desktop/assetserver.go`：**保留 `*api.Server` 引用**，在 `WailsApp.Shutdown` 中于 `StopCoreBestEffort()` 之前调用 `srv.Shutdown()` -> `profiles.stopAll()`，彻底解决桌面端退出时浏览器进程与桥接未统一清理的问题。
   - **Windows 电源钩子（`internal/wintray/native_windows.go`）**：在 `ProxyctlTrayWindow` 上注册 `WTSRegisterSessionNotification`，捕获 `PBT_APMSUSPEND`（立即 `LockAll("system_suspend")`）及 `PBT_APMRESUMESUSPEND` / `PBT_APMRESUMEAUTOMATIC` / `WTS_SESSION_UNLOCK`（1s 防抖后触发 `Supervisor.OnPowerWake()`）。

3. **现有安全边界补洞（P7.5 代码实测确认清单）**
   - **`internal/api/serve_auth.go:103-138`（仅影响 CLI `serve` 模式，Wails `NewInProcessServer` 不受影响）**：`validServeHost`（L103-119）校验了端口，但 `validLoopbackOrigin`（L125-138）仅比对主机名忽略端口；且 `withBootstrapCookie`（L79-93）缺少 `Sec-Fetch-Site` 检查。修复为精确校验 `host:port`（Vite dev 端口须显式配置放行）。
   - **`ui/desktop/src/pages/HomePage.tsx:24-50` & `ConnectionsPage.tsx:22-34` + `handlers.go`/`profiles.go`（明文凭据自动拉取）**：当前 `HomePage.tsx` 每 4 秒轮询调用 `api.proxyURL()`（`ConnectionsPage.tsx` 每次刷新调用），后端 `/api/proxy-url` 与 `/api/profiles/{id}/proxy-url` 为 `GET`。修复为接口改 `POST`（`Cache-Control: no-store`），并移除页面自动轮询，**仅用户显式点击「复制代理地址」时触发**。
   - **`internal/updatecheck/fetch.go:18-69`（已导出但未接入）**：`BlockedManifestHost`（L62-69）已实现但未在 `ResolveManifestURL`（L18-27）或 `Fetch`（L30-59）中调用（接入生产路径 `client == nil` 时须保留单元测试注入 `httptest.NewTLSServer` 的能力），同时在 `ParseManifest` 校验 `SHA256` Hex 格式。
   - **`desktop/app_wails.go:12-23` & `internal/desktop/assetserver.go:19-24`（真实生命周期漏洞）**：`AssetServerOptions`（L19-24）创建 `srv := NewAPIServer(ctx)` 后丢弃句柄，`WailsApp.Shutdown`（L20-23）仅调用 `SnapshotDesktopCoreBeforeQuit()` 与 `StopCoreBestEffort()`，未调用 `profiles.stopAll()`。修复为保留 `*api.Server` 并在 `Shutdown` 时先行关闭所有受管浏览器与桥接。
   - **`internal/browserlaunch/prefs.go:43-95`（浏览器防泄漏参数与 `Preferences` 加固，P7.5.5）**：已具备 WebRTC `disable_non_proxied_udp` 与 `--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1`，缺少 `--disable-quic`（纵深防御）、`--accept-lang` 及 `Preferences` 内 `intl.accept_languages`；同时需对 `--host-resolver-rules` 与 `--proxy-bypass-list=<-loopback>` 增加明确的参数与 `Preferences` 断言测试，配合 `Bridge.handleConnect` 拒绝回环目标，共同满足 P8.2 默认只锁桥接的三个硬前提。
   - **`Bridge.handleConnect` & Wails 导航隔离**：校验 `CONNECT` 目标为合法 `host:port` 并拒绝回环/未指定地址，为 `handleHTTP` 上游读取添加空闲超时；在 `CombinedHandler` 收紧来源并确保外链由系统浏览器打开。

---

### 3.3 主动负向探测、环境自检与 UX 演进（`internal/probe`, `internal/diag`, `ui/desktop`）

1. **后端新增 `internal/probe/negative.go` 与 `internal/diag/`**
   - **5 项主动负向探测（严格三态 `blocked | exposed | unknown`）**：
     1. `ipv6_direct_leak`（`Proxy: nil` + `tcp6` 直连 `api6.ipify.org`）
     2. `udp53_dns_direct`（UDP/4 发往 `1.1.1.1:53` 验证是否可绕过代理直连 DNS）
     3. `stun_udp_direct`（RFC 5389 STUN Binding 请求 `74.125.250.129:19302`，核对 `XOR-MAPPED-ADDRESS` 是否暴露真实 IP）
     4. `proxy_auth_fail_closed`（向配置监听端口发送无认证 & 错误密码的 CONNECT/SOCKS5 请求，必须均被 `407` / `0xFF` 拒绝）
     5. `non_loopback_exposure`（验证非 `127.0.0.1` / `[::1]` 无法连入监听端口）
   - **分配置环境自检与 Markdown 审计导出（`internal/diag/selfcheck.go`, `report.go`）**：汇总代理层、负向探测、出口锚点、GeoIP/时区/语言一致性及 `Default/Preferences` WebRTC 完整性，计算 0–100 加权自检分与非破坏性修复建议（`MismatchHint`），提供 `POST /api/profiles/{id}/self-check` 与 `/audit-report`。

2. **前端模块化拆解（严守 Stitch 规范，避免 EnvGuardCC 式巨型组件）**
   - 将当前 1434 行的 `ProfilesPage.tsx` 拆分为 `ui/desktop/src/components/profiles/` 下的 `ProfileCard.tsx`（4 条状态带：链路→出口锚点、预检与三态负向圆点、实时熔断告警条、操作区）、`ProfileFormModal.tsx`、`ProfileAuditDrawer.tsx`。
   - 在 `DiagnosticsPage.tsx` 移除 `checkout` 静态占位，接入真实后端预设、`<NegativeProbesCard />`（复用 `--color-danger` 等现有 Stitch 变量）与全局审计导出弹窗；`HomePage.tsx` 用实时安全基线卡片替换静态 `motionChecklist`。

---

### 3.4 测试与 100% CI 覆盖架构

彻底避免 `EnvGuardCC` 有 22 个脚本游离于 CI 之外的问题：
1. **Go 单元与反向安全测试（`go test ./...`）**：补齐 `internal/api/diagnostics*_test.go`、`internal/probe/negative_test.go`、`internal/diag/selfcheck_test.go` 与 `TestAuditReportNeverLeaksSecrets`（向各类配置埋入哨兵密码并断言 JSON/Markdown 输出零明文）、`TestServeAuthRejectsCrossPortLoopbackOrigin`、`TestBridgeLockedRejectsAndCloses`、`TestCNIPv4CIDRVeto`、`TestSupervisorDriftTripsCircuitBreaker`、`TestCompileCircuitBrokenProfileForcesReject`。
2. **真机核心 E2E（`test/e2e/p7_profile_negative_test.go`）**：纳入 `scripts/e2e-run.sh`，用 pinned `mihomo` 验证多监听器相互隔离、错密码/无密码/串号凭据均被拒绝、熔断后强制 `REJECT` 零回退。
3. **前端与 CI 完整性守卫**：在 `ui/desktop/package.json` 补齐 `typecheck`（`tsc --noEmit`）与组件单元测试，并接入 `ci.yml`；新增 `scripts/check-ci-coverage.sh` 校验所有 `scripts/check-*.sh` 均在 CI 中执行，杜绝死代码与未运行测试。

---

## 4. 分阶段实施路线图（一任务一 PR，可直接同步至 `BACKLOG-STATUS.md`）

| 阶段 | PR 范围 | 核心交付物 | 必须配套的反向/验证测试 |
|---|---|---|---|
| **P7.5.1（PR 1：Shutdown 清理浏览器）** | `internal/api/handlers.go`, `internal/desktop/assetserver.go`, `desktop/app_wails.go`, `cmd/proxyctl-desktop/main_wails.go` | 保留 `*api.Server` 句柄并在 `WailsApp.Shutdown` 中先调用 `srv.Shutdown()` (`profiles.stopAll()`) 再停止 Mihomo 核心 | `TestServerShutdownStopsProfiles`, `TestAssetServerOptionsForUsesProvidedServer`, `TestWailsAppShutdownStopsProfilesBeforeCore` |
| **P7.5.2（PR 2：更新清单 Host 校验）** | `internal/updatecheck/{fetch,manifest}.go` | 生产路径接入 `BlockedManifestHost` 拒绝非公开主机，并校验 `Asset.SHA256` 格式 | `TestFetchRejectsBlockedManifestHost`, `TestParseManifestRejectsInvalidSHA256` |
| **P7.5.3（PR 3：ServeAuth 端口与来源收口）** | `internal/api/serve_auth.go` | `validLoopbackOrigin` 精确比对 `host:port`（dev HMR 须显式允许），`withBootstrapCookie` 增补 `Sec-Fetch-Site` 检查 | `TestServeAuthRejectsCrossPortLoopbackOrigin`, `TestBootstrapCookieRejectsCrossSite` |
| **P7.5.4（PR 4：明文凭据接口改 POST）** | `internal/api/{handlers,profiles}.go`, `ui/desktop/src/pages/{HomePage,ConnectionsPage}.tsx`, `ui/desktop/src/api.ts` | 先盘点 CLI/脚本调用方并在变更说明写明；`/api/proxy-url` 与 `/api/profiles/{id}/proxy-url` 改 `POST`，移除首页/连接页自动轮询 | `TestProxyURLRejectsGET`, `TestHomePageDoesNotAutoFetchProxyURL` |
| **P7.5.5（PR 5：浏览器启动参数与桥接目标加固）** | `internal/browserlaunch/{prefs,bridge}.go` | 补齐 `--disable-quic`、`--accept-lang`、`intl.accept_languages`，断言 WebRTC/`--host-resolver-rules`/`--proxy-bypass-list=<-loopback>`，`Bridge.handleConnect` 拒绝回环目标 | `TestBuildLaunchArgsHardeningAndPrefs`, `TestBridgeBlocksLoopbackConnect` |
| **P8.1（持续出口守卫存储与编译器）** | `internal/store/profile.go`, `internal/paths/`, `internal/exitgate/{cn_cidrs,regions,history,gate}.go`, `internal/compiler/profiles.go` | CN IPv4 离线一票否决（全局配置生效）、多级 `AnchorMode`、AI 预设绑定支持地区表、48h 历史与重置防碰撞、`CircuitBreakState` 保留逻辑、熔断编译 `REJECT` | `TestCNIPv4CIDRVeto`, `TestSupportedRegionScopedToAIPreset`, `TestAnchorModesFailClosed`, `TestCompileCircuitBrokenProfileForcesReject` |
| **P8.2（连续监督器与休眠唤醒联动）** | `internal/exitgate/supervisor.go`, `internal/core/connections.go`, `internal/browserlaunch/bridge.go`, `internal/wintray/native_windows.go`, `internal/api/profiles.go` | `Supervisor` 周期漂移探测、`CloseConnectionsByChainPrefix`、`Bridge.Lock/Unlock`（默认不杀进程，`CloseBrowserOnBreak=false`）、`WM_POWERBROADCAST` 挂起锁桥接与唤醒重验、`confirm-anchor` API | `TestSupervisorDriftTripsCircuitBreaker`, `TestCloseConnectionsByChainPrefix`, `TestBridgeLockedRejectsAndCloses`, `TestProfileLaunchBlockedWhenCircuitBroken` |
| **P8.3（主动负向探测、自检与 UX）** | `internal/probe/negative.go`, `internal/diag/`, `internal/api/diagnostics*.go`, `ui/desktop/src/components/{profiles,diagnostics}/`, `test/e2e/p7_profile_negative_test.go` | 5 项主动负向探测 + Windows `TZ`/时区自检、配置自检评分、Markdown 审计报告、拆解 `ProfilesPage` 与升级 `DiagnosticsPage`/`HomePage`、`check-ci-coverage.sh` | `internal/probe/negative_test.go`, `TestAuditReportNeverLeaksSecrets`, `diagnostics_test.go`, `p7_profile_negative_test.go` |
| **Deferred（登记至 `BACKLOG-STATUS.md`，暂不进主线）** | `internal/browserlaunch/cloak_ext.go`, `unmanaged_windows.go`, `internal/metadatascub` | 按配置可选的零网络 MV3 扩展、只提示不阻断的非受管浏览器检测、按需单文件元数据清洗（需对照 `PRODUCT-IDENTITY.md` 评估） | 纳入实施 PR 时再补齐对应单测与反向测试 |

---

## 5. 已拍板的关键架构决策（Locked Decisions）

1. **Windows Chromium 时区与 JS 指纹伪装（Phase 1）**：**只用 CLI 参数 + `Preferences`（堵住 WebRTC/QUIC/DoH/语言漏流），暂不做 MV3 扩展**；Windows `TZ` 是否生效由 P8.3 自检/负向探测实测验证，扩展方案保留为未来按配置可选项。
2. **出口漂移熔断默认动作**：**默认仅锁定 `Bridge`（返回 503）并切断 Mihomo 连接，不关闭浏览器**（`CloseBrowserOnBreak` 设为单配置开关且默认 `false`），前提是满足三项硬边界：WebRTC 非代理 UDP 已关掉、`--host-resolver-rules` 已禁用本地 DNS、无绕过代理的 `--proxy-bypass-list`（外加 `--disable-quic` 纵深保险）。
3. **支持地区清单校验范围**：**仅在绑定 AI 规则预设（或单配置显式开启）时生效**，避免误伤普通配置；`CN_IPV4_CIDRS` 离线一票否决仍对所有启用出口策略的配置生效。
4. **文件元数据清洗与非受管进程检测**：**登记进 `docs/BACKLOG-STATUS.md` 并标记为 `Deferred`**，不进入当前 P7.5–P8.3 主线；未来若做非受管进程检测，仅做提示不做阻断。

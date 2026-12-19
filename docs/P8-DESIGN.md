# P8 设计文档（出口守卫、监督器、负向探测）

> **状态**：**已拍板**（2026-12-18 产品确认 §1、§2、§4–§8）；P8.0 / P8-D 合并后从 `feat/p7-isolated-browsers` 开 P8.1a。  
> **权威来源**：本仓库 `docs/ARCHITECTURE-BLUEPRINT.md`（由原首轮会话蓝图迁入）；`docs/BACKLOG-STATUS.md` P8 表仅为索引。  
> **红线**：遵守 `.cursor/rules/proxyctl.mdc`（无 metacubex import、回环监听、fail-closed、API 不脱敏等）。  
> **实施**：设计确认前不写 P8 功能代码；确认后按文末 PR 拆分，一任务一 PR。

---

## 0. 现状摘要

| 已有（P7） | P8 扩展 |
|-----------|---------|
| `ExitPolicy`：`enabled`、`allowed_countries`、`bound_ipv4`、`max_latency_ms`、`timeout_sec` | `AnchorMode`、`Anchor`、`MonitorIntervalSec`、`RequireSupportedArea`、`CloseBrowserOnBreak` |
| `exitgate.ProbeProxy` + `DefaultProbeEndpoints`（HTTPS，仅经配置代理） | 细粒度地理字段、CN CIDR 否决、漂移与熔断 |
| Launch/Preflight `GateResult` | `Supervisor` 周期巡检、`CircuitBreakState`、`compile REJECT` |
| `browserlaunch.Bridge`、Job Object、PR5 加固 | `Lock/Unlock`、休眠唤醒、`CloseConnectionsByChainPrefix` |
| — | `internal/probe/negative.go`、`internal/diag`、审计报告 |

---

## 1. 出口 IP 与地理探测（HTTPS 回显端点）【已拍板】

### 1.1 怎么获取

- **路径**：`exitgate.ProbeProxy` / 监督器复用同一探针栈；请求 **必须** 经 **该配置自己的** `127.0.0.1:<profile_port>` 认证代理（对应 `PROF_<id>` 链路），**禁止**走全局混合端口/默认出口、禁止 `ProxyFromEnvironment` 与直连回退。
- **默认端点（有序）**：
  1. **主探针**：`https://www.cloudflare.com/cdn-cgi/trace`（`cloudflare_trace`：纯文本 `ip=`、`loc=` 等国家代码）— 流量常见、无需账号。
  2. **交叉核对**：`https://api.country.is/`（`country_is`：JSON `ip` + `country`）。
  3. **仅当 `AnchorMode` 为 `region` 或 `city`，或 `require_supported_area` 开启且主探针国家为 `UA`**（任何锚定模式，含 `any`/`country`/`static`）：额外调用 `https://ipinfo.io/json`（`ipinfo`：`region`、`city` 等细字段），同样只经该配置的认证代理，IP/国家须与主探针一致（§1.2 地址族规则适用）。UA 且需判定被占地区时缺 `region` → **unknown**（fail-closed）。其他情况**不**访问 ipinfo（避免专用 IP 情报厂商的周期性特征）。
- **移除**：`ifconfig.co` 不再作为默认端点。

### 1.2 多源一致性与 CN 否决

- 主探针与交叉核对在 **国家代码** 上不一致 → 本次结果记为 **unknown**，**不算漂移**。
- **出口 IP 一致性（双栈）**：同一地址族（IPv4/IPv4 或 IPv6/IPv6）的 IP 不一致 → **unknown**。各源报告 **不同地址族**（一源 IPv4、一源 IPv6）时只比较国家：双方国家代码均有效且一致 → 通过，`EgressIP` 取 **主探针** 的 IP，另一族地址作为次要出口地址保留（不序列化）；国家缺失或不一致 → **unknown**。ipinfo（§1.1）同样适用此规则。
- **`static` 不放宽**：静态锚仍按 §3 与 **主探针 IP** 精确比较；主探针族与锚定 IP 族不同 → 仍按既有规则记 IP 漂移。
- **`bound_ipv4`**：始终用 IPv4 比较（主探针为 IPv4 则用之，否则用交叉核对报告的 IPv4）；设置了 `bound_ipv4` 但没有任何源报告 IPv4 → **unknown**（启动/预检拒绝，Supervisor 计入 unknown 连续计数）。
- **CN 否决覆盖所有报告的 IP**：主探针与次要地址（IPv4 与 IPv6）逐一过 §2 CIDR，任一命中即 `mainland_cn`。
- **`mainland_cn`（CN 一票否决）只依据 §2 离线 CIDR**（IPv4 + IPv6），**不采信**任何探针 API 返回的 `country`/`loc`。

### 1.3 可否配置

- **Phase P8**：可选 `exit_policy.probe_endpoints[]`；未配置则用上述内置逻辑。
- **禁止**：运行时从互联网拉取端点清单；订阅失败不得改用直连探测。
- **测试**：`AllowHTTPForTest` + `httptest` 注入（现有模式）。

### 1.4 默认值、频率与抖动

| 场景 | 频率 |
|------|------|
| Launch / Preflight | 每次按模式调用所需端点集 |
| `Supervisor` 周期 | `monitor_interval_sec`：`-1` 关；`0` → 默认 **60s**；正数钳制 **30–600s** |
| 周期抖动 | 在配置间隔上加 **±10% 均匀随机抖动**，避免固定节拍特征 |
| 休眠唤醒 | 防抖 **1s** 后 **立即** 全量重验（不计入周期） |

### 1.5 User-Agent 与特征

- **禁止**使用 Go 默认 `Go-http-client/1.1`。
- 使用固定、中性的产品 UA，例如 `proxyctl-exit-probe/<version>`（仅监督器进程；不经过受管浏览器）。
- 定时 HTTPS 探针仍是可识别行为；端点选择以 **Cloudflare + country.is** 降低「专用 IP 查询」暴露面。

---

## 2. 地理数据（离线内置）【已拍板】

### 2.1 CN IPv4 / IPv6 CIDR

- **用途**：`exitgate.CNAddrVeto(addr)`（或同等 API），命中则 **一票否决**（与 GeoIP / 探针 `loc` 无关）。
- **IPv4**：蓝图 **194 条** `CN_IPV4_CIDRS` + **`116.192.0.0/10` 混用段**（`MIXED_ALLOCATION_CIDRS`）；`::ffff:x.x.x.x` **Unmap** 后再匹配 IPv4 表。
- **IPv6**：**同一 APNIC 公开分配数据**中的 **CN IPv6 前缀**一并 vend（避免 IPv6 出口绕过否决）。
- **来源**：**APNIC 公开数据**；仓库 `NOTICE` 注明出处、**生成日期**（`generated_at` 写入数据文件头或伴生 `metadata.json`）。
- **数据过期提示**：内置数据 **超过 180 天**未更新时，自检/审计报告提示 **「CN CIDR 数据过期，请更新」**（不自动放宽否决）。
- **更新流程**：生成脚本 + 人工 PR；反向测试含 IPv4 边界、IPv4-mapped IPv6、纯 IPv6 CN 段。

### 2.2 国家/地区「支持清单」

- **用途**：仅当 `RequireSupportedArea == true` 时校验 **ISO-3166-1 alpha-2** 是否在内置表内。以 `preset: "ai"` 创建的环境由后端默认开启（请求未给出该字段时）；其他环境默认关闭，可显式开启。
- **AI 预设（2026-12-19 拍板）**：`preset` 只在创建时指定，之后不可更改；已有环境不迁移，保留已存储值（未设置即关闭）。用户可按环境显式设为 `false` 关闭，并持久保存；PUT 省略该字段时保留原值。AI 预设且校验开启时，`exit_policy.enabled=false` 被拒绝（400），防止经关闭出口策略绕过。出口不在支持地区或国家/地区无法判定 → 拒绝启动（fail-closed）；探针请求不变（ipinfo 仍只用于 §1.1 所列情形）。
- **数据**：`internal/exitgate/regions.go` 静态表（蓝图 **ClaudeSupportedRegions**，176+ 代码）；**无** MaxMind/第三方 API。
- **许可证**：自建常量表，无外部数据库依赖。
- **来源**：Anthropic「Supported Regions Policy」<https://www.anthropic.com/supported-countries>（政策生效 2026-11-12，抓取 2026-12-19），页面 185 个名称逐一映射为 `ClaudeSupportedRegions`；「所列国家的属地/依附领土亦支持」条款落为独立表 `ClaudeSupportedTerritories`（仅宗主国明确者，不含 CK/NU 等自由联系国及 HK/MO）；乌克兰除克里米亚、顿涅茨克、赫尔松、卢甘斯克、扎波罗热外支持（开启 `require_supported_area` 且出口为 UA 时，探针按 §1.1 取 `region`，Preflight / Launch / Supervisor 均经共享 `Evaluate` 判定：被占地区 → `unsupported_region`，缺 `region` → unknown）。**更新流程**：人工对照官方页面重新映射，单独 PR 提交，运行时不联网拉取。

### 2.3 城市/区域级锚定

- **不引入**离线城市 GeoIP 库；`region` / `city` 来自 §1 探针文本（含 ipinfo，仅 region/city 模式或 §1.1 所述支持地区 UA 情形）。
- 地名写法可能变化（`Tokyo` vs `Tōkyō`）：见 §3 **连续两次**不一致才计漂移。

### 2.4 运行时约束

- **禁止**运行时调用第三方「地理库 API」；§1 端点仅用于 **监督器经各配置代理** 的出口探针，不作为 CIDR 否决依据。

---

## 3. AnchorMode 与「漂移」精确定义

`AnchorMode`：`any` | `country` | `region` | `city` | `static`（默认 `any`）。

设本次探测有效结果为 `Obs`（`EgressIP`, `Country`, `Region`, `City`…），已存锚点为 `Anchor`（`BoundAt` 记录绑定时快照）。

**预处理**（每次判定前）：

1. 若 `CircuitBreak.Active` → 直接拒绝（不更新锚点）。
2. 探针 `OK` 且 IP 合法且非 CN 否决通过。
3. 现有 `AllowedCountries` / `BoundIPv4` / `MaxLatencyMS` 与 P7 一致。

**漂移**（在以上通过后，相对 **当前 Active 锚点**）：

| 模式 | 锚点绑定时机 |  drift 条件 |
|------|--------------|------------|
| `any` | 不绑定锚点 | **不因**国家/IP 变化漂移；仍受 CN 否决、allowed_countries、bound_ipv4 约束 |
| `country` | 首次通过后写入 `Anchor.CountryCode` | `normalizeCC(Obs.Country) != Anchor.CountryCode` |
| `region` | 首次通过后写入 `CountryCode` + `Region` | 国家变 **或** **连续 2 次**周期探测 `normalizeRegion(Obs.Region) != Anchor.Region`（单次不一致只记入待确认计数，不熔断） |
| `city` | 首次通过后写入 `CountryCode` + `Region` + `City` | 国家/region 变 **或** **连续 2 次** `normalizeCity(Obs.City) != Anchor.City` |
| `static` | 用户 `confirm-anchor` 或首次通过时写入完整 `Anchor`（含 **IP**） | `Obs.EgressIP != Anchor.IP` **或** 上级 country/region/city 规则同表 |

**规范化**：国家大写 ASCII 2 字母；region/city trim + 大小写不敏感比较；空地理字段视为 **unknown**（见 §4）。

**非漂移但会阻断**：`mainland_cn`（CIDR）、`unsupported_region`（支持表）、`chain_dropped`（核心/链路不可用）、`bound_ipv4_mismatch`、`latency_exceeded`。

---

## 4. 探测失败（unknown）处理

**unknown 定义**：探针 `OK=false`、超时、TLS 失败、解析缺字段（在需要 `region`/`city` 时缺少关键字段）、**多源国家代码不一致**（§1.2）、或 **无法确认出口**（CIDR 表本身损坏等仍 fail-closed）。

| 阶段 | 行为 |
|------|------|
| Launch / Preflight | **单次** unknown → **拒绝**启动（延续 P7 fail-closed） |
| Supervisor 周期 | 维护每配置 **连续 unknown 计数** `consecutive_probe_failures`（内存 + 可选落盘运维字段）；成功探测清零 |

**已拍板**：Supervisor 周期内 **连续 3 次** unknown → 触发与漂移相同的熔断（`CircuitBreak` + Bridge Lock + REJECT + 断连）；成功探测清零计数。单测固定为契约。

---

## 5. 熔断解锁与两类「锁」

### 5.1 状态模型

| 机制 | 触发 | `CircuitBreak` | Bridge | Mihomo listener |
|------|------|----------------|--------|-----------------|
| **漂移熔断** | CN/地区/IP/锚定漂移、unknown 达阈值、链路丢失 | `Active=true`，`Violation` 如 `country_drift` | `Lock(profileID, reason)` | `proxy: REJECT` |
| **休眠锁** | `PBT_APMSUSPEND` | **可不**立即写 REJECT（仅防新流量）；蓝图：**先** `LockAll("system_suspend")` | 全部运行中 Bridge 503 | 可选保持原链或短暂 REJECT（**设计采用**：休眠 **仅锁 Bridge**，唤醒后重验；若重验失败再升 drift 熔断） |

区分字段：`CircuitBreak.Violation` / `Reason`：`system_suspend` | `wake_reverify_failed` | `*_drift` | `probe_unknown` | `chain_dropped` …

### 5.2 解锁

**已拍板**：

- **漂移熔断**：**仅手动** `POST /api/profiles/{id}/confirm-anchor`（或专用 clear API + 显式确认新锚点）→ 清 `CircuitBreak`、Unlock Bridge、`PersistAndReload`。
- **休眠锁**：唤醒重验 **通过** → **自动** Unlock；重验 **失败** → 升为漂移熔断并保持锁定。

**蓝图补充**：`CloseBrowserOnBreak` 默认 `false`（锁桥接 503 + 断隧道，不杀浏览器）。

---

## 6. 48 小时 IP 历史与碰撞检测

### 6.1 存储路径

- `profiles/<id>/exit-history.json`：滚动 **48h** 事件（时间戳、**盐化哈希**、国家/锚定模式摘要；**不存明文 IP**）。
- `profiles/<id>/pre-reset-exits.json`：重置浏览器目录前快照，用于与重置后出口对比。

权限：`0600` 原子写；损坏 → `.corrupted.<ts>.bak`，策略损坏 **fail-closed**。

### 6.2 盐化哈希

- `hash = HMAC-SHA256(profile_salt, egress_ipv4)` 或 per-store salt；salt 存 `0600` 侧车文件，**不出 API**。

### 6.3 碰撞

- 新出口哈希与 48h 内 **其他配置** 或 **同配置 pre-reset** 撞车 →  
  **已拍板**：默认 **警告**（UI + 审计报告）；`exit_policy.strict_ip_collision: true` 时 **阻断** confirm/launch。

### 6.4 重置配置

- **倾向**：`POST …/reset` **不清空** exit-history（保留审计）；`pre-reset-exits.json` 在 reset 前写入当前出口摘要。

---

## 7. CircuitBreakState 存储与编译

- **存储**：推荐 **侧车** `profiles/<id>/circuit-break.json`（与 `sources.json` CAS 分离，避免大 JSON 竞争）；`BrowserProfile` API **投影** `circuit_break` 只读字段。
- **`PUT /api/profiles/{id}`**：服务端 **强制保留** 既有 `Active=true` 状态，除非请求带显式 `confirm_anchor` / 运维 API（反向测试：PUT 不带字段不得清除）。
- **重启**：磁盘持久化 → 启动后仍 `Active`。
- **编译**：`BuildProfileListeners` 见 `p.IsCircuitBroken()` → 该配置 listener **`proxy: REJECT`**（不影响其他 profile）。

---

## 8. P8.3 页面自检（时区 / 语言）与 `<-loopback>` 冲突【已拍板】

### 8.1 问题

- 受管浏览器：`--proxy-bypass-list=<-loopback>` + `--host-resolver-rules` + Bridge 拒绝回环 → **无法**打开 `http://127.0.0.1:*` 做 JS 读取。
- **禁止** CDP / 本地调试端口（红线）。

### 8.2 方案：Bridge 应答保留主机名（仅授权自检）

1. **保留主机名**：默认 **`proxyctl.invalid`**（[RFC 6761](https://www.rfc-editor.org/rfc/rfc6761) **`.invalid`** 保证永不解析为真实公网注册名；**不用** `.check` 等非保留 TLD）。实现前 **实测** Chrome/Edge 在 `--proxy-server` 下是否将 `http://proxyctl.invalid/…` **交给代理**（不依赖本地 DNS 直通）。
2. **仅授权请求本地应答**：同时满足 — **顶层导航**、`GET`、路径 `/self-check`、**有效一次性 token**（`POST …/self-check` 或 launch 时签发，**仅用一次**、短 TTL、绑定 profileID）— 时，Bridge **本地**返回小页 HTML（**严格 CSP**：`default-src 'none'` + 仅 inline script，`script-src 'unsafe-inline'`；**不加载任何外部资源**），脚本读取 `Intl.DateTimeFormat().resolvedOptions().timeZone`、`navigator.language`，`POST` 同源 `/report` 由 Bridge 记入自检缓存。
3. **未授权请求行为（反指纹，已拍板）**：不满足上述条件的 `proxyctl.invalid` 请求（无 token、非顶层导航、错误路径等），Bridge **不得**本地快速失败；**照常转发上游**（与其它域名相同），由远端自然失败/超时，避免网页用 **RTT 差异** 探测「特殊处理」。
4. **不**使用 `host-resolver-rules MAP … 127.0.0.1`（避免破坏 `<-loopback>` 模型）。

### 8.3 指纹与风险

| 风险 | 对策 |
|------|------|
| 主机名可扫描 | 仅自检流程导航；可选 per-profile 子域 `/<id>.proxyctl.invalid` |
| 时序指纹 | 未授权请求走上游（§8.2.3） |
| token 重放 | 一次性 + 消费即废 |

**语言一致性**：仍以 CLI/`Preferences` 对比为主；页面自检侧重 **JS 时区实测**。

**备选**：纯 Go 对比 `TZ` 与探针 timezone — 仅辅助，不替代 §8 页面。

---

## 9. 五项负向探测

实现包：`internal/probe/negative.go`；输出 **`blocked` | `exposed` | `unknown`**。

| ID | 证明什么 | 发起位置 | blocked | exposed | unknown |
|----|----------|----------|---------|---------|---------|
| `ipv6_direct_leak` | 宿主无 IPv6 直连绕过代理 | 本机 Go，`tcp6`  dial，**无** proxy | dial 失败 / 无路由 | 握手成功并读到响应 | 超时/权限不足无法判定 |
| `udp53_dns_direct` | DNS 未 UDP 直连外网 | UDP → `1.1.1.1:53`（或固定测试查询） | 被 OS/防火墙拒 | 收到明显 DNS 响应 | 无响应且非明确拒绝 |
| `stun_udp_direct` | WebRTC STUN 未暴露真实 IP | UDP STUN binding → `74.125.250.129:19302` | 无映射地址 | XOR-MAPPED 与出口 IP 不符或为真实宽带 IP | 包不全 |
| `proxy_auth_fail_closed` | 配置 listener 强制认证 | TCP 本机 `127.0.0.1:profile_port`，无认证/错密 CONNECT 或 SOCKS5 | `407` / SOCKS rep `0xFF` | 隧道建立 | 无监听/核心 down |
| `non_loopback_exposure` | Mihomo profile 口未暴露 LAN | 从 **非 127.0.0.1** 地址 dial（测试用 secondary netns/绑定或模拟）；Windows 上可用本机 LAN IP 尝试 | 拒绝连接 | 可认证前握手成功 | 单机无第二 IP 时标 `unknown` 并文档说明 |

**发起原则**：负向探测在 **proxyctl 进程**内执行，**不**要求受管浏览器参与（除 §8 可选页面时区）。

---

## 10. PR 拆分清单（设计确认后）

与 BACKLOG / 蓝图对齐，**每项一 PR**：

| PR | 范围 | 反向测试要点 |
|----|------|----------------|
| **P8.1a** | CN CIDR 否决（纯函数 + 内置 **IPv4/IPv6** + 生成脚本） | 边界 IP；`::ffff:`；IPv6 CN 段 |
| **P8.1b** | ExitPolicy / AnchorMode 存储与迁移 | 旧 profile JSON 兼容 |
| **P8.1c** | CircuitBreak 侧车 + compile REJECT | PUT 不能清；重启保留；listener REJECT |
| **P8.1d** | IP 历史与碰撞 | 哈希不出 API；碰撞 warn/strict |
| **P8.2a** | Supervisor 周期探测 + 漂移 | 失败不解锁；漂移周期内锁定 |
| **P8.2b** | Bridge Lock/Unlock + CloseConnectionsByChainPrefix | 503；断隧道；进程仍存活 |
| **P8.2c** | WM_POWERBROADCAST | 挂起锁；唤醒先验 |
| **P8.2d** | Bridge 拒绝回环目标（可并入 2b） | 与 P7.5 互补 |
| **P8.3a** | 五项负向探测 | 三态单测 |
| **P8.3b** | 页面自检（依赖 §8 拍板） | token 一次性 |
| **P8.3c** | Markdown 审计报告 | 无凭据、无完整 IP |
| **P8.3d** | ProfilesPage 拆分 | 纯重构 |

**前置**：**P8.0** CI（`p8/0-ci`）合并后，各 PR 须 CI 全绿。

---

## 附录 A. 已拍板摘要（§4–§6，2026-12-18）

| 条 | 决定 |
|----|------|
| §4 unknown | Supervisor **连续 3 次** unknown → 熔断 |
| §5 漂移熔断 | **仅手动**解锁 |
| §5 休眠锁 | 唤醒验证通过 → **自动**解锁；失败 → 漂移熔断 |
| §6 碰撞 | 默认 **警告** + 可选 strict；reset **不清**历史；IP **盐化哈希** |
| §1.2 双栈（2026-12-19） | 探针源报告不同地址族时只比国家，一致即通过（`EgressIP` 取主探针）；同族 IP 不一致仍 unknown；`static` 锚不放宽；`bound_ipv4` 无 IPv4 → unknown；CN 否决对每个报告的 IP 生效 |
| §1.1 / §2.2 乌克兰（2026-12-19） | `require_supported_area` 开启且国家为 UA 时，任何锚定模式都经该配置代理调用 ipinfo 取 `region`（交叉核对同 §1.2）；克里米亚/塞瓦斯托波尔/顿涅茨克/赫尔松/卢甘斯克/扎波罗热 → `unsupported_region`；缺 `region` → unknown；Preflight、Launch、Supervisor 共用同一探针/判定路径 |
| §2.2 AI 预设（2026-12-19） | `preset: "ai"` 创建的环境默认 `require_supported_area=true`（后端默认）；已有环境不迁移；可按环境显式关闭并持久保存；PUT 省略字段保留原值；AI 预设下开启校验时不得关闭出口策略 |

---

## 附录 B. P8.0 CI 现状说明

合并前仓库已有：

- **ubuntu `test`**：go test、metacubex、stitch、wails scaffold/build 脚本检查  
- **ubuntu `e2e`**：`scripts/e2e-run.sh`  
- **windows `windows-desktop`**：core 校验、安装包构建、部分 Windows 单测  

**P8.0 新增**：`test-windows` 全量 `go test -count=1 ./...` + `go vet` + wails desktop tests + **verbose** `internal/fssec` / `internal/store`；ubuntu `test` 补齐 `go vet`、`-count=1`、wails desktop tests。`manual_browser_smoke` **不进** CI。

**合并门禁**：P8.0 PR 须附 **GitHub Actions** `test-windows` 运行链接及日志中 `internal/fssec`、`internal/store` 的 `-v` 证据；本机 Tee 日志不能代替。

---

## 附录 C. 文档变更记录

| 日期 | 说明 |
|------|------|
| 2026-12-18 | 自 `ARCHITECTURE-BLUEPRINT.md` 提取 P8 设计；待拍板 |
| 2026-12-18 | 产品拍板 §1（CF trace + country.is、ipinfo 仅 region/city）、§2（CN IPv6 + 180d 过期提示、region/city 二次漂移）、§4–§8 |
| 2026-12-19 | 产品拍板 §1.2 双栈地址族规则 |
| 2026-12-19 | 产品拍板 §1.1 / §2.2：支持地区开启且出口为 UA 时取 `region` 判定被占地区 |
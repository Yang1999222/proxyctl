# 外部参考项目（产品对照）

> **产品约束**：P1/P2 设计参照下列开源/公开产品的 **思路与信息架构**，在 proxyctl 内自有实现；**不拷贝**第三方源码。注意许可证差异（见文末）。

proxyctl **不复制**第三方源码（mihomo 仍以 GPL 子进程运行）。本文做产品/架构对照，指导 backlog。

## 参考项目一览

| 项目 | 地址 | 技术栈 | 定位 |
|------|------|--------|------|
| **Clash Residential Workbench** | [hu341234/clash-residential-workbench](https://github.com/hu341234/clash-residential-workbench) | Python · Windows | **附着 Clash Verge Rev**，Script.js + 管道热重载，住宅三槽 + 诊断 |
| **LumaRoute** | [onlyone1019/LumaRoute](https://github.com/onlyone1019/LumaRoute) | Swift · macOS | **本机自管 mihomo**，命名链、订阅合成、TUN、Chain Map |
| **SublinkPro** | [ZeroDeng01/sublinkPro](https://github.com/ZeroDeng01/sublinkPro) | Go · React · 服务端 | **订阅管理平台**：机场聚合、模板输出、链式中转（生成期 `dialer-proxy`）、测速/标签/网关 |
| **SubBoost** | [SubBoost/subboost](https://github.com/SubBoost/subboost) | TypeScript · Docker/自建 | **订阅转换/增强**：可视化链式代理、relay 组、规则集、DNS 防泄露、多订阅聚合 |
| **vpnkit** | [JimZhang168872/vpnkit](https://github.com/JimZhang168872/vpnkit) | Go · Linux · TUI/CLI | **本机自管 mihomo**：多订阅、本地节点、节点 `Via`/`dialer-proxy` 链式、规则路由；无 GUI、无 TUN |
| **subs-check** | [beck-8/subs-check](https://github.com/beck-8/subs-check) | Go · Docker/多平台 | **订阅检测转换**：合并、去重、测活、流媒体解锁、测速、重命名、多格式导出 |
| **Sub-Store** | [sub-store-org/Sub-Store](https://github.com/sub-store-org/Sub-Store) | JavaScript | **订阅管理/转换**：分享链接解析 + 多客户端格式生成 |
| **proxyctl** | 本仓库 | Go · React · 本机 | **本机出口运行时**：`sources.json` → compiler → 子进程 Mihomo（回环 mixed），P0 安全不变式 |

```text
Workbench:   Clash Verge ← Script.js ← Python 工作台
LumaRoute:     Swift UI → SQLite → Composer → Mihomo(+TUN)
SublinkPro:    Web 管理端 → DB → 订阅/模板生成（含链式）→ 客户端拉订阅
SubBoost:      Web UI → 订阅转换 YAML → 客户端拉订阅
vpnkit:        CLI/TUI → assembler → Mihomo 子进程（链式 Via + 规则）
subs-check:    流水线检测 → 过滤/测速 → 导出订阅
Sub-Store:     解析器/生成器 → 分享链接 ↔ Clash/Meta/sing-box
proxyctl:      React UI → store → compiler(MATCH,ROUTE) → Mihomo 子进程
```

**运行时 vs 生成期**：Workbench / LumaRoute / **vpnkit** / proxyctl 直接驱动或附着 **正在跑的** 核心；SublinkPro / SubBoost / subs-check / Sub-Store 主要在 **生成或清洗订阅/YAML**，链式多在输出里写 `dialer-proxy`。proxyctl 的链式在 **compiler 写运行时 config**，与 LumaRoute、vpnkit 最接近。

## 架构与安全不变式（proxyctl）

无 `DIRECT` 泄露、空链路 `REJECT`、控制面仅回环、订阅默认经链路抓取（R10/R11）。参考功能若冲突，须在 store/compiler 层显式建模后再做。

## 能力对照（摘要）

| 能力 | proxyctl | Workbench | LumaRoute | SublinkPro | SubBoost |
|------|----------|-----------|-----------|------------|----------|
| 链式 `dialer-proxy` | ✅ 命名链路 + ≤8 跳 `route_hops`（含条件跳/Relay） | ✅ 住宅槽 + 跳板跟主选组 | ✅ 命名链 + 组/节点 | ✅ 订阅生成期 + 条件选节点/组 | ✅ 可视化 relay/链式 |
| 订阅 / 节点 | ✅ URL/文件/分享链接导入（`<source>:<name>`） | ✅ Verge profiles | ✅ 多源合成 | ✅ 机场/模板/分享链接 | ✅ 多格式导入聚合 |
| 规则分流 | ✅ P2.2：`DIRECT` 白名单 + `RESIDENTIAL` 路由域名 + `MATCH,ROUTE` / `MATCH,REJECT` | ✅ 预设 + direct 域名 | ✅ 自定义 + 规则集 | ✅ 模板驱动 | ✅ 2000+ 规则集 UI |
| DNS | ✅ P2.1：`dns_policy`（`off` / `system` / `cloudflare` / `google`） | ✅ DoH 热重载 | ✅ TUN/系统 DNS | 模板/输出相关 | ✅ 默认防泄露配置 |
| 连接监控 | ✅ `/api/connections` + Chain Map（P3.1） | Verge | ✅ + Chain Map | 网关统计 | （客户端侧） |
| 测速 | ✅ 单节点/链路 delay + `/api/nodes/rank`（P2.3）+ `delay-batch`（P4.1） | 跨订阅带宽 | 组/链测速 | 两阶段+解锁检测 | 刷新时智能匹配 |
| 本机 mixed 出口 | ✅（含可选 TUN，P3.2） | Verge | ✅ + TUN | 可选 SOCKS 网关 | ❌ |

补充参考项目定位对照（与「参考项目一览」一致，主要提供命名空间、检测流水线与分享链接解析参考）：

| 项目 | 运行/生成定位 | 链式与规则参考点 | 订阅/测速参考点 |
|------|---------------|------------------|-----------------|
| **vpnkit** | 本机自管 mihomo（Linux TUI/CLI，无 GUI/TUN） | 节点 `<组>:<原名>` 命名空间、`dialer-proxy` 两遍解析、规则路由 | 多订阅与本地节点、`proto` 分享链接解析（P2.5/P2.6） |
| **subs-check** | 检测/清洗流水线（Docker/多平台，GPL-3.0） | 导出清洗后订阅，不做本机运行时出口 | 合并、去重、测活、流媒体解锁、测速、重命名（P2.3/P4.1/P4.2） |
| **Sub-Store** | 订阅管理与格式转换（JS，AGPL-3.0） | 仅生成多客户端配置，不做本机核心运行时 | `parsers` / `producers` 分离，白名单协议与字段对照（P2.6/P2.9） |

## 可借鉴的设计要点

### Residential Workbench

跳板与日常流量解耦、`direct_domains`、热重载后断连接、跨订阅测速、症状诊断 — 见历史 backlog（P1.2/P1.3/P2.2/P2.3）。

### LumaRoute

命名链持久化、订阅更新后 re-compose、`socks5h` 粘贴、Chain Map — P1.1/P1.4；连接 rule 元数据、TUN 属 P3。

### SublinkPro（[chain-proxy.md](https://github.com/ZeroDeng01/sublinkPro/blob/main/docs/user/features/chain-proxy.md)）

1. **链式在「订阅生成」绑定**：每机场/订阅单独链规则，输出 Clash 时写 `dialer-proxy` — proxyctl 若未来支持 **导出带链的订阅片段**，可对齐「模板 + 链」分离；当前只做 **本机 ROUTE**。
2. **入口可为策略组**（自动选择/负载）— proxyctl P2+ `RelayGroup` / url-test 对标。
3. **按标签/延迟/解锁/IP 质量筛选链跳** — proxyctl 可先 **静态 hop 列表**，条件选节点属 P2（需节点元数据）。
4. **专业测速 + 检测中心** — 扩展 `/api/check`、批量 delay、可选解锁探测 API。

### SubBoost（[docs.subboost.org](https://docs.subboost.org)）

1. **relay 代理组 + 一键链式** — 与 compiler 多跳 `hop0..hopN` 同类；命名链路 UI 可参考其可视化流程（proxyctl 链路页）。
2. **精确分流 + 大量规则集** — P2 规则编译时参考 **组结构**，不照搬 2000 条远程规则。
3. **DNS 防泄露默认模板** — 对齐 P2.1 `dns` 块与 `diagnostics.dns_policy`。
4. **多订阅聚合 + 定时刷新** — proxyctl 已有多 `Source`；可增强 **组内排序 / 合并 ROUTE 候选**（P2）。

### vpnkit（[assembler/proxies.go](https://github.com/JimZhang168872/vpnkit/blob/main/internal/assembler/proxies.go)）

1. **跨订阅节点名命名空间**：编译为 mihomo 时改写为 `<组>:<原名>`，避免多 Source 同名节点在扁平 `proxies` 里冲突 — 对照 P2.5 compiler 显示名/出站名。
2. **`dialer-proxy` 两遍解析**：先建「原名 → 命名空间名」映射，再改写带 `dialer-proxy` 的节点；目标为策略组（如 `<组>-auto`）则保留；匹配节点则改写；都不匹配则保留原串便于 mihomo 报错排查。**组名优先于节点名。**
3. **前置可为策略组**：`dialer-proxy` 指向 url-test 组 — 与 P2+ `RelayGroup` 一致。
4. **分享链接解析**：[subscription/proto](https://github.com/JimZhang168872/vpnkit/tree/main/internal/subscription/proto) 分协议实现；`uri.go` 用「查询/片段前最后一个 `@`」分隔认证与主机，容忍 userinfo 中的 `/` — 可补强 `importx.ParseProxyURI`（P2.6）。
5. 维护：约 2026-07 后较少更新；仅 Linux（proxyctl 不依赖其平台假设）。

### subs-check

1. **检测流水线**：订阅 → YAML → 去重 → 测活 → 解锁 + 重命名 → 过滤 → 测速 → 输出 — 对照 P2.3 排行、P2.4 链跳元数据（延迟/解锁）。
2. **结果页筛选**：按协议、SNI、TLS/UDP、解锁、速度排序 — UI 可参考连接/节点表筛选（P2）。
3. **许可**：项目 GPL-3.0；内置 Sub-Store（AGPL）做格式转换 — **仅借鉴流程**，勿并入源码。

### Sub-Store（[proxy-utils/parsers](https://github.com/sub-store-org/Sub-Store/tree/master/backend/src/core/proxy-utils/parsers) / [producers](https://github.com/sub-store-org/Sub-Store/tree/master/backend/src/core/proxy-utils/producers)）

1. **解析器与生成器分离**：parsers 读分享链接，producers 出 Clash / Meta / sing-box / Stash — 作为 `importx` **白名单协议与字段** 的对照表（P2.6），不拷 JS 实现。
2. **许可**：AGPL-3.0 — **仅格式与信息架构参考**。

## 链式规则基准

- [Mihomo dialer-proxy](https://wiki.metacubex.one/config/proxies/dialer-proxy/)：官方语义。
- [LumaRoute proxy-chains](https://github.com/onlyone1019/LumaRoute/blob/main/docs/guides/proxy-chains.md)：复制落地节点并设 `dialer-proxy`；落地消失时空链路 **REJECT**、不回退直连 — 与 proxyctl R1/R4 一致，宜写入链式 e2e/验收补充。

## 建议纳入 proxyctl 的优先级

| 优先级 | 项 | 主要参考 | 状态 |
|--------|-----|----------|------|
| P1.1 | 命名链路 store（≤8 跳）+ `POST /api/chains` + 链路 delay | LumaRoute、SubBoost UI | ✅ |
| P1.2 | reload 后可选清空连接 | Workbench | ✅ `flush_connections_after_reload` |
| P1.3 | 诊断预设（症状 → 检查） | Workbench | ✅ `/api/diagnostics/presets` |
| P1.4 | `socks5h://` 粘贴导入 | LumaRoute、Workbench | ✅ `POST /api/import/uri` |
| P1.5 | 链路 relay 组（url-test / fallback） | SublinkPro | ✅ [P1-RELAY.md](./P1-RELAY.md) |
| P2.1 | DNS profile → compiler `dns` | SubBoost、两者 | ✅ [P2-DNS.md](./P2-DNS.md) |
| P2.2 | 域名规则 + 显式 DIRECT 白名单 | Workbench、SubBoost | ✅ [P2-RULES.md](./P2-RULES.md) |
| P2.3 | 跨订阅测速排行 | Workbench、SublinkPro | ✅ [P2-SPEED-RANK.md](./P2-SPEED-RANK.md) |
| P2.4 | 链跳条件筛选（标签/延迟） | SublinkPro、subs-check | ✅ [P2-CHAIN-FILTER.md](./P2-CHAIN-FILTER.md) |
| P2.5 | compiler 多 Source 节点名 `<source>:<name>` | vpnkit | ✅ [P2-NAMESPACING.md](./P2-NAMESPACING.md) |
| P2.6 | `importx` 分享链接解析对照表 + URI `@` 启发 | vpnkit、Sub-Store | ✅ [P2-IMPORTX.md](./P2-IMPORTX.md) |
| P2.7 | 订阅定时刷新（serve 后台） | SubBoost | ✅ [P2-SOURCE-REFRESH.md](./P2-SOURCE-REFRESH.md) |
| P2.8 | 节点协议筛选 + `trojan://` 粘贴 | subs-check UI | ✅ [P2-OVERVIEW.md](./P2-OVERVIEW.md) |
| P2.9 | `vmess://` / `vless://` 粘贴 | Sub-Store | ✅ [P2-IMPORTX.md](./P2-IMPORTX.md) |
| P2.10 | `hysteria2://` / `tuic://` 粘贴 | Clash 分享链接 | ✅ [P2-IMPORTX.md](./P2-IMPORTX.md) |
| P3.1 | Chain Map（route + 连接链对照） | LumaRoute | ✅ [P3-CHAIN-MAP.md](./P3-CHAIN-MAP.md) |
| P3.2 | TUN / 系统代理 | LumaRoute | ✅ [P3-TUN.md](./P3-TUN.md) |
| P3.3 | `serve` + Windows pipe | PLAN | ✅ [P3-SERVE.md](./P3-SERVE.md) |
| P3.4 | Windows 真机验收手册 | PLAN / TEST-PLAN | ✅ [P3-WINDOWS-MANUAL.md](./P3-WINDOWS-MANUAL.md) |
| P4.1 | 批量节点 delay | subs-check / SublinkPro | ✅ [P4-DELAY-BATCH.md](./P4-DELAY-BATCH.md) |
| P4.2 | 流媒体解锁（手动 meta） | subs-check / SublinkPro | ✅ 标注 [P4-UNLOCK-PROBE.md](./P4-UNLOCK-PROBE.md)（自动探测 📋） |

## 文档索引

- 链式实现：[P1-CHAIN.md](./P1-CHAIN.md)
- Relay 组（P1.5）：[P1-RELAY.md](./P1-RELAY.md)
- UDP 说明：[P1-UDP.md](./P1-UDP.md)
- 连接：[P1-CONNECTIONS.md](./P1-CONNECTIONS.md)
- 症状诊断：[P1-DIAGNOSTICS-PRESETS.md](./P1-DIAGNOSTICS-PRESETS.md)
- DNS（P2.1）：[P2-DNS.md](./P2-DNS.md)
- 规则白名单（P2.2）：[P2-RULES.md](./P2-RULES.md)
- 测速排行（P2.3）：[P2-SPEED-RANK.md](./P2-SPEED-RANK.md)
- 链跳筛选（P2.4）：[P2-CHAIN-FILTER.md](./P2-CHAIN-FILTER.md)
- 节点命名空间（P2.5）：[P2-NAMESPACING.md](./P2-NAMESPACING.md)
- 导入协议（P2.6）：[P2-IMPORTX.md](./P2-IMPORTX.md)
- 订阅刷新（P2.7）：[P2-SOURCE-REFRESH.md](./P2-SOURCE-REFRESH.md)
- P2 总览：[P2-OVERVIEW.md](./P2-OVERVIEW.md)
- Chain Map（P3.1）：[P3-CHAIN-MAP.md](./P3-CHAIN-MAP.md)
- TUN（P3.2）：[P3-TUN.md](./P3-TUN.md)
- serve / pipe（P3.3）：[P3-SERVE.md](./P3-SERVE.md)
- Windows 验收（P3.4）：[P3-WINDOWS-MANUAL.md](./P3-WINDOWS-MANUAL.md)
- UI 信息架构：[UI-CLASH-REFERENCE.md](./UI-CLASH-REFERENCE.md)
- Workbench：[零基础手册](https://github.com/hu341234/clash-residential-workbench/blob/main/docs/零基础小白三端操作手册.md)
- LumaRoute：[proxy-chains.md](https://github.com/onlyone1019/LumaRoute/blob/main/docs/guides/proxy-chains.md)
- SublinkPro：[功能索引](https://github.com/ZeroDeng01/sublinkPro/blob/main/docs/README.md)
- SubBoost：[部署与配置](https://docs.subboost.org)
- vpnkit：[proxies 组装](https://github.com/JimZhang168872/vpnkit/blob/main/internal/assembler/proxies.go)
- subs-check：仓库 README / 检测流水线说明
- Sub-Store：[proxy-utils](https://github.com/sub-store-org/Sub-Store/tree/master/backend/src/core/proxy-utils)
- Mihomo：[dialer-proxy](https://wiki.metacubex.one/config/proxies/dialer-proxy/)

补充整理（与上文同源）：[REFERENCE-EXTERNAL-APPS-补充.md](./REFERENCE-EXTERNAL-APPS-补充.md)

## 许可提醒

| 项目 | 许可 | proxyctl 用法 |
|------|------|----------------|
| Workbench / LumaRoute / SublinkPro / **vpnkit** | MIT | 可对齐文档与思路，不拷源码 |
| **SubBoost** | **AGPL-3.0** | **仅借鉴产品与 UI 流程**；勿将 SubBoost 源码并入本仓库，勿网络提供未开源的 AGPL 衍生服务 |
| **subs-check** | **GPL-3.0** | **仅借鉴检测流水线**；勿将其源码并入本仓库（proxyctl 为独立 MIT 实现） |
| **Sub-Store** | **AGPL-3.0** | **仅借鉴 parsers/producers 格式对照**；勿拷源码 |
| mihomo | GPL | 保持 exec + pin（`core.lock`），见 `third_party/NOTICE` |
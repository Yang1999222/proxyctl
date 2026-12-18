# proxyctl UI：Clash 生态参考与映射

视觉仍用 Stitch **Notion 风格**（`projects/5361420927868697464`）。信息架构与首页卡片布局参考 GitHub 上主流 Clash 客户端，**不复制 GPL 代码**。

## 参考仓库（只读借鉴）

| 项目 | 地址 | 借鉴点 |
|------|------|--------|
| **Clash Verge Rev** | [clash-verge-rev/clash-verge-rev](https://github.com/clash-verge-rev/clash-verge-rev) | 侧栏：主页 / 代理 / 配置 / 连接 / 规则 / 日志；首页卡片网格（当前代理、订阅、模式、流量） |
| **LumaRoute** | [onlyone1019/LumaRoute](https://github.com/onlyone1019/LumaRoute) | 命名链式代理、订阅合成、连接/Chain Map、规则与诊断；对照 [REFERENCE-EXTERNAL-APPS.md](./REFERENCE-EXTERNAL-APPS.md) |
| **Clash Residential Workbench** | [hu341234/clash-residential-workbench](https://github.com/hu341234/clash-residential-workbench) | 住宅三槽位 + 跳板跟主选组、DNS/规则热重载、跨订阅测速、症状排障；同上对照文档 |
| **SublinkPro** | [ZeroDeng01/sublinkPro](https://github.com/ZeroDeng01/sublinkPro) | 订阅侧链式 `dialer-proxy`、条件选跳、测速/标签；生成期参考，运行时见 proxyctl 链路页 |
| **SubBoost** | [SubBoost/subboost](https://github.com/SubBoost/subboost) | 订阅转换、relay 组、规则/DNS 模板；**AGPL** 仅借鉴 UI 流程，不拷源码 |
| **vpnkit** | [JimZhang168872/vpnkit](https://github.com/JimZhang168872/vpnkit) | 本机 mihomo 链式/规则；节点命名空间与 dialer-proxy 解析 → 见对照文档 P2.5 |
| **subs-check** | [beck-8/subs-check](https://github.com/beck-8/subs-check) | 订阅测活/解锁流水线；**GPL** 仅借鉴流程 |
| **Sub-Store** | [sub-store-org/Sub-Store](https://github.com/sub-store-org/Sub-Store) | 分享链接 parsers/producers；**AGPL** 仅格式对照 |
| **Yacd / Yacd-meta** | [haishanh/yacd](https://github.com/haishanh/yacd)、[MetaCubeX/Yacd-meta](https://github.com/MetaCubeX/Yacd-meta) | Web 控制台：概览统计、代理卡片网格、延迟测试 |
| **mihomo** | [MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo) | 运行时内核；P0 不内嵌，仅子进程 + Unix socket |

## 导航映射（Clash → proxyctl P0）

| Clash Verge | Yacd | proxyctl | 说明 |
|-------------|------|----------|------|
| Home | Overview | **主页** `/` | 运行开关、当前代理、端口、安全基线 |
| Proxies | Proxies | **代理** `/nodes` | 选出口；卡片 + 列表双视图 |
| Profiles | Config | **订阅** `/sources` | 来源 CRUD、拉订阅 |
| — | Proxy Chains | **节点** 链式模式 | 固定 2 跳 `dialer-proxy`（P1）；命名多链路见外部参考 roadmap |
| Connections | Connections | **连接** `/connections` | ✅ `GET/DELETE /api/connections`（见 P1-CONNECTIONS） |
| Rules | Rules | *P1* | P0 编译固定 `MATCH,ROUTE` |
| Logs | Logs | *P1* | `runtime/core.log` 或 streaming API |

侧栏中 P1 项显示为灰色「即将推出」，避免用户误以为已缺失功能。

## 首页卡片（对照 Clash Verge `home.tsx`）

P0 已实现：

1. **系统状态** — 等价于 Verge 的启停 + Clash 信息：大按钮启动/停止、版本、revision。
2. **当前代理** — `CurrentProxyCard`：节点名、类型、延迟测试、跳转代理页。
3. **订阅** — `HomeProfileCard` 简化版：来源数量、当前 revision、「管理订阅」链到 `/sources`。
4. **混合端口** — 等价于网络设置里的 mixed-port：`127.0.0.1:port`、复制 socks5h URL。
5. **运行模式** — P0 固定展示：**全局 · 单跳 MATCH**（无规则/TUN 切换）。

P1 占位（UI 灰显或隐藏）：

- 流量统计（`EnhancedTrafficStats`）
- 出口 IP / 解锁检测
- TUN / 系统代理开关

## 代理页（对照 Yacd `proxies`）

- **卡片视图**（默认）：每节点一卡，选中高亮，点击即 `POST /api/select`。
- **列表视图**：保留原表格，便于扫 server / 来源。

## API 边界

proxyctl **不**实现 Clash REST 全量，仅现有 `/api/*`（见 [UI-STITCH.md](./UI-STITCH.md)）。将来若要嵌入 Yacd，可单独加只读 `external-controller` 反向代理；P0 不做。

## 已实现（2026-12-11）

暗色顶栏 + 节点工作区已落地，详见 [UI-DARK-CAGE.md](./UI-DARK-CAGE.md)。Clash 映射表仍适用于 P1 扩展。

## Stitch 同步

在 [Stitch 编辑器](https://stitch.withgoogle.com) 打开项目 **proxyctl 桌面 UI（Notion 风格）** 后，可用提示词增补一屏「暗色 Cage 节点页」：

> Desktop proxy client home. Notion-style sidebar. Top: large system on/off. 2x2 cards: Current proxy with latency, Subscription count, Mixed port copy, Mode Global single-hop. Light theme #37352f accent. Inter + JetBrains Mono.

生成后下载 HTML 到 `ui/desktop/stitch/home-clash.html`，再拆入 React。
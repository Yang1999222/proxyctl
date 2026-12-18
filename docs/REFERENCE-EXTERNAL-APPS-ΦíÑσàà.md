# 外部参考补充（vpnkit · subs-check · Sub-Store）

> 正文已并入 [REFERENCE-EXTERNAL-APPS.md](./REFERENCE-EXTERNAL-APPS.md)（参考一览、设计要点、链式基准、许可表、P2.5/P2.6 backlog）。本页保留用户整理稿，便于 diff 与外链跳转。

整理时间：2026-12-11（北京时间）。只借鉴思路与信息架构，不拷贝第三方源码。

## 参考项目

| 项目 | 地址 | 技术栈 | 定位 |
|------|------|--------|------|
| **vpnkit** | [JimZhang168872/vpnkit](https://github.com/JimZhang168872/vpnkit) | Go · Linux · TUI/CLI | 本机自管 mihomo：多订阅、本地节点、`dialer-proxy` 链式、规则路由 |
| **subs-check** | [beck-8/subs-check](https://github.com/beck-8/subs-check) | Go · Docker | 订阅检测转换：合并、测活、解锁、测速、导出 |
| **Sub-Store** | [sub-store-org/Sub-Store](https://github.com/sub-store-org/Sub-Store) | JavaScript | 订阅解析 + 多格式生成 |

## 要点索引

- **vpnkit**：节点名 `<组>:<原名>`、`dialer-proxy` 两遍解析、策略组前置、[proto 解析](https://github.com/JimZhang168872/vpnkit/tree/main/internal/subscription/proto)
- **subs-check**：检测流水线 → P2.3/P2.4；GPL-3.0
- **Sub-Store**：parsers / producers 分离 → P2.6；AGPL-3.0
- **链式基准**：[Mihomo dialer-proxy](https://wiki.metacubex.one/config/proxies/dialer-proxy/) · [LumaRoute proxy-chains](https://github.com/onlyone1019/LumaRoute/blob/main/docs/guides/proxy-chains.md)

详见主文档 **「可借鉴的设计要点」** 与 **「建议纳入 proxyctl 的优先级」** 中的 P2.5、P2.6。
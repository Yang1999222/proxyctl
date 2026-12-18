# P2.2：域名规则与直连白名单

对标 Workbench `direct_domains`：仅 **显式列出** 的域名可走 mihomo `DIRECT`，其余流量仍 `MATCH,ROUTE`（有链路）或 `MATCH,REJECT`（无链路）。

## Store

`diagnostics.direct_domains`：字符串数组，最多 200 条。支持：

- `example.com` → `DOMAIN-SUFFIX,example.com,DIRECT`
- `*.local` → `DOMAIN-SUFFIX,local,DIRECT`

禁止 `*` 全网、`MATCH,DIRECT`、IP 字面量。

## 安全

- **禁止** `MATCH,DIRECT` 与 proxies/groups 中出现 `DIRECT`。
- R1 仍成立：未在白名单的域名（如 e2e `egress.test`）断链后不得因默认路由走直连。
- 白名单域名直连是 **用户显式选择** 的行为，需自行承担泄露风险。

## 境外站点与默认出口分流指引

- **绝大多数境外站点 / 非中国大陆（non-CN）流量**：无需逐条维护代理列表，默认命中兜底规则 `MATCH,ROUTE`，经当前激活的固定 IP 链路出口（`ROUTE`）出站。
- **住宅出口指定域名（可选）**：当启用固定 IP 链路且配置了住宅槽位（`RESIDENTIAL`）时，`rule_presets`（如 Google / Stripe / Claude）与 `diagnostics.route_domains` 会编译为 `DOMAIN-SUFFIX,<dom>,RESIDENTIAL`（优先级高于 `DIRECT` 与 `MATCH`），经链尾出口中转至活跃住宅槽位。
- **国内常用站点 / 本地内网域名**：仅将明确需要直连的国内或本地域名加入 `diagnostics.direct_domains`（如 `*.local` 等显式白名单），编译为 `DOMAIN-SUFFIX,<dom>,DIRECT`。
- **缺省落地节点 / 空链路 fail-closed**：当未选择落地节点或 `route_hops` 为空（`hasRoute == false`）时，兜底规则自动编译为 `MATCH,REJECT`，阻断未授权出站，绝不回退为 `MATCH,DIRECT`。

## UI / API

诊断页「直连域名白名单」文本框 → `POST /api/diagnostics`（与 DNS 等一并保存）。**apply** 后写入 `config.yaml` `rules` 段。

## 验收

- [ ] `go test ./internal/compiler -run Rules`
- [ ] `go test ./internal/store -run Direct`
- [ ] `go test ./test/e2e`（默认空白名单，R1 不变）
- [ ] 核验 `MATCH,DIRECT` 保持严格禁止：`assertRulesSafe` 与 `assertConfigNoDirectLeak` 拒绝 `MATCH,DIRECT` 及 `proxies` / `proxy-groups` 中出现 `DIRECT`
- [ ] 核验缺失落地节点 / 空链路返回 `MATCH,REJECT`：`BuildRules(false, ...)` 及空 `route_hops` 编译产物兜底规则为 `MATCH,REJECT`，不会回退直连
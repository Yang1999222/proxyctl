# P4.2：流媒体解锁（手动标注 + 自动探测）

> **状态（2026-12-20）**
>
> | 能力 | 状态 |
> |------|------|
> | **方案 C** — `Node.meta.unlock` 手动/导入标注 | ✅ 已交付 |
> | **方案 A1** — 仅当前选中出口、经运行中 mihomo 自动探测 | ✅ 已交付（默认关闭） |
> | **方案 A2** — 任意节点临时路由探测 | 📋 未做 |
>
> P4.1 已交付 TCP/mihomo **delay**（[P4-DELAY-BATCH.md](./P4-DELAY-BATCH.md)）。自动解锁借鉴 [subs-check](https://github.com/beck-8/subs-check) **流程思路**，不拷贝 GPL 源码或第三方检测二进制。

P4 索引：[P4-OVERVIEW.md](./P4-OVERVIEW.md)。

---

## 目标（自动探测 · A1）

- 对指定节点（或 **当前选中出口**）探测可配置流媒体 **target** 的解锁状态、地区与失败原因。
- 结果写入 `Node.meta.unlock`（`source: probe`），供节点表筛选、链跳条件扩展（[P2-CHAIN-FILTER.md](./P2-CHAIN-FILTER.md)）、可选排行权重。
- 与 `POST /api/nodes/rank`、`POST /api/nodes/delay-batch` **并列**；**不替代** delay，也不替代 `POST /api/check`（当前出口连通性）。

---

## 明确不做（out of scope）

下列项在实现自动探测时 **仍禁止**；实现 PR 须附带反向测试或文档验收项证明未引入。

| 项 | 说明 |
|----|------|
| **自动 / 隐式 DIRECT** | 探测不得使用绕过 mihomo 的独立 HTTP 客户端访问流媒体；不得为探测域名加入 `diagnostics.direct_domains` 或编译 `DOMAIN-*,*,DIRECT`。**链路失败、核心未运行、空 `route_hops` 时 fail-closed（拒绝探测或返回错误），绝不回退 DIRECT。** 与 R1、[P2-RULES.md](./P2-RULES.md)、[ACCEPTANCE.md](./ACCEPTANCE.md) 一致。 |
| **默认开启自动扫描** | 自动探测 **默认关闭**；UI 不设「启动后后台扫全库」；须显式设置 + 用户操作触发。 |
| **订阅侧全量流水线** | subs-check 式「生成期」批处理属于订阅工具；proxyctl 是 **本机运行时**，不做 Docker 检测镜像。 |
| **GPL/AGPL 脚本或闭源二进制** | 不捆绑 subs-check、不 `exec` 用户未审计的探测程序（方案 B 若未来评估，须单独 ADR + 供应链审查）。 |
| **用探测结果自动改路由** | 探测只写 **元数据**，不自动 `Selected`、不自动激活链、不自动打开 TUN/直连白名单。 |
| **对外监听** | 桌面版不新增 TCP API；`unlock-probe` 仅经现有回环控制面（Unix socket / named pipe）。 |
| **响应泄漏凭据** | 与现 API 一致：探测响应/错误信息不得包含节点密码、订阅 URL、完整 `proxy_url`（「复制代理地址」专用端点除外）。 |

**与 delay 的边界：** `delay-batch` 对非选中节点只做 **TCP 入站探活**，不能代表流媒体解锁。解锁探测 **必须** 经 `MATCH,ROUTE` 与运行中 mixed/socks5h；不得用 TCP delay 结果推断 `unlocked`。

---

## 安全与不变式（实现时必须满足）

探测 HTTP(S) 请求须满足：

1. 流量经 **已编译且已 apply 的 route**（`MATCH,ROUTE` 或 profile listener 等价路径）与运行中 mihomo **127.0.0.1** mixed/socks5h（与 `fetchViaSOCKS` / `st.ProxyURLH()` 相同模式，见 `internal/api/handlers.go` `handleCheck`）。
2. Go `http.Client` 使用 `Proxy: http.ProxyURL(socks5h…)`；**`Transport.Proxy` 非 nil**；忽略 `HTTP_PROXY` 环境变量（与 P8 出口探针一致）。
3. 不使用 `DIRECT` 出站；不为探测临时放宽 `assertConfigNoDirectLeak` / `assertRulesSafe`。
4. 探测 URL 列表 **可配置、可关闭**；内置 target 集合须文档化且可整体禁用。
5. 请求须限流：`concurrency`、`timeout_ms`、单 target 响应体上限（建议 ≤64 KiB，对齐 P8 探针）。

---

## 路由模型（设计抉择，实现前 ADR）

与 P4.1 不同：**解锁不能**对任意 `node_id` 仅做 TCP。要对「节点 N 的出口」发 HTTP，必须先让 mihomo 以 N（或含 N 的链）转发。

建议 **分两阶段** 交付，降低首次实现的编译/抖动风险：

| 阶段 | 范围 | 行为 |
|------|------|------|
| **A1** | 仅 `node_ids` 含 **当前 `Selected`** 且核心运行、`route_hops` 非空 | 单次或少量 target；经现有 `ProxyURLH()` 发请求；与 `handleCheck?url=` 同类，增加 target 解析与 meta 写入。 |
| **A2** | 任意 `node_id`（≤批量上限） | 对每个节点：**短暂** 编译/apply 仅用于探测的 route（或复用已有「测速用临时选中」机制，若 ADR 引入）；`concurrency` 默认 **1**，避免并发 apply 打架；探测结束恢复用户 `Selected`/链（须事务或锁）。 |

**不推荐：** 在进程外对节点 IP:port 直连发流媒体 HTTP（≠ 用户真实出口，且易触及 DIRECT 红线）。

**链路与命名链：** 若用户激活的是多跳链，A1 探测的是 **整链出口**；A2 若只测单节点，须 ADR 约定是「单跳临时链」还是「保持当前入口 + 替换落地」。

---

## API（A1 已实现）

### `POST /api/nodes/unlock-probe`

触发自动探测（功能门控关闭时返回 **403**，消息明确「未启用」）。

**请求**

```http
POST /api/nodes/unlock-probe
Content-Type: application/json
```

```json
{
  "node_ids": ["n_abc"],
  "targets": ["netflix", "youtube"],
  "concurrency": 1,
  "timeout_ms": 15000,
  "persist": true,
  "overwrite_manual": false
}
```

| 字段 | 约束 | 说明 |
|------|------|------|
| `node_ids` | 1–**10**（建议，低于 delay-batch 的 50） | 去重；支持 id 或名称（与 delay 一致）。A1 实现可拒绝「非 Selected」项并返回 per-node `error`。 |
| `targets` | 1–8；须为已知 key 或 `custom:<id>` | 省略时用量纲已启用的默认 target 子集（建议仅 `netflix`）。 |
| `concurrency` | 默认 **1**，最大 **4** | A2 前建议固定为 1。 |
| `timeout_ms` | 默认 15000，最大 60000 | 整次 probe 的 per-target 上限。 |
| `persist` | 默认 `true` | `true` 时合并写入 `Node.meta.unlock`（`source: probe`、`checked_at`）。 |
| `overwrite_manual` | 默认 `false` | `false` 时 **不覆盖** `source: manual` 的 service key；`true` 须 UI 二次确认（桌面版）。 |

**成功响应 `200`**

```json
{
  "enabled": true,
  "count": 1,
  "results": [
    {
      "node_id": "n_abc",
      "name": "HK-01",
      "ok": true,
      "route_mode": "selected_exit",
      "targets": {
        "netflix": {
          "status": "unlocked",
          "region": "US",
          "latency_ms": 820,
          "detail": ""
        },
        "youtube": {
          "status": "blocked",
          "detail": "geo"
        }
      },
      "persisted": true
    }
  ]
}
```

| 字段 | 说明 |
|------|------|
| `status` | `unlocked` \| `blocked` \| `unknown`（与 store 一致） |
| `route_mode` | `selected_exit` \| `ephemeral_route`（A2）— 便于 UI 与测试断言 |
| `ok` | 探测流程完成（含全部 target 有结论或明确 `unknown`）；单 target 失败可嵌套在 `targets` 内 |

**错误响应（示例）**

| HTTP | 条件 |
|------|------|
| 400 | 无效 JSON、空 `node_ids`、未知 target、核心未运行、空链路 |
| 403 | 功能未在 store/设置中启用 |
| 501 | 构建未编入 unlock-probe（可选编译标签阶段） |
| 503 | apply 锁占用 / 探测队列满 |

**不新增**「探测专用明文凭据」字段；需要 mixed 地址时客户端已有 `POST /api/proxy-url` 模式。

### 配置与功能门控

已落地：`diagnostics.unlock_probe_enabled`（bool，默认 `false`）。诊断页显式开关；节点页仅在开启后显示「解锁探测」。

可选：`diagnostics.unlock_probe_targets[]` 覆盖 HTTPS probe URL（仍经代理），内置 catalog 仅作默认。

### Target catalog（内置 · A1）

| key | 探测方式（方案 A） | 解析 |
|-----|-------------------|------|
| `netflix` | GET 可配置的 Netflix 区域检测 URL（非官网登录） | 响应体/头中匹配地区码；失败 → `blocked` 或 `unknown` |
| `youtube` | GET Premium 区域探测端点（待选型） | 同上 |
| `disney` | 待定 | 待定 |

内置 HTTPS 端点（均可被 `unlock_probe_targets` 覆盖；CI 不访问这些域名）：

| key | 默认 URL |
|-----|----------|
| `netflix` | `https://www.netflix.com/title/80018499` |
| `youtube` | `https://www.youtube.com/premium` |
| `disney` | `https://www.disneyplus.com/` |

`custom:<id>` 必须在 store 中配置 HTTPS url。解析不确定时记 `unknown`，不记 `blocked`。

### CLI

```bash
# 未启用时 exit 非 0 + 清晰 stderr
proxyctl node unlock probe --targets netflix,youtube --persist
proxyctl node unlock probe --id n_abc --no-persist   # 仅 JSON 输出
```

---

## 与手动标注的关系

| `source` | 行为 |
|----------|------|
| `manual` | 用户 NF± / `PUT` / CLI；订阅刷新时 `MergeNodeMetaFromPrevious` 保留 |
| `probe` | 自动探测写入；默认不覆盖同 key 的 `manual`（`overwrite_manual: false`） |
| `import` | 预留外部导入；与 probe 同权或介于 manual/probe 之间（ADR） |

UI：自动探测入口放在节点页 **高级/显式按钮**（非默认工具栏），展示 `source` 与 `checked_at`；筛选 chips 行为不变。

---

## 风险登记

| 风险 | 影响 | 缓解 |
|------|------|------|
| 机场 ToS / 流量计费 | 用户账号封禁、投诉 | 默认关；批量上限；首版仅 A1；文档警示 |
| 探测端点失效或 CDN 改版 | 大面积 `unknown` / 误报 | 可配置 URL；版本化 catalog；`unknown` 不算 `blocked` |
| 误报 `blocked` 导致错误选路 | 用户手动排除好节点 | 不自动改路由；保留 manual 优先 |
| 并发 apply（A2） | 配置抖动、短暂断连 | 默认 `concurrency: 1`；全局 apply 锁；探测前后快照 `Selected` |
| 安全回归（DIRECT 泄露） | 红线 | **强制** `fetchViaSOCKS` 路径；compiler  golden + 专用负向测试（见下） |
| GPL / 供应链 | 许可冲突 | 仅纯 Go + 自有解析；禁 bundled subs-check |
| 响应体恶意内容 | 内存 / 日志污染 | 体大小上限；日志不落全文 |

---

## CI 与测试策略（实现时）

**默认 CI（`go test ./...` + e2e + no-metacubex）须保持全绿；** 自动探测相关测试分三层，避免依赖真 Netflix：

| 层级 | 包/文件（建议） | 内容 |
|------|-----------------|------|
| **unit** | `internal/unlockprobe/`（新）或 `internal/store` | target 名规范化、`status` 归一化、manual 覆盖策略、`MergeNodeMetaFromPrevious` 与 probe 合并 |
| **unit** | `internal/unlockprobe/parse_test.go` | 固定 fixture 响应 → `unlocked`/`blocked`/`region` |
| **api** | `internal/api/unlock_probe_test.go` | 门控关闭 → 403/501；非法 `node_ids`；**mock** `fetchViaSOCKS` 注入，断言 **Proxy 非空** 且 URL 为 socks5h |
| **反向安全** | `internal/api/unlock_probe_security_test.go` | 核心未运行 / 空链路 → 不得调用 fetch；编译产物快照无新增 `MATCH,DIRECT`；探测逻辑不得 import 绕过 proxy 的 helper |
| **compiler** | 可选 extend `compiler/*_test.go` | A2 临时 route 片段 golden（若引入） |
| **e2e** | `test/e2e/unlock_probe_test.go` | **默认跳过**（`t.Skip` 除非 `-unlock-probe`）；本地 fake HTTPS 站 + 最小 mihomo fixture |
| **manual** | [TEST-PLAN.md](./TEST-PLAN.md) 增补一行 | 真机场 + 文档化 target；不在 CI 默认跑 |

**实现 PR 检查清单：**

- [x] `unlock_probe_enabled` 默认 false
- [x] 新增 `TestUnlockProbe*NeverBypassProxy`（或等价）
- [x] API 响应无 `password` / `subscription` 明文
- [x] `overwrite_manual` 默认 false 有单测
- [x] 更新 [TEST-PLAN.md](./TEST-PLAN.md) 与本文状态表

**不建议：** 在 CI 中访问真实流媒体域名（不稳定 + ToS）。

---

## 已实现（方案 C）

### API

```http
GET /api/nodes/{id}/unlock
PUT /api/nodes/{id}/unlock
{ "unlock": { "netflix": { "status": "unlocked", "region": "US" } } }
```

`status`：`unlocked` | `blocked` | `unknown`（写入时默认 `source: manual`、`checked_at`）。

### CLI

```bash
proxyctl node unlock set <id> netflix=unlocked:US youtube=blocked
proxyctl node unlock get <id>
proxyctl node unlock clear <id>
```

### Store

- `Node.meta.unlock`；`UnlockEntry` 见 `internal/store/node_meta.go`。
- 订阅 `UpsertSource` 刷新时 **按 node id 保留** 标注（`MergeNodeMetaFromPrevious`）。

### UI

- 节点页：解锁筛选 chips、卡片 chip、**NF±** 循环 Netflix；**不**自动探测。

延迟列仍来自 delay-batch / 单节点 delay。

---

## 实现选项对照（ADR 摘要）

| 方案 | 优点 | 风险 | 结论 |
|------|------|------|------|
| **A**. mihomo 代理 + HTTP + 自研解析 | 与真实出口一致 | 端点维护、A2 路由复杂 | **推荐**（A1→A2） |
| **B**. 本机子进程脚本 | 可插拔 | 供应链、DIRECT 误用 | 不在首版 |
| **C**. 仅 manual meta | 零探测流量 | 非自动 | **已交付** |

---

## 参考

- [P4-OVERVIEW.md](./P4-OVERVIEW.md)、[P4-DELAY-BATCH.md](./P4-DELAY-BATCH.md)
- [REFERENCE-EXTERNAL-APPS.md](./REFERENCE-EXTERNAL-APPS.md)（subs-check）
- [P2-CHAIN-FILTER.md](./P2-CHAIN-FILTER.md)、[P2-RULES.md](./P2-RULES.md)
- [TEST-PLAN.md](./TEST-PLAN.md)、[BACKLOG-STATUS.md](./BACKLOG-STATUS.md)
- 现有出口 HTTP 模式：`internal/api/handlers.go`（`handleCheck`、`fetchViaSOCKS`）
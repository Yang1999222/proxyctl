# P4.2：流媒体解锁（手动标注 + 设计）

> **状态**：**方案 C（手动 `meta.unlock`）已实现** — store、`PUT/GET /api/nodes/{id}/unlock`、CLI `node unlock`、节点页展示/筛选/NF± 快捷标注。自动探测（方案 A）仍 **未实现**。P4.1 已交付 TCP/mihomo **delay**。借鉴 [subs-check](https://github.com/beck-8/subs-check) **流程**，不拷贝 GPL 源码。

## 目标（将来）

- 对**当前选中出口**（或指定 `node_id` + 临时 route）探测常见流媒体域名的 **解锁 / 地区 / 失败原因**。
- 结果写入节点元数据，供节点表筛选、链跳条件（P2.4 扩展）、排行权重（可选）。
- 与 `POST /api/nodes/rank`、`POST /api/nodes/delay-batch` **并列**，不替代 delay。

## 明确不做（当前）

| 项 | 原因 |
|----|------|
| 默认开启自动解锁扫描 | 流量大、机场 ToS、误报成本高 |
| 绕过出口走独立 HTTP 客户端直连流媒体 | 违反 **无 DIRECT 泄露**（R1/R4） |
| 订阅侧批量流水线（subs-check 全量） | 属「生成期检测」；proxyctl 是**本机运行时** |
| 内置 GPL/AGPL 检测脚本或第三方二进制 | 许可与供应链 |

## 安全与不变式

探测请求必须：

1. 经 **已编译 route**（`MATCH,ROUTE`）与运行中的 mihomo **mixed/socks5h** 出口。
2. 不使用 `DIRECT`、不新增泄露域名白名单（P2.2 直连列表仅用户显式配置）。
3. 控制面仍 **仅回环**；探测 API 无公网监听。
4. 探测 URL 列表 **可配置、可关闭**，默认关闭。

## 建议 API 草图（未来）

```http
POST /api/nodes/unlock-probe
Content-Type: application/json

{
  "node_ids": ["n_abc"],
  "targets": ["netflix", "youtube", "disney"],
  "concurrency": 2,
  "timeout_ms": 15000
}
```

响应（示例）：

```json
{
  "results": [{
    "node_id": "n_abc",
    "ok": true,
    "targets": {
      "netflix": { "status": "unlocked", "region": "US", "latency_ms": 820 },
      "youtube": { "status": "blocked", "detail": "geo" }
    }
  }]
}
```

实现选项（择一深入，实现前需 ADR）：

| 方案 | 优点 | 风险 |
|------|------|------|
| A. 经 mihomo 对用户配置的 probe URL `http` 请求 + 解析体/头 | 与真实出口一致 | 需维护探测端点与解析规则 |
| B. 子进程调用用户提供的 **仅本机** 探测脚本（stdin JSON） | 可插拔 | 供应链与审计 |
| C. 仅存储手工/外部导入的 `unlock_labels` | 零流量 | 非自动 |

**推荐倾向**：先 **C**（store 字段 + UI 展示），再评估 **A** 小集合内置 target。

## 已实现（方案 C）

### API

```http
GET /api/nodes/{id}/unlock
PUT /api/nodes/{id}/unlock
{ "unlock": { "netflix": { "status": "unlocked", "region": "US" } } }
```

`status`：`unlocked` | `blocked` | `unknown`（写入时自动 `source: manual`、`checked_at`）。

### CLI

```bash
proxyctl node unlock set <id> netflix=unlocked:US youtube=blocked
proxyctl node unlock get <id>
proxyctl node unlock clear <id>
```

### Store

- `Node.meta.unlock`；订阅 `UpsertSource` 刷新时 **按 node id 保留** 既有标注（`MergeNodeMetaFromPrevious`）。

### UI

- 节点页：解锁筛选 chips、卡片内标注 chip、**NF±** 循环 Netflix 状态；**不**自动探测。

与 delay 区分：延迟列仍来自 delay-batch。

## Store / UI（自动探测 · 未来）

## 测试策略（实现时）

| 层级 | 内容 |
|------|------|
| unit | target 解析、结果归一化、限流 |
| integration | mock HTTP 经本地 mixed |
| e2e | 可选；依赖 fake 探测站，不入默认 CI |
| manual | 真机场 + 文档化 target 列表 |

## 参考

- [REFERENCE-EXTERNAL-APPS.md](./REFERENCE-EXTERNAL-APPS.md) subs-check 流水线
- [P4-DELAY-BATCH.md](./P4-DELAY-BATCH.md)（已实现测速）
- [P2-CHAIN-FILTER.md](./P2-CHAIN-FILTER.md)（链跳元数据）
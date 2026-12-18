# P4.1：批量节点 delay

P4 索引：[P4-OVERVIEW.md](./P4-OVERVIEW.md)。对标 REFERENCE「扩展 `/api/check`、批量 delay」的 **节点侧** 能力；解锁见 [P4-UNLOCK-PROBE.md](./P4-UNLOCK-PROBE.md)（未实现）。

## API

```http
POST /api/nodes/delay-batch
Content-Type: application/json

{
  "node_ids": ["n_abc", "n_def"],
  "concurrency": 8
}
```

| 字段 | 说明 |
|------|------|
| `node_ids` | 1–50 个，去重；支持节点 id 或名称（与单节点 delay 一致） |
| `concurrency` | 默认 8，最大 32 |

响应 `200`：

```json
{
  "count": 2,
  "results": [
    { "node_id": "…", "name": "…", "method": "tcp", "delay_ms": 42, "ok": true },
    { "node_id": "…", "ok": false, "error": "…" }
  ]
}
```

逻辑与 `POST /api/nodes/{id}/delay` 相同：当前 **选中出口** 且核心运行时走 **mihomo** delay，其余走 **TCP 探活**。

## 与 rank 的区别

| | `POST /api/nodes/rank` | `POST /api/nodes/delay-batch` |
|--|------------------------|-------------------------------|
| 范围 | 按来源筛最多 200 节点 | 调用方指定 id 列表 ≤50 |
| 方法 | TCP 排行 | 同单节点 delay（含 mihomo 出口） |

## 桌面 UI

节点页工具栏 **「测速」**（当前筛选结果）调用 `api.nodesDelayBatch`：

- 每批最多 50 个 `node_id`（与 API 上限一致），自动分片
- 默认 `concurrency: 8`
- 结果写入节点卡片延迟列（与单节点「测速」相同展示）

实现：`ui/desktop/src/lib/delayBatch.ts`、`NodesWorkspace.tsx`。

## 验收

```bash
go test ./internal/api -run DelayBatch
npm --prefix ui/desktop run build
```

手工：筛选若干节点 → **测速** → 延迟列更新；核心运行且已选出口时，当前出口节点应显示 `mihomo` 路径（与单节点 delay 一致）。
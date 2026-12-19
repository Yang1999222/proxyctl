# P4 总览（检测与元数据）

P4 对标 REFERENCE 中「专业测速 + 检测中心」的 **本机侧** 能力，不复制 subs-check 全量订阅流水线。

| 子项 | 状态 | 文档 |
|------|------|------|
| **P4.1** 批量节点 delay | ✅ | [P4-DELAY-BATCH.md](./P4-DELAY-BATCH.md) |
| **P4.2** 流媒体解锁 | ✅ 手动标注 / ✅ A1 自动探测（默认关闭） | [P4-UNLOCK-PROBE.md](./P4-UNLOCK-PROBE.md) |

## 关系

```text
POST /api/nodes/rank        → TCP 跨订阅排行（P2.3）
POST /api/nodes/delay-batch → 指定列表 delay（P4.1）
PUT /api/nodes/{id}/unlock   → 手动 meta（P4.2 ✅）
POST /api/nodes/unlock-probe → A1 自动探测（默认关闭，仅当前选中出口）
POST /api/check             → 当前出口连通性（已有）
```

验收索引：[TEST-PLAN.md](./TEST-PLAN.md)、[BACKLOG-STATUS.md](./BACKLOG-STATUS.md)。
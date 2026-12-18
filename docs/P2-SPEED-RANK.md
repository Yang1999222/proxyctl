# P2.3：跨订阅测速排行

对标 Workbench / SublinkPro 跨订阅对比：对 **所有来源** 的节点做并行 TCP 握手测速，按延迟排序。

## API

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/nodes/rank?source=&limit=50` | 查询参数过滤来源、限制条数 |
| POST | `/api/nodes/rank` | `{ "source_id", "limit", "concurrency" }` |

响应 `results[]`：`rank`, `node_id`, `name`, `source_name`, `delay_ms`, `ok`, `method: "tcp"`。

- 默认探测并发 8，最多探测 800 节点，返回最多 200 条。
- **TCP 到节点 server:port**（与单节点 delay 在非当前出口时一致），便于跨订阅公平对比；不等于 mihomo 完整代理延迟。

## CLI

```bash
proxyctl node rank [--source s] [--limit 30]
```

## UI

节点页 **「跨订阅排行」**：尊重当前来源筛选，展示表格并回填列表中的延迟列。

## 验收

- `go test ./internal/api -run SortRank`
- 手工：多来源导入后点排行，顺序稳定、失败项不打排名号
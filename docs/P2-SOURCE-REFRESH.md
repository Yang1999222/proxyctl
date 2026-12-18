# P2.7：订阅定时刷新

对标 REFERENCE 中 SubBoost / 多订阅 **定时刷新**。

## Store

- `Source.interval`：秒，**0 = 关闭**；有效范围 300 秒 – 7 天。
- 到期依据 `updated_at` / `attempted_at` 较晚者。

## 行为

- **`proxyctl serve` 运行期间**：后台每分钟扫描到期订阅并抓取（失败写入 `source.error`，保留旧节点）。
- 仍遵守 R10/R11：经链路抓取失败 **不** 自动改直连。
- 手动：`POST /api/sources/refresh-due`；`POST /api/sources/{id}/interval` 设间隔。
- CLI：`proxyctl source add … --interval 3600`；`proxyctl source interval <name> <seconds>`（0 关闭）。

## API

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/sources` | 可选 `interval`（添加成功后写入） |
| POST | `/api/sources/{id}/interval` | `{ "interval": 3600 }` |
| POST | `/api/sources/refresh-due` | 立即刷新所有到期项 |

## 验收

- `go test ./internal/store -run Refresh`
- serve 运行 + interval=300 → 等待或调 `refresh-due`
# P1.3：症状驱动诊断预设

对标 Workbench 症状排障，用 **固定步骤链** 调用现有能力（delay、SOCKS 抓取、连接列表、静态 IP 提示）。

## API

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/diagnostics/presets` | 预设列表 |
| POST | `/api/diagnostics/presets/{id}/run` | 执行并返回 `steps` + `summary` |

## 预设

| id | 场景 |
|----|------|
| `site_unreachable` | 核心、链路、出口延迟、generate_204 |
| `ip_drift` | 静态 IP 绑定 vs ipify 出口 |
| `stale_tunnel` | 活动连接数 + `flush_connections_after_reload` 提示 |

## UI

诊断页展示本机与环境清单，并保留「症状排查」按钮与分步检查；结果只读展示，不自动改配置。复制诊断摘要继续脱敏。高级关闭时清单中的住宅跳名称隐藏。
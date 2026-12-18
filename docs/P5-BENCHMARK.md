# P5.2：跳板测速 benchmark（`/api/benchmark/relays`）

对标 Clash Workbench「测速选跳板」：**TCP 延迟排行** + **住宅槽 TCP 探活** + **当前出口带宽采样**（core 运行且已选节点时）。

## API

`POST /api/benchmark/relays`

| 字段 | 说明 |
|------|------|
| `scope` | `all`（默认）、`source`（需 `source_id`）、`per_source_3` |
| `source_id` | `scope=source` 时过滤订阅 |
| `residential_hop` | 1–3：对该槽 socks5 URI 做 TCP 握手；`res_ok` = 住宅可达 ∧ 节点直连 TCP 成功 |
| `limit` / `max_per_source` / `concurrency` | 与 `/api/nodes/rank` 同类上限 |
| `top_bandwidth_n` | 默认 `0`（关）。`1–5`：TCP 排行后对前 N 个合格跳板做 **512KiB** 带宽采样（出口仍为当前 `selected`）；core 未运行则忽略并注明原因 |

响应要点：

- `results[]`：`direct_delay_ms`、`res_ok`、`speed_mb_s`  
  - `top_bandwidth_n=0`：仅 **当前 selected 出口** 行、且 core 在跑时有值  
  - `top_bandwidth_n>0`：前 N 个跳板行（`direct_ok`；若选了住宅 hop 还需 `res_ok`），经 **跳板+出口** 临时路由采样后写回；**不**改 store 落盘，结束会 reload 恢复原先路由
- `top_bandwidth_n`、`bandwidth_sampled`、`bandwidth_reload_count`（含最终恢复路由的一次 reload）
- `residential`：`{ hop, ok, delay_ms, method, error? }`
- `bandwidth_todo`：`false` 当已对当前出口完成 512KiB 采样；`true` 时看 `bandwidth_note`（`core_not_running` / `no_selected_exit` / 采样失败原因）
- `duration_ms`：整次请求耗时

`top_bandwidth_n` 有意做 **有界** 采样：每个候选约 **1 次 compile/reload + 1 次 Cloudflare 拉流**（另加最终恢复 reload）。默认关闭；请保持 N 很小（推荐 ≤3）。全矩阵 / 子核心隔离仍属后续切片。

## 设为跳板 `POST /api/benchmark/switch-relay`

测速页「设为跳板」：将 **当前 `selected` 出口** 保持不变，把给定 `node_id` 设为 **中转跳板**（两跳 `route_hops`，清空命名链），并可切换 **住宅槽** `residential_hop`（1–3 → `residential.active_slot`）。

| 字段 | 说明 |
|------|------|
| `node_id` | 必填，跳板节点 |
| `source_id` | 可选，校验节点所属订阅 |
| `residential_hop` | 可选，同步 active slot |
| `apply` | 可选；`true` 时 compile + reload（core 在跑时） |

需已 `POST /api/select` 选定出口；否则 400。与 `POST /api/route` `{ transit_id, exit_id }` 同类 store 路径。

```bash
curl -sS -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"node_id":"NODE","residential_hop":1,"apply":false}' \
  http://127.0.0.1:8765/api/benchmark/switch-relay
```

## 本机完整性能测试（Linux）

```bash
git pull origin main
cd proxyctl

# 1) 依赖：mihomo 已在 PATH 或 PROXYCTL_CORE
export PROXYCTL_CORE="${PROXYCTL_CORE:-$HOME/.local/share/proxyctl/bin/mihomo}"

# 2) 初始化（若已 init 可跳过）
go run ./cmd/proxyctl init

# 3) 启动 core + 选一个出口（或 UI Apply/Start）
go run ./cmd/proxyctl apply
go run ./cmd/proxyctl start
# 在 UI 或 CLI 选定 selected 节点后再测带宽

# 4) 开发 HTTP 服务
go run ./cmd/proxyctl serve &
export PROXYCTL_SERVE_TOKEN="…"   # stderr 打印，或 ~/.config/proxyctl/serve.token

# 5) 跑 benchmark
bash scripts/benchmark-relays.sh

# 变量：BENCHMARK_SCOPE=source BENCHMARK_LIMIT=10 BENCHMARK_RESIDENTIAL_HOP=2 BENCHMARK_TOP_BANDWIDTH_N=3
```

无 core 时仍可测 **TCP 延迟 + 住宅探活**；`bandwidth_todo: true`, `bandwidth_note: core_not_running`。

## 测试

```bash
go test ./internal/api -run Benchmark
go test ./internal/probe -run Throughput
go test ./internal/store -run ResidentialSlotHostPort
```

## 限制

- TCP 延迟 ≠ 经 Mihomo 全链路延迟（与 P2.3 一致）。
- 带宽采样经 mixed 端口 HTTP 代理，需本机 core 与有效路由；禁止回退 DIRECT。
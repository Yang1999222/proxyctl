# P3.3：`proxyctl serve` 与 Windows 控制面

## `proxyctl serve`

```bash
go run ./cmd/proxyctl serve [--port 8765] [--api-only]
```

- 仅监听 `127.0.0.1`；`--api-only` 不挂载 `ui/desktop/dist`
- `PROXYCTL_UI_ROOT` 指向自定义静态目录
- **`/api/*` 需认证**：启动时打印 `PROXYCTL_SERVE_TOKEN=…`（亦写入 state `serve.token`）；请求带 `Authorization: Bearer <token>`，或先打开 UI 根路径拿到 HttpOnly Cookie。校验 **Host**（127.0.0.1/localhost）与 **Origin**（仅 loopback）。
- `GET /api/health`、`GET /api/platform`（OS、controller 传输类型）
- **SIGINT/SIGTERM** 时优雅关闭 HTTP（10s 超时）

开发：`serve --api-only` + `ui/desktop` 的 `npm run dev` 代理 API。

## Mihomo 控制面

| 平台 | 端点 | 编译字段 |
|------|------|----------|
| Linux / macOS | `~/.local/state/proxyctl/runtime/mihomo.sock` | `external-controller-unix` |
| Windows | `\\.\pipe\proxyctl-mihomo` | `external-controller-pipe` |

覆盖：`PROXYCTL_CONTROLLER_PIPE`（Windows）。

实现：`paths.ControllerEndpoint`、`core.NewController` + `go-winio` 拨号 pipe。

## 验收

- Linux CI：`go test ./...`（unix 编译与 e2e 不变）
- Windows 手工：见 [P3-WINDOWS-MANUAL.md](./P3-WINDOWS-MANUAL.md)（W1–W6）
# P3 Windows 真机验收手册

Linux CI 覆盖 **unix socket** 与 e2e；**named pipe** 与桌面 `serve` 需在 Windows 本机手工验收。对照 [P3-SERVE.md](./P3-SERVE.md)、[P3-TUN.md](./P3-TUN.md)、[CORE-LOCK.md](./CORE-LOCK.md)。

## 环境

- Windows 10/11 amd64
- Go 1.26+（构建 `proxyctl`）
- `mihomo.exe` 与根目录 `core.lock` 同版本（`proxyctl core verify`）
- 可选：`PROXYCTL_CONTROLLER_PIPE`、`PROXYCTL_CORE`、`PROXYCTL_HOME` / `PROXYCTL_STATE`

## 构建与初始化

```powershell
go build -o proxyctl.exe .\cmd\proxyctl
.\proxyctl.exe init
.\proxyctl.exe import file nodes.yaml
.\proxyctl.exe select <node>
.\proxyctl.exe apply
.\proxyctl.exe core verify
.\proxyctl.exe start
.\proxyctl.exe status
```

期望：`status` 报告核心运行；`%LOCALAPPDATA%` 下 state 目录权限与 Linux 文档一致（0700/0600）。

## 控制面 pipe

| # | 检查 | 期望 |
|---|------|------|
| W1 | 编译产物 `config.yaml` | 含 `external-controller-pipe: \\.\pipe\proxyctl-mihomo`，**无**对外 `external-controller` TCP |
| W2 | `proxyctl core verify` + `start` | 核心启动无 pipe 绑定错误 |
| W3 | 本机 mixed 代理 | `curl -x socks5h://user:pass@127.0.0.1:PORT https://www.gstatic.com/generate_204` → 204 |

自定义 pipe：`set PROXYCTL_CONTROLLER_PIPE=\\.\pipe\my-mihomo` 后重新 `apply` + `start`，W1 字段与 env 一致。

## `proxyctl serve` + UI

```powershell
go build -o proxyctl.exe .\cmd\proxyctl
.\proxyctl.exe serve --port 8765
```

另一终端：

```powershell
curl http://127.0.0.1:8765/api/health
curl http://127.0.0.1:8765/api/platform
```

| # | 检查 | 期望 |
|---|------|------|
| W4 | `/api/health` | `{"ok":"true"}` |
| W5 | `/api/platform` | `os` 为 `windows`，`controller_kind` 为 `pipe`（pipe 控制面时） |
| W6 | 仅回环监听 | `netstat` 见 `127.0.0.1:8765`，无 `0.0.0.0:8765` |

开发：静态 UI 可用 `serve` 不配 `--api-only`，或 `npm run dev` 代理 API（见 P3-SERVE）。

## TUN（可选）

若诊断页启用 TUN 并 `apply`：

| # | 检查 | 期望 |
|---|------|------|
| W7 | `GET /api/tun/capabilities` | 返回 Windows 能力提示（非 Linux dummy） |
| W8 | 系统代理提示 | UI 与 store 中 `system_proxy_hint` 一致 |

TUN 需管理员权限与驱动策略因环境而异，本手册只记 **配置编译成功 + API 一致**；流量验收由操作者本地确认。

## 失败时

- pipe 不可达：确认无残留 `mihomo.exe`、pidfile 与锁文件一致，见 `proxyctl stop`
- SHA 失败：对照 [CORE-LOCK.md](./CORE-LOCK.md) 重新 pin 或重装同版本 `mihomo.exe`
- 空链路：`route_hops` 非空（R4），与 Linux e2e 相同

## 自动化对照（CI）

| 能力 | Linux CI |
|------|----------|
| pipe 字段编译 | `TestApplyExternalControllerPipe` |
| pipe 路径识别 | `TestIsPipeController` |
| 默认 pipe 名 | `TestDefaultControllerPipe` |
| e2e 出口/安全 | `bash scripts/e2e-run.sh` |

手工签收表：完成 W1–W6 后在团队笔记记录日期与 `mihomo` 版本即可。
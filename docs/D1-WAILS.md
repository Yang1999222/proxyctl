# D1：Wails v2 桌面壳

目标（见 `.cursor/rules/proxyctl.mdc`）：交付 Wails 桌面版；**不监听 TCP**；`/api` 在进程内由 Wails AssetServer 挂载（替代 `proxyctl serve`）。

## 当前

- `desktop/wails.json` — Wails 工程元数据
- `desktop/frontend/dist/` — 占位静态页；正式构建将 `ui/desktop/dist` 同步到此目录
- `cmd/proxyctl-desktop/` — 入口
  - 默认 `go build ./cmd/proxyctl-desktop` 为 **stub**（提示使用 `-tags wails`）
  - `go build -tags wails ./cmd/proxyctl-desktop` 需要本机 Wails v2 工具链（Linux: webkit2gtk 等）
- **进程内 API**：`internal/desktop.AssetServerOptions` 将 `api.NewInProcessServer().Handler()` 挂为 Wails AssetServer 的 `Handler`（非 GET 与未命中静态资源的 GET）；**不** `ListenAndServe`、**不**启用 `serve` token（仅 `proxyctl serve` 开发路径保留 D0-b 认证）

Linux CI 运行 `go test ./...`，Windows CI 构建 Wails EXE 并运行核心、托盘与会话测试。托盘测试使用真实 Win32 隐藏窗口，模拟系统图标接口，不修改登录项。

## MVP 成品（桌面可运行）

- `bash scripts/sync-wails-ui.sh` — 构建并同步 `ui/desktop/dist` → `desktop/frontend/dist`
- `CombinedHandler` — `/api` 进程内 + SPA 回退（React 路由）
- Windows 托盘可用时关窗隐藏，完全退出时调用 `StopCoreBestEffort()` 尝试停止 Mihomo 子进程
- 操作说明：[proxyctl-desktop-run.md](./proxyctl-desktop-run.md)

## 打包（Linux）

- `bash scripts/build-wails-desktop.sh` → `desktop/build/bin/proxyctl`
- `desktop/wails.json` 含 `build:tags`: `wails`；无 wailsjs 绑定（`-skipbindings`）
- 详见 [proxyctl-desktop-run.md](./proxyctl-desktop-run.md)「打包安装版」

## 启动时恢复 core（可选）

- 默认 **不** 自动启动 Mihomo（`restore_core_on_launch: false`）
- `GET/PATCH /api/desktop/session`；完全退出前快照 `last_desired`，启动时 opt-in 且上次为 running 时调用与 `/api/start` 相同路径
- 见 [proxyctl-desktop-run.md](./proxyctl-desktop-run.md)

## 安装包与更新（当前）

- `bash scripts/package-wails-desktop.sh`（或 `build-wails-desktop.sh`，默认尝试 nfpm/linuxdeploy 产出 `.deb` / AppImage，视本机工具而定；`WAILS_NOPACKAGE=1` 仅裸二进制）
- 版本：`desktop/wails.json` `productVersion` 与 `desktop/update-manifest.json` `latest.version` 必须一致（CI `check-wails-build.sh` 校验）；构建时 `-ldflags` 写入 `internal/buildinfo.AppVersion`
- **更新检查（用户主动）**：`POST /api/desktop/update-check` 拉取 HTTPS 清单（默认 `desktop/update-manifest.json` 的 raw URL；可选 `PROXYCTL_UPDATE_MANIFEST_URL`）；`GET /api/desktop/app` 返回当前版本
- UI：**关于** 页「检查更新」+ 可选概览提醒（`PATCH /api/desktop/session` `update_reminders`）；**无**静默下载/安装
- 威胁模型与操作说明：[proxyctl-desktop-run.md](./proxyctl-desktop-run.md)「桌面更新」

## 本地试构建

见 [proxyctl-desktop-run.md](./proxyctl-desktop-run.md)。
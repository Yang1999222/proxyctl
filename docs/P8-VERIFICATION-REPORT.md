# proxyctl 全栈验证报告（`p8/3-stack` @ `9757412`）

> 合并说明：本报告验证的 `p8/3-stack` @ `9757412` 已经 PR #86、#87 合入 `feat/p7-isolated-browsers`（合并提交 `400e404`）。

- **测试时间**：2026-12-18 22:10–22:24 (UTC+8)
- **目标分支与提交**：`p8/3-stack`（`97574128b07e81030930c51dd679e159eb4a8e28`）
- **运行环境**：Windows (`windows/amd64`) · Go `go1.22.2` · Node.js
- **隔离边界**：所有构建产物与 E2E 数据均隔离在独立沙箱临时目录运行，通过独立 `PROXYCTL_HOME`、`PROXYCTL_STATE`、`PROXYCTL_DATA`、`PROXYCTL_CONTROLLER_PIPE` 隔离，未读写 `%APPDATA%\proxyctl` 或本机真实 Mihomo 管道。

---

## 总览摘要

| 验证维度 | 范围 / 目标 | 结果 | 关键说明 |
|---|---|---|---|
| Go 全量单测 & E2E | `go test -count=1 ./...` | ✅ 通过 (exit `0`) | 全部 17 个有测包通过（含 `internal/probe`、`internal/diag`、`internal/exitgate`、`internal/api`、`internal/fssec`、`test/e2e`） |
| Wails 桌面测试 | `go test -count=1 -tags wails ./desktop/...` | ✅ 通过 (exit `0`) | `desktop` 包构建测试通过 |
| Go 静态检查 | `go vet ./...` & `go vet -tags wails` | ✅ 通过 (exit `0`) | CLI 与桌面端零告警 |
| TypeScript & CI | `npx tsc --noEmit` & [ci.yml](../.github/workflows/ci.yml#L17-L19) | ✅ 通过 (exit `0`) | 已确认 CI 使用 `working-directory: ui/desktop` |
| 双端二进制编译 | `proxyctl.exe` & `proxyctl-desktop.exe` | ✅ 通过 (exit `0`) | Vite + Go 双端成功产出至隔离目录 |
| 隔离 API E2E | `127.0.0.1:18766` | ✅ 通过 | DACL 保护、鉴权/Origin/`POST proxy-url`、`confirm-anchor` 清熔断全过 |
| 真实浏览器 UI E2E | `http://127.0.0.1:18765` | ✅ 通过 | 5 页零 JS Console Error、50 次 `/api/*` 请求零 `4xx/5xx` 失败 |
| 安全红线核查 | [proxyctl.mdc](../.cursor/rules/proxyctl.mdc) | ✅ 合规 | 核心安全约束均有效（详见第 4 节说明与待办） |

---

## 1. 编译、静态检查与单元测试明细

| 检查项 | 执行命令 / 目录 | 结果 | 实测细节 |
|---|---|---|---|
| Go 全量测试 | `go test -count=1 ./...` | exit `0` | 全部 17 个有测包 PASS |
| Wails 桌面测试 | `go test -count=1 -tags wails ./desktop/...` | exit `0` | `desktop` 包 PASS |
| Go Vet（全量） | `go vet ./...` | exit `0` | 无告警 |
| Go Vet（Wails） | `go vet -tags wails ./desktop/... ./cmd/proxyctl-desktop/...` | exit `0` | 无告警 |
| TypeScript 检查 | `ui/desktop`: `npx tsc --noEmit` | exit `0` | 零类型报错；[ci.yml](../.github/workflows/ci.yml#L17-L19) 已配置 `working-directory: ui/desktop` |
| 前端 Vite 打包 | `ui/desktop`: `npx vite build --outDir <sandbox>/ui/desktop/dist --emptyOutDir` | exit `0` | 输出至隔离 `dist`，并拷贝 `docs/UI-CHANGELOG.md` → `dist/changelog.md` |
| CLI 二进制编译 | `go build -o <sandbox>/proxyctl.exe ./cmd/proxyctl` | exit `0` | 产物大小 `11,470,336` bytes |
| Wails 桌面编译 | `go build -trimpath -tags 'wails,desktop,production' -o <sandbox>/proxyctl-desktop.exe ./cmd/proxyctl-desktop` | exit `0` | 产物大小 `15,914,496` bytes |

---

## 2. 隔离环境 Live API E2E（`127.0.0.1:18766`）

使用沙箱编译的 `proxyctl.exe`（管道 `\\.\pipe\proxyctl-live-api-e2e`）在独立临时数据目录执行端到端实测：

1. **初始化与 NTFS DACL 保护**：
   - `proxyctl.exe init` 退出码 `0`。
   - `icacls <sandbox>\home\proxy\sources.json` 实测为受保护 DACL：仅 `<当前用户>:(F)`、`NT AUTHORITY\SYSTEM:(F)`、`BUILTIN\Administrators:(F)`；**零 `(I)` 继承条目、零 `Everyone`**。
2. **HTTP 接口安全与功能实测结果**：

| 用例 | 请求与上下文 | 预期 | 实测响应 |
|---|---|---|---|
| 根页面 Bootstrap | `GET /`（带顶层导航 `Sec-Fetch-Site: none`、`Sec-Fetch-Mode: navigate`、`Sec-Fetch-Dest: document`） | `200` + 下发 Cookie | `200`，HTML (`1189B`)，`Set-Cookie: proxyctl_serve=<redacted>; Path=/; HttpOnly; SameSite=Strict` |
| 未鉴权保护 | `GET /api/status`（无凭据） | `401` | `401` (`{"error":"unauthorized"}`) |
| Bearer 鉴权 | `GET /api/status`（Bearer token） | `200` JSON | `200` JSON (`229B`) |
| `proxy-url` 禁 GET | `GET /api/proxy-url`（已鉴权） | `405` + `no-store` | `405`，`Cache-Control: no-store` |
| `proxy-url` 合法 POST | `POST /api/proxy-url`（`Origin: http://127.0.0.1:18766`） | `200` + `no-store` | `200`，`Cache-Control: no-store` |
| 错端口 Origin 拒绝 | `POST /api/proxy-url`（`Origin: http://127.0.0.1:9999`） | `403` | `403` (`{"error":"invalid Origin"}`) |
| 回环代理入库拒收 | `POST /api/import/uri`（回环地址） | `400` | `400`（按预期拒绝） |
| 节点/链路/环境创建 | `POST /api/import/uri`（`203.0.113.10:1080`）→ `/api/chains` → `/api/profiles` (`apply: false`) | `200` + 脱敏 | `200`（环境 ID `prof_baa1f57cdc67`） |
| 熔断状态读取与脱敏 | 写入 `circuit-break.json` (`country_drift`) 后 `GET /api/profiles` | `circuit_break.active == true` | `200`，`circuit_break.active == true`，节点密码脱敏为 `***` |
| 熔断环境禁止启动 | `POST /api/profiles/prof_baa1f57cdc67/launch`（核心未运行场景） | 拒绝启动 | `400`（[profiles.go](../internal/api/profiles.go#L449-L466) 先检查核心存活返回 `核心未运行，拒绝启动隔离浏览器`） |
| 确认锚点解除熔断 | `POST /api/profiles/prof_baa1f57cdc67/confirm-anchor` (`{"anchor":{"ip":"203.0.113.77","country_code":"US"}}`) | `200` + 清除熔断 | `200`，锚点更新为 `203.0.113.77`；复查 `GET /api/profiles` 已无 `circuit_break`，磁盘 `circuit-break.json` 已清理，响应无明文密码 |

---

## 3. 真实浏览器 WebUI 实测（`http://127.0.0.1:18765`）

向隔离沙箱服务（管道 `\\.\pipe\proxyctl-live-ui-e2e`）预置 `US-Main-Chain`（`ch_6d8bff33e03a`）及两个隔离环境：正常环境 `Work-Clean-US`（`prof_ecf8fafff7c8`）与模拟触发国家漂移熔断的 `Tripped-Account-JP`（`prof_b7c23fe0fe57`，`country_drift` / `JP · Tokyo`），随后由浏览器实操验证（访问源严格为 `http://127.0.0.1:18765`，无任何被阻断或跨源请求）。

- **JS Console Errors**：**0 条**
- **`/api/*` 失败率**：50 次 API 请求中 **0 个 `4xx` / `5xx` 失败**（页面轮询与导航切换时有 4 条浏览器取消导致的 `status: 0`，均不影响业务，所有主请求与 `confirm-anchor` 均返回 `200 OK`）。

| 页面 / 路由 | 实测交互与 UI 验证结果 |
|---|---|
| **概览**（`/` → `/overview`） | `200 OK` 正常渲染「概览」「系统状态」「当前代理」「订阅」「安全基线」与核心检查提示，无空白/报错 |
| **环境（确认前）**（`/profiles`） | 两个预置环境均正常渲染；`Tripped-Account-JP` 显示红色熔断卡片（`出口熔断 · 监听器 REJECT`、`国家漂移 · observed exit JP drifted from US anchor`、`桥接已锁定（503）`），**禁用了 `启动` 按钮**，显示 `确认出口锚点` 按钮（脱敏未展示原始观测 IP） |
| **确认出口锚点交互**（`/profiles`） | 点击 `确认出口锚点` 弹出确认框（`解除「Tripped-Account-JP」的出口熔断？`）；提交 `确认并解除熔断` 后触发 `POST /api/profiles/prof_b7c23fe0fe57/confirm-anchor`（`200 OK`），页面提示「已解除「Tripped-Account-JP」的出口熔断并解锁桥接」，熔断告警消失且恢复 `启动` 按钮 |
| **诊断**（`/diagnostics`） | 正常渲染极速刷新、症状排查预设、IP 变化规则、直连域名白名单、TUN / 系统代理与加密 DNS 板块 |
| **节点**（`/nodes`） | 正常渲染内置代理、导入候选、连接方式配置及 `smoke-src` socks5 节点列表 |
| **来源**（`/sources`） | 正常渲染 `smoke-src · file · 1 个节点 · 经链路`、订阅表单与链接粘贴表单 |

---

## 4. 安全红线核查（对照 [proxyctl.mdc](../.cursor/rules/proxyctl.mdc)）

| 红线约束 | 状态 | 实测 / 源码依据 |
|---|---|---|
| Mihomo 仅监听 `127.0.0.1` + 强制认证 | ✅ 合规 | 编译配置绑定 `127.0.0.1` 且开启认证 |
| 兜底规则只能 `MATCH,REJECT`，绝不 `DIRECT` | ✅ 合规 | 编译测试及隔离环境逻辑均保持 `REJECT`，无 `DIRECT` 兜底 |
| 控制面走 pipe / unix sock，无 TCP 暴露 | ✅ 合规 | 运行期与配置保持命名管道 / unix sock |
| Wails 桌面端不开放控制面 TCP | ✅ 合规 | 通过 `AssetServer` 进程内派发，不开启控制面 TCP |
| `/api/proxy-url` 仅 `POST` 且 `no-store`，响应脱敏 | ✅ 合规 | 实测 `GET` → `405 no-store`、`POST` → `200 no-store`，`/api/profiles` 密码脱敏为 `***` |
| Windows NTFS DACL 与浏览器目录边界 | ✅ 合规 | `sources.json` 验证 Protected DACL 无继承、`S-1-15-3-*` 能力 SID 收窄与 `S-1-15-2-1` 拒绝均已合入 |
| 禁止 `metacubex` 依赖 | ✅ 合规 | 无直接或间接引入 |

---

## 5. 待收尾项与测试范围边界

1. **P8.3a / P8.3c 尚无 HTTP 路由**：`internal/probe/negative.go`（5 项负向探测）和 `internal/diag/report.go`（脱敏 Markdown 审计报告）虽已通过 `go test` 单元测试，但在 [handlers.go](../internal/api/handlers.go) 中尚未挂载 HTTP 端点，UI 侧对应入口仍处于预留状态（`后续接入`）。
2. **本次未覆盖的场景**：
   - 未拉起真实 `mihomo.exe` 核心进程接入真实上游节点，因此未实测浏览器经过完整代理链路触发真实出口 IP 漂移的闭环；
   - 本机无 `gcc`，未运行 `go test -race`（该项需依赖 Linux CI 跑通）。

### 附：隔离沙箱本地复现命令（PowerShell）

可在本地独立临时目录拉起服务，不触碰真实配置（按需调整端口）：

```powershell
$sb = Join-Path $env:TEMP 'proxyctl-sandbox'
New-Item -ItemType Directory -Force -Path "$sb\home","$sb\state","$sb\data" | Out-Null
$env:PROXYCTL_HOME = "$sb\home"
$env:PROXYCTL_STATE = "$sb\state"
$env:PROXYCTL_DATA = "$sb\data"
$env:PROXYCTL_CONTROLLER_PIPE = '\\.\pipe\proxyctl-sandbox'
go run ./cmd/proxyctl init
go run ./cmd/proxyctl serve --port 18765
```

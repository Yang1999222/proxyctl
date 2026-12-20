# proxyctl 功能 backlog 状态

对照 [REFERENCE-EXTERNAL-APPS.md](./REFERENCE-EXTERNAL-APPS.md) 与 [PLAN.md](./PLAN.md)（2026-12-11）。

## 阶段总览

| 阶段 | 状态 | 说明 |
|------|------|------|
| P0 | ✅ | 见 [P0-STATUS.md](./P0-STATUS.md)、e2e |
| P1.1–P1.5 | ✅ | 命名链、连接、诊断预设、socks5h、relay 组 + UI |
| P2（P2.1–P2.10） | ✅ | 见 [P2-OVERVIEW.md](./P2-OVERVIEW.md)（URI 白名单已满） |
| P3.1–P3.4 | ✅ | 含 [P3-WINDOWS-MANUAL.md](./P3-WINDOWS-MANUAL.md) |
| P4.1 | ✅ | 批量 delay — [P4-OVERVIEW.md](./P4-OVERVIEW.md) |
| P4.2 | ✅ | 解锁手动标注 + A1 自动探测（默认关闭，仅当前选中出口，经本机认证代理）— [P4-UNLOCK-PROBE.md](./P4-UNLOCK-PROBE.md)；A2 任意节点临时路由未做 |
| P7（P7.1–P7.4） | 🚧 | 多账号隔离浏览器配置与出口 Fail-Closed 门禁（`feat/p7-isolated-browsers` 已实现，待 Go CI 与真机验收） |
| P7.5（P7.5.0a–P7.5.6） | ✅（已合入 `feat/p7-isolated-browsers` 并 push） | 基线修绿、Windows DACL、安全收口、浏览器启动加固（8 PR + 0b/3b） |
| P8（P8.0–P8.3） | ✅/🚧（已合入 `feat/p7-isolated-browsers`，PR #74–#87；待真机验收与合入 main） | 持续出口守卫、漂移熔断、休眠唤醒联动、主动负向探测与审计报告；设计见 `docs/P8-DESIGN.md`（已拍板）；全栈验证见 [P8-VERIFICATION-REPORT.md](./P8-VERIFICATION-REPORT.md)；P8.3e（HTTP 接口 + UI 入口）已完成（#3） |
| P9 AI 账号中心 | ✅ 已确认（2026-12-20）；P9.1–P9.4 已合入，P9.5 已实现待合并 | 账号绑定既有「环境」、启动时网络/出口预检 Fail-Closed；不托管登录令牌。见下方 P9 表 |

## Windows 桌面

| 阶段 | 状态 | 范围 |
|------|------|------|
| P6 / P6.1 | 已合并 | Windows EXE 构建、核心身份核验与进程回归测试（#67、#68） |
| P6.2 | 已实现，待交互验收 | 关闭到托盘、恢复窗口、完整退出、可选登录自启、沿用会话恢复、异常退出提醒 |
| P6.3 | 已实现，待真机验收 | Windows 当前用户安装向导、快捷方式、首次初始化、可选安装已校验的核心、卸载与数据保留 |
| P6.3a（Inno 安装包） | ✅ | `desktop/windows/setup.iss` 当前用户安装（`PrivilegesRequired=lowest`）、开始菜单与可选桌面快捷方式、可选 SHA-256 校验核心下载、`scripts/test-installer.ps1` + CI |
| P6.3b（首次 store） | ✅ | Wails 启动时自动 `init`（`DesktopLaunchHooks` / `EnsureStoreOnDesktopLaunch`）；概览仍保留手动「创建配置」兜底；`TestEnsureStoreOnDesktopLaunch` |
| P6.3c（免安装快捷方式 / 卸载手册） | ✅（待真机按手册点验） | 免安装 zip：概览/关于页可为当前用户添加开始菜单快捷方式（无需管理员；目标固定为当前程序；同名且指向其他路径时拒绝覆盖/删除；API 不回本地路径）。卸载与数据保留手册：[P6.3-WINDOWS-UNINSTALL.md](./P6.3-WINDOWS-UNINSTALL.md)。PATH 核心回退仍待产品决定（见 Deferred） |

## 多账号隔离浏览器（P7）

| 阶段 | 状态 | 范围 |
|------|------|------|
| P7.1 | 已实现，待 Go CI / 真机验收 | 独立浏览器配置（`BrowserProfile` / `ExitPolicy` / `FingerprintSpec`）持久化、凭据脱敏与 mihomo 多 `listeners`（仅 `127.0.0.1`、强制认证、按配置隔离代理链、无链/失败仅 `REJECT` 绝不回退 `DIRECT`）编译 |
| P7.2 | 已实现，待 Go CI / 真机验收 | 出口 Fail-Closed 门禁（`exitgate`）：严格经对应配置认证代理探测真实出口 IP、国家代码与延迟；策略启用且探测失败或出口不匹配时拒绝启动 |
| P7.3 | 已实现，待 Go CI / 真机验收 | 隔离浏览器启动与 `/api/profiles` 接口：独立 `--user-data-dir`、DNS/WebRTC 防泄漏加固、随浏览器进程生命周期销毁的本地认证桥接与 Windows Job Object 校验 |
| P7.4 | 已实现，待真机联调（Vite 构建通过） | 桌面端多账号浏览器配置管理页面（配置增删改、代理链绑定、出口门禁策略、预检与运行状态启停/重置） |

## P7.5 安全收口与启动加固（8 个独立 PR）

| 阶段 | 状态 | 分支 / 提交 | 范围 |
|---|---|---|---|
| P7.5.0a（PR S） | ✅（已本地合并） | `p7.5/0a-windows-acl` (`c4faaf1`) | Windows 数据目录及含凭据文件（`sources.json`、`config.yaml`、`serve.token`、`desktop-session.json`、`core.pid`、浏览器配置目录等）显式设置 NTFS Protected DACL（`golang.org/x/sys/windows`，仅限当前用户、`SYSTEM`、`Administrators`，消除继承权限暴露风险；排在 PR T 之前） |
| P7.5.0（PR T） | ✅（已本地合并） | `p7.5/0-windows-tests`（`5d39ce2`） | 修复 Windows 下既有测试失败（`desktop_update_test` 多平台、`DIRECT` mihomo 名脱敏、store ACL） |
| P7.5.1（PR 1） | ✅（已本地合并） | `p7.5/1-wails-shutdown` (`b99f352`) | 保留 `*api.Server` 句柄，在 `WailsApp.Shutdown` 停止核心前先以并发 5s 上限调用 `srv.Shutdown()` 清理受管浏览器与本地认证桥接 |
| P7.5.2（PR 2） | ✅（已本地合并） | `p7.5/2-updatecheck-blockedhost`（`8d86c0f`） | `BlockedManifestHost` 主机变体 + 重定向 HTTPS；注入 `http.Client` 经 `wrapManifestHTTPClient` 同款 `CheckRedirect`；DNS 重绑定记入 Deferred |
| P7.5.0b（PR lock） | ✅（已本地合并） | `p7.5/0b-lock-private-acl` (`25ea248`) | `OpenPrivateFile`：`AcquireLock` 创建 `store.lock` 时即带受保护 DACL，与 `sources.json` 同标准 |
| P7.5.3（PR 2b） | ⏭️ Deferred | — | 无进程内下载更新包；「下载后校验 SHA256」无落点。更新 UI 展示 SHA256 属可选体验增强，留作日后单独立项时再确认 |
| P7.5.4（PR 3） | ✅（已本地合并） | `p7.5/4-serve-origin-port` + `p7.5/4b`（`a5f8d3c`） | Origin 端口取自监听器；bootstrap cookie：`same-origin` 或 top-level `Sec-Fetch-Site: none` + navigate/document |
| P7.5.5（PR 4） | ✅（已本地合并） | `p7.5/5-proxy-url-post`（`2188b85`） | `/api/proxy-url` 与 profile 同款改为 `POST`（GET 405 + `Cache-Control: no-store`）；概览/连接页取消轮询拉凭据 |
| P7.5.6（PR 5） | ✅（已本地合并） | `p7.5/6-browser-launch-hardening` | 启动参数：`host-resolver`、`proxy-bypass-list=<-loopback>`、`disable-quic`、`accept-lang` + Preferences `intl.accept_languages` |

### P7.5 安全待办与红线说明

- `assertConfigNoDirectLeak` 目前对整段编译 YAML 做子串匹配，节点密码、主机名、SNI 中含 `DIRECT` 也会误报（只会导致编译失败、不会造成直连泄漏）；是否改为结构化检查待拍板，属于红线守卫改动，须经明确批准后方可实施。

## P8 持续出口守卫与负向探测

| 阶段 | 状态 | 范围 |
|---|---|---|
| P8.0 | ✅（#74） | CI：Windows / Linux 矩阵跑全量 `go test` 与 `go vet`；后续追加桌面端 `tsc --noEmit` 守卫（#86） |
| P8.1 | ✅（#76–#79） | 持续出口守卫存储与编译器：CN IPv4/IPv6 离线一票否决（全局配置生效）、多级 `AnchorMode`、支持地区清单（仅 AI 预设环境默认或显式启用时生效）、48h 历史与重置防碰撞、`CircuitBreakState` 独立保留与熔断编译 `REJECT` |
| P8.1a | ✅（#76） | CN 一票否决纯函数 + APNIC 内置 IPv4/IPv6 数据 + `scripts/gen-cn-cidrs.go`（P8.2a 起在 `Evaluate` 中生效） |
| P8.1b | ✅（#77） | ExitPolicy / AnchorMode / Anchor / MonitorInterval 存储与旧 JSON 迁移 |
| P8.1c | ✅（#78） | CircuitBreak 侧车 + compile REJECT；PUT 不能清除；重启保留 |
| P8.1d | ✅（#79） | 48h IP 历史（盐化 HMAC）+ 碰撞检测；reset 快照不清历史 |
| P8.2a | ✅（#80） | Supervisor 周期探测/漂移判定（注入 clock+prober）；失败不解锁；漂移当拍合闸；`Evaluate` 内 CN 一票否决 |
| P8 修复：region/city 探针 | ✅（#5） | 探针按 §1.1 改为多源一致：主探针 Cloudflare `cdn-cgi/trace`（`ip=`/`loc=`）+ 交叉核对 `api.country.is`，两者出口 IP 或国家不一致 → unknown（不算漂移），不再顺序回退；**仅** `region`/`city` 锚定模式额外请求 `ipinfo.io/json` 取 `region`/`city`，其 IP/国家须与主探针一致，缺所需字段 → unknown（§4）；移除默认 `ifconfig.co`。固定 UA `proxyctl-exit-probe/<版本>`（§1.5）；所有请求只经该配置 127.0.0.1 认证代理（显式 `Proxy`，忽略环境代理），64 KiB 响应上限 + 整体超时。连续两次 region/city 不一致才漂移（§3）沿用既有 `EvaluateSupervisorTick`。双栈（§1.2，2026-12-19 拍板）：各源返回不同地址族时只比国家，一致即通过（`EgressIP` 取主探针），同族 IP 不一致仍 unknown；`static` 锚不放宽；`bound_ipv4` 无任何 IPv4 → unknown；CN CIDR 否决覆盖所有报告的 IP |
| P8.2b | ✅（#81） | `Bridge.Lock/Unlock`（锁定返回 503）、熔断切断隧道、Bridge 转发前拒绝 localhost / 回环目标（含 IPv6） |
| P8.2c | ✅（#83） | 挂起时 `LockAll`，唤醒后防抖重验 |
| P8.2 | ✅（#80–#83） | 连续监督器与休眠唤醒联动：`Supervisor` 周期漂移探测、`CloseConnectionsByChainPrefix`、`Bridge.Lock/Unlock`（默认 `CloseBrowserOnBreak=false` 仅锁桥接返回 503，硬前提：① WebRTC UDP 已关、② 本地 DNS 已禁、③ 无绕过代理列表）、`WM_POWERBROADCAST` 挂起自锁与唤醒重验 |
| P8.2 wiring | ✅（#6） | 修复：周期 `Supervisor` 此前未在生产启动。现由 `api.Server` 持有唯一实例，`serve` 与 Wails 桌面启动时 `StartExitSupervisor`，`Shutdown` 有界停止（5s）；唤醒重验复用同一实例。**监督范围**：出口策略启用、`monitor_interval_sec != -1`、隔离浏览器运行中、且无活动熔断的环境（每 10s + 启动/停止/更新/删除/confirm-anchor 时对账）；熔断后移出周期监督，confirm-anchor 后重新纳入并清零连续计数。核心未运行 → 探针记 unknown（`chain_dropped`），连续 3 次熔断，绝不解锁。唤醒只重验运行中浏览器；未启用出口策略的运行中环境仅解除挂起锁。熔断时先锁桥接再落盘+编译 REJECT。`region`/`city` 锚定模式的 ipinfo 探测见上方 region/city 探针（#5） |
| P8 修复：支持地区 / 报告脱敏 | ✅（#7） | 真机验收发现：`require_supported_area` 此前只存储未执行，现于共享 `Evaluate` 内生效（Preflight / Launch / Supervisor 均经此路径）：国家不在 `internal/exitgate/regions.go` 静态表 → `unsupported_region` 阻断（非漂移）；开启时国家未知 → fail-closed 拒绝，Supervisor 按 unknown 计数；CN CIDR 仍先否决。支持表来源于 Anthropic 官方页面（政策生效 2026-11-12，抓取 2026-12-19，185 项 + 属地表，见 `P8-DESIGN.md` §2.2）；乌克兰被占地区排除（2026-12-19 拍板）：开启时出口为 UA 则任何锚定模式都经该配置代理请求 ipinfo 取 `region`（交叉核对同双栈规则），被占地区 → `unsupported_region`，缺 `region` → unknown，Preflight / Launch / Supervisor 共用此路径；非 UA 或未开启时不请求 ipinfo。审计报告 IP 掩码改为幂等（不再出现 `/24/24`），并补齐正文 IPv6 掩码。AI 预设默认开启见下一行 |
| P8 AI 预设默认支持地区校验 | ✅（#24） | 2026-12-19 拍板：新建环境可选 `preset: "ai"`（创建时固定，之后 PUT 不可更改；未知值 400），后端 `CreateProfile` 在请求未给出 `require_supported_area` 时将其设为 `true`（不依赖 UI），出口不在支持地区或国家/地区无法判定 → Preflight / Launch 拒绝、Supervisor 熔断，与 #7 同一路径；探针仍只在 UA 时请求 ipinfo，未新增外部请求。AI 预设且校验开启时不得关闭出口策略（400）。**不迁移已有环境**：此前创建的环境没有 `preset` 字段，保留其已存储的 `require_supported_area`（未设置即关闭）。可按环境显式关闭（请求中 `require_supported_area: false`，UI 复选框 + 琥珀色警告），关闭后持久保存；PUT 省略该字段时保留原值，不会被静默关闭或重新开启。环境编辑弹窗保留表单未展示的出口字段（锚点、监督间隔等），不再在保存时清空 |
| P8.3a | ✅（#86/#87） | 5 项负向泄漏探测（`internal/probe/negative.go`），三态结果 |
| P8.3b | ✅（#86/#87） | 隔离浏览器首次启动打开 `proxyctl.invalid` 一次性自检页 |
| P8.3c | ✅（#86/#87） | 本地脱敏 Markdown 审计报告（`internal/diag/report.go`） |
| P8.3d | ✅（#86/#87） | `ProfilesPage` 拆分为 `profiles/` 组件 |
| P8 confirm-anchor | ✅（#86/#87） | `POST /api/profiles/{id}/confirm-anchor` 清除熔断并解锁桥接 + 环境页「确认出口锚点」UI |
| P8.3e | ✅（#3） | 负向探测与审计报告 HTTP 接口 + UI 入口：`/api` 下仅 `POST` 的端点（如运行负向探测、生成脱敏 Markdown 审计报告），响应不含明文凭据或完整 IP；UI 入口替换现有「后续接入」占位；审计报告接入本次浏览器运行的页面自检（时区/语言实测 vs 期望，停止即清除）；「下载 .md」在桌面版走 Wails 原生保存对话框，`serve` 下走浏览器下载 |
| P8.3 | ✅（P8.3a–d 已合入；P8.3e #3） | 主动负向探测与审计报告：IPv6 直连、UDP/53 DNS、STUN、代理鉴权失效、非回环暴露 5 项三态探测，Windows `TZ`/页面时区实测校验，**受管环境自检**：`Fingerprint.Lang` / `accept-lang` 与 `ExitPolicy` 出口国家一致性；Markdown 本地脱敏审计报告，`ProfilesPage` 模块拆解与 100% CI 守卫 |
| P8 真实节点验收 | ✅ 全自动通过（2026-12-19 复跑，节点 A=US / B=JP / 不支持地区=HK：72 PASS / 0 FAIL / 0 MANUAL / 1 SKIP；浏览器内出口/熔断后加载失败经 CDP 自动校验；仅 S4 CN 否决缺大陆出口节点记 SKIP，见 [P8-REAL-NODE-ACCEPTANCE.md §8](./P8-REAL-NODE-ACCEPTANCE.md#8-真实节点验收结果)） | 首轮发现脚本问题（非出口守卫缺陷）：S5 先停止浏览器导致无环境可监督，已改为保留 S3 浏览器。[`scripts/p8-real-node-acceptance.ps1`](../scripts/p8-real-node-acceptance.ps1) + [P8-REAL-NODE-ACCEPTANCE.md](./P8-REAL-NODE-ACCEPTANCE.md)：隔离沙箱内跑漂移→熔断→`confirm-anchor`、CN 否决、连续 unknown 熔断、负向探测与审计报告；`-SelfTest` 已跑通管线；其发现的两个问题已修复：周期 `Supervisor` 已在 serve/桌面启动（#6），`require_supported_area` 已在 Preflight / Launch / Supervisor 生效（#7）。`-SelfTest` 下 `S5.unknown_streak_break` 记 SKIP（监督范围只含运行中的隔离浏览器，而 SelfTest 的启动因 unknown 被 fail-closed 拒绝，无浏览器可监督），自检期望 0 FAIL；真实节点运行中该项未熔断仍记 FAIL，S2/S5 闭环需真实节点验证 |

## P9 AI 账号中心（2026-12-20 已确认）

产品行为：管理本地账号标识、绑定既有隔离「环境」，选择打开方式。点击「启动」自动执行网络与出口预检，异常时阻断；预检只代表网络路径，请在对应应用内确认登录账号。核心不读取、不托管官方登录令牌。API 不含明文凭据；显式「复制代理地址」仍是唯一明文路径。不引入 DIRECT、TCP external-controller。住宅槽 / TUN 仍在高级开关后且默认关闭。侧栏保留现有 12 页结构，仅增加「AI 账号」。

| 阶段 | 状态 | 范围 |
|---|---|---|
| P9.0 登记 | ✅ 已确认 | 写入本表；对照 Stitch `p9_*`，不照搬违反红线或改写 12 页侧栏的稿面噪音 |
| P9.1 首个纵向切片 | ✅ 已实现，待 CI / 合并 | 本地 AI 账号 CRUD、绑定/解绑既有环境、独立浏览器启动/停止/预检；启动强制走绑定环境的认证代理做网络与出口预检（Fail-Closed，不因出口策略关闭而跳过）；Claude Desktop / Claude Code 仅展示为待验证/待适配，拒绝启动；拒绝密码/令牌字段；反向测试覆盖脱敏、未绑定、预检失败、不支持的启动方式。侧栏在「环境」后增加「AI 账号」 |
| P9.2 账号详情与新建向导 | ✅ 已实现，待 CI / 合并 | 分步选择平台 / 资料 / 绑定环境 / 启动方式；详情抽屉展示登录状态「请在客户端内确认」、绑定链路、出口预检与启动方式；启动拦截展示分步结果；列表有「全部状态」筛选。不收集密码、令牌、邮箱；不返回本地环境路径；Claude Desktop / Claude Code 仍拒绝启动 |
| P9.3 客户端管理 | ✅ 已实现，待 CI / 合并 | 在 AI 账号页内扫描本机 Claude Desktop / Claude Code / 独立浏览器；不展示本地路径，不收集邮箱、密码或令牌；独立代理与会话隔离验证通过前不得按账号启动这些客户端 |
| P9.4 凭据保管说明 | ✅ 已实现，待 CI / 合并 | 仅在 AI 账号页只读说明登录态由官方客户端或独立浏览器数据目录保管；不展示本地路径；不保存密码、令牌或邮箱；不新增一级侧栏 |
| P9.5 工作台与运行记录 | ✅ 已实现，待 CI / 合并 | 页内工作台汇总（账号/环境/需处理/常用账号/最近事件）与本地预检、拦截、启动记录（脱敏）；不新增一级侧栏 |
| P9.6 可选登录邮箱 | 📋 未做 | 仅本地识别与脱敏展示；不作为登录凭据 |

## 桌面前端依赖与类型检查（待办）

| 事项 | 状态 | 范围 |
|---|---|---|
| vite 6 → 8 升级 | ✅ | `ui/desktop`：`vite` ^8、`@vitejs/plugin-react` ^6（`npm ci` / `npm run typecheck` / `vite build`）；Dependabot #14 可关闭或由其 PR 仅作对齐 |
| 补充 `@types/node` | ✅ | `ui/desktop` 添加 `@types/node`（^20，对齐 CI 的 Node 20）开发依赖，`tsconfig.node.json`（`vite.config.ts`）已能通过类型检查；`npm run typecheck` 同时检查应用与 vite 配置，已接入 CI |

## API 凭据脱敏（待办）

| 事项 | 状态 | 范围 |
|---|---|---|
| 节点用户名在 API 响应中脱敏 | ✅ | `store.RedactNode` 掩码节点 `config.username`；`GET /api/status`、`/api/sources`、`/api/nodes` 经既有 redact 路径不再泄漏；显式 `POST /api/proxy-url` / `POST /api/profiles/{id}/proxy-url` 仍为唯一返回明文凭据的路径 |
| 本机/环境代理用户名不在 API 与界面展示 | ✅ | `GET /api/status`、`POST /api/init`、环境公开视图与 `GET /api/connections` 不返回代理用户名或密码；连接页/环境页/审计抽屉不再渲染用户名；反向测试覆盖 status/profile/connections 载荷与 UI 源码；显式复制代理地址行为不变 |
| 添加订阅/代理链接时默认隐藏 | ✅ | 来源页订阅 URL、代理链接、编辑订阅链接与住宅槽 URI 输入默认按密码框隐藏，可点「显示」核对；编辑时不回填原链接，留空则保留；`GET /api/sources` 与导入响应不再返回订阅 URL；抓取失败信息不回显完整链接 |

## 暂缓（Deferred，不进主线）

- 更新清单/manifest 请求的 DNS 重绑定防护（公网域名解析到 loopback 时需在 `net.Dialer.Control` 钩子里拒绝实际连接 IP）；`updatecheck` 当前仅做 URL 主机名字符串检查（P7.5.2 已记录，未实施）
- 更新提示页内嵌 SHA256 + 官方下载链 + `Get-FileHash` 指引（`manual_install_only` 下属可选 UX，P7.5.3 标 Deferred）
- 按配置可选的零网络权限本地 MV3 扩展（Chrome 137+ 品牌版限制 `--load-extension`，先以 CLI 参数 + `Preferences` 为主，后续仅作单配置可选项）
- 非受管浏览器进程检测（进程扫描侵入性强且易误报；未来若做仅提示不阻断）
- 单文件 PNG/JPEG/PDF 元数据按需清洗（偏离代理与隔离核心定位，需对照 [PRODUCT-IDENTITY.md](./PRODUCT-IDENTITY.md) 评估后再定）
- ~~**P8 候选**：`browserlaunch.Bridge` 在转发前拒绝目标为 localhost / 回环 IP（含 IPv6）的请求~~ — ✅ 已在 P8.2b（#81）完成
- ~~**P7.5 收尾 / P8.0 前**：`ResolveBinary` 回退到 PATH 且 sha256 与 `core.lock` 不符时，错误信息应提示正确安装路径（Windows：`%LocalAppData%\proxyctl\data\bin\mihomo.exe` 或安装目录 `{proxyctl.exe}\core\mihomo.exe`）及锁定版本~~ — ✅ 已完成：不符时报告来源、锁定版本、各平台正确安装位置与修复命令（[CORE-LOCK.md](./CORE-LOCK.md#排障核心与-corelock-不符)）
- **Windows 是否取消 PATH 回退** — 待产品决定（查找顺序与回退行为未改）

## 文档索引

- 测试计划（unit / e2e / manual）：[TEST-PLAN.md](./TEST-PLAN.md)
- Windows 卸载与数据保留：[P6.3-WINDOWS-UNINSTALL.md](./P6.3-WINDOWS-UNINSTALL.md)
- 外部对照矩阵：[REFERENCE-EXTERNAL-APPS.md](./REFERENCE-EXTERNAL-APPS.md)
- P8 全栈验证报告：[P8-VERIFICATION-REPORT.md](./P8-VERIFICATION-REPORT.md)
- 桌面 UI：[UI-STITCH.md](./UI-STITCH.md)、[UI-DARK-CAGE.md](./UI-DARK-CAGE.md)、[UI-CHANGELOG.md](./UI-CHANGELOG.md)

## 最新 Stitch 前端（2026-12-20 用户确认）

| 事项 | 状态 | 范围 |
|---|---|---|
| A1 概览对齐终稿 | ✅ 已实现，待合并 | 分开显示实际运行链路与已选目标节点；待应用横幅与立即应用；SOCKS5 / HTTP 脱敏地址；5 步文案贴近稿；保留 Windows 首次设置。不做 P10-01 仪表盘。明文只走显式复制。 |
| 工作台首页（2026-12-21） | 🚧 已实现，待合并 | 首页改为工作台布局。保留启动 / 停止 / 检查 / 初始化、脱敏代理地址、显式「复制代理地址」和安全基线。高级关闭时不显示住宅落地或住宅名。不使用示例账号。 |

## 来源编辑（2026-12-20 用户确认）

| 事项 | 状态 | 范围 |
|---|---|---|
| 已导入来源可编辑 | ✅ 已实现，待合并 | 来源页可改已导入订阅的名称、URL 与抓取方式；文件/粘贴来源可改名称。改 URL 或抓取方式后重新抓取；失败保留上次节点与原链接，且不回退直连。`PUT /api/sources/{id}` |
| 来源页全部刷新与跳过明细 | ✅ 已实现，待合并 | 「全部刷新」、失败行「重试」、展开重复/参数/原因；订阅 URL 默认隐藏；抓取失败不改直连。`POST /api/sources/refresh-all` |

## 可选后续（未列入矩阵）

- URI → compiler 联调单测（vmess/vless）— ✅ `compiler/import_uri_compile_test.go`、见 [TEST-PLAN.md](./TEST-PLAN.md)
- Stitch MCP 暗色五屏 + Obsidian token 同步 — ✅ `stitch/dark/`、`obsidian-proxy-dark.tokens.json`、`scripts/check-stitch-tokens.sh`
- Windows TUN / pipe 真机验收手册 — ✅ [P3-WINDOWS-MANUAL.md](./P3-WINDOWS-MANUAL.md)
- 应用正式名称 — 📋 [PRODUCT-IDENTITY.md](./PRODUCT-IDENTITY.md)（CLI 暂用 proxyctl）
- mihomo 版本策略（`core.lock`）— ✅ [CORE-LOCK.md](./CORE-LOCK.md)、`proxyctl core lock`、`scripts/pin-mihomo-core-lock.sh`
- 批量 delay — ✅ API + 节点页「测速」走 `delay-batch`
- P4.2 自动解锁探测 A1 — ✅ 默认关闭；`POST /api/nodes/unlock-probe` 仅当前选中出口，经 `127.0.0.1` 认证 socks5h；A2 未做
# 本地运行 proxyctl 桌面版（Windows 与 Linux）

面向开发者与本机开发：Wails 壳 + Notion 风格 `ui/desktop`，**进程内 `/api`**（不经 loopback HTTP）。

## 依赖

- Go 1.26+
- Node.js 20+（构建 UI）
- Linux 桌面库（Wails）：`sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev`（发行版包名可能略有不同）

## Windows 桌面版

1. 解压 `proxyctl-Setup-x64.zip`，运行 `proxyctl-Setup-x64.exe`。这是未签名测试版，安装到当前用户。升级前请从托盘完全退出。
2. 选择安装目录和桌面快捷方式。首次安装建议勾选下载 Mihomo。安装程序会从 GitHub 下载核心并分别校验压缩包和 EXE。也可取消勾选，先离线安装桌面程序。
3. 首次启动会自动创建本地配置（分配端口与凭据）；若安全校验或初始化失败，可在概览页手动点击「创建配置」。已有配置不会覆盖。前往来源页导入节点，选择线路，应用配置，再启动核心。
4. 如需补装核心，从托盘完全退出，再运行安装程序并勾选下载。若校验仍失败，请核对自定义环境变量 `PROXYCTL_CORE` 和 `PROXYCTL_CORE_LOCK`。

卸载默认保留数据。选择删除时仅尝试清理默认目录中的 sources.json、桌面偏好、运行配置及其备份和核心日志。自定义目录及其他文件不受影响。交互卸载、静默卸载与免安装包的数据保留步骤见 [P6.3-WINDOWS-UNINSTALL.md](./P6.3-WINDOWS-UNINSTALL.md)。

从源码构建时，在仓库根目录依次使用 PowerShell 7 运行 `./scripts/build-windows.ps1` 与 `./scripts/package-windows.ps1`，打包使用 Inno Setup 6.7.1。安装程序位于 `desktop/build/installer/`。官方免安装 zip 已包含 `proxyctl-desktop.exe`、`core.lock` 与校验过的 `core/mihomo.exe`，三者须放在同一目录。

免安装包不会自动写入开始菜单。启动后可在概览或关于页为**当前用户**添加快捷方式，无需管理员权限。快捷方式指向正在运行的程序；若开始菜单已有指向其他路径的同名项，程序拒绝覆盖。

### 免安装 zip 与发布

`./scripts/package-windows-zip.ps1 -Version 0.1.0-beta.2 -OutDir <仓库外目录>`（PowerShell 5.1 或 7 均可）在本地生成与 Release 相同的 `proxyctl-windows-amd64-<版本>.zip` 和 `SHA256SUMS`：构建 UI 与带版本号的 `proxyctl-desktop.exe`，下载官方 Mihomo 并按 `desktop/windows/mihomo.json`、`desktop/windows/core.lock` 校验（不符即失败），附带 `core.lock`、许可证和 `packaging/README-快速上手.txt`。zip 内时间戳取自当前提交，同一提交重复打包结果一致。

发布：在 main 上推送 `v*` 标签即触发 `.github/workflows/release.yml`。标签含 `-`（如 `v0.1.0-beta.2`）时创建/更新预发布；不含 `-` 时创建草稿，需手动发布。

```powershell
git checkout main; git pull --ff-only
git tag -a v0.1.0-beta.2 -m "proxyctl v0.1.0-beta.2"
git push origin v0.1.0-beta.2
```

只验证打包、不发布：`gh workflow run release.yml --ref main -f version=0.1.0-dryrun`，产物在该次运行的 Artifacts 中。

| 操作 | 结果 |
| --- | --- |
| 点击窗口右上角 × | 托盘可用时隐藏窗口，核心继续运行。若无法创建托盘图标，按原流程退出 |
| 单击托盘图标或再次启动 EXE | 显示并还原主窗口 |
| 右键 → 登录 Windows 时启动 | 默认关闭。仅在用户明确勾选后为当前用户登记本程序。取消勾选即移除本程序的登记 |
| 右键 → 启动时恢复上次运行的核心 | 默认关闭。仅在上次正常退出时核心正在运行且本次校验通过的情况下恢复 |
| 右键 → 完全退出 | 移除图标，记录核心状态，再尝试停止已核验的核心 |

两个开关互相独立。移动或删除 EXE 前请先取消登录启动。若同名启动项指向其他路径，菜单会显示不可用，程序不会覆盖它。

每 3 秒检查一次托管进程。连续两次确认记录中的进程已退出且上次状态为运行时，请求 Windows 显示一次通知。系统通知策略可能隐藏提醒。请打开主窗口检查日志，按需手动启动。正常停止会移除进程记录，不触发提醒。

### Windows 交互验收

- 首次启动后关窗，确认托盘图标和核心仍在。单击图标、重新运行 EXE，分别确认只恢复一个窗口。
- 重启资源管理器后确认图标恢复，若注册失败则应显示窗口。选择「完全退出」后检查图标、程序及受管核心均已退出。
- 分别验证两个开关。登录启动只影响当前用户。核心恢复关闭时或上次手动停止后不应启动核心。
- 在专用测试环境让测试核心异常退出，确认连续两次检查后只提醒一次。正常停止、完全退出时不应提醒。
- 卸载、数据保留与免安装开始菜单快捷方式：按 [P6.3-WINDOWS-UNINSTALL.md](./P6.3-WINDOWS-UNINSTALL.md) 的 U1–U8、P1–P6 点验。

## Linux 一次性准备

```bash
git clone https://github.com/Yang1999222/proxyctl.git
cd proxyctl
git pull origin main

# Mihomo 核心（与 CLI/e2e 相同）
export PROXYCTL_CORE="$HOME/.local/share/proxyctl/bin/mihomo"   # 或本仓库 test/e2e 路径

# 初始化 store（与 serve 相同；也可在 UI 里点初始化）
go run ./cmd/proxyctl init
```

## 构建 UI 并同步到 Wails 资源

```bash
bash scripts/sync-wails-ui.sh
```

将 `ui/desktop/dist` 复制到 `desktop/frontend/dist`（**不要**提交 `ui/desktop/dist`；同步结果仅用于本地/嵌入构建）。

## 运行桌面应用

**方式 A（推荐，少一步 wails CLI）：**

```bash
go run -tags wails ./cmd/proxyctl-desktop
```

**方式 B（Wails dev，热更新 UI）：**

```bash
cd desktop
wails dev
```

`wails.json` 已配置 `frontend:dev:serverUrl` 指向 Vite `:5173`；API 仍由 Go 进程内提供。

## 打包安装版（Linux）

在已安装 **Wails 系统依赖**（GTK3 + WebKit2GTK）的机器上：

```bash
bash scripts/build-wails-desktop.sh
```

产物目录：`desktop/build/bin/`（二进制名 `proxyctl`）。默认会走 Wails 的平台打包；只要裸二进制时：

```bash
bash scripts/build-wails-desktop.sh -nopackage
```

更多格式见 `wails build -help`。

脚本步骤：`sync-wails-ui.sh` → `wails build -tags wails -skipbindings -s`（`-s` 跳过 Wails 内二次前端构建）。

可选：预装 CLI 并固定版本：

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.13.0
export WAILS_BIN="$(go env GOPATH)/bin/wails"
```

## 核心（Mihomo）生命周期

- 桌面 **不** 自动替你拉订阅；在 UI 中 **导入来源 → 选路 → Apply → Start**（与 `proxyctl serve` 相同 API）。
- 完全退出时：先记录当前 core 是否在跑，再 **尽力** `StopCoreBestEffort()` 停子进程（未 init 时无操作）。
- **启动时恢复（可选，默认关闭）**：`PATCH /api/desktop/session` 设置 `"restore_core_on_launch": true` 后，若上次退出前 core 在运行，下次打开桌面会走与 `POST /api/start` 相同校验后再启动（未 init、未 apply、二进制/锁不符等则静默跳过，不会无节点乱起核心）。
- 偏好文件：`$PROXYCTL_STATE/desktop-session.json`（仅 `restore_core_on_launch` + `last_desired`，无密钥）。
- **限制**：无节点/未 apply 时 Start 会失败；TUN/住宅等「高级」能力默认不扩展（见 `.cursor/rules/proxyctl.mdc`）。

## 与 `proxyctl serve` 的区别

| | `proxyctl serve` | `proxyctl-desktop` |
|---|------------------|-------------------|
| UI | 浏览器 | Wails 窗口 |
| API | `127.0.0.1:8765` + token | 进程内，无 TCP |
| 用途 | 开发调试 | 交付方向 MVP |

## 打包为安装版（.deb / AppImage）

在带 GTK/WebKit 与 Wails 打包依赖的机器上（`nfpm`、`linuxdeploy` 等，见 [Wails 平台打包](https://v2.wails.io/docs/gettingstarted/building/)）：

```bash
bash scripts/package-wails-desktop.sh
```

产物一般在 `desktop/build/bin/`（含平台安装包或 AppImage，因环境而异）。仅需裸二进制时：

```bash
WAILS_NOPACKAGE=1 bash scripts/build-wails-desktop.sh
```

发布新版本时：bump `desktop/wails.json` 的 `productVersion` 与 `desktop/update-manifest.json` 的 `latest`（含 `release_page`、各平台 `assets[].url`；建议填写 `sha256` 供用户校验），再上传 GitHub Releases 附件。

## 桌面更新（opt-in，手动安装）

| 行为 | 说明 |
|------|------|
| 何时联网 | 仅在 UI **关于 → 检查更新** 或 `POST /api/desktop/update-check` 时请求清单 |
| 清单来源 | 默认 `https://raw.githubusercontent.com/Yang1999222/proxyctl/main/desktop/update-manifest.json`；高级用户可设 `PROXYCTL_UPDATE_MANIFEST_URL`（**必须 https**，无内嵌凭据） |
| 安装方式 | 应用只展示发布页 / 下载链接；**不**替换当前二进制、**不**提权静默安装 |
| 概览提醒 | `update_reminders: true` 时概览显示文案引导至关于页；**不会**自动发起更新请求 |

### 威胁模型（摘要）

1. **清单完整性**：更新元数据来自您配置的 HTTPS URL。若仓库为私有，`raw.githubusercontent.com` 可能不可达——请在 Releases 手动下载，或把签名后的清单托管到您信任的 https 终点。
2. **下载物校验**：清单中的 `sha256` 供发布者与用户对照；应用**不**在后台自动校验或执行安装包。安装 `.deb`/AppImage 前请自行核对哈希与来源。
3. **无降级宽放松动**：清单解析拒绝 `http://` 资产链接与非 https 清单 URL（与订阅抓取策略一致：不鼓励明文）。
4. **与代理链无关**：更新检查走系统默认出站（不经 Mihomo 特殊路径）；失败时 UI 显示错误，**不会**改用直连拉订阅式逻辑。
5. **无隐蔽通道**：响应不含 store 凭据；桌面仍不监听 TCP API。

```bash
curl -sS -X POST http://127.0.0.1:8765/api/desktop/update-check -H 'Content-Type: application/json' -d '{}'
# 桌面进程内 API 无 loopback 时，在关于页操作即可
```

## 故障排查

- 白屏：先跑 `bash scripts/sync-wails-ui.sh` 再 `go run -tags wails …`
- `webkit2gtk` 缺失：安装上面 apt 包后重试
- API 401：桌面路径 **不** 使用 serve token；若仍 401，确认未误用旧 serve 代理配置
# mihomo 核心固定（`core.lock`）

P0 不捆绑 GPL 核心；仓库用 **`core.lock`** 声明运维应安装的 **版本 + SHA-256**，`start` / `core verify` 前强制校验。许可说明见 `third_party/NOTICE`。

## 各平台锁文件

| 路径 | 用途 |
|------|------|
| 仓库根 `core.lock` | 操作者与本机 `proxyctl start` 的基准（当前 **v1.19.34** linux-amd64） |
| `test/e2e/testdata/core.lock` | CI/e2e 专用，由 `scripts/ci-fetch-mihomo.sh` 生成并写入 testdata 二进制 |

e2e 通过 `PROXYCTL_CORE` + `PROXYCTL_CORE_LOCK` 指向 testdata，**不**要求改根目录 lock。

## Windows x64

`desktop/windows/mihomo.json` 固定官方 ZIP 名称和 SHA-256，`desktop/windows/core.lock` 固定解压后的 EXE 摘要和版本。升级时同步更新这两个文件。构建时复制 Windows 锁文件到程序目录。

Windows 优先使用显式 `PROXYCTL_CORE_LOCK`，否则只读取程序旁的 core.lock。核心查找顺序为显式路径、PROXYCTL_CORE、安装目录中的 core/mihomo.exe、用户数据目录、PATH。首次设置只核对摘要，不执行核心。

## Linux 查找顺序

1. `PROXYCTL_CORE_LOCK`（显式文件路径）
2. 当前目录 `core.lock`
3. 可执行文件同目录、`cwd`、`cwd/..`

实现：`internal/core/lockfile.go` → `FindLockPath` / `LoadLock` / `VerifyBinary`。

## 二进制查找

`--core`、`PROXYCTL_CORE`、（仅 Windows）安装目录 `{proxyctl.exe 所在目录}\core\mihomo.exe`、用户数据目录 `bin/mihomo`、`PATH`（见 [PLAN.md](./PLAN.md)）。实现：`internal/core/runner.go` → `ResolveCore`（同时记录来源）。

## 排障：核心与 core.lock 不符

`start`、`core verify`、桌面「启动核心」（`POST /api/start`）以及 Windows 上的「应用」在 sha256 或 `mihomo -v` 版本与 lock 不符时**一律拒绝启动**，错误信息会列出：

- **发现位置**：`--core` 参数 / 环境变量 `PROXYCTL_CORE` / 安装目录 / 用户数据目录 / `PATH`，以及本机上的实际路径；
- **锁定版本**：`core.lock` 中的 `version` 与 `platform`；
- **正确安装位置**：
  - Windows：安装目录 `{proxyctl.exe 所在目录}\core\mihomo.exe`（安装向导下载核心时写入），或 `%LocalAppData%\proxyctl\data\bin\mihomo.exe`；
  - Linux / macOS：用户数据目录 `bin/mihomo`（默认 `~/.local/share/proxyctl/bin/mihomo`；设置 `PROXYCTL_DATA` 时为 `$PROXYCTL_DATA/bin/mihomo`）；
- **修复方式**，例如：

```text
error: 核心与 core.lock 不符：sha256 got 4d14… want 8f3a…
  发现位置：PATH → /usr/local/bin/mihomo
  锁定版本：v1.19.34（linux-amd64）
  正确安装位置：
    - /home/<user>/.local/share/proxyctl/bin/mihomo（用户数据目录）
  修复：PATH 中的 mihomo 不由 proxyctl 管理，proxyctl 不会替换它；把官方 v1.19.34 二进制放到上述位置，再运行 proxyctl core verify（见 docs/CORE-LOCK.md 排障）
  已拒绝启动该核心。
```

处理步骤：

1. 来源是 `PROXYCTL_CORE` 或 `--core`：修正或清除它。
2. 来源是 `PATH`：proxyctl 不会改动系统里的 mihomo；把与 lock 一致的官方二进制放到上面的「正确安装位置」，它的优先级高于 `PATH`。Windows 也可以重新运行安装向导并勾选下载核心。
3. 运行 `proxyctl core verify`，输出 `OK … source=… version=…` 即可再 `start`。

不会自动下载、不会回退到其他核心，也不会放宽 sha256 校验。Windows 是否取消 `PATH` 回退仍待产品决定（见 [BACKLOG-STATUS.md](./BACKLOG-STATUS.md)）。

## 运维命令

```bash
# 查看生效的 lock 文件与字段（不执行二进制）
proxyctl core lock

# 校验已安装核心与 lock 一致
proxyctl core verify
proxyctl core verify --core /path/to/mihomo
```

## 升级 mihomo 版本（维护者）

1. 从 [MetaCubeX/mihomo Releases](https://github.com/MetaCubeX/mihomo/releases) 选定标签（须与 `mihomo -v` 输出一致，如 `v1.19.34`）。
2. 运行（linux-amd64）：

   ```bash
   bash scripts/pin-mihomo-core-lock.sh v1.19.35   # 示例新版本
   ```

   脚本下载对应 gz、更新 **根** `core.lock` 的 `version` / `sha256` / `source`。
3. 同步 e2e testdata：`bash scripts/ci-fetch-mihomo.sh`（或 `MIHOMO_VERSION=v1.19.35 …`）。
4. 本机安装同版本二进制到 `PROXYCTL_CORE` 或默认路径后 `proxyctl core verify`。
5. 提交 `core.lock`、`test/e2e/testdata/core.lock`（若 CI 二进制变更）及文档；跑 `go test ./...`、`bash scripts/e2e-run.sh`。

**平台**：仓库主 lock 字段 `platform` 为 `linux-amd64`（与 PLAN P0 一致）。Windows 使用独立的校验值。

## 测试

| 项 | 入口 |
|----|------|
| 拒绝错误 SHA / UNSET | `go test ./internal/core -run VerifyBinary` |
| 不符时的来源 / 锁定版本 / 安装位置提示 | `go test ./internal/core ./internal/cli ./internal/api -run 'Mismatch\|VerifyResolved'` |
| lock 路径覆盖 | `go test ./internal/core -run FindLockPath` |
| L2 验收 | [ACCEPTANCE.md](./ACCEPTANCE.md)、[TEST-PLAN.md](./TEST-PLAN.md) P0 行 |

## 相关

- [P0-STATUS.md](./P0-STATUS.md)
- [PLAN.md](./PLAN.md) §许可与核心
# proxyctl

本机 SOCKS5/HTTP 出口管理器：导入节点 → 链路 / 规则编译 → Mihomo 核心 → 桌面 UI（`proxyctl serve`）。

- [docs/BACKLOG-STATUS.md](docs/BACKLOG-STATUS.md)（P0–P4 进度）、[docs/P4-OVERVIEW.md](docs/P4-OVERVIEW.md)
- [docs/PLAN.md](docs/PLAN.md)、[docs/ACCEPTANCE.md](docs/ACCEPTANCE.md)、[docs/P0-STATUS.md](docs/P0-STATUS.md)、[docs/CORE-LOCK.md](docs/CORE-LOCK.md)
- [docs/REFERENCE-EXTERNAL-APPS.md](docs/REFERENCE-EXTERNAL-APPS.md)（对照矩阵）

## 快速开始

```bash
# 需要 Go 1.26+；自行安装与根 core.lock 同版本 mihomo（见 docs/CORE-LOCK.md）
go build -o proxyctl ./cmd/proxyctl

export PROXYCTL_CORE=/path/to/mihomo   # 或 ~/.local/share/proxyctl/bin/mihomo

./proxyctl init
./proxyctl import file nodes.yaml
./proxyctl select <名称或id>
./proxyctl apply
./proxyctl core verify
./proxyctl start
./proxyctl status
./proxyctl proxy-url   # socks5h://…
./proxyctl stop
```

### 桌面 UI（Notion 风格 / Google Stitch 栈）

```bash
cd ui/desktop && npm install && npm run build
./proxyctl serve
# 浏览器打开 http://127.0.0.1:8765
```

开发时：`proxyctl serve --api-only` + `cd ui/desktop && npm run dev`。详见 [docs/UI-STITCH.md](docs/UI-STITCH.md)。

### E2E（`docs/PLAN.md` 实施顺序第 7 步）

```bash
bash scripts/e2e-run.sh
```

覆盖 A1 与反向用例 R1–R4、R2–R3；首次运行会下载 mihomo 测试二进制到 `test/e2e/testdata/`（不提交 git）。

订阅默认经现有链路抓取；无链路时必须显式 `--direct`：

```bash
./proxyctl source add airport --url 'https://example.com/sub' --direct
```

## 硬边界

- 主程序 MIT；**禁止** import `github.com/metacubex/*`（`scripts/check-no-metacubex.sh`）
- `bind-address: 127.0.0.1`，强制认证，空 `skip-auth-prefixes`，无链路 `MATCH,REJECT`，产物不含 `DIRECT`
- 配置目录 `0700`，`sources.json` / `config.yaml` `0600`
- P0 不捆绑核心；`start` 前校验 `core.lock` 的版本与 sha256

## 许可

- 本仓库源码：MIT（`LICENSE`）
- 调用的 Mihomo：GPL-3.0（见 `third_party/NOTICE`、`core.lock`）

# 产品标识（名称与展示）

## 当前约定（稳定）

| 用途 | 名称 | 说明 |
|------|------|------|
| 仓库 / Go module / CLI 二进制 | **proxyctl** | 不改名以免破坏脚本、`PATH`、文档命令 |
| 配置与数据目录 | `~/.config/proxyctl`、`~/.local/share/proxyctl` | 见 [PLAN.md](./PLAN.md) |
| 桌面 UI 顶栏标题 | **proxyctl** | `AppShell.tsx` |
| npm 包名 | `proxyctl-desktop` | 私有包，不发布 |

## 设计稿中的「Clash Cage」

[Stitch](https://stitch.withgoogle.com) 暗色稿（`ui/desktop/stitch/dark/`）使用 **Clash Cage** 作为 **视觉参考**（顶栏示例文案），**不是**对外产品名。运行时以 **proxyctl** 为准，避免与 Clash Verge / 其他 Clash 衍生品牌混淆。

## 若将来正式更名

1. 先定 **显示名**（UI、README、发布页）与 **CLI 是否保留 `proxyctl` 别名**。
2. 数据目录是否迁移或软链 — 需迁移指南与版本公告。
3. 同步：`cmd/proxyctl` 入口、`serve` 标题、Stitch 项目提示词、`docs/UI-STITCH.md`。
4. 本文件更新为「已选定名称」并关闭 [BACKLOG-STATUS.md](./BACKLOG-STATUS.md) 对应项。

## 不变

- Mihomo 子进程仍单独署名 GPL（`third_party/NOTICE`、`core.lock`）。
- 不以第三方品牌（Notion、Clash、Stitch）声称官方关联。
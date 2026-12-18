# 桌面 UI 主题与配色

Notion 风格：暖灰纸面、细边框、克制强调色。运行时通过 CSS 变量切换，无需重建路由。

## 用户操作

顶栏 **外观**：

1. **明暗** — `跟随系统` | `浅色` | `深色`（系统选项监听 `prefers-color-scheme`）
2. **配色** — 五套预设，在当前明暗下取对应 token

## 本地存储

| Key | 值 |
|-----|-----|
| `proxyctl-ui-appearance` | `system` \| `light` \| `dark` |
| `proxyctl-ui-palette` | `notion` \| `cage` \| `ocean` \| `sage` \| `dusk` |

## 开发者

- Token 定义：`ui/desktop/src/theme/tokens.ts`
- 注入：`ThemeProvider` 写入 `--pc-*`，`index.css` 的 `@theme` 映射为 Tailwind 颜色
- `html[data-palette]` / `html[data-theme]` 便于调试

## 变更

见 [UI-CHANGELOG.md](./UI-CHANGELOG.md)。
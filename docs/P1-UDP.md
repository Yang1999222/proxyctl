# P1：UDP 与链路行为说明

proxyctl **不**在 P1 单独编译 UDP 开关；行为由 mihomo 与各跳协议决定。

| 场景 | 说明 |
|------|------|
| `ss` / `vmess` / `vless` / `trojan` / `socks5` 链 | 经 mixed 端口时以 TCP 隧道为主；UDP 是否转发取决于末跳协议与核心配置 |
| `hysteria2` / `tuic` 在链路中 | 节点自身可承载 UDP；多跳 `dialer-proxy` 时 UDP 常受限，UI 宜提示「可能不可用」 |
| TUN（P3.2） | 系统流量经 tun 进核心后的 UDP 由 mihomo 规则与出口协议决定 |
| 验收重点 | P0/P1 仍以 **无 DIRECT 泄露** 与 `socks5h` 目标解析为准，不以游戏 UDP 为阻塞项 |

链路灯校验（桌面）可参考 Stitch `routes.html` 中的 hysteria2 警告文案。
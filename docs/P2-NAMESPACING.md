# P2.5：多订阅节点命名空间

对标 vpnkit：mihomo `proxies[].name` 使用 `<source>:<节点原名>`，避免多 Source 同名节点在扁平列表中冲突。

## 规则

- 名称：`NamespacedProxyName(source.name, node 配置 name 或 store name)`
- 同订阅内重名：追加 `#2`、`#3`…
- **全目录入库**：编译时写入所有非屏蔽节点；`route_hops` 对应项排在 proxies 前部并设置 `dialer-proxy` 链
- **dialer-proxy 二遍解析**：订阅内自带的 `dialer-proxy` 按「策略组名保留 → 本 source 原名 → 全局唯一原名」改写

## 出口与测速

- `compiler.ExitProxyName(store)` 替代固定 `hop{N-1}`
- `GET /proxies/.../delay` 路径对名称做 URL 转义

## 验收

- `go test ./internal/compiler -run Namespaced`
- e2e：`TestP1_TwoHopConfigDialerProxy` 含 `local:fake-exit` 与 dialer-proxy
// Package compiler turns a store into a Mihomo runtime YAML document.
package compiler

import (
	"fmt"
	"sort"

	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

// Options controls runtime generation.
type Options struct {
	// Controller is the basename or absolute path for external-controller-unix.
	// When relative, mihomo resolves it under -d home.
	Controller string
}

// Compile validates the store route and emits Mihomo YAML.
// Compile emits Mihomo YAML. DIRECT is allowed only on explicit whitelist rule lines (P2.2).
func Compile(s store.Store, opt Options) ([]byte, error) {
	s = cloneStore(s)
	if err := s.NormalizeRoute(); err != nil {
		return nil, err
	}
	doc := map[string]any{
		"mixed-port":         s.Port,
		"bind-address":       "127.0.0.1",
		"allow-lan":          false,
		"ipv6":               false,
		"authentication":     []string{s.Auth.Username + ":" + s.Auth.Password},
		"skip-auth-prefixes": []any{},
		"external-ui":        "",
		"geodata-mode":       false,
		"geo-auto-update":    false,
		"find-process-mode":  "off",
		"unified-delay":      false,
		"profile": map[string]any{
			"store-selected": false,
			"store-fake-ip":  false,
		},
		"dns":       DNSBlock(s.Diagnostics),
		"mode":      "rule",
		"log-level": "info",
	}
	if err := assertDNSListenLoopback(doc["dns"]); err != nil {
		return nil, err
	}
	if _, err := store.NormalizeRuleMode(s.Diagnostics.RuleMode); err != nil {
		return nil, err
	}
	ApplyExternalController(doc, opt.Controller)

	// TUN, the DIRECT whitelist, and residential slots are advanced-only.
	// Saved intent stays on the store; runtime YAML omits them while off.
	advanced := s.AdvancedFeatures
	if advanced && s.Diagnostics.TunEnabled && len(s.RouteHops) == 0 {
		return nil, fmt.Errorf("启用 TUN 需要先配置有效 route")
	}
	if block := TunBlock(advanced, s.Diagnostics); block != nil {
		doc["tun"] = block
	}

	hasRoute := len(s.RouteHops) > 0
	// Global mode is allowed only with a live chain. Empty route stays fail-closed.
	if hasRoute && store.RuleModeIsGlobal(s.Diagnostics.RuleMode) {
		doc["mode"] = "global"
	} else {
		doc["mode"] = "rule"
	}
	rules, err := BuildRules(hasRoute, false, advanced, s.Diagnostics)
	if err != nil {
		return nil, err
	}
	var proxies []map[string]any
	var groups []map[string]any
	if !hasRoute {
		doc["rules"] = rules
	} else {
		reg, err := BuildProxyNameRegistry(s)
		if err != nil {
			return nil, err
		}
		routeIDs, err := RouteFixedNodeIDs(s)
		if err != nil {
			return nil, err
		}
		routeSet := map[string]bool{}
		for _, id := range routeIDs {
			routeSet[id] = true
		}
		byID := map[string]map[string]any{}
		var rest []string
		for _, src := range s.Sources {
			for _, n := range src.Nodes {
				if store.BlockedReason(n) != "" {
					continue
				}
				mihomo, ok := reg.mihomoName(n.ID)
				if !ok {
					continue
				}
				cfg := cloneMap(n.Config)
				cfg["name"] = mihomo
				cfg["type"] = n.Type
				reg.rewriteDialerProxy(cfg, src)
				byID[n.ID] = cfg
				if !routeSet[n.ID] {
					rest = append(rest, n.ID)
				}
			}
		}
		hopNames, err := RouteHopDialerNames(s, reg)
		if err != nil {
			return nil, err
		}
		for i, hop := range s.RouteHops {
			if hop.NodeID == "" {
				continue
			}
			n, ok := s.Find(hop.NodeID)
			if !ok {
				return nil, fmt.Errorf("第 %d 跳节点不存在：%s", i+1, hop.NodeID)
			}
			cfg, ok := byID[hop.NodeID]
			if !ok {
				return nil, fmt.Errorf("第 %d 跳节点不可用：%s", i+1, hop.NodeID)
			}
			if reason := store.BlockedReason(n); reason != "" {
				return nil, fmt.Errorf("第 %d 跳节点不可用：%s", i+1, reason)
			}
			if i == 0 {
				delete(cfg, "dialer-proxy")
			} else {
				cfg["dialer-proxy"] = hopNames[i-1]
			}
		}
		proxies = make([]map[string]any, 0, len(byID))
		for _, hop := range s.RouteHops {
			proxies = append(proxies, byID[hop.NodeID])
		}
		sort.Strings(rest)
		for _, id := range rest {
			proxies = append(proxies, byID[id])
		}
		exitName, ok := reg.mihomoName(s.RouteHops[len(s.RouteHops)-1].NodeID)
		if !ok {
			return nil, fmt.Errorf("出口节点名解析失败")
		}
		resProxies, resNames, _, err := BuildResidentialSlots(s, exitName)
		if err != nil {
			return nil, err
		}
		proxies = append(proxies, resProxies...)
		hasResidential := len(resNames) > 0
		rules, err = BuildRules(hasRoute, hasResidential, advanced, s.Diagnostics)
		if err != nil {
			return nil, err
		}
		relayGroups, err := BuildRelayGroups(s, reg, hopNames)
		if err != nil {
			return nil, err
		}
		groups = relayGroups
		if hasResidential {
			groups = append(groups, map[string]any{
				"name":    store.GroupResidential,
				"type":    "select",
				"proxies": resNames,
			})
		}
		groups = append(groups, map[string]any{
			"name":    store.GroupName,
			"type":    "select",
			"proxies": []string{exitName},
		})
		if store.RuleModeIsGlobal(s.Diagnostics.RuleMode) {
			groups = append(groups, map[string]any{
				"name":    "GLOBAL",
				"type":    "select",
				"proxies": []string{store.GroupName},
			})
		}
		doc["rules"] = rules
	}

	profProxies, profGroups, profListeners, err := BuildProfileListeners(s)
	if err != nil {
		return nil, err
	}
	proxies = append(proxies, profProxies...)
	groups = append(groups, profGroups...)

	if len(proxies) == 0 {
		doc["proxies"] = []any{}
	} else {
		doc["proxies"] = proxies
	}
	if len(groups) == 0 {
		doc["proxy-groups"] = []any{}
	} else {
		doc["proxy-groups"] = groups
	}
	if len(profListeners) > 0 {
		doc["listeners"] = profListeners
	}

	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	if err := assertConfigNoDirectLeak(doc, rules); err != nil {
		return nil, fmt.Errorf("编译断言失败：%w", err)
	}
	if !advanced {
		if err := assertAdvancedOffRuntime(doc, rules); err != nil {
			return nil, fmt.Errorf("编译断言失败：%w", err)
		}
	}
	if err := assertCompiledModeSafe(doc); err != nil {
		return nil, fmt.Errorf("编译断言失败：%w", err)
	}
	if err := assertDNSListenLoopback(doc["dns"]); err != nil {
		return nil, fmt.Errorf("编译断言失败：%w", err)
	}
	if err := VerifyRuntimeRedlines(out); err != nil {
		return nil, fmt.Errorf("红线校验失败：%w", err)
	}
	return out, nil
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneStore(s store.Store) store.Store {
	out := s
	out.RouteHops = append([]store.RouteHop(nil), s.RouteHops...)
	out.Sources = append([]store.Source(nil), s.Sources...)
	out.Chains = append([]store.NamedChain(nil), s.Chains...)
	out.Profiles = append([]store.BrowserProfile(nil), s.Profiles...)
	return out
}

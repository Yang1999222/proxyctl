package compiler

import (
	"fmt"

	"github.com/Yang1999222/proxyctl/internal/store"
)

const relayTestURL = "http://www.gstatic.com/generate_204"

// BuildRelayGroups emits Mihomo proxy-groups for relay hops on the active route.
func BuildRelayGroups(s store.Store, reg *proxyNameRegistry, hopNames []string) ([]map[string]any, error) {
	var groups []map[string]any
	for i, h := range s.RouteHops {
		if h.Relay == nil {
			continue
		}
		memberIDs, err := s.RelayMemberIDs(*h.Relay)
		if err != nil {
			return nil, fmt.Errorf("第 %d 跳 relay：%w", i+1, err)
		}
		names := make([]string, 0, len(memberIDs))
		for _, id := range memberIDs {
			mihomo, ok := reg.mihomoName(id)
			if !ok {
				return nil, fmt.Errorf("relay 成员 %s 无 mihomo 名", id)
			}
			names = append(names, mihomo)
		}
		g := map[string]any{
			"name":    store.RelayGroupName(i),
			"type":    h.Relay.Strategy,
			"proxies": names,
		}
		if h.Relay.Strategy == store.RelayURLTest {
			g["url"] = relayTestURL
			g["interval"] = 300
		}
		if i > 0 {
			g["dialer-proxy"] = hopNames[i-1]
		}
		groups = append(groups, g)
	}
	return groups, nil
}

// RouteHopDialerNames returns Mihomo names for each hop (relay group or fixed proxy).
func RouteHopDialerNames(s store.Store, reg *proxyNameRegistry) ([]string, error) {
	names := make([]string, len(s.RouteHops))
	for i, h := range s.RouteHops {
		if h.Relay != nil {
			names[i] = store.RelayGroupName(i)
			continue
		}
		mihomo, ok := reg.mihomoName(h.NodeID)
		if !ok {
			return nil, fmt.Errorf("第 %d 跳无 mihomo 名", i+1)
		}
		names[i] = mihomo
	}
	return names, nil
}

// RouteFixedNodeIDs returns node ids for fixed hops plus relay member nodes.
func RouteFixedNodeIDs(s store.Store) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	for _, h := range s.RouteHops {
		if h.Relay != nil {
			ids, err := s.RelayMemberIDs(*h.Relay)
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				add(id)
			}
			continue
		}
		add(h.NodeID)
	}
	return out, nil
}
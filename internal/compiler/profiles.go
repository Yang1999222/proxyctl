package compiler

import (
	"fmt"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
)

// BuildProfileListeners compiles per-profile cloned proxy chains, exit groups, and loopback mixed listeners.
// Any profile whose bound chain is missing, invalid, or contains blocked/missing nodes fails closed to proxy: "REJECT"
// without breaking global compilation or other profiles.
func BuildProfileListeners(s store.Store) (proxies []map[string]any, groups []map[string]any, listeners []map[string]any, err error) {
	if len(s.Profiles) == 0 {
		return nil, nil, nil, nil
	}
	if err := s.ValidateProfiles(); err != nil {
		return nil, nil, nil, err
	}
	for _, p := range s.Profiles {
		if p.IsCircuitBroken() {
			// Fail-closed: skip hop cloning; listener proxies REJECT only.
			listeners = append(listeners, makeProfileListener(p, "REJECT"))
			continue
		}
		pProxies, pGroups, ok := buildProfileChain(s, p)
		if !ok {
			listeners = append(listeners, makeProfileListener(p, "REJECT"))
			continue
		}
		proxies = append(proxies, pProxies...)
		groups = append(groups, pGroups...)
		listeners = append(listeners, makeProfileListener(p, store.ProfileGroupName(p.ID)))
	}
	return proxies, groups, listeners, nil
}

func buildProfileChain(s store.Store, p store.BrowserProfile) ([]map[string]any, []map[string]any, bool) {
	if strings.TrimSpace(p.ChainID) == "" {
		return nil, nil, false
	}
	hops, _, err := s.ResolveProfileChainHops(p.ChainID)
	if err != nil || len(hops) == 0 {
		return nil, nil, false
	}

	var pProxies []map[string]any
	var pGroups []map[string]any
	var prevHopName string

	for i, hop := range hops {
		if hop.Relay != nil {
			relayCfg := *hop.Relay
			if err := store.NormalizeRelay(&relayCfg); err != nil {
				return nil, nil, false
			}
			memberIDs, err := s.RelayMemberIDs(relayCfg)
			if err != nil || len(memberIDs) == 0 {
				return nil, nil, false
			}
			memberNames := make([]string, 0, len(memberIDs))
			for j, mid := range memberIDs {
				n, ok := s.Find(mid)
				if !ok || store.BlockedReason(n) != "" {
					return nil, nil, false
				}
				mName := fmt.Sprintf("p:%s:h%d:m%d:%s", p.ID, i, j, safeProfileLabel(n.Name, n.ID))
				cfg := cloneMap(n.Config)
				cfg["name"] = mName
				cfg["type"] = n.Type
				delete(cfg, "dialer-proxy")
				pProxies = append(pProxies, cfg)
				memberNames = append(memberNames, mName)
			}
			gName := fmt.Sprintf("PROF_%s_R%d", p.ID, i)
			g := map[string]any{
				"name":    gName,
				"type":    relayCfg.Strategy,
				"proxies": memberNames,
			}
			if relayCfg.Strategy == store.RelayURLTest {
				g["url"] = relayTestURL
				g["interval"] = 300
			}
			if i > 0 {
				g["dialer-proxy"] = prevHopName
			}
			pGroups = append(pGroups, g)
			prevHopName = gName
			continue
		}

		if strings.TrimSpace(hop.NodeID) == "" {
			return nil, nil, false
		}
		n, ok := s.Find(hop.NodeID)
		if !ok || store.BlockedReason(n) != "" {
			return nil, nil, false
		}
		hName := fmt.Sprintf("p:%s:h%d:%s", p.ID, i, safeProfileLabel(n.Name, n.ID))
		cfg := cloneMap(n.Config)
		cfg["name"] = hName
		cfg["type"] = n.Type
		if i == 0 {
			delete(cfg, "dialer-proxy")
		} else {
			cfg["dialer-proxy"] = prevHopName
		}
		pProxies = append(pProxies, cfg)
		prevHopName = hName
	}

	if prevHopName == "" {
		return nil, nil, false
	}
	pGroups = append(pGroups, map[string]any{
		"name":    store.ProfileGroupName(p.ID),
		"type":    "select",
		"proxies": []string{prevHopName},
	})
	return pProxies, pGroups, true
}

func makeProfileListener(p store.BrowserProfile, proxyTarget string) map[string]any {
	return map[string]any{
		"name":   store.ProfileListenerName(p.ID),
		"type":   "mixed",
		"port":   p.Port,
		"listen": "127.0.0.1",
		"users": []map[string]string{
			{"username": p.Auth.Username, "password": p.Auth.Password},
		},
		"proxy": proxyTarget,
	}
}

func safeProfileLabel(name, fallbackID string) string {
	label := sanitizeLabel(name)
	if label == "_" || strings.Contains(strings.ToUpper(label), "DIRECT") {
		fb := sanitizeLabel(fallbackID)
		if strings.Contains(strings.ToUpper(fb), "DIRECT") {
			return "node"
		}
		return fb
	}
	return label
}

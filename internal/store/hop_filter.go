package store

import (
	"fmt"
	"strings"
)

// HopFilter selects nodes by metadata instead of a fixed node_id (P2.4).
type HopFilter struct {
	SourceID   string   `json:"source_id,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	Types      []string `json:"types,omitempty"`
	Region     string   `json:"region,omitempty"`
	MaxDelayMS int      `json:"max_delay_ms,omitempty"`
}

// HopFilterEmpty reports whether no selector criteria are set.
func HopFilterEmpty(f *HopFilter) bool {
	if f == nil {
		return true
	}
	return f.empty()
}

func (f HopFilter) empty() bool {
	return f.SourceID == "" && len(f.Tags) == 0 && len(f.Types) == 0 &&
		strings.TrimSpace(f.Region) == "" && f.MaxDelayMS <= 0
}

func typeMatches(want []string, typ string) bool {
	if len(want) == 0 {
		return true
	}
	typ = strings.ToLower(strings.TrimSpace(typ))
	for _, t := range want {
		if strings.ToLower(strings.TrimSpace(t)) == typ {
			return true
		}
	}
	return false
}

func tagsMatch(tags []string, name string) bool {
	if len(tags) == 0 {
		return true
	}
	nameLower := strings.ToLower(name)
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if strings.Contains(nameLower, strings.ToLower(tag)) {
			return true
		}
	}
	return false
}

// NodeMatchesFilter reports whether a node from src passes the hop selector.
func NodeMatchesFilter(n Node, src Source, f HopFilter) bool {
	if f.SourceID != "" && src.ID != f.SourceID && src.Name != f.SourceID {
		return false
	}
	if reason := BlockedReason(n); reason != "" {
		return false
	}
	if !typeMatches(f.Types, n.Type) {
		return false
	}
	if !tagsMatch(f.Tags, n.Name) {
		return false
	}
	reg := strings.ToUpper(strings.TrimSpace(f.Region))
	if reg != "" && reg != "ALL" && RegionKeyForNodeName(n.Name) != reg {
		return false
	}
	return true
}

type nodeWithSource struct {
	node Node
	src  Source
}

func (s Store) candidatesForFilter(f HopFilter) []nodeWithSource {
	var out []nodeWithSource
	for _, src := range s.Sources {
		for _, n := range src.Nodes {
			if NodeMatchesFilter(n, src, f) {
				out = append(out, nodeWithSource{n, src})
			}
		}
	}
	return out
}

// ResolveHops turns template hops (fixed or filter) into concrete node hops.
// delays maps node_id → TCP delay ms; required when any filter uses max_delay_ms.
func (s Store) ResolveHops(hops []RouteHop, delays map[string]int) ([]RouteHop, error) {
	if len(hops) == 0 {
		return nil, fmt.Errorf("至少需要 1 跳")
	}
	if len(hops) > MaxChainHops {
		return nil, fmt.Errorf("至多 %d 跳", MaxChainHops)
	}
	resolved := make([]RouteHop, 0, len(hops))
	prev := ""
	for i, h := range hops {
		if h.Relay != nil {
			if i == len(hops)-1 {
				return nil, fmt.Errorf("末跳不能为 relay 组")
			}
			if err := NormalizeRelay(h.Relay); err != nil {
				return nil, fmt.Errorf("第 %d 跳 relay：%w", i+1, err)
			}
			resolved = append(resolved, RouteHop{Relay: h.Relay})
			prev = ""
			continue
		}
		var id string
		if strings.TrimSpace(h.NodeID) != "" {
			nh, err := s.validateHopList([]string{h.NodeID})
			if err != nil {
				return nil, fmt.Errorf("第 %d 跳：%w", i+1, err)
			}
			id = nh[0].NodeID
		} else if h.Filter != nil && !h.Filter.empty() {
			picked, err := s.pickFilterHop(*h.Filter, delays, prev)
			if err != nil {
				return nil, fmt.Errorf("第 %d 跳：%w", i+1, err)
			}
			id = picked
		} else {
			return nil, fmt.Errorf("第 %d 跳须指定 node_id 或 filter", i+1)
		}
		if id == prev {
			return nil, fmt.Errorf("相邻两跳不能为同一节点（第 %d 跳）", i+1)
		}
		prev = id
		resolved = append(resolved, RouteHop{NodeID: id})
	}
	return resolved, nil
}

func (s Store) pickFilterHop(f HopFilter, delays map[string]int, exclude string) (string, error) {
	cands := s.candidatesForFilter(f)
	if len(cands) == 0 {
		return "", fmt.Errorf("无匹配节点")
	}
	var bestID string
	bestDelay := int(^uint(0) >> 1)
	needDelay := f.MaxDelayMS > 0
	for _, c := range cands {
		if c.node.ID == exclude {
			continue
		}
		ms, ok := delays[c.node.ID]
		if needDelay {
			if !ok {
				continue
			}
			if ms > f.MaxDelayMS {
				continue
			}
			if ms < bestDelay || bestID == "" {
				bestDelay = ms
				bestID = c.node.ID
			}
		} else if bestID == "" {
			bestID = c.node.ID
			if ok {
				bestDelay = ms
			}
		} else if ok && ms < bestDelay {
			bestDelay = ms
			bestID = c.node.ID
		}
	}
	if bestID == "" {
		if needDelay {
			return "", fmt.Errorf("无节点满足延迟 ≤ %d ms（需先测速）", f.MaxDelayMS)
		}
		return "", fmt.Errorf("无可用匹配节点")
	}
	return bestID, nil
}

func chainHasFilter(c NamedChain) bool {
	for _, h := range c.Hops {
		if h.Filter != nil && !h.Filter.empty() {
			return true
		}
	}
	return false
}

func hopIDsEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// MaxChainHops is the upper bound for a named chain or active route (P1.1+).
const MaxChainHops = 8

// NamedChain is a persisted multi-hop route template (LumaRoute-style).
type NamedChain struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Hops            []RouteHop `json:"hops"`
	LastResolvedIDs []string   `json:"last_resolved_ids,omitempty"`
}

// ChainID derives a stable id from chain display name.
func ChainID(name string) string {
	sum := sha256.Sum256([]byte("chain\x00" + strings.TrimSpace(name)))
	return "ch_" + hex.EncodeToString(sum[:6])
}

func hopNodeIDs(hops []RouteHop) []string {
	out := make([]string, 0, len(hops))
	for _, h := range hops {
		if h.NodeID != "" {
			out = append(out, h.NodeID)
		}
	}
	return out
}

func routeEqualsHops(route []RouteHop, hops []RouteHop) bool {
	if len(route) != len(hops) {
		return false
	}
	for i := range route {
		if route[i].NodeID != hops[i].NodeID {
			return false
		}
		if !relayEqual(route[i].Relay, hops[i].Relay) {
			return false
		}
	}
	return true
}

func relayEqual(a, b *RelayGroup) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.Strategy != b.Strategy || a.SourceID != b.SourceID {
		return false
	}
	if len(a.NodeIDs) != len(b.NodeIDs) {
		return false
	}
	for i := range a.NodeIDs {
		if a.NodeIDs[i] != b.NodeIDs[i] {
			return false
		}
	}
	return true
}

func chainHasRelay(c NamedChain) bool {
	for _, h := range c.Hops {
		if h.Relay != nil {
			return true
		}
	}
	return false
}

// FindChain returns a named chain by id or name.
func (s Store) FindChain(idOrName string) (NamedChain, bool) {
	for _, c := range s.Chains {
		if c.ID == idOrName || c.Name == idOrName {
			return c, true
		}
	}
	return NamedChain{}, false
}

// validateHopList checks fixed node hops for route / chain templates.
func (s *Store) validateHopList(nodeIDs []string) ([]RouteHop, error) {
	if len(nodeIDs) == 0 {
		return nil, errors.New("至少需要 1 跳")
	}
	if len(nodeIDs) > MaxChainHops {
		return nil, fmt.Errorf("至多 %d 跳", MaxChainHops)
	}
	hops := make([]RouteHop, 0, len(nodeIDs))
	prev := ""
	for i, id := range nodeIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			return nil, fmt.Errorf("第 %d 跳 node_id 为空", i+1)
		}
		n, ok := s.Find(id)
		if !ok {
			if n2, ok := s.FindByName(id); ok {
				n = n2
				id = n2.ID
			} else {
				return nil, fmt.Errorf("第 %d 跳节点不存在：%s", i+1, id)
			}
		}
		if reason := BlockedReason(n); reason != "" {
			return nil, fmt.Errorf("第 %d 跳节点 %q 不可用：%s", i+1, n.Name, reason)
		}
		if id == prev {
			return nil, fmt.Errorf("相邻两跳不能为同一节点（第 %d 跳）", i+1)
		}
		prev = id
		hops = append(hops, RouteHop{NodeID: id})
	}
	return hops, nil
}

// SetRouteHops applies a multi-hop fixed route and clears active_chain_id.
func (s *Store) SetRouteHops(nodeIDs []string) error {
	hops, err := s.validateHopList(nodeIDs)
	if err != nil {
		return err
	}
	return s.SetRouteFromHops(hops)
}

// SetRouteFromHops applies route hops (fixed nodes and/or relay groups).
func (s *Store) SetRouteFromHops(hops []RouteHop) error {
	if len(hops) == 0 {
		return errors.New("至少需要 1 跳")
	}
	cp := append([]RouteHop(nil), hops...)
	s.RouteHops = cp
	if err := s.NormalizeRoute(); err != nil {
		return err
	}
	s.ActiveChainID = ""
	return nil
}

// NormalizeChainHops validates template hops (fixed node and/or filter).
func (s *Store) NormalizeChainHops(hops []RouteHop) ([]RouteHop, error) {
	if len(hops) == 0 {
		return nil, errors.New("至少需要 1 跳")
	}
	if len(hops) > MaxChainHops {
		return nil, fmt.Errorf("至多 %d 跳", MaxChainHops)
	}
	out := make([]RouteHop, 0, len(hops))
	for i, h := range hops {
		id := strings.TrimSpace(h.NodeID)
		hasFilter := h.Filter != nil && !h.Filter.empty()
		hasRelay := h.Relay != nil
		if hasRelay {
			if err := NormalizeRelay(h.Relay); err != nil {
				return nil, fmt.Errorf("第 %d 跳 relay：%w", i+1, err)
			}
		}
		if id == "" && !hasFilter && !hasRelay {
			return nil, fmt.Errorf("第 %d 跳须指定 node_id、filter 或 relay", i+1)
		}
		if i == len(hops)-1 && hasRelay {
			return nil, fmt.Errorf("末跳须为固定 node_id 或 filter")
		}
		if hasRelay && id != "" {
			return nil, fmt.Errorf("第 %d 跳不能同时指定 node_id 与 relay", i+1)
		}
		if hasRelay {
			out = append(out, RouteHop{Relay: h.Relay})
			continue
		}
		if id != "" {
			fixed, err := s.validateHopList([]string{id})
			if err != nil {
				return nil, fmt.Errorf("第 %d 跳：%w", i+1, err)
			}
			out = append(out, RouteHop{NodeID: fixed[0].NodeID, Relay: h.Relay})
			continue
		}
		out = append(out, RouteHop{Filter: h.Filter, Relay: h.Relay})
	}
	return out, nil
}

// UpsertChain saves a named chain from fixed node ids (does not activate).
func (s *Store) UpsertChain(name string, nodeIDs []string) (NamedChain, error) {
	hops, err := s.validateHopList(nodeIDs)
	if err != nil {
		return NamedChain{}, err
	}
	return s.UpsertChainHops(name, hops)
}

// UpsertChainHops saves a template chain (P2.4: filters allowed).
func (s *Store) UpsertChainHops(name string, hops []RouteHop) (NamedChain, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > MaxSourceNameBytes {
		return NamedChain{}, errors.New("链路名称须为 1–100 字节")
	}
	norm, err := s.NormalizeChainHops(hops)
	if err != nil {
		return NamedChain{}, err
	}
	id := ChainID(name)
	c := NamedChain{ID: id, Name: name, Hops: norm}
	for i, x := range s.Chains {
		if x.ID == id || x.Name == name {
			s.Chains[i] = c
			return c, nil
		}
	}
	s.Chains = append(s.Chains, c)
	return c, nil
}

// DeleteChain removes a chain by id or name.
func (s *Store) DeleteChain(idOrName string) error {
	for i, c := range s.Chains {
		if c.ID == idOrName || c.Name == idOrName {
			if s.ActiveChainID == c.ID {
				s.ActiveChainID = ""
			}
			s.Chains = append(s.Chains[:i], s.Chains[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("命名链路不存在：%s", idOrName)
}

// ActivateChain resolves template hops and copies them to the active route.
// delays maps node_id → TCP ms when filters use max_delay_ms; may be nil.
func (s *Store) ActivateChain(idOrName string, delays map[string]int) (NamedChain, error) {
	c, ok := s.FindChain(idOrName)
	if !ok {
		return NamedChain{}, fmt.Errorf("命名链路不存在：%s", idOrName)
	}
	resolved, err := s.ResolveHops(c.Hops, delays)
	if err != nil {
		return NamedChain{}, err
	}
	if err := s.SetRouteFromHops(resolved); err != nil {
		return NamedChain{}, err
	}
	ids := hopNodeIDs(resolved)
	s.ActiveChainID = c.ID
	for i := range s.Chains {
		if s.Chains[i].ID == c.ID {
			s.Chains[i].LastResolvedIDs = ids
			c = s.Chains[i]
			break
		}
	}
	return c, nil
}

// RouteMatchesChain reports whether the active route equals chain hops.
func (s Store) RouteMatchesChain(c NamedChain) bool {
	if chainHasRelay(c) {
		return routeEqualsHops(s.RouteHops, c.Hops)
	}
	routeIDs := hopNodeIDs(s.RouteHops)
	if chainHasFilter(c) && len(c.LastResolvedIDs) > 0 {
		return hopIDsEqual(routeIDs, c.LastResolvedIDs)
	}
	return routeEqualsHops(s.RouteHops, c.Hops)
}

// PruneChainsAfterNodeRemoval drops chains referencing removed node ids.
func (s *Store) PruneChainsAfterNodeRemoval(removedIDs map[string]bool) {
	if len(removedIDs) == 0 {
		return
	}
	var kept []NamedChain
	for _, c := range s.Chains {
		bad := false
		for _, id := range c.LastResolvedIDs {
			if removedIDs[id] {
				bad = true
				break
			}
		}
		if !bad {
			for _, h := range c.Hops {
				if h.NodeID != "" && removedIDs[h.NodeID] {
					bad = true
					break
				}
			}
		}
		if bad {
			if s.ActiveChainID == c.ID {
				s.ActiveChainID = ""
			}
			continue
		}
		kept = append(kept, c)
	}
	s.Chains = kept
	if s.ActiveChainID != "" {
		if _, ok := s.FindChain(s.ActiveChainID); !ok {
			s.ActiveChainID = ""
		}
	}
}
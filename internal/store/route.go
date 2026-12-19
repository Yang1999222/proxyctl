package store

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// NormalizeRoute ensures RouteHops is the compiler input.
// selected is only a sugar for single-node mode.
func (s *Store) NormalizeRoute() error {
	if len(s.RouteHops) == 0 {
		if s.Selected == "" {
			return nil // empty route is valid (MATCH,REJECT)
		}
		s.RouteHops = []RouteHop{{NodeID: s.Selected}}
	}
	if len(s.RouteHops) > MaxChainHops {
		return fmt.Errorf("至多 %d 跳固定节点", MaxChainHops)
	}
	last := len(s.RouteHops) - 1
	for i, h := range s.RouteHops {
		hasRelay := h.Relay != nil
		hasNode := strings.TrimSpace(h.NodeID) != ""
		hasFilter := h.Filter != nil && !h.Filter.empty()
		if i == last {
			if !hasNode || hasRelay || hasFilter {
				return fmt.Errorf("末跳须为固定 node_id")
			}
		} else {
			if hasFilter {
				return fmt.Errorf("第 %d 跳：活动 route 不支持 filter 模板，请先激活命名链", i+1)
			}
			if hasNode && hasRelay {
				return fmt.Errorf("第 %d 跳不能同时指定 node_id 与 relay", i+1)
			}
			if !hasNode && !hasRelay {
				return fmt.Errorf("第 %d 跳须为 node_id 或 relay 组", i+1)
			}
			if hasRelay {
				if err := NormalizeRelay(h.Relay); err != nil {
					return fmt.Errorf("第 %d 跳 relay：%w", i+1, err)
				}
			}
		}
		if hasNode && i > 0 && s.RouteHops[i-1].NodeID == h.NodeID && s.RouteHops[i-1].NodeID != "" {
			return fmt.Errorf("相邻两跳不能为同一节点（第 %d 跳）", i+1)
		}
	}
	if len(s.RouteHops) >= 1 {
		last := s.RouteHops[len(s.RouteHops)-1]
		if s.Selected == "" {
			s.Selected = last.NodeID
		}
		if last.NodeID != s.Selected {
			return errors.New("route_hops 末跳与 selected 不一致")
		}
	}
	return nil
}

// SetRoute writes a single- or two-hop fixed route.
func (s *Store) SetRoute(transitID, exitID string) error {
	exitID = strings.TrimSpace(exitID)
	if exitID == "" {
		return errors.New("需要出口节点 id")
	}
	exit, ok := s.Find(exitID)
	if !ok {
		if n, ok := s.FindByName(exitID); ok {
			exit = n
			exitID = n.ID
		} else {
			return fmt.Errorf("节点不存在：%s", exitID)
		}
	}
	if reason := BlockedReason(exit); reason != "" {
		return fmt.Errorf("出口节点 %q 不可用：%s", exit.Name, reason)
	}
	transitID = strings.TrimSpace(transitID)
	if transitID == "" {
		s.Selected = exitID
		s.RouteHops = []RouteHop{{NodeID: exitID}}
		s.ActiveChainID = ""
		return nil
	}
	transit, ok := s.Find(transitID)
	if !ok {
		if n, ok := s.FindByName(transitID); ok {
			transit = n
			transitID = n.ID
		} else {
			return fmt.Errorf("中转节点不存在：%s", transitID)
		}
	}
	if reason := BlockedReason(transit); reason != "" {
		return fmt.Errorf("中转节点 %q 不可用：%s", transit.Name, reason)
	}
	if transitID == exitID {
		return errors.New("中转与出口不能为同一节点")
	}
	s.Selected = exitID
	s.RouteHops = []RouteHop{
		{NodeID: transitID},
		{NodeID: exitID},
	}
	s.ActiveChainID = ""
	return nil
}

// SelectNode writes a single-hop route.
func (s *Store) SelectNode(nodeID string) error {
	n, ok := s.Find(nodeID)
	if !ok {
		return fmt.Errorf("节点不存在：%s", nodeID)
	}
	if reason := BlockedReason(n); reason != "" {
		return fmt.Errorf("节点 %q 不可用：%s", n.Name, reason)
	}
	return s.SetRoute("", nodeID)
}

// ClearRoute empties the applied route (REJECT-only config).
func (s *Store) ClearRoute() {
	s.Selected = ""
	s.RouteHops = []RouteHop{}
	s.ActiveChainID = ""
}

// Find returns a node by id.
func (s Store) Find(id string) (Node, bool) {
	for _, src := range s.Sources {
		for _, n := range src.Nodes {
			if n.ID == id {
				return n, true
			}
		}
	}
	return Node{}, false
}

// FindByName returns the first node with the given display name.
func (s Store) FindByName(name string) (Node, bool) {
	for _, src := range s.Sources {
		for _, n := range src.Nodes {
			if n.Name == name {
				return n, true
			}
		}
	}
	return Node{}, false
}

// FindSource returns a source by id or name.
func (s Store) FindSource(idOrName string) (Source, int, bool) {
	for i, src := range s.Sources {
		if src.ID == idOrName || src.Name == idOrName {
			return src, i, true
		}
	}
	return Source{}, -1, false
}

// UpsertSource replaces or appends a source by id.
func (s *Store) UpsertSource(src Source) {
	for i := range s.Sources {
		if s.Sources[i].ID == src.ID {
			prev := s.Sources[i]
			if src.Interval == 0 {
				src.Interval = prev.Interval
			}
			src.Error = ""
			src.Nodes = MergeNodeMetaFromPrevious(prev.Nodes, src.Nodes)
			s.Sources[i] = src
			return
		}
	}
	s.Sources = append(s.Sources, src)
}

// RemoveSource deletes a source by id or name.
func (s *Store) RemoveSource(idOrName string) error {
	_, i, ok := s.FindSource(idOrName)
	if !ok {
		return fmt.Errorf("来源不存在：%s", idOrName)
	}
	removed := s.Sources[i]
	s.Sources = append(s.Sources[:i], s.Sources[i+1:]...)
	removedIDs := map[string]bool{}
	for _, n := range removed.Nodes {
		removedIDs[n.ID] = true
	}
	s.PruneChainsAfterNodeRemoval(removedIDs)
	if s.Selected != "" {
		for _, n := range removed.Nodes {
			if n.ID == s.Selected {
				if _, ok := s.Find(s.Selected); !ok {
					s.ClearRoute()
				}
				break
			}
		}
	}
	return nil
}

// Endpoint returns socks5:// (local DNS). Prefer ProxyURLH for client use.
func (s Store) Endpoint() string {
	u := url.URL{
		Scheme: "socks5",
		User:   url.UserPassword(s.Auth.Username, s.Auth.Password),
		Host:   fmt.Sprintf("127.0.0.1:%d", s.Port),
	}
	return u.String()
}

// ProxyURLH returns socks5h:// so destination DNS happens remotely.
func (s Store) ProxyURLH() string {
	u := url.URL{
		Scheme: "socks5h",
		User:   url.UserPassword(s.Auth.Username, s.Auth.Password),
		Host:   fmt.Sprintf("127.0.0.1:%d", s.Port),
	}
	return u.String()
}

// HTTPProxyURL returns http://user:pass@127.0.0.1:<mixed-port> for the mixed listener.
func (s Store) HTTPProxyURL() string {
	u := url.URL{
		Scheme: "http",
		User:   url.UserPassword(s.Auth.Username, s.Auth.Password),
		Host:   fmt.Sprintf("127.0.0.1:%d", s.Port),
	}
	return u.String()
}

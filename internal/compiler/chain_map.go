package compiler

import (
	"fmt"

	"github.com/Yang1999222/proxyctl/internal/store"
)

// ChainMapHop is one hop in the active route with Mihomo proxy name (P3.1).
type ChainMapHop struct {
	Index      int    `json:"index"`
	NodeID     string `json:"node_id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	SourceID   string `json:"source_id"`
	SourceName string `json:"source_name"`
	MihomoName string `json:"mihomo_name"`
	Role       string `json:"role"` // entry, transit, egress
}

// ChainMap describes the compiled dialer-proxy path for the active store route.
func ChainMap(s store.Store) (hops []ChainMapHop, egressMihomo string, err error) {
	s = cloneStore(s)
	if err := s.NormalizeRoute(); err != nil {
		return nil, "", err
	}
	if len(s.RouteHops) == 0 {
		return nil, "", nil
	}
	reg, err := BuildProxyNameRegistry(s)
	if err != nil {
		return nil, "", err
	}
	n := len(s.RouteHops)
	hops = make([]ChainMapHop, 0, n)
	hopNames, err := RouteHopDialerNames(s, reg)
	if err != nil {
		return nil, "", err
	}
	for i, rh := range s.RouteHops {
		if rh.Relay != nil {
			hops = append(hops, ChainMapHop{
				Index:      i,
				Name:       rh.Relay.Strategy + " relay",
				Type:       "relay",
				MihomoName: hopNames[i],
				Role:       hopRole(i, n),
			})
			continue
		}
		node, ok := s.Find(rh.NodeID)
		if !ok {
			return nil, "", fmt.Errorf("第 %d 跳节点不存在", i+1)
		}
		mihomo, ok := reg.mihomoName(rh.NodeID)
		if !ok {
			return nil, "", fmt.Errorf("第 %d 跳无 mihomo 名", i+1)
		}
		srcName, srcID := sourceForNode(s, rh.NodeID)
		hops = append(hops, ChainMapHop{
			Index:      i,
			NodeID:     rh.NodeID,
			Name:       node.Name,
			Type:       node.Type,
			SourceID:   srcID,
			SourceName: srcName,
			MihomoName: mihomo,
			Role:       hopRole(i, n),
		})
	}
	return hops, hops[len(hops)-1].MihomoName, nil
}

func hopRole(i, n int) string {
	if n <= 1 {
		return "egress"
	}
	if i == 0 {
		return "entry"
	}
	if i == n-1 {
		return "egress"
	}
	return "transit"
}

func sourceForNode(s store.Store, nodeID string) (name, id string) {
	for _, src := range s.Sources {
		for _, n := range src.Nodes {
			if n.ID == nodeID {
				return src.Name, src.ID
			}
		}
	}
	return "", ""
}

// LabelMihomoChain maps mihomo connection chain labels to catalog node ids where known.
func LabelMihomoChain(s store.Store, chain []string) []map[string]string {
	reg, err := BuildProxyNameRegistry(s)
	if err != nil {
		return nil
	}
	inv := reg.inverse()
	out := make([]map[string]string, 0, len(chain))
	for _, label := range chain {
		row := map[string]string{"mihomo": label}
		if label == store.GroupName {
			row["kind"] = "group"
		} else if id, ok := inv[label]; ok {
			row["kind"] = "node"
			row["node_id"] = id
			if n, ok := s.Find(id); ok {
				row["name"] = n.Name
			}
		} else {
			row["kind"] = "unknown"
		}
		out = append(out, row)
	}
	return out
}
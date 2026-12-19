package store

import (
	"encoding/json"
	"os"
	"strconv"
)

// AppliedHop is a credential-free hop from the last successfully written runtime config.
type AppliedHop struct {
	ID         string `json:"id,omitempty"`
	Name       string `json:"name"`
	Type       string `json:"type,omitempty"`
	SourceName string `json:"source_name,omitempty"`
	Role       string `json:"role,omitempty"`
}

// AppliedRuntime records the route that was last compiled into config.yaml.
// It never stores local proxy credentials or node secrets.
type AppliedRuntime struct {
	Selected      string       `json:"selected,omitempty"`
	ActiveChainID string       `json:"active_chain_id,omitempty"`
	Hops          []AppliedHop `json:"hops"`
}

// SnapshotApplied builds a display snapshot from the current store route.
func SnapshotApplied(st Store) AppliedRuntime {
	out := AppliedRuntime{
		Selected:      st.Selected,
		ActiveChainID: st.ActiveChainID,
		Hops:          []AppliedHop{},
	}
	n := len(st.RouteHops)
	for i, h := range st.RouteHops {
		hop := AppliedHop{ID: h.NodeID, Role: hopRole(i, n)}
		if h.NodeID != "" {
			if node, ok := st.Find(h.NodeID); ok {
				hop.Name = node.Name
				hop.Type = node.Type
				hop.SourceName = sourceNameFor(st, node.ID)
			} else {
				hop.Name = h.NodeID
			}
		} else if h.Relay != nil {
			hop.Name = "中转组"
			hop.Type = "relay"
		} else if h.Filter != nil {
			hop.Name = "筛选入口"
			hop.Type = "filter"
		} else {
			hop.Name = "未命名跳"
		}
		out.Hops = append(out.Hops, hop)
	}
	if n == 0 && st.Selected != "" {
		if node, ok := st.Find(st.Selected); ok {
			out.Hops = append(out.Hops, AppliedHop{
				ID: node.ID, Name: node.Name, Type: node.Type,
				SourceName: sourceNameFor(st, node.ID), Role: "exit",
			})
		}
	}
	return out
}

func hopRole(i, n int) string {
	if n <= 1 {
		return "exit"
	}
	if i == 0 {
		return "transit"
	}
	if i == n-1 {
		return "exit"
	}
	return "hop"
}

func sourceNameFor(st Store, nodeID string) string {
	for _, src := range st.Sources {
		for _, n := range src.Nodes {
			if n.ID == nodeID {
				return src.Name
			}
		}
	}
	return ""
}

// RefreshAppliedNames updates hop labels from the current catalog when nodes still exist.
func (a *AppliedRuntime) RefreshAppliedNames(st Store) {
	if a == nil {
		return
	}
	for i, h := range a.Hops {
		if h.ID == "" {
			continue
		}
		if node, ok := st.Find(h.ID); ok {
			a.Hops[i].Name = node.Name
			a.Hops[i].Type = node.Type
			a.Hops[i].SourceName = sourceNameFor(st, node.ID)
		}
	}
}

// SaveAppliedRuntime writes the last applied route snapshot with private permissions.
func SaveAppliedRuntime(path string, st Store) error {
	snap := SnapshotApplied(st)
	if snap.Hops == nil {
		snap.Hops = []AppliedHop{}
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	return WriteBytes(path, append(data, '\n'))
}

// LoadAppliedRuntime reads the last applied route snapshot.
func LoadAppliedRuntime(path string) (AppliedRuntime, error) {
	var snap AppliedRuntime
	b, err := os.ReadFile(path)
	if err != nil {
		return snap, err
	}
	if err := json.Unmarshal(b, &snap); err != nil {
		return snap, err
	}
	if snap.Hops == nil {
		snap.Hops = []AppliedHop{}
	}
	return snap, nil
}

// MaskedSOCKSURL is the overview display form of the local mixed SOCKS listener.
func MaskedSOCKSURL(port int) string {
	return "socks5h://***@127.0.0.1:" + strconv.Itoa(port)
}

// MaskedHTTPURL is the overview display form of the local mixed HTTP listener.
func MaskedHTTPURL(port int) string {
	return "http://***@127.0.0.1:" + strconv.Itoa(port)
}

package store

import (
	"errors"
	"fmt"
	"strings"
)

const relayGroupPrefix = "pc_relay_"

// RelayGroupName returns the Mihomo proxy-group name for hop index i (0-based).
func RelayGroupName(i int) string {
	return fmt.Sprintf("%s%d", relayGroupPrefix, i)
}

// NormalizeRelay validates relay strategy and member selection.
func NormalizeRelay(r *RelayGroup) error {
	if r == nil {
		return errors.New("relay 不能为空")
	}
	r.Strategy = strings.ToLower(strings.TrimSpace(r.Strategy))
	switch r.Strategy {
	case RelayFallback, RelayURLTest:
	default:
		return fmt.Errorf("relay.strategy 须为 %s 或 %s", RelayFallback, RelayURLTest)
	}
	r.SourceID = strings.TrimSpace(r.SourceID)
	for i, id := range r.NodeIDs {
		r.NodeIDs[i] = strings.TrimSpace(id)
	}
	if r.SourceID == "" && len(r.NodeIDs) == 0 {
		return errors.New("relay 须指定 source_id 或 node_ids")
	}
	return nil
}

// RelayMemberIDs lists node ids included in a relay hop.
func (s Store) RelayMemberIDs(r RelayGroup) ([]string, error) {
	if err := NormalizeRelay(&r); err != nil {
		return nil, err
	}
	if len(r.NodeIDs) > 0 {
		out := make([]string, 0, len(r.NodeIDs))
		for _, id := range r.NodeIDs {
			n, ok := s.Find(id)
			if !ok {
				return nil, fmt.Errorf("relay 节点不存在：%s", id)
			}
			if reason := BlockedReason(n); reason != "" {
				return nil, fmt.Errorf("relay 节点 %q 不可用：%s", n.Name, reason)
			}
			out = append(out, id)
		}
		return out, nil
	}
	var out []string
	for _, src := range s.Sources {
		if src.ID != r.SourceID && src.Name != r.SourceID {
			continue
		}
		for _, n := range src.Nodes {
			if reason := BlockedReason(n); reason != "" {
				continue
			}
			out = append(out, n.ID)
		}
		break
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("relay source %q 无可用节点", r.SourceID)
	}
	return out, nil
}
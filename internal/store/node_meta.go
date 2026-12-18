package store

import (
	"fmt"
	"strings"
	"time"
)

// UnlockEntry is manual/imported streaming unlock metadata (P4.2-C).
type UnlockEntry struct {
	Status    string `json:"status"`
	Region    string `json:"region,omitempty"`
	CheckedAt string `json:"checked_at,omitempty"`
	Source    string `json:"source,omitempty"`
}

// NodeMeta holds non-compiler node annotations.
type NodeMeta struct {
	Unlock map[string]UnlockEntry `json:"unlock,omitempty"`
}

var allowedUnlockStatus = map[string]bool{
	"unlocked": true,
	"blocked":  true,
	"unknown":  true,
}

// NormalizeUnlockMap validates keys and fills defaults for manual edits.
func NormalizeUnlockMap(in map[string]UnlockEntry) (map[string]UnlockEntry, error) {
	if len(in) == 0 {
		return nil, nil
	}
	out := make(map[string]UnlockEntry, len(in))
	now := time.Now().UTC().Format(time.RFC3339)
	for k, e := range in {
		key := normalizeUnlockKey(k)
		if key == "" {
			continue
		}
		st := strings.ToLower(strings.TrimSpace(e.Status))
		if !allowedUnlockStatus[st] {
			return nil, fmt.Errorf("解锁状态无效：%q（允许 unlocked/blocked/unknown）", e.Status)
		}
		e.Status = st
		e.Region = strings.TrimSpace(e.Region)
		if strings.TrimSpace(e.Source) == "" {
			e.Source = "manual"
		}
		if strings.TrimSpace(e.CheckedAt) == "" {
			e.CheckedAt = now
		}
		out[key] = e
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func normalizeUnlockKey(k string) string {
	k = strings.ToLower(strings.TrimSpace(k))
	if k == "" || len(k) > 32 {
		return ""
	}
	for _, r := range k {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return ""
	}
	return k
}

// SetNodeUnlock replaces unlock labels for a node (nil/empty clears).
func (s *Store) SetNodeUnlock(nodeID string, unlock map[string]UnlockEntry) error {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return fmt.Errorf("node_id 无效")
	}
	norm, err := NormalizeUnlockMap(unlock)
	if err != nil {
		return err
	}
	for si := range s.Sources {
		for ni := range s.Sources[si].Nodes {
			if s.Sources[si].Nodes[ni].ID != nodeID {
				continue
			}
			if norm == nil {
				s.Sources[si].Nodes[ni].Meta = nil
			} else {
				s.Sources[si].Nodes[ni].Meta = &NodeMeta{Unlock: norm}
			}
			return nil
		}
	}
	return fmt.Errorf("节点不存在：%s", nodeID)
}

// MergeNodeMetaFromPrevious copies unlock meta onto refreshed nodes with matching ids.
func MergeNodeMetaFromPrevious(prev, next []Node) []Node {
	if len(prev) == 0 {
		return next
	}
	metaByID := map[string]*NodeMeta{}
	for _, n := range prev {
		if n.Meta == nil || len(n.Meta.Unlock) == 0 {
			continue
		}
		cp := *n.Meta
		if cp.Unlock != nil {
			u := make(map[string]UnlockEntry, len(cp.Unlock))
			for k, v := range cp.Unlock {
				u[k] = v
			}
			cp.Unlock = u
		}
		metaByID[n.ID] = &cp
	}
	if len(metaByID) == 0 {
		return next
	}
	out := make([]Node, len(next))
	copy(out, next)
	for i := range out {
		if m, ok := metaByID[out[i].ID]; ok {
			cp := *m
			out[i].Meta = &cp
		}
	}
	return out
}
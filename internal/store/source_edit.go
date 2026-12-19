package store

import (
	"fmt"
	"strings"
)

// NormalizeSourceName trims and validates a source display name.
func NormalizeSourceName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > MaxSourceNameBytes {
		return "", fmt.Errorf("请填写 1–%d 字节的来源名称", MaxSourceNameBytes)
	}
	return name, nil
}

// SourceNameTaken reports whether another source already uses name.
func (s Store) SourceNameTaken(name, exceptID string) bool {
	for _, src := range s.Sources {
		if src.ID != exceptID && src.Name == name {
			return true
		}
	}
	return false
}

// RenameSource changes a source display name without changing its id or nodes.
func (s *Store) RenameSource(idOrName, name string) error {
	name, err := NormalizeSourceName(name)
	if err != nil {
		return err
	}
	src, i, ok := s.FindSource(idOrName)
	if !ok {
		return fmt.Errorf("来源不存在：%s", idOrName)
	}
	if s.SourceNameTaken(name, src.ID) {
		return fmt.Errorf("来源名称已存在：%s", name)
	}
	src.Name = name
	s.Sources[i] = src
	return nil
}

// PruneMissingSourceNodes drops chain/route references to nodes that disappeared
// after a source was replaced.
func (s *Store) PruneMissingSourceNodes(prev []Node) {
	present := map[string]bool{}
	for _, src := range s.Sources {
		for _, n := range src.Nodes {
			present[n.ID] = true
		}
	}
	removed := map[string]bool{}
	for _, n := range prev {
		if n.ID != "" && !present[n.ID] {
			removed[n.ID] = true
		}
	}
	s.PruneChainsAfterNodeRemoval(removed)
	if s.Selected != "" {
		if _, ok := s.Find(s.Selected); !ok {
			s.ClearRoute()
		}
	}
}

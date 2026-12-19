package importx

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
)

// SkipSummary counts skipped nodes by kind so the UI can tell dedup apart
// from unsupported protocols and invalid entries. It carries no node config.
type SkipSummary struct {
	Duplicate        int            `json:"duplicate"`
	Unsupported      int            `json:"unsupported"`
	UnsupportedTypes map[string]int `json:"unsupported_types,omitempty"`
	Invalid          int            `json:"invalid"`
}

// IssueKind returns the issue's kind, inferring it for sources saved before
// NodeIssue.Kind existed.
func IssueKind(s store.NodeIssue) string {
	switch s.Kind {
	case store.IssueDuplicate, store.IssueUnsupported, store.IssueInvalid:
		return s.Kind
	}
	switch {
	case strings.Contains(s.Reason, "重复"):
		return store.IssueDuplicate
	case strings.Contains(s.Reason, "协议暂不支持"):
		return store.IssueUnsupported
	default:
		return store.IssueInvalid
	}
}

// String renders e.g. "6 个重复节点；1 个协议不支持（wireguard×1）".
func (s *SkipSummary) String() string {
	if s == nil {
		return ""
	}
	var parts []string
	if s.Duplicate > 0 {
		parts = append(parts, fmt.Sprintf("%d 个重复节点", s.Duplicate))
	}
	if s.Unsupported > 0 {
		names := make([]string, 0, len(s.UnsupportedTypes))
		for t := range s.UnsupportedTypes {
			names = append(names, t)
		}
		sort.Strings(names)
		for i, t := range names {
			names[i] = fmt.Sprintf("%s×%d", t, s.UnsupportedTypes[t])
		}
		parts = append(parts, fmt.Sprintf("%d 个协议不支持（%s）", s.Unsupported, strings.Join(names, "、")))
	}
	if s.Invalid > 0 {
		parts = append(parts, fmt.Sprintf("%d 个无效节点", s.Invalid))
	}
	return strings.Join(parts, "；")
}

// SummarizeSkips returns nil when nothing was skipped.
func SummarizeSkips(skipped []store.NodeIssue) *SkipSummary {
	if len(skipped) == 0 {
		return nil
	}
	out := &SkipSummary{}
	for _, s := range skipped {
		switch IssueKind(s) {
		case store.IssueDuplicate:
			out.Duplicate++
		case store.IssueUnsupported:
			out.Unsupported++
			typ := truncate(strings.TrimSpace(s.Type), 20)
			if typ == "" {
				typ = "unknown"
			}
			if out.UnsupportedTypes == nil {
				out.UnsupportedTypes = map[string]int{}
			}
			out.UnsupportedTypes[typ]++
		default:
			out.Invalid++
		}
	}
	return out
}

package compiler

import (
	"fmt"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/importx"
	"github.com/Yang1999222/proxyctl/internal/store"
)

// ResidentialSlotMihomoName is the stable proxy name for slot index 1–3.
func ResidentialSlotMihomoName(index int) string {
	return fmt.Sprintf("res:slot%d", index)
}

// BuildResidentialSlots compiles configured slots into Mihomo proxies with dialer-proxy.
// Saved slots stay on the store; they are omitted from runtime while advanced is off.
func BuildResidentialSlots(s store.Store, dialerProxy string) ([]map[string]any, []string, string, error) {
	if !s.AdvancedFeatures {
		return nil, nil, "", nil
	}
	res := s.Residential
	if len(res.Slots) == 0 {
		return nil, nil, "", nil
	}
	if err := store.NormalizeResidential(&res); err != nil {
		return nil, nil, "", err
	}
	activeName := ""
	var proxies []map[string]any
	var names []string
	for _, sl := range res.Slots {
		name := ResidentialSlotMihomoName(sl.Index)
		if strings.TrimSpace(sl.URI) == "" && !sl.IsDynamic {
			if sl.Index == res.ActiveSlot {
				activeName = name
			}
			continue
		}
		if sl.IsDynamic && strings.TrimSpace(sl.URI) == "" {
			continue
		}
		parsed, err := importx.ParseProxyURI("residential", sl.URI)
		if err != nil {
			return nil, nil, "", fmt.Errorf("住宅槽 %d: %w", sl.Index, err)
		}
		if len(parsed.Source.Nodes) == 0 {
			continue
		}
		cfg := cloneMap(parsed.Source.Nodes[0].Config)
		cfg["name"] = name
		cfg["type"] = parsed.Source.Nodes[0].Type
		if dialerProxy != "" {
			cfg["dialer-proxy"] = dialerProxy
		}
		proxies = append(proxies, cfg)
		names = append(names, name)
		if sl.Index == res.ActiveSlot {
			activeName = name
		}
	}
	return proxies, names, activeName, nil
}

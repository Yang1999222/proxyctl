package compiler

import "github.com/Yang1999222/proxyctl/internal/store"

// TunBlock maps diagnostics TUN preferences to Mihomo tun section (P3.2).
// advanced must be true; saved tun_enabled is ignored while the switch is off.
func TunBlock(advanced bool, d store.Diagnostics) map[string]any {
	if !advanced || !d.TunEnabled {
		return nil
	}
	stack := d.TunStack
	if stack == "" {
		stack = store.TunStackSystem
	}
	autoRoute := !d.TunDisableAutoRoute
	block := map[string]any{
		"enable":                true,
		"stack":                 stack,
		"auto-route":            autoRoute,
		"auto-detect-interface": true,
	}
	if autoRoute {
		block["dns-hijack"] = []any{"any:53"}
	}
	return block
}

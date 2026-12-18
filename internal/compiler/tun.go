package compiler

import "github.com/Yang1999222/proxyctl/internal/store"

// TunBlock maps diagnostics TUN preferences to Mihomo tun section (P3.2).
func TunBlock(d store.Diagnostics) map[string]any {
	if !d.TunEnabled {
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
package compiler

import "fmt"

// ExitHopIndex returns the proxy name index for the active egress hop.
func ExitHopIndex(hopCount int) int {
	if hopCount < 1 {
		return 0
	}
	return hopCount - 1
}

// HopName is the mihomo proxy name for hop index i.
func HopName(i int) string {
	return fmt.Sprintf("hop%d", i)
}

// ExitHopName is the legacy hop{i} egress name; prefer ExitProxyName with a store.
func ExitHopName(hopCount int) string {
	return HopName(ExitHopIndex(hopCount))
}
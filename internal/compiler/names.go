package compiler

import (
	"fmt"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
)

// NamespacedProxyName is the mihomo proxy name: <source>:<node display name> (vpnkit-style).
// Display names in the store/UI are unchanged; this only sanitizes the compiled mihomo identifier.
func NamespacedProxyName(sourceName, nodeName string) string {
	return sanitizeMihomoProxyLabel(sourceName) + ":" + sanitizeMihomoProxyLabel(nodeName)
}

func sanitizeLabel(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "_"
	}
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

// sanitizeMihomoProxyLabel removes the case-sensitive substring DIRECT from compile-time proxy
// names so assertConfigNoDirectLeak is not tripped by user node/source labels (e.g. US-DIRECT-Node).
func sanitizeMihomoProxyLabel(s string) string {
	s = sanitizeLabel(s)
	for {
		i := strings.Index(s, "DIRECT")
		if i < 0 {
			break
		}
		s = s[:i] + "Direct" + s[i+len("DIRECT"):]
	}
	return s
}

type proxyNameRegistry struct {
	byNodeID map[string]string
	// origName -> namespaced when unique across the catalog
	uniqueOrig map[string]string
	// sourceName + "\x00" + origName -> namespaced
	bySourceOrig map[string]string
}

func registryKey(source, orig string) string {
	return source + "\x00" + orig
}

func originalProxyName(n store.Node) string {
	if v, ok := n.Config["name"].(string); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return strings.TrimSpace(n.Name)
}

// BuildProxyNameRegistry assigns a unique mihomo name per catalog node.
func BuildProxyNameRegistry(s store.Store) (*proxyNameRegistry, error) {
	origCount := map[string]int{}
	type pending struct {
		src  store.Source
		node store.Node
		orig string
	}
	var items []pending
	for _, src := range s.Sources {
		for _, n := range src.Nodes {
			if store.BlockedReason(n) != "" {
				continue
			}
			orig := originalProxyName(n)
			origCount[orig]++
			items = append(items, pending{src, n, orig})
		}
	}
	reg := &proxyNameRegistry{
		byNodeID:     make(map[string]string, len(items)),
		uniqueOrig:   make(map[string]string),
		bySourceOrig: make(map[string]string),
	}
	used := map[string]string{}
	for _, it := range items {
		base := NamespacedProxyName(it.src.Name, it.orig)
		name := base
		for seq := 2; used[name] != "" && used[name] != it.node.ID; seq++ {
			name = fmt.Sprintf("%s#%d", base, seq)
		}
		used[name] = it.node.ID
		reg.byNodeID[it.node.ID] = name
		reg.bySourceOrig[registryKey(it.src.Name, it.orig)] = name
		if origCount[it.orig] == 1 {
			reg.uniqueOrig[it.orig] = name
		}
	}
	return reg, nil
}

func (r *proxyNameRegistry) mihomoName(nodeID string) (string, bool) {
	n, ok := r.byNodeID[nodeID]
	return n, ok
}

func (r *proxyNameRegistry) inverse() map[string]string {
	inv := make(map[string]string, len(r.byNodeID))
	for id, name := range r.byNodeID {
		inv[name] = id
	}
	return inv
}

// ExitProxyName is the Mihomo proxy name for the active route egress hop.
func ExitProxyName(s store.Store) (string, error) {
	if len(s.RouteHops) == 0 {
		return "", fmt.Errorf("无活跃链路")
	}
	reg, err := BuildProxyNameRegistry(s)
	if err != nil {
		return "", err
	}
	id := s.RouteHops[len(s.RouteHops)-1].NodeID
	name, ok := reg.mihomoName(id)
	if !ok {
		return "", fmt.Errorf("出口节点不在目录中")
	}
	return name, nil
}

// rewriteDialerProxy applies vpnkit-style second pass: map subscription names to namespaced names.
func (r *proxyNameRegistry) rewriteDialerProxy(cfg map[string]any, src store.Source) {
	dp, ok := cfg["dialer-proxy"].(string)
	if !ok || strings.TrimSpace(dp) == "" {
		return
	}
	dp = strings.TrimSpace(dp)
	if dp == store.GroupName || strings.HasSuffix(dp, "-auto") {
		return
	}
	if v, ok := r.bySourceOrig[registryKey(src.Name, dp)]; ok {
		cfg["dialer-proxy"] = v
		return
	}
	if v, ok := r.uniqueOrig[dp]; ok {
		cfg["dialer-proxy"] = v
	}
}
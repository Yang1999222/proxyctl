// Package store owns the persistent proxy catalog and route selection.
//
// The shape is informed by the public Store / Source / Node / RouteHop
// concepts from Lee-xeo/Claude-Cage (MIT). This package is an independent
// implementation and does not copy Cage source.
package store

import "time"

const (
	Version            = 1
	DefaultPort        = 17890
	MaxImportBytes     = 10 << 20
	MaxStoreBytes      = 32 << 20
	MaxSourceNameBytes = 100
	MaxNodesPerSource  = 3000
	GroupName          = "ROUTE"
)

const (
	FetchViaRoute  = "route"
	FetchViaDirect = "direct"
	SourceKindFile = "file"
	SourceKindURL  = "url"
)

const (
	RelayFallback = "fallback"
	RelayURLTest  = "url-test"
)

// Auth is the local mixed-port credential pair.
type Auth struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// Node is one imported proxy endpoint. Config holds Mihomo-compatible fields.
type Node struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Type   string         `json:"type"`
	Config map[string]any `json:"config"`
	Meta   *NodeMeta      `json:"meta,omitempty"`
}

// NodeIssue kinds separate dedup skips from protocol and validation skips.
const (
	IssueDuplicate   = "duplicate"
	IssueUnsupported = "unsupported"
	IssueInvalid     = "invalid"
)

// NodeIssue describes a skipped import candidate without leaking credentials.
type NodeIssue struct {
	Index  int    `json:"index,omitempty"`
	Name   string `json:"name,omitempty"`
	Type   string `json:"type,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Reason string `json:"reason"`
}

// RelayGroup is reserved for P1 automatic transit hops.
type RelayGroup struct {
	Strategy string   `json:"strategy"`
	SourceID string   `json:"source_id,omitempty"`
	NodeIDs  []string `json:"node_ids,omitempty"`
}

// RouteHop is one hop from entry to exit. Fixed node_id or P2.4 filter template.
type RouteHop struct {
	NodeID string      `json:"node_id,omitempty"`
	Filter *HopFilter  `json:"filter,omitempty"`
	Relay  *RelayGroup `json:"relay,omitempty"`
}

// Source is a subscription or local import of nodes.
type Source struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Kind      string      `json:"kind"`
	URL       string      `json:"url,omitempty"`
	FetchVia  string      `json:"fetch_via,omitempty"`
	Interval  int         `json:"interval"`
	Updated   time.Time   `json:"updated_at"`
	Attempted time.Time   `json:"attempted_at,omitempty"`
	Error     string      `json:"error,omitempty"`
	Usage     string      `json:"usage,omitempty"`
	Nodes     []Node      `json:"nodes"`
	Skipped   []NodeIssue `json:"skipped,omitempty"`
}

// RulePresets toggles compiled residential routing domains (P5.3 MVP).
type RulePresets struct {
	Google bool `json:"google,omitempty"`
	Stripe bool `json:"stripe,omitempty"`
	Claude bool `json:"claude,omitempty"`
}

// Diagnostics holds UI diagnostics preferences (P1 persistence; light enforcement).
type Diagnostics struct {
	StaticIP                    bool        `json:"static_ip"`
	BoundIPv4                   string      `json:"bound_ipv4,omitempty"`
	DNSPolicy                   string      `json:"dns_policy,omitempty"` // off, system, cloudflare, google
	FlushConnectionsAfterReload bool        `json:"flush_connections_after_reload,omitempty"`
	DirectDomains               []string    `json:"direct_domains,omitempty"`
	RouteDomains                []string    `json:"route_domains,omitempty"`
	RulePresets                 RulePresets `json:"rule_presets,omitempty"`
	// RuleMode is rule (default) or global. Direct mode is rejected.
	RuleMode            string `json:"rule_mode,omitempty"`
	TunEnabled          bool   `json:"tun_enabled,omitempty"`
	TunStack            string `json:"tun_stack,omitempty"` // system, gvisor
	TunDisableAutoRoute bool   `json:"tun_disable_auto_route,omitempty"`
	SystemProxyHint     bool   `json:"system_proxy_hint,omitempty"` // UI: remind mixed-port manual OS proxy
	// UnlockProbeEnabled gates P4.2 automatic unlock probes. Default false.
	UnlockProbeEnabled bool `json:"unlock_probe_enabled,omitempty"`
	// UnlockProbeTargets optionally overrides built-in HTTPS probe URLs. Empty uses the catalog.
	UnlockProbeTargets []UnlockProbeTarget `json:"unlock_probe_targets,omitempty"`
}

// UnlockProbeTarget is an optional HTTPS URL override for a known or custom probe key.
type UnlockProbeTarget struct {
	Key string `json:"key"`
	URL string `json:"url"`
}

// Store is the on-disk catalog at proxy/sources.json.
type Store struct {
	Version       int              `json:"version"`
	Revision      int              `json:"revision"`
	Port          int              `json:"port"`
	AutoPort      bool             `json:"auto_port"`
	Auth          Auth             `json:"auth"`
	Selected      string           `json:"selected"`
	RouteHops     []RouteHop       `json:"route_hops"`
	ActiveChainID string           `json:"active_chain_id,omitempty"`
	Chains        []NamedChain     `json:"chains,omitempty"`
	Profiles      []BrowserProfile `json:"profiles,omitempty"`
	AIAccounts    []AIAccount      `json:"ai_accounts,omitempty"`
	Diagnostics   Diagnostics      `json:"diagnostics,omitempty"`
	Residential   ResidentialSlots `json:"residential,omitempty"`
	// AdvancedFeatures gates TUN, the direct-domain whitelist, and residential slots.
	// Default off. Missing field or unreadable store is treated as off by the API.
	AdvancedFeatures bool     `json:"advanced_features,omitempty"`
	Sources          []Source `json:"sources"`
}

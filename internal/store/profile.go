package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	MaxProfiles          = 64
	MaxProfileNameBytes  = 100
	MaxProfileNotesBytes = 500
	DefaultWindowWidth   = 1366
	DefaultWindowHeight  = 860
	DefaultProfileLang   = "en-US"
	DefaultProbeTimeoutS = 10
	MinProfilePort       = 1024
	MaxProfilePort       = 65535

	BrowserKindAuto   = "auto"
	BrowserKindChrome = "chrome"
	BrowserKindEdge   = "edge"

	// AnchorMode values (docs/P8-DESIGN.md §3).
	AnchorModeAny     = "any"
	AnchorModeCountry = "country"
	AnchorModeRegion  = "region"
	AnchorModeCity    = "city"
	AnchorModeStatic  = "static"

	// ProfilePresetAI marks profiles created from the AI preset; it defaults
	// RequireSupportedArea to true at creation (docs/P8-DESIGN.md §2.2).
	ProfilePresetAI = "ai"

	// MonitorIntervalSec: -1 disables Supervisor polling; 0 means use DefaultMonitorIntervalSec.
	DefaultMonitorIntervalSec = 60
	MinMonitorIntervalSec     = 30
	MaxMonitorIntervalSec     = 600
)

// ExitAnchor is a snapshot of verified egress identity bound to a profile.
type ExitAnchor struct {
	IP          string    `json:"ip,omitempty"`
	CountryCode string    `json:"country_code,omitempty"` // ISO-3166-1 alpha-2 uppercase
	Region      string    `json:"region,omitempty"`
	City        string    `json:"city,omitempty"`
	Org         string    `json:"org,omitempty"`
	ASN         string    `json:"asn,omitempty"`
	BoundAt     time.Time `json:"bound_at,omitempty"`
}

// ExitPolicy defines fail-closed exit verification requirements for a profile.
type ExitPolicy struct {
	Enabled          bool     `json:"enabled"`
	AllowedCountries []string `json:"allowed_countries,omitempty"` // uppercase ISO-3166-1 alpha-2, e.g. ["US","JP"]
	BoundIPv4        string   `json:"bound_ipv4,omitempty"`
	MaxLatencyMS     int      `json:"max_latency_ms,omitempty"`
	TimeoutSec       int      `json:"timeout_sec,omitempty"` // default 10, clamped 3..30

	// P8.1b fields — omitted in older sources.json; NormalizeExitPolicy fills defaults.
	AnchorMode           string      `json:"anchor_mode,omitempty"`            // any|country|region|city|static; default any
	RequireSupportedArea *bool       `json:"require_supported_area,omitempty"` // nil = false; AI preset creation defaults to true
	MonitorIntervalSec   int         `json:"monitor_interval_sec,omitempty"`   // -1 off; 0 default 60; else 30..600
	CloseBrowserOnBreak  bool        `json:"close_browser_on_break,omitempty"` // default false
	StrictIPCollision    bool        `json:"strict_ip_collision,omitempty"`    // default warn; true = block (P8.1d)
	Anchor               *ExitAnchor `json:"anchor,omitempty"`
}

// FingerprintSpec holds basic browser isolation & display settings.
type FingerprintSpec struct {
	Lang         string `json:"lang,omitempty"`          // default "en-US"
	Timezone     string `json:"timezone,omitempty"`      // optional IANA tz (passed via TZ env)
	WindowWidth  int    `json:"window_width,omitempty"`  // default 1366 (640..3840)
	WindowHeight int    `json:"window_height,omitempty"` // default 860 (480..2160)
	UserAgent    string `json:"user_agent,omitempty"`    // optional, <=512 bytes, no CR/LF
}

// BrowserProfile binds an isolated browser environment to a named chain and local mixed listener.
type BrowserProfile struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Notes       string          `json:"notes,omitempty"`
	Preset      string          `json:"preset,omitempty"` // "" or ProfilePresetAI; fixed at creation
	ChainID     string          `json:"chain_id"`
	Browser     string          `json:"browser,omitempty"`
	Port        int             `json:"port"`
	Auth        Auth            `json:"auth"`
	ExitPolicy  ExitPolicy      `json:"exit_policy"`
	Fingerprint FingerprintSpec `json:"fingerprint,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`

	// CircuitBreak is runtime-only (sidecar profiles/<id>/circuit-break.json).
	// Never persisted inside sources.json; HydrateCircuitBreaks populates it.
	CircuitBreak *CircuitBreakState `json:"-"`
}

// BrowserProfilePublic is the redacted API projection of BrowserProfile.
// Proxy username and password are omitted; only the explicit copy-proxy action may return them.
type BrowserProfilePublic struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Notes        string             `json:"notes,omitempty"`
	Preset       string             `json:"preset,omitempty"`
	ChainID      string             `json:"chain_id"`
	ChainName    string             `json:"chain_name,omitempty"`
	ChainValid   bool               `json:"chain_valid"`
	Browser      string             `json:"browser"`
	Listen       string             `json:"listen"` // always "127.0.0.1"
	Port         int                `json:"port"`
	ExitPolicy   ExitPolicy         `json:"exit_policy"`
	Fingerprint  FingerprintSpec    `json:"fingerprint"`
	CircuitBreak *CircuitBreakState `json:"circuit_break,omitempty"` // read-only projection
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
}

// ValidProfileID reports whether id strictly matches ^prof_[0-9a-f]{12}$.
func ValidProfileID(id string) bool {
	if len(id) != 17 || !strings.HasPrefix(id, "prof_") {
		return false
	}
	for i := 5; i < len(id); i++ {
		c := id[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// NewProfileID generates a random profile id matching ^prof_[0-9a-f]{12}$.
func NewProfileID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "prof_" + hex.EncodeToString(b)
}

// ProfileGroupName returns the Mihomo proxy-group name for profile id.
func ProfileGroupName(id string) string {
	return "PROF_" + id
}

// ProfileListenerName returns the Mihomo listener name for profile id.
func ProfileListenerName(id string) string {
	return "prof_" + id
}

// ProxyURLH returns socks5h://user:pass@127.0.0.1:<port> for the profile listener.
func (p BrowserProfile) ProxyURLH() string {
	u := url.URL{
		Scheme: "socks5h",
		User:   url.UserPassword(p.Auth.Username, p.Auth.Password),
		Host:   fmt.Sprintf("127.0.0.1:%d", p.Port),
	}
	return u.String()
}

// HTTPProxyURL returns http://user:pass@127.0.0.1:<port> for the profile listener.
func (p BrowserProfile) HTTPProxyURL() string {
	u := url.URL{
		Scheme: "http",
		User:   url.UserPassword(p.Auth.Username, p.Auth.Password),
		Host:   fmt.Sprintf("127.0.0.1:%d", p.Port),
	}
	return u.String()
}

// NormalizeExitPolicy validates and normalizes an ExitPolicy in place.
func NormalizeExitPolicy(p *ExitPolicy) error {
	if p == nil {
		return errors.New("exit_policy 不能为空")
	}
	if len(p.AllowedCountries) > 0 {
		seen := make(map[string]bool, len(p.AllowedCountries))
		out := make([]string, 0, len(p.AllowedCountries))
		for _, raw := range p.AllowedCountries {
			cc := strings.ToUpper(strings.TrimSpace(raw))
			if cc == "" {
				continue
			}
			if len(cc) != 2 || cc[0] < 'A' || cc[0] > 'Z' || cc[1] < 'A' || cc[1] > 'Z' {
				return fmt.Errorf("无效国家代码：%q（须为 2 位 ISO-3166-1 alpha-2 代码）", raw)
			}
			if seen[cc] {
				continue
			}
			seen[cc] = true
			out = append(out, cc)
		}
		sort.Strings(out)
		if len(out) == 0 {
			p.AllowedCountries = nil
		} else {
			p.AllowedCountries = out
		}
	} else {
		p.AllowedCountries = nil
	}

	p.BoundIPv4 = strings.TrimSpace(p.BoundIPv4)
	if p.BoundIPv4 != "" {
		ip := net.ParseIP(p.BoundIPv4)
		if ip == nil || ip.To4() == nil {
			return errors.New("bound_ipv4 必须是 IPv4")
		}
		p.BoundIPv4 = ip.To4().String()
	}

	if p.MaxLatencyMS < 0 {
		return errors.New("max_latency_ms 不能为负数")
	}

	if p.TimeoutSec <= 0 {
		p.TimeoutSec = DefaultProbeTimeoutS
	} else if p.TimeoutSec < 3 {
		p.TimeoutSec = 3
	} else if p.TimeoutSec > 30 {
		p.TimeoutSec = 30
	}

	mode := strings.ToLower(strings.TrimSpace(p.AnchorMode))
	if mode == "" {
		mode = AnchorModeAny
	}
	switch mode {
	case AnchorModeAny, AnchorModeCountry, AnchorModeRegion, AnchorModeCity, AnchorModeStatic:
		p.AnchorMode = mode
	default:
		return fmt.Errorf("无效 anchor_mode：%q（须为 any|country|region|city|static）", p.AnchorMode)
	}

	if p.MonitorIntervalSec < -1 {
		return errors.New("monitor_interval_sec 不能小于 -1")
	}
	if p.MonitorIntervalSec > 0 {
		if p.MonitorIntervalSec < MinMonitorIntervalSec {
			p.MonitorIntervalSec = MinMonitorIntervalSec
		} else if p.MonitorIntervalSec > MaxMonitorIntervalSec {
			p.MonitorIntervalSec = MaxMonitorIntervalSec
		}
	}

	if p.Anchor != nil {
		if err := NormalizeExitAnchor(p.Anchor); err != nil {
			return err
		}
		if p.Anchor.IP == "" && p.Anchor.CountryCode == "" && p.Anchor.Region == "" && p.Anchor.City == "" &&
			p.Anchor.Org == "" && p.Anchor.ASN == "" && p.Anchor.BoundAt.IsZero() {
			p.Anchor = nil
		}
	}
	return nil
}

// NormalizeExitAnchor trims and validates optional anchor fields in place.
func NormalizeExitAnchor(a *ExitAnchor) error {
	if a == nil {
		return errors.New("anchor 不能为空")
	}
	a.IP = strings.TrimSpace(a.IP)
	if a.IP != "" {
		ip := net.ParseIP(a.IP)
		if ip == nil {
			return fmt.Errorf("无效 anchor.ip：%q", a.IP)
		}
		if v4 := ip.To4(); v4 != nil {
			a.IP = v4.String()
		} else {
			a.IP = ip.String()
		}
	}
	a.CountryCode = strings.ToUpper(strings.TrimSpace(a.CountryCode))
	if a.CountryCode != "" {
		if len(a.CountryCode) != 2 || a.CountryCode[0] < 'A' || a.CountryCode[0] > 'Z' ||
			a.CountryCode[1] < 'A' || a.CountryCode[1] > 'Z' {
			return fmt.Errorf("无效 anchor.country_code：%q", a.CountryCode)
		}
	}
	a.Region = strings.TrimSpace(a.Region)
	a.City = strings.TrimSpace(a.City)
	a.Org = strings.TrimSpace(a.Org)
	a.ASN = strings.TrimSpace(a.ASN)
	if len(a.Region) > 128 || len(a.City) > 128 || len(a.Org) > 256 || len(a.ASN) > 32 {
		return errors.New("anchor 地理字段过长")
	}
	return nil
}

// EffectiveMonitorIntervalSec returns the Supervisor poll interval.
// -1 → 0 (disabled); 0 → DefaultMonitorIntervalSec; else clamped to
// [MinMonitorIntervalSec, MaxMonitorIntervalSec] even if the policy was never normalized.
func EffectiveMonitorIntervalSec(p ExitPolicy) int {
	switch {
	case p.MonitorIntervalSec < 0:
		return 0
	case p.MonitorIntervalSec == 0:
		return DefaultMonitorIntervalSec
	case p.MonitorIntervalSec < MinMonitorIntervalSec:
		return MinMonitorIntervalSec
	case p.MonitorIntervalSec > MaxMonitorIntervalSec:
		return MaxMonitorIntervalSec
	}
	return p.MonitorIntervalSec
}

// RequireSupportedAreaEnabled reports whether supported-region checks apply.
func RequireSupportedAreaEnabled(p ExitPolicy) bool {
	return p.RequireSupportedArea != nil && *p.RequireSupportedArea
}

// NormalizeProfilePreset accepts "" (no preset) or ProfilePresetAI.
func NormalizeProfilePreset(raw string) (string, error) {
	preset := strings.ToLower(strings.TrimSpace(raw))
	switch preset {
	case "", ProfilePresetAI:
		return preset, nil
	default:
		return "", fmt.Errorf("无效 preset：%q（须为空或 %s）", raw, ProfilePresetAI)
	}
}

// applyPresetExitDefaults fills preset defaults that the caller left unset.
// An explicit require_supported_area=false is kept as the user's opt-out.
func applyPresetExitDefaults(preset string, ep *ExitPolicy) {
	if preset == ProfilePresetAI && ep.RequireSupportedArea == nil {
		on := true
		ep.RequireSupportedArea = &on
	}
}

// validatePresetExitPolicy rejects an AI-preset profile whose supported-area
// check would be silently bypassed by a disabled exit policy.
func validatePresetExitPolicy(preset string, ep ExitPolicy) error {
	if preset == ProfilePresetAI && RequireSupportedAreaEnabled(ep) && !ep.Enabled {
		return errors.New("AI 预设环境开启了支持地区校验，必须启用出口策略（如需关闭请显式关闭 require_supported_area）")
	}
	return nil
}

// NormalizeFingerprint fills defaults and validates bounds & control characters.
func NormalizeFingerprint(f *FingerprintSpec) error {
	if f == nil {
		return errors.New("fingerprint 不能为空")
	}
	if strings.ContainsAny(f.Lang, "\r\n\x00") {
		return errors.New("lang 不得包含换行或控制字符")
	}
	f.Lang = strings.TrimSpace(f.Lang)
	if f.Lang == "" {
		f.Lang = DefaultProfileLang
	}
	if len(f.Lang) > 64 {
		return errors.New("lang 长度不能超过 64 字节")
	}

	if strings.ContainsAny(f.Timezone, "\r\n\x00") {
		return errors.New("timezone 不得包含换行或控制字符")
	}
	f.Timezone = strings.TrimSpace(f.Timezone)
	if len(f.Timezone) > 128 {
		return errors.New("timezone 长度不能超过 128 字节")
	}

	if f.WindowWidth == 0 {
		f.WindowWidth = DefaultWindowWidth
	} else if f.WindowWidth < 640 || f.WindowWidth > 3840 {
		return errors.New("window_width 必须在 640–3840")
	}

	if f.WindowHeight == 0 {
		f.WindowHeight = DefaultWindowHeight
	} else if f.WindowHeight < 480 || f.WindowHeight > 2160 {
		return errors.New("window_height 必须在 480–2160")
	}

	if strings.ContainsAny(f.UserAgent, "\r\n\x00") {
		return errors.New("user_agent 不得包含换行或控制字符")
	}
	f.UserAgent = strings.TrimSpace(f.UserAgent)
	if len(f.UserAgent) > 512 {
		return errors.New("user_agent 长度不能超过 512 字节")
	}
	return nil
}

func normalizeBrowserKind(raw string) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(raw))
	if kind == "" {
		return BrowserKindAuto, nil
	}
	switch kind {
	case BrowserKindAuto, BrowserKindChrome, BrowserKindEdge:
		return kind, nil
	default:
		return "", fmt.Errorf("browser 须为 %s、%s 或 %s", BrowserKindAuto, BrowserKindChrome, BrowserKindEdge)
	}
}

// ResolveProfileChainHops resolves a profile's bound named chain into concrete hops.
// Falls back to LastResolvedIDs when filter resolution requires unavailable runtime delays.
func (s Store) ResolveProfileChainHops(chainID string) ([]RouteHop, NamedChain, error) {
	chainID = strings.TrimSpace(chainID)
	if chainID == "" {
		return nil, NamedChain{}, errors.New("未绑定链路")
	}
	ch, ok := s.FindChain(chainID)
	if !ok {
		return nil, NamedChain{}, fmt.Errorf("命名链路不存在：%s", chainID)
	}
	hops, err := s.ResolveHops(ch.Hops, nil)
	if err == nil {
		for i, h := range hops {
			if h.Relay != nil {
				if _, rerr := s.RelayMemberIDs(*h.Relay); rerr != nil {
					err = fmt.Errorf("第 %d 跳 relay：%w", i+1, rerr)
					break
				}
			}
		}
	}
	if err != nil {
		if len(ch.LastResolvedIDs) > 0 && !chainHasRelay(ch) {
			fallback, ferr := s.validateHopList(ch.LastResolvedIDs)
			if ferr == nil {
				return fallback, ch, nil
			}
		}
		return nil, ch, err
	}
	return hops, ch, nil
}

// RedactProfile returns a public view of p that never exposes Auth.Username or Auth.Password.
func RedactProfile(p BrowserProfile, s Store) BrowserProfilePublic {
	browser, err := normalizeBrowserKind(p.Browser)
	if err != nil {
		browser = BrowserKindAuto
	}
	ep := p.ExitPolicy
	_ = NormalizeExitPolicy(&ep)
	fp := p.Fingerprint
	_ = NormalizeFingerprint(&fp)

	var chainName string
	var chainValid bool
	if strings.TrimSpace(p.ChainID) != "" {
		_, ch, rerr := s.ResolveProfileChainHops(p.ChainID)
		chainName = ch.Name
		chainValid = rerr == nil
	}

	var cb *CircuitBreakState
	if p.CircuitBreak != nil && p.CircuitBreak.Active {
		cp := *p.CircuitBreak
		cb = &cp
	}

	return BrowserProfilePublic{
		ID:           p.ID,
		Name:         p.Name,
		Notes:        p.Notes,
		Preset:       p.Preset,
		ChainID:      p.ChainID,
		ChainName:    chainName,
		ChainValid:   chainValid,
		Browser:      browser,
		Listen:       "127.0.0.1",
		Port:         p.Port,
		ExitPolicy:   ep,
		Fingerprint:  fp,
		CircuitBreak: cb,
		CreatedAt:    p.CreatedAt,
		UpdatedAt:    p.UpdatedAt,
	}
}

// ValidateProfiles verifies IDs, ports, uniqueness, and mandatory credentials across all profiles.
func (s Store) ValidateProfiles() error {
	if len(s.Profiles) > MaxProfiles {
		return fmt.Errorf("隔离环境数量超过上限 %d", MaxProfiles)
	}
	seenIDs := make(map[string]bool, len(s.Profiles))
	seenPorts := make(map[int]bool, len(s.Profiles))
	for i, p := range s.Profiles {
		if !ValidProfileID(p.ID) {
			return fmt.Errorf("第 %d 个环境 ID 无效：%q", i+1, p.ID)
		}
		if seenIDs[p.ID] {
			return fmt.Errorf("环境 ID 重复：%s", p.ID)
		}
		seenIDs[p.ID] = true

		if p.Port < MinProfilePort || p.Port > MaxProfilePort {
			return fmt.Errorf("环境 %s 端口必须在 %d–%d", p.ID, MinProfilePort, MaxProfilePort)
		}
		if p.Port == s.Port {
			return fmt.Errorf("环境 %s 端口 %d 与全局端口冲突", p.ID, p.Port)
		}
		if seenPorts[p.Port] {
			return fmt.Errorf("环境 %s 端口 %d 与其他环境冲突", p.ID, p.Port)
		}
		seenPorts[p.Port] = true

		if strings.TrimSpace(p.Auth.Username) == "" || strings.TrimSpace(p.Auth.Password) == "" {
			return fmt.Errorf("环境 %s 缺少有效认证凭据", p.ID)
		}
		if err := NormalizeExitPolicy(&s.Profiles[i].ExitPolicy); err != nil {
			return fmt.Errorf("环境 %s exit_policy：%w", p.ID, err)
		}
	}
	return nil
}

// FindProfile returns a profile by exact ID first, then by Name.
func (s Store) FindProfile(idOrName string) (BrowserProfile, int, bool) {
	for i, p := range s.Profiles {
		if p.ID == idOrName {
			return p, i, true
		}
	}
	for i, p := range s.Profiles {
		if p.Name == idOrName {
			return p, i, true
		}
	}
	return BrowserProfile{}, -1, false
}

func (s Store) isProfilePortUsed(port int, excludeProfileID string) bool {
	if port == s.Port {
		return true
	}
	for _, p := range s.Profiles {
		if excludeProfileID != "" && p.ID == excludeProfileID {
			continue
		}
		if p.Port == port {
			return true
		}
	}
	return false
}

// AllocateProfilePort validates preferred port or picks a free loopback port without colliding
// with s.Port or other profiles (excluding excludeProfileID when updating).
func (s *Store) AllocateProfilePort(preferred int, excludeProfileID string) (int, error) {
	if preferred != 0 {
		if preferred < MinProfilePort || preferred > MaxProfilePort {
			return 0, fmt.Errorf("端口必须在 %d–%d", MinProfilePort, MaxProfilePort)
		}
		if s.isProfilePortUsed(preferred, excludeProfileID) {
			return 0, fmt.Errorf("端口 %d 已被占用", preferred)
		}
		return preferred, nil
	}
	for i := 0; i < 32; i++ {
		port, err := PickLoopbackPort()
		if err != nil {
			return 0, err
		}
		if port < MinProfilePort || port > MaxProfilePort {
			continue
		}
		if !s.isProfilePortUsed(port, excludeProfileID) {
			return port, nil
		}
	}
	return 0, errors.New("无法分配可用的本地监听端口")
}

// CreateProfile validates input, assigns ID/Auth/Port, appends to s.Profiles, and returns the created profile.
func (s *Store) CreateProfile(in BrowserProfile) (BrowserProfile, error) {
	if len(s.Profiles) >= MaxProfiles {
		return BrowserProfile{}, fmt.Errorf("最多支持 %d 个隔离环境", MaxProfiles)
	}
	if strings.ContainsAny(in.Name, "\r\n\x00") {
		return BrowserProfile{}, errors.New("环境名称不得包含换行或控制字符")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > MaxProfileNameBytes {
		return BrowserProfile{}, fmt.Errorf("环境名称须为 1–%d 字节", MaxProfileNameBytes)
	}
	for _, existing := range s.Profiles {
		if existing.Name == name {
			return BrowserProfile{}, fmt.Errorf("环境名称已存在：%s", name)
		}
	}

	notes := strings.TrimSpace(in.Notes)
	if len(notes) > MaxProfileNotesBytes {
		return BrowserProfile{}, fmt.Errorf("备注长度不能超过 %d 字节", MaxProfileNotesBytes)
	}

	browser, err := normalizeBrowserKind(in.Browser)
	if err != nil {
		return BrowserProfile{}, err
	}

	chainID := strings.TrimSpace(in.ChainID)
	if chainID != "" {
		ch, ok := s.FindChain(chainID)
		if !ok {
			return BrowserProfile{}, fmt.Errorf("命名链路不存在：%s", chainID)
		}
		chainID = ch.ID
	}

	preset, err := NormalizeProfilePreset(in.Preset)
	if err != nil {
		return BrowserProfile{}, err
	}

	ep := in.ExitPolicy
	if err := NormalizeExitPolicy(&ep); err != nil {
		return BrowserProfile{}, err
	}
	applyPresetExitDefaults(preset, &ep)
	if err := validatePresetExitPolicy(preset, ep); err != nil {
		return BrowserProfile{}, err
	}

	fp := in.Fingerprint
	if err := NormalizeFingerprint(&fp); err != nil {
		return BrowserProfile{}, err
	}

	port, err := s.AllocateProfilePort(in.Port, "")
	if err != nil {
		return BrowserProfile{}, err
	}

	id := NewProfileID()
	for {
		if _, _, exists := s.FindProfile(id); !exists {
			break
		}
		id = NewProfileID()
	}

	now := time.Now().UTC()
	p := BrowserProfile{
		ID:          id,
		Name:        name,
		Notes:       notes,
		Preset:      preset,
		ChainID:     chainID,
		Browser:     browser,
		Port:        port,
		Auth:        NewAuth(),
		ExitPolicy:  ep,
		Fingerprint: fp,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	s.Profiles = append(s.Profiles, p)
	return p, nil
}

// UpdateProfile updates mutable fields of an existing profile while preserving ID, Auth,
// CreatedAt, and any hydrated CircuitBreak (edit API must not clear an active break).
func (s *Store) UpdateProfile(id string, patch BrowserProfile) (BrowserProfile, error) {
	cur, idx, ok := s.FindProfile(id)
	if !ok {
		return BrowserProfile{}, fmt.Errorf("隔离环境不存在：%s", id)
	}
	preservedBreak := s.Profiles[idx].CircuitBreak

	if strings.ContainsAny(patch.Name, "\r\n\x00") {
		return BrowserProfile{}, errors.New("环境名称不得包含换行或控制字符")
	}
	if patch.Name != "" {
		name := strings.TrimSpace(patch.Name)
		if name == "" || len(name) > MaxProfileNameBytes {
			return BrowserProfile{}, fmt.Errorf("环境名称须为 1–%d 字节", MaxProfileNameBytes)
		}
		for i, existing := range s.Profiles {
			if i != idx && existing.Name == name {
				return BrowserProfile{}, fmt.Errorf("环境名称已存在：%s", name)
			}
		}
		cur.Name = name
	}

	notes := strings.TrimSpace(patch.Notes)
	if len(notes) > MaxProfileNotesBytes {
		return BrowserProfile{}, fmt.Errorf("备注长度不能超过 %d 字节", MaxProfileNotesBytes)
	}
	cur.Notes = notes

	chainID := strings.TrimSpace(patch.ChainID)
	if chainID != "" {
		ch, ok := s.FindChain(chainID)
		if !ok {
			return BrowserProfile{}, fmt.Errorf("命名链路不存在：%s", chainID)
		}
		chainID = ch.ID
	}
	cur.ChainID = chainID

	if strings.TrimSpace(patch.Browser) != "" {
		browser, err := normalizeBrowserKind(patch.Browser)
		if err != nil {
			return BrowserProfile{}, err
		}
		cur.Browser = browser
	} else if cur.Browser == "" {
		cur.Browser = BrowserKindAuto
	}

	if patch.Port != 0 && patch.Port != cur.Port {
		port, err := s.AllocateProfilePort(patch.Port, cur.ID)
		if err != nil {
			return BrowserProfile{}, err
		}
		cur.Port = port
	}

	ep := patch.ExitPolicy
	if err := NormalizeExitPolicy(&ep); err != nil {
		return BrowserProfile{}, err
	}
	if ep.RequireSupportedArea == nil {
		// Turning the check off must be explicit (false), never a side effect of an omitted field.
		ep.RequireSupportedArea = cur.ExitPolicy.RequireSupportedArea
	}
	if err := validatePresetExitPolicy(cur.Preset, ep); err != nil {
		return BrowserProfile{}, err
	}
	cur.ExitPolicy = ep

	fp := patch.Fingerprint
	if err := NormalizeFingerprint(&fp); err != nil {
		return BrowserProfile{}, err
	}
	cur.Fingerprint = fp
	cur.CircuitBreak = preservedBreak

	cur.UpdatedAt = time.Now().UTC()
	s.Profiles[idx] = cur
	return cur, nil
}

// DeleteProfile removes a profile by ID or name and returns the deleted record.
func (s *Store) DeleteProfile(id string) (BrowserProfile, error) {
	p, idx, ok := s.FindProfile(id)
	if !ok {
		return BrowserProfile{}, fmt.Errorf("隔离环境不存在：%s", id)
	}
	s.Profiles = append(s.Profiles[:idx], s.Profiles[idx+1:]...)
	s.UnbindAIAccountsFromProfile(p.ID)
	return p, nil
}

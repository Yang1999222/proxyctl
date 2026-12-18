package store

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	ResidentialSlotCount = 3
)

// SessionMode is dynamic residential session behavior (slot 3).
type SessionMode string

const (
	SessionSticky   SessionMode = "sticky"
	SessionRotating SessionMode = "rotating"
)

// ResidentialSlot holds one static or dynamic egress credential set.
type ResidentialSlot struct {
	Index       int         `json:"index"`
	Label       string      `json:"label"`
	URI         string      `json:"uri,omitempty"`
	IsDynamic   bool        `json:"is_dynamic"`
	SessionMode SessionMode `json:"session_mode,omitempty"`
	Country     string      `json:"country,omitempty"`
	SessionID   string      `json:"session_id,omitempty"`
}

// ResidentialSlots is the persisted three-slot residential egress model (Workbench 对标).
type ResidentialSlots struct {
	ActiveSlot int               `json:"active_slot"`
	Slots      []ResidentialSlot `json:"slots"`
}

var residentialCountries = map[string]bool{
	"JP": true, "US": true, "UK": true, "SG": true, "DE": true,
	"FR": true, "CA": true, "AU": true, "HK": true, "TW": true, "KR": true, "IN": true,
}

// DefaultResidentialSlots returns empty template slots (indices 1–3).
func DefaultResidentialSlots() ResidentialSlots {
	return ResidentialSlots{
		ActiveSlot: 1,
		Slots: []ResidentialSlot{
			{Index: 1, Label: "Slot 1 · 美国静态", IsDynamic: false, SessionMode: SessionSticky, Country: "US"},
			{Index: 2, Label: "Slot 2 · 英国静态", IsDynamic: false, SessionMode: SessionSticky, Country: "UK"},
			{Index: 3, Label: "Slot 3 · 动态住宅", IsDynamic: true, SessionMode: SessionRotating, Country: "JP"},
		},
	}
}

// NormalizeResidential merges input with defaults and validates fields.
func NormalizeResidential(in *ResidentialSlots) error {
	if in == nil {
		return errors.New("residential 无效")
	}
	def := DefaultResidentialSlots()
	if in.ActiveSlot < 1 || in.ActiveSlot > ResidentialSlotCount {
		in.ActiveSlot = def.ActiveSlot
	}
	byIndex := map[int]ResidentialSlot{}
	for _, sl := range in.Slots {
		if sl.Index < 1 || sl.Index > ResidentialSlotCount {
			continue
		}
		byIndex[sl.Index] = sl
	}
	out := make([]ResidentialSlot, 0, ResidentialSlotCount)
	for i := 1; i <= ResidentialSlotCount; i++ {
		sl := def.Slots[i-1]
		if cur, ok := byIndex[i]; ok {
			if label := strings.TrimSpace(cur.Label); label != "" {
				sl.Label = truncateRunes(label, 120)
			}
			sl.URI = strings.TrimSpace(cur.URI)
			if i == 3 {
				sl.IsDynamic = true
			} else {
				sl.IsDynamic = false
			}
			mode := SessionMode(strings.TrimSpace(string(cur.SessionMode)))
			if mode != SessionSticky && mode != SessionRotating {
				mode = sl.SessionMode
			}
			sl.SessionMode = mode
			country := strings.ToUpper(strings.TrimSpace(cur.Country))
			if residentialCountries[country] {
				sl.Country = country
			}
			sl.SessionID = strings.TrimSpace(cur.SessionID)
		}
		if sl.IsDynamic && sl.SessionID == "" {
			id, err := newResidentialSessionID()
			if err != nil {
				return err
			}
			sl.SessionID = id
		}
		if err := ValidateResidentialURI(sl.URI); err != nil {
			return fmt.Errorf("槽 %d: %w", i, err)
		}
		out = append(out, sl)
	}
	in.Slots = out
	return nil
}

// MergeResidentialURIs keeps existing URIs when the client omits them (empty string).
func MergeResidentialURIs(in *ResidentialSlots, prev ResidentialSlots) {
	prevBy := map[int]string{}
	for _, sl := range prev.Slots {
		prevBy[sl.Index] = sl.URI
	}
	for i := range in.Slots {
		if in.Slots[i].URI == "" {
			in.Slots[i].URI = prevBy[in.Slots[i].Index]
		}
	}
}

// MaskResidentialURI returns a UI-safe endpoint summary without credentials.
func MaskResidentialURI(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "未配置"
	}
	lower := strings.ToLower(raw)
	scheme := "socks5h"
	rest := raw
	switch {
	case strings.HasPrefix(lower, "socks5h://"):
		rest = raw[len("socks5h://"):]
	case strings.HasPrefix(lower, "socks5://"):
		scheme = "socks5"
		rest = raw[len("socks5://"):]
	default:
		return scheme + "://***"
	}
	at := strings.LastIndex(rest, "@")
	hostPart := rest
	if at >= 0 {
		hostPart = rest[at+1:]
	}
	hostPart = strings.Split(hostPart, "?")[0]
	hostPart = strings.Split(hostPart, "#")[0]
	if hostPart == "" {
		return scheme + "://***"
	}
	return fmt.Sprintf("%s://***@%s", scheme, hostPart)
}

// ResidentialSlotPublic is the API view without credentials.
type ResidentialSlotPublic struct {
	Index            int    `json:"index"`
	Label            string `json:"label"`
	EndpointSummary  string `json:"endpoint_summary"`
	URIConfigured    bool   `json:"uri_configured"`
	IsDynamic        bool   `json:"is_dynamic"`
	SessionMode      string `json:"session_mode"`
	Country          string `json:"country"`
	RotatedSessionID string `json:"rotated_session_id,omitempty"`
}

// PublicResidential returns redacted slots for GET /api/residential/slots.
func PublicResidential(r ResidentialSlots) map[string]any {
	slots := make([]ResidentialSlotPublic, 0, len(r.Slots))
	for _, sl := range r.Slots {
		pub := ResidentialSlotPublic{
			Index:           sl.Index,
			Label:           sl.Label,
			EndpointSummary: MaskResidentialURI(sl.URI),
			URIConfigured:   strings.TrimSpace(sl.URI) != "",
			IsDynamic:       sl.IsDynamic,
			SessionMode:     string(sl.SessionMode),
			Country:         sl.Country,
		}
		if sl.IsDynamic && sl.SessionID != "" {
			pub.RotatedSessionID = sl.SessionID[:min(8, len(sl.SessionID))] + "…"
		}
		slots = append(slots, pub)
	}
	return map[string]any{
		"active_slot": r.ActiveSlot,
		"slots":       slots,
	}
}

// RotateResidentialSession assigns a new session id on dynamic slot n.
func (r *ResidentialSlots) RotateResidentialSession(index int) error {
	if index < 1 || index > ResidentialSlotCount {
		return errors.New("槽位 index 必须是 1–3")
	}
	for i := range r.Slots {
		if r.Slots[i].Index != index {
			continue
		}
		if !r.Slots[i].IsDynamic {
			return errors.New("仅动态槽（槽 3）可轮换会话")
		}
		id, err := newResidentialSessionID()
		if err != nil {
			return err
		}
		r.Slots[i].SessionID = id
		return nil
	}
	return errors.New("未找到槽位")
}

func newResidentialSessionID() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func truncateRunes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

// ValidateResidentialURI checks static slot URIs are parseable proxy links (lightweight).
func ValidateResidentialURI(uri string) error {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return nil
	}
	if len(uri) > importMaxProxyURILen {
		return errors.New("URI 过长")
	}
	raw := uri
	if strings.HasPrefix(strings.ToLower(raw), "socks5") {
		u, err := url.Parse(strings.Replace(raw, "socks5h://", "http://", 1))
		if err != nil || u.Host == "" {
			return errors.New("socks5 URI 无效")
		}
		return nil
	}
	return nil
}

const importMaxProxyURILen = 4096
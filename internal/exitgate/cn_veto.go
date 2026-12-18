package exitgate

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/json"
	"net/netip"
	"strings"
	"sync"
	"time"
)

//go:embed data/cn_ipv4_cidrs.txt
var cnIPv4CIDRText []byte

//go:embed data/cn_ipv6_cidrs.txt
var cnIPv6CIDRText []byte

//go:embed data/cn_cidrs_meta.json
var cnCIDRMetaJSON []byte

// DefaultCNDataMaxAge is the age after which self-check should warn that CN
// CIDR data is stale (see docs/P8-DESIGN.md §2). Veto logic itself never
// weakens when data is stale.
const DefaultCNDataMaxAge = 180 * 24 * time.Hour

// MixedAllocationCIDRs lists coarse supersets that historically mixed CN and
// non-CN addresses (EnvGuardCC reference). They are intentionally NOT part of
// the offline veto set: P8 CN veto uses precise APNIC CN prefixes only and
// never trusts probe GeoIP to exempt mixed hits (docs/P8-DESIGN.md §1–§2).
var MixedAllocationCIDRs = []string{"116.192.0.0/10"}

type cnCIDRMeta struct {
	SourceURL   string `json:"source_url"`
	GeneratedAt string `json:"generated_at"`
	Registry    string `json:"registry"`
	IPv4Count   int    `json:"ipv4_count"`
	IPv6Count   int    `json:"ipv6_count"`
	Note        string `json:"note"`
}

var (
	cnTablesOnce sync.Once
	cnIPv4       []netip.Prefix
	cnIPv6       []netip.Prefix
	cnMeta       cnCIDRMeta
	cnLoadErr    error
)

func loadCNTables() {
	cnTablesOnce.Do(func() {
		cnIPv4, cnLoadErr = parseCIDRList(cnIPv4CIDRText)
		if cnLoadErr != nil {
			return
		}
		cnIPv6, cnLoadErr = parseCIDRList(cnIPv6CIDRText)
		if cnLoadErr != nil {
			return
		}
		if err := json.Unmarshal(cnCIDRMetaJSON, &cnMeta); err != nil {
			cnLoadErr = err
			return
		}
		if len(cnIPv4) == 0 || len(cnIPv6) == 0 {
			cnLoadErr = errEmptyCNTables
		}
	})
}

var errEmptyCNTables = errString("exitgate: embedded CN CIDR tables are empty")

type errString string

func (e errString) Error() string { return string(e) }

func parseCIDRList(raw []byte) ([]netip.Prefix, error) {
	var out []netip.Prefix
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p, err := netip.ParsePrefix(line)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, sc.Err()
}

// CNDataGeneratedAt returns the UTC generation timestamp recorded with the
// embedded APNIC-derived tables.
func CNDataGeneratedAt() (time.Time, error) {
	loadCNTables()
	if cnLoadErr != nil {
		return time.Time{}, cnLoadErr
	}
	return time.Parse(time.RFC3339, cnMeta.GeneratedAt)
}

// CNDataSourceURL returns the APNIC (or file:) source recorded in metadata.
func CNDataSourceURL() string {
	loadCNTables()
	return cnMeta.SourceURL
}

// CNDataCounts returns embedded IPv4/IPv6 prefix counts.
func CNDataCounts() (ipv4, ipv6 int, err error) {
	loadCNTables()
	if cnLoadErr != nil {
		return 0, 0, cnLoadErr
	}
	return len(cnIPv4), len(cnIPv6), nil
}

// CNDataStale reports whether embedded CN CIDR data is older than maxAge
// relative to now (normally time.Now). Callers should inject clocks in tests.
func CNDataStale(now time.Time, maxAge time.Duration) (bool, error) {
	gen, err := CNDataGeneratedAt()
	if err != nil {
		return false, err
	}
	if maxAge <= 0 {
		maxAge = DefaultCNDataMaxAge
	}
	return now.UTC().Sub(gen.UTC()) > maxAge, nil
}

// CNAddrVeto reports whether addr is covered by the offline mainland-CN CIDR
// tables (APNIC CN allocations). IPv4-mapped IPv6 addresses are Unmap()'d
// before matching. Invalid / zero addresses return false.
//
// This function never consults GeoIP or probe country codes.
func CNAddrVeto(addr netip.Addr) bool {
	loadCNTables()
	if cnLoadErr != nil || !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return prefixContains(cnIPv4, addr)
	}
	if addr.Is6() {
		return prefixContains(cnIPv6, addr)
	}
	return false
}

// CNAddrVetoString parses s as an IP and applies CNAddrVeto. Parse errors
// return false (callers that need fail-closed on bad IP should validate first).
func CNAddrVetoString(s string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return false
	}
	return CNAddrVeto(addr)
}

func prefixContains(prefs []netip.Prefix, addr netip.Addr) bool {
	for _, p := range prefs {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

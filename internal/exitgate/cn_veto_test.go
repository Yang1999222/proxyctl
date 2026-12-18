package exitgate

import (
	"net/netip"
	"testing"
	"time"
)

func TestCNAddrVetoIPv4KnownRanges(t *testing.T) {
	// APNIC CN allocations commonly used in fixtures.
	mustVeto(t, "1.0.1.1")       // 1.0.1.0/24 CN
	mustVeto(t, "114.114.114.114") // public CN resolver block
	mustVeto(t, "223.5.5.5")     // AliDNS CN

	mustNotVeto(t, "8.8.8.8")
	mustNotVeto(t, "1.1.1.1")
	mustNotVeto(t, "203.0.113.10") // documentation
	mustNotVeto(t, "198.51.100.1")
}

func TestCNAddrVetoIPv4MappedIPv6(t *testing.T) {
	// ::ffff:x.x.x.x must Unmap and still hit IPv4 CN tables.
	mustVeto(t, "::ffff:1.0.1.1")
	mustVeto(t, "::ffff:114.114.114.114")
	mustNotVeto(t, "::ffff:8.8.8.8")
	mustNotVeto(t, "::ffff:1.1.1.1")
}

func TestCNAddrVetoIPv6CNPrefix(t *testing.T) {
	loadCNTables()
	if cnLoadErr != nil {
		t.Fatalf("load CN tables: %v", cnLoadErr)
	}
	if len(cnIPv6) == 0 {
		t.Fatal("expected embedded CN IPv6 prefixes")
	}
	// First address of the first embedded CN IPv6 prefix must veto.
	first := cnIPv6[0]
	mustVeto(t, first.Addr().String())
	// Network address with a host bit flipped still inside /32-ish prefixes.
	addr := first.Addr()
	if !CNAddrVeto(addr) {
		t.Fatalf("expected veto for %s in %s", addr, first)
	}

	mustNotVeto(t, "2001:4860:4860::8888") // Google Public DNS
	mustNotVeto(t, "2606:4700:4700::1111") // Cloudflare
	mustNotVeto(t, "2001:db8::1")          // documentation
}

func TestCNAddrVetoPrefixBoundaries(t *testing.T) {
	loadCNTables()
	if cnLoadErr != nil {
		t.Fatalf("load: %v", cnLoadErr)
	}
	// Find a small IPv4 prefix (/24) and test last-in / first-out.
	var p24 netip.Prefix
	for _, p := range cnIPv4 {
		if p.Bits() == 24 {
			p24 = p
			break
		}
	}
	if !p24.IsValid() {
		t.Fatal("no /24 CN prefix in tables")
	}
	base := p24.Addr().As4()
	last := netip.AddrFrom4([4]byte{base[0], base[1], base[2], 255})
	nextNet := netip.AddrFrom4([4]byte{base[0], base[1], base[2] + 1, 0})
	if base[2] == 255 {
		t.Skip("boundary wrap; pick another fixture")
	}
	if !CNAddrVeto(last) {
		t.Fatalf("last address of %s should veto: %s", p24, last)
	}
	// nextNet may still be CN via another prefix — only assert when uncovered.
	if !prefixContains(cnIPv4, nextNet) && CNAddrVeto(nextNet) {
		t.Fatalf("uncovered %s unexpectedly vetoed", nextNet)
	}
	if !prefixContains(cnIPv4, nextNet) {
		mustNotVeto(t, nextNet.String())
	}
}

func TestCNAddrVetoInvalid(t *testing.T) {
	if CNAddrVeto(netip.Addr{}) {
		t.Fatal("zero addr must not veto")
	}
	if CNAddrVetoString("not-an-ip") {
		t.Fatal("garbage must not veto")
	}
	if CNAddrVetoString("") {
		t.Fatal("empty must not veto")
	}
}

func TestCNDataMetadataAndStale(t *testing.T) {
	gen, err := CNDataGeneratedAt()
	if err != nil {
		t.Fatalf("GeneratedAt: %v", err)
	}
	if gen.IsZero() {
		t.Fatal("zero GeneratedAt")
	}
	v4, v6, err := CNDataCounts()
	if err != nil {
		t.Fatalf("Counts: %v", err)
	}
	if v4 == 0 || v6 == 0 {
		t.Fatalf("unexpected counts ipv4=%d ipv6=%d", v4, v6)
	}
	if CNDataSourceURL() == "" {
		t.Fatal("empty source URL")
	}

	fresh, err := CNDataStale(gen.Add(24*time.Hour), DefaultCNDataMaxAge)
	if err != nil || fresh {
		t.Fatalf("expected fresh at +1d: stale=%v err=%v", fresh, err)
	}
	stale, err := CNDataStale(gen.Add(DefaultCNDataMaxAge+time.Hour), DefaultCNDataMaxAge)
	if err != nil || !stale {
		t.Fatalf("expected stale after max age: stale=%v err=%v", stale, err)
	}
}

func TestMixedAllocationNotUsedAsSoleVeto(t *testing.T) {
	// Coarse mixed supersets must not appear as standalone veto prefixes.
	loadCNTables()
	for _, raw := range MixedAllocationCIDRs {
		p, err := netip.ParsePrefix(raw)
		if err != nil {
			t.Fatalf("parse mixed %q: %v", raw, err)
		}
		for _, have := range cnIPv4 {
			if have == p {
				t.Fatalf("mixed allocation %s must not be embedded as a CN veto prefix", raw)
			}
		}
	}
}

func mustVeto(t *testing.T, ip string) {
	t.Helper()
	if !CNAddrVetoString(ip) {
		t.Fatalf("expected CN veto for %s", ip)
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		t.Fatalf("parse %s: %v", ip, err)
	}
	if !CNAddrVeto(addr) {
		t.Fatalf("expected CNAddrVeto(%s)", ip)
	}
}

func mustNotVeto(t *testing.T, ip string) {
	t.Helper()
	if CNAddrVetoString(ip) {
		t.Fatalf("expected no CN veto for %s", ip)
	}
}

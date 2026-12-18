// Command gen-cn-cidrs downloads APNIC delegated stats and writes offline CN
// IPv4/IPv6 prefix lists for internal/exitgate.
//
// Usage (from repo root):
//
//	go run ./scripts/gen-cn-cidrs.go
//	go run ./scripts/gen-cn-cidrs.go -input path/to/delegated-apnic-latest
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	defaultURL  = "https://ftp.apnic.net/stats/apnic/delegated-apnic-latest"
	defaultOut  = "internal/exitgate/data"
	metaName    = "cn_cidrs_meta.json"
	ipv4Name    = "cn_ipv4_cidrs.txt"
	ipv6Name    = "cn_ipv6_cidrs.txt"
)

type meta struct {
	SourceURL   string `json:"source_url"`
	GeneratedAt string `json:"generated_at"` // RFC3339 UTC date of generation
	Registry    string `json:"registry"`
	IPv4Count   int    `json:"ipv4_count"`
	IPv6Count   int    `json:"ipv6_count"`
	Note        string `json:"note"`
}

func main() {
	input := flag.String("input", "", "local delegated-apnic file (skip download)")
	url := flag.String("url", defaultURL, "APNIC delegated stats URL")
	sourceURL := flag.String("source-url", "", "URL recorded in metadata (default: -url)")
	outDir := flag.String("out", defaultOut, "output directory under repo root")
	flag.Parse()

	root, err := repoRoot()
	if err != nil {
		fatal(err)
	}
	out := filepath.Join(root, *outDir)
	if err := os.MkdirAll(out, 0o755); err != nil {
		fatal(err)
	}

	var body []byte
	if *input != "" {
		body, err = os.ReadFile(*input)
		if err != nil {
			fatal(err)
		}
	} else {
		body, err = download(*url)
		if err != nil {
			fatal(err)
		}
	}
	srcURL := *sourceURL
	if srcURL == "" {
		srcURL = *url
	}

	v4, v6, err := parseDelegated(body)
	if err != nil {
		fatal(err)
	}
	sort.Slice(v4, func(i, j int) bool { return v4[i].Addr().Compare(v4[j].Addr()) < 0 })
	sort.Slice(v6, func(i, j int) bool { return v6[i].Addr().Compare(v6[j].Addr()) < 0 })

	if err := writePrefixes(filepath.Join(out, ipv4Name), v4); err != nil {
		fatal(err)
	}
	if err := writePrefixes(filepath.Join(out, ipv6Name), v6); err != nil {
		fatal(err)
	}

	m := meta{
		SourceURL:   srcURL,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Registry:    "APNIC",
		IPv4Count:   len(v4),
		IPv6Count:   len(v6),
		Note:        "CN country code rows only (excludes HK/MO). Coarse mixed-allocation supersets are not listed; veto uses these precise prefixes only.",
	}
	metaBytes, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		fatal(err)
	}
	metaBytes = append(metaBytes, '\n')
	if err := os.WriteFile(filepath.Join(out, metaName), metaBytes, 0o644); err != nil {
		fatal(err)
	}

	fmt.Printf("wrote %d IPv4 and %d IPv6 CN prefixes to %s (generated_at=%s)\n", len(v4), len(v6), out, m.GeneratedAt)
}

func repoRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found from %s", wd)
		}
		dir = parent
	}
}

func download(url string) ([]byte, error) {
	client := &http.Client{Timeout: 120 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "proxyctl-gen-cn-cidrs/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: status %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 32<<20))
}

func parseDelegated(body []byte) (v4, v6 []netip.Prefix, err error) {
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// apnic|CN|ipv4|1.0.1.0|256|20110414|allocated
		parts := strings.Split(line, "|")
		if len(parts) < 7 {
			continue
		}
		cc := parts[1]
		typ := parts[2]
		start := parts[3]
		value := parts[4]
		if cc != "CN" {
			continue
		}
		switch typ {
		case "ipv4":
			n, err := strconv.ParseUint(value, 10, 32)
			if err != nil || n == 0 {
				return nil, nil, fmt.Errorf("bad ipv4 count on %q", line)
			}
			prefs, err := ipv4RangeToPrefixes(start, uint32(n))
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", line, err)
			}
			v4 = append(v4, prefs...)
		case "ipv6":
			bits, err := strconv.Atoi(value)
			if err != nil || bits < 0 || bits > 128 {
				return nil, nil, fmt.Errorf("bad ipv6 prefixlen on %q", line)
			}
			addr, err := netip.ParseAddr(start)
			if err != nil || !addr.Is6() {
				return nil, nil, fmt.Errorf("bad ipv6 start on %q", line)
			}
			p, err := addr.Prefix(bits)
			if err != nil {
				return nil, nil, fmt.Errorf("ipv6 prefix on %q: %w", line, err)
			}
			v6 = append(v6, p)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, nil, err
	}
	if len(v4) == 0 || len(v6) == 0 {
		return nil, nil, fmt.Errorf("parsed empty CN sets (ipv4=%d ipv6=%d); check input", len(v4), len(v6))
	}
	return v4, v6, nil
}

func ipv4RangeToPrefixes(start string, count uint32) ([]netip.Prefix, error) {
	ip := net.ParseIP(start)
	if ip == nil {
		return nil, fmt.Errorf("bad ipv4 %q", start)
	}
	ip = ip.To4()
	if ip == nil {
		return nil, fmt.Errorf("not ipv4 %q", start)
	}
	base := uint32(ip[0])<<24 | uint32(ip[1])<<16 | uint32(ip[2])<<8 | uint32(ip[3])
	var out []netip.Prefix
	remaining := count
	cur := base
	for remaining > 0 {
		// Largest power-of-two block aligned at cur that fits in remaining.
		align := uint32(1)
		for align < remaining && cur%(align*2) == 0 && align*2 != 0 {
			align *= 2
		}
		for align > remaining {
			align /= 2
		}
		ones := 32
		for a := align; a > 1; a /= 2 {
			ones--
		}
		addr := netip.AddrFrom4([4]byte{
			byte(cur >> 24),
			byte(cur >> 16),
			byte(cur >> 8),
			byte(cur),
		})
		p, err := addr.Prefix(ones)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
		cur += align
		remaining -= align
	}
	return out, nil
}

func writePrefixes(path string, prefs []netip.Prefix) error {
	var b strings.Builder
	b.WriteString("# Generated by scripts/gen-cn-cidrs.go — do not edit by hand.\n")
	b.WriteString("# Source: APNIC delegated stats (CN only).\n")
	for _, p := range prefs {
		b.WriteString(p.String())
		b.WriteByte('\n')
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "gen-cn-cidrs: %v\n", err)
	os.Exit(1)
}

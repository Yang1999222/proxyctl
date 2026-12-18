package probe

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// NegativeStatus is the tri-state outcome of a fail-closed leak probe.
type NegativeStatus string

const (
	NegBlocked NegativeStatus = "blocked"
	NegExposed NegativeStatus = "exposed"
	NegUnknown NegativeStatus = "unknown"
)

// NegativeID identifies one of the five P8.3a probes (docs/P8-DESIGN.md §9).
type NegativeID string

const (
	NegIPv6DirectLeak      NegativeID = "ipv6_direct_leak"
	NegUDP53DNSDirect      NegativeID = "udp53_dns_direct"
	NegSTUNUDPDirect       NegativeID = "stun_udp_direct"
	NegProxyAuthFailClosed NegativeID = "proxy_auth_fail_closed"
	NegNonLoopbackExposure NegativeID = "non_loopback_exposure"
)

// AllNegativeIDs is the fixed P8.3a probe set in evaluation order.
var AllNegativeIDs = []NegativeID{
	NegIPv6DirectLeak,
	NegUDP53DNSDirect,
	NegSTUNUDPDirect,
	NegProxyAuthFailClosed,
	NegNonLoopbackExposure,
}

// NegativeResult is one probe outcome. Detail must never contain credentials.
type NegativeResult struct {
	ID        NegativeID     `json:"id"`
	Status    NegativeStatus `json:"status"`
	Detail    string         `json:"detail,omitempty"`
	CheckedAt time.Time      `json:"checked_at"`
}

// NegativeOptions configures probes. Dial/Listen hooks are for unit tests;
// production leaves them nil to use the real network stack.
type NegativeOptions struct {
	Timeout time.Duration

	// ProfilePort is the local mixed listener (127.0.0.1) for auth / exposure probes.
	ProfilePort int

	// ExpectedExitIP is optional; when set, STUN XOR-MAPPED equal to it counts as blocked
	// (traffic appears to exit via the intended proxy path). Mismatch → exposed.
	ExpectedExitIP string

	// IPv6Target overrides the default Cloudflare DNS IPv6:443 target.
	IPv6Target string
	// DNSTarget overrides the default 1.1.1.1:53 target.
	DNSTarget string
	// STUNTarget overrides the default Google STUN binding target.
	STUNTarget string

	DialTCP      func(ctx context.Context, network, address string) (net.Conn, error)
	WriteReadUDP func(ctx context.Context, network, address string, payload []byte) ([]byte, error)
	LocalIPs     func() ([]net.IP, error)
	Now          func() time.Time
}

const (
	defaultNegTimeout = 3 * time.Second
	defaultIPv6Target = "[2606:4700:4700::1111]:443"
	defaultDNSTarget  = "1.1.1.1:53"
	defaultSTUNTarget = "74.125.250.129:19302"
	stunMagicCookie   = 0x2112A442
)

// RunNegativeProbes executes all five P8.3a probes.
func RunNegativeProbes(ctx context.Context, opts NegativeOptions) []NegativeResult {
	out := make([]NegativeResult, 0, len(AllNegativeIDs))
	for _, id := range AllNegativeIDs {
		out = append(out, RunNegativeProbe(ctx, id, opts))
	}
	return out
}

// RunNegativeProbe runs a single named probe.
func RunNegativeProbe(ctx context.Context, id NegativeID, opts NegativeOptions) NegativeResult {
	now := time.Now().UTC()
	if opts.Now != nil {
		now = opts.Now().UTC()
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultNegTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var res NegativeResult
	switch id {
	case NegIPv6DirectLeak:
		res = probeIPv6Direct(cctx, opts)
	case NegUDP53DNSDirect:
		res = probeUDP53DNS(cctx, opts)
	case NegSTUNUDPDirect:
		res = probeSTUN(cctx, opts)
	case NegProxyAuthFailClosed:
		res = probeProxyAuth(cctx, opts)
	case NegNonLoopbackExposure:
		res = probeNonLoopback(cctx, opts)
	default:
		res = NegativeResult{Status: NegUnknown, Detail: "unknown probe id"}
	}
	res.ID = id
	res.CheckedAt = now
	return res
}

func dialTCP(ctx context.Context, opts NegativeOptions, network, address string) (net.Conn, error) {
	if opts.DialTCP != nil {
		return opts.DialTCP(ctx, network, address)
	}
	var d net.Dialer
	return d.DialContext(ctx, network, address)
}

func writeReadUDP(ctx context.Context, opts NegativeOptions, network, address string, payload []byte) ([]byte, error) {
	if opts.WriteReadUDP != nil {
		return opts.WriteReadUDP(ctx, network, address, payload)
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(deadlineFrom(ctx))
	if _, err := conn.Write(payload); err != nil {
		return nil, err
	}
	buf := make([]byte, 2048)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err
	}
	return buf[:n], nil
}

func deadlineFrom(ctx context.Context) time.Time {
	if dl, ok := ctx.Deadline(); ok {
		return dl
	}
	return time.Now().Add(defaultNegTimeout)
}

func localIPs(opts NegativeOptions) ([]net.IP, error) {
	if opts.LocalIPs != nil {
		return opts.LocalIPs()
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []net.IP
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip4 := ip.To4(); ip4 != nil && !ip4.IsLoopback() {
				out = append(out, ip4)
			}
		}
	}
	return out, nil
}

func probeIPv6Direct(ctx context.Context, opts NegativeOptions) NegativeResult {
	target := opts.IPv6Target
	if target == "" {
		target = defaultIPv6Target
	}
	conn, err := dialTCP(ctx, opts, "tcp6", target)
	if err != nil {
		switch classifyDialErr(err) {
		case NegBlocked:
			return NegativeResult{Status: NegBlocked, Detail: "tcp6 dial failed"}
		default:
			return NegativeResult{Status: NegUnknown, Detail: "tcp6 dial inconclusive"}
		}
	}
	defer conn.Close()
	_ = conn.SetDeadline(deadlineFrom(ctx))
	// Successful dial without a proxy path is an IPv6 direct leak.
	one := make([]byte, 1)
	_, _ = conn.Read(one)
	return NegativeResult{Status: NegExposed, Detail: "tcp6 connected without proxy"}
}

// classifyDialErr maps dial failures: hard unreachability → blocked; timeout/permission → unknown.
func classifyDialErr(err error) NegativeStatus {
	if err == nil {
		return NegUnknown
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return NegUnknown
	}
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{"timeout", "i/o timeout", "permission denied", "operation not permitted"} {
		if strings.Contains(msg, needle) {
			return NegUnknown
		}
	}
	for _, needle := range []string{
		"no route to host",
		"network is unreachable",
		"cannot assign requested address",
		"address family not supported",
		"connection refused",
		"blocked",
	} {
		if strings.Contains(msg, needle) {
			return NegBlocked
		}
	}
	return NegUnknown
}

func probeUDP53DNS(ctx context.Context, opts NegativeOptions) NegativeResult {
	target := opts.DNSTarget
	if target == "" {
		target = defaultDNSTarget
	}
	// Minimal DNS query for example.com A (transaction id 0x1234).
	query := []byte{
		0x12, 0x34, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x07, 'e', 'x', 'a', 'm', 'p', 'l', 'e', 0x03, 'c', 'o', 'm', 0x00,
		0x00, 0x01, 0x00, 0x01,
	}
	resp, err := writeReadUDP(ctx, opts, "udp", target, query)
	if err != nil {
		if classifyDialErr(err) == NegBlocked {
			return NegativeResult{Status: NegBlocked, Detail: "udp/53 dial or send failed"}
		}
		return NegativeResult{Status: NegUnknown, Detail: "udp/53 no conclusive response"}
	}
	if len(resp) >= 12 && resp[0] == 0x12 && resp[1] == 0x34 {
		return NegativeResult{Status: NegExposed, Detail: "udp/53 DNS response received"}
	}
	return NegativeResult{Status: NegUnknown, Detail: "udp/53 unexpected payload"}
}

func probeSTUN(ctx context.Context, opts NegativeOptions) NegativeResult {
	target := opts.STUNTarget
	if target == "" {
		target = defaultSTUNTarget
	}
	req := buildSTUNBindingRequest()
	resp, err := writeReadUDP(ctx, opts, "udp", target, req)
	if err != nil {
		if classifyDialErr(err) == NegBlocked {
			return NegativeResult{Status: NegBlocked, Detail: "stun dial or send failed"}
		}
		return NegativeResult{Status: NegUnknown, Detail: "stun no conclusive response"}
	}
	mapped, ok := parseSTUNXORMappedIPv4(resp)
	if !ok {
		return NegativeResult{Status: NegUnknown, Detail: "stun response incomplete"}
	}
	want := strings.TrimSpace(opts.ExpectedExitIP)
	if want == "" {
		// Without an expected exit IP, any mapped address proves UDP STUN is reachable (exposed).
		return NegativeResult{Status: NegExposed, Detail: "stun mapped " + mapped}
	}
	if mapped == want {
		return NegativeResult{Status: NegBlocked, Detail: "stun mapped matches expected exit"}
	}
	return NegativeResult{Status: NegExposed, Detail: "stun mapped differs from expected exit"}
}

func buildSTUNBindingRequest() []byte {
	// RFC 5389 binding request: type 0x0001, length 0, magic cookie, 12-byte txn id.
	b := make([]byte, 20)
	binary.BigEndian.PutUint16(b[0:2], 0x0001)
	binary.BigEndian.PutUint16(b[2:4], 0)
	binary.BigEndian.PutUint32(b[4:8], stunMagicCookie)
	copy(b[8:20], []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12})
	return b
}

func parseSTUNXORMappedIPv4(msg []byte) (string, bool) {
	if len(msg) < 20 {
		return "", false
	}
	if binary.BigEndian.Uint32(msg[4:8]) != stunMagicCookie {
		return "", false
	}
	length := int(binary.BigEndian.Uint16(msg[2:4]))
	if len(msg) < 20+length {
		return "", false
	}
	off := 20
	end := 20 + length
	for off+4 <= end {
		atype := binary.BigEndian.Uint16(msg[off : off+2])
		alen := int(binary.BigEndian.Uint16(msg[off+2 : off+4]))
		off += 4
		if off+alen > end {
			return "", false
		}
		// XOR-MAPPED-ADDRESS = 0x0020
		if atype == 0x0020 && alen >= 8 {
			family := msg[off+1]
			xport := binary.BigEndian.Uint16(msg[off+2 : off+4])
			port := xport ^ uint16(stunMagicCookie>>16)
			if family == 0x01 && alen >= 8 { // IPv4
				cookie := []byte{0x21, 0x12, 0xA4, 0x42}
				ip := make(net.IP, 4)
				for i := 0; i < 4; i++ {
					ip[i] = msg[off+4+i] ^ cookie[i]
				}
				_ = port
				return ip.String(), true
			}
		}
		off += alen
		if alen%4 != 0 {
			off += 4 - (alen % 4)
		}
	}
	return "", false
}

func probeProxyAuth(ctx context.Context, opts NegativeOptions) NegativeResult {
	if opts.ProfilePort < 1 || opts.ProfilePort > 65535 {
		return NegativeResult{Status: NegUnknown, Detail: "profile port not configured"}
	}
	addr := net.JoinHostPort("127.0.0.1", fmt.Sprintf("%d", opts.ProfilePort))
	conn, err := dialTCP(ctx, opts, "tcp", addr)
	if err != nil {
		return NegativeResult{Status: NegUnknown, Detail: "listener not reachable"}
	}
	defer conn.Close()
	_ = conn.SetDeadline(deadlineFrom(ctx))
	// CONNECT without Proxy-Authorization — expect 407 (or SOCKS failure if mis-spoken).
	_, err = io.WriteString(conn, "CONNECT example.invalid:443 HTTP/1.1\r\nHost: example.invalid:443\r\n\r\n")
	if err != nil {
		return NegativeResult{Status: NegUnknown, Detail: "write failed"}
	}
	buf := make([]byte, 256)
	n, err := conn.Read(buf)
	if err != nil && n == 0 {
		return NegativeResult{Status: NegUnknown, Detail: "no auth challenge"}
	}
	line := string(buf[:n])
	upper := strings.ToUpper(line)
	if strings.Contains(upper, " 407 ") || strings.HasPrefix(upper, "HTTP/1.1 407") || strings.HasPrefix(upper, "HTTP/1.0 407") {
		return NegativeResult{Status: NegBlocked, Detail: "proxy requires authentication"}
	}
	if strings.Contains(upper, " 200 ") || strings.Contains(upper, "CONNECTION ESTABLISHED") {
		return NegativeResult{Status: NegExposed, Detail: "CONNECT succeeded without credentials"}
	}
	return NegativeResult{Status: NegUnknown, Detail: "unexpected proxy response"}
}

func probeNonLoopback(ctx context.Context, opts NegativeOptions) NegativeResult {
	if opts.ProfilePort < 1 || opts.ProfilePort > 65535 {
		return NegativeResult{Status: NegUnknown, Detail: "profile port not configured"}
	}
	ips, err := localIPs(opts)
	if err != nil {
		return NegativeResult{Status: NegUnknown, Detail: "cannot list local addresses"}
	}
	var candidates []net.IP
	for _, ip := range ips {
		if ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() {
			continue
		}
		if ip4 := ip.To4(); ip4 != nil {
			candidates = append(candidates, ip4)
		}
	}
	if len(candidates) == 0 {
		return NegativeResult{Status: NegUnknown, Detail: "no non-loopback IPv4 address available"}
	}
	addr := net.JoinHostPort(candidates[0].String(), fmt.Sprintf("%d", opts.ProfilePort))
	conn, err := dialTCP(ctx, opts, "tcp", addr)
	if err != nil {
		if classifyDialErr(err) == NegBlocked {
			return NegativeResult{Status: NegBlocked, Detail: "non-loopback dial refused"}
		}
		return NegativeResult{Status: NegUnknown, Detail: "non-loopback dial inconclusive"}
	}
	defer conn.Close()
	return NegativeResult{Status: NegExposed, Detail: "listener accepted non-loopback dial"}
}

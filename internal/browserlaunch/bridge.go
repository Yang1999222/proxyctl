package browserlaunch

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const mibTCPRowOwnerPIDSize = 24

// PeerVerifier validates whether an accepted loopback client connection belongs
// to the authorized browser process tree. Returning false denies the connection.
type PeerVerifier func(net.Conn) bool

// Bridge is an ephemeral loopback HTTP proxy bound to 127.0.0.1:0 for a single
// browser lifetime. It injects Basic Proxy-Authorization credentials toward the
// local Mihomo listener so browser argv never carries proxy secrets.
type Bridge struct {
	ln           net.Listener
	upstreamAddr string
	proxyAuth    string

	mu         sync.RWMutex
	verifier   PeerVerifier
	locked     bool
	lockReason string
	ready      chan struct{}
	readyOnce  sync.Once

	done      chan struct{}
	closeOnce sync.Once

	connMu sync.Mutex
	conns  map[net.Conn]struct{}

	// P8.3b page self-check (proxyctl.invalid); see bridge_selfcheck.go.
	selfCheck       *selfCheckGrant
	selfCheckReport *SelfCheckReport
}

// NewBridge starts an ephemeral loopback proxy bridge forwarding to upstreamAddr
// (which must be 127.0.0.1:<port>) with Basic auth credentials.
// All accepted connections block until SetVerifier is called, and fail closed
// if the verifier is nil or returns false.
func NewBridge(upstreamAddr, username, password string) (*Bridge, error) {
	host, portStr, err := net.SplitHostPort(strings.TrimSpace(upstreamAddr))
	if err != nil {
		return nil, fmt.Errorf("无效的上游代理地址：%w", err)
	}
	if host != "127.0.0.1" {
		return nil, fmt.Errorf("上游代理仅允许 127.0.0.1，收到 %q", host)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("无效的上游代理端口：%q", portStr)
	}
	if strings.TrimSpace(username) == "" || strings.TrimSpace(password) == "" {
		return nil, errors.New("上游代理凭据不能为空")
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("启动本地认证桥失败：%w", err)
	}

	creds := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
	b := &Bridge{
		ln:           ln,
		upstreamAddr: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)),
		proxyAuth:    "Basic " + creds,
		ready:        make(chan struct{}),
		done:         make(chan struct{}),
		conns:        make(map[net.Conn]struct{}),
	}
	go b.serve()
	return b, nil
}

// Addr returns the listener's 127.0.0.1:<port> address.
func (b *Bridge) Addr() string {
	if b == nil || b.ln == nil {
		return ""
	}
	return b.ln.Addr().String()
}

// SetVerifier installs the peer connection verifier and unblocks pending accepts.
func (b *Bridge) SetVerifier(fn PeerVerifier) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.verifier = fn
	b.mu.Unlock()
	b.readyOnce.Do(func() {
		close(b.ready)
	})
}

// Lock fail-closes active tunnels and rejects new proxy requests with 503.
// The listener stays up so Unlock can resume without relaunching the browser.
func (b *Bridge) Lock(reason string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.locked = true
	b.lockReason = strings.TrimSpace(reason)
	b.mu.Unlock()
	b.dropActiveConns()
}

// Unlock clears a prior Lock so new verified requests may flow again.
func (b *Bridge) Unlock() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.locked = false
	b.lockReason = ""
	b.mu.Unlock()
}

// Locked reports whether the bridge is currently rejecting traffic with 503.
func (b *Bridge) Locked() bool {
	if b == nil {
		return false
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.locked
}

// LockReason returns the reason passed to the latest Lock (empty if unlocked).
func (b *Bridge) LockReason() string {
	if b == nil {
		return ""
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.lockReason
}

// Close shuts down the listener and terminates all active bridged connections.
func (b *Bridge) Close() error {
	if b == nil {
		return nil
	}
	var closeErr error
	b.ClearSelfCheck()
	b.closeOnce.Do(func() {
		close(b.done)
		if b.ln != nil {
			closeErr = b.ln.Close()
		}
		b.connMu.Lock()
		for c := range b.conns {
			_ = c.Close()
		}
		b.conns = make(map[net.Conn]struct{})
		b.connMu.Unlock()
	})
	return closeErr
}

func (b *Bridge) trackConn(c net.Conn) bool {
	b.connMu.Lock()
	defer b.connMu.Unlock()
	select {
	case <-b.done:
		return false
	default:
		b.conns[c] = struct{}{}
		return true
	}
}

func (b *Bridge) untrackConn(c net.Conn) {
	b.connMu.Lock()
	delete(b.conns, c)
	b.connMu.Unlock()
}

func (b *Bridge) dropActiveConns() {
	b.connMu.Lock()
	conns := make([]net.Conn, 0, len(b.conns))
	for c := range b.conns {
		conns = append(conns, c)
	}
	b.conns = make(map[net.Conn]struct{})
	b.connMu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}
}

func writeServiceUnavailable(w io.Writer) {
	_, _ = io.WriteString(w, "HTTP/1.1 503 Service Unavailable\r\nConnection: close\r\nContent-Length: 0\r\n\r\n")
}

// isBlockedProxyTarget rejects loopback / unspecified CONNECT or HTTP proxy hosts
// so traffic cannot bounce back to the host (P8.2d, merged into Lock PR).
func isBlockedProxyTarget(hostPort string) bool {
	hostPort = strings.TrimSpace(hostPort)
	if hostPort == "" {
		return true
	}
	host, _, err := net.SplitHostPort(hostPort)
	if err != nil {
		// CONNECT without port, or bare host for HTTP — treat host as-is.
		host = hostPort
		if i := strings.LastIndex(host, "]"); i >= 0 && strings.HasPrefix(host, "[") {
			host = host[1:i]
		} else if h, _, e := net.SplitHostPort(host + ":0"); e == nil {
			host = h
		}
	}
	host = strings.TrimSpace(host)
	host = strings.TrimPrefix(host, "[")
	host = strings.TrimSuffix(host, "]")
	if host == "" {
		return true
	}
	lower := strings.ToLower(host)
	switch lower {
	case "localhost", "localhost.localdomain", "ip6-localhost", "ip6-loopback":
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast()
}

func (b *Bridge) serve() {
	for {
		conn, err := b.ln.Accept()
		if err != nil {
			select {
			case <-b.done:
				return
			default:
				if errors.Is(err, net.ErrClosed) {
					return
				}
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					time.Sleep(10 * time.Millisecond)
					continue
				}
				return
			}
		}
		if !b.trackConn(conn) {
			_ = conn.Close()
			return
		}
		go b.handleConn(conn)
	}
}

func (b *Bridge) handleConn(client net.Conn) {
	defer func() {
		b.untrackConn(client)
		_ = client.Close()
	}()

	select {
	case <-b.ready:
	case <-b.done:
		return
	}

	b.mu.RLock()
	verify := b.verifier
	locked := b.locked
	b.mu.RUnlock()
	if verify == nil || !verify(client) {
		return
	}

	_ = client.SetReadDeadline(time.Now().Add(15 * time.Second))
	br := bufio.NewReader(client)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	_ = client.SetReadDeadline(time.Time{})

	if locked || b.Locked() {
		writeServiceUnavailable(client)
		return
	}

	if strings.EqualFold(req.Method, http.MethodConnect) {
		b.handleConnect(client, br, req)
		return
	}
	b.handleHTTP(client, req)
}

func (b *Bridge) handleConnect(client net.Conn, clientReader *bufio.Reader, req *http.Request) {
	target := strings.TrimSpace(req.Host)
	if target == "" || strings.ContainsAny(target, "\r\n ") {
		_, _ = io.WriteString(client, "HTTP/1.1 400 Bad Request\r\nConnection: close\r\n\r\n")
		return
	}
	if isBlockedProxyTarget(target) {
		_, _ = io.WriteString(client, "HTTP/1.1 403 Forbidden\r\nConnection: close\r\nContent-Length: 0\r\n\r\n")
		return
	}
	if b.Locked() {
		writeServiceUnavailable(client)
		return
	}

	up, err := net.DialTimeout("tcp", b.upstreamAddr, 10*time.Second)
	if err != nil {
		_, _ = io.WriteString(client, "HTTP/1.1 502 Bad Gateway\r\nConnection: close\r\n\r\n")
		return
	}
	if !b.trackConn(up) {
		_ = up.Close()
		return
	}
	defer func() {
		b.untrackConn(up)
		_ = up.Close()
	}()

	connectReq := fmt.Sprintf("CONNECT %s HTTP/1.1\r\nHost: %s\r\nProxy-Authorization: %s\r\n\r\n", target, target, b.proxyAuth)
	_ = up.SetDeadline(time.Now().Add(15 * time.Second))
	if _, err := io.WriteString(up, connectReq); err != nil {
		_, _ = io.WriteString(client, "HTTP/1.1 502 Bad Gateway\r\nConnection: close\r\n\r\n")
		return
	}

	upReader := bufio.NewReader(up)
	resp, err := http.ReadResponse(upReader, req)
	if err != nil {
		_, _ = io.WriteString(client, "HTTP/1.1 502 Bad Gateway\r\nConnection: close\r\n\r\n")
		return
	}
	_ = resp.Body.Close()
	_ = up.SetDeadline(time.Time{})

	if resp.StatusCode != http.StatusOK {
		statusText := http.StatusText(resp.StatusCode)
		if statusText == "" {
			statusText = "Bad Gateway"
		}
		_, _ = fmt.Fprintf(client, "HTTP/1.1 %d %s\r\nConnection: close\r\n\r\n", resp.StatusCode, statusText)
		return
	}

	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}

	doneCh := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(up, clientReader)
		if tc, ok := up.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
		doneCh <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(client, upReader)
		if tc, ok := client.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
		doneCh <- struct{}{}
	}()

	select {
	case <-doneCh:
	case <-b.done:
		return
	}
	select {
	case <-doneCh:
	case <-b.done:
	case <-time.After(2 * time.Second):
	}
}

func (b *Bridge) handleHTTP(client net.Conn, req *http.Request) {
	host := strings.TrimSpace(req.Host)
	if host == "" && req.URL != nil {
		host = strings.TrimSpace(req.URL.Host)
	}
	if b.Locked() {
		writeServiceUnavailable(client)
		return
	}
	// Authorized proxyctl.invalid self-check is answered locally; unauthorized
	// requests for that host fall through and are forwarded upstream (anti-fingerprint).
	if isSelfCheckHost(host) && b.trySelfCheck(client, req) {
		return
	}
	if isBlockedProxyTarget(host) {
		_, _ = io.WriteString(client, "HTTP/1.1 403 Forbidden\r\nConnection: close\r\nContent-Length: 0\r\n\r\n")
		return
	}

	up, err := net.DialTimeout("tcp", b.upstreamAddr, 10*time.Second)
	if err != nil {
		_, _ = io.WriteString(client, "HTTP/1.1 502 Bad Gateway\r\nConnection: close\r\n\r\n")
		return
	}
	if !b.trackConn(up) {
		_ = up.Close()
		return
	}
	defer func() {
		b.untrackConn(up)
		_ = up.Close()
	}()

	if req.URL.Scheme == "" && req.Host != "" {
		req.URL.Scheme = "http"
		req.URL.Host = req.Host
	}
	req.Header.Del("Proxy-Authorization")
	req.Header.Set("Proxy-Authorization", b.proxyAuth)
	req.Header.Set("Connection", "close")
	req.Header.Set("Proxy-Connection", "close")
	req.Close = true

	if err := req.WriteProxy(up); err != nil {
		_, _ = io.WriteString(client, "HTTP/1.1 502 Bad Gateway\r\nConnection: close\r\n\r\n")
		return
	}
	_, _ = io.Copy(client, up)
}

// parseTCPv4OwnerPID scans a Windows MIB_TCPTABLE_OWNER_PID buffer (AF_INET,
// TCP_TABLE_OWNER_PID_ALL) for the client-side loopback row matching
// 127.0.0.1:clientPort -> 127.0.0.1:serverPort and returns its owning PID.
func parseTCPv4OwnerPID(buf []byte, clientPort, serverPort uint16) (uint32, bool) {
	if len(buf) < 4 {
		return 0, false
	}
	numEntries := binary.LittleEndian.Uint32(buf[0:4])
	maxEntries := uint32((len(buf) - 4) / mibTCPRowOwnerPIDSize)
	if numEntries > maxEntries {
		numEntries = maxEntries
	}
	for i := uint32(0); i < numEntries; i++ {
		off := 4 + int(i)*mibTCPRowOwnerPIDSize
		row := buf[off : off+mibTCPRowOwnerPIDSize]
		if row[4] != 127 || row[5] != 0 || row[6] != 0 || row[7] != 1 {
			continue
		}
		if row[12] != 127 || row[13] != 0 || row[14] != 0 || row[15] != 1 {
			continue
		}
		localPort := binary.BigEndian.Uint16(row[8:10])
		remotePort := binary.BigEndian.Uint16(row[16:18])
		if localPort == clientPort && remotePort == serverPort {
			return binary.LittleEndian.Uint32(row[20:24]), true
		}
	}
	return 0, false
}

func isIPv4LoopbackConn(conn net.Conn) (clientPort, serverPort uint16, ok bool) {
	if conn == nil {
		return 0, 0, false
	}
	remote, okR := conn.RemoteAddr().(*net.TCPAddr)
	local, okL := conn.LocalAddr().(*net.TCPAddr)
	if !okR || !okL || remote == nil || local == nil {
		return 0, 0, false
	}
	r4 := remote.IP.To4()
	l4 := local.IP.To4()
	if r4 == nil || l4 == nil {
		return 0, 0, false
	}
	if r4[0] != 127 || r4[1] != 0 || r4[2] != 0 || r4[3] != 1 {
		return 0, 0, false
	}
	if l4[0] != 127 || l4[1] != 0 || l4[2] != 0 || l4[3] != 1 {
		return 0, 0, false
	}
	if remote.Port < 1 || remote.Port > 65535 || local.Port < 1 || local.Port > 65535 {
		return 0, 0, false
	}
	return uint16(remote.Port), uint16(local.Port), true
}

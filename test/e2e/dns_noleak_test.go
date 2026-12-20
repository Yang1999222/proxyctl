//go:build linux

package e2e

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"golang.org/x/sys/unix"
	"gopkg.in/yaml.v3"
)

func TestDNSNoLeak_DefaultRuntimeDNSDisabled(t *testing.T) {
	e := newEnv(t)
	_ = e.initAndStartProxy()
	b, err := os.ReadFile(paths.ConfigYAML(e.state))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	dns, _ := doc["dns"].(map[string]any)
	if dns["enable"] != false {
		t.Fatalf("runtime dns.enable=%v want false", dns["enable"])
	}
	if listen, ok := dns["listen"]; ok && listen != nil && fmt.Sprint(listen) != "" {
		t.Fatalf("runtime opened dns.listen=%v", listen)
	}
}

func TestDNSNoLeak_Socks5hTargetNameNoHostUDP53(t *testing.T) {
	e := newEnv(t)
	proxy := e.initAndStartProxy()

	stopSharedFake()
	t.Cleanup(func() { _ = startSharedFake(repoRoot(e.t)) })
	time.Sleep(200 * time.Millisecond)

	target := fmt.Sprintf("noleak-%d-%d.invalid", os.Getpid(), time.Now().UnixNano())
	canary := fmt.Sprintf("canary-%d-%d.invalid", os.Getpid(), time.Now().UnixNano())

	sniff := startDNSSniffer(t)
	defer sniff.close()

	if err := sendHostDNSQuery(canary); err != nil {
		t.Fatalf("canary UDP/53 send: %v", err)
	}
	if !sniff.waitFor(canary, 5*time.Second) {
		t.Fatal("DNS sniffer missed canary UDP/53 query; capture is not observing host DNS")
	}

	_, _ = httpViaProxy(proxy, "http://"+target+":18080/")
	if sniff.waitFor(target, 2*time.Second) {
		t.Fatalf("host DNS query leaked target name %q over port 53", target)
	}
}

func TestDNSNoLeak_MixedPortUnauthNotDNSPath(t *testing.T) {
	e := newEnv(t)
	proxy := e.initAndStartProxy()
	u, err := url.Parse(proxy)
	if err != nil {
		t.Fatal(err)
	}
	mixed := u.Host
	name := fmt.Sprintf("unauth-dns-%d.invalid", time.Now().UnixNano())
	query := dnsQuery(name)

	if resp := udpDNSRoundTrip(t, mixed, query); looksLikeDNSResponse(resp, query) {
		t.Fatalf("mixed-port %s answered an unauthenticated UDP DNS query", mixed)
	}
	if resp := tcpDNSRoundTrip(t, mixed, query); looksLikeDNSResponse(resp, query) {
		t.Fatalf("mixed-port %s answered an unauthenticated TCP DNS query", mixed)
	}

	conn, err := net.DialTimeout("tcp", mixed, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		t.Fatal(err)
	}
	var greet [2]byte
	n, err := conn.Read(greet[:])
	if err == nil && n == 2 && greet[0] == 0x05 && greet[1] == 0x00 {
		t.Fatal("mixed-port accepted SOCKS5 no-auth; unauthenticated DNS path is open")
	}

	if err := socks5UnauthConnect(mixed, "1.1.1.1", 53); err == nil {
		t.Fatal("unauthenticated SOCKS5 CONNECT to :53 succeeded")
	}
}

type dnsSniffer struct {
	fd     int
	cmd    *exec.Cmd
	mu     sync.Mutex
	seen   map[string]struct{}
	blob   strings.Builder
	stop   chan struct{}
	done   chan struct{}
	closed sync.Once
}

func startDNSSniffer(t *testing.T) *dnsSniffer {
	t.Helper()
	if s, err := startAFPacketSniffer(); err == nil {
		return s
	}
	s, err := startPrivilegedDNSSniffer()
	if err != nil {
		t.Fatalf("cannot observe host port-53 queries: %v", err)
	}
	return s
}

func startAFPacketSniffer() (*dnsSniffer, error) {
	fd, err := unix.Socket(unix.AF_PACKET, unix.SOCK_RAW, int(htons(unix.ETH_P_ALL)))
	if err != nil {
		return nil, err
	}
	if err := unix.Bind(fd, &unix.SockaddrLinklayer{
		Protocol: htons(unix.ETH_P_ALL),
		Ifindex:  0,
	}); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	tv := unix.NsecToTimeval(int64(200 * time.Millisecond))
	_ = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &tv)

	s := &dnsSniffer{
		fd:   fd,
		seen: make(map[string]struct{}),
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}
	go s.loop()
	return s, nil
}

func startPrivilegedDNSSniffer() (*dnsSniffer, error) {
	if tcpdump := lookTCPDump(); tcpdump != "" {
		cmd := exec.Command("sudo", "-n", tcpdump, "-i", "any", "-nn", "-l", "-U", "port", "53")
		return startCmdSniffer(cmd, false)
	}
	py, err := exec.LookPath("python3")
	if err != nil {
		return nil, fmt.Errorf("tcpdump and python3 missing")
	}
	cmd := exec.Command("sudo", "-n", py, "-c", privilegedPacketDumpPython)
	return startCmdSniffer(cmd, true)
}

func lookTCPDump() string {
	for _, name := range []string{"tcpdump", "/usr/sbin/tcpdump", "/usr/bin/tcpdump"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
		if st, err := os.Stat(name); err == nil && !st.IsDir() {
			return name
		}
	}
	return ""
}

func startCmdSniffer(cmd *exec.Cmd, hexPackets bool) (*dnsSniffer, error) {
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s := &dnsSniffer{
		fd:   -1,
		cmd:  cmd,
		seen: make(map[string]struct{}),
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}
	ready := make(chan struct{})
	var readyOnce sync.Once
	markReady := func() { readyOnce.Do(func() { close(ready) }) }
	go func() {
		defer close(s.done)
		var wg sync.WaitGroup
		read := func(r io.Reader) {
			defer wg.Done()
			sc := bufio.NewScanner(r)
			sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
			for sc.Scan() {
				line := sc.Text()
				if strings.Contains(strings.ToLower(line), "listening on") {
					markReady()
				}
				s.ingestLine(line, hexPackets)
			}
		}
		wg.Add(2)
		go read(stdout)
		go read(stderr)
		wg.Wait()
		markReady()
	}()
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("privileged DNS sniffer did not start")
	}
	return s, nil
}

func (s *dnsSniffer) ingestLine(line string, hexPackets bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.blob.WriteString(strings.ToLower(line))
	s.blob.WriteByte('\n')
	if !hexPackets {
		return
	}
	raw, err := hex.DecodeString(strings.TrimSpace(line))
	if err != nil {
		return
	}
	for _, name := range dnsNamesFromFrame(raw) {
		s.seen[strings.ToLower(name)] = struct{}{}
	}
}

const privilegedPacketDumpPython = `
import socket, sys
s = socket.socket(socket.AF_PACKET, socket.SOCK_RAW, socket.ntohs(3))
try:
    s.bind(("any", 0))
except OSError:
    s.bind(("lo", 0))
sys.stdout.write("listening on any\n")
sys.stdout.flush()
while True:
    data = s.recv(65535)
    sys.stdout.write(data.hex() + "\n")
    sys.stdout.flush()
`

func (s *dnsSniffer) loop() {
	defer close(s.done)
	buf := make([]byte, 65535)
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		n, _, err := unix.Recvfrom(s.fd, buf, 0)
		if err != nil {
			if err == unix.EAGAIN || err == unix.EWOULDBLOCK || err == unix.EINTR {
				continue
			}
			return
		}
		for _, name := range dnsNamesFromFrame(buf[:n]) {
			s.mu.Lock()
			s.seen[strings.ToLower(name)] = struct{}{}
			s.mu.Unlock()
		}
	}
}

func (s *dnsSniffer) waitFor(name string, d time.Duration) bool {
	deadline := time.Now().Add(d)
	want := strings.ToLower(name)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		_, ok := s.seen[want]
		if !ok && strings.Contains(s.blob.String(), want) {
			ok = true
		}
		s.mu.Unlock()
		if ok {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func (s *dnsSniffer) close() {
	s.closed.Do(func() {
		close(s.stop)
		if s.cmd != nil && s.cmd.Process != nil {
			pgid := s.cmd.Process.Pid
			_ = exec.Command("sudo", "-n", "kill", "-TERM", fmt.Sprintf("-%d", pgid)).Run()
			_ = s.cmd.Process.Kill()
			_, _ = s.cmd.Process.Wait()
		}
		if s.fd >= 0 {
			_ = unix.Close(s.fd)
		}
		<-s.done
	})
}

func htons(v uint16) uint16 {
	return v<<8 | v>>8
}

func sendHostDNSQuery(name string) error {
	c, err := net.DialTimeout("udp4", "127.0.0.1:53", time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(time.Second))
	_, err = c.Write(dnsQuery(name))
	return err
}

func dnsQuery(name string) []byte {
	var b []byte
	b = binary.BigEndian.AppendUint16(b, 0x1234)
	b = binary.BigEndian.AppendUint16(b, 0x0100)
	b = binary.BigEndian.AppendUint16(b, 1)
	b = binary.BigEndian.AppendUint16(b, 0)
	b = binary.BigEndian.AppendUint16(b, 0)
	b = binary.BigEndian.AppendUint16(b, 0)
	for _, label := range strings.Split(name, ".") {
		b = append(b, byte(len(label)))
		b = append(b, label...)
	}
	b = append(b, 0)
	b = binary.BigEndian.AppendUint16(b, 1)
	b = binary.BigEndian.AppendUint16(b, 1)
	return b
}

func dnsNamesFromFrame(frame []byte) []string {
	var names []string
	for i := 0; i+28 <= len(frame); i++ {
		if frame[i]>>4 == 4 {
			ihl := int(frame[i]&0x0f) * 4
			if ihl < 20 || i+ihl+8 > len(frame) {
				continue
			}
			proto := frame[i+9]
			if proto != 17 && proto != 6 {
				continue
			}
			total := int(binary.BigEndian.Uint16(frame[i+2 : i+4]))
			if total < ihl+8 || i+total > len(frame) {
				total = len(frame) - i
			}
			names = append(names, dnsNamesFromTransport(proto, frame[i+ihl:i+total])...)
			continue
		}
		if frame[i]>>4 == 6 && i+48 <= len(frame) {
			proto := frame[i+6]
			if proto != 17 && proto != 6 {
				continue
			}
			payloadLen := int(binary.BigEndian.Uint16(frame[i+4 : i+6]))
			end := i + 40 + payloadLen
			if payloadLen < 8 || end > len(frame) {
				end = len(frame)
			}
			names = append(names, dnsNamesFromTransport(proto, frame[i+40:end])...)
		}
	}
	return names
}

func dnsNamesFromTransport(proto byte, seg []byte) []string {
	if proto == 17 {
		if len(seg) < 8 {
			return nil
		}
		src := binary.BigEndian.Uint16(seg[0:2])
		dst := binary.BigEndian.Uint16(seg[2:4])
		if src != 53 && dst != 53 {
			return nil
		}
		return dnsQuestionNames(seg[8:])
	}
	if len(seg) < 20 {
		return nil
	}
	src := binary.BigEndian.Uint16(seg[0:2])
	dst := binary.BigEndian.Uint16(seg[2:4])
	if src != 53 && dst != 53 {
		return nil
	}
	off := int(seg[12]>>4) * 4
	if off < 20 || off >= len(seg) {
		return nil
	}
	payload := seg[off:]
	if len(payload) >= 2 {
		msgLen := int(binary.BigEndian.Uint16(payload[:2]))
		if msgLen > 0 && 2+msgLen <= len(payload) {
			return dnsQuestionNames(payload[2 : 2+msgLen])
		}
	}
	return dnsQuestionNames(payload)
}

func dnsQuestionNames(msg []byte) []string {
	if len(msg) < 12 {
		return nil
	}
	qd := int(binary.BigEndian.Uint16(msg[4:6]))
	if qd <= 0 || qd > 16 {
		return nil
	}
	off := 12
	var names []string
	for i := 0; i < qd; i++ {
		name, next, ok := readDNSName(msg, off)
		if !ok || next+4 > len(msg) {
			return names
		}
		names = append(names, name)
		off = next + 4
	}
	return names
}

func readDNSName(msg []byte, off int) (string, int, bool) {
	var labels []string
	jumped := false
	end := off
	for steps := 0; steps < 128; steps++ {
		if off >= len(msg) {
			return "", 0, false
		}
		l := int(msg[off])
		if l == 0 {
			if !jumped {
				end = off + 1
			}
			return strings.Join(labels, "."), end, true
		}
		if l&0xc0 == 0xc0 {
			if off+1 >= len(msg) {
				return "", 0, false
			}
			ptr := int(binary.BigEndian.Uint16(msg[off:off+2]) & 0x3fff)
			if !jumped {
				end = off + 2
			}
			off = ptr
			jumped = true
			continue
		}
		off++
		if l > 63 || off+l > len(msg) {
			return "", 0, false
		}
		labels = append(labels, string(msg[off:off+l]))
		off += l
		if !jumped {
			end = off
		}
	}
	return "", 0, false
}

func udpDNSRoundTrip(t *testing.T, addr string, query []byte) []byte {
	t.Helper()
	c, err := net.DialTimeout("udp", addr, time.Second)
	if err != nil {
		return nil
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(400 * time.Millisecond))
	if _, err := c.Write(query); err != nil {
		return nil
	}
	buf := make([]byte, 2048)
	n, err := c.Read(buf)
	if err != nil {
		return nil
	}
	return buf[:n]
}

func tcpDNSRoundTrip(t *testing.T, addr string, query []byte) []byte {
	t.Helper()
	c, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return nil
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(400 * time.Millisecond))
	var frame []byte
	frame = binary.BigEndian.AppendUint16(frame, uint16(len(query)))
	frame = append(frame, query...)
	if _, err := c.Write(frame); err != nil {
		return nil
	}
	buf := make([]byte, 2048)
	n, err := c.Read(buf)
	if err != nil || n == 0 {
		return nil
	}
	return buf[:n]
}

func looksLikeDNSResponse(resp, query []byte) bool {
	if len(resp) < 12 {
		return false
	}
	payload := resp
	if len(resp) >= 14 && binary.BigEndian.Uint16(resp[:2]) == uint16(len(resp)-2) {
		payload = resp[2:]
	}
	if len(payload) < 12 {
		return false
	}
	if binary.BigEndian.Uint16(payload[0:2]) != binary.BigEndian.Uint16(query[0:2]) {
		return false
	}
	return payload[2]&0x80 != 0
}

func socks5UnauthConnect(proxy, host string, port int) error {
	conn, err := net.DialTimeout("tcp", proxy, 2*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return err
	}
	var greet [2]byte
	if _, err := conn.Read(greet[:]); err != nil {
		return err
	}
	if greet[0] != 0x05 || greet[1] != 0x00 {
		return fmt.Errorf("socks auth rejected: %x", greet)
	}
	req := []byte{0x05, 0x01, 0x00, 0x01}
	ip := net.ParseIP(host).To4()
	if ip == nil {
		return fmt.Errorf("need ipv4")
	}
	req = append(req, ip...)
	req = binary.BigEndian.AppendUint16(req, uint16(port))
	if _, err := conn.Write(req); err != nil {
		return err
	}
	var resp [10]byte
	n, err := conn.Read(resp[:])
	if err != nil {
		return err
	}
	if n >= 2 && resp[1] == 0x00 {
		return nil
	}
	return fmt.Errorf("socks connect rejected")
}

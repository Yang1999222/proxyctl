package api

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestUnlockProbeRealFetchFailClosedWhenProxyDown(t *testing.T) {
	cfg := setupUnlockProbeEnv(t, true, []store.RouteHop{{NodeID: "n_exit"}}, "n_exit")
	var hits atomic.Int64
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(target.Close)

	st, err := store.Load(paths.StorePath(cfg))
	if err != nil {
		t.Fatal(err)
	}
	st.Diagnostics.UnlockProbeTargets = []store.UnlockProbeTarget{{Key: "custom:lab", URL: target.URL}}
	if err := st.Diagnostics.NormalizeDiagnostics(); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(paths.StorePath(cfg), paths.LockPath(cfg), st.Revision); err != nil {
		t.Fatal(err)
	}

	mockUnlockProbeHooks(t, true, nil) // real unlockprobe.Fetch
	body := fmt.Sprintf(`{"node_ids":["n_exit"],"targets":["custom:lab"],"timeout_ms":1500,"persist":false}`)
	rec := postUnlockProbe(t, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if hits.Load() != 0 {
		t.Fatalf("direct leak: local target hits=%d body=%s", hits.Load(), rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "local-secret-pass") {
		t.Fatalf("leaked creds: %s", rec.Body.String())
	}
	var out struct {
		Results []struct {
			OK      bool `json:"ok"`
			Targets map[string]struct {
				Status string `json:"status"`
			} `json:"targets"`
		} `json:"results"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Results) != 1 || out.Results[0].Targets["custom:lab"].Status != "unknown" {
		t.Fatalf("want unknown when proxy down, got %s", rec.Body.String())
	}
}

func TestUnlockProbeRealFetchThroughAuthenticatedSOCKS(t *testing.T) {
	cfg := setupUnlockProbeEnv(t, true, []store.RouteHop{{NodeID: "n_exit"}}, "n_exit")
	st, err := store.Load(paths.StorePath(cfg))
	if err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", st.Port))
	if err != nil {
		t.Skipf("mixed port %d busy: %v", st.Port, err)
	}
	socks := &authSOCKS{ln: ln, user: st.Auth.Username, pass: st.Auth.Password}
	go socks.serve()
	t.Cleanup(func() { _ = ln.Close() })

	var hits atomic.Int64
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("lab-ok"))
	}))
	t.Cleanup(target.Close)

	st.Diagnostics.UnlockProbeTargets = []store.UnlockProbeTarget{{Key: "custom:lab", URL: target.URL}}
	if err := st.Diagnostics.NormalizeDiagnostics(); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(paths.StorePath(cfg), paths.LockPath(cfg), st.Revision); err != nil {
		t.Fatal(err)
	}

	mockUnlockProbeHooks(t, true, nil)
	rec := postUnlockProbe(t, `{"node_ids":["n_exit"],"targets":["custom:lab"],"timeout_ms":4000,"persist":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if socks.connects.Load() == 0 {
		t.Fatalf("probe never used authenticated socks; body=%s hits=%d", rec.Body.String(), hits.Load())
	}
	if strings.Contains(rec.Body.String(), st.Auth.Password) || strings.Contains(rec.Body.String(), "socks5h://") {
		t.Fatalf("leaked proxy url: %s", rec.Body.String())
	}
}

type authSOCKS struct {
	ln       net.Listener
	user     string
	pass     string
	connects atomic.Int64
}

func (s *authSOCKS) serve() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handle(c)
	}
}

func (s *authSOCKS) handle(c net.Conn) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(8 * time.Second))
	buf := make([]byte, 258)
	if _, err := io.ReadFull(c, buf[:2]); err != nil {
		return
	}
	nmethods := int(buf[1])
	if _, err := io.ReadFull(c, buf[:nmethods]); err != nil {
		return
	}
	if _, err := c.Write([]byte{0x05, 0x02}); err != nil { // username/password
		return
	}
	if _, err := io.ReadFull(c, buf[:2]); err != nil {
		return
	}
	ulen := int(buf[1])
	if _, err := io.ReadFull(c, buf[:ulen]); err != nil {
		return
	}
	user := string(buf[:ulen])
	if _, err := io.ReadFull(c, buf[:1]); err != nil {
		return
	}
	plen := int(buf[0])
	if _, err := io.ReadFull(c, buf[:plen]); err != nil {
		return
	}
	pass := string(buf[:plen])
	if user != s.user || pass != s.pass {
		_, _ = c.Write([]byte{0x01, 0x01})
		return
	}
	if _, err := c.Write([]byte{0x01, 0x00}); err != nil {
		return
	}
	if _, err := io.ReadFull(c, buf[:4]); err != nil {
		return
	}
	if buf[1] != 0x01 {
		return
	}
	var host string
	switch buf[3] {
	case 0x01:
		if _, err := io.ReadFull(c, buf[:4]); err != nil {
			return
		}
		host = net.IP(buf[:4]).String()
	case 0x03:
		if _, err := io.ReadFull(c, buf[:1]); err != nil {
			return
		}
		l := int(buf[0])
		if _, err := io.ReadFull(c, buf[:l]); err != nil {
			return
		}
		host = string(buf[:l])
	case 0x04:
		if _, err := io.ReadFull(c, buf[:16]); err != nil {
			return
		}
		host = net.IP(buf[:16]).String()
	default:
		return
	}
	if _, err := io.ReadFull(c, buf[:2]); err != nil {
		return
	}
	port := binary.BigEndian.Uint16(buf[:2])
	s.connects.Add(1)
	dst, err := net.DialTimeout("tcp", net.JoinHostPort(host, fmt.Sprintf("%d", port)), 3*time.Second)
	if err != nil {
		_, _ = c.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer dst.Close()
	_, _ = c.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})
	_ = c.SetDeadline(time.Time{})
	_ = dst.SetDeadline(time.Time{})
	go io.Copy(dst, c)
	_, _ = io.Copy(c, dst)
}

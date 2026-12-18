package probe

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

type memConn struct {
	r io.Reader
	w *bytes.Buffer
}

func (c *memConn) Read(p []byte) (int, error)         { return c.r.Read(p) }
func (c *memConn) Write(p []byte) (int, error)        { return c.w.Write(p) }
func (c *memConn) Close() error                       { return nil }
func (c *memConn) LocalAddr() net.Addr                { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1} }
func (c *memConn) RemoteAddr() net.Addr               { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 2} }
func (c *memConn) SetDeadline(time.Time) error        { return nil }
func (c *memConn) SetReadDeadline(time.Time) error    { return nil }
func (c *memConn) SetWriteDeadline(time.Time) error   { return nil }

func TestRunNegativeProbesOrderAndCoverage(t *testing.T) {
	opts := NegativeOptions{
		ProfilePort: 19001,
		DialTCP: func(ctx context.Context, network, address string) (net.Conn, error) {
			return nil, errors.New("connection refused")
		},
		WriteReadUDP: func(ctx context.Context, network, address string, payload []byte) ([]byte, error) {
			return nil, errors.New("connection refused")
		},
		LocalIPs: func() ([]net.IP, error) { return nil, nil },
		Now:      func() time.Time { return time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC) },
	}
	got := RunNegativeProbes(context.Background(), opts)
	if len(got) != len(AllNegativeIDs) {
		t.Fatalf("len=%d", len(got))
	}
	for i, id := range AllNegativeIDs {
		if got[i].ID != id {
			t.Fatalf("order[%d]=%s want %s", i, got[i].ID, id)
		}
		if got[i].CheckedAt.IsZero() {
			t.Fatalf("%s missing CheckedAt", id)
		}
	}
}

func TestIPv6DirectLeakTriState(t *testing.T) {
	t.Run("blocked", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegIPv6DirectLeak, NegativeOptions{
			DialTCP: func(ctx context.Context, network, address string) (net.Conn, error) {
				if network != "tcp6" {
					t.Fatalf("network=%s", network)
				}
				return nil, errors.New("network is unreachable")
			},
		})
		if res.Status != NegBlocked {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("unknown_timeout", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegIPv6DirectLeak, NegativeOptions{
			DialTCP: func(ctx context.Context, network, address string) (net.Conn, error) {
				return nil, errors.New("i/o timeout")
			},
		})
		if res.Status != NegUnknown {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("exposed", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegIPv6DirectLeak, NegativeOptions{
			DialTCP: func(ctx context.Context, network, address string) (net.Conn, error) {
				return &memConn{r: bytes.NewReader([]byte{0x16}), w: &bytes.Buffer{}}, nil
			},
		})
		if res.Status != NegExposed {
			t.Fatalf("%+v", res)
		}
	})
}

func TestUDP53DNSTriState(t *testing.T) {
	t.Run("blocked", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegUDP53DNSDirect, NegativeOptions{
			WriteReadUDP: func(ctx context.Context, network, address string, payload []byte) ([]byte, error) {
				return nil, errors.New("connection refused")
			},
		})
		if res.Status != NegBlocked {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("exposed", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegUDP53DNSDirect, NegativeOptions{
			WriteReadUDP: func(ctx context.Context, network, address string, payload []byte) ([]byte, error) {
				if payload[0] != 0x12 || payload[1] != 0x34 {
					t.Fatalf("bad query txn")
				}
				out := make([]byte, 12)
				out[0], out[1] = 0x12, 0x34
				return out, nil
			},
		})
		if res.Status != NegExposed {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("unknown", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegUDP53DNSDirect, NegativeOptions{
			WriteReadUDP: func(ctx context.Context, network, address string, payload []byte) ([]byte, error) {
				return nil, errors.New("i/o timeout")
			},
		})
		if res.Status != NegUnknown {
			t.Fatalf("%+v", res)
		}
	})
}

func TestSTUNTriState(t *testing.T) {
	mapped := encodeSTUNXORMapped("203.0.113.50")
	t.Run("exposed_no_expected", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegSTUNUDPDirect, NegativeOptions{
			WriteReadUDP: func(ctx context.Context, network, address string, payload []byte) ([]byte, error) {
				return mapped, nil
			},
		})
		if res.Status != NegExposed || !strings.Contains(res.Detail, "203.0.113.50") {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("blocked_matches_expected", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegSTUNUDPDirect, NegativeOptions{
			ExpectedExitIP: "203.0.113.50",
			WriteReadUDP: func(ctx context.Context, network, address string, payload []byte) ([]byte, error) {
				return mapped, nil
			},
		})
		if res.Status != NegBlocked {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("exposed_mismatch", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegSTUNUDPDirect, NegativeOptions{
			ExpectedExitIP: "198.51.100.1",
			WriteReadUDP: func(ctx context.Context, network, address string, payload []byte) ([]byte, error) {
				return mapped, nil
			},
		})
		if res.Status != NegExposed {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("unknown_short", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegSTUNUDPDirect, NegativeOptions{
			WriteReadUDP: func(ctx context.Context, network, address string, payload []byte) ([]byte, error) {
				return []byte{1, 2, 3}, nil
			},
		})
		if res.Status != NegUnknown {
			t.Fatalf("%+v", res)
		}
	})
}

func encodeSTUNXORMapped(ipStr string) []byte {
	ip := net.ParseIP(ipStr).To4()
	if ip == nil {
		panic(ipStr)
	}
	attr := make([]byte, 12)
	attr[1] = 0x01 // IPv4 family
	binary.BigEndian.PutUint16(attr[2:4], 0x1234^0x2112)
	cookie := []byte{0x21, 0x12, 0xA4, 0x42}
	for i := 0; i < 4; i++ {
		attr[4+i] = ip[i] ^ cookie[i]
	}
	msg := make([]byte, 20+4+len(attr))
	binary.BigEndian.PutUint16(msg[0:2], 0x0101) // success response
	binary.BigEndian.PutUint16(msg[2:4], uint16(4+len(attr)))
	binary.BigEndian.PutUint32(msg[4:8], stunMagicCookie)
	binary.BigEndian.PutUint16(msg[20:22], 0x0020)
	binary.BigEndian.PutUint16(msg[22:24], uint16(len(attr)))
	copy(msg[24:], attr)
	return msg
}

func TestParseSTUNXORMappedIPv4(t *testing.T) {
	raw := encodeSTUNXORMapped("198.51.100.20")
	got, ok := parseSTUNXORMappedIPv4(raw)
	if !ok || got != "198.51.100.20" {
		t.Fatalf("got=%q ok=%v", got, ok)
	}
}

func TestProxyAuthFailClosedTriState(t *testing.T) {
	t.Run("unknown_no_port", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegProxyAuthFailClosed, NegativeOptions{})
		if res.Status != NegUnknown {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("blocked_407", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegProxyAuthFailClosed, NegativeOptions{
			ProfilePort: 19001,
			DialTCP: func(ctx context.Context, network, address string) (net.Conn, error) {
				return &memConn{
					r: bytes.NewReader([]byte("HTTP/1.1 407 Proxy Authentication Required\r\n\r\n")),
					w: &bytes.Buffer{},
				}, nil
			},
		})
		if res.Status != NegBlocked {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("exposed_200", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegProxyAuthFailClosed, NegativeOptions{
			ProfilePort: 19001,
			DialTCP: func(ctx context.Context, network, address string) (net.Conn, error) {
				return &memConn{
					r: bytes.NewReader([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")),
					w: &bytes.Buffer{},
				}, nil
			},
		})
		if res.Status != NegExposed {
			t.Fatalf("%+v", res)
		}
	})
}

func TestNonLoopbackExposureTriState(t *testing.T) {
	t.Run("unknown_no_lan", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegNonLoopbackExposure, NegativeOptions{
			ProfilePort: 19001,
			LocalIPs:    func() ([]net.IP, error) { return nil, nil },
		})
		if res.Status != NegUnknown {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("blocked", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegNonLoopbackExposure, NegativeOptions{
			ProfilePort: 19001,
			LocalIPs:    func() ([]net.IP, error) { return []net.IP{net.IPv4(192, 0, 2, 10)}, nil },
			DialTCP: func(ctx context.Context, network, address string) (net.Conn, error) {
				if !strings.HasPrefix(address, "192.0.2.10:") {
					t.Fatalf("address=%s", address)
				}
				return nil, errors.New("connection refused")
			},
		})
		if res.Status != NegBlocked {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("exposed", func(t *testing.T) {
		res := RunNegativeProbe(context.Background(), NegNonLoopbackExposure, NegativeOptions{
			ProfilePort: 19001,
			LocalIPs:    func() ([]net.IP, error) { return []net.IP{net.IPv4(192, 0, 2, 10)}, nil },
			DialTCP: func(ctx context.Context, network, address string) (net.Conn, error) {
				return &memConn{r: bytes.NewReader(nil), w: &bytes.Buffer{}}, nil
			},
		})
		if res.Status != NegExposed {
			t.Fatalf("%+v", res)
		}
	})
}

func TestNegativeResultDetailOmitsCredentials(t *testing.T) {
	res := RunNegativeProbe(context.Background(), NegProxyAuthFailClosed, NegativeOptions{
		ProfilePort: 19001,
		DialTCP: func(ctx context.Context, network, address string) (net.Conn, error) {
			return &memConn{
				r: bytes.NewReader([]byte("HTTP/1.1 407 Proxy Authentication Required\r\nProxy-Authenticate: Basic realm=\"x\"\r\n\r\n")),
				w: &bytes.Buffer{},
			}, nil
		},
	})
	for _, bad := range []string{"password", "Password", "secret", "Authorization:"} {
		if strings.Contains(res.Detail, bad) {
			t.Fatalf("detail leaked %q: %q", bad, res.Detail)
		}
	}
}

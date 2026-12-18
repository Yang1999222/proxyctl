package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/fssec"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

const serveCookieName = "proxyctl_serve"

// ServeAuth gates loopback serve with a shared secret and Host/Origin checks.
type ServeAuth struct {
	token     string
	servePort string
}

func LoadOrCreateServeToken() (string, error) {
	if t := strings.TrimSpace(os.Getenv("PROXYCTL_SERVE_TOKEN")); t != "" {
		return t, nil
	}
	stRoot, err := paths.StateRoot()
	if err != nil {
		return "", err
	}
	if err := fssec.EnsurePrivateDir(stRoot); err != nil {
		return "", err
	}
	runtimeDir := paths.RuntimeDir(stRoot)
	if err := fssec.EnsurePrivateDir(runtimeDir); err != nil {
		return "", err
	}
	tokenPath := filepath.Join(runtimeDir, "serve.token")
	if b, err := os.ReadFile(tokenPath); err == nil {
		t := strings.TrimSpace(string(b))
		if t != "" {
			return t, nil
		}
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	t := hex.EncodeToString(b)
	if err := store.WriteBytes(tokenPath, []byte(t+"\n")); err != nil {
		return "", err
	}
	return t, nil
}

func NewServeAuth(token, listenAddr string) *ServeAuth {
	_, port, _ := net.SplitHostPort(listenAddr)
	return &ServeAuth{token: token, servePort: port}
}

func (sa *ServeAuth) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !sa.checkHost(r) {
			writeErr(w, http.StatusForbidden, fmt.Errorf("invalid Host"))
			return
		}
		if !sa.checkOrigin(r) {
			writeErr(w, http.StatusForbidden, fmt.Errorf("invalid Origin"))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && !sa.checkToken(r) {
			writeErr(w, http.StatusUnauthorized, fmt.Errorf("unauthorized"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (sa *ServeAuth) withBootstrapCookie(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sa.token != "" && sa.checkHost(r) && sa.checkSecFetchSiteForBootstrap(r) {
			http.SetCookie(w, &http.Cookie{
				Name:     serveCookieName,
				Value:    sa.token,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
				Expires:  time.Now().Add(365 * 24 * time.Hour),
			})
		}
		next.ServeHTTP(w, r)
	})
}

func (sa *ServeAuth) checkHost(r *http.Request) bool {
	host := r.Host
	if host == "" {
		host = r.Header.Get("Host")
	}
	return validServeHost(host, sa.servePort)
}

func validServeHost(host, servePort string) bool {
	if host == "" {
		return false
	}
	hostname, port, err := net.SplitHostPort(host)
	if err != nil {
		hostname = host
		port = ""
	}
	if hostname != "127.0.0.1" && hostname != "localhost" && hostname != "::1" {
		return false
	}
	if port != "" && servePort != "" && port != servePort {
		return false
	}
	return true
}

func (sa *ServeAuth) checkOrigin(r *http.Request) bool {
	return validLoopbackOrigin(r.Header.Get("Origin"), sa.servePort)
}

// checkSecFetchSiteForBootstrap gates the serve bootstrap cookie.
// Accepts same-origin navigations and top-level document loads (Sec-Fetch-Site: none).
// Rejects same-site (loopback, different port), cross-site, and missing Sec-Fetch-Site (fail-closed).
func (sa *ServeAuth) checkSecFetchSiteForBootstrap(r *http.Request) bool {
	sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))
	if sfs == "" {
		return false
	}
	if strings.EqualFold(sfs, "same-origin") {
		return true
	}
	if strings.EqualFold(sfs, "same-site") || strings.EqualFold(sfs, "cross-site") {
		return false
	}
	if strings.EqualFold(sfs, "none") {
		mode := strings.TrimSpace(r.Header.Get("Sec-Fetch-Mode"))
		dest := strings.TrimSpace(r.Header.Get("Sec-Fetch-Dest"))
		return strings.EqualFold(mode, "navigate") && strings.EqualFold(dest, "document")
	}
	return false
}

func (sa *ServeAuth) applyBoundListener(ln net.Listener) {
	if sa == nil || ln == nil {
		return
	}
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil || port == "" || port == "0" {
		return
	}
	sa.servePort = port
}

func validLoopbackOrigin(origin, servePort string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	h := u.Hostname()
	if h != "127.0.0.1" && h != "localhost" && h != "::1" {
		return false
	}
	originPort := u.Port()
	if originPort == "" {
		if servePort != "" {
			return false
		}
		return true
	}
	if servePort != "" && originPort != servePort {
		return false
	}
	return true
}

func (sa *ServeAuth) checkToken(r *http.Request) bool {
	want := []byte(sa.token)
	if c, err := r.Cookie(serveCookieName); err == nil && subtle.ConstantTimeCompare([]byte(c.Value), want) == 1 {
		return true
	}
	const prefix = "Bearer "
	auth := r.Header.Get("Authorization")
	if len(auth) > len(prefix) && strings.EqualFold(auth[:len(prefix)], prefix) {
		got := strings.TrimSpace(auth[len(prefix):])
		return subtle.ConstantTimeCompare([]byte(got), want) == 1
	}
	return false
}
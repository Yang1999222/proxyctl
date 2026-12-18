//go:build windows && manual_browser_smoke

// Manual smoke: real Chrome/Edge cookie persistence after ACL migration.
//
//	go test -count=1 -v -tags manual_browser_smoke -timeout 180s ./internal/fssec -run '^TestRealBrowserCookiePersistenceSmoke$'

package fssec_test

import (
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/browserlaunch"
	"github.com/Yang1999222/proxyctl/internal/fssec"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestRealBrowserCookiePersistenceSmoke(t *testing.T) {
	for _, kind := range []string{store.BrowserKindChrome, store.BrowserKindEdge} {
		kind := kind
		t.Run(kind, func(t *testing.T) {
			runBrowserCookiePersistenceSmoke(t, kind)
		})
	}
}

func runBrowserCookiePersistenceSmoke(t *testing.T, browserKind string) {
	t.Helper()

	bin, err := browserlaunch.ResolveBrowser(browserKind)
	if err != nil {
		t.Fatalf("resolve %s browser failed: %v", browserKind, err)
	}
	t.Logf("[%s] resolved binary: kind=%s path=%s", browserKind, bin.Kind, bin.Path)

	baseDir := t.TempDir()
	cfgRoot := filepath.Join(baseDir, "config")
	stateRoot := filepath.Join(baseDir, "state")
	setIsolatedProxyctlEnv(t, cfgRoot, stateRoot)

	gotCfg, err := paths.ConfigRoot()
	if err != nil {
		t.Fatalf("ConfigRoot failed: %v", err)
	}
	gotState, err := paths.StateRoot()
	if err != nil {
		t.Fatalf("StateRoot failed: %v", err)
	}
	if gotCfg != filepath.Clean(cfgRoot) || gotState != filepath.Clean(stateRoot) {
		t.Fatalf("unexpected roots: cfg=%q state=%q", gotCfg, gotState)
	}
	if err := paths.EnsureDirs(cfgRoot, stateRoot); err != nil {
		t.Fatalf("EnsureDirs failed: %v", err)
	}

	var (
		setOnce   sync.Once
		setHitCh  = make(chan struct{})
		checkMu   sync.Mutex
		checkHits = make(chan checkOutcome, 8)
	)

	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/set":
			http.SetCookie(w, &http.Cookie{
				Name:   "smoke_auth",
				Value:  "ok_token",
				Path:   "/",
				MaxAge: 86400,
			})
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "cookie set\n")
			t.Logf("[%s] target /set hit (via=%s)", browserKind, r.RemoteAddr)
			setOnce.Do(func() { close(setHitCh) })
		case "/check":
			c, cErr := r.Cookie("smoke_auth")
			val := ""
			if cErr == nil && c != nil {
				val = c.Value
			}
			status := http.StatusUnauthorized
			if val == "ok_token" {
				status = http.StatusOK
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(status)
			_, _ = fmt.Fprintf(w, "status=%d cookie=%q\n", status, val)
			t.Logf("[%s] target /check hit (via=%s): status=%d cookie=%q", browserKind, r.RemoteAddr, status, val)
			checkMu.Lock()
			select {
			case checkHits <- checkOutcome{status: status, cookieVal: val}:
			default:
			}
			checkMu.Unlock()
		case "/favicon.ico":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer targetSrv.Close()

	targetURL, err := url.Parse(targetSrv.URL)
	if err != nil {
		t.Fatalf("parse target URL: %v", err)
	}

	const (
		proxyUser = "smokeuser"
		proxyPass = "smokepass"
	)
	upstreamLn, upstreamPort := startMinimalAuthForwardProxy(t, proxyUser, proxyPass, targetURL.Host)
	defer upstreamLn.Close()

	profile := store.BrowserProfile{
		ID:      store.NewProfileID(),
		Name:    "smoke-" + browserKind,
		Browser: browserKind,
		Port:    upstreamPort,
		Auth: store.Auth{
			Username: proxyUser,
			Password: proxyPass,
		},
	}
	browserDir := paths.ProfileBrowserDir(stateRoot, profile.ID)

	var helperCmds []*exec.Cmd
	var helperMu sync.Mutex
	cleanupHelpers := func() {
		helperMu.Lock()
		defer helperMu.Unlock()
		for _, c := range helperCmds {
			if c != nil && c.Process != nil {
				_ = c.Process.Kill()
			}
		}
	}
	defer cleanupHelpers()

	openURLInRunningBrowser := func(target string) {
		cmd := exec.Command(bin.Path, "--user-data-dir="+filepath.Clean(browserDir), target)
		if err := cmd.Start(); err != nil {
			t.Fatalf("[%s] start secondary browser command (%s) failed: %v", browserKind, target, err)
		}
		helperMu.Lock()
		helperCmds = append(helperCmds, cmd)
		helperMu.Unlock()
		go func() {
			_ = cmd.Wait()
		}()
	}

	mgr1 := browserlaunch.NewManager()
	defer mgr1.StopAll()

	st1, err := mgr1.Launch(profile, browserDir)
	if err != nil {
		t.Fatalf("[%s] Run 1 Launch failed: %v", browserKind, err)
	}
	launchArgs := browserlaunch.BuildLaunchArgs(profile, browserDir, st1.BridgeAddr)
	t.Logf("[%s] hardened launch argv (%d flags): %s", browserKind, len(launchArgs), strings.Join(launchArgs, " "))
	t.Logf("[%s] Run 1 launched: pid=%d bridge=%s dir=%s", browserKind, st1.PID, st1.BridgeAddr, browserDir)

	time.Sleep(2 * time.Second)
	setURL := targetSrv.URL + "/set"
	openURLInRunningBrowser(setURL)

	select {
	case <-setHitCh:
	case <-time.After(8 * time.Second):
		t.Logf("[%s] /set not hit after 8s; retrying secondary open", browserKind)
		openURLInRunningBrowser(setURL)
		select {
		case <-setHitCh:
		case <-time.After(12 * time.Second):
			t.Fatalf("[%s] timed out waiting for /set hit at %s", browserKind, setURL)
		}
	}

	cookiesPath := filepath.Join(browserDir, "Default", "Network", "Cookies")
	walPath := cookiesPath + "-wal"
	logCookieFileSizes := func(tag string) {
		cInfo, cErr := os.Stat(cookiesPath)
		wInfo, wErr := os.Stat(walPath)
		var cSize, wSize int64 = -1, -1
		if cErr == nil {
			cSize = cInfo.Size()
		}
		if wErr == nil {
			wSize = wInfo.Size()
		}
		t.Logf("[%s] %s: Cookies size=%d (err=%v), Cookies-wal size=%d (err=%v)", browserKind, tag, cSize, cErr, wSize, wErr)
	}
	time.Sleep(3 * time.Second)
	logCookieFileSizes("after-3s")
	time.Sleep(30 * time.Second)
	logCookieFileSizes("after-33s")
	mgr1.StopAll()
	time.Sleep(1 * time.Second)

	defaultDir := filepath.Join(browserDir, "Default")
	networkDir := filepath.Join(defaultDir, "Network")
	cookiesFile := filepath.Join(networkDir, "Cookies")

	logIcaclsAndSIDs(t, browserKind+" post-Run-1", []string{
		browserDir,
		defaultDir,
		networkDir,
		cookiesFile,
	})
	for _, p := range []string{networkDir, cookiesFile} {
		if err := fssec.VerifyBrowserChildACL(p); err != nil {
			t.Fatalf("[%s] VerifyBrowserChildACL(%s) after Run 1: %v", browserKind, p, err)
		}
	}

	if err := paths.MigrateAndVerifyStartup(cfgRoot, stateRoot, t.Logf); err != nil {
		t.Fatalf("[%s] MigrateAndVerifyStartup failed: %v", browserKind, err)
	}
	if err := fssec.VerifyPrivateACL(browserDir); err != nil {
		t.Fatalf("[%s] VerifyPrivateACL(browserDir) failed after restart migration: %v", browserKind, err)
	}
	t.Logf("[%s] MigrateAndVerifyStartup succeeded and browserDir PrivateACL verified", browserKind)

	mgr2 := browserlaunch.NewManager()
	defer mgr2.StopAll()

	st2, err := mgr2.Launch(profile, browserDir)
	if err != nil {
		t.Fatalf("[%s] Run 2 Launch failed: %v", browserKind, err)
	}
	t.Logf("[%s] Run 2 launched: pid=%d bridge=%s", browserKind, st2.PID, st2.BridgeAddr)

	time.Sleep(2 * time.Second)
	checkURL := targetSrv.URL + "/check"
	openURLInRunningBrowser(checkURL)

	var outcome checkOutcome
	select {
	case outcome = <-checkHits:
	case <-time.After(8 * time.Second):
		t.Logf("[%s] /check not hit after 8s; retrying secondary open", browserKind)
		openURLInRunningBrowser(checkURL)
		select {
		case outcome = <-checkHits:
		case <-time.After(12 * time.Second):
			t.Fatalf("[%s] timed out waiting for /check hit at %s", browserKind, checkURL)
		}
	}

	mgr2.StopAll()
	time.Sleep(1 * time.Second)

	if outcome.status != http.StatusOK || outcome.cookieVal != "ok_token" {
		t.Fatalf("[%s] cookie did not persist across restart: status=%d cookie=%q", browserKind, outcome.status, outcome.cookieVal)
	}
	t.Logf("[%s] PASS cookie persisted across restart: status=%d cookie=%q", browserKind, outcome.status, outcome.cookieVal)

	logIcaclsAndSIDs(t, browserKind+" post-Run-2", []string{
		networkDir,
		cookiesFile,
	})
	for _, p := range []string{networkDir, cookiesFile} {
		if err := fssec.VerifyBrowserChildACL(p); err != nil {
			t.Fatalf("[%s] VerifyBrowserChildACL(%s) after Run 2: %v", browserKind, p, err)
		}
	}
}

type checkOutcome struct {
	status    int
	cookieVal string
}

func startMinimalAuthForwardProxy(t *testing.T, user, pass, targetHost string) (net.Listener, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen forward proxy: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	expectedAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Proxy-Authorization") != expectedAuth {
				w.Header().Set("Proxy-Authenticate", `Basic realm="smoke"`)
				w.WriteHeader(http.StatusProxyAuthRequired)
				return
			}
			if r.Method == http.MethodConnect {
				destConn, err := net.DialTimeout("tcp", targetHost, 5*time.Second)
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadGateway)
					return
				}
				hj, ok := w.(http.Hijacker)
				if !ok {
					_ = destConn.Close()
					http.Error(w, "hijack unsupported", http.StatusInternalServerError)
					return
				}
				clientConn, _, err := hj.Hijack()
				if err != nil {
					_ = destConn.Close()
					return
				}
				_, _ = io.WriteString(clientConn, "HTTP/1.1 200 Connection Established\r\n\r\n")
				go func() {
					_, _ = io.Copy(destConn, clientConn)
					_ = destConn.Close()
				}()
				go func() {
					_, _ = io.Copy(clientConn, destConn)
					_ = clientConn.Close()
				}()
				return
			}

			outURL := "http://" + targetHost + r.URL.RequestURI()
			req, err := http.NewRequestWithContext(r.Context(), r.Method, outURL, r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			for k, vals := range r.Header {
				if strings.EqualFold(k, "Proxy-Authorization") || strings.EqualFold(k, "Proxy-Connection") {
					continue
				}
				for _, v := range vals {
					req.Header.Add(k, v)
				}
			}
			resp, err := http.DefaultTransport.RoundTrip(req)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			defer resp.Body.Close()
			for k, vals := range resp.Header {
				for _, v := range vals {
					w.Header().Add(k, v)
				}
			}
			w.WriteHeader(resp.StatusCode)
			_, _ = io.Copy(w, resp.Body)
		}),
	}
	go func() {
		_ = srv.Serve(ln)
	}()
	t.Cleanup(func() {
		_ = srv.Close()
	})
	return ln, port
}

func logIcaclsAndSIDs(t *testing.T, label string, targetPaths []string) {
	t.Helper()
	for _, p := range targetPaths {
		if _, err := os.Stat(p); err != nil {
			t.Logf("[%s] path=%s: stat error (skipped icacls): %v", label, p, err)
			continue
		}
		out, err := exec.Command("icacls", p).CombinedOutput()
		t.Logf("[%s] icacls %s (err=%v):\n%s", label, p, err, strings.TrimRight(string(out), "\r\n"))

		rep, rErr := fssec.InspectPrivateACL(p)
		if rErr != nil {
			t.Logf("[%s] InspectPrivateACL(%s) error: %v", label, p, rErr)
			continue
		}
		var s115 []string
		for _, ace := range rep.ACEs {
			if strings.HasPrefix(ace.SID, "S-1-15-") {
				s115 = append(s115, fmt.Sprintf("%s(type=%d flags=0x%x mask=0x%x inherited=%v)", ace.SID, ace.Type, ace.Flags, ace.Mask, ace.Inherited))
			}
		}
		t.Logf("[%s] ACL summary %s: protected=%v inheritedACEs=%d principals=%v s1_15_aces=%v",
			label, p, rep.Protected, rep.InheritedACEs, rep.Principals, s115)
	}
}
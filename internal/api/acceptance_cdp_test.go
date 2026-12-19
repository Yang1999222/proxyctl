package api

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvAloneNeverEnablesBrowserCDP(t *testing.T) {
	t.Setenv(AcceptanceBrowserCDPEnv, "1")
	for _, srv := range []*Server{NewServer("127.0.0.1:0"), NewInProcessServer()} {
		if srv.profiles.mgr.AcceptanceRemoteDebugging() {
			t.Fatalf("server %q enabled browser CDP from the env switch alone", srv.addr)
		}
		srv.Shutdown()
	}
}

func TestInProcessServerRefusesBrowserCDP(t *testing.T) {
	t.Setenv(AcceptanceBrowserCDPEnv, "1")
	srv := NewInProcessServer()
	defer srv.Shutdown()
	if err := srv.EnableAcceptanceBrowserCDP(); err == nil {
		t.Fatal("desktop in-process server must refuse browser remote debugging")
	}
	if srv.profiles.mgr.AcceptanceRemoteDebugging() {
		t.Fatal("desktop in-process server enabled browser remote debugging")
	}
}

func TestServeServerEnablesBrowserCDPOnRequest(t *testing.T) {
	srv := NewServer("127.0.0.1:0")
	defer srv.Shutdown()
	if err := srv.EnableAcceptanceBrowserCDP(); err != nil {
		t.Fatal(err)
	}
	if !srv.profiles.mgr.AcceptanceRemoteDebugging() {
		t.Fatal("serve server should enable browser remote debugging when asked")
	}
}

func TestAcceptanceBrowserCDPRequestedOnlyForOne(t *testing.T) {
	for _, v := range []string{"", "0", "true", "yes", " 2"} {
		t.Setenv(AcceptanceBrowserCDPEnv, v)
		if AcceptanceBrowserCDPRequested() {
			t.Fatalf("value %q must not request browser CDP", v)
		}
	}
	t.Setenv(AcceptanceBrowserCDPEnv, "1")
	if !AcceptanceBrowserCDPRequested() {
		t.Fatal("value 1 should request browser CDP")
	}
}

func TestDesktopSourcesNeverReferenceBrowserCDP(t *testing.T) {
	for _, root := range []string{"../../desktop", "../desktop"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			s := string(b)
			for _, needle := range []string{"EnableAcceptanceBrowserCDP", "AcceptanceBrowserCDP", "EnableAcceptanceRemoteDebugging", "remote-debugging"} {
				if strings.Contains(s, needle) {
					t.Errorf("%s references %q; the desktop build must never enable browser CDP", path, needle)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
}

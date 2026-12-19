package cli

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestCLIStartAndVerifyRefuseMismatchedCore(t *testing.T) {
	dir := t.TempDir()
	cfgRoot := filepath.Join(dir, "config")
	stateRoot := filepath.Join(dir, "state")
	t.Setenv("PROXYCTL_HOME", cfgRoot)
	t.Setenv("PROXYCTL_STATE", stateRoot)
	t.Setenv("PROXYCTL_DATA", filepath.Join(dir, "data"))
	t.Setenv("PROXYCTL_CORE", "")
	if err := paths.EnsureDirs(cfgRoot, stateRoot); err != nil {
		t.Fatal(err)
	}
	st := store.Store{
		Version: store.Version, Port: store.DefaultPort,
		Auth: store.Auth{Username: "u", Password: "cli_secret_password"},
	}
	if err := st.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatal(err)
	}

	marker := filepath.Join(dir, "executed")
	bin, body := filepath.Join(dir, "mihomo"), []byte("#!/bin/sh\necho x > '"+marker+"'\n")
	if runtime.GOOS == "windows" {
		bin, body = filepath.Join(dir, "mihomo.exe"), []byte("not the pinned core")
	}
	if err := os.WriteFile(bin, body, 0o755); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "core.lock")
	content := fmt.Sprintf(`{"name":"mihomo","version":"v9.9.9","platform":"%s-%s","sha256":"%x"}`,
		runtime.GOOS, runtime.GOARCH, sha256.Sum256([]byte("the pinned core")))
	if err := os.WriteFile(lock, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROXYCTL_CORE_LOCK", lock)

	for name, run := range map[string]func() error{
		"start":       func() error { return cmdStart([]string{"--core", bin}) },
		"core verify": func() error { return cmdCoreVerify([]string{"--core", bin}) },
	} {
		err := run()
		var me *core.MismatchError
		if !errors.As(err, &me) || me.Core.Source != core.SourceExplicit {
			t.Fatalf("%s: want explicit-source mismatch, got %v", name, err)
		}
		for _, want := range []string{"v9.9.9", "--core", bin, "proxyctl core verify"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error missing %q:\n%s", name, want, err)
			}
		}
		if strings.Contains(err.Error(), "cli_secret_password") {
			t.Fatalf("%s: error leaked credentials", name)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("mismatched core was executed")
	}
	if _, err := os.Stat(paths.PidPath(stateRoot)); err == nil {
		t.Fatal("mismatched core left a pid file")
	}
}

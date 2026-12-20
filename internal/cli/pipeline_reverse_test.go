package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/compiler"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/pipeline"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func setupCLIPipelineEnv(t *testing.T) (cfgRoot, stateRoot string) {
	t.Helper()
	dir := t.TempDir()
	cfgRoot = filepath.Join(dir, "config")
	stateRoot = filepath.Join(dir, "state")
	t.Setenv("PROXYCTL_HOME", cfgRoot)
	t.Setenv("PROXYCTL_STATE", stateRoot)
	t.Setenv("PROXYCTL_DATA", filepath.Join(dir, "data"))
	t.Setenv("PROXYCTL_CORE", "")
	t.Setenv("PATH", t.TempDir())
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
	return cfgRoot, stateRoot
}

func TestCLIApplyRejectsRedlineViolatingCompile(t *testing.T) {
	_, stateRoot := setupCLIPipelineEnv(t)
	oldYAML := []byte("mixed-port: 1\nrules:\n  - MATCH,REJECT\n")
	if err := os.WriteFile(paths.ConfigYAML(stateRoot), oldYAML, 0o600); err != nil {
		t.Fatal(err)
	}
	restore := pipeline.SetCompileHookForTest(func(store.Store, compiler.Options) ([]byte, error) {
		return []byte("allow-lan: true\nbind-address: 0.0.0.0\nrules:\n  - MATCH,DIRECT\n"), nil
	})
	t.Cleanup(restore)

	if err := cmdApply(nil); err == nil {
		t.Fatal("CLI apply accepted redline-violating config")
	}
	got, err := os.ReadFile(paths.ConfigYAML(stateRoot))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(oldYAML) {
		t.Fatalf("CLI apply replaced old config:\n%s", got)
	}
}

func TestCLIStartRecompilesLeftoverRedlineYAML(t *testing.T) {
	_, stateRoot := setupCLIPipelineEnv(t)
	leftover := []byte("allow-lan: true\nrules:\n  - MATCH,DIRECT\n")
	if err := os.WriteFile(paths.ConfigYAML(stateRoot), leftover, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cmdStart(nil); err == nil {
		t.Fatal("CLI start succeeded without a core")
	}
	got, err := os.ReadFile(paths.ConfigYAML(stateRoot))
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if strings.Contains(text, "MATCH,DIRECT") || strings.Contains(text, "allow-lan: true") {
		t.Fatalf("CLI start kept leftover redline YAML:\n%s", text)
	}
	if _, err := os.Stat(paths.PidPath(stateRoot)); err == nil {
		t.Fatal("CLI start booted leftover YAML")
	}
}

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

const (
	e2eDirectDomain = "keep.example"
	e2eSlotURI      = "socks5h://u:p@203.0.113.9:1080"
)

func TestAdvancedRuntimeOmitsSavedFeaturesWhenOff(t *testing.T) {
	e := newEnv(t)
	_ = e.cmd("stop").Run()
	e.run("init", "--auto-port")
	importPath := filepath.Join(repoRoot(e.t), "test", "e2e", "testdata", "exit-node.yaml")
	e.run("import", "file", importPath)

	st, err := store.Load(paths.StorePath(e.cfg))
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Sources) == 0 || len(st.Sources[0].Nodes) == 0 {
		t.Fatal("no nodes imported")
	}
	if err := st.SelectNode(st.Sources[0].Nodes[0].ID); err != nil {
		t.Fatal(err)
	}
	st.Diagnostics.TunEnabled = true
	st.Diagnostics.TunStack = store.TunStackGVisor
	st.Diagnostics.DirectDomains = []string{e2eDirectDomain}
	res := store.DefaultResidentialSlots()
	res.Slots[0].URI = e2eSlotURI
	st.Residential = res
	st.AdvancedFeatures = false
	if err := st.Save(paths.StorePath(e.cfg), paths.LockPath(e.cfg), st.Revision); err != nil {
		t.Fatal(err)
	}

	e.run("apply")
	assertE2EAdvancedOffYAML(t, e)
	assertE2EAdvancedIntentKept(t, e)

	setE2EAdvanced(t, e, true)
	e.run("apply")
	on := readE2ERuntime(t, e)
	for _, want := range []string{"tun:", "DOMAIN-SUFFIX," + e2eDirectDomain + ",DIRECT", "res:slot1", store.GroupResidential} {
		if !strings.Contains(on, want) {
			t.Fatalf("advanced-on runtime missing %q", want)
		}
	}
	if strings.Contains(on, "MATCH,DIRECT") {
		t.Fatal("advanced-on runtime has MATCH,DIRECT")
	}
	assertE2EAdvancedIntentKept(t, e)

	setE2EAdvanced(t, e, false)
	e.run("apply")
	assertE2EAdvancedOffYAML(t, e)
	assertE2EAdvancedIntentKept(t, e)
}

func setE2EAdvanced(t *testing.T, e *env, on bool) {
	t.Helper()
	st, err := store.Load(paths.StorePath(e.cfg))
	if err != nil {
		t.Fatal(err)
	}
	st.AdvancedFeatures = on
	if err := st.Save(paths.StorePath(e.cfg), paths.LockPath(e.cfg), st.Revision); err != nil {
		t.Fatal(err)
	}
}

func readE2ERuntime(t *testing.T, e *env) string {
	t.Helper()
	b, err := os.ReadFile(paths.ConfigYAML(e.state))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func assertE2EAdvancedOffYAML(t *testing.T, e *env) {
	t.Helper()
	text := readE2ERuntime(t, e)
	for _, bad := range []string{"tun:", "DIRECT", "res:slot", store.GroupResidential, "MATCH,DIRECT"} {
		if strings.Contains(text, bad) {
			t.Fatalf("advanced-off runtime contains %q", bad)
		}
	}
	if !strings.Contains(text, "MATCH,ROUTE") {
		t.Fatal("advanced-off runtime missing MATCH,ROUTE")
	}
}

func assertE2EAdvancedIntentKept(t *testing.T, e *env) {
	t.Helper()
	st, err := store.Load(paths.StorePath(e.cfg))
	if err != nil {
		t.Fatal(err)
	}
	if !st.Diagnostics.TunEnabled || len(st.Diagnostics.DirectDomains) != 1 || st.Diagnostics.DirectDomains[0] != e2eDirectDomain {
		t.Fatalf("saved diagnostics intent lost: %+v", st.Diagnostics)
	}
	if len(st.Residential.Slots) == 0 || st.Residential.Slots[0].URI != e2eSlotURI {
		t.Fatalf("saved residential intent lost: %+v", st.Residential)
	}
}

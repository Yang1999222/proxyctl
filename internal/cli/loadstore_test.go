package cli

import (
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

func TestLoadStoreHydratesCircuitBreakForCompileReject(t *testing.T) {
	dir := t.TempDir()
	cfgRoot := dir + "/config"
	stateRoot := dir + "/state"
	dataRoot := dir + "/data"
	t.Setenv("PROXYCTL_HOME", cfgRoot)
	t.Setenv("PROXYCTL_STATE", stateRoot)
	t.Setenv("PROXYCTL_DATA", dataRoot)
	if err := paths.EnsureDirs(cfgRoot, stateRoot); err != nil {
		t.Fatal(err)
	}

	st := store.Store{
		Version:  store.Version,
		Revision: 1,
		Port:     store.DefaultPort,
		Auth:     store.Auth{Username: "u", Password: "p"},
		Sources: []store.Source{{
			ID:   "src1",
			Name: "s",
			Kind: store.SourceKindFile,
			Nodes: []store.Node{{
				ID: "n1", Name: "exit", Type: "ss",
				Config: map[string]any{"server": "203.0.113.1", "port": 443, "cipher": "aes-256-gcm", "password": "x"},
			}},
		}},
	}
	ch, err := st.UpsertChain("chain1", []string{"n1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProfile(store.BrowserProfile{Name: "tripped", ChainID: ch.ID, Port: 18444}); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatal(err)
	}
	profID := st.Profiles[0].ID
	if err := store.SaveCircuitBreak(stateRoot, profID, store.CircuitBreakState{
		Active: true, TriggeredAt: time.Now().UTC(), Violation: "country_drift",
	}); err != nil {
		t.Fatal(err)
	}

	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := loadStore(e)
	if err != nil {
		t.Fatal(err)
	}
	p, _, ok := loaded.FindProfile(profID)
	if !ok || !p.IsCircuitBroken() {
		t.Fatal("loadStore must hydrate circuit break sidecar")
	}

	yamlBytes, err := compileTo(e, loaded)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(yamlBytes, &doc); err != nil {
		t.Fatal(err)
	}
	wantListener := store.ProfileListenerName(profID)
	foundReject := false
	for _, raw := range doc["listeners"].([]any) {
		m := raw.(map[string]any)
		if m["name"] == wantListener && m["proxy"] == "REJECT" {
			foundReject = true
		}
	}
	if !foundReject {
		t.Fatalf("circuit-broken profile must compile listener to REJECT; listeners=%v", doc["listeners"])
	}
}
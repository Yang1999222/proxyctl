package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAdvancedFeaturesDefaultOff(t *testing.T) {
	if NewEmpty().AdvancedFeatures {
		t.Fatal("new store must default advanced features off")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "sources.json")
	lock := filepath.Join(dir, "store.lock")
	s := NewEmpty()
	if err := s.Save(path, lock, 0); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AdvancedFeatures {
		t.Fatal("saved empty store enabled advanced features")
	}

	raw := `{
  "version": 1,
  "revision": 1,
  "port": 17890,
  "auto_port": false,
  "auth": {"username": "u", "password": "p"},
  "selected": "",
  "route_hops": [],
  "sources": []
}`
	missing := filepath.Join(dir, "missing-flag.json")
	if err := os.WriteFile(missing, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(missing)
	if err != nil {
		t.Fatal(err)
	}
	if got.AdvancedFeatures {
		t.Fatal("missing advanced_features field must load as off")
	}
}

func TestCorruptStoreCannotEnableAdvancedFeatures(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sources.json")
	if err := os.WriteFile(path, []byte(`{"advanced_features":true`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err == nil {
		t.Fatal("corrupt store must fail to load")
	}
	if got.AdvancedFeatures {
		t.Fatal("corrupt store returned advanced features enabled")
	}

	if err := os.WriteFile(path, []byte(`{"version":1,"revision":1,"port":17890,"auth":{"username":"u","password":"p"},"route_hops":[],"sources":[],"advanced_features":"yes"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = Load(path)
	if err == nil {
		t.Fatal("non-bool advanced_features must fail to load")
	}
	if got.AdvancedFeatures {
		t.Fatal("invalid advanced_features type enabled the switch")
	}
}

func TestAdvancedFeaturesPersistsOnStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sources.json")
	lock := filepath.Join(dir, "store.lock")
	s := NewEmpty()
	s.AdvancedFeatures = true
	if err := s.Save(path, lock, 0); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.AdvancedFeatures {
		t.Fatal("advanced_features true was not persisted")
	}
}

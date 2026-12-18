package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWailsScaffoldConfig(t *testing.T) {
	root := findRepoRoot(t)
	cfgPath := filepath.Join(root, "desktop", "wails.json")
	b, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Name      string `json:"name"`
		BuildTags string `json:"build:tags"`
		Info      struct {
			ProductName    string `json:"productName"`
			ProductVersion string `json:"productVersion"`
		} `json:"info"`
		AssetDir string `json:"assetdir"`
		Version  string `json:"version"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Name != "proxyctl" || doc.Info.ProductName != "proxyctl" {
		t.Fatalf("unexpected product name: %+v", doc)
	}
	if doc.AssetDir != "frontend/dist" {
		t.Fatalf("assetdir=%q", doc.AssetDir)
	}
	if doc.BuildTags != "wails" {
		t.Fatalf("build:tags=%q want wails", doc.BuildTags)
	}
	if doc.Version != "2" {
		t.Fatalf("version=%q want 2", doc.Version)
	}
	manifestPath := filepath.Join(root, "desktop", "update-manifest.json")
	mb, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var man struct {
		Latest struct {
			Version string `json:"version"`
		} `json:"latest"`
	}
	if err := json.Unmarshal(mb, &man); err != nil {
		t.Fatal(err)
	}
	if man.Latest.Version != doc.Info.ProductVersion {
		t.Fatalf("update-manifest latest %q != productVersion %q", man.Latest.Version, doc.Info.ProductVersion)
	}
	index := filepath.Join(root, "desktop", "frontend", "dist", "index.html")
	if st, err := os.Stat(index); err != nil || st.IsDir() {
		t.Fatalf("missing placeholder index: %v", err)
	}
}

func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}
package importx

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

// Candidate is a local Clash-family config that may contain importable nodes.
// It never carries node secrets or subscription URLs.
type Candidate struct {
	ID           string       `json:"id"`
	Label        string       `json:"label"`
	Name         string       `json:"name"`
	Path         string       `json:"path"`
	NodeCount    int          `json:"node_count"`
	SkippedCount int          `json:"skipped_count,omitempty"`
	Skip         *SkipSummary `json:"skip,omitempty"`
	Location     string       `json:"location"`
	Supported    bool         `json:"supported"`
	Unavailable  string       `json:"unavailable_reason,omitempty"`
}

type layoutKind int

const (
	// Clash for Windows: config.yaml is a base config, cfw-settings.yaml app
	// settings; nodes live in profiles/*.yml indexed by profiles/list.yml.
	layoutCFW layoutKind = iota
	// Clash Verge / Verge Rev / Nyanpasu: profiles.yaml items → profiles/<file>.
	layoutVerge
	// mihomo-party: profile.yaml items → profiles/<id>.yaml.
	layoutParty
	// Plain directory: config.yaml plus profiles/*.yaml.
	layoutPlain
)

type appDir struct {
	app  string
	root string
	kind layoutKind
}

// Files that belong to Clash GUIs but never hold nodes.
var settingsFiles = map[string]bool{
	"cfw-settings.yaml": true, "list.yml": true, "list.yaml": true,
	"profiles.yaml": true, "profile.yaml": true, "verge.yaml": true,
	"dns_config.yaml": true, "clash-verge.yaml": true, "clash-verge-check.yaml": true,
	"mihomo-party.yaml": true, "nyanpasu-config.yaml": true,
}

// DetectLocalCandidates scans common Clash-family GUI profile directories.
func DetectLocalCandidates() []Candidate {
	home, err := os.UserHomeDir()
	if err != nil {
		return []Candidate{}
	}
	cfg, _ := os.UserConfigDir()
	return detectIn(home, cfg)
}

func appDirs(home, cfg string) []appDir {
	dotCfg := filepath.Join(home, ".config")
	share := filepath.Join(home, ".local", "share")
	dirs := []appDir{
		{"Clash for Windows", filepath.Join(dotCfg, "clash"), layoutCFW},
	}
	for _, base := range []string{cfg, share, dotCfg} {
		if base == "" {
			continue
		}
		dirs = append(dirs,
			appDir{"Clash Verge Rev", filepath.Join(base, "io.github.clash-verge-rev.clash-verge-rev"), layoutVerge},
			appDir{"Clash Verge", filepath.Join(base, "io.github.clash-verge"), layoutVerge},
			appDir{"Clash Nyanpasu", filepath.Join(base, "clash-nyanpasu"), layoutVerge},
			appDir{"mihomo-party", filepath.Join(base, "mihomo-party"), layoutParty},
			appDir{"FlClash", filepath.Join(base, "com.follow", "clash"), layoutPlain},
		)
	}
	dirs = append(dirs,
		appDir{"Clash Verge Rev", filepath.Join(dotCfg, "clash-verge-rev"), layoutVerge},
		appDir{"Clash Verge", filepath.Join(dotCfg, "clash-verge"), layoutVerge},
		appDir{"mihomo", filepath.Join(dotCfg, "mihomo"), layoutPlain},
	)
	return dirs
}

func detectIn(home, cfg string) []Candidate {
	out := []Candidate{}
	seenRoot := map[string]bool{}
	seenPath := map[string]bool{}
	for _, d := range appDirs(home, cfg) {
		key := strings.ToLower(filepath.Clean(d.root))
		if seenRoot[key] {
			continue
		}
		seenRoot[key] = true
		if fi, err := os.Stat(d.root); err != nil || !fi.IsDir() {
			continue
		}
		var cands []Candidate
		switch d.kind {
		case layoutCFW:
			if _, err := os.Stat(filepath.Join(d.root, "cfw-settings.yaml")); err != nil {
				d.app = "Clash"
			}
			cands = scanCFW(d.app, d.root)
		case layoutVerge:
			cands = scanIndexed(d.app, d.root, vergeIndex(d.root))
		case layoutParty:
			cands = scanIndexed(d.app, d.root, partyIndex(d.root))
		default:
			cands = scanPlain(d.app, d.root)
		}
		found := false
		for _, c := range cands {
			k := strings.ToLower(c.Path)
			if seenPath[k] {
				continue
			}
			seenPath[k] = true
			out = append(out, c)
			found = true
		}
		if !found {
			out = append(out, Candidate{
				ID: idFor(d.root), Label: d.app, Name: d.app, Path: d.root, Location: "本地",
				Unavailable: "已安装但没有找到含节点的配置文件（请先在原软件里更新订阅）",
			})
		}
	}
	return out
}

// indexEntry maps a GUI's display name to a file inside root/profiles.
type indexEntry struct{ name, file string }

func scanCFW(app, root string) []Candidate {
	var out []Candidate
	if c, ok := optionalConfig(app, root); ok {
		out = append(out, c)
	}
	var list struct {
		Files []struct {
			Time string `yaml:"time"`
			Name string `yaml:"name"`
		} `yaml:"files"`
	}
	var idx []indexEntry
	if b, err := readSmall(filepath.Join(root, "profiles", "list.yml")); err == nil {
		if yaml.Unmarshal(normalizeText(b), &list) == nil {
			idx = []indexEntry{}
			for _, f := range list.Files {
				idx = append(idx, indexEntry{name: f.Name, file: f.Time})
			}
		}
	}
	return append(out, scanIndexed(app, root, idx)...)
}

func vergeIndex(root string) []indexEntry {
	var doc struct {
		Items []struct {
			Type string `yaml:"type"`
			Name string `yaml:"name"`
			File string `yaml:"file"`
		} `yaml:"items"`
	}
	b, err := readSmall(filepath.Join(root, "profiles.yaml"))
	if err != nil || yaml.Unmarshal(normalizeText(b), &doc) != nil {
		return nil
	}
	idx := []indexEntry{}
	for _, it := range doc.Items {
		if it.Type == "remote" || it.Type == "local" {
			idx = append(idx, indexEntry{name: it.Name, file: it.File})
		}
	}
	return idx
}

func partyIndex(root string) []indexEntry {
	var doc struct {
		Items []struct {
			ID   string `yaml:"id"`
			Name string `yaml:"name"`
		} `yaml:"items"`
	}
	b, err := readSmall(filepath.Join(root, "profile.yaml"))
	if err != nil || yaml.Unmarshal(normalizeText(b), &doc) != nil {
		return nil
	}
	idx := []indexEntry{}
	for _, it := range doc.Items {
		if it.ID != "" {
			idx = append(idx, indexEntry{name: it.Name, file: it.ID + ".yaml"})
		}
	}
	return idx
}

// scanIndexed lists the GUI's indexed profiles with their display names. GUIs
// leave stale snapshots of deleted subscriptions in profiles/, so the
// directory is only scanned when there is no index at all (idx == nil).
func scanIndexed(app, root string, idx []indexEntry) []Candidate {
	dir := filepath.Join(root, "profiles")
	if idx == nil {
		return scanProfilesDir(app, dir)
	}
	var out []Candidate
	for _, e := range idx {
		if !safeFileName(e.file) {
			continue
		}
		path := filepath.Join(dir, e.file)
		if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		name := strings.TrimSpace(e.name)
		if name == "" {
			name = stem(e.file)
		}
		c, _ := inspectFile(app, name, path)
		out = append(out, c)
	}
	return out
}

func scanPlain(app, root string) []Candidate {
	var out []Candidate
	if c, ok := optionalConfig(app, root); ok {
		out = append(out, c)
	}
	return append(out, scanProfilesDir(app, filepath.Join(root, "profiles"))...)
}

// optionalConfig offers root/config.yaml only when it actually holds nodes;
// GUI base configs (ports/mode only) are hidden.
func optionalConfig(app, root string) (Candidate, bool) {
	path := filepath.Join(root, "config.yaml")
	if _, err := os.Stat(path); err != nil {
		return Candidate{}, false
	}
	c, code := inspectFile(app, "config", path)
	if code == CodeNoProxies || code == CodeYAML {
		return Candidate{}, false
	}
	return c, true
}

func scanProfilesDir(app, dir string) []Candidate {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	var out []Candidate
	for _, ent := range entries {
		name := ent.Name()
		lower := strings.ToLower(name)
		if !ent.Type().IsRegular() || settingsFiles[lower] {
			continue
		}
		if !strings.HasSuffix(lower, ".yaml") && !strings.HasSuffix(lower, ".yml") {
			continue
		}
		c, code := inspectFile(app, stem(name), filepath.Join(dir, name))
		// Unindexed override/merge/script snippets are not node configs.
		if code == CodeNoProxies || code == CodeYAML {
			continue
		}
		out = append(out, c)
	}
	return out
}

// inspectFile dry-runs ParseYAML on a local file and returns a candidate with
// a content-free reason when the file cannot be imported.
func inspectFile(app, name, path string) (Candidate, string) {
	name = clampName(name)
	c := Candidate{
		ID: idFor(path), Label: app + " · " + name, Name: name, Path: path, Location: "本地",
	}
	b, err := readSmall(path)
	if err != nil {
		if errors.Is(err, errTooLarge) {
			c.Unavailable = "文件超过 10 MiB"
			return c, CodeTooLarge
		}
		c.Unavailable = "无法读取文件"
		return c, "read"
	}
	res, err := ParseYAML(b, name, store.SourceKindFile, "", "", "")
	if err != nil {
		var pe *ParseError
		if errors.As(err, &pe) {
			c.Unavailable = pe.Msg
			if pe.Code == CodeYAML {
				c.Unavailable = "YAML 格式有误，无法解析"
			}
			return c, pe.Code
		}
		c.Unavailable = "无法解析此文件"
		return c, "unknown"
	}
	c.Supported = true
	c.NodeCount = len(res.Source.Nodes)
	c.SkippedCount = len(res.Source.Skipped)
	c.Skip = SummarizeSkips(res.Source.Skipped)
	c.Location = "本地副本"
	return c, ""
}

var errTooLarge = errors.New("too large")

func readSmall(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if fi.Size() > store.MaxImportBytes {
		return nil, errTooLarge
	}
	return os.ReadFile(path)
}

// safeFileName rejects index entries that try to escape the profiles dir.
func safeFileName(name string) bool {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\:`) {
		return false
	}
	return filepath.Base(name) == name
}

func stem(name string) string { return strings.TrimSuffix(name, filepath.Ext(name)) }

func clampName(name string) string {
	name = strings.TrimSpace(name)
	for len(name) > store.MaxSourceNameBytes {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	if name == "" {
		return "local"
	}
	return name
}

func idFor(path string) string {
	return strings.NewReplacer("/", "_", `\`, "_", ":", "_").Replace(path)
}

// CandidateName returns the display name of a detected local config at path,
// so imports keep the GUI's profile name instead of a random file id.
func CandidateName(path string) (string, bool) {
	clean := filepath.Clean(path)
	for _, c := range DetectLocalCandidates() {
		if strings.EqualFold(filepath.Clean(c.Path), clean) && c.Supported {
			return c.Name, true
		}
	}
	return "", false
}

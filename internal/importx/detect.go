package importx

import (
	"os"
	"path/filepath"
	"strings"
)

// Candidate is a local Clash-family config that may contain importable nodes.
type Candidate struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Path        string `json:"path"`
	NodeCount   int    `json:"node_count"`
	Location    string `json:"location"`
	Supported   bool   `json:"supported"`
	Unavailable string `json:"unavailable_reason,omitempty"`
}

// DetectLocalCandidates scans common Clash / Verge profile directories.
func DetectLocalCandidates() []Candidate {
	home, err := os.UserHomeDir()
	if err != nil {
		return []Candidate{}
	}
	type scanDir struct {
		label, rel string
	}
	dirs := []scanDir{
		{"Clash Verge Rev · profiles", filepath.Join(".config", "clash-verge-rev", "profiles")},
		{"Clash Verge · profiles", filepath.Join(".config", "clash-verge", "profiles")},
		{"Clash · config", filepath.Join(".config", "clash")},
		{"mihomo · profiles", filepath.Join(".config", "mihomo", "profiles")},
	}
	var out []Candidate
	for _, d := range dirs {
		root := filepath.Join(home, d.rel)
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			name := ent.Name()
			if !strings.HasSuffix(strings.ToLower(name), ".yaml") && !strings.HasSuffix(strings.ToLower(name), ".yml") {
				continue
			}
			path := filepath.Join(root, name)
			c := profileCandidate(d.label, name, path)
			out = append(out, c)
		}
	}
	if out == nil {
		return []Candidate{}
	}
	return out
}

func profileCandidate(appLabel, fileName, path string) Candidate {
	id := strings.ReplaceAll(path, "/", "_")
	b, err := os.ReadFile(path)
	if err != nil {
		return Candidate{
			ID: id, Label: appLabel + " · " + fileName, Path: path, Location: "本地",
			Supported: false, Unavailable: "无法读取文件",
		}
	}
	res, err := ParseYAML(b, strings.TrimSuffix(fileName, filepath.Ext(fileName)), "file", "", "", "")
	if err != nil {
		return Candidate{
			ID: id, Label: appLabel + " · " + fileName, Path: path, Location: "本地",
			Supported: false, Unavailable: "当前格式不支持自动解析",
		}
	}
	n := len(res.Source.Nodes)
	supported := n > 0
	c := Candidate{
		ID: id, Label: appLabel + " · " + strings.TrimSuffix(fileName, filepath.Ext(fileName)),
		Path: path, NodeCount: n, Location: "本地副本", Supported: supported,
	}
	if !supported {
		c.Unavailable = "未发现可导入节点"
	}
	return c
}
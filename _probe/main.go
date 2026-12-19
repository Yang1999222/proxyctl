package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/importx"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func main() {
	home, _ := os.UserHomeDir()
	cfg, _ := os.UserConfigDir()
	fmt.Printf("home has non-ascii=%v cfgdir under home=%v\n", hasNonASCII(home), strings.HasPrefix(cfg, home))
	for i, c := range importx.DetectLocalCandidates() {
		app := strings.SplitN(c.Label, " · ", 2)[0]
		rel := strings.TrimPrefix(c.Path, home)
		fmt.Printf("#%d app=%q underHome=%v ext=%s supported=%v nodes=%d skipped=%d reason=%q\n",
			i, app, rel != c.Path, filepath.Ext(c.Path), c.Supported, c.NodeCount, c.SkippedCount, c.Unavailable)
		if c.Supported {
			b, _ := os.ReadFile(c.Path)
			res, err := importx.ParseYAML(b, c.Name, store.SourceKindFile, "", "", "")
			if err != nil {
				fmt.Println("   parse err:", err)
				continue
			}
			types := map[string]int{}
			for _, n := range res.Source.Nodes {
				types[n.Type]++
			}
			fmt.Printf("   types=%v\n", types)
		}
	}
}

func hasNonASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return true
		}
	}
	return false
}

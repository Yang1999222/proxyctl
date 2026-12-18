package cli

import (
	"context"
	"flag"
	"fmt"
	"time"

	"github.com/Yang1999222/proxyctl/internal/probe"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func cmdNodeRank(args []string) error {
	fs := flag.NewFlagSet("node rank", flag.ContinueOnError)
	srcFilter := fs.String("source", "", "按来源过滤")
	limit := fs.Int("limit", 30, "显示前 N 名")
	if err := fs.Parse(args); err != nil {
		return err
	}
	e, err := openEnv()
	if err != nil {
		return err
	}
	s, err := loadStore(e)
	if err != nil {
		return err
	}
	type cand struct {
		src store.Source
		n   store.Node
	}
	var cands []cand
	for _, src := range s.Sources {
		if *srcFilter != "" && src.ID != *srcFilter && src.Name != *srcFilter {
			continue
		}
		for _, n := range src.Nodes {
			if store.BlockedReason(n) != "" {
				continue
			}
			cands = append(cands, cand{src, n})
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	type row struct {
		ms   int
		ok   bool
		src  string
		name string
		id   string
	}
	rows := make([]row, 0, len(cands))
	for _, c := range cands {
		host, port, err := store.EndpointHostPort(c.n)
		if err != nil {
			rows = append(rows, row{src: c.src.Name, name: c.n.Name, id: c.n.ID})
			continue
		}
		d, err := probe.TCP(ctx, host, port)
		if err != nil {
			rows = append(rows, row{src: c.src.Name, name: c.n.Name, id: c.n.ID})
			continue
		}
		ms := int(d / time.Millisecond)
		if ms < 1 {
			ms = 1
		}
		rows = append(rows, row{ms: ms, ok: true, src: c.src.Name, name: c.n.Name, id: c.n.ID})
	}
	// sort asc
	for i := 0; i < len(rows); i++ {
		for j := i + 1; j < len(rows); j++ {
			if !rows[i].ok || (rows[j].ok && rows[j].ms < rows[i].ms) {
				rows[i], rows[j] = rows[j], rows[i]
			}
		}
	}
	shown := *limit
	if shown < 1 {
		shown = 30
	}
	if shown > len(rows) {
		shown = len(rows)
	}
	rank := 0
	for i := 0; i < shown; i++ {
		r := rows[i]
		if r.ok {
			rank++
			fmt.Printf("%3d  %4d ms  [%s] %s  %s\n", rank, r.ms, r.src, r.name, r.id)
		}
	}
	fmt.Printf("（探测 %d 节点，TCP 握手延迟，跨订阅排行）\n", len(cands))
	return nil
}
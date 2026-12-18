package cli

import (
	"fmt"
	"strings"
)

func cmdRoute(args []string) error {
	fs := newFlagSet("route")
	transit := fs.String("transit", "", "中转节点 id 或名称（可省略为单跳）")
	hops := fs.String("hops", "", "多跳 node id 或名称，逗号分隔")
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
	expected := s.Revision
	if *hops != "" {
		parts := strings.Split(*hops, ",")
		var ids []string
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				ids = append(ids, p)
			}
		}
		if err := s.SetRouteHops(ids); err != nil {
			return err
		}
	} else {
		if fs.NArg() < 1 {
			return fmt.Errorf("用法：proxyctl route [--transit <id>] <exit> 或 proxyctl route --hops a,b,c")
		}
		if err := s.SetRoute(*transit, fs.Arg(0)); err != nil {
			return err
		}
	}
	if err := s.Save(e.storePath, e.lockPath, expected); err != nil {
		return err
	}
	fmt.Printf("route: hops=%d selected=%s active_chain=%s\n", len(s.RouteHops), s.Selected, s.ActiveChainID)
	return nil
}
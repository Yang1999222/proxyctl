package cli

import (
	"fmt"
	"strings"
)

func cmdChain(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法：proxyctl chain list | add <name> <hop>… | activate <name|id> | rm <name|id>")
	}
	switch args[0] {
	case "list":
		return cmdChainList()
	case "add":
		return cmdChainAdd(args[1:])
	case "activate":
		return cmdChainActivate(args[1:])
	case "rm", "delete":
		return cmdChainDelete(args[1:])
	default:
		return fmt.Errorf("未知子命令：%s", args[0])
	}
}

func cmdChainList() error {
	e, err := openEnv()
	if err != nil {
		return err
	}
	s, err := loadStore(e)
	if err != nil {
		return err
	}
	if len(s.Chains) == 0 {
		fmt.Println("(无命名链路)")
		return nil
	}
	for _, c := range s.Chains {
		ids := make([]string, len(c.Hops))
		for i, h := range c.Hops {
			if h.Filter != nil && h.NodeID == "" {
				ids[i] = fmt.Sprintf("filter:%v", h.Filter.Tags)
				continue
			}
			ids[i] = h.NodeID
			if n, ok := s.Find(h.NodeID); ok {
				ids[i] = n.Name
			}
		}
		active := ""
		if s.ActiveChainID == c.ID {
			active = " *"
		}
		fmt.Printf("%s %s (%s)%s\n", c.ID, c.Name, strings.Join(ids, " → "), active)
	}
	return nil
}

func cmdChainAdd(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("用法：proxyctl chain add <name> <hop> [hop…]")
	}
	name := args[0]
	hops := args[1:]
	e, err := openEnv()
	if err != nil {
		return err
	}
	s, err := loadStore(e)
	if err != nil {
		return err
	}
	expected := s.Revision
	c, err := s.UpsertChain(name, hops)
	if err != nil {
		return err
	}
	if err := s.Save(e.storePath, e.lockPath, expected); err != nil {
		return err
	}
	fmt.Printf("chain: saved %s hops=%d\n", c.ID, len(c.Hops))
	return nil
}

func cmdChainActivate(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法：proxyctl chain activate <name|id>")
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
	c, err := s.ActivateChain(args[0], nil)
	if err != nil {
		return err
	}
	if err := s.Save(e.storePath, e.lockPath, expected); err != nil {
		return err
	}
	fmt.Printf("chain: active %s hops=%d selected=%s\n", c.Name, len(s.RouteHops), s.Selected)
	return nil
}

func cmdChainDelete(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法：proxyctl chain rm <name|id>")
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
	if err := s.DeleteChain(args[0]); err != nil {
		return err
	}
	if err := s.Save(e.storePath, e.lockPath, expected); err != nil {
		return err
	}
	fmt.Println("chain: removed")
	return nil
}
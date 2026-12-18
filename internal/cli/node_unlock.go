package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func cmdNode(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法：proxyctl node list | rank | unlock …")
	}
	switch args[0] {
	case "list":
		return cmdNodeList(args[1:])
	case "rank":
		return cmdNodeRank(args[1:])
	case "unlock":
		return cmdNodeUnlock(args[1:])
	default:
		return fmt.Errorf("未知子命令：%s", args[0])
	}
}

func cmdNodeUnlock(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法：proxyctl node unlock get|set|clear <node_id> …")
	}
	switch args[0] {
	case "get":
		return cmdNodeUnlockGet(args[1:])
	case "set":
		return cmdNodeUnlockSet(args[1:])
	case "clear":
		return cmdNodeUnlockClear(args[1:])
	default:
		return fmt.Errorf("未知 unlock 子命令：%s", args[0])
	}
}

func resolveNodeID(s store.Store, idOrName string) (string, error) {
	if n, ok := s.Find(idOrName); ok {
		return n.ID, nil
	}
	if n, ok := s.FindByName(idOrName); ok {
		return n.ID, nil
	}
	return "", fmt.Errorf("节点不存在：%s", idOrName)
}

func cmdNodeUnlockGet(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法：proxyctl node unlock get <node_id>")
	}
	e, err := openEnv()
	if err != nil {
		return err
	}
	st, err := loadStore(e)
	if err != nil {
		return err
	}
	id, err := resolveNodeID(st, args[0])
	if err != nil {
		return err
	}
	n, _ := st.Find(id)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if n.Meta == nil || len(n.Meta.Unlock) == 0 {
		fmt.Println("{}")
		return nil
	}
	return enc.Encode(n.Meta.Unlock)
}

func cmdNodeUnlockSet(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("用法：proxyctl node unlock set <node_id> <service>=<status>[:region] …")
	}
	nodeRef := args[0]
	unlock := map[string]store.UnlockEntry{}
	for _, pair := range args[1:] {
		svc, rest, ok := strings.Cut(pair, "=")
		if !ok {
			return fmt.Errorf("无效项：%s", pair)
		}
		status, region, _ := strings.Cut(rest, ":")
		unlock[svc] = store.UnlockEntry{Status: status, Region: region}
	}
	e, err := openEnv()
	if err != nil {
		return err
	}
	st, err := loadStore(e)
	if err != nil {
		return err
	}
	id, err := resolveNodeID(st, nodeRef)
	if err != nil {
		return err
	}
	exp := st.Revision
	if err := st.SetNodeUnlock(id, unlock); err != nil {
		return err
	}
	return st.Save(e.storePath, e.lockPath, exp)
}

func cmdNodeUnlockClear(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法：proxyctl node unlock clear <node_id>")
	}
	e, err := openEnv()
	if err != nil {
		return err
	}
	st, err := loadStore(e)
	if err != nil {
		return err
	}
	id, err := resolveNodeID(st, args[0])
	if err != nil {
		return err
	}
	exp := st.Revision
	if err := st.SetNodeUnlock(id, nil); err != nil {
		return err
	}
	return st.Save(e.storePath, e.lockPath, exp)
}
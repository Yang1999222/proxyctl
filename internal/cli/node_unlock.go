package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/exitgate"
	"github.com/Yang1999222/proxyctl/internal/store"
	"github.com/Yang1999222/proxyctl/internal/unlockprobe"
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
		return fmt.Errorf("用法：proxyctl node unlock get|set|clear|probe …")
	}
	switch args[0] {
	case "get":
		return cmdNodeUnlockGet(args[1:])
	case "set":
		return cmdNodeUnlockSet(args[1:])
	case "clear":
		return cmdNodeUnlockClear(args[1:])
	case "probe":
		return cmdNodeUnlockProbe(args[1:])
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

func cmdNodeUnlockProbe(args []string) error {
	fs := newFlagSet("node unlock probe")
	idFlag := fs.String("id", "", "节点 id 或名称（默认当前 selected）")
	targetsFlag := fs.String("targets", "netflix", "逗号分隔 target")
	persistFlag := fs.Bool("persist", true, "写入 Node.meta.unlock")
	noPersist := fs.Bool("no-persist", false, "仅输出 JSON，不写入 store")
	overwrite := fs.Bool("overwrite-manual", false, "覆盖 source=manual 的同名标注")
	timeoutMS := fs.Int("timeout-ms", 15000, "单 target 超时毫秒")
	if err := fs.Parse(args); err != nil {
		return err
	}
	e, err := openEnv()
	if err != nil {
		return err
	}
	st, err := loadStore(e)
	if err != nil {
		return err
	}
	if err := st.Diagnostics.NormalizeDiagnostics(); err != nil {
		return err
	}
	if !st.Diagnostics.UnlockProbeEnabled {
		return fmt.Errorf("解锁探测未启用")
	}
	ctrl := core.NewController(e.sock)
	if !core.Inspect(e.pid, ctrl).ControllerAlive {
		return fmt.Errorf("核心未运行")
	}
	if len(st.RouteHops) == 0 {
		return fmt.Errorf("空链路")
	}
	nodeRef := strings.TrimSpace(*idFlag)
	if nodeRef == "" {
		nodeRef = st.Selected
	}
	if nodeRef == "" {
		return fmt.Errorf("未选择出口")
	}
	id, err := resolveNodeID(st, nodeRef)
	if err != nil {
		return err
	}
	if id != st.Selected {
		return fmt.Errorf("A1 仅探测当前选中出口")
	}
	proxyURL := st.ProxyURLH()
	if _, err := exitgate.ValidateProxyURL(proxyURL); err != nil {
		return fmt.Errorf("本地代理未就绪")
	}
	var targetKeys []string
	for _, p := range strings.Split(*targetsFlag, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			targetKeys = append(targetKeys, p)
		}
	}
	targets, err := unlockprobe.ResolveTargets(targetKeys, st.Diagnostics.UnlockProbeTargets)
	if err != nil {
		return err
	}
	timeout := time.Duration(*timeoutMS) * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), timeout*time.Duration(len(targets))+5*time.Second)
	defer cancel()
	probed, err := unlockprobe.ProbeTargets(ctx, unlockprobe.Options{
		ProxyURL: proxyURL,
		Targets:  targets,
		Timeout:  timeout,
	})
	if err != nil {
		return err
	}
	persist := *persistFlag && !*noPersist
	persisted := false
	if persist {
		exp := st.Revision
		changed, err := st.MergeNodeUnlock(id, unlockprobe.ProbeUnlockMap(probed), *overwrite)
		if err != nil {
			return err
		}
		if changed {
			if err := st.Save(e.storePath, e.lockPath, exp); err != nil {
				return err
			}
			persisted = true
		}
	}
	n, _ := st.Find(id)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"enabled":    true,
		"node_id":    id,
		"name":       n.Name,
		"route_mode": "selected_exit",
		"targets":    probed,
		"persisted":  persisted,
	})
}

package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/api"
	"github.com/Yang1999222/proxyctl/internal/compiler"
	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/importx"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

// Run is the CLI entrypoint.
func Run(args []string) int {
	if len(args) < 1 {
		printUsage()
		return 2
	}
	cmd, rest := args[0], args[1:]
	var err error
	switch cmd {
	case "help", "-h", "--help":
		printUsage()
		return 0
	default:
		if err := migrateIfInitialized(); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			return 1
		}
	}
	switch cmd {
	case "init":
		err = cmdInit(rest)
	case "import":
		err = cmdImport(rest)
	case "source":
		err = cmdSource(rest)
	case "node":
		err = cmdNode(rest)
	case "select":
		err = cmdSelect(rest)
	case "route":
		err = cmdRoute(rest)
	case "chain":
		err = cmdChain(rest)
	case "apply":
		err = cmdApply(rest)
	case "start":
		err = cmdStart(rest)
	case "stop":
		err = cmdStop(rest)
	case "status":
		err = cmdStatus(rest)
	case "check":
		err = cmdCheck(rest)
	case "core":
		err = cmdCore(rest)
	case "proxy-url":
		err = cmdProxyURL(rest)
	case "serve":
		err = cmdServe(rest)
	default:
		fmt.Fprintf(os.Stderr, "未知命令：%s\n\n", cmd)
		printUsage()
		return 2
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `proxyctl — 本机 Mihomo 出口管理器（P0）

用法:
  proxyctl init [--auto-port]
  proxyctl import file <path|->
  proxyctl source add <name> --url <url> [--interval SEC] [--direct] [--insecure-http]
  proxyctl source update <name> [--direct] [--insecure-http]
  proxyctl source interval <name> <seconds>   # 0 关闭自动刷新
  proxyctl source list | source rm <name>
  proxyctl node list [--source s] | node rank [--source s] [--limit N]
  proxyctl node unlock get|set|clear <node_id> [service=status[:region] …]
  proxyctl node unlock probe [--id n] [--targets netflix,youtube] [--no-persist]
  proxyctl select <node_id|name>
  proxyctl route [--transit <node>] <exit>
  proxyctl route --hops <n1>,<n2>,…
  proxyctl chain list | chain add <name> <hop>… | chain activate <name> | chain rm <name>
  proxyctl apply
  proxyctl start [--core path]
  proxyctl stop | status | check [--url URL]
  proxyctl core lock | core verify [--core path]
  proxyctl proxy-url
  proxyctl serve [--port 8765] [--api-only]

详见 docs/PLAN.md 与 docs/ACCEPTANCE.md
`)
}

type env struct {
	configRoot string
	stateRoot  string
	dataRoot   string
	storePath  string
	lockPath   string
	runtimeDir string
	configYAML string
	sock       string
	pid        string
	log        string
}

func migrateIfInitialized() error {
	e, err := openEnv()
	if err != nil {
		return err
	}
	if !shouldVerifyStartup(e) {
		return nil
	}
	return api.VerifyAndMigrateStartup()
}

func shouldVerifyStartup(e env) bool {
	for _, p := range []string{e.storePath, e.configRoot, e.stateRoot} {
		if p == "" {
			continue
		}
		if _, err := os.Lstat(p); err == nil || !os.IsNotExist(err) {
			return true
		}
	}
	return false
}

func openEnv() (env, error) {
	cfg, err := paths.ConfigRoot()
	if err != nil {
		return env{}, err
	}
	st, err := paths.StateRoot()
	if err != nil {
		return env{}, err
	}
	data, err := paths.DataRoot()
	if err != nil {
		return env{}, err
	}
	return env{
		configRoot: cfg,
		stateRoot:  st,
		dataRoot:   data,
		storePath:  paths.StorePath(cfg),
		lockPath:   paths.LockPath(cfg),
		runtimeDir: paths.RuntimeDir(st),
		configYAML: paths.ConfigYAML(st),
		sock:       paths.ControllerEndpoint(st),
		pid:        paths.PidPath(st),
		log:        paths.LogPath(st),
	}, nil
}

func loadStore(e env) (store.Store, error) {
	s, err := store.Load(e.storePath)
	if err != nil {
		if os.IsNotExist(err) {
			return store.Store{}, fmt.Errorf("尚未初始化：请先运行 proxyctl init")
		}
		return store.Store{}, err
	}
	if err := store.HydrateCircuitBreaks(e.stateRoot, &s); err != nil {
		return store.Store{}, err
	}
	return s, nil
}

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	autoPort := fs.Bool("auto-port", false, "在 127.0.0.1 上分配随机 mixed-port")
	if err := fs.Parse(args); err != nil {
		return err
	}
	e, err := openEnv()
	if err != nil {
		return err
	}
	if err := paths.EnsureDirs(e.configRoot, e.stateRoot); err != nil {
		return err
	}
	if _, err := os.Stat(e.storePath); err == nil {
		return fmt.Errorf("已存在 %s（拒绝覆盖）", e.storePath)
	}
	s := store.NewEmpty()
	if *autoPort {
		s.AutoPort = true
	}
	if err := s.AssignPortIfNeeded(); err != nil {
		return err
	}
	if err := s.Save(e.storePath, e.lockPath, 0); err != nil {
		return err
	}
	fmt.Printf("已初始化\n  store: %s\n  runtime: %s\n  user: %s\n  port: %d (auto_port=%v)\n",
		e.storePath, e.runtimeDir, s.Auth.Username, s.Port, s.AutoPort)
	return nil
}

func cmdImport(args []string) error {
	if len(args) < 1 || args[0] != "file" {
		return fmt.Errorf("用法：proxyctl import file <path|->")
	}
	rest := args[1:]
	if len(rest) < 1 {
		return fmt.Errorf("需要路径或 -")
	}
	pathArg := rest[0]
	name := "local"
	if len(rest) > 1 {
		name = rest[1]
	}
	var data []byte
	var err error
	if pathArg == "-" {
		data, err = io.ReadAll(io.LimitReader(os.Stdin, store.MaxImportBytes+1))
	} else {
		data, err = os.ReadFile(pathArg)
	}
	if err != nil {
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
	res, err := importx.ParseYAML(data, name, store.SourceKindFile, "", "", "")
	if err != nil {
		return err
	}
	expected := s.Revision
	s.UpsertSource(res.Source)
	if err := s.Save(e.storePath, e.lockPath, expected); err != nil {
		return err
	}
	printImportResult(res)
	return nil
}

func printImportResult(res importx.Result) {
	fmt.Printf("已导入来源 %q：%d 个节点", res.Source.Name, len(res.Source.Nodes))
	if s := importx.SummarizeSkips(res.Source.Skipped); s != nil {
		fmt.Printf("，已跳过 %s", s)
	}
	fmt.Println()
	for _, w := range res.Warns {
		fmt.Printf("warning: %s\n", w)
	}
	for _, sk := range res.Source.Skipped {
		fmt.Printf("skipped[%d] %s (%s): %s\n", sk.Index, sk.Name, sk.Type, sk.Reason)
	}
}

func cmdSource(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法：proxyctl source add|update|interval|list|rm …")
	}
	switch args[0] {
	case "list":
		return sourceList()
	case "rm", "remove":
		return sourceRM(args[1:])
	case "add":
		return sourceAdd(args[1:])
	case "update":
		return sourceUpdate(args[1:])
	case "interval":
		return sourceIntervalCmd(args[1:])
	default:
		return fmt.Errorf("未知 source 子命令：%s", args[0])
	}
}

func sourceList() error {
	e, err := openEnv()
	if err != nil {
		return err
	}
	s, err := loadStore(e)
	if err != nil {
		return err
	}
	if len(s.Sources) == 0 {
		fmt.Println("（空）")
		return nil
	}
	for _, src := range s.Sources {
		fmt.Printf("%s  %s  kind=%s  nodes=%d  fetch_via=%s\n", src.ID, src.Name, src.Kind, len(src.Nodes), src.FetchVia)
	}
	return nil
}

func sourceRM(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法：proxyctl source rm <name|id>")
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
	if err := s.RemoveSource(args[0]); err != nil {
		return err
	}
	return s.Save(e.storePath, e.lockPath, expected)
}

func sourceAdd(args []string) error {
	name, flags, err := splitNameAndFlags(args)
	if err != nil || name == "" {
		return fmt.Errorf("用法：proxyctl source add <name> --url <url> [--direct]")
	}
	fs := flag.NewFlagSet("source add", flag.ContinueOnError)
	rawURL := fs.String("url", "", "HTTPS 订阅")
	interval := fs.Int("interval", 0, "自动刷新间隔秒（≥300，0=关闭）")
	direct := fs.Bool("direct", false, "直连抓取（显式）")
	insecure := fs.Bool("insecure-http", false, "允许 http")
	if err := fs.Parse(flags); err != nil {
		return err
	}
	if *rawURL == "" {
		return fmt.Errorf("用法：proxyctl source add <name> --url <url> [--interval SEC] [--direct]")
	}
	return fetchAndUpsert(name, "", *rawURL, *direct, *insecure, *interval)
}

func sourceIntervalCmd(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("用法：proxyctl source interval <name> <seconds>（0 关闭）")
	}
	name := args[0]
	sec, err := strconv.Atoi(args[1])
	if err != nil {
		return fmt.Errorf("interval 需为整数秒")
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
	src, _, ok := s.FindSource(name)
	if !ok {
		return fmt.Errorf("来源不存在：%s", name)
	}
	if err := s.SetSourceInterval(src.ID, sec); err != nil {
		return err
	}
	if err := s.Save(e.storePath, e.lockPath, expected); err != nil {
		return err
	}
	if sec == 0 {
		fmt.Printf("已关闭 %s 的自动刷新\n", src.Name)
	} else {
		fmt.Printf("已设置 %s 自动刷新为 %d 秒\n", src.Name, sec)
	}
	return nil
}

func sourceUpdate(args []string) error {
	name, flags, err := splitNameAndFlags(args)
	if err != nil || name == "" {
		return fmt.Errorf("用法：proxyctl source update <name> [--direct]")
	}
	fs := flag.NewFlagSet("source update", flag.ContinueOnError)
	direct := fs.Bool("direct", false, "本次直连抓取")
	insecure := fs.Bool("insecure-http", false, "允许 http")
	if err := fs.Parse(flags); err != nil {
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
	src, _, ok := s.FindSource(name)
	if !ok {
		return fmt.Errorf("来源不存在：%s", name)
	}
	if src.URL == "" {
		return fmt.Errorf("来源 %s 没有 url，无法 update", name)
	}
	useDirect := *direct || src.FetchVia == store.FetchViaDirect
	return fetchAndUpsert(src.Name, src.ID, src.URL, useDirect, *insecure, -1)
}

// splitNameAndFlags allows `name --flag` ordering used in the plan's CLI.
func splitNameAndFlags(args []string) (name string, flags []string, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			// --url VALUE / --core VALUE style
			if !strings.Contains(a, "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				switch a {
				case "--url", "-url", "--core", "-core", "--source", "-source", "--interval", "-interval":
					flags = append(flags, args[i+1])
					i++
				}
			}
			continue
		}
		if name == "" {
			name = a
			continue
		}
		return "", nil, fmt.Errorf("多余参数：%s", a)
	}
	return name, flags, nil
}

// intervalSec: ≥0 sets auto-refresh after upsert; -1 leaves existing interval.
func fetchAndUpsert(name, id, rawURL string, direct, insecureHTTP bool, intervalSec int) error {
	e, err := openEnv()
	if err != nil {
		return err
	}
	s, err := loadStore(e)
	if err != nil {
		return err
	}
	expected := s.Revision
	if id == "" {
		if old, _, ok := s.FindSource(name); ok {
			id = old.ID
		}
	}

	proxyURL := ""
	if !direct {
		ctrl := core.NewController(e.sock)
		st := core.Inspect(e.pid, ctrl)
		if !st.ControllerAlive || len(s.RouteHops) == 0 {
			return fmt.Errorf("订阅默认经现有链路抓取，但核心未运行或尚无链路；请先 apply+start，或显式加 --direct")
		}
		proxyURL = s.ProxyURLH()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	data, usage, err := importx.FetchSubscription(ctx, importx.FetchOptions{
		URL: rawURL, Direct: direct, InsecureHTTP: insecureHTTP, ProxyURL: proxyURL,
	})
	if err != nil {
		return err // keep old nodes
	}
	fetchVia := store.FetchViaRoute
	if direct {
		fetchVia = store.FetchViaDirect
	}
	res, err := importx.ParseYAML(data, name, store.SourceKindURL, rawURL, fetchVia, id)
	if err != nil {
		return err
	}
	res.Source.Usage = usage
	s.UpsertSource(res.Source)
	if intervalSec >= 0 {
		if err := s.SetSourceInterval(res.Source.ID, intervalSec); err != nil {
			return err
		}
		res.Source.Interval = intervalSec
	}
	if err := s.Save(e.storePath, e.lockPath, expected); err != nil {
		return err
	}
	printImportResult(res)
	return nil
}

func cmdNodeList(args []string) error {
	fs := flag.NewFlagSet("node list", flag.ContinueOnError)
	srcFilter := fs.String("source", "", "按来源过滤")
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
	for _, src := range s.Sources {
		if *srcFilter != "" && src.ID != *srcFilter && src.Name != *srcFilter {
			continue
		}
		fmt.Printf("[%s] %s\n", src.ID, src.Name)
		for _, n := range src.Nodes {
			mark := " "
			if n.ID == s.Selected {
				mark = "*"
			}
			rn := store.RedactNode(n)
			server, _ := rn.Config["server"].(string)
			fmt.Printf("  %s %s  %-10s  %s  %v\n", mark, n.ID, n.Type, n.Name, server)
		}
	}
	return nil
}

func cmdSelect(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法：proxyctl select <node_id|name>")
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
	id := args[0]
	if _, ok := s.Find(id); !ok {
		if n, ok := s.FindByName(id); ok {
			id = n.ID
		}
	}
	if err := s.SelectNode(id); err != nil {
		return err
	}
	if err := s.Save(e.storePath, e.lockPath, expected); err != nil {
		return err
	}
	n, _ := s.Find(id)
	fmt.Printf("已选择出口：%s (%s)\n", n.Name, n.ID)
	return nil
}

func compileTo(e env, s store.Store) ([]byte, error) {
	if err := s.NormalizeRoute(); err != nil {
		return nil, err
	}
	return compiler.Compile(s, compiler.Options{Controller: e.sock})
}

func cmdApply(args []string) error {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	corePath := fs.String("core", "", "mihomo 路径（预检用）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	e, err := openEnv()
	if err != nil {
		return err
	}
	if err := paths.EnsureDirs(e.configRoot, e.stateRoot); err != nil {
		return err
	}
	s, err := loadStore(e)
	if err != nil {
		return err
	}
	expected := s.Revision
	yamlBytes, err := compileTo(e, s)
	if err != nil {
		return err
	}

	tmpCfg := e.configYAML + ".check"
	if err := store.WriteBytes(tmpCfg, yamlBytes); err != nil {
		return err
	}
	defer os.Remove(tmpCfg)
	if bin, err := core.ResolveBinary(*corePath, paths.DefaultCore(e.dataRoot)); err == nil {
		if err := core.TestConfig(bin, e.runtimeDir, tmpCfg); err != nil {
			return err
		}
	}

	ctrl := core.NewController(e.sock)
	st := core.Inspect(e.pid, ctrl)
	if st.ControllerAlive {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := core.PersistAndReload(ctx, ctrl, e.configYAML, paths.ConfigBackup(e.stateRoot), yamlBytes); err != nil {
			return err
		}
		closed, _ := core.FlushConnectionsAfterReload(ctx, ctrl, s.Diagnostics.FlushConnectionsAfterReload)
		if err := s.Save(e.storePath, e.lockPath, expected); err != nil {
			return err
		}
		_ = store.SaveAppliedRuntime(paths.AppliedRoute(e.stateRoot), s)
		if closed > 0 {
			fmt.Printf("已应用并热重载：%s（已关闭 %d 条连接）\n", e.configYAML, closed)
		} else {
			fmt.Printf("已应用并热重载：%s\n", e.configYAML)
		}
		return nil
	}

	if err := store.WriteBytes(e.configYAML, yamlBytes); err != nil {
		return err
	}
	if err := s.Save(e.storePath, e.lockPath, expected); err != nil {
		return err
	}
	_ = store.SaveAppliedRuntime(paths.AppliedRoute(e.stateRoot), s)
	fmt.Printf("已写入运行时配置：%s\n提示：核心未运行，执行 proxyctl start\n", e.configYAML)
	return nil
}

func cmdStart(args []string) error {
	fs := flag.NewFlagSet("start", flag.ContinueOnError)
	corePath := fs.String("core", "", "mihomo 路径")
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
	if err := paths.EnsureDirs(e.configRoot, e.stateRoot); err != nil {
		return err
	}
	if _, err := os.Stat(e.configYAML); err != nil {
		yamlBytes, err := compileTo(e, s)
		if err != nil {
			return err
		}
		if err := store.WriteBytes(e.configYAML, yamlBytes); err != nil {
			return err
		}
		_ = store.SaveAppliedRuntime(paths.AppliedRoute(e.stateRoot), s)
	}
	resolved, err := core.ResolveCore(*corePath, paths.DefaultCore(e.dataRoot))
	if err != nil {
		return err
	}
	bin := resolved.Path
	lockPath, err := core.FindLockPath()
	if err != nil {
		return err
	}
	lock, err := core.LoadLock(lockPath)
	if err != nil {
		return err
	}
	if err := core.VerifyResolved(resolved, lock); err != nil {
		return err
	}
	if err := core.TestConfig(bin, e.runtimeDir, e.configYAML); err != nil {
		return err
	}
	if err := core.Start(core.Paths{
		Binary: bin, HomeDir: e.runtimeDir, Config: e.configYAML,
		PidFile: e.pid, LogFile: e.log, Controller: e.sock,
	}); err != nil {
		return err
	}
	if err := ensurePortListening(s.Port); err != nil {
		_ = core.Stop(e.pid, e.sock, e.runtimeDir, bin)
		return err
	}
	fmt.Println("mihomo 已在后台启动")
	return nil
}

func ensurePortListening(port int) error {
	deadline := time.Now().Add(3 * time.Second)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			_ = c.Close()
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("启动后未在 %s 监听到端口", addr)
}

func cmdStop(args []string) error {
	fs := flag.NewFlagSet("stop", flag.ContinueOnError)
	corePath := fs.String("core", "", "用于核对的 mihomo 路径")
	if err := fs.Parse(args); err != nil {
		return err
	}
	e, err := openEnv()
	if err != nil {
		return err
	}
	bin, _ := core.ResolveBinary(*corePath, paths.DefaultCore(e.dataRoot))
	if err := core.Stop(e.pid, e.sock, e.runtimeDir, bin); err != nil {
		return err
	}
	fmt.Println("mihomo 已停止")
	return nil
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "JSON 输出")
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
	ctrl := core.NewController(e.sock)
	st := core.Inspect(e.pid, ctrl)
	out := map[string]any{
		"core":     st,
		"selected": s.Selected,
		"port":     s.Port,
		"revision": s.Revision,
		"sources":  len(s.Sources),
		"user":     s.Auth.Username,
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}
	fmt.Println(st.Message)
	if st.Version != "" {
		fmt.Printf("version: %s\n", st.Version)
	}
	if s.Selected != "" {
		if n, ok := s.Find(s.Selected); ok {
			fmt.Printf("selected: %s (%s)\n", n.Name, n.ID)
		}
	}
	fmt.Printf("port: %d  user: %s  revision: %d\n", s.Port, s.Auth.Username, s.Revision)
	return nil
}

func cmdCore(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法：proxyctl core lock | core verify [--core path]")
	}
	switch args[0] {
	case "lock":
		return cmdCoreLock()
	case "verify":
		return cmdCoreVerify(args[1:])
	default:
		return fmt.Errorf("用法：proxyctl core lock | core verify [--core path]")
	}
}

func cmdCoreLock() error {
	lockPath, err := core.FindLockPath()
	if err != nil {
		return err
	}
	lock, err := core.LoadLock(lockPath)
	if err != nil {
		return err
	}
	fmt.Printf("lock_file: %s\n", lockPath)
	fmt.Printf("name: %s\nversion: %s\nplatform: %s\nsha256: %s\nsource: %s\n",
		lock.Name, lock.Version, lock.Platform, lock.SHA256, lock.Source)
	if lock.Note != "" {
		fmt.Printf("note: %s\n", lock.Note)
	}
	return nil
}

func cmdCoreVerify(args []string) error {
	fs := flag.NewFlagSet("core verify", flag.ContinueOnError)
	corePath := fs.String("core", "", "mihomo 路径")
	if err := fs.Parse(args); err != nil {
		return err
	}
	e, err := openEnv()
	if err != nil {
		return err
	}
	resolved, err := core.ResolveCore(*corePath, paths.DefaultCore(e.dataRoot))
	if err != nil {
		return err
	}
	lockPath, err := core.FindLockPath()
	if err != nil {
		return err
	}
	lock, err := core.LoadLock(lockPath)
	if err != nil {
		return err
	}
	if err := core.VerifyResolved(resolved, lock); err != nil {
		return err
	}
	fmt.Printf("OK  %s  source=%s version=%s sha256=%s\n", resolved.Path, resolved.Source, lock.Version, lock.SHA256)
	return nil
}

func cmdProxyURL(args []string) error {
	e, err := openEnv()
	if err != nil {
		return err
	}
	s, err := loadStore(e)
	if err != nil {
		return err
	}
	fmt.Println(s.ProxyURLH())
	return nil
}

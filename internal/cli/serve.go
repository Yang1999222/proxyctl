package cli

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/Yang1999222/proxyctl/internal/api"
)

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	port := fs.Int("port", 8765, "本地 HTTP 端口（仅 127.0.0.1）")
	apiOnly := fs.Bool("api-only", false, "不挂载静态 UI")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := api.VerifyAndMigrateStartup(); err != nil {
		return err
	}
	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	srv := api.NewServer(addr)
	token, err := api.LoadOrCreateServeToken()
	if err != nil {
		return err
	}
	srv.EnableServeAuth(token)
	if api.AcceptanceBrowserCDPRequested() {
		if err := srv.EnableAcceptanceBrowserCDP(); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "warning: %s=1: isolated browsers expose a loopback CDP port (acceptance testing only)\n", api.AcceptanceBrowserCDPEnv)
	}
	srv.StartSubscriptionRefresh(context.Background())
	srv.StartExitSupervisor(context.Background())
	if !*apiOnly {
		srv.MountUI()
	}
	fmt.Fprintf(os.Stderr, "proxyctl 桌面服务：http://%s\n", addr)
	fmt.Fprintf(os.Stderr, "仅监听本机；API 前缀 /api（需 Bearer token 或 serve Cookie）\n")
	fmt.Fprintf(os.Stderr, "PROXYCTL_SERVE_TOKEN=%s\n", token)
	return srv.ListenAndServe()
}
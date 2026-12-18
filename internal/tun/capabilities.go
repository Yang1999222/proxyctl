// Package tun reports OS prerequisites for Mihomo TUN (P3.2).
package tun

import (
	"os"
	"runtime"
)

// Capabilities is a best-effort probe (no privilege escalation).
type Capabilities struct {
	OS          string `json:"os"`
	DevNetTun   bool   `json:"dev_net_tun"`
	LikelyReady bool   `json:"likely_ready"`
	Notes       string `json:"notes,omitempty"`
}

// Probe checks local TUN prerequisites.
func Probe() Capabilities {
	c := Capabilities{OS: runtime.GOOS}
	switch c.OS {
	case "linux":
		if _, err := os.Stat("/dev/net/tun"); err == nil {
			c.DevNetTun = true
		}
		c.LikelyReady = c.DevNetTun
		if !c.LikelyReady {
			c.Notes = "缺少 /dev/net/tun；需内核 TUN 模块与 CAP_NET_ADMIN 或 root 启动 mihomo"
		} else {
			c.Notes = "启动核心通常需 CAP_NET_ADMIN 或 root；mixed 端口仍可并行使用"
		}
	case "darwin":
		c.Notes = "macOS TUN 依赖 Mihomo 与系统权限；本仓库 P3.2 以 Linux 模板为主"
		c.LikelyReady = true
	default:
		c.Notes = "未在此平台验证 TUN 模板"
	}
	return c
}
// Package clientscan detects local AI clients without returning install paths,
// login emails, passwords, or tokens. Detection never authorizes per-account launch.
package clientscan

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/browserlaunch"
	"github.com/Yang1999222/proxyctl/internal/store"
)

const (
	ClientClaudeDesktop   = "claude_desktop"
	ClientClaudeCode      = "claude_code"
	ClientIsolatedBrowser = "isolated_browser"

	StatusPendingVerify = "pending_verify"
	StatusPendingAdapt  = "pending_adapt"
	StatusAvailable     = "available"
	StatusMissing       = "missing"

	CapDetected    = "detected"
	CapNotDetected = "not_detected"
	CapPending     = "pending"
	CapUnknown     = "unknown"
	CapAvailable   = "available"
	CapAdapting    = "adapting"
)

// Capability is a path-free check shown on the AI accounts page.
type Capability struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Value      string `json:"value"`
	ValueLabel string `json:"value_label"`
}

// Client is the public scan result for one local launch target.
type Client struct {
	ID             string       `json:"id"`
	Name           string       `json:"name"`
	Summary        string       `json:"summary"`
	Detected       bool         `json:"detected"`
	Status         string       `json:"status"`
	StatusLabel    string       `json:"status_label"`
	LaunchAllowed  bool         `json:"launch_allowed"`
	Reason         string       `json:"reason,omitempty"`
	Capabilities   []Capability `json:"capabilities,omitempty"`
	LinkedAccounts []string     `json:"linked_accounts,omitempty"`
}

// Scan looks for Claude Desktop, Claude Code, and an isolated Chromium browser.
// The returned views never include filesystem paths or login secrets.
func Scan() []Client {
	desktop := detectClaudeDesktop()
	code := detectClaudeCode()
	browsers := detectIsolatedBrowsers()
	return []Client{
		claudeDesktopClient(desktop),
		claudeCodeClient(code),
		isolatedBrowserClient(browsers),
	}
}

func claudeDesktopClient(detected bool) Client {
	c := Client{
		ID:            ClientClaudeDesktop,
		Name:          "Claude Desktop",
		Detected:      detected,
		LaunchAllowed: false,
		Reason:        "未确认独立代理和会话隔离前，无法按指定账号启动。可改用独立浏览器。",
		Capabilities: []Capability{
			programCap(detected),
			{ID: "independent_proxy", Label: "独立代理", Value: CapPending, ValueLabel: "待验证"},
			{ID: "session_isolation", Label: "登录会话隔离", Value: CapPending, ValueLabel: "待验证"},
			{ID: "multi_instance", Label: "多实例运行", Value: CapUnknown, ValueLabel: "未知"},
		},
	}
	if detected {
		c.Summary = "官方桌面应用 / 已检测到安装"
		c.Status = StatusPendingVerify
		c.StatusLabel = "待验证"
	} else {
		c.Summary = "官方桌面应用 / 未检测到安装"
		c.Status = StatusMissing
		c.StatusLabel = "未检测到"
	}
	return c
}

func claudeCodeClient(detected bool) Client {
	c := Client{
		ID:            ClientClaudeCode,
		Name:          "Claude Code",
		Detected:      detected,
		LaunchAllowed: false,
		Reason:        "命令行工具的环境变量与会话隔离待适配，拒绝按指定账号启动。可改用独立浏览器。",
		Capabilities: []Capability{
			programCap(detected),
			{ID: "independent_proxy", Label: "独立代理", Value: CapAdapting, ValueLabel: "待适配"},
			{ID: "session_isolation", Label: "登录会话隔离", Value: CapAdapting, ValueLabel: "待适配"},
			{ID: "multi_instance", Label: "多实例运行", Value: CapUnknown, ValueLabel: "未知"},
		},
	}
	if detected {
		c.Summary = "命令行工具 / 环境变量与会话隔离待适配"
		c.Status = StatusPendingAdapt
		c.StatusLabel = "待适配"
	} else {
		c.Summary = "命令行工具 / 未检测到安装"
		c.Status = StatusMissing
		c.StatusLabel = "未检测到"
	}
	return c
}

func isolatedBrowserClient(kinds []string) Client {
	detected := len(kinds) > 0
	summary := "Chrome 或 Edge / 独立数据目录、专属链路、出口预检"
	if !detected {
		summary = "Chrome 或 Edge / 未检测到可用浏览器"
	} else if len(kinds) == 1 {
		summary = browserKindLabel(kinds[0]) + " / 独立数据目录、专属链路、出口预检"
	}
	c := Client{
		ID:            ClientIsolatedBrowser,
		Name:          "独立浏览器",
		Summary:       summary,
		Detected:      detected,
		LaunchAllowed: detected,
		Capabilities: []Capability{
			programCap(detected),
			{ID: "independent_proxy", Label: "独立代理", Value: CapAvailable, ValueLabel: "可用"},
			{ID: "session_isolation", Label: "登录会话隔离", Value: CapAvailable, ValueLabel: "可用"},
			{ID: "multi_instance", Label: "多实例运行", Value: CapAvailable, ValueLabel: "可用"},
		},
	}
	if detected {
		c.Status = StatusAvailable
		c.StatusLabel = "可用"
	} else {
		c.Status = StatusMissing
		c.StatusLabel = "未检测到"
		c.LaunchAllowed = false
		c.Reason = "未检测到可用的独立浏览器"
	}
	return c
}

func programCap(detected bool) Capability {
	if detected {
		return Capability{ID: "program", Label: "程序路径", Value: CapDetected, ValueLabel: "已检测"}
	}
	return Capability{ID: "program", Label: "程序路径", Value: CapNotDetected, ValueLabel: "未检测"}
}

func browserKindLabel(kind string) string {
	switch kind {
	case store.BrowserKindChrome:
		return "Chrome"
	case store.BrowserKindEdge:
		return "Edge"
	default:
		return "Chrome 或 Edge"
	}
}

func detectIsolatedBrowsers() []string {
	found := browserlaunch.DetectBrowsers()
	seen := map[string]bool{}
	var kinds []string
	for _, b := range found {
		if b.Kind == "" || seen[b.Kind] {
			continue
		}
		seen[b.Kind] = true
		kinds = append(kinds, b.Kind)
	}
	return kinds
}

func detectClaudeDesktop() bool {
	if override := strings.TrimSpace(os.Getenv("PROXYCTL_CLAUDE_DESKTOP_PATH")); override != "" {
		return existsPath(override)
	}
	for _, p := range claudeDesktopCandidates() {
		if existsPath(p) {
			return true
		}
	}
	for _, name := range []string{"claude-desktop", "Claude"} {
		if lookPathExists(name) {
			return true
		}
	}
	return false
}

func detectClaudeCode() bool {
	if override := strings.TrimSpace(os.Getenv("PROXYCTL_CLAUDE_CODE_PATH")); override != "" {
		return existsPath(override)
	}
	for _, name := range []string{"claude", "claude.exe", "claude.cmd"} {
		if lookPathExists(name) {
			return true
		}
	}
	for _, p := range claudeCodeCandidates() {
		if existsPath(p) {
			return true
		}
	}
	return false
}

func lookPathExists(name string) bool {
	p, err := exec.LookPath(name)
	return err == nil && existsPath(p)
}

func existsPath(p string) bool {
	p = strings.TrimSpace(p)
	if p == "" {
		return false
	}
	info, err := os.Stat(p)
	if err != nil {
		return false
	}
	return info.Mode().IsRegular() || info.IsDir()
}

func joinHome(elem ...string) string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(append([]string{home}, elem...)...)
}

func joinEnv(env string, elem ...string) string {
	base := strings.TrimSpace(os.Getenv(env))
	if base == "" {
		return ""
	}
	return filepath.Join(append([]string{base}, elem...)...)
}

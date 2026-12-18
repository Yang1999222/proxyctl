// Package browserlaunch discovers local Chromium-based browsers, prepares
// hardened isolated user-data directories, runs an ephemeral loopback
// proxy-auth bridge with OS peer verification, and manages browser lifecycles.
package browserlaunch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
)

// BrowserBinary describes an installed Chromium-based browser binary.
type BrowserBinary struct {
	Kind string `json:"kind"` // "chrome" | "edge"
	Path string `json:"path"`
}

// DetectBrowsers returns detected local browser binaries (never nil).
func DetectBrowsers() []BrowserBinary {
	found := detectPlatformBrowsers()
	if found == nil {
		return []BrowserBinary{}
	}
	return found
}

// ResolveBrowser resolves the requested browser kind ("auto", "chrome", "edge")
// to a concrete local executable path.
func ResolveBrowser(kind string) (BrowserBinary, error) {
	norm := strings.ToLower(strings.TrimSpace(kind))
	if norm == "" {
		norm = store.BrowserKindAuto
	}
	switch norm {
	case store.BrowserKindAuto, store.BrowserKindChrome, store.BrowserKindEdge:
	default:
		return BrowserBinary{}, fmt.Errorf("不支持的浏览器类型：%q", kind)
	}

	if override := strings.TrimSpace(os.Getenv("PROXYCTL_BROWSER_PATH")); override != "" {
		if isExecutableFile(override) {
			return BrowserBinary{
				Kind: inferBrowserKind(override, norm),
				Path: override,
			}, nil
		}
		return BrowserBinary{}, fmt.Errorf("PROXYCTL_BROWSER_PATH 指向的文件不存在或不可执行：%s", override)
	}

	browsers := DetectBrowsers()
	if len(browsers) == 0 {
		return BrowserBinary{}, fmt.Errorf("未检测到可用的 Chrome 或 Edge 浏览器，请安装 Chrome/Edge 或设置 PROXYCTL_BROWSER_PATH")
	}
	if norm == store.BrowserKindAuto {
		for _, b := range browsers {
			if b.Kind == store.BrowserKindChrome {
				return b, nil
			}
		}
		return browsers[0], nil
	}
	for _, b := range browsers {
		if b.Kind == norm {
			return b, nil
		}
	}
	return BrowserBinary{}, fmt.Errorf("未检测到 %s 浏览器，请先安装或将环境浏览器设为 auto", norm)
}

func inferBrowserKind(binPath, fallback string) string {
	base := strings.ToLower(filepath.Base(binPath))
	if strings.Contains(base, "edge") || strings.Contains(base, "msedge") {
		return store.BrowserKindEdge
	}
	if strings.Contains(base, "chrome") || strings.Contains(base, "chromium") {
		return store.BrowserKindChrome
	}
	if fallback == store.BrowserKindEdge {
		return store.BrowserKindEdge
	}
	return store.BrowserKindChrome
}

func isExecutableFile(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return false
	}
	return true
}

func appendUniqueBrowser(list []BrowserBinary, seen map[string]bool, kind, binPath string) []BrowserBinary {
	cleaned := filepath.Clean(binPath)
	key := kind + "\x00" + strings.ToLower(cleaned)
	if seen[key] {
		return list
	}
	seen[key] = true
	return append(list, BrowserBinary{Kind: kind, Path: cleaned})
}

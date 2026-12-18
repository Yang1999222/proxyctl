//go:build !windows

package browserlaunch

import (
	"os"
	"os/exec"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func detectPlatformBrowsers() []BrowserBinary {
	var out []BrowserBinary
	seen := make(map[string]bool)

	if override := strings.TrimSpace(os.Getenv("PROXYCTL_BROWSER_PATH")); override != "" && isExecutableFile(override) {
		out = appendUniqueBrowser(out, seen, inferBrowserKind(override, store.BrowserKindChrome), override)
	}

	chromeNames := []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"}
	for _, name := range chromeNames {
		if p, err := exec.LookPath(name); err == nil && isExecutableFile(p) {
			out = appendUniqueBrowser(out, seen, store.BrowserKindChrome, p)
			break
		}
	}

	edgeNames := []string{"microsoft-edge", "microsoft-edge-stable"}
	for _, name := range edgeNames {
		if p, err := exec.LookPath(name); err == nil && isExecutableFile(p) {
			out = appendUniqueBrowser(out, seen, store.BrowserKindEdge, p)
			break
		}
	}

	return out
}

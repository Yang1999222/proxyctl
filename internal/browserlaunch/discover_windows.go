//go:build windows

package browserlaunch

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func detectPlatformBrowsers() []BrowserBinary {
	var out []BrowserBinary
	seen := make(map[string]bool)

	if override := strings.TrimSpace(os.Getenv("PROXYCTL_BROWSER_PATH")); override != "" && isExecutableFile(override) {
		out = appendUniqueBrowser(out, seen, inferBrowserKind(override, store.BrowserKindChrome), override)
	}

	pf := os.Getenv("ProgramFiles")
	pf86 := os.Getenv("ProgramFiles(x86)")
	localApp := os.Getenv("LocalAppData")

	chromeCandidates := []string{
		joinNonEmpty(pf, `Google\Chrome\Application\chrome.exe`),
		joinNonEmpty(pf86, `Google\Chrome\Application\chrome.exe`),
		joinNonEmpty(localApp, `Google\Chrome\Application\chrome.exe`),
	}
	for _, p := range chromeCandidates {
		if p != "" && isExecutableFile(p) {
			out = appendUniqueBrowser(out, seen, store.BrowserKindChrome, p)
			break
		}
	}

	edgeCandidates := []string{
		joinNonEmpty(pf86, `Microsoft\Edge\Application\msedge.exe`),
		joinNonEmpty(pf, `Microsoft\Edge\Application\msedge.exe`),
		joinNonEmpty(localApp, `Microsoft\Edge\Application\msedge.exe`),
	}
	for _, p := range edgeCandidates {
		if p != "" && isExecutableFile(p) {
			out = appendUniqueBrowser(out, seen, store.BrowserKindEdge, p)
			break
		}
	}

	return out
}

func joinNonEmpty(base, rel string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		return ""
	}
	return filepath.Join(base, rel)
}

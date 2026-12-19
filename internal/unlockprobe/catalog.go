package unlockprobe

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
)

// BuiltinKeys is the documented default catalog. All URLs are replaceable via
// diagnostics.unlock_probe_targets and the whole feature stays off until enabled.
var BuiltinKeys = []string{"netflix", "youtube", "disney"}

// builtinURLs are public HTTPS pages used as lightweight, overridable probes.
// They are not login APIs. CI must not request these hosts; tests inject fetch.
var builtinURLs = map[string]string{
	"netflix": "https://www.netflix.com/title/80018499",
	"youtube": "https://www.youtube.com/premium",
	"disney":  "https://www.disneyplus.com/",
}

const DefaultTarget = "netflix"

// Target is one resolved probe endpoint.
type Target struct {
	Key      string // request/response key (netflix or custom:id)
	StoreKey string // Node.meta.unlock key
	URL      string
}

// ResolveTargets maps requested keys (or the default subset) onto HTTPS URLs.
func ResolveTargets(requested []string, overrides []store.UnlockProbeTarget) ([]Target, error) {
	keys := requested
	if len(keys) == 0 {
		keys = []string{DefaultTarget}
	}
	if len(keys) > 8 {
		return nil, fmt.Errorf("targets 最多 8 个")
	}
	override := map[string]string{}
	for _, o := range overrides {
		override[strings.ToLower(strings.TrimSpace(o.Key))] = strings.TrimSpace(o.URL)
	}
	seen := map[string]bool{}
	out := make([]Target, 0, len(keys))
	for _, raw := range keys {
		key := strings.ToLower(strings.TrimSpace(raw))
		if key == "" {
			continue
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		storeKey := store.StoreUnlockKey(key)
		if storeKey == "" {
			return nil, fmt.Errorf("未知 target：%s", raw)
		}
		u := override[key]
		if u == "" {
			u = builtinURLs[key]
		}
		if u == "" {
			if strings.HasPrefix(key, "custom:") {
				return nil, fmt.Errorf("custom target %s 未配置 HTTPS url", key)
			}
			return nil, fmt.Errorf("未知 target：%s", raw)
		}
		parsed, err := url.Parse(u)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			return nil, fmt.Errorf("target %s 的 url 须为不含凭据的 HTTPS", key)
		}
		out = append(out, Target{Key: key, StoreKey: storeKey, URL: parsed.String()})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("targets 无效")
	}
	return out, nil
}

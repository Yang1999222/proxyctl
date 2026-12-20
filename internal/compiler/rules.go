package compiler

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

// BuildRules returns mihomo rule lines: residential routes, DIRECT whitelist, then MATCH exit.
// Direct-domain whitelist rules are emitted only when advanced is true.
func BuildRules(hasRoute, hasResidential, advanced bool, d store.Diagnostics) ([]string, error) {
	if _, err := store.NormalizeRuleMode(d.RuleMode); err != nil {
		return nil, err
	}
	if hasRoute && store.RuleModeIsGlobal(d.RuleMode) {
		rules := []string{"MATCH," + store.GroupName}
		if err := assertRulesSafe(rules); err != nil {
			return nil, err
		}
		return rules, nil
	}
	rules := make([]string, 0, 16)
	if advanced && hasRoute && hasResidential {
		routeDomains, err := store.ExpandRuleRouteDomains(d)
		if err != nil {
			return nil, err
		}
		for _, dom := range routeDomains {
			rules = append(rules, "DOMAIN-SUFFIX,"+dom+","+store.GroupResidential)
		}
	}
	if advanced {
		norm, err := store.NormalizeDirectDomains(d.DirectDomains)
		if err != nil {
			return nil, err
		}
		for _, dom := range norm {
			rules = append(rules, directDomainRule(dom))
		}
	}
	if hasRoute {
		rules = append(rules, "MATCH,"+store.GroupName)
	} else {
		rules = append(rules, "MATCH,REJECT")
	}
	if err := assertRulesSafe(rules); err != nil {
		return nil, err
	}
	return rules, nil
}

func directDomainRule(d string) string {
	if strings.HasPrefix(d, "*.") {
		return "DOMAIN-SUFFIX," + strings.TrimPrefix(d, "*.") + ",DIRECT"
	}
	return "DOMAIN-SUFFIX," + d + ",DIRECT"
}

func assertCompiledModeSafe(doc map[string]any) error {
	mode, _ := doc["mode"].(string)
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "rule", "global":
		return nil
	case "direct":
		return errors.New("禁止直连模式")
	default:
		return fmt.Errorf("非法 mode：%s", mode)
	}
}

func assertRulesSafe(rules []string) error {
	for _, line := range rules {
		if line == "MATCH,DIRECT" {
			return errors.New("禁止 MATCH,DIRECT")
		}
		if strings.HasSuffix(line, ",DIRECT") {
			if !strings.HasPrefix(line, "DOMAIN,") && !strings.HasPrefix(line, "DOMAIN-SUFFIX,") {
				return fmt.Errorf("非法 DIRECT 规则：%s", line)
			}
		}
	}
	return nil
}

// assertConfigNoDirectLeak ensures DIRECT appears only on whitelisted rule lines
// and every compiled listener satisfies loopback, authentication, port, and no-DIRECT invariants.
func assertConfigNoDirectLeak(doc map[string]any, rules []string) error {
	for _, key := range []string{"proxies", "proxy-groups", "listeners"} {
		if v, ok := doc[key]; ok {
			b, err := yamlMarshalSnippet(v)
			if err != nil {
				return err
			}
			if strings.Contains(string(b), "DIRECT") {
				return fmt.Errorf("%s 不得引用 DIRECT", key)
			}
		}
	}
	if v, ok := doc["listeners"]; ok {
		if err := assertListenersSafe(v); err != nil {
			return err
		}
	}
	allowed := map[string]bool{}
	for _, line := range rules {
		if strings.HasSuffix(line, ",DIRECT") {
			allowed[line] = true
		}
	}
	got, _ := doc["rules"].([]string)
	if got == nil {
		if ra, ok := doc["rules"].([]any); ok {
			for _, r := range ra {
				got = append(got, fmt.Sprint(r))
			}
		}
	}
	for _, line := range got {
		if strings.Contains(line, "DIRECT") && !allowed[line] {
			return fmt.Errorf("未授权的 DIRECT 规则：%s", line)
		}
	}
	return nil
}

func assertListenersSafe(raw any) error {
	if raw == nil {
		return nil
	}
	var items []map[string]any
	switch v := raw.(type) {
	case []map[string]any:
		items = v
	case []any:
		items = make([]map[string]any, 0, len(v))
		for i, elem := range v {
			m, ok := elem.(map[string]any)
			if !ok {
				return fmt.Errorf("listeners[%d] 格式无效", i)
			}
			items = append(items, m)
		}
	default:
		return fmt.Errorf("listeners 类型无效：%T", raw)
	}
	for i, l := range items {
		listen, _ := l["listen"].(string)
		if listen != "127.0.0.1" {
			return fmt.Errorf("listeners[%d] listen 必须为 127.0.0.1（当前 %q）", i, listen)
		}
		port, ok := listenerPortInt(l["port"])
		if !ok || port < store.MinProfilePort || port > store.MaxProfilePort {
			return fmt.Errorf("listeners[%d] port 必须在 %d..%d（当前 %v）", i, store.MinProfilePort, store.MaxProfilePort, l["port"])
		}
		proxy, _ := l["proxy"].(string)
		proxyTrim := strings.TrimSpace(proxy)
		if proxyTrim == "" || strings.EqualFold(proxyTrim, "DIRECT") {
			return fmt.Errorf("listeners[%d] proxy 非法：%q", i, proxy)
		}
		if err := assertListenerUsers(i, l["users"]); err != nil {
			return err
		}
	}
	return nil
}

func listenerPortInt(v any) (int, bool) {
	switch p := v.(type) {
	case int:
		return p, true
	case int64:
		return int(p), true
	case int32:
		return int(p), true
	case uint:
		return int(p), true
	case uint64:
		return int(p), true
	case uint32:
		return int(p), true
	default:
		return 0, false
	}
}

func assertListenerUsers(idx int, raw any) error {
	switch u := raw.(type) {
	case []map[string]string:
		if len(u) == 0 {
			return fmt.Errorf("listeners[%d] 缺少 users 认证", idx)
		}
		for j, cred := range u {
			if strings.TrimSpace(cred["username"]) == "" || strings.TrimSpace(cred["password"]) == "" {
				return fmt.Errorf("listeners[%d].users[%d] 凭据不能为空", idx, j)
			}
		}
		return nil
	case []map[string]any:
		if len(u) == 0 {
			return fmt.Errorf("listeners[%d] 缺少 users 认证", idx)
		}
		for j, cred := range u {
			user, _ := cred["username"].(string)
			pass, _ := cred["password"].(string)
			if strings.TrimSpace(user) == "" || strings.TrimSpace(pass) == "" {
				return fmt.Errorf("listeners[%d].users[%d] 凭据不能为空", idx, j)
			}
		}
		return nil
	case []any:
		if len(u) == 0 {
			return fmt.Errorf("listeners[%d] 缺少 users 认证", idx)
		}
		for j, elem := range u {
			switch cred := elem.(type) {
			case map[string]any:
				user, _ := cred["username"].(string)
				pass, _ := cred["password"].(string)
				if strings.TrimSpace(user) == "" || strings.TrimSpace(pass) == "" {
					return fmt.Errorf("listeners[%d].users[%d] 凭据不能为空", idx, j)
				}
			case map[string]string:
				if strings.TrimSpace(cred["username"]) == "" || strings.TrimSpace(cred["password"]) == "" {
					return fmt.Errorf("listeners[%d].users[%d] 凭据不能为空", idx, j)
				}
			default:
				return fmt.Errorf("listeners[%d].users[%d] 格式无效", idx, j)
			}
		}
		return nil
	default:
		return fmt.Errorf("listeners[%d] 缺少有效的 users 认证", idx)
	}
}

// assertAdvancedOffRuntime is the compile-time fail-closed check for advanced off:
// no TUN section, no DIRECT, and no residential proxies, groups, or rules.
func assertAdvancedOffRuntime(doc map[string]any, rules []string) error {
	if _, ok := doc["tun"]; ok {
		return errors.New("高级关闭时不得编译 TUN")
	}
	for _, line := range rules {
		if strings.Contains(line, "DIRECT") {
			return fmt.Errorf("高级关闭时不得编译 DIRECT：%s", line)
		}
		if strings.Contains(line, store.GroupResidential) {
			return fmt.Errorf("高级关闭时不得编译住宅规则：%s", line)
		}
	}
	for _, key := range []string{"proxies", "proxy-groups", "rules"} {
		v, ok := doc[key]
		if !ok {
			continue
		}
		b, err := yamlMarshalSnippet(v)
		if err != nil {
			return err
		}
		text := string(b)
		if strings.Contains(text, "DIRECT") {
			return fmt.Errorf("高级关闭时 %s 不得包含 DIRECT", key)
		}
		if strings.Contains(text, "res:slot") || strings.Contains(text, store.GroupResidential) {
			return fmt.Errorf("高级关闭时 %s 不得包含住宅槽", key)
		}
	}
	return nil
}

func yamlMarshalSnippet(v any) ([]byte, error) {
	return yaml.Marshal(v)
}

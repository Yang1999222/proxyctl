package compiler

import (
	"errors"
	"fmt"
	"net"
	"strings"

	"gopkg.in/yaml.v3"
)

// VerifyRuntimeRedlines is the fail-closed product check on a runtime YAML
// document. Compile already emits a safe config; this independent scan rejects
// hand-edited or otherwise corrupted documents before they can be written,
// started, or hot-reloaded.
func VerifyRuntimeRedlines(yamlBytes []byte) error {
	if len(strings.TrimSpace(string(yamlBytes))) == 0 {
		return errors.New("运行时配置为空")
	}
	var doc map[string]any
	if err := yaml.Unmarshal(yamlBytes, &doc); err != nil {
		return fmt.Errorf("运行时配置无法解析：%w", err)
	}
	if doc == nil {
		return errors.New("运行时配置为空")
	}
	if err := assertBindLoopback(doc); err != nil {
		return err
	}
	if err := assertAllowLANFalse(doc); err != nil {
		return err
	}
	if err := assertForcedAuth(doc); err != nil {
		return err
	}
	if err := assertSkipAuthEmpty(doc); err != nil {
		return err
	}
	if err := assertNoExternalControllerTCP(doc); err != nil {
		return err
	}
	if err := assertNoExternalUI(doc); err != nil {
		return err
	}
	if err := assertCompiledModeSafe(doc); err != nil {
		return err
	}
	rules, err := runtimeRules(doc)
	if err != nil {
		return err
	}
	if err := assertRulesSafe(rules); err != nil {
		return err
	}
	if err := assertMatchFailClosed(rules); err != nil {
		return err
	}
	if err := assertConfigNoDirectLeak(doc, rules); err != nil {
		return err
	}
	if err := assertDNSListenLoopback(doc["dns"]); err != nil {
		return err
	}
	if raw, ok := doc["listeners"]; ok {
		if err := assertListenersSafe(raw); err != nil {
			return err
		}
	}
	return nil
}

func assertBindLoopback(doc map[string]any) error {
	bind, _ := doc["bind-address"].(string)
	if strings.TrimSpace(bind) != "127.0.0.1" {
		return fmt.Errorf("bind-address 必须为 127.0.0.1（当前 %q）", bind)
	}
	for _, key := range []string{"mixed-port", "port", "socks-port", "redir-port", "tproxy-port"} {
		if v, ok := doc[key]; ok && v != nil && fmt.Sprint(v) != "0" {
			// Ports inherit bind-address; a non-loopback bind is already rejected.
			_ = v
		}
	}
	return nil
}

func assertAllowLANFalse(doc map[string]any) error {
	v, ok := doc["allow-lan"]
	if !ok {
		return errors.New("allow-lan 必须为 false")
	}
	switch b := v.(type) {
	case bool:
		if b {
			return errors.New("allow-lan 必须为 false")
		}
		return nil
	default:
		return fmt.Errorf("allow-lan 必须为 false（当前 %v）", v)
	}
}

func assertForcedAuth(doc map[string]any) error {
	raw, ok := doc["authentication"]
	if !ok || raw == nil {
		return errors.New("必须设置 authentication")
	}
	items, err := stringList(raw)
	if err != nil {
		return fmt.Errorf("authentication 格式无效：%w", err)
	}
	if len(items) == 0 {
		return errors.New("必须设置 authentication")
	}
	for i, item := range items {
		user, pass, ok := strings.Cut(item, ":")
		if !ok || strings.TrimSpace(user) == "" || pass == "" {
			return fmt.Errorf("authentication[%d] 凭据无效", i)
		}
	}
	return nil
}

func assertSkipAuthEmpty(doc map[string]any) error {
	raw, ok := doc["skip-auth-prefixes"]
	if !ok || raw == nil {
		return errors.New("skip-auth-prefixes 必须为空")
	}
	items, err := anyList(raw)
	if err != nil {
		return fmt.Errorf("skip-auth-prefixes 格式无效：%w", err)
	}
	if len(items) != 0 {
		return errors.New("skip-auth-prefixes 必须为空")
	}
	return nil
}

func assertNoExternalControllerTCP(doc map[string]any) error {
	if raw, ok := doc["external-controller"]; ok && raw != nil {
		s := strings.TrimSpace(fmt.Sprint(raw))
		if s != "" {
			return fmt.Errorf("禁止 TCP external-controller（当前 %q）", s)
		}
	}
	unix := strings.TrimSpace(fmt.Sprint(nilToEmpty(doc["external-controller-unix"])))
	pipe := strings.TrimSpace(fmt.Sprint(nilToEmpty(doc["external-controller-pipe"])))
	if unix == "" && pipe == "" {
		return errors.New("控制面必须使用 Unix socket 或 named pipe")
	}
	if unix != "" && looksLikeTCPController(unix) {
		return fmt.Errorf("禁止 TCP external-controller-unix（当前 %q）", unix)
	}
	return nil
}

func looksLikeTCPController(s string) bool {
	if strings.Contains(s, ":") {
		host, _, err := net.SplitHostPort(s)
		if err == nil && host != "" {
			return true
		}
		if strings.Count(s, ":") == 1 {
			return true
		}
	}
	return false
}

func assertNoExternalUI(doc map[string]any) error {
	if raw, ok := doc["external-ui"]; ok && raw != nil {
		s := strings.TrimSpace(fmt.Sprint(raw))
		if s != "" {
			return fmt.Errorf("禁止 external-ui（当前 %q）", s)
		}
	}
	for _, key := range []string{"external-ui-url", "external-ui-name"} {
		if raw, ok := doc[key]; ok && raw != nil && strings.TrimSpace(fmt.Sprint(raw)) != "" {
			return fmt.Errorf("禁止 %s", key)
		}
	}
	return nil
}

func runtimeRules(doc map[string]any) ([]string, error) {
	raw, ok := doc["rules"]
	if !ok || raw == nil {
		return nil, errors.New("运行时配置缺少 rules")
	}
	switch v := raw.(type) {
	case []string:
		return append([]string(nil), v...), nil
	case []any:
		out := make([]string, 0, len(v))
		for i, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("rules[%d] 格式无效", i)
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("rules 类型无效：%T", raw)
	}
}

func assertMatchFailClosed(rules []string) error {
	if len(rules) == 0 {
		return errors.New("运行时配置缺少 MATCH 规则")
	}
	last := strings.TrimSpace(rules[len(rules)-1])
	if last == "MATCH,DIRECT" {
		return errors.New("禁止 MATCH,DIRECT")
	}
	if !strings.HasPrefix(last, "MATCH,") {
		return fmt.Errorf("最后一条规则必须是 MATCH（当前 %q）", last)
	}
	target := strings.TrimPrefix(last, "MATCH,")
	if target == "" || strings.EqualFold(target, "DIRECT") {
		return errors.New("MATCH 不得回退 DIRECT")
	}
	return nil
}

func stringList(raw any) ([]string, error) {
	switch v := raw.(type) {
	case []string:
		return append([]string(nil), v...), nil
	case []any:
		out := make([]string, 0, len(v))
		for i, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("[%d] 不是字符串", i)
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("类型无效：%T", raw)
	}
}

func anyList(raw any) ([]any, error) {
	switch v := raw.(type) {
	case []any:
		return v, nil
	case []string:
		out := make([]any, len(v))
		for i, s := range v {
			out[i] = s
		}
		return out, nil
	default:
		return nil, fmt.Errorf("类型无效：%T", raw)
	}
}

func nilToEmpty(v any) any {
	if v == nil {
		return ""
	}
	return v
}

package browserlaunch

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/fssec"
	"github.com/Yang1999222/proxyctl/internal/store"
)

// PrepareBrowserDir protects the profile root and browser user-data root directory
// (inheritable Protected DACL on Windows, 0700 on Unix) without stripping Chromium's own
// sandbox ACEs inside subdirectories such as Default\Network, and merges WebRTC
// non-proxied UDP hardening into Default/Preferences.
func PrepareBrowserDir(browserDir string, fingerprint store.FingerprintSpec) error {
	cleanDir := filepath.Clean(strings.TrimSpace(browserDir))
	if cleanDir == "" || cleanDir == "." {
		return errors.New("browserDir 不能为空")
	}

	parentDir := filepath.Dir(cleanDir)
	if store.ValidProfileID(filepath.Base(parentDir)) {
		if err := fssec.EnsurePrivateDir(parentDir); err != nil {
			return fmt.Errorf("保护浏览器配置目录失败：%w", err)
		}
	}
	if err := fssec.EnsurePrivateDir(cleanDir); err != nil {
		return fmt.Errorf("创建浏览器目录失败：%w", err)
	}
	defaultDir := filepath.Join(cleanDir, "Default")
	if err := fssec.RejectReparsePoint(defaultDir); err != nil {
		return fmt.Errorf("浏览器 Default 目录安全校验失败：%w", err)
	}
	if err := os.MkdirAll(defaultDir, 0o700); err != nil {
		return fmt.Errorf("创建浏览器 Default 目录失败：%w", err)
	}
	if err := fssec.RejectReparsePoint(defaultDir); err != nil {
		return fmt.Errorf("浏览器 Default 目录安全校验失败：%w", err)
	}

	prefsPath := filepath.Join(defaultDir, "Preferences")
	if err := fssec.RejectReparsePoint(prefsPath); err != nil {
		return fmt.Errorf("浏览器 Preferences 路径安全校验失败：%w", err)
	}
	prefs := make(map[string]any)
	if raw, err := os.ReadFile(prefsPath); err == nil {
		if len(strings.TrimSpace(string(raw))) > 0 {
			var existing map[string]any
			if uerr := json.Unmarshal(raw, &existing); uerr == nil && existing != nil {
				prefs = existing
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("读取浏览器 Preferences 失败：%w", err)
	}

	var webrtc map[string]any
	if cur, ok := prefs["webrtc"].(map[string]any); ok && cur != nil {
		webrtc = cur
	} else {
		webrtc = make(map[string]any)
	}
	webrtc["ip_handling_policy"] = "disable_non_proxied_udp"
	webrtc["multiple_routes_enabled"] = false
	webrtc["nonproxied_udp_enabled"] = false
	prefs["webrtc"] = webrtc
	applyAcceptLanguagesPrefs(prefs, fingerprint)

	data, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return fmt.Errorf("编码浏览器 Preferences 失败：%w", err)
	}
	if err := writeInheritedFileAtomic(defaultDir, prefsPath, data); err != nil {
		return fmt.Errorf("写入浏览器 Preferences 失败：%w", err)
	}

	const aclRepairHint = "请以当前用户身份检查并修复该路径权限，移除 Everyone/Users 或 S-1-15-2-* 等异常主体，或移除异常重解析点/非预期文件后重试"
	if store.ValidProfileID(filepath.Base(parentDir)) {
		if err := fssec.VerifyPrivateACL(parentDir); err != nil {
			return fmt.Errorf("浏览器配置父目录 ACL 校验失败：%w；%s", err, aclRepairHint)
		}
	}
	if err := fssec.VerifyPrivateACL(cleanDir); err != nil {
		return fmt.Errorf("浏览器数据根目录 ACL 校验失败：%w；%s", err, aclRepairHint)
	}
	if err := fssec.VerifyBrowserChildACL(defaultDir); err != nil {
		return fmt.Errorf("浏览器 Default 目录 ACL 校验失败：%w；%s", err, aclRepairHint)
	}
	if err := fssec.VerifyBrowserChildACL(prefsPath); err != nil {
		return fmt.Errorf("浏览器 Preferences ACL 校验失败：%w；%s", err, aclRepairHint)
	}
	return nil
}

// writeInheritedFileAtomic writes prefs inside defaultDir so on Windows it inherits
// the protected DACL from the browser root without calling EnsurePrivateDir on Default.
func writeInheritedFileAtomic(dir, path string, data []byte) error {
	tmp, err := os.CreateTemp(dir, ".prefs-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func applyAcceptLanguagesPrefs(prefs map[string]any, fingerprint store.FingerprintSpec) {
	fp := fingerprint
	if err := store.NormalizeFingerprint(&fp); err != nil {
		fp.Lang = store.DefaultProfileLang
	}
	var intl map[string]any
	if cur, ok := prefs["intl"].(map[string]any); ok && cur != nil {
		intl = cur
	} else {
		intl = make(map[string]any)
	}
	intl["accept_languages"] = fp.Lang
	prefs["intl"] = intl
}

// BuildLaunchArgs constructs Chromium/Edge CLI arguments for an isolated profile.
// Security invariant: proxy credentials are NEVER placed in argv; traffic goes
// through the ephemeral loopback bridge at bridgeAddr.
func BuildLaunchArgs(profile store.BrowserProfile, browserDir, bridgeAddr string) []string {
	fp := profile.Fingerprint
	if err := store.NormalizeFingerprint(&fp); err != nil {
		fp = store.FingerprintSpec{
			Lang:         store.DefaultProfileLang,
			WindowWidth:  store.DefaultWindowWidth,
			WindowHeight: store.DefaultWindowHeight,
		}
	}

	acceptLang := fp.Lang

	args := []string{
		"--user-data-dir=" + filepath.Clean(browserDir),
		"--proxy-server=http://" + strings.TrimSpace(bridgeAddr),
		"--proxy-bypass-list=<-loopback>",
		"--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1",
		"--disable-quic",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-sync",
		"--webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--force-webrtc-ip-handling-policy",
		"--lang=" + fp.Lang,
		"--accept-lang=" + acceptLang,
		fmt.Sprintf("--window-size=%d,%d", fp.WindowWidth, fp.WindowHeight),
	}
	if fp.UserAgent != "" {
		args = append(args, "--user-agent="+fp.UserAgent)
	}
	return args
}

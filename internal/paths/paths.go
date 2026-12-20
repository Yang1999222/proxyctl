// Package paths resolves XDG-aligned on-disk layout for proxyctl.
package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/fssec"
)

const AppName = "proxyctl"

const credentialACLRepairHint = "请以当前用户身份检查并修复该路径权限，或移除异常重解析点/非预期文件后重试"

// ConfigRoot is ~/.config/proxyctl (or %APPDATA%/proxyctl on Windows).
// Override with PROXYCTL_HOME.
func ConfigRoot() (string, error) { return guardTestRoot(configRoot()) }

// StateRoot is ~/.local/state/proxyctl. Override with PROXYCTL_STATE.
func StateRoot() (string, error) { return guardTestRoot(stateRoot()) }

// DataRoot is ~/.local/share/proxyctl (core binary home). Override with PROXYCTL_DATA.
func DataRoot() (string, error) { return guardTestRoot(dataRoot()) }

// guardTestRoot panics, inside a `go test` binary only, on any root outside os.TempDir
// so a test can never read or write the user's real proxyctl directories. Callers that
// swallow resolver errors would hide a plain error, hence the panic.
func guardTestRoot(root string, err error) (string, error) {
	if err != nil || !testing.Testing() {
		return root, err
	}
	if !underDir(os.TempDir(), root) {
		panic(fmt.Sprintf("test binary refused non-temp proxyctl root %q; use internal/testsandbox", root))
	}
	return root, nil
}

func underDir(base, p string) bool {
	base, p = filepath.Clean(base), filepath.Clean(p)
	if runtime.GOOS == "windows" {
		base, p = strings.ToLower(base), strings.ToLower(p)
	}
	rel, err := filepath.Rel(base, p)
	if err != nil || rel == "." || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func configRoot() (string, error) {
	if override := os.Getenv("PROXYCTL_HOME"); override != "" {
		return filepath.Clean(override), nil
	}
	if runtime.GOOS == "windows" {
		base := os.Getenv("APPDATA")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(base, AppName), nil
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, AppName), nil
}

func stateRoot() (string, error) {
	if override := os.Getenv("PROXYCTL_STATE"); override != "" {
		return filepath.Clean(override), nil
	}
	if runtime.GOOS == "windows" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(base, AppName), nil
	}
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, AppName), nil
}

func dataRoot() (string, error) {
	if override := os.Getenv("PROXYCTL_DATA"); override != "" {
		return filepath.Clean(override), nil
	}
	if runtime.GOOS == "windows" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(base, AppName, "data"), nil
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, AppName), nil
}

func ProxyDir(configRoot string) string  { return filepath.Join(configRoot, "proxy") }
func StorePath(configRoot string) string { return filepath.Join(ProxyDir(configRoot), "sources.json") }
func LockPath(configRoot string) string  { return filepath.Join(ProxyDir(configRoot), "store.lock") }

func RuntimeDir(stateRoot string) string { return filepath.Join(stateRoot, "runtime") }
func ConfigYAML(stateRoot string) string { return filepath.Join(RuntimeDir(stateRoot), "config.yaml") }
func AppliedRoute(stateRoot string) string {
	return filepath.Join(RuntimeDir(stateRoot), "applied-route.json")
}
func ConfigBackup(stateRoot string) string {
	return filepath.Join(RuntimeDir(stateRoot), "config.yaml.bak")
}
func ControllerSock(stateRoot string) string {
	return filepath.Join(RuntimeDir(stateRoot), "mihomo.sock")
}

// DefaultControllerPipe is the Mihomo external-controller-pipe on Windows.
const DefaultControllerPipe = `\\.\pipe\proxyctl-mihomo`

// ControllerEndpoint returns the Mihomo control transport for this OS.
func ControllerEndpoint(stateRoot string) string {
	if runtime.GOOS == "windows" {
		if p := os.Getenv("PROXYCTL_CONTROLLER_PIPE"); p != "" && !(testing.Testing() && p == DefaultControllerPipe) {
			return p
		}
		if testing.Testing() {
			panic("test binary refused the real proxyctl control pipe; use internal/testsandbox")
		}
		return DefaultControllerPipe
	}
	return ControllerSock(stateRoot)
}
func PidPath(stateRoot string) string { return filepath.Join(RuntimeDir(stateRoot), "core.pid") }
func LogPath(stateRoot string) string { return filepath.Join(RuntimeDir(stateRoot), "core.log") }

func ProfilesDir(stateRoot string) string { return filepath.Join(stateRoot, "profiles") }
func ProfileDir(stateRoot, profileID string) string {
	return filepath.Join(ProfilesDir(stateRoot), profileID)
}
func ProfileBrowserDir(stateRoot, profileID string) string {
	return filepath.Join(ProfileDir(stateRoot, profileID), "browser")
}

// ProfileCircuitBreakPath is the per-profile sidecar for CircuitBreakState (P8.1c).
func ProfileCircuitBreakPath(stateRoot, profileID string) string {
	return filepath.Join(ProfileDir(stateRoot, profileID), "circuit-break.json")
}

// ExitIPSaltPath is the store-wide HMAC salt for egress IP history (P8.1d); never exposed via API.
func ExitIPSaltPath(stateRoot string) string {
	return filepath.Join(stateRoot, "exit-ip.salt")
}

// ProfileExitHistoryPath is the rolling 48h salted egress history for a profile.
func ProfileExitHistoryPath(stateRoot, profileID string) string {
	return filepath.Join(ProfileDir(stateRoot, profileID), "exit-history.json")
}

// ProfilePreResetExitsPath snapshots egress hashes before browser-dir reset.
func ProfilePreResetExitsPath(stateRoot, profileID string) string {
	return filepath.Join(ProfileDir(stateRoot, profileID), "pre-reset-exits.json")
}

// AIRunRecordsPath stores redacted local AI-account preflight / block / start events.
func AIRunRecordsPath(stateRoot string) string {
	return filepath.Join(stateRoot, "ai-run-records.json")
}

func BinDir(dataRoot string) string { return filepath.Join(dataRoot, "bin") }
func DefaultCore(dataRoot string) string {
	name := "mihomo"
	if runtime.GOOS == "windows" {
		name = "mihomo.exe"
	}
	return filepath.Join(BinDir(dataRoot), name)
}

// EnsureDirs creates config/state trees with private permissions
// (Protected DACL on Windows, 0700 on Unix).
func EnsureDirs(configRoot, stateRoot string) error {
	var dirs []string
	if configRoot != "" {
		dirs = append(dirs, configRoot, ProxyDir(configRoot))
	}
	if stateRoot != "" {
		dirs = append(dirs, stateRoot, RuntimeDir(stateRoot), ProfilesDir(stateRoot))
	}
	for _, d := range dirs {
		if err := fssec.EnsurePrivateDir(d); err != nil {
			return err
		}
	}
	return nil
}

// MigratePrivateRoots tightens and verifies credential-bearing roots under configRoot and stateRoot.
func MigratePrivateRoots(configRoot, stateRoot string) error {
	return MigrateAndVerifyStartup(configRoot, stateRoot, nil)
}

// MigrateAndVerifyStartup checks root ACLs first (walking subtrees only when a root is non-compliant),
// tightens credential files, refuses startup if any credential dir/file fails verification or is a
// reparse point, and protects browser profile roots without descending into Chromium subdirectories.
func MigrateAndVerifyStartup(configRoot, stateRoot string, warnf func(string, ...any)) error {
	if configRoot != "" {
		proxyDir := ProxyDir(configRoot)
		for _, target := range []string{configRoot, proxyDir} {
			if err := fssec.RejectReparsePoint(target); err != nil {
				return fmt.Errorf("配置目录存在不安全重解析点，拒绝启动 (%s): %w；%s", target, err, credentialACLRepairHint)
			}
		}
		if err := ensureExistingPrivateDir(configRoot); err != nil {
			return fmt.Errorf("配置根目录权限校验失败，拒绝启动 (%s): %w；%s", configRoot, err, credentialACLRepairHint)
		}
		if _, err := fssec.MigrateDirIfNeeded(proxyDir); err != nil {
			return fmt.Errorf("凭据目录权限迁移失败，拒绝启动 (%s): %w；%s", proxyDir, err, credentialACLRepairHint)
		}
		if err := verifyCredentialDir(proxyDir); err != nil {
			return err
		}
		for _, credFile := range []string{StorePath(configRoot), LockPath(configRoot)} {
			if err := tightenAndVerifyCredentialFile(credFile); err != nil {
				return err
			}
		}
	}

	if stateRoot != "" {
		runtimeDir := RuntimeDir(stateRoot)
		profilesDir := ProfilesDir(stateRoot)
		for _, target := range []string{stateRoot, runtimeDir, profilesDir} {
			if err := fssec.RejectReparsePoint(target); err != nil {
				return fmt.Errorf("状态目录存在不安全重解析点，拒绝启动 (%s): %w；%s", target, err, credentialACLRepairHint)
			}
		}
		if err := ensureExistingPrivateDir(stateRoot); err != nil {
			return fmt.Errorf("状态根目录权限校验失败，拒绝启动 (%s): %w；%s", stateRoot, err, credentialACLRepairHint)
		}
		if _, err := fssec.MigrateDirIfNeeded(runtimeDir); err != nil {
			return fmt.Errorf("运行时目录权限迁移失败，拒绝启动 (%s): %w；%s", runtimeDir, err, credentialACLRepairHint)
		}
		if err := verifyCredentialDir(runtimeDir); err != nil {
			return err
		}
		credFiles := []string{
			ConfigYAML(stateRoot),
			ConfigBackup(stateRoot),
			filepath.Join(runtimeDir, "serve.token"),
			DesktopSessionPath(stateRoot),
			PidPath(stateRoot),
		}
		for _, credFile := range credFiles {
			if err := tightenAndVerifyCredentialFile(credFile); err != nil {
				return err
			}
		}
		if err := migrateProfileRootsOnly(profilesDir, warnf); err != nil {
			return err
		}
	}
	return nil
}

func verifyCredentialDir(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("读取凭据目录失败 (%s): %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("凭据路径不是目录，拒绝启动 (%s)", dir)
	}
	if err := fssec.VerifyPrivateACL(dir); err != nil {
		return fmt.Errorf("凭据目录权限校验失败，拒绝启动 (%s): %w；%s", dir, err, credentialACLRepairHint)
	}
	return nil
}

func tightenAndVerifyCredentialFile(path string) error {
	if err := fssec.RejectReparsePoint(path); err != nil {
		return fmt.Errorf("凭据文件存在不安全重解析点，拒绝启动 (%s): %w；%s", path, err, credentialACLRepairHint)
	}
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("读取凭据文件失败 (%s): %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("凭据路径不是普通文件，拒绝启动 (%s)", path)
	}
	if err := fssec.VerifyPrivateACL(path); err != nil {
		if fixErr := fssec.EnsurePrivateFile(path); fixErr != nil {
			return fmt.Errorf("修复凭据文件权限失败，拒绝启动 (%s): %w；%s", path, fixErr, credentialACLRepairHint)
		}
		if vErr := fssec.VerifyPrivateACL(path); vErr != nil {
			return fmt.Errorf("凭据文件权限校验失败，拒绝启动 (%s): %w；%s", path, vErr, credentialACLRepairHint)
		}
	}
	return nil
}

func ensureExistingPrivateDir(dir string) error {
	if err := fssec.RejectReparsePoint(dir); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("预期目录但实际不是目录: %s", dir)
	}
	if err := fssec.VerifyPrivateACL(dir); err != nil {
		if fixErr := fssec.EnsurePrivateDir(dir); fixErr != nil {
			return fixErr
		}
		return fssec.VerifyPrivateACL(dir)
	}
	return nil
}

// migrateProfileRootsOnly protects profiles/ and each profiles/<id> and profiles/<id>/browser
// root directory without descending into Chromium user-data subdirectories (preserving S-1-15-* ACEs).
func migrateProfileRootsOnly(profilesDir string, warnf func(string, ...any)) error {
	warn := func(format string, args ...any) {
		if warnf != nil {
			warnf(format, args...)
		}
	}
	if err := fssec.RejectReparsePoint(profilesDir); err != nil {
		return fmt.Errorf("浏览器配置根目录存在不安全重解析点 (%s): %w", profilesDir, err)
	}
	if _, err := os.Lstat(profilesDir); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		warn("读取浏览器配置根目录失败 (%s): %v", profilesDir, err)
		return nil
	}
	if err := ensureExistingPrivateDir(profilesDir); err != nil {
		warn("加固浏览器配置根目录失败 (%s): %v", profilesDir, err)
	}
	entries, err := os.ReadDir(profilesDir)
	if err != nil {
		warn("枚举浏览器配置目录失败 (%s): %v", profilesDir, err)
		return nil
	}
	for _, entry := range entries {
		profDir := filepath.Join(profilesDir, entry.Name())
		if err := fssec.RejectReparsePoint(profDir); err != nil {
			return fmt.Errorf("浏览器配置目录存在不安全重解析点 (%s): %w", profDir, err)
		}
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "prof_") {
			continue
		}
		if err := ensureExistingPrivateDir(profDir); err != nil {
			warn("加固浏览器环境目录失败 (%s): %v", profDir, err)
		}
		browserRoot := filepath.Join(profDir, "browser")
		if err := fssec.RejectReparsePoint(browserRoot); err != nil {
			return fmt.Errorf("浏览器数据根目录存在不安全重解析点 (%s): %w", browserRoot, err)
		}
		if err := ensureExistingPrivateDir(browserRoot); err != nil {
			warn("加固浏览器数据根目录失败 (%s): %v", browserRoot, err)
		}
	}
	return nil
}

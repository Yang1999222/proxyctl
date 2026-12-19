// Package winshortcut manages the current-user Start Menu shortcut for the
// running desktop executable. It never requires elevation and never overwrites
// a shortcut that points at a different path.
package winshortcut

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	groupName = "proxyctl"
	linkName  = "proxyctl.lnk"
)

// Status is safe to return from the desktop API: booleans only, no local paths.
type Status struct {
	Windows  bool `json:"windows"`
	Present  bool `json:"present"`
	Owned    bool `json:"owned"`
	Conflict bool `json:"conflict"`
}

var (
	ErrUnsupported = errors.New("仅 Windows 桌面可管理开始菜单快捷方式")
	ErrConflict    = errors.New("开始菜单中已有指向其他路径的 proxyctl 快捷方式，未覆盖")
	ErrNotOwned    = errors.New("开始菜单快捷方式不属于当前程序，未删除")
)

// programsDirOverride is set only from tests.
var programsDirOverride string

func currentExe() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return "", err
	}
	return canonPath(exe), nil
}

func canonPath(p string) string {
	p = filepath.Clean(p)
	if long := expandLongPath(p); long != "" {
		p = long
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil && resolved != "" {
		p = filepath.Clean(resolved)
		if long := expandLongPath(p); long != "" {
			p = long
		}
	}
	return p
}

func samePath(a, b string) bool {
	return strings.EqualFold(canonPath(a), canonPath(b))
}

func underDir(base, p string) bool {
	base, p = filepath.Clean(base), filepath.Clean(p)
	rel, err := filepath.Rel(base, p)
	if err != nil || rel == "." || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func programsDir() (string, error) {
	if programsDirOverride != "" {
		return programsDirOverride, nil
	}
	if testing.Testing() {
		base := os.Getenv("APPDATA")
		if base == "" {
			return "", errors.New("测试环境未设置 APPDATA，拒绝写入真实开始菜单")
		}
		dir := filepath.Join(base, "Microsoft", "Windows", "Start Menu", "Programs")
		if !underDir(os.TempDir(), dir) && filepath.Clean(dir) != filepath.Clean(os.TempDir()) {
			panic("test binary refused real Start Menu path; sandbox APPDATA or set programsDirOverride")
		}
		return dir, nil
	}
	return userProgramsDir()
}

func linkPath() (string, error) {
	dir, err := programsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, groupName, linkName), nil
}

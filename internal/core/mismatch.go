package core

import (
	"errors"
	"fmt"
	"strings"
)

// MismatchError explains a core that failed core.lock verification: where it
// was found, which version is pinned and where the pinned core belongs.
type MismatchError struct {
	Core ResolvedCore
	Lock Lock
	// InstallCore is the bundled Windows core path ("" on other platforms).
	InstallCore string
	Err         error
}

func (e *MismatchError) Unwrap() error { return e.Err }

func (e *MismatchError) Error() string {
	var b strings.Builder
	b.WriteString(e.Err.Error())
	fmt.Fprintf(&b, "\n  发现位置：%s → %s", describeSource(e.Core.Source), e.Core.Path)
	fmt.Fprintf(&b, "\n  锁定版本：%s（%s）", e.Lock.Version, e.Lock.Platform)
	b.WriteString("\n  正确安装位置：")
	if e.InstallCore != "" {
		fmt.Fprintf(&b, "\n    - %s（安装目录，安装向导下载核心时写入）", e.InstallCore)
	}
	if e.Core.DataBin != "" {
		fmt.Fprintf(&b, "\n    - %s（用户数据目录）", e.Core.DataBin)
	}
	b.WriteString("\n  修复：")
	switch e.Core.Source {
	case SourceEnv:
		b.WriteString("修正或清除环境变量 PROXYCTL_CORE；")
	case SourceExplicit:
		b.WriteString("改用与 core.lock 一致的 --core 文件；")
	case SourcePATH:
		b.WriteString("PATH 中的 mihomo 不由 proxyctl 管理，proxyctl 不会替换它；")
	}
	if e.InstallCore != "" {
		b.WriteString("重新运行安装向导并勾选下载核心，或")
	}
	fmt.Fprintf(&b, "把官方 %s 二进制放到上述位置，再运行 proxyctl core verify（见 docs/CORE-LOCK.md 排障）", e.Lock.Version)
	b.WriteString("\n  已拒绝启动该核心。")
	return b.String()
}

func describeSource(s CoreSource) string {
	switch s {
	case SourceExplicit:
		return "--core 参数"
	case SourceEnv:
		return "环境变量 PROXYCTL_CORE"
	case SourceInstallDir:
		return "安装目录"
	case SourceDataDir:
		return "用户数据目录"
	case SourcePATH:
		return "PATH"
	default:
		return string(s)
	}
}

func explainMismatch(r ResolvedCore, lock Lock, err error) error {
	if err == nil || !errors.Is(err, ErrCoreMismatch) {
		return err
	}
	return &MismatchError{Core: r, Lock: lock, InstallCore: installDirCore(), Err: err}
}

// VerifyResolved is VerifyBinary with an actionable error on core.lock mismatch.
func VerifyResolved(r ResolvedCore, lock Lock) error {
	return explainMismatch(r, lock, VerifyBinary(r.Path, lock))
}

// VerifyResolvedDigest is VerifyDigest with an actionable error on core.lock mismatch.
func VerifyResolvedDigest(r ResolvedCore, lock Lock) error {
	return explainMismatch(r, lock, VerifyDigest(r.Path, lock))
}

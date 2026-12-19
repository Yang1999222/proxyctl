package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Lock describes the pinned mihomo binary expectations.
type Lock struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Platform string `json:"platform"`
	SHA256   string `json:"sha256"`
	Source   string `json:"source"`
	Note     string `json:"note,omitempty"`
}

// LoadLock reads core.lock from the repository or an explicit path.
func LoadLock(path string) (Lock, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Lock{}, err
	}
	var l Lock
	if err := json.Unmarshal(b, &l); err != nil {
		return Lock{}, err
	}
	return l, nil
}

// FindLockPath looks for core.lock next to the executable, then cwd, then
// known relative locations for development checkouts.
func FindLockPath() (string, error) {
	candidates := []string{}
	if override := os.Getenv("PROXYCTL_CORE_LOCK"); override != "" {
		candidates = append(candidates, override)
	}
	// Never trust a shortcut's working directory for the installed Windows build.
	if runtime.GOOS == "windows" {
		if len(candidates) > 0 {
			return candidates[0], nil
		}
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		return filepath.Join(filepath.Dir(exe), "core.lock"), nil
	}
	candidates = append(candidates, "core.lock")
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "core.lock"))
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(wd, "core.lock"),
			filepath.Join(wd, "..", "core.lock"),
		)
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", errors.New("找不到 core.lock")
}

// ErrCoreMismatch marks a core binary whose sha256 or version differs from core.lock.
var ErrCoreMismatch = errors.New("核心与 core.lock 不符")

// VerifyDigest never executes the selected core, including during first-run checks.
func VerifyDigest(bin string, lock Lock) error {
	if runtime.GOOS == "windows" && lock.Platform != "windows-"+runtime.GOARCH {
		return errors.New("需要当前 Windows 架构的 core.lock")
	}
	if lock.Version == "" || lock.Version == "UNSET" || lock.SHA256 == "" || lock.SHA256 == "UNSET" {
		return errors.New("core.lock 尚未固定版本/sha256：请先填写后再 start（见 docs/PLAN.md）")
	}
	sum, err := fileSHA256(bin)
	if err != nil {
		return err
	}
	want := strings.ToLower(strings.TrimSpace(lock.SHA256))
	if sum != want {
		return fmt.Errorf("%w：sha256 got %s want %s", ErrCoreMismatch, sum, want)
	}
	return nil
}

// VerifyBinary checks SHA-256 before executing mihomo -v.
func VerifyBinary(bin string, lock Lock) error {
	if err := VerifyDigest(bin, lock); err != nil {
		return err
	}
	probe := exec.Command(bin, "-v")
	probe.SysProcAttr = probeProcessAttributes()
	out, err := probe.CombinedOutput()
	if err != nil {
		return fmt.Errorf("无法执行 mihomo -v：%w (%s)", err, strings.TrimSpace(string(out)))
	}
	verLine := strings.TrimSpace(string(out))
	if !strings.Contains(verLine, lock.Version) {
		return fmt.Errorf("%w：mihomo -v 输出 %q，期望包含 %q", ErrCoreMismatch, verLine, lock.Version)
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

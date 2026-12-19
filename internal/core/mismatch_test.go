package core

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const testLockedVersion = "v9.9.9"

func coreFileName() string {
	if runtime.GOOS == "windows" {
		return "mihomo.exe"
	}
	return "mihomo"
}

func testLock(sha string) Lock {
	return Lock{
		Name: "mihomo", Version: testLockedVersion,
		Platform: runtime.GOOS + "-" + runtime.GOARCH, SHA256: sha,
	}
}

func writeCore(t *testing.T, path string, body []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o755); err != nil {
		t.Fatal(err)
	}
}

func shaOf(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func TestVerifyResolvedMismatchExplainsEachSource(t *testing.T) {
	wrong := []byte("unpinned core")
	lock := testLock(shaOf([]byte("the pinned core")))
	cases := []struct {
		name  string
		setup func(t *testing.T, dir, dataBin string) (explicit string)
		want  CoreSource
		hint  string
	}{
		{
			name: "explicit",
			setup: func(t *testing.T, dir, _ string) string {
				p := filepath.Join(dir, "custom", coreFileName())
				writeCore(t, p, wrong)
				return p
			},
			want: SourceExplicit, hint: "--core",
		},
		{
			name: "env",
			setup: func(t *testing.T, dir, _ string) string {
				p := filepath.Join(dir, "env", coreFileName())
				writeCore(t, p, wrong)
				t.Setenv("PROXYCTL_CORE", p)
				return ""
			},
			want: SourceEnv, hint: "PROXYCTL_CORE",
		},
		{
			name: "data dir",
			setup: func(t *testing.T, _, dataBin string) string {
				writeCore(t, dataBin, wrong)
				return ""
			},
			want: SourceDataDir, hint: "用户数据目录",
		},
		{
			name: "PATH",
			setup: func(t *testing.T, dir, _ string) string {
				pathDir := filepath.Join(dir, "pathbin")
				writeCore(t, filepath.Join(pathDir, coreFileName()), wrong)
				t.Setenv("PATH", pathDir)
				return ""
			},
			want: SourcePATH, hint: "PATH 中的 mihomo 不由 proxyctl 管理",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			dataBin := filepath.Join(dir, "data", "bin", coreFileName())
			t.Setenv("PROXYCTL_CORE", "")
			t.Setenv("PATH", filepath.Join(dir, "empty"))
			explicit := tc.setup(t, dir, dataBin)

			r, err := ResolveCore(explicit, dataBin)
			if err != nil {
				t.Fatal(err)
			}
			if r.Source != tc.want {
				t.Fatalf("source = %q, want %q (path %s)", r.Source, tc.want, r.Path)
			}
			for name, verify := range map[string]func(ResolvedCore, Lock) error{
				"VerifyResolved": VerifyResolved, "VerifyResolvedDigest": VerifyResolvedDigest,
			} {
				err := verify(r, lock)
				var me *MismatchError
				if !errors.As(err, &me) || !errors.Is(err, ErrCoreMismatch) {
					t.Fatalf("%s: want *MismatchError wrapping ErrCoreMismatch, got %v", name, err)
				}
				msg := err.Error()
				for _, want := range []string{
					testLockedVersion, r.Path, dataBin, tc.hint,
					"proxyctl core verify", "docs/CORE-LOCK.md", "已拒绝启动",
				} {
					if !strings.Contains(msg, want) {
						t.Errorf("%s: message missing %q:\n%s", name, want, msg)
					}
				}
				if runtime.GOOS == "windows" && !strings.Contains(msg, filepath.Join("core", "mihomo.exe")) {
					t.Errorf("%s: Windows message missing install-dir core:\n%s", name, msg)
				}
			}
		})
	}
}

func TestMismatchErrorInstallDirHint(t *testing.T) {
	installCore := filepath.Join("Program Files", "proxyctl", "core", "mihomo.exe")
	dataBin := filepath.Join("LocalAppData", "proxyctl", "data", "bin", "mihomo.exe")
	err := &MismatchError{
		Core:        ResolvedCore{Path: installCore, Source: SourceInstallDir, DataBin: dataBin},
		Lock:        testLock("ab"),
		InstallCore: installCore,
		Err:         ErrCoreMismatch,
	}
	msg := err.Error()
	for _, want := range []string{"安装目录 → " + installCore, dataBin, testLockedVersion, "重新运行安装向导", "proxyctl core verify"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message missing %q:\n%s", want, msg)
		}
	}
}

func TestVerifyResolvedDigestAcceptsMatchingCore(t *testing.T) {
	payload := []byte("the pinned core")
	dir := t.TempDir()
	bin := filepath.Join(dir, coreFileName())
	writeCore(t, bin, payload)
	r := ResolvedCore{Path: bin, Source: SourcePATH, DataBin: filepath.Join(dir, "data", coreFileName())}
	if err := VerifyResolvedDigest(r, testLock(shaOf(payload))); err != nil {
		t.Fatalf("matching core rejected: %v", err)
	}
}

func TestVerifyResolvedLeavesLockErrorsUnwrapped(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, coreFileName())
	writeCore(t, bin, []byte("x"))
	err := VerifyResolved(ResolvedCore{Path: bin, Source: SourcePATH}, Lock{Version: "UNSET", SHA256: "UNSET", Platform: runtime.GOOS + "-" + runtime.GOARCH})
	var me *MismatchError
	if err == nil || errors.As(err, &me) {
		t.Fatalf("unset lock must fail without a mismatch hint, got %v", err)
	}
}

func TestVerifyResolvedUnixScripts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script cores are unix-only")
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "executed")

	t.Run("sha mismatch never executes the core", func(t *testing.T) {
		bin := filepath.Join(dir, "evil", "mihomo")
		writeCore(t, bin, []byte("#!/bin/sh\necho x > '"+marker+"'\necho "+testLockedVersion+"\n"))
		err := VerifyResolved(ResolvedCore{Path: bin, Source: SourcePATH}, testLock(shaOf([]byte("other"))))
		if !errors.Is(err, ErrCoreMismatch) {
			t.Fatalf("want mismatch, got %v", err)
		}
		if _, statErr := os.Stat(marker); statErr == nil {
			t.Fatal("core with mismatched sha256 was executed")
		}
	})

	t.Run("matching sha and version passes", func(t *testing.T) {
		body := []byte("#!/bin/sh\necho 'Mihomo Meta " + testLockedVersion + " linux'\n")
		bin := filepath.Join(dir, "ok", "mihomo")
		writeCore(t, bin, body)
		if err := VerifyResolved(ResolvedCore{Path: bin, Source: SourceDataDir}, testLock(shaOf(body))); err != nil {
			t.Fatalf("matching core rejected: %v", err)
		}
	})

	t.Run("version mismatch is explained", func(t *testing.T) {
		body := []byte("#!/bin/sh\necho 'Mihomo Meta v0.0.1 linux'\n")
		bin := filepath.Join(dir, "old", "mihomo")
		writeCore(t, bin, body)
		err := VerifyResolved(ResolvedCore{Path: bin, Source: SourcePATH, DataBin: "/data/bin/mihomo"}, testLock(shaOf(body)))
		var me *MismatchError
		if !errors.As(err, &me) || !strings.Contains(err.Error(), testLockedVersion) || !strings.Contains(err.Error(), "v0.0.1") {
			t.Fatalf("want explained version mismatch, got %v", err)
		}
	})
}

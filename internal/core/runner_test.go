package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestStopRejectsMissingProcess(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "core.pid")
	home := filepath.Join(dir, "runtime")
	_ = os.MkdirAll(home, 0o700)
	if err := WritePID(pidFile, PidRecord{PID: 2_000_000_000, StartedAt: time.Now(), HomeDir: home}); err != nil {
		t.Fatal(err)
	}
	err := Stop(pidFile, filepath.Join(home, "mihomo.sock"), home, "/bin/false")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "拒绝 stop") {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestStopRejectsWrongHomeInPidfile(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "core.pid")
	home := filepath.Join(dir, "runtime")
	_ = os.MkdirAll(home, 0o700)
	if err := WritePID(pidFile, PidRecord{
		PID: os.Getpid(), StartedAt: time.Now(), HomeDir: "/wrong/home", Exe: "/bin/false",
	}); err != nil {
		t.Fatal(err)
	}
	err := Stop(pidFile, filepath.Join(home, "mihomo.sock"), home, "/bin/false")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "拒绝 stop") {
		t.Fatalf("unexpected: %v", err)
	}
}

func writeTestLock(t *testing.T, dir, sha string) string {
	t.Helper()
	lock := filepath.Join(dir, "core.lock")
	content := fmt.Sprintf(`{"name":"mihomo","version":%q,"platform":"%s-%s","sha256":%q}`,
		testLockedVersion, runtime.GOOS, runtime.GOARCH, sha)
	if err := os.WriteFile(lock, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROXYCTL_CORE_LOCK", lock)
	return lock
}

func isolateCoreLookup(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("PROXYCTL_CORE", "")
	t.Setenv("PATH", filepath.Join(dir, "empty-path"))
}

func stubCoreBody(marker string) []byte {
	if runtime.GOOS == "windows" {
		return []byte("not the pinned core")
	}
	return []byte("#!/bin/sh\necho x >> '" + marker + "'\n")
}

func TestTestConfigRefusesMismatchedCoreWithoutExecuting(t *testing.T) {
	dir := t.TempDir()
	isolateCoreLookup(t, dir)
	marker := filepath.Join(dir, "executed")
	bin := filepath.Join(dir, "pathbin", coreFileName())
	writeCore(t, bin, stubCoreBody(marker))
	writeTestLock(t, dir, shaOf([]byte("the pinned core")))
	t.Setenv("PATH", filepath.Dir(bin))

	home := filepath.Join(dir, "runtime")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(cfg, []byte("mixed-port: 17890\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := TestConfig(bin, home, cfg)
	if !errors.Is(err, ErrCoreMismatch) {
		t.Fatalf("want sha256 mismatch, got %v", err)
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("mismatched core was executed for -t")
	}
}

func TestTestConfigMatchingSHA256ReachesPrecheck(t *testing.T) {
	dir := t.TempDir()
	isolateCoreLookup(t, dir)
	marker := filepath.Join(dir, "executed")
	body := stubCoreBody(marker)
	if runtime.GOOS != "windows" {
		body = []byte("#!/bin/sh\necho x > '" + marker + "'\nexit 1\n")
	}
	bin := filepath.Join(dir, coreFileName())
	writeCore(t, bin, body)
	writeTestLock(t, dir, shaOf(body))

	home := filepath.Join(dir, "runtime")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(cfg, []byte("mixed-port: 17890\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := TestConfig(bin, home, cfg)
	if err == nil {
		t.Fatal("stub core should fail mihomo -t after the sha256 gate")
	}
	if errors.Is(err, ErrCoreMismatch) {
		t.Fatalf("matching sha256 was rejected: %v", err)
	}
	if runtime.GOOS != "windows" {
		if _, statErr := os.Stat(marker); statErr != nil {
			t.Fatal("matching core was not executed for -t")
		}
	}
}

func TestTestConfigDoesNotFallBackToUnverifiedPATHCore(t *testing.T) {
	dir := t.TempDir()
	isolateCoreLookup(t, dir)
	dataMarker := filepath.Join(dir, "data-executed")
	pathMarker := filepath.Join(dir, "path-executed")
	dataBin := filepath.Join(dir, "data", "bin", coreFileName())
	pathBin := filepath.Join(dir, "pathbin", coreFileName())
	writeCore(t, dataBin, stubCoreBody(dataMarker))
	writeCore(t, pathBin, stubCoreBody(pathMarker))
	writeTestLock(t, dir, shaOf([]byte("the pinned core")))
	t.Setenv("PATH", filepath.Dir(pathBin))

	r, err := ResolveCore("", dataBin)
	if err != nil {
		t.Fatal(err)
	}
	if r.Source != SourceDataDir || !sameCorePath(r.Path, dataBin) {
		t.Fatalf("expected data-dir core, got source=%s path=%s", r.Source, r.Path)
	}
	pathResolved, err := ResolveCore("", "")
	if err != nil {
		t.Fatal(err)
	}
	if pathResolved.Source != SourcePATH {
		t.Fatalf("PATH lookup was removed: source=%s path=%s", pathResolved.Source, pathResolved.Path)
	}

	home := filepath.Join(dir, "runtime")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(cfg, []byte("mixed-port: 17890\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := TestConfig(r.Path, home, cfg); !errors.Is(err, ErrCoreMismatch) {
		t.Fatalf("want mismatch for data-dir core, got %v", err)
	}
	if _, statErr := os.Stat(dataMarker); statErr == nil {
		t.Fatal("mismatched data-dir core was executed")
	}
	if _, statErr := os.Stat(pathMarker); statErr == nil {
		t.Fatal("fell back to an unverified PATH core")
	}
}

func TestResolveCorePATHLookupRemains(t *testing.T) {
	dir := t.TempDir()
	isolateCoreLookup(t, dir)
	pathBin := filepath.Join(dir, "pathbin", coreFileName())
	writeCore(t, pathBin, []byte("path-core"))
	t.Setenv("PATH", filepath.Dir(pathBin))

	r, err := ResolveCore("", filepath.Join(dir, "missing", coreFileName()))
	if err != nil {
		t.Fatal(err)
	}
	if r.Source != SourcePATH || !sameCorePath(r.Path, pathBin) {
		t.Fatalf("PATH lookup missing: source=%s path=%s", r.Source, r.Path)
	}
}

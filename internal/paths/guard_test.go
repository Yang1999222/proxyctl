package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/testsandbox"
)

func unsetProjectOverrides(t *testing.T) {
	t.Helper()
	for _, k := range []string{"PROXYCTL_HOME", "PROXYCTL_STATE", "PROXYCTL_DATA"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
}

func realUserRoots() []string {
	var roots []string
	for _, k := range []string{"APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME"} {
		if v := testsandbox.Original(k); v != "" {
			roots = append(roots, filepath.Join(v, AppName))
		}
	}
	if h := testsandbox.Original("HOME"); h != "" {
		roots = append(roots,
			filepath.Join(h, ".config", AppName),
			filepath.Join(h, ".local", "state", AppName),
			filepath.Join(h, ".local", "share", AppName))
	}
	if h := testsandbox.Original("USERPROFILE"); h != "" {
		roots = append(roots,
			filepath.Join(h, "AppData", "Roaming", AppName),
			filepath.Join(h, "AppData", "Local", AppName))
	}
	return roots
}

func TestRootsWithoutOverridesResolveIntoSandbox(t *testing.T) {
	unsetProjectOverrides(t)
	for name, fn := range map[string]func() (string, error){
		"ConfigRoot": ConfigRoot, "StateRoot": StateRoot, "DataRoot": DataRoot,
	} {
		got, err := fn()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !underDir(os.TempDir(), got) {
			t.Fatalf("%s = %q, want a path under %q", name, got, os.TempDir())
		}
		for _, real := range realUserRoots() {
			if strings.EqualFold(filepath.Clean(got), filepath.Clean(real)) || underDir(real, got) {
				t.Fatalf("%s = %q resolved into real user dir %q", name, got, real)
			}
		}
	}
}

func assertRefused(t *testing.T, name string, fn func() (string, error)) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("%s resolved a non-temp root, want guard panic", name)
		}
	}()
	_, _ = fn()
}

func assertAllRootsRefused(t *testing.T) {
	t.Helper()
	assertRefused(t, "ConfigRoot", ConfigRoot)
	assertRefused(t, "StateRoot", StateRoot)
	assertRefused(t, "DataRoot", DataRoot)
}

func TestGuardRejectsNonTempRoots(t *testing.T) {
	outside := filepath.Join(filepath.VolumeName(os.TempDir())+string(filepath.Separator), "proxyctl-guard-probe")
	if underDir(os.TempDir(), outside) {
		t.Skipf("probe %q unexpectedly under temp dir", outside)
	}

	t.Run("project override", func(t *testing.T) {
		t.Setenv("PROXYCTL_HOME", outside)
		t.Setenv("PROXYCTL_STATE", outside)
		t.Setenv("PROXYCTL_DATA", outside)
		assertAllRootsRefused(t)
	})

	t.Run("os default", func(t *testing.T) {
		unsetProjectOverrides(t)
		for _, k := range []string{"APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME"} {
			t.Setenv(k, outside)
		}
		assertAllRootsRefused(t)
	})

	t.Run("real user dirs", func(t *testing.T) {
		if len(realUserRoots()) == 0 {
			t.Fatal("no original user dirs recorded by testsandbox")
		}
		for _, real := range realUserRoots() {
			if underDir(os.TempDir(), real) {
				continue
			}
			t.Setenv("PROXYCTL_HOME", real)
			assertRefused(t, "ConfigRoot("+real+")", ConfigRoot)
		}
	})
}

func TestUnderDir(t *testing.T) {
	base := filepath.Join(os.TempDir(), "base")
	cases := map[string]bool{
		base:                                 false,
		filepath.Join(base, "a"):             true,
		filepath.Join(base, "a", "..", "b"):  true,
		filepath.Join(base, "..", "sibling"): false,
		filepath.Join(base+"x", "a"):         false,
	}
	for p, want := range cases {
		if got := underDir(base, p); got != want {
			t.Errorf("underDir(%q, %q) = %v, want %v", base, p, got, want)
		}
	}
}

func TestControllerEndpointUsesSandboxPipe(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows named pipe")
	}
	if got := ControllerEndpoint(""); got == DefaultControllerPipe || !strings.Contains(got, "proxyctl-test-") {
		t.Fatalf("ControllerEndpoint = %q, want sandbox pipe", got)
	}
}

func TestControllerEndpointGuardRefusesRealPipe(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows named pipe")
	}
	for name, val := range map[string]string{"unset": "", "explicit default": DefaultControllerPipe} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PROXYCTL_CONTROLLER_PIPE", val)
			if val == "" {
				os.Unsetenv("PROXYCTL_CONTROLLER_PIPE")
			}
			defer func() {
				if recover() == nil {
					t.Fatal("ControllerEndpoint must panic instead of returning the real control pipe under test")
				}
			}()
			_ = ControllerEndpoint("")
		})
	}
}

//go:build windows

package browserlaunch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/Yang1999222/proxyctl/internal/fssec"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestPrepareBrowserDirFailClosedOnDisallowedAppPackageSID(t *testing.T) {
	base := t.TempDir()
	browserDir := filepath.Join(base, "prof_0123456789ab", "browser")
	if err := PrepareBrowserDir(browserDir, store.FingerprintSpec{}); err != nil {
		t.Fatalf("initial PrepareBrowserDir: %v", err)
	}
	defaultDir := filepath.Join(browserDir, "Default")
	pkgSID, err := windows.StringToSid("S-1-15-2-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := addTestExplicitSIDACE(defaultDir, pkgSID, windows.GENERIC_READ, windows.NO_INHERITANCE); err != nil {
		t.Fatal(err)
	}
	if err := PrepareBrowserDir(browserDir, store.FingerprintSpec{}); err == nil {
		t.Fatal("PrepareBrowserDir with S-1-15-2-1 on Default = nil, want failure")
	}
}

func TestMigrateStartupWarnsButLaunchFailsWhenBrowserRootIsFile(t *testing.T) {
	base := t.TempDir()
	cfgRoot := filepath.Join(base, "cfg")
	stRoot := filepath.Join(base, "state")
	profID := "prof_0123456789ab"
	if err := paths.EnsureDirs(cfgRoot, stRoot); err != nil {
		t.Fatal(err)
	}
	profDir := paths.ProfileDir(stRoot, profID)
	if err := fssec.EnsurePrivateDir(profDir); err != nil {
		t.Fatal(err)
	}
	browserPath := paths.ProfileBrowserDir(stRoot, profID)
	if err := os.WriteFile(browserPath, []byte("not-a-dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	var warnings []string
	if err := paths.MigrateAndVerifyStartup(cfgRoot, stRoot, func(format string, args ...any) {
		warnings = append(warnings, fmt.Sprintf(format, args...))
	}); err != nil {
		t.Fatalf("MigrateAndVerifyStartup = %v, want nil (warn-only auxiliary error)", err)
	}
	if len(warnings) == 0 {
		t.Fatal("expected warnf for browser root file, got none")
	}
	if err := PrepareBrowserDir(browserPath, store.FingerprintSpec{}); err == nil {
		t.Fatal("PrepareBrowserDir on file browser root = nil, want failure")
	}

	if _, err := ResolveBrowser(store.BrowserKindChrome); err != nil {
		t.Fatalf("ResolveBrowser(chrome): %v (required for Launch fail-closed test)", err)
	}
	profile := store.BrowserProfile{
		ID:      profID,
		Name:    "acl-fail",
		Browser: store.BrowserKindChrome,
		Port:    17890,
		Auth:    store.Auth{Username: "u", Password: "p"},
	}
	mgr := NewManager()
	if _, err := mgr.Launch(profile, browserPath); err == nil {
		t.Fatal("Launch with browser root file = nil, want failure")
	}
}

func addTestExplicitSIDACE(target string, sid *windows.SID, access windows.ACCESS_MASK, inheritance uint32) error {
	sd, err := windows.GetNamedSecurityInfo(target, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	oldDACL, _, err := sd.DACL()
	if err != nil && !errors.Is(err, windows.ERROR_OBJECT_NOT_FOUND) {
		return err
	}
	ea := []windows.EXPLICIT_ACCESS{{
		AccessPermissions: access,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       inheritance,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_UNKNOWN,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}}
	newDACL, err := windows.ACLFromEntries(ea, oldDACL)
	if err != nil {
		return err
	}
	err = windows.SetNamedSecurityInfo(
		target,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION,
		nil,
		nil,
		newDACL,
		nil,
	)
	return err
}
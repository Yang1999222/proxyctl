//go:build windows

package fssec_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Yang1999222/proxyctl/internal/api"
	"github.com/Yang1999222/proxyctl/internal/browserlaunch"
	"github.com/Yang1999222/proxyctl/internal/cli"
	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/fssec"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func expectedPrincipalStrings(t *testing.T) []string {
	t.Helper()
	sids, err := fssec.AllowedPrincipals()
	if err != nil {
		t.Fatalf("AllowedPrincipals: %v", err)
	}
	out := make([]string, 0, len(sids))
	for _, s := range sids {
		out = append(out, s.String())
	}
	sort.Strings(out)
	return out
}

func assertStrictPrivateACL(t *testing.T, path string, wantPrincipals []string) {
	t.Helper()
	rep, err := fssec.InspectPrivateACL(path)
	if err != nil {
		t.Fatalf("InspectPrivateACL(%s): %v", path, err)
	}
	if !rep.Protected {
		t.Fatalf("%s: Protected = false, want true", path)
	}
	if rep.InheritedACEs != 0 {
		t.Fatalf("%s: InheritedACEs = %d, want 0", path, rep.InheritedACEs)
	}
	got := append([]string(nil), rep.Principals...)
	sort.Strings(got)
	if !slices.Equal(got, wantPrincipals) {
		t.Fatalf("%s: principals = %v, want %v", path, got, wantPrincipals)
	}
	if err := fssec.VerifyPrivateACL(path); err != nil {
		t.Fatalf("VerifyPrivateACL(%s): %v", path, err)
	}
}

func worldSIDString(t *testing.T) string {
	t.Helper()
	sid, err := windows.CreateWellKnownSid(windows.WinWorldSid)
	if err != nil {
		t.Fatalf("CreateWellKnownSid(WinWorldSid): %v", err)
	}
	return sid.String()
}

func assertBrowserChildACLNoEveryone(t *testing.T, path, everyoneSID string) {
	t.Helper()
	if err := fssec.VerifyBrowserChildACL(path); err != nil {
		t.Fatalf("VerifyBrowserChildACL(%s): %v", path, err)
	}
	rep, err := fssec.InspectPrivateACL(path)
	if err != nil {
		t.Fatalf("InspectPrivateACL(%s): %v", path, err)
	}
	if hasPrincipal(rep, everyoneSID) {
		t.Fatalf("%s unexpectedly contains Everyone (%s): %+v", path, everyoneSID, rep)
	}
}

func addExplicitSIDACE(t *testing.T, target string, sid *windows.SID, access windows.ACCESS_MASK, inheritance uint32) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(target, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("GetNamedSecurityInfo(%s): %v", target, err)
	}
	oldDACL, _, err := sd.DACL()
	if err != nil && err != windows.ERROR_OBJECT_NOT_FOUND {
		t.Fatalf("sd.DACL(%s): %v", target, err)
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
		t.Fatalf("ACLFromEntries(%s): %v", target, err)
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
	runtime.KeepAlive(newDACL)
	runtime.KeepAlive(sid)
	if err != nil {
		t.Fatalf("SetNamedSecurityInfo(%s): %v", target, err)
	}
	return sid.String()
}

func addInheritableEveryoneACE(t *testing.T, dir string) string {
	t.Helper()
	everyoneSID, err := windows.CreateWellKnownSid(windows.WinWorldSid)
	if err != nil {
		t.Fatalf("CreateWellKnownSid(WinWorldSid): %v", err)
	}
	return addExplicitSIDACE(t, dir, everyoneSID, windows.GENERIC_READ, windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE)
}

func makeJunction(t *testing.T, linkPath, targetPath string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(linkPath), 0o700); err != nil {
		t.Fatalf("MkdirAll(%s): %v", filepath.Dir(linkPath), err)
	}
	if err := os.MkdirAll(targetPath, 0o700); err != nil {
		t.Fatalf("MkdirAll(%s): %v", targetPath, err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", linkPath, targetPath).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J %s -> %s failed: %v (%s)", linkPath, targetPath, err, strings.TrimSpace(string(out)))
	}
}

func hasPrincipal(rep fssec.ACLReport, sid string) bool {
	return slices.Contains(rep.Principals, sid)
}

// chromeCapabilitySID is the S-1-15-3-* capability ACE Chromium adds to cookie paths (observed on real Chrome).
const chromeCapabilitySID = "S-1-15-3-1024-1653277547-598600573-1504598449-2187120098-1115546814-1860042162-2924348907-3700367812"

func setIsolatedProxyctlEnv(t *testing.T, cfgRoot, stRoot string) {
	t.Helper()
	base := filepath.Dir(cfgRoot)
	dataRoot := filepath.Join(base, "data")
	if err := os.MkdirAll(dataRoot, 0o700); err != nil {
		t.Fatalf("MkdirAll(PROXYCTL_DATA): %v", err)
	}
	pipeName := fmt.Sprintf(`\\.\pipe\proxyctl-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
	t.Setenv("PROXYCTL_HOME", cfgRoot)
	t.Setenv("PROXYCTL_STATE", stRoot)
	t.Setenv("PROXYCTL_DATA", dataRoot)
	t.Setenv("PROXYCTL_CONTROLLER_PIPE", pipeName)
}

func TestEnsurePrivateDirAndStoreFilesProtectedDACL(t *testing.T) {
	want := expectedPrincipalStrings(t)

	base := t.TempDir()
	privDir := filepath.Join(base, "privdir")
	if err := fssec.EnsurePrivateDir(privDir); err != nil {
		t.Fatalf("EnsurePrivateDir: %v", err)
	}
	assertStrictPrivateACL(t, privDir, want)

	tmpFile, err := fssec.CreatePrivateTemp(privDir, ".tmp-*")
	if err != nil {
		t.Fatalf("CreatePrivateTemp: %v", err)
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.WriteString("secret"); err != nil {
		_ = tmpFile.Close()
		t.Fatalf("WriteString: %v", err)
	}
	if err := tmpFile.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	assertStrictPrivateACL(t, tmpPath, want)

	customHome := filepath.Join(base, "custom-home")
	customState := filepath.Join(base, "custom-state")
	setIsolatedProxyctlEnv(t, customHome, customState)

	cfgRoot, err := paths.ConfigRoot()
	if err != nil {
		t.Fatalf("ConfigRoot: %v", err)
	}
	stRoot, err := paths.StateRoot()
	if err != nil {
		t.Fatalf("StateRoot: %v", err)
	}
	if err := paths.EnsureDirs(cfgRoot, stRoot); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}

	st := store.NewEmpty()
	storePath := paths.StorePath(cfgRoot)
	lockPath := paths.LockPath(cfgRoot)
	if err := st.Save(storePath, lockPath, 0); err != nil {
		t.Fatalf("store.Save: %v", err)
	}

	cfgYAML := paths.ConfigYAML(stRoot)
	if err := store.WriteBytes(cfgYAML, []byte("mixed-port: 7890\n")); err != nil {
		t.Fatalf("store.WriteBytes: %v", err)
	}

	profID := "prof_0123456789ab"
	browserDir := paths.ProfileBrowserDir(stRoot, profID)
	if err := browserlaunch.PrepareBrowserDir(browserDir, store.FingerprintSpec{}); err != nil {
		t.Fatalf("PrepareBrowserDir: %v", err)
	}

	strictTargets := []string{
		cfgRoot,
		paths.ProxyDir(cfgRoot),
		storePath,
		stRoot,
		paths.RuntimeDir(stRoot),
		cfgYAML,
		paths.ProfilesDir(stRoot),
		paths.ProfileDir(stRoot, profID),
		browserDir,
	}
	for _, p := range strictTargets {
		assertStrictPrivateACL(t, p, want)
	}
	everyoneSID := worldSIDString(t)
	for _, p := range []string{
		filepath.Join(browserDir, "Default"),
		filepath.Join(browserDir, "Default", "Preferences"),
	} {
		assertBrowserChildACLNoEveryone(t, p, everyoneSID)
	}
}

func TestProtectedDACLBlocksParentEveryoneInheritance(t *testing.T) {
	want := expectedPrincipalStrings(t)
	parent := t.TempDir()
	everyoneSID := addInheritableEveryoneACE(t, parent)

	parentRep, err := fssec.InspectPrivateACL(parent)
	if err != nil {
		t.Fatalf("InspectPrivateACL(parent): %v", err)
	}
	if !hasPrincipal(parentRep, everyoneSID) {
		t.Fatalf("parent %s expected Everyone SID %s, got %v", parent, everyoneSID, parentRep.Principals)
	}

	privDir := filepath.Join(parent, "priv")
	if err := fssec.EnsurePrivateDir(privDir); err != nil {
		t.Fatalf("EnsurePrivateDir: %v", err)
	}

	tmp, err := fssec.CreatePrivateTemp(privDir, ".secret-*")
	if err != nil {
		t.Fatalf("CreatePrivateTemp: %v", err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.WriteString("token"); err != nil {
		_ = tmp.Close()
		t.Fatal(err)
	}
	if err := tmp.Close(); err != nil {
		t.Fatal(err)
	}

	cfgRoot := filepath.Join(parent, "cfg")
	stRoot := filepath.Join(parent, "state")
	if err := paths.EnsureDirs(cfgRoot, stRoot); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	st := store.NewEmpty()
	storePath := paths.StorePath(cfgRoot)
	if err := st.Save(storePath, paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatalf("store.Save: %v", err)
	}
	cfgYAML := paths.ConfigYAML(stRoot)
	if err := store.WriteBytes(cfgYAML, []byte("allow-lan: false\n")); err != nil {
		t.Fatalf("store.WriteBytes: %v", err)
	}
	profID := "prof_abcdef012345"
	browserDir := paths.ProfileBrowserDir(stRoot, profID)
	if err := browserlaunch.PrepareBrowserDir(browserDir, store.FingerprintSpec{}); err != nil {
		t.Fatalf("PrepareBrowserDir: %v", err)
	}

	strictTargets := []string{
		privDir,
		tmpPath,
		cfgRoot,
		paths.ProxyDir(cfgRoot),
		storePath,
		stRoot,
		paths.RuntimeDir(stRoot),
		cfgYAML,
		paths.ProfilesDir(stRoot),
		paths.ProfileDir(stRoot, profID),
		browserDir,
	}
	for _, p := range strictTargets {
		rep, err := fssec.InspectPrivateACL(p)
		if err != nil {
			t.Fatalf("InspectPrivateACL(%s): %v", p, err)
		}
		if hasPrincipal(rep, everyoneSID) {
			t.Fatalf("%s unexpectedly inherited Everyone (%s): %+v", p, everyoneSID, rep)
		}
		assertStrictPrivateACL(t, p, want)
	}
	for _, p := range []string{
		filepath.Join(browserDir, "Default"),
		filepath.Join(browserDir, "Default", "Preferences"),
	} {
		assertBrowserChildACLNoEveryone(t, p, everyoneSID)
	}
}

func TestMigrateTreeTightensInheritedEveryoneACL(t *testing.T) {
	want := expectedPrincipalStrings(t)
	parent := t.TempDir()
	everyoneSID := addInheritableEveryoneACE(t, parent)

	cfgRoot := filepath.Join(parent, "cfg")
	stRoot := filepath.Join(parent, "state")
	proxyDir := paths.ProxyDir(cfgRoot)
	runtimeDir := paths.RuntimeDir(stRoot)
	profBrowserDefault := filepath.Join(paths.ProfileBrowserDir(stRoot, "prof_0123456789ab"), "Default")

	for _, d := range []string{proxyDir, runtimeDir, profBrowserDefault} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("MkdirAll(%s): %v", d, err)
		}
	}

	storePath := paths.StorePath(cfgRoot)
	if err := os.WriteFile(storePath, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatalf("WriteFile(sources.json): %v", err)
	}
	cfgYAML := paths.ConfigYAML(stRoot)
	if err := os.WriteFile(cfgYAML, []byte("allow-lan: false\n"), 0o600); err != nil {
		t.Fatalf("WriteFile(config.yaml): %v", err)
	}
	prefsPath := filepath.Join(profBrowserDefault, "Preferences")
	if err := os.WriteFile(prefsPath, []byte(`{}`), 0o600); err != nil {
		t.Fatalf("WriteFile(Preferences): %v", err)
	}

	preTargets := []string{proxyDir, storePath, runtimeDir, cfgYAML, profBrowserDefault, prefsPath}
	for _, p := range preTargets {
		rep, err := fssec.InspectPrivateACL(p)
		if err != nil {
			t.Fatalf("InspectPrivateACL pre-migrate(%s): %v", p, err)
		}
		if !hasPrincipal(rep, everyoneSID) {
			t.Fatalf("expected pre-migrate %s to inherit Everyone (%s), got %v", p, everyoneSID, rep.Principals)
		}
		if err := fssec.VerifyPrivateACL(p); err == nil {
			t.Fatalf("VerifyPrivateACL pre-migrate(%s) = nil, want failure", p)
		}
	}

	if err := paths.MigratePrivateRoots(cfgRoot, stRoot); err != nil {
		t.Fatalf("MigratePrivateRoots: %v", err)
	}

	postStrictTargets := []string{
		cfgRoot,
		proxyDir,
		storePath,
		stRoot,
		runtimeDir,
		cfgYAML,
		paths.ProfilesDir(stRoot),
		paths.ProfileDir(stRoot, "prof_0123456789ab"),
		paths.ProfileBrowserDir(stRoot, "prof_0123456789ab"),
	}
	for _, p := range postStrictTargets {
		rep, err := fssec.InspectPrivateACL(p)
		if err != nil {
			t.Fatalf("InspectPrivateACL post-migrate(%s): %v", p, err)
		}
		if hasPrincipal(rep, everyoneSID) {
			t.Fatalf("post-migrate %s still has Everyone (%s): %+v", p, everyoneSID, rep)
		}
		assertStrictPrivateACL(t, p, want)
	}
	for _, p := range []string{profBrowserDefault, prefsPath} {
		assertBrowserChildACLNoEveryone(t, p, everyoneSID)
	}
}

func TestCredentialFilesAndStartupMigrationProtectedDACL(t *testing.T) {
	want := expectedPrincipalStrings(t)
	parent := t.TempDir()
	everyoneSID := addInheritableEveryoneACE(t, parent)

	cfgRoot := filepath.Join(parent, "cfg")
	stRoot := filepath.Join(parent, "state")
	setIsolatedProxyctlEnv(t, cfgRoot, stRoot)
	t.Setenv("PROXYCTL_SERVE_TOKEN", "")

	tok, err := api.LoadOrCreateServeToken()
	if err != nil || tok == "" {
		t.Fatalf("LoadOrCreateServeToken: tok=%q err=%v", tok, err)
	}
	serveTokenPath := filepath.Join(paths.RuntimeDir(stRoot), "serve.token")
	assertStrictPrivateACL(t, serveTokenPath, want)

	pidPath := paths.PidPath(stRoot)
	if err := core.WritePID(pidPath, core.PidRecord{PID: os.Getpid(), StartedAt: time.Now().UTC()}); err != nil {
		t.Fatalf("core.WritePID: %v", err)
	}
	assertStrictPrivateACL(t, pidPath, want)

	srv := api.NewInProcessServer()
	req := httptest.NewRequest(http.MethodPatch, "/api/desktop/session", strings.NewReader(`{"restore_core_on_launch":true}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /api/desktop/session: %d %s", rec.Code, rec.Body.String())
	}
	sessPath := paths.DesktopSessionPath(stRoot)
	assertStrictPrivateACL(t, sessPath, want)

	// Verify NewServer startup hook migrates pre-existing loose files in PROXYCTL_HOME.
	proxyDir := paths.ProxyDir(cfgRoot)
	if err := os.MkdirAll(proxyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	addInheritableEveryoneACE(t, proxyDir)
	looseStore := paths.StorePath(cfgRoot)
	if err := os.WriteFile(looseStore, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := fssec.VerifyPrivateACL(looseStore); err == nil {
		t.Fatalf("expected looseStore %s to fail VerifyPrivateACL before startup migration", looseStore)
	}

	// Place a directory junction inside proxyDir pointing outside; MigrateTree must not follow or alter target.
	outsideTarget := filepath.Join(parent, "outside-target")
	if err := os.MkdirAll(outsideTarget, 0o700); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outsideTarget, "keep.txt")
	if err := os.WriteFile(outsideFile, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	junctionPath := filepath.Join(proxyDir, "linkdir")
	if out, jerr := exec.Command("cmd", "/c", "mklink", "/J", junctionPath, outsideTarget).CombinedOutput(); jerr != nil {
		t.Fatalf("mklink /J failed: %v (%s)", jerr, strings.TrimSpace(string(out)))
	}

	if err := api.VerifyAndMigrateStartup(); err != nil {
		t.Fatalf("api.VerifyAndMigrateStartup: %v", err)
	}
	assertStrictPrivateACL(t, proxyDir, want)
	assertStrictPrivateACL(t, looseStore, want)

	outsideRep, err := fssec.InspectPrivateACL(outsideFile)
	if err != nil {
		t.Fatalf("InspectPrivateACL(outsideFile): %v", err)
	}
	if !hasPrincipal(outsideRep, everyoneSID) {
		t.Fatalf("junction target file %s should NOT have been altered by MigrateTree", outsideFile)
	}
}

func TestBrowserSubtreePreservesAppContainerSIDs(t *testing.T) {
	base := t.TempDir()
	cfgRoot := filepath.Join(base, "cfg")
	stRoot := filepath.Join(base, "state")
	profID := "prof_0123456789ab"
	browserDir := paths.ProfileBrowserDir(stRoot, profID)

	if err := paths.EnsureDirs(cfgRoot, stRoot); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	if err := browserlaunch.PrepareBrowserDir(browserDir, store.FingerprintSpec{}); err != nil {
		t.Fatalf("PrepareBrowserDir: %v", err)
	}

	networkDir := filepath.Join(browserDir, "Default", "Network")
	if err := os.MkdirAll(networkDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(Network): %v", err)
	}
	cookiesFile := filepath.Join(networkDir, "Cookies")
	if err := os.WriteFile(cookiesFile, []byte("sqlite-cookie-data"), 0o600); err != nil {
		t.Fatalf("WriteFile(Cookies): %v", err)
	}

	capSID, err := windows.StringToSid(chromeCapabilitySID)
	if err != nil {
		t.Fatalf("StringToSid(chrome capability): %v", err)
	}
	addExplicitSIDACE(t, networkDir, capSID, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE)
	addExplicitSIDACE(t, cookiesFile, capSID, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.NO_INHERITANCE)

	// Make browserDir itself non-compliant so MigrateAndVerifyStartup actively repairs the root.
	everyoneSID := addInheritableEveryoneACE(t, browserDir)

	if err := paths.MigrateAndVerifyStartup(cfgRoot, stRoot, nil); err != nil {
		t.Fatalf("MigrateAndVerifyStartup: %v", err)
	}
	if err := browserlaunch.PrepareBrowserDir(browserDir, store.FingerprintSpec{}); err != nil {
		t.Fatalf("PrepareBrowserDir post-migrate: %v", err)
	}

	for _, p := range []string{networkDir, cookiesFile} {
		assertBrowserChildACLNoEveryone(t, p, everyoneSID)
		rep, err := fssec.InspectPrivateACL(p)
		if err != nil {
			t.Fatalf("InspectPrivateACL(%s): %v", p, err)
		}
		if !hasPrincipal(rep, capSID.String()) {
			t.Fatalf("%s lost capability SID %s after migration/prepare: %+v", p, capSID.String(), rep)
		}
	}

	for _, disallowed := range []string{"S-1-15-2-1", "S-1-15-2-2"} {
		disallowed := disallowed
		t.Run("rejects_"+disallowed, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "browser")
			if err := fssec.EnsurePrivateDir(root); err != nil {
				t.Fatal(err)
			}
			network := filepath.Join(root, "Default", "Network")
			if err := os.MkdirAll(network, 0o700); err != nil {
				t.Fatal(err)
			}
			cookies := filepath.Join(network, "Cookies")
			if err := os.WriteFile(cookies, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			badSID, err := windows.StringToSid(disallowed)
			if err != nil {
				t.Fatalf("StringToSid(%s): %v", disallowed, err)
			}
			addExplicitSIDACE(t, cookies, badSID, windows.GENERIC_READ, windows.NO_INHERITANCE)
			if err := fssec.VerifyBrowserChildACL(cookies); !errors.Is(err, fssec.ErrUnprotectedACL) {
				t.Fatalf("VerifyBrowserChildACL(%s with %s) = %v, want ErrUnprotectedACL", cookies, disallowed, err)
			}
		})
	}

	looseDefault := filepath.Join(t.TempDir(), "browser", "Default")
	if err := os.MkdirAll(looseDefault, 0o700); err != nil {
		t.Fatal(err)
	}
	looseBrowser := filepath.Dir(looseDefault)
	if err := fssec.EnsurePrivateDir(looseBrowser); err != nil {
		t.Fatal(err)
	}
	pkgSID, err := windows.StringToSid("S-1-15-2-1")
	if err != nil {
		t.Fatal(err)
	}
	addExplicitSIDACE(t, looseDefault, pkgSID, windows.GENERIC_READ, windows.NO_INHERITANCE)
	if err := browserlaunch.PrepareBrowserDir(looseBrowser, store.FingerprintSpec{}); err == nil {
		t.Fatalf("PrepareBrowserDir with S-1-15-2-1 on Default = nil, want failure")
	}

	// Reverse assertion: adding Everyone fails VerifyBrowserChildACL.
	addExplicitSIDACE(t, cookiesFile, func() *windows.SID {
		s, err := windows.CreateWellKnownSid(windows.WinWorldSid)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}(), windows.GENERIC_READ, windows.NO_INHERITANCE)
	if err := fssec.VerifyBrowserChildACL(cookiesFile); !errors.Is(err, fssec.ErrUnprotectedACL) {
		t.Fatalf("VerifyBrowserChildACL(cookiesFile with Everyone) = %v, want ErrUnprotectedACL", err)
	}
}

func TestMigrateDirIfNeededSkipsInteriorWalkWhenRootCompliant(t *testing.T) {
	base := t.TempDir()
	rootDir := filepath.Join(base, "root")
	if err := fssec.EnsurePrivateDir(rootDir); err != nil {
		t.Fatalf("EnsurePrivateDir(rootDir): %v", err)
	}
	subDir := filepath.Join(rootDir, "sub")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(subDir): %v", err)
	}
	innerFile := filepath.Join(subDir, "inner.txt")
	if err := os.WriteFile(innerFile, []byte("keep"), 0o600); err != nil {
		t.Fatalf("WriteFile(innerFile): %v", err)
	}
	everyoneSID := addInheritableEveryoneACE(t, subDir)
	if err := fssec.VerifyPrivateACL(innerFile); err == nil {
		t.Fatalf("expected innerFile to fail VerifyPrivateACL when subDir has Everyone")
	}

	// Root is compliant -> MigrateDirIfNeeded must skip walking/overwriting interior.
	migrated, err := fssec.MigrateDirIfNeeded(rootDir)
	if err != nil {
		t.Fatalf("MigrateDirIfNeeded(compliant root): %v", err)
	}
	if migrated {
		t.Fatalf("MigrateDirIfNeeded(compliant root) = true, want false")
	}
	innerRep, err := fssec.InspectPrivateACL(innerFile)
	if err != nil {
		t.Fatalf("InspectPrivateACL(innerFile): %v", err)
	}
	if !hasPrincipal(innerRep, everyoneSID) {
		t.Fatalf("compliant root unexpectedly walked and stripped Everyone from %s", innerFile)
	}

	// Make root non-compliant -> MigrateDirIfNeeded must walk and repair interior.
	addInheritableEveryoneACE(t, rootDir)
	migrated, err = fssec.MigrateDirIfNeeded(rootDir)
	if err != nil {
		t.Fatalf("MigrateDirIfNeeded(non-compliant root): %v", err)
	}
	if !migrated {
		t.Fatalf("MigrateDirIfNeeded(non-compliant root) = false, want true")
	}
	want := expectedPrincipalStrings(t)
	for _, p := range []string{rootDir, subDir, innerFile} {
		assertStrictPrivateACL(t, p, want)
	}
}

func TestReparsePointRejectedOnManagedTargetsAndSkippedInsideTree(t *testing.T) {
	base := t.TempDir()
	outsideTarget := filepath.Join(base, "outside")
	if err := os.MkdirAll(outsideTarget, 0o700); err != nil {
		t.Fatal(err)
	}
	everyoneSID := addInheritableEveryoneACE(t, outsideTarget)
	outsideKeep := filepath.Join(outsideTarget, "keep.txt")
	if err := os.WriteFile(outsideKeep, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. PROXYCTL_HOME is a junction -> EnsureDirs, Store.Save, MigrateAndVerifyStartup, cli.Run all refuse.
	cfgJunction := filepath.Join(base, "home-junction")
	makeJunction(t, cfgJunction, outsideTarget)
	stClean := filepath.Join(base, "state-clean")
	setIsolatedProxyctlEnv(t, cfgJunction, stClean)

	if err := paths.EnsureDirs(cfgJunction, ""); !errors.Is(err, fssec.ErrReparsePoint) {
		t.Fatalf("EnsureDirs(PROXYCTL_HOME junction) = %v, want ErrReparsePoint", err)
	}
	if err := paths.MigrateAndVerifyStartup(cfgJunction, "", nil); !errors.Is(err, fssec.ErrReparsePoint) {
		t.Fatalf("MigrateAndVerifyStartup(PROXYCTL_HOME junction) = %v, want ErrReparsePoint", err)
	}
	if err := store.NewEmpty().Save(paths.StorePath(cfgJunction), paths.LockPath(cfgJunction), 0); !errors.Is(err, fssec.ErrReparsePoint) {
		t.Fatalf("Store.Save(PROXYCTL_HOME junction) = %v, want ErrReparsePoint", err)
	}
	if err := api.VerifyAndMigrateStartup(); !errors.Is(err, fssec.ErrReparsePoint) {
		t.Fatalf("api.VerifyAndMigrateStartup(PROXYCTL_HOME junction) = %v, want ErrReparsePoint", err)
	}
	if code := cli.Run([]string{"status"}); code != 1 {
		t.Fatalf("cli.Run(status) with PROXYCTL_HOME junction = %d, want 1", code)
	}

	// 2. ProxyDir is a junction -> MigrateAndVerifyStartup, Store.Save, cli.Run refuse.
	cfgWithProxyJunction := filepath.Join(base, "home-proxy-junction")
	if err := fssec.EnsurePrivateDir(cfgWithProxyJunction); err != nil {
		t.Fatal(err)
	}
	makeJunction(t, paths.ProxyDir(cfgWithProxyJunction), outsideTarget)
	setIsolatedProxyctlEnv(t, cfgWithProxyJunction, filepath.Join(base, "state-unused-proxy-junction"))

	if err := paths.MigrateAndVerifyStartup(cfgWithProxyJunction, "", nil); !errors.Is(err, fssec.ErrReparsePoint) {
		t.Fatalf("MigrateAndVerifyStartup(ProxyDir junction) = %v, want ErrReparsePoint", err)
	}
	if err := store.NewEmpty().Save(paths.StorePath(cfgWithProxyJunction), paths.LockPath(cfgWithProxyJunction), 0); !errors.Is(err, fssec.ErrReparsePoint) {
		t.Fatalf("Store.Save(ProxyDir junction) = %v, want ErrReparsePoint", err)
	}
	if code := cli.Run([]string{"status"}); code != 1 {
		t.Fatalf("cli.Run(status) with ProxyDir junction = %d, want 1", code)
	}

	// 3. ProfileBrowserDir is a junction -> MigrateAndVerifyStartup, PrepareBrowserDir, cli.Run refuse.
	cfgOk := filepath.Join(base, "home-ok")
	stWithBrowserJunction := filepath.Join(base, "state-browser-junction")
	if err := paths.EnsureDirs(cfgOk, stWithBrowserJunction); err != nil {
		t.Fatal(err)
	}
	profID := "prof_0123456789ab"
	browserJunction := paths.ProfileBrowserDir(stWithBrowserJunction, profID)
	makeJunction(t, browserJunction, outsideTarget)
	setIsolatedProxyctlEnv(t, cfgOk, stWithBrowserJunction)

	if err := paths.MigrateAndVerifyStartup(cfgOk, stWithBrowserJunction, nil); !errors.Is(err, fssec.ErrReparsePoint) {
		t.Fatalf("MigrateAndVerifyStartup(ProfileBrowserDir junction) = %v, want ErrReparsePoint", err)
	}
	if err := browserlaunch.PrepareBrowserDir(browserJunction, store.FingerprintSpec{}); !errors.Is(err, fssec.ErrReparsePoint) {
		t.Fatalf("PrepareBrowserDir(ProfileBrowserDir junction) = %v, want ErrReparsePoint", err)
	}
	if code := cli.Run([]string{"status"}); code != 1 {
		t.Fatalf("cli.Run(status) with ProfileBrowserDir junction = %d, want 1", code)
	}

	// 4. Interior junction inside RuntimeDir is skipped cleanly even during active tree migration.
	stRuntime := filepath.Join(base, "state-runtime-interior")
	if err := paths.EnsureDirs(cfgOk, stRuntime); err != nil {
		t.Fatal(err)
	}
	runtimeDir := paths.RuntimeDir(stRuntime)
	makeJunction(t, filepath.Join(runtimeDir, "cache-link"), outsideTarget)
	addInheritableEveryoneACE(t, runtimeDir)

	if err := paths.MigrateAndVerifyStartup(cfgOk, stRuntime, nil); err != nil {
		t.Fatalf("MigrateAndVerifyStartup with interior RuntimeDir junction = %v, want nil", err)
	}
	assertStrictPrivateACL(t, runtimeDir, expectedPrincipalStrings(t))

	outsideRep, err := fssec.InspectPrivateACL(outsideKeep)
	if err != nil {
		t.Fatalf("InspectPrivateACL(outsideKeep): %v", err)
	}
	if !hasPrincipal(outsideRep, everyoneSID) {
		t.Fatalf("interior junction target %s should NOT have been altered", outsideKeep)
	}
}

func TestStartupRefusesWhenCredentialVerificationFails(t *testing.T) {
	base := t.TempDir()
	cfgRoot := filepath.Join(base, "cfg")
	stRoot := filepath.Join(base, "state")
	if err := paths.EnsureDirs(cfgRoot, stRoot); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	if err := store.NewEmpty().Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatalf("Store.Save: %v", err)
	}
	setIsolatedProxyctlEnv(t, cfgRoot, stRoot)

	// 1. Credential file verification failure (config.yaml is a directory instead of a regular file).
	cfgYAML := paths.ConfigYAML(stRoot)
	if err := os.MkdirAll(cfgYAML, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := paths.MigrateAndVerifyStartup(cfgRoot, stRoot, nil); err == nil {
		t.Fatalf("MigrateAndVerifyStartup with directory at config.yaml = nil, want failure")
	}
	if err := api.VerifyAndMigrateStartup(); err == nil {
		t.Fatalf("api.VerifyAndMigrateStartup with directory at config.yaml = nil, want failure")
	}
	if err := api.NewServer("127.0.0.1:0").ListenAndServe(); err == nil {
		t.Fatalf("ListenAndServe with invalid credential file = nil, want failure")
	}
	if code := cli.Run([]string{"serve"}); code != 1 {
		t.Fatalf("cli.Run(serve) with invalid credential file = %d, want 1", code)
	}
	if code := cli.Run([]string{"status"}); code != 1 {
		t.Fatalf("cli.Run(status) with invalid credential file = %d, want 1", code)
	}
	if err := os.RemoveAll(cfgYAML); err != nil {
		t.Fatal(err)
	}

	// 2. Credential dir verification failure (ProxyDir replaced by a regular file).
	cfgBadDir := filepath.Join(base, "cfg-bad-dir")
	if err := fssec.EnsurePrivateDir(cfgBadDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ProxyDir(cfgBadDir), []byte("not-a-dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	setIsolatedProxyctlEnv(t, cfgBadDir, stRoot)
	if err := paths.MigrateAndVerifyStartup(cfgBadDir, stRoot, nil); err == nil {
		t.Fatalf("MigrateAndVerifyStartup with regular file at ProxyDir = nil, want failure")
	}
	if code := cli.Run([]string{"status"}); code != 1 {
		t.Fatalf("cli.Run(status) with invalid credential dir = %d, want 1", code)
	}

	// 3. Auxiliary profiles/ non-reparse error warns via warnf without aborting.
	setIsolatedProxyctlEnv(t, cfgRoot, stRoot)
	profID := "prof_0123456789ab"
	profDir := paths.ProfileDir(stRoot, profID)
	if err := fssec.EnsurePrivateDir(profDir); err != nil {
		t.Fatal(err)
	}
	// Replace profiles/<id>/browser with a regular file (non-reparse auxiliary error).
	if err := os.WriteFile(paths.ProfileBrowserDir(stRoot, profID), []byte("not-a-dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	var warnings []string
	warnf := func(format string, args ...any) {
		warnings = append(warnings, fmt.Sprintf(format, args...))
	}
	if err := paths.MigrateAndVerifyStartup(cfgRoot, stRoot, warnf); err != nil {
		t.Fatalf("MigrateAndVerifyStartup with auxiliary profiles/ non-reparse error = %v, want nil", err)
	}
	if len(warnings) == 0 {
		t.Fatalf("expected warning from warnf for auxiliary profiles/ non-reparse error, got none")
	}
	if code := cli.Run([]string{"status"}); code != 0 {
		t.Fatalf("cli.Run(status) with auxiliary profiles/ non-reparse error = %d, want 0", code)
	}
}

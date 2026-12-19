//go:build windows

package winshortcut

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func withTempPrograms(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	prev := programsDirOverride
	programsDirOverride = dir
	t.Cleanup(func() { programsDirOverride = prev })
	return dir
}

func TestEnsureCreatesOwnedStartMenuShortcut(t *testing.T) {
	dir := withTempPrograms(t)
	st, err := Inspect()
	if err != nil || !st.Windows || st.Present {
		t.Fatalf("inspect before: %+v %v", st, err)
	}
	st, err = Ensure()
	if err != nil || !st.Owned || !st.Present || st.Conflict {
		t.Fatalf("ensure: %+v %v", st, err)
	}
	link := filepath.Join(dir, groupName, linkName)
	if _, err := os.Stat(link); err != nil {
		t.Fatal(err)
	}
	exe, err := currentExe()
	if err != nil {
		t.Fatal(err)
	}
	got, err := readLinkTarget(link)
	if err != nil || !samePath(got, exe) {
		t.Fatalf("target %q want %q (%v)", got, exe, err)
	}
	st, err = Ensure()
	if err != nil || !st.Owned {
		t.Fatalf("idempotent ensure: %+v %v", st, err)
	}
}

func TestEnsureRefusesForeignShortcut(t *testing.T) {
	dir := withTempPrograms(t)
	group := filepath.Join(dir, groupName)
	if err := os.MkdirAll(group, 0o755); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(t.TempDir(), "other.exe")
	if err := os.WriteFile(foreign, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(group, linkName)
	if err := writeLink(link, foreign, filepath.Dir(foreign)); err != nil {
		t.Fatal(err)
	}
	st, err := Ensure()
	if err != ErrConflict || !st.Conflict || st.Owned {
		t.Fatalf("must not overwrite foreign shortcut: %+v %v", st, err)
	}
	got, err := readLinkTarget(link)
	if err != nil || !samePath(got, foreign) {
		t.Fatalf("foreign shortcut changed: %q %v", got, err)
	}
	st, err = RemoveOwned()
	if err != ErrNotOwned || !st.Conflict {
		t.Fatalf("must not delete foreign shortcut: %+v %v", st, err)
	}
	if _, err := os.Stat(link); err != nil {
		t.Fatal("foreign shortcut removed")
	}
}

func TestRemoveOwnedDeletesOnlyThisProgram(t *testing.T) {
	dir := withTempPrograms(t)
	if _, err := Ensure(); err != nil {
		t.Fatal(err)
	}
	st, err := RemoveOwned()
	if err != nil || st.Present {
		t.Fatalf("remove: %+v %v", st, err)
	}
	if _, err := os.Stat(filepath.Join(dir, groupName, linkName)); !os.IsNotExist(err) {
		t.Fatal("owned shortcut still present")
	}
}

func TestInspectDoesNotCreateShortcut(t *testing.T) {
	dir := withTempPrograms(t)
	if _, err := Inspect(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, groupName, linkName)); !os.IsNotExist(err) {
		t.Fatal("inspect created a shortcut")
	}
}

func TestSamePathExpandsShortNames(t *testing.T) {
	exe, err := currentExe()
	if err != nil {
		t.Fatal(err)
	}
	ptr, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetShortPathName(ptr, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 {
		t.Skip("short path names unavailable")
	}
	short := windows.UTF16ToString(buf[:n])
	if short == "" || !samePath(short, exe) {
		t.Fatalf("short path %q should match %q", short, exe)
	}
}

func TestProgramsDirIsCurrentUser(t *testing.T) {
	prev := programsDirOverride
	programsDirOverride = ""
	t.Cleanup(func() { programsDirOverride = prev })
	dir, err := userProgramsDir()
	if err != nil {
		t.Fatal(err)
	}
	programData := os.Getenv("ProgramData")
	if programData != "" && underDir(programData, dir) {
		t.Fatalf("Start Menu path %q is under ProgramData; must stay per-user", dir)
	}
}

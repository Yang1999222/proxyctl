package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSanitizeReportFilename(t *testing.T) {
	keep := []string{"proxyctl-audit-prof_0123456789ab-20261218-120000.md", "report.MD", "a.md"}
	for _, n := range keep {
		if got := SanitizeReportFilename(n); got != n {
			t.Fatalf("SanitizeReportFilename(%q)=%q", n, got)
		}
	}
	reject := []string{
		"", "   ", "report.txt", "report", "../evil.md", `..\evil.md`, "sub/evil.md", `sub\evil.md`,
		`C:\evil.md`, "/etc/evil.md", ".hidden.md", "a..md", "NUL.md", "con.md", "COM1.md",
		"name with space.md", strings.Repeat("a", 200) + ".md", "evil\x00.md",
	}
	for _, n := range reject {
		if got := SanitizeReportFilename(n); got != DefaultReportFilename {
			t.Fatalf("SanitizeReportFilename(%q)=%q want default", n, got)
		}
	}
}

func TestWriteReportFileWritesContent(t *testing.T) {
	dir := t.TempDir()
	content := "# proxyctl audit report\n\n- score: **90**/100\n"
	got, err := WriteReportFile(filepath.Join(dir, "report.md"), content)
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(dir, "report.md") {
		t.Fatalf("path=%q", got)
	}
	b, err := os.ReadFile(got)
	if err != nil || string(b) != content {
		t.Fatalf("content=%q err=%v", b, err)
	}

	// Overwrite an existing regular file.
	if _, err := WriteReportFile(got, "v2"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(got); string(b) != "v2" {
		t.Fatalf("overwrite content=%q", b)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("temp files left behind: %v", entries)
	}
}

func TestWriteReportFileForcesMarkdownExtension(t *testing.T) {
	dir := t.TempDir()
	got, err := WriteReportFile(filepath.Join(dir, "report.exe"), "x")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(dir, "report.exe.md") {
		t.Fatalf("path=%q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "report.exe")); !os.IsNotExist(err) {
		t.Fatalf("non-.md target must not be created, stat err=%v", err)
	}
}

func TestWriteReportFileRejectsBadPaths(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub.md"), 0o700); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"empty":       "",
		"relative":    "report.md",
		"dotdot-rel":  filepath.Join("..", "report.md"),
		"nul-byte":    filepath.Join(dir, "a\x00.md"),
		"missing-dir": filepath.Join(dir, "nope", "report.md"),
		"directory":   filepath.Join(dir, "sub.md"),
		"reserved":    filepath.Join(dir, "NUL.md"),
	}
	if runtime.GOOS == "windows" {
		cases["device"] = `\\.\COM1`
		cases["device-long"] = `\\?\C:\x\report.md`
	}
	for name, p := range cases {
		if got, err := WriteReportFile(p, "x"); err == nil {
			t.Fatalf("%s: WriteReportFile(%q) succeeded with %q", name, p, got)
		}
	}
}

func TestWriteReportFileRejectsOversize(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "big.md")
	if _, err := WriteReportFile(target, strings.Repeat("a", MaxReportBytes+1)); err == nil {
		t.Fatal("oversize report must be rejected")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("oversize must not create file, stat err=%v", err)
	}
}

func TestWriteReportFileRejectsSymlinkTarget(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.md")
	if err := os.WriteFile(real, []byte("orig"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.md")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := WriteReportFile(link, "evil"); err == nil {
		t.Fatal("symlink target must be rejected")
	}
	if b, _ := os.ReadFile(real); string(b) != "orig" {
		t.Fatalf("symlink target modified: %q", b)
	}
}

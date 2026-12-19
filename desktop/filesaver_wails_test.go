//go:build wails

package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	desk "github.com/Yang1999222/proxyctl/internal/desktop"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func newTestSaver(t *testing.T, dialog func(context.Context, runtime.SaveDialogOptions) (string, error)) *FileSaver {
	t.Helper()
	s := NewFileSaver()
	s.dialog = dialog
	s.setContext(context.Background())
	return s
}

func TestFileSaverBoundSurfaceIsMinimal(t *testing.T) {
	typ := reflect.TypeOf(&FileSaver{})
	var names []string
	for i := 0; i < typ.NumMethod(); i++ {
		names = append(names, typ.Method(i).Name)
	}
	if !reflect.DeepEqual(names, []string{"SaveAuditReport"}) {
		t.Fatalf("FileSaver exports %v; every exported method is callable from JS", names)
	}
}

func TestFileSaverWritesChosenPath(t *testing.T) {
	dir := t.TempDir()
	var gotOpts runtime.SaveDialogOptions
	s := newTestSaver(t, func(_ context.Context, o runtime.SaveDialogOptions) (string, error) {
		gotOpts = o
		return filepath.Join(dir, "chosen"), nil
	})
	path, err := s.SaveAuditReport("proxyctl-audit-prof_0123456789ab.md", "# report\n")
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "chosen.md") {
		t.Fatalf("path=%q", path)
	}
	if b, _ := os.ReadFile(path); string(b) != "# report\n" {
		t.Fatalf("content=%q", b)
	}
	if gotOpts.DefaultFilename != "proxyctl-audit-prof_0123456789ab.md" {
		t.Fatalf("default filename=%q", gotOpts.DefaultFilename)
	}
	if len(gotOpts.Filters) != 1 || gotOpts.Filters[0].Pattern != "*.md" {
		t.Fatalf("filters=%+v", gotOpts.Filters)
	}
}

func TestFileSaverSanitizesSuggestedName(t *testing.T) {
	var gotName string
	s := newTestSaver(t, func(_ context.Context, o runtime.SaveDialogOptions) (string, error) {
		gotName = o.DefaultFilename
		return "", nil
	})
	if _, err := s.SaveAuditReport(`..\..\Windows\evil.exe`, "x"); err != nil {
		t.Fatal(err)
	}
	if gotName != desk.DefaultReportFilename {
		t.Fatalf("default filename=%q", gotName)
	}
}

func TestFileSaverCancelWritesNothing(t *testing.T) {
	dir := t.TempDir()
	s := newTestSaver(t, func(context.Context, runtime.SaveDialogOptions) (string, error) { return "", nil })
	path, err := s.SaveAuditReport("r.md", "x")
	if err != nil || path != "" {
		t.Fatalf("path=%q err=%v", path, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("cancel wrote files: %v", entries)
	}
}

func TestFileSaverDialogErrorPropagates(t *testing.T) {
	want := errors.New("dialog failed")
	s := newTestSaver(t, func(context.Context, runtime.SaveDialogOptions) (string, error) { return "", want })
	if _, err := s.SaveAuditReport("r.md", "x"); !errors.Is(err, want) {
		t.Fatalf("err=%v", err)
	}
}

func TestFileSaverRejectsBeforeStartupAndOversize(t *testing.T) {
	called := false
	dialog := func(context.Context, runtime.SaveDialogOptions) (string, error) {
		called = true
		return "", nil
	}
	s := NewFileSaver()
	s.dialog = dialog
	if _, err := s.SaveAuditReport("r.md", "x"); err == nil {
		t.Fatal("save before Startup must fail")
	}
	s.setContext(context.Background())
	if _, err := s.SaveAuditReport("r.md", strings.Repeat("a", desk.MaxReportBytes+1)); err == nil {
		t.Fatal("oversize must fail")
	}
	if called {
		t.Fatal("dialog must not open for rejected requests")
	}
}

func TestFileSaverRejectsRelativeDialogPath(t *testing.T) {
	s := newTestSaver(t, func(context.Context, runtime.SaveDialogOptions) (string, error) { return "relative.md", nil })
	if _, err := s.SaveAuditReport("r.md", "x"); err == nil {
		t.Fatal("relative path must be rejected")
	}
}

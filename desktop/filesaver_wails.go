//go:build wails

package desktop

import (
	"context"
	"errors"
	"strings"
	"sync"

	desk "github.com/Yang1999222/proxyctl/internal/desktop"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// FileSaver is the only Go object bound to the Wails frontend; every exported
// method on it is callable from JS, so keep its surface minimal.
type FileSaver struct {
	mu     sync.RWMutex
	ctx    context.Context
	dialog func(context.Context, runtime.SaveDialogOptions) (string, error)
}

func NewFileSaver() *FileSaver {
	return &FileSaver{dialog: runtime.SaveFileDialog}
}

func (s *FileSaver) setContext(ctx context.Context) {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
}

// SaveAuditReport shows a native save dialog and writes markdown to the chosen
// path. It returns the written path, or "" when the user cancels.
func (s *FileSaver) SaveAuditReport(filename, markdown string) (string, error) {
	if len(markdown) > desk.MaxReportBytes {
		return "", errors.New("报告过大，拒绝保存")
	}
	s.mu.RLock()
	ctx, dialog := s.ctx, s.dialog
	s.mu.RUnlock()
	if ctx == nil || dialog == nil {
		return "", errors.New("桌面窗口尚未就绪")
	}
	path, err := dialog(ctx, runtime.SaveDialogOptions{
		Title:                "保存审计报告",
		DefaultFilename:      desk.SanitizeReportFilename(filename),
		CanCreateDirectories: true,
		Filters:              []runtime.FileFilter{{DisplayName: "Markdown (*.md)", Pattern: "*.md"}},
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(path) == "" {
		return "", nil
	}
	return desk.WriteReportFile(path, markdown)
}

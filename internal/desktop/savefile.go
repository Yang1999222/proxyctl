package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/fssec"
)

// MaxReportBytes bounds what the desktop save bridge will write.
const MaxReportBytes = 4 << 20

// DefaultReportFilename is suggested when the frontend-provided name is unusable.
const DefaultReportFilename = "proxyctl-audit.md"

var reportNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

var windowsReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// SanitizeReportFilename returns name if it is a plain *.md base name, else DefaultReportFilename.
func SanitizeReportFilename(name string) string {
	name = strings.TrimSpace(name)
	if !reportNameRe.MatchString(name) || strings.Contains(name, "..") || !strings.EqualFold(filepath.Ext(name), ".md") {
		return DefaultReportFilename
	}
	if isReservedBaseName(name) {
		return DefaultReportFilename
	}
	return name
}

func isReservedBaseName(name string) bool {
	stem := strings.ToUpper(strings.TrimSpace(name))
	if i := strings.Index(stem, "."); i >= 0 {
		stem = stem[:i]
	}
	return windowsReservedNames[stem]
}

// WriteReportFile writes content to the user-chosen absolute path, forcing a .md
// extension and refusing device paths, directories and reparse points. It returns
// the final path written.
func WriteReportFile(path, content string) (string, error) {
	if len(content) > MaxReportBytes {
		return "", fmt.Errorf("报告过大（%d 字节，上限 %d）", len(content), MaxReportBytes)
	}
	p := strings.TrimSpace(path)
	if p == "" || strings.ContainsRune(p, 0) {
		return "", errors.New("保存路径无效")
	}
	if strings.HasPrefix(p, `\\.\`) || strings.HasPrefix(p, `\\?\`) || strings.HasPrefix(p, `//./`) || strings.HasPrefix(p, `//?/`) {
		return "", errors.New("不支持设备路径")
	}
	if !filepath.IsAbs(p) {
		return "", errors.New("保存路径必须为绝对路径")
	}
	p = filepath.Clean(p)
	if !strings.EqualFold(filepath.Ext(p), ".md") {
		p += ".md"
	}
	if isReservedBaseName(filepath.Base(p)) {
		return "", errors.New("文件名为系统保留名称")
	}

	dir := filepath.Dir(p)
	di, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("保存目录不可用：%w", err)
	}
	if !di.IsDir() {
		return "", errors.New("保存目录不是文件夹")
	}
	if err := fssec.RejectReparsePoint(p); err != nil {
		return "", err
	}
	if fi, err := os.Lstat(p); err == nil && !fi.Mode().IsRegular() {
		return "", errors.New("目标已存在且不是普通文件")
	}

	tmp, err := os.CreateTemp(dir, ".proxyctl-report-*.tmp")
	if err != nil {
		return "", fmt.Errorf("创建临时文件失败：%w", err)
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("写入报告失败：%w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("写入报告失败：%w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("写入报告失败：%w", err)
	}
	if err := os.Rename(tmpName, p); err != nil {
		return "", fmt.Errorf("保存报告失败：%w", err)
	}
	committed = true
	return p, nil
}

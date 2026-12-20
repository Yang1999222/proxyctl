package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Yang1999222/proxyctl/internal/fssec"
)

const (
	MaxAIRunRecords     = 200
	MaxAIRunRecordBytes = 240
	aiRunRecordsVersion = 1

	AIRunKindPreflight     = "preflight"
	AIRunKindBlockedLaunch = "blocked_launch"
	AIRunKindStart         = "start"

	AIRunStatusOK      = "ok"
	AIRunStatusBlocked = "blocked"
)

var (
	aiRunRecordsMu  sync.Mutex
	aiRunEmailRe    = regexp.MustCompile(`(?i)[A-Z0-9._%+\-]+@[A-Z0-9.\-]+\.[A-Z]{2,}`)
	aiRunIPv4Re     = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	aiRunIPv6Re     = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{0,4}:){2,7}[0-9a-f]{0,4}\b`)
	aiRunWinPathRe  = regexp.MustCompile(`(?i)(?:[a-z]:[\\/]|\\\\)[^\s]+`)
	aiRunUnixPathRe = regexp.MustCompile(`(?:/(?:home|Users|var|tmp|opt|usr|private|AppData)[^\s]*)`)
)

// AIRunRecord is a local, redacted AI-account run event.
// It never stores credentials, email, tokens, full IPs, or filesystem paths.
type AIRunRecord struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Status      string    `json:"status"`
	Title       string    `json:"title"`
	Reason      string    `json:"reason,omitempty"`
	AccountID   string    `json:"account_id,omitempty"`
	AccountName string    `json:"account_name,omitempty"`
	ProfileName string    `json:"profile_name,omitempty"`
	ChainName   string    `json:"chain_name,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type aiRunRecordFile struct {
	Version int           `json:"version"`
	Records []AIRunRecord `json:"records"`
}

// NewAIRunRecordID generates a random record id matching ^run_[0-9a-f]{12}$.
func NewAIRunRecordID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "run_" + hex.EncodeToString(b)
}

func ValidAIRunRecordID(id string) bool {
	if len(id) != 16 || !strings.HasPrefix(id, "run_") {
		return false
	}
	for i := 4; i < len(id); i++ {
		c := id[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// SanitizeAIRunText strips credentials-looking tokens, emails, full IPs, and local paths.
func SanitizeAIRunText(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = aiRunEmailRe.ReplaceAllString(s, "[redacted]")
	s = aiRunWinPathRe.ReplaceAllString(s, "[redacted]")
	s = aiRunUnixPathRe.ReplaceAllString(s, "[redacted]")
	s = aiRunIPv4Re.ReplaceAllStringFunc(s, func(m string) string {
		if _, err := netip.ParseAddr(m); err != nil {
			return m
		}
		return "[redacted]"
	})
	s = aiRunIPv6Re.ReplaceAllStringFunc(s, func(m string) string {
		if strings.Count(m, ":") < 2 {
			return m
		}
		if _, err := netip.ParseAddr(m); err != nil {
			return m
		}
		return "[redacted]"
	})
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > MaxAIRunRecordBytes {
		s = s[:MaxAIRunRecordBytes]
	}
	return s
}

func normalizeAIRunKind(kind string) (string, error) {
	switch strings.TrimSpace(kind) {
	case AIRunKindPreflight, AIRunKindBlockedLaunch, AIRunKindStart:
		return strings.TrimSpace(kind), nil
	default:
		return "", fmt.Errorf("不支持的运行记录类型：%q", kind)
	}
}

func normalizeAIRunStatus(status string) (string, error) {
	switch strings.TrimSpace(status) {
	case AIRunStatusOK, AIRunStatusBlocked:
		return strings.TrimSpace(status), nil
	default:
		return "", fmt.Errorf("不支持的运行记录状态：%q", status)
	}
}

func sanitizeAIRunRecord(in AIRunRecord) (AIRunRecord, error) {
	kind, err := normalizeAIRunKind(in.Kind)
	if err != nil {
		return AIRunRecord{}, err
	}
	status, err := normalizeAIRunStatus(in.Status)
	if err != nil {
		return AIRunRecord{}, err
	}
	title := SanitizeAIRunText(in.Title)
	if title == "" {
		return AIRunRecord{}, errors.New("运行记录标题无效")
	}
	out := AIRunRecord{
		ID:          strings.TrimSpace(in.ID),
		Kind:        kind,
		Status:      status,
		Title:       title,
		Reason:      SanitizeAIRunText(in.Reason),
		AccountID:   strings.TrimSpace(in.AccountID),
		AccountName: SanitizeAIRunText(in.AccountName),
		ProfileName: SanitizeAIRunText(in.ProfileName),
		ChainName:   SanitizeAIRunText(in.ChainName),
		CreatedAt:   in.CreatedAt.UTC(),
	}
	if out.ID == "" {
		out.ID = NewAIRunRecordID()
	}
	if !ValidAIRunRecordID(out.ID) {
		return AIRunRecord{}, fmt.Errorf("运行记录 ID 无效：%q", out.ID)
	}
	if out.AccountID != "" && !ValidAIAccountID(out.AccountID) {
		return AIRunRecord{}, fmt.Errorf("运行记录账号 ID 无效：%q", out.AccountID)
	}
	if out.CreatedAt.IsZero() {
		out.CreatedAt = time.Now().UTC()
	}
	return out, nil
}

// LoadAIRunRecords reads the local redacted run log. Missing file → empty list.
func LoadAIRunRecords(stateRoot string) ([]AIRunRecord, error) {
	if strings.TrimSpace(stateRoot) == "" {
		return nil, errors.New("stateRoot 不能为空")
	}
	aiRunRecordsMu.Lock()
	defer aiRunRecordsMu.Unlock()
	return loadAIRunRecordsLocked(stateRoot)
}

func aiRunRecordsPath(stateRoot string) string {
	return filepath.Join(stateRoot, "ai-run-records.json")
}

func loadAIRunRecordsLocked(stateRoot string) ([]AIRunRecord, error) {
	path := aiRunRecordsPath(stateRoot)
	b, err := readFileRetry(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []AIRunRecord{}, nil
		}
		return nil, err
	}
	var file aiRunRecordFile
	if err := json.Unmarshal(b, &file); err != nil {
		return nil, fmt.Errorf("ai-run-records.json 无效：%w", err)
	}
	out := make([]AIRunRecord, 0, len(file.Records))
	for _, rec := range file.Records {
		clean, err := sanitizeAIRunRecord(rec)
		if err != nil {
			continue
		}
		out = append(out, clean)
	}
	return out, nil
}

// AppendAIRunRecord sanitizes and appends one local run event, keeping the newest MaxAIRunRecords.
func AppendAIRunRecord(stateRoot string, rec AIRunRecord) error {
	if strings.TrimSpace(stateRoot) == "" {
		return errors.New("stateRoot 不能为空")
	}
	clean, err := sanitizeAIRunRecord(rec)
	if err != nil {
		return err
	}
	aiRunRecordsMu.Lock()
	defer aiRunRecordsMu.Unlock()
	existing, err := loadAIRunRecordsLocked(stateRoot)
	if err != nil {
		return err
	}
	existing = append(existing, clean)
	if len(existing) > MaxAIRunRecords {
		existing = existing[len(existing)-MaxAIRunRecords:]
	}
	if err := fssec.EnsurePrivateDir(stateRoot); err != nil {
		return err
	}
	b, err := json.MarshalIndent(aiRunRecordFile{Version: aiRunRecordsVersion, Records: existing}, "", "  ")
	if err != nil {
		return err
	}
	return WriteBytes(aiRunRecordsPath(stateRoot), append(b, '\n'))
}

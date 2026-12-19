package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	MaxAIAccounts          = 64
	MaxAIAccountNameBytes  = 100
	MaxAIAccountNotesBytes = 500
	MaxAIAccountPlanBytes  = 40

	AIAccountPlatformClaude  = "claude"
	AIAccountPlatformChatGPT = "chatgpt"
	AIAccountPlatformGemini  = "gemini"
	AIAccountPlatformCursor  = "cursor"
	AIAccountPlatformOther   = "other"

	AIAccountLaunchBrowser       = "browser"
	AIAccountLaunchClaudeDesktop = "claude_desktop"
	AIAccountLaunchClaudeCode    = "claude_code"

	// AIAccountLoginStatusClientConfirm is the only login status proxyctl reports.
	// Official client login is confirmed inside the client; proxyctl never inspects it.
	AIAccountLoginStatusClientConfirm = "client_confirm"
)

// AIAccount is a local identifier for an AI subscription bound to an isolated profile.
// It never stores official login tokens, passwords, or API keys.
type AIAccount struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Platform     string    `json:"platform"`
	Plan         string    `json:"plan,omitempty"`
	Notes        string    `json:"notes,omitempty"`
	ProfileID    string    `json:"profile_id,omitempty"`
	LaunchMethod string    `json:"launch_method"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// AIAccountPublic is the API projection of AIAccount. It contains no credentials.
type AIAccountPublic struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Platform     string    `json:"platform"`
	Plan         string    `json:"plan,omitempty"`
	Notes        string    `json:"notes,omitempty"`
	ProfileID    string    `json:"profile_id,omitempty"`
	ProfileName  string    `json:"profile_name,omitempty"`
	ProfileBound bool      `json:"profile_bound"`
	ChainID      string    `json:"chain_id,omitempty"`
	ChainName    string    `json:"chain_name,omitempty"`
	ChainValid   bool      `json:"chain_valid"`
	LaunchMethod string    `json:"launch_method"`
	LaunchReady  bool      `json:"launch_ready"`
	LoginStatus  string    `json:"login_status"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ValidAIAccountID reports whether id strictly matches ^acct_[0-9a-f]{12}$.
func ValidAIAccountID(id string) bool {
	if len(id) != 17 || !strings.HasPrefix(id, "acct_") {
		return false
	}
	for i := 5; i < len(id); i++ {
		c := id[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// NewAIAccountID generates a random account id matching ^acct_[0-9a-f]{12}$.
func NewAIAccountID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "acct_" + hex.EncodeToString(b)
}

func NormalizeAIAccountPlatform(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", AIAccountPlatformOther:
		return AIAccountPlatformOther, nil
	case AIAccountPlatformClaude:
		return AIAccountPlatformClaude, nil
	case AIAccountPlatformChatGPT, "openai":
		return AIAccountPlatformChatGPT, nil
	case AIAccountPlatformGemini, "google":
		return AIAccountPlatformGemini, nil
	case AIAccountPlatformCursor:
		return AIAccountPlatformCursor, nil
	default:
		return "", fmt.Errorf("不支持的平台：%q", raw)
	}
}

func NormalizeAIAccountLaunchMethod(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", AIAccountLaunchBrowser:
		return AIAccountLaunchBrowser, nil
	case AIAccountLaunchClaudeDesktop:
		return AIAccountLaunchClaudeDesktop, nil
	case AIAccountLaunchClaudeCode:
		return AIAccountLaunchClaudeCode, nil
	default:
		return "", fmt.Errorf("不支持的启动方式：%q", raw)
	}
}

func (s Store) FindAIAccount(id string) (AIAccount, int, bool) {
	id = strings.TrimSpace(id)
	for i, a := range s.AIAccounts {
		if a.ID == id {
			return a, i, true
		}
	}
	return AIAccount{}, -1, false
}

func (s Store) ValidateAIAccounts() error {
	if len(s.AIAccounts) > MaxAIAccounts {
		return fmt.Errorf("AI 账号数量超过上限 %d", MaxAIAccounts)
	}
	seenIDs := make(map[string]bool, len(s.AIAccounts))
	seenNames := make(map[string]bool, len(s.AIAccounts))
	for i, a := range s.AIAccounts {
		if !ValidAIAccountID(a.ID) {
			return fmt.Errorf("AI 账号 #%d 的 ID 无效", i+1)
		}
		if seenIDs[a.ID] {
			return fmt.Errorf("AI 账号 ID 重复：%s", a.ID)
		}
		seenIDs[a.ID] = true
		name := strings.TrimSpace(a.Name)
		if name == "" || len(name) > MaxAIAccountNameBytes {
			return fmt.Errorf("AI 账号 %s 的名称无效", a.ID)
		}
		if seenNames[name] {
			return fmt.Errorf("AI 账号名称已存在：%s", name)
		}
		seenNames[name] = true
		if _, err := NormalizeAIAccountPlatform(a.Platform); err != nil {
			return err
		}
		if _, err := NormalizeAIAccountLaunchMethod(a.LaunchMethod); err != nil {
			return err
		}
		if a.ProfileID != "" {
			if !ValidProfileID(a.ProfileID) {
				return fmt.Errorf("AI 账号 %s 绑定的环境 ID 无效", a.ID)
			}
			if _, _, ok := s.FindProfile(a.ProfileID); !ok {
				return fmt.Errorf("AI 账号 %s 绑定的环境不存在：%s", a.ID, a.ProfileID)
			}
		}
	}
	return nil
}

func (s *Store) migrateLoadedAIAccounts() error {
	for i := range s.AIAccounts {
		a := &s.AIAccounts[i]
		platform, err := NormalizeAIAccountPlatform(a.Platform)
		if err != nil {
			return fmt.Errorf("AI 账号 %s 无法迁移：%w", a.ID, err)
		}
		a.Platform = platform
		method, err := NormalizeAIAccountLaunchMethod(a.LaunchMethod)
		if err != nil {
			return fmt.Errorf("AI 账号 %s 无法迁移：%w", a.ID, err)
		}
		a.LaunchMethod = method
	}
	return s.ValidateAIAccounts()
}

func (s Store) RedactAIAccount(a AIAccount) AIAccountPublic {
	out := AIAccountPublic{
		ID:           a.ID,
		Name:         a.Name,
		Platform:     a.Platform,
		Plan:         a.Plan,
		Notes:        a.Notes,
		ProfileID:    a.ProfileID,
		LaunchMethod: a.LaunchMethod,
		LaunchReady:  a.LaunchMethod == AIAccountLaunchBrowser && a.ProfileID != "",
		LoginStatus:  AIAccountLoginStatusClientConfirm,
		CreatedAt:    a.CreatedAt,
		UpdatedAt:    a.UpdatedAt,
	}
	if a.ProfileID != "" {
		if p, _, ok := s.FindProfile(a.ProfileID); ok {
			out.ProfileBound = true
			out.ProfileName = p.Name
			out.ChainID = p.ChainID
			if strings.TrimSpace(p.ChainID) != "" {
				_, ch, err := s.ResolveProfileChainHops(p.ChainID)
				out.ChainName = ch.Name
				out.ChainValid = err == nil
			}
		} else {
			out.LaunchReady = false
		}
	}
	return out
}

func validateAIAccountInput(in AIAccount) (AIAccount, error) {
	if strings.ContainsAny(in.Name, "\r\n\x00") {
		return AIAccount{}, errors.New("账号名称不得包含换行或控制字符")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > MaxAIAccountNameBytes {
		return AIAccount{}, fmt.Errorf("账号名称须为 1–%d 字节", MaxAIAccountNameBytes)
	}
	notes := strings.TrimSpace(in.Notes)
	if strings.ContainsAny(notes, "\x00") || len(notes) > MaxAIAccountNotesBytes {
		return AIAccount{}, fmt.Errorf("备注长度不能超过 %d 字节", MaxAIAccountNotesBytes)
	}
	plan := strings.TrimSpace(in.Plan)
	if strings.ContainsAny(plan, "\r\n\x00") || len(plan) > MaxAIAccountPlanBytes {
		return AIAccount{}, fmt.Errorf("订阅套餐不能超过 %d 字节", MaxAIAccountPlanBytes)
	}
	platform, err := NormalizeAIAccountPlatform(in.Platform)
	if err != nil {
		return AIAccount{}, err
	}
	method, err := NormalizeAIAccountLaunchMethod(in.LaunchMethod)
	if err != nil {
		return AIAccount{}, err
	}
	profileID := strings.TrimSpace(in.ProfileID)
	if profileID != "" && !ValidProfileID(profileID) {
		return AIAccount{}, fmt.Errorf("无效的环境 ID：%q", profileID)
	}
	return AIAccount{
		Name:         name,
		Platform:     platform,
		Plan:         plan,
		Notes:        notes,
		ProfileID:    profileID,
		LaunchMethod: method,
	}, nil
}

// CreateAIAccount validates input, assigns ID, and appends the account.
func (s *Store) CreateAIAccount(in AIAccount) (AIAccount, error) {
	if len(s.AIAccounts) >= MaxAIAccounts {
		return AIAccount{}, fmt.Errorf("最多支持 %d 个 AI 账号", MaxAIAccounts)
	}
	norm, err := validateAIAccountInput(in)
	if err != nil {
		return AIAccount{}, err
	}
	for _, existing := range s.AIAccounts {
		if existing.Name == norm.Name {
			return AIAccount{}, fmt.Errorf("账号名称已存在：%s", norm.Name)
		}
	}
	if norm.ProfileID != "" {
		if _, _, ok := s.FindProfile(norm.ProfileID); !ok {
			return AIAccount{}, fmt.Errorf("隔离环境不存在：%s", norm.ProfileID)
		}
	}
	now := time.Now().UTC()
	norm.ID = NewAIAccountID()
	norm.CreatedAt = now
	norm.UpdatedAt = now
	s.AIAccounts = append(s.AIAccounts, norm)
	return norm, nil
}

// UpdateAIAccount replaces mutable fields of an existing account.
func (s *Store) UpdateAIAccount(id string, in AIAccount) (AIAccount, error) {
	cur, idx, ok := s.FindAIAccount(id)
	if !ok {
		return AIAccount{}, fmt.Errorf("AI 账号不存在：%s", id)
	}
	norm, err := validateAIAccountInput(in)
	if err != nil {
		return AIAccount{}, err
	}
	for i, existing := range s.AIAccounts {
		if i != idx && existing.Name == norm.Name {
			return AIAccount{}, fmt.Errorf("账号名称已存在：%s", norm.Name)
		}
	}
	if norm.ProfileID != "" {
		if _, _, ok := s.FindProfile(norm.ProfileID); !ok {
			return AIAccount{}, fmt.Errorf("隔离环境不存在：%s", norm.ProfileID)
		}
	}
	norm.ID = cur.ID
	norm.CreatedAt = cur.CreatedAt
	norm.UpdatedAt = time.Now().UTC()
	s.AIAccounts[idx] = norm
	return norm, nil
}

// DeleteAIAccount removes an account by ID. Bound profiles are left intact.
func (s *Store) DeleteAIAccount(id string) (AIAccount, error) {
	a, idx, ok := s.FindAIAccount(id)
	if !ok {
		return AIAccount{}, fmt.Errorf("AI 账号不存在：%s", id)
	}
	s.AIAccounts = append(s.AIAccounts[:idx], s.AIAccounts[idx+1:]...)
	return a, nil
}

// UnbindAIAccountsFromProfile clears profile_id on accounts bound to the deleted profile.
func (s *Store) UnbindAIAccountsFromProfile(profileID string) {
	now := time.Now().UTC()
	for i := range s.AIAccounts {
		if s.AIAccounts[i].ProfileID == profileID {
			s.AIAccounts[i].ProfileID = ""
			s.AIAccounts[i].UpdatedAt = now
		}
	}
}

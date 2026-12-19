package store

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Yang1999222/proxyctl/internal/fssec"
)

var recordExitEventMu sync.Mutex

const (
	ExitHistoryRetention   = 48 * time.Hour
	exitIPSaltBytes        = 32
	exitIPSaltFileName     = "exit-ip.salt"
	exitHistoryFileName    = "exit-history.json"
	preResetExitsFileName  = "pre-reset-exits.json"
)

// ExitHistoryEvent is one salted egress observation (no plaintext IP).
type ExitHistoryEvent struct {
	At         time.Time `json:"at"`
	IPHMAC     string    `json:"ip_hmac"` // hex HMAC-SHA256
	Country    string    `json:"country,omitempty"`
	AnchorMode string    `json:"anchor_mode,omitempty"`
}

type exitHistoryFile struct {
	Events []ExitHistoryEvent `json:"events"`
}

type preResetExitsFile struct {
	CapturedAt time.Time          `json:"captured_at"`
	Events     []ExitHistoryEvent `json:"events"`
}

// ExitCollision describes a hash match against another profile's 48h history
// or this profile's pre-reset snapshot.
type ExitCollision struct {
	Kind      string // "other_profile" | "pre_reset"
	ProfileID string `json:"profile_id,omitempty"`
	At        time.Time
	Country   string `json:"country,omitempty"`
}

// ExitCollisionResult is the outcome of CheckExitCollision.
type ExitCollisionResult struct {
	Hash       string
	Collisions []ExitCollision
}

// HasCollision reports whether any collision was found.
func (r ExitCollisionResult) HasCollision() bool {
	return len(r.Collisions) > 0
}

// CollisionDecision is the product policy outcome for a collision.
type CollisionDecision string

const (
	CollisionOK      CollisionDecision = "ok"
	CollisionWarn    CollisionDecision = "warn"
	CollisionBlocked CollisionDecision = "blocked"
)

// DecideExitCollision applies exit_policy.strict_ip_collision (default warn).
func DecideExitCollision(ep ExitPolicy, res ExitCollisionResult) CollisionDecision {
	if !res.HasCollision() {
		return CollisionOK
	}
	if ep.StrictIPCollision {
		return CollisionBlocked
	}
	return CollisionWarn
}

func exitIPSaltPath(stateRoot string) string {
	return filepath.Join(stateRoot, exitIPSaltFileName)
}

func exitHistoryPath(stateRoot, profileID string) string {
	return filepath.Join(stateRoot, "profiles", profileID, exitHistoryFileName)
}

func preResetExitsPath(stateRoot, profileID string) string {
	return filepath.Join(stateRoot, "profiles", profileID, preResetExitsFileName)
}

// EnsureExitIPSalt loads or creates the store-wide HMAC salt (0600). Never log/return via API.
func EnsureExitIPSalt(stateRoot string) ([]byte, error) {
	if strings.TrimSpace(stateRoot) == "" {
		return nil, errors.New("stateRoot 不能为空")
	}
	if err := fssec.EnsurePrivateDir(stateRoot); err != nil {
		return nil, err
	}
	path := exitIPSaltPath(stateRoot)
	b, err := readFileRetry(path)
	if err == nil {
		if len(b) < 16 {
			return nil, errors.New("exit-ip.salt 过短或已损坏")
		}
		return b, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	salt := make([]byte, exitIPSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	if err := WriteBytes(path, salt); err != nil {
		return nil, err
	}
	return salt, nil
}

// NormalizeEgressIP parses and Unmap()'s an IP for hashing.
func NormalizeEgressIP(raw string) (string, error) {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil || !addr.IsValid() {
		return "", fmt.Errorf("无效出口 IP：%q", raw)
	}
	return addr.Unmap().String(), nil
}

// HashEgressIP returns hex(HMAC-SHA256(salt, normalizedIP)).
func HashEgressIP(salt []byte, rawIP string) (string, error) {
	if len(salt) < 16 {
		return "", errors.New("salt 无效")
	}
	ip, err := NormalizeEgressIP(rawIP)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, salt)
	_, _ = mac.Write([]byte(ip))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func quarantineCorrupt(path string) {
	ts := time.Now().UTC().Format("20060102T150405")
	_ = os.Rename(path, path+".corrupted."+ts+".bak")
}

func loadExitHistoryFile(path string) (exitHistoryFile, error) {
	b, err := readFileRetry(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return exitHistoryFile{}, nil
		}
		return exitHistoryFile{}, err
	}
	var f exitHistoryFile
	if err := json.Unmarshal(b, &f); err != nil {
		quarantineCorrupt(path)
		return exitHistoryFile{}, fmt.Errorf("exit-history.json 损坏已隔离：%w", err)
	}
	return f, nil
}

func saveExitHistoryFile(stateRoot, profileID string, f exitHistoryFile) error {
	dir := filepath.Join(stateRoot, "profiles", profileID)
	if err := fssec.EnsurePrivateDir(dir); err != nil {
		return err
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return WriteBytes(exitHistoryPath(stateRoot, profileID), append(b, '\n'))
}

func pruneExitEvents(events []ExitHistoryEvent, now time.Time) []ExitHistoryEvent {
	cut := now.UTC().Add(-ExitHistoryRetention)
	out := make([]ExitHistoryEvent, 0, len(events))
	for _, e := range events {
		if e.At.IsZero() || e.IPHMAC == "" {
			continue
		}
		if e.At.UTC().Before(cut) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// RecordExitEvent appends a salted egress observation and prunes entries older than 48h.
// Does not store plaintext IP. Does not clear history on profile reset.
func RecordExitEvent(stateRoot, profileID, rawIP, country, anchorMode string, now time.Time) (ExitHistoryEvent, error) {
	recordExitEventMu.Lock()
	defer recordExitEventMu.Unlock()

	if !ValidProfileID(profileID) {
		return ExitHistoryEvent{}, fmt.Errorf("无效的环境 ID：%q", profileID)
	}
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	salt, err := EnsureExitIPSalt(stateRoot)
	if err != nil {
		return ExitHistoryEvent{}, err
	}
	hash, err := HashEgressIP(salt, rawIP)
	if err != nil {
		return ExitHistoryEvent{}, err
	}
	ev := ExitHistoryEvent{
		At:         now,
		IPHMAC:     hash,
		Country:    strings.ToUpper(strings.TrimSpace(country)),
		AnchorMode: strings.ToLower(strings.TrimSpace(anchorMode)),
	}
	f, err := loadExitHistoryFile(exitHistoryPath(stateRoot, profileID))
	if err != nil {
		return ExitHistoryEvent{}, err
	}
	f.Events = append(pruneExitEvents(f.Events, now), ev)
	if err := saveExitHistoryFile(stateRoot, profileID, f); err != nil {
		return ExitHistoryEvent{}, err
	}
	return ev, nil
}

// SnapshotPreResetExits copies the current 48h history into pre-reset-exits.json
// before browser-dir reset. exit-history.json is left intact.
func SnapshotPreResetExits(stateRoot, profileID string, now time.Time) error {
	if !ValidProfileID(profileID) {
		return fmt.Errorf("无效的环境 ID：%q", profileID)
	}
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	f, err := loadExitHistoryFile(exitHistoryPath(stateRoot, profileID))
	if err != nil {
		return err
	}
	events := pruneExitEvents(f.Events, now)
	dir := filepath.Join(stateRoot, "profiles", profileID)
	if err := fssec.EnsurePrivateDir(dir); err != nil {
		return err
	}
	snap := preResetExitsFile{CapturedAt: now, Events: events}
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	return WriteBytes(preResetExitsPath(stateRoot, profileID), append(b, '\n'))
}

func loadPreResetExits(stateRoot, profileID string) (preResetExitsFile, error) {
	path := preResetExitsPath(stateRoot, profileID)
	b, err := readFileRetry(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return preResetExitsFile{}, nil
		}
		return preResetExitsFile{}, err
	}
	var f preResetExitsFile
	if err := json.Unmarshal(b, &f); err != nil {
		quarantineCorrupt(path)
		return preResetExitsFile{}, fmt.Errorf("pre-reset-exits.json 损坏已隔离：%w", err)
	}
	return f, nil
}

// CheckExitCollision compares rawIP's HMAC against other profiles' 48h history
// and this profile's pre-reset snapshot. Never returns plaintext IP or salt.
func CheckExitCollision(stateRoot, profileID, rawIP string, now time.Time) (ExitCollisionResult, error) {
	var out ExitCollisionResult
	if !ValidProfileID(profileID) {
		return out, fmt.Errorf("无效的环境 ID：%q", profileID)
	}
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	salt, err := EnsureExitIPSalt(stateRoot)
	if err != nil {
		return out, err
	}
	hash, err := HashEgressIP(salt, rawIP)
	if err != nil {
		return out, err
	}
	out.Hash = hash

	profilesRoot := filepath.Join(stateRoot, "profiles")
	entries, err := os.ReadDir(profilesRoot)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return out, err
	}
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		otherID := ent.Name()
		if !ValidProfileID(otherID) || otherID == profileID {
			continue
		}
		f, err := loadExitHistoryFile(exitHistoryPath(stateRoot, otherID))
		if err != nil {
			return out, fmt.Errorf("环境 %s：%w", otherID, err)
		}
		for _, e := range pruneExitEvents(f.Events, now) {
			if hmac.Equal([]byte(e.IPHMAC), []byte(hash)) {
				out.Collisions = append(out.Collisions, ExitCollision{
					Kind:      "other_profile",
					ProfileID: otherID,
					At:        e.At,
					Country:   e.Country,
				})
			}
		}
	}

	pre, err := loadPreResetExits(stateRoot, profileID)
	if err != nil {
		return out, err
	}
	for _, e := range pruneExitEvents(pre.Events, now) {
		if hmac.Equal([]byte(e.IPHMAC), []byte(hash)) {
			out.Collisions = append(out.Collisions, ExitCollision{
				Kind:    "pre_reset",
				At:      e.At,
				Country: e.Country,
			})
		}
	}
	return out, nil
}

// ExitHistorySurvivesReset is documented behavior: ResetProfileData only removes
// the browser/ subdirectory; exit-history.json and salt must remain.
func ExitHistoryPathForTest(stateRoot, profileID string) string {
	return exitHistoryPath(stateRoot, profileID)
}

// PreResetExitsPathForTest exposes the pre-reset path for tests.
func PreResetExitsPathForTest(stateRoot, profileID string) string {
	return preResetExitsPath(stateRoot, profileID)
}

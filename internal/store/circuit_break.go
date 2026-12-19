package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/fssec"
)

// CircuitBreakState is fail-closed lockout state for a profile (sidecar file,
// not stored inside sources.json). See docs/P8-DESIGN.md §7.
type CircuitBreakState struct {
	Active       bool        `json:"active"`
	TriggeredAt  time.Time   `json:"triggered_at,omitempty"`
	Violation    string      `json:"violation,omitempty"`
	Reason       string      `json:"reason,omitempty"`
	ObservedExit *ExitAnchor `json:"observed_exit,omitempty"`
}

// IsCircuitBroken reports whether the profile is under an active circuit break.
func (p BrowserProfile) IsCircuitBroken() bool {
	return p.CircuitBreak != nil && p.CircuitBreak.Active
}

// LoadCircuitBreak reads profiles/<id>/circuit-break.json.
// Missing file → (nil, nil). Corrupted JSON → error (fail-closed).
func LoadCircuitBreak(stateRoot, profileID string) (*CircuitBreakState, error) {
	if !ValidProfileID(profileID) {
		return nil, fmt.Errorf("无效的环境 ID：%q", profileID)
	}
	path := circuitBreakPath(stateRoot, profileID)
	b, err := readFileRetry(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var st CircuitBreakState
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, fmt.Errorf("circuit-break.json 无效：%w", err)
	}
	if !st.Active {
		return nil, nil
	}
	st.Violation = strings.TrimSpace(st.Violation)
	st.Reason = strings.TrimSpace(st.Reason)
	if st.ObservedExit != nil {
		if err := NormalizeExitAnchor(st.ObservedExit); err != nil {
			return nil, fmt.Errorf("circuit-break observed_exit：%w", err)
		}
	}
	return &st, nil
}

// SaveCircuitBreak writes an active circuit-break sidecar (0600).
func SaveCircuitBreak(stateRoot, profileID string, st CircuitBreakState) error {
	if !ValidProfileID(profileID) {
		return fmt.Errorf("无效的环境 ID：%q", profileID)
	}
	if !st.Active {
		return ClearCircuitBreak(stateRoot, profileID)
	}
	st.Violation = strings.TrimSpace(st.Violation)
	st.Reason = strings.TrimSpace(st.Reason)
	if st.TriggeredAt.IsZero() {
		st.TriggeredAt = time.Now().UTC()
	}
	if st.ObservedExit != nil {
		if err := NormalizeExitAnchor(st.ObservedExit); err != nil {
			return err
		}
	}
	dir := filepath.Join(stateRoot, "profiles", profileID)
	if err := fssec.EnsurePrivateDir(dir); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return WriteBytes(circuitBreakPath(stateRoot, profileID), append(b, '\n'))
}

// ClearCircuitBreak removes the sidecar (manual unlock path).
func ClearCircuitBreak(stateRoot, profileID string) error {
	if !ValidProfileID(profileID) {
		return fmt.Errorf("无效的环境 ID：%q", profileID)
	}
	err := removeRetry(circuitBreakPath(stateRoot, profileID))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func circuitBreakPath(stateRoot, profileID string) string {
	return filepath.Join(stateRoot, "profiles", profileID, "circuit-break.json")
}

// HydrateCircuitBreaks attaches sidecar CircuitBreakState onto each profile
// (runtime-only; never marshalled into sources.json).
func HydrateCircuitBreaks(stateRoot string, s *Store) error {
	if s == nil {
		return errors.New("store 不能为空")
	}
	if strings.TrimSpace(stateRoot) == "" {
		return errors.New("stateRoot 不能为空")
	}
	for i := range s.Profiles {
		id := s.Profiles[i].ID
		st, err := LoadCircuitBreak(stateRoot, id)
		if err != nil {
			return fmt.Errorf("环境 %s：%w", id, err)
		}
		s.Profiles[i].CircuitBreak = st
	}
	return nil
}

// CircuitBreakFileExists is a test helper.
func CircuitBreakFileExists(stateRoot, profileID string) bool {
	_, err := os.Stat(circuitBreakPath(stateRoot, profileID))
	return err == nil
}

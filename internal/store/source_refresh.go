package store

import (
	"fmt"
	"time"
)

const (
	minRefreshIntervalSec = 300
	maxRefreshIntervalSec = 7 * 24 * 3600
)

// NormalizeRefreshInterval validates subscription auto-refresh seconds (0 = off).
func NormalizeRefreshInterval(sec int) (int, error) {
	if sec < 0 {
		return 0, fmt.Errorf("interval 不能为负")
	}
	if sec == 0 {
		return 0, nil
	}
	if sec < minRefreshIntervalSec {
		return 0, fmt.Errorf("interval 至少 %d 秒", minRefreshIntervalSec)
	}
	if sec > maxRefreshIntervalSec {
		return 0, fmt.Errorf("interval 至多 7 天")
	}
	return sec, nil
}

// SubscriptionRefreshDue reports whether a URL source should be fetched at now.
func (src Source) SubscriptionRefreshDue(now time.Time) bool {
	if src.Kind != SourceKindURL || src.URL == "" {
		return false
	}
	if sec, err := NormalizeRefreshInterval(src.Interval); err != nil || sec == 0 {
		return false
	}
	last := src.Updated
	if src.Attempted.After(last) {
		last = src.Attempted
	}
	if last.IsZero() {
		return true
	}
	return now.Sub(last) >= time.Duration(src.Interval)*time.Second
}

// SetSourceInterval updates refresh interval for a subscription source.
func (s *Store) SetSourceInterval(idOrName string, interval int) error {
	norm, err := NormalizeRefreshInterval(interval)
	if err != nil {
		return err
	}
	src, i, ok := s.FindSource(idOrName)
	if !ok {
		return fmt.Errorf("来源不存在：%s", idOrName)
	}
	if src.URL == "" {
		return fmt.Errorf("仅订阅 URL 来源可设置 interval")
	}
	src.Interval = norm
	s.Sources[i] = src
	return nil
}

// DueSubscriptionSources lists sources needing refresh at now.
func (s Store) DueSubscriptionSources(now time.Time) []Source {
	var out []Source
	for _, src := range s.Sources {
		if src.SubscriptionRefreshDue(now) {
			out = append(out, src)
		}
	}
	return out
}
package updatecheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	SchemaVersion      = 1
	DefaultManifestURL = "https://raw.githubusercontent.com/Yang1999222/proxyctl/main/desktop/update-manifest.json"
)

// Manifest is the signed-off update metadata shipped with the repo (see desktop/update-manifest.json).
type Manifest struct {
	Schema int          `json:"schema"`
	Latest LatestRelease `json:"latest"`
}

type LatestRelease struct {
	Version      string    `json:"version"`
	PublishedAt  time.Time `json:"published_at"`
	ReleasePage  string    `json:"release_page"`
	ReleaseNotes string    `json:"release_notes,omitempty"`
	Assets       []Asset   `json:"assets"`
}

type Asset struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Kind   string `json:"kind"` // deb | appimage | binary
	GOOS   string `json:"goos"`
	GOARCH string `json:"goarch"`
	SHA256 string `json:"sha256,omitempty"`
}

// ParseManifest decodes and validates a manifest document.
func ParseManifest(b []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return Manifest{}, err
	}
	if m.Schema != SchemaVersion {
		return Manifest{}, fmt.Errorf("unsupported manifest schema=%d", m.Schema)
	}
	if strings.TrimSpace(m.Latest.Version) == "" {
		return Manifest{}, errors.New("latest.version required")
	}
	if err := validateHTTPSURL(m.Latest.ReleasePage, "release_page"); err != nil {
		return Manifest{}, err
	}
	for i, a := range m.Latest.Assets {
		if err := validateHTTPSURL(a.URL, fmt.Sprintf("assets[%d].url", i)); err != nil {
			return Manifest{}, err
		}
		if strings.TrimSpace(a.Name) == "" {
			return Manifest{}, fmt.Errorf("assets[%d].name required", i)
		}
	}
	return m, nil
}

func validateHTTPSURL(raw, field string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("%s required", field)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", field, err)
	}
	if u.Scheme != "https" || u.Host == "" || u.User != nil {
		return fmt.Errorf("%s must be https URL without embedded credentials", field)
	}
	return nil
}

// Newer reports whether latest is strictly newer than current (semver-like vX.Y.Z).
func Newer(latest, current string) bool {
	return compareVersion(normalizeVer(latest), normalizeVer(current)) > 0
}

func normalizeVer(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	return v
}

func compareVersion(a, b string) int {
	ap := parseParts(a)
	bp := parseParts(b)
	for i := 0; i < 3; i++ {
		av, bv := ap[i], bp[i]
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
	}
	return 0
}

func parseParts(v string) [3]int {
	var out [3]int
	parts := strings.Split(v, ".")
	for i := 0; i < len(parts) && i < 3; i++ {
		var n int
		for _, r := range parts[i] {
			if r < '0' || r > '9' {
				break
			}
			n = n*10 + int(r-'0')
		}
		out[i] = n
	}
	return out
}

// FilterAssets returns installables matching the runtime platform.
func FilterAssets(assets []Asset, goos, goarch string) []Asset {
	var out []Asset
	for _, a := range assets {
		if a.GOOS != "" && !strings.EqualFold(a.GOOS, goos) {
			continue
		}
		if a.GOARCH != "" && !strings.EqualFold(a.GOARCH, goarch) {
			continue
		}
		out = append(out, a)
	}
	return out
}
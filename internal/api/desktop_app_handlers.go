package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/buildinfo"
	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/updatecheck"
)

// desktopUpdateHTTPClient is set in tests to point at httptest TLS servers.
var desktopUpdateHTTPClient *http.Client

type desktopAppInfo struct {
	AppVersion         string `json:"app_version"`
	GOOS               string `json:"goos"`
	GOARCH             string `json:"goarch"`
	ManifestDefaultURL string `json:"manifest_default_url"`
	CoreCompat         string `json:"core_compat,omitempty"`
}

func lockedCoreCompat() string {
	path, err := core.FindLockPath()
	if err != nil {
		return ""
	}
	lock, err := core.LoadLock(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(lock.Version)
}

func (s *Server) handleDesktopAppGet(w http.ResponseWriter, _ *http.Request) {
	goos, goarch := buildinfo.Platform()
	writeJSON(w, http.StatusOK, desktopAppInfo{
		AppVersion:         buildinfo.AppVersion,
		GOOS:               goos,
		GOARCH:             goarch,
		ManifestDefaultURL: updatecheck.DefaultManifestURL,
		CoreCompat:         lockedCoreCompat(),
	})
}

type desktopUpdateAsset struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Kind   string `json:"kind"`
	SHA256 string `json:"sha256,omitempty"`
}

type desktopUpdateCheckResponse struct {
	CurrentVersion    string               `json:"current_version"`
	LatestVersion     string               `json:"latest_version"`
	UpdateAvailable   bool                 `json:"update_available"`
	ReleasePage       string               `json:"release_page,omitempty"`
	ReleaseNotes      string               `json:"release_notes,omitempty"`
	Assets            []desktopUpdateAsset `json:"assets,omitempty"`
	CheckedAt         time.Time            `json:"checked_at"`
	ManifestURL       string               `json:"manifest_url"`
	ManualInstallOnly bool                 `json:"manual_install_only"`
}

// handleDesktopUpdateCheck runs only on explicit UI/API action (no background polling).
func (s *Server) handleDesktopUpdateCheck(w http.ResponseWriter, r *http.Request) {
	_ = r
	manifestURL, err := updatecheck.ResolveManifestURL()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ctx := r.Context()
	client := desktopUpdateHTTPClient
	m, err := updatecheck.Fetch(ctx, manifestURL, client)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	current := buildinfo.AppVersion
	latest := m.Latest.Version
	goos, goarch := buildinfo.Platform()
	filtered := updatecheck.FilterAssets(m.Latest.Assets, goos, goarch)
	assets := make([]desktopUpdateAsset, 0, len(filtered))
	for _, a := range filtered {
		assets = append(assets, desktopUpdateAsset{
			Name: a.Name, URL: a.URL, Kind: a.Kind, SHA256: a.SHA256,
		})
	}
	writeJSON(w, http.StatusOK, desktopUpdateCheckResponse{
		CurrentVersion:    current,
		LatestVersion:     latest,
		UpdateAvailable:   updatecheck.Newer(latest, current),
		ReleasePage:       m.Latest.ReleasePage,
		ReleaseNotes:      m.Latest.ReleaseNotes,
		Assets:            assets,
		CheckedAt:         time.Now().UTC(),
		ManifestURL:       manifestURL,
		ManualInstallOnly: true,
	})
}
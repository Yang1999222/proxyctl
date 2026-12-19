package api

import (
	"fmt"
	"net/http"
	"slices"

	"github.com/Yang1999222/proxyctl/internal/store"
)

const (
	featureResidential   = "住宅槽"
	featureTun           = "TUN"
	featureDirectDomains = "直连白名单"
)

func errAdvancedDisabled(feature string) error {
	return fmt.Errorf("%s属于高级功能（默认关闭）；请先在诊断页开启「高级功能」", feature)
}

// advancedEnabled fails closed: an unreadable session counts as disabled.
func advancedEnabled(e env) bool {
	sess, err := loadDesktopSession(e.stateRoot)
	return err == nil && sess.AdvancedFeatures
}

func requireAdvanced(w http.ResponseWriter, e env, feature string) bool {
	if advancedEnabled(e) {
		return true
	}
	writeErr(w, http.StatusForbidden, errAdvancedDisabled(feature))
	return false
}

// gatedDiagnosticsChange names the advanced-only feature that next modifies relative to
// cur, or "" when TUN and the direct whitelist are untouched. Both inputs must be normalized.
func gatedDiagnosticsChange(cur, next store.Diagnostics) string {
	if cur.TunEnabled != next.TunEnabled || cur.TunStack != next.TunStack ||
		cur.TunDisableAutoRoute != next.TunDisableAutoRoute {
		return featureTun
	}
	if !slices.Equal(cur.DirectDomains, next.DirectDomains) {
		return featureDirectDomains
	}
	return ""
}

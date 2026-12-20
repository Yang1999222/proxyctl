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

// advancedEnabled fails closed: a missing or unreadable store counts as disabled.
// desktop-session.json is not a source of this flag.
func advancedEnabled(e env) bool {
	st, err := store.Load(e.storePath)
	return err == nil && st.AdvancedFeatures
}

// setStoreAdvancedFeatures persists the advanced switch on the intent store.
func setStoreAdvancedFeatures(e env, on bool) error {
	st, err := e.loadStore()
	if err != nil {
		return err
	}
	if st.AdvancedFeatures == on {
		return nil
	}
	expected := st.Revision
	st.AdvancedFeatures = on
	return st.Save(e.storePath, e.lockPath, expected)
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

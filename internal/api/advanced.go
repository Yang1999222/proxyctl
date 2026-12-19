package api

import (
	"errors"
	"net/http"
)

var errAdvancedDisabled = errors.New("住宅槽属于高级功能（默认关闭）；请先在诊断页开启「高级功能」")

// advancedEnabled fails closed: an unreadable session counts as disabled.
func advancedEnabled(e env) bool {
	sess, err := loadDesktopSession(e.stateRoot)
	return err == nil && sess.AdvancedFeatures
}

func requireAdvanced(w http.ResponseWriter, e env) bool {
	if advancedEnabled(e) {
		return true
	}
	writeErr(w, http.StatusForbidden, errAdvancedDisabled)
	return false
}

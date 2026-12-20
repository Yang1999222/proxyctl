package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func (s *Server) handleDesktopSessionGet(w http.ResponseWriter, _ *http.Request) {
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	sess, err := loadDesktopSession(e.stateRoot)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	sess.AdvancedFeatures = advancedEnabled(e)
	writeJSON(w, http.StatusOK, sess)
}

func (s *Server) handleDesktopSessionPatch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RestoreCoreOnLaunch *bool `json:"restore_core_on_launch"`
		UpdateReminders     *bool `json:"update_reminders"`
		AdvancedFeatures    *bool `json:"advanced_features"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.RestoreCoreOnLaunch == nil && body.UpdateReminders == nil && body.AdvancedFeatures == nil {
		writeErr(w, http.StatusBadRequest, errors.New("restore_core_on_launch, update_reminders or advanced_features required"))
		return
	}
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	sess, err := updateDesktopSession(e.stateRoot, func(sess *DesktopSession) {
		if body.RestoreCoreOnLaunch != nil {
			sess.RestoreCoreOnLaunch = *body.RestoreCoreOnLaunch
		}
		if body.UpdateReminders != nil {
			sess.UpdateReminders = *body.UpdateReminders
		}
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if body.AdvancedFeatures != nil {
		if err := setStoreAdvancedFeatures(e, *body.AdvancedFeatures); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	}
	sess.AdvancedFeatures = advancedEnabled(e)
	writeJSON(w, http.StatusOK, sess)
}

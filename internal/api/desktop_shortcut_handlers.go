package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"runtime"

	"github.com/Yang1999222/proxyctl/internal/winshortcut"
)

func shortcutJSON(st winshortcut.Status) map[string]any {
	if !st.Windows {
		return map[string]any{"windows": false}
	}
	return map[string]any{
		"windows":  true,
		"present":  st.Present,
		"owned":    st.Owned,
		"conflict": st.Conflict,
	}
}

func (s *Server) handleDesktopShortcutGet(w http.ResponseWriter, _ *http.Request) {
	st, err := winshortcut.Inspect()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSONNoStore(w, http.StatusOK, shortcutJSON(st))
}

func rejectShortcutPathOverride(r *http.Request) error {
	if r.Body == nil {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<10))
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		return errors.New("请求体必须是 JSON 对象")
	}
	for _, key := range []string{"target", "path", "filename", "dir", "exe", "working_dir"} {
		if _, ok := body[key]; ok {
			return errors.New("快捷方式目标由当前程序决定，不接受路径参数")
		}
	}
	return nil
}

func (s *Server) handleDesktopShortcutPost(w http.ResponseWriter, r *http.Request) {
	if runtime.GOOS != "windows" {
		writeErr(w, http.StatusBadRequest, winshortcut.ErrUnsupported)
		return
	}
	if err := rejectShortcutPathOverride(r); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	st, err := winshortcut.Ensure()
	if errors.Is(err, winshortcut.ErrConflict) {
		writeJSONNoStore(w, http.StatusConflict, map[string]any{
			"error": err.Error(), "windows": true, "present": st.Present, "owned": st.Owned, "conflict": st.Conflict,
		})
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSONNoStore(w, http.StatusOK, shortcutJSON(st))
}

func (s *Server) handleDesktopShortcutDelete(w http.ResponseWriter, r *http.Request) {
	if runtime.GOOS != "windows" {
		writeErr(w, http.StatusBadRequest, winshortcut.ErrUnsupported)
		return
	}
	if err := rejectShortcutPathOverride(r); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	st, err := winshortcut.RemoveOwned()
	if errors.Is(err, winshortcut.ErrNotOwned) {
		writeJSONNoStore(w, http.StatusConflict, map[string]any{
			"error": err.Error(), "windows": true, "present": st.Present, "owned": st.Owned, "conflict": st.Conflict,
		})
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSONNoStore(w, http.StatusOK, shortcutJSON(st))
}

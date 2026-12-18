package api

import (
	"errors"
	"net/http"
	"os"
	"runtime"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/paths"
)

func checkSetupDigest(bin string) error {
	path, err := core.FindLockPath()
	if err != nil {
		return err
	}
	lock, err := core.LoadLock(path)
	if err != nil {
		return err
	}
	return core.VerifyDigest(bin, lock)
}

// Return only booleans and a bounded status. No local paths, credentials,
// downloads or process launches are needed to render the setup card.
func (s *Server) handleDesktopSetup(w http.ResponseWriter, _ *http.Request) {
	if runtime.GOOS != "windows" {
		writeJSON(w, http.StatusOK, map[string]bool{"windows": false})
		return
	}
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("无法读取用户目录"))
		return
	}
	_, err = os.Lstat(e.storePath)
	if err != nil && !os.IsNotExist(err) {
		writeErr(w, http.StatusInternalServerError, errors.New("无法检查现有配置"))
		return
	}
	missing := os.IsNotExist(err)
	state := "missing"
	if bin, err := core.ResolveBinary("", paths.DefaultCore(e.dataRoot)); err == nil {
		state = "invalid"
		if checkSetupDigest(bin) == nil {
			state = "verified"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"windows": true, "needs_init": missing, "core": state,
	})
}

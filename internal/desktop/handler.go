package desktop

import (
	"io/fs"
	"net/http"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/api"
)

// CombinedHandler routes /api to the in-process API and everything else to the SPA.
func CombinedHandler(apiHandler http.Handler, assets fs.FS) http.Handler {
	static := api.SPAHandlerFromFS(assets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			apiHandler.ServeHTTP(w, r)
			return
		}
		static.ServeHTTP(w, r)
	})
}
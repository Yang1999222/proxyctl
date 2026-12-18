package api

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
)

// UIStatic returns a handler for the built Stitch/Notion-style SPA, or nil.
func UIStatic() http.Handler {
	if root := os.Getenv("PROXYCTL_UI_ROOT"); root != "" {
		return SPAFileServer(http.Dir(root))
	}
	candidates := []string{
		"ui/desktop/dist",
		filepath.Join("..", "ui", "desktop", "dist"),
	}
	for _, c := range candidates {
		if st, err := os.Stat(filepath.Join(c, "index.html")); err == nil && !st.IsDir() {
			return SPAFileServer(http.Dir(c))
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("未找到桌面 UI：请在 ui/desktop 运行 npm run build，或设置 PROXYCTL_UI_ROOT\n"))
	})
}

// SPAFileServer serves a built SPA with index.html fallback for client routes.
func SPAFileServer(root http.FileSystem) http.Handler {
	return spaFileServer(root)
}

// SPAHandlerFromFS is the fs.FS variant (Wails embed).
func SPAHandlerFromFS(root fs.FS) http.Handler {
	return spaFileServer(http.FS(root))
}

func spaFileServer(root http.FileSystem) http.Handler {
	fileSrv := http.FileServer(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "" {
			fileSrv.ServeHTTP(w, r)
			return
		}
		path := r.URL.Path
		if path[0] == '/' {
			path = path[1:]
		}
		if f, err := root.Open(path); err == nil {
			defer f.Close()
			if st, err := f.Stat(); err == nil && !st.IsDir() {
				fileSrv.ServeHTTP(w, r)
				return
			}
		}
		// SPA fallback
		r2 := *r
		r2.URL.Path = "/"
		fileSrv.ServeHTTP(w, &r2)
	})
}
package api

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// webApp serves the web app: a file that exists as itself, and index.html
// for every other path, since the app routes on the client (/house,
// /house/paint-the-house). Paths under the API and /auth are never the app,
// so a mistyped API call gets a 404 rather than a page.
func webApp(web fs.FS) http.Handler {
	files := http.FileServerFS(web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/auth/") {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(path.Clean(p), "/")
		if name != "" && name != "index.html" {
			if st, err := fs.Stat(web, name); err == nil && !st.IsDir() {
				// The build names every file under assets/ by its content's
				// hash, so a cached copy is never stale.
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(web, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		// A new release must reach a browser on its next visit.
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(index)
	})
}

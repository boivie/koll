package api

import (
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// DocsPath is where the documentation site is served. It must match the base
// the embedded copy was built with (npm run build:embed in docs/): every
// asset and link in it is absolute.
const DocsPath = "/docs"

// docsSite serves the documentation site, whose files are all stored gzipped
// as <name>.gz. A client that accepts gzip (every browser) gets the stored
// bytes as they are; one that does not (curl without --compressed) gets them
// through a gzip.Reader.
func docsSite(site fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, DocsPath), "/")
		if rel == "" || strings.HasSuffix(rel, "/") {
			rel += "index.html"
		}
		if !fs.ValidPath(rel) {
			http.NotFound(w, r)
			return
		}

		body, err := site.Open(rel + ".gz")
		if errors.Is(err, fs.ErrNotExist) {
			// Astro writes every page as <page>/index.html, so /docs/<page>
			// without its slash is a redirect, not a 404.
			if f, err := site.Open(rel + "/index.html.gz"); err == nil {
				f.Close() //nolint:errcheck
				http.Redirect(w, r, path.Join(DocsPath, rel)+"/", http.StatusMovedPermanently)
				return
			}
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "docs unavailable", http.StatusInternalServerError)
			return
		}
		defer body.Close() //nolint:errcheck

		h := w.Header()
		ctype := mime.TypeByExtension(path.Ext(rel))
		if ctype == "" {
			ctype = "application/octet-stream"
		}
		h.Set("Content-Type", ctype)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Vary", "Accept-Encoding")
		// Astro names every file under _astro/ by its content's hash, so a
		// cached copy is never stale; a page must show a new release at once.
		if strings.HasPrefix(rel, "_astro/") {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "no-cache")
		}

		if !acceptsGzip(r) {
			zr, err := gzip.NewReader(body)
			if err != nil {
				http.Error(w, "docs unavailable", http.StatusInternalServerError)
				return
			}
			defer zr.Close() //nolint:errcheck
			w.WriteHeader(http.StatusOK)
			_, _ = io.Copy(w, zr)
			return
		}

		h.Set("Content-Encoding", "gzip")
		// The encoded body is the stored file, so its length is known.
		if st, err := fs.Stat(site, rel+".gz"); err == nil {
			h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, body)
	})
}

// acceptsGzip reports whether the client accepts gzip. It ignores q-values:
// no real client sends gzip;q=0.
func acceptsGzip(r *http.Request) bool {
	for _, enc := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		if name, _, _ := strings.Cut(enc, ";"); strings.EqualFold(strings.TrimSpace(name), "gzip") {
			return true
		}
	}
	return false
}

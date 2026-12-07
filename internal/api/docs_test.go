package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"go.uber.org/zap"
)

func gz(t *testing.T, s string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testDocs(t *testing.T) fstest.MapFS {
	return fstest.MapFS{
		"index.html.gz":                 {Data: gz(t, "<h1>home</h1>")},
		"getting-started/index.html.gz": {Data: gz(t, "<h1>start</h1>")},
		"_astro/site.A1B2.css.gz":       {Data: gz(t, "body{}")},
	}
}

func getDocs(t *testing.T, path, acceptEncoding string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	if acceptEncoding != "" {
		r.Header.Set("Accept-Encoding", acceptEncoding)
	}
	w := httptest.NewRecorder()
	docsSite(testDocs(t)).ServeHTTP(w, r)
	return w
}

func TestDocsServesTheStoredBytesToAGzipClient(t *testing.T) {
	w := getDocs(t, "/docs/getting-started/", "br, gzip")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	h := w.Header()
	if h.Get("Content-Encoding") != "gzip" || !strings.HasPrefix(h.Get("Content-Type"), "text/html") ||
		h.Get("Vary") != "Accept-Encoding" || h.Get("Cache-Control") != "no-cache" {
		t.Errorf("headers = %v", h)
	}
	if cl := h.Get("Content-Length"); cl != strconv.Itoa(w.Body.Len()) {
		t.Errorf("Content-Length = %q, want %d, the stored size", cl, w.Body.Len())
	}
	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatalf("body is not gzip: %v", err)
	}
	if body, _ := io.ReadAll(zr); string(body) != "<h1>start</h1>" {
		t.Errorf("body = %q", body)
	}
}

func TestDocsDecompressesForAClientWithoutGzip(t *testing.T) {
	w := getDocs(t, "/docs/", "")
	if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "" || w.Body.String() != "<h1>home</h1>" {
		t.Errorf("status %d, Content-Encoding %q, body %q", w.Code, w.Header().Get("Content-Encoding"), w.Body.String())
	}
}

func TestDocsCachesHashedAssetsForever(t *testing.T) {
	w := getDocs(t, "/docs/_astro/site.A1B2.css", "gzip")
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/css") ||
		!strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("status %d, headers %v", w.Code, w.Header())
	}
}

func TestDocsRedirectsAPageWithoutItsSlash(t *testing.T) {
	w := getDocs(t, "/docs/getting-started", "gzip")
	if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/docs/getting-started/" {
		t.Errorf("status %d, Location %q", w.Code, w.Header().Get("Location"))
	}
}

func TestDocsMissingIs404(t *testing.T) {
	for _, p := range []string{"/docs/nope/", "/docs/nope.css", "/docs/../web.go"} {
		if w := getDocs(t, p, "gzip"); w.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", p, w.Code)
		}
	}
}

func TestAcceptsGzip(t *testing.T) {
	for header, want := range map[string]bool{
		"": false, "gzip": true, "br, gzip": true, "gzip;q=1.0, deflate": true,
		"deflate, br": false, "identity": false, "GZIP": true,
	} {
		r := httptest.NewRequest(http.MethodGet, "/docs/", nil)
		if header != "" {
			r.Header.Set("Accept-Encoding", header)
		}
		if got := acceptsGzip(r); got != want {
			t.Errorf("acceptsGzip(%q) = %v, want %v", header, got, want)
		}
	}
}

// The docs are mounted beside the web app, which answers every other path.
func TestDocsAreServedBesideTheWebApp(t *testing.T) {
	f := newFixture(t)
	pub, _ := url.Parse(f.srv.URL)
	web := fstest.MapFS{"index.html": {Data: []byte("<h1>app</h1>")}}
	h := New(f.svc, zap.NewNop(), pub, nil, web, testDocs(t), nil)

	for _, c := range []struct{ path, want string }{
		{"/docs/", "<h1>home</h1>"},
		{"/docs/getting-started/", "<h1>start</h1>"},
		{"/house", "<h1>app</h1>"},
		{"/docsy", "<h1>app</h1>"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, c.path, nil))
		if w.Code != http.StatusOK || w.Body.String() != c.want {
			t.Errorf("%s: status %d, body %q, want %q", c.path, w.Code, w.Body.String(), c.want)
		}
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/docs", nil))
	if w.Code/100 != 3 || w.Header().Get("Location") != "/docs/" {
		t.Errorf("/docs: status %d, Location %q, want a redirect to /docs/", w.Code, w.Header().Get("Location"))
	}
}

package koll

import (
	"compress/gzip"
	"io"
	"io/fs"
	"strings"
	"testing"
)

// The embed must be `npm run build:embed`, not `npm run build`: the plain
// build compiles in just as well, but it is uncompressed and based at /, so
// every docs URL the server answers would 404.
func TestDocsIsTheEmbedBuild(t *testing.T) {
	site := Docs()
	files := 0
	err := fs.WalkDir(site, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files++
		if !strings.HasSuffix(p, ".gz") {
			t.Errorf("%s is not gzipped; run npm run build:embed in docs/", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatal("docs/dist is empty; run npm run build:embed in docs/")
	}

	f, err := site.Open("index.html.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"/docs/`) {
		t.Error("index.html has no URLs under /docs/; run npm run build:embed in docs/")
	}
}

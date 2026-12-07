package koll

import (
	"embed"
	"io/fs"
)

// docs/dist is the documentation site's embedded build, which is not
// committed: `npm run build:embed` in docs/ (or scripts/ci.sh embed) bases it
// at /docs and gzips every file in place, and the server writes those bytes
// as they are.
//
//go:embed all:docs/dist
var docsFS embed.FS

// Docs is the documentation site's files, each stored as <name>.gz, with
// index.html.gz at the root.
func Docs() fs.FS {
	sub, err := fs.Sub(docsFS, "docs/dist")
	if err != nil {
		panic(err) // the directory is compiled in
	}
	return sub
}

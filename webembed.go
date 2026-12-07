// Package koll embeds the web app and the documentation into the koll binary.
//
// web/dist is the web app's build output, which is not committed: build it
// (scripts/ci.sh embed, or cd web && npm run build) before building the Go
// binary, or the embed below fails to compile.
package koll

import (
	"embed"
	"io/fs"
)

//go:embed all:web/dist
var webFS embed.FS

// Web is the web app's files, with index.html at the root.
func Web() fs.FS {
	sub, err := fs.Sub(webFS, "web/dist")
	if err != nil {
		panic(err) // the directory is compiled in
	}
	return sub
}

// Package version holds the running binary's version.
package version

// Version is set at build time with
// -ldflags "-X github.com/boivie/koll/internal/version.Version=v1.2.3".
// A build without it (go run, go build) reports "dev".
var Version = "dev"

// BuiltAt is when a release build was made (UTC, RFC 3339), set like
// Version with -X github.com/boivie/koll/internal/version.BuiltAt=…; empty
// otherwise.
var BuiltAt = ""

// MinClientVersion is the oldest CLI the server serves. It is raised whenever
// a command or flag is added or changed, because the server owns the help
// text and must never document something an older binary cannot do.
const MinClientVersion = "0.5.0"

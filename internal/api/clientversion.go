package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/version"
)

// releasesURL is where the CLI is downloaded from.
const releasesURL = "https://github.com/boivie/koll/releases"

// semver is a parsed major.minor.patch.
type semver [3]int

// parseSemver reads v1.2.3 or 1.2.3, ignoring any -pre or +build suffix, and
// reports false for anything else, such as the "dev" of a build without a
// stamped version.
func parseSemver(s string) (semver, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	var v semver
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return semver{}, false
		}
		v[i] = n
	}
	return v, true
}

func (a semver) less(b semver) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// installLine says where to get a CLI that matches this server.
func installLine() string {
	if v, ok := parseSemver(version.Version); ok {
		tag := fmt.Sprintf("v%d.%d.%d", v[0], v[1], v[2])
		return fmt.Sprintf("install koll %s from %s/tag/%s", tag, releasesURL, tag)
	}
	return "install the latest koll from " + releasesURL + "/latest"
}

// clientTooOld reports whether a CLI of this version is below the minimum the
// server serves. A request without a version (a browser, curl) and a build
// without a stamped version (a developer's) are let through: the check is for
// released CLIs, whose help would otherwise describe commands they lack.
func clientTooOld(client string) bool {
	c, ok := parseSemver(client)
	if !ok {
		return false
	}
	lowest, ok := parseSemver(version.MinClientVersion)
	return ok && c.less(lowest)
}

// checkClientVersion refuses an API request from a CLI older than the
// minimum. GET /version stays open to every client, so an old one can still
// learn what it needs.
func checkClientVersion(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		client := r.Header.Get(types.ClientVersionHeader)
		if strings.HasPrefix(r.URL.Path, Prefix+"/") && r.URL.Path != Prefix+"/version" && clientTooOld(client) {
			writeError(w, http.StatusBadRequest, domain.CodeClientTooOld, fmt.Sprintf(
				"this koll is version %s, older than the %s this server accepts: %s", client, version.MinClientVersion, installLine()))
			return
		}
		next.ServeHTTP(w, r)
	})
}

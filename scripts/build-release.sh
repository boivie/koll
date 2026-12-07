#!/usr/bin/env bash
# Builds the release binaries of koll, as the release workflow
# (.github/workflows/release.yml) does, runnable locally.
#
#   scripts/build-release.sh <version> [out-dir]
#
# <version> is the tag, such as v1.2.3; out-dir defaults to dist/. It writes
# one binary per platform, named koll-<os>-<arch> (.exe on windows), so an
# agent can download and run one without unpacking anything, and
# SHA256SUMS over them. It builds the web app and the docs first
# (scripts/ci.sh embed), since every binary embeds web/dist and docs/dist.
#
# Koll is pure Go (modernc SQLite), so every target cross-compiles with
# CGO_ENABLED=0 on any host. BUILT_AT (UTC, RFC 3339) defaults to now.
#
# Written for the bash 3.2 macOS ships.
set -euo pipefail

cd "$(dirname "$0")/.."

if [[ $# -lt 1 || $# -gt 2 || "$1" == -* ]]; then
  sed -n '2,/^set -euo/p' "$0" | sed -e '$d' -e 's/^# \{0,1\}//' >&2
  exit 2
fi
version=$1
out=${2:-dist}
built_at=${BUILT_AT:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}
pkg=github.com/boivie/koll/internal/version

platforms="linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64"

scripts/ci.sh embed

rm -rf "$out"
mkdir -p "$out"
for p in $platforms; do
  os=${p%/*}
  arch=${p#*/}
  name="koll-$os-$arch"
  [[ "$os" == windows ]] && name="$name.exe"
  echo "building $name"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
    -ldflags "-s -w -X $pkg.Version=$version -X $pkg.BuiltAt=$built_at" \
    -o "$out/$name" ./cmd/koll
done

(
  cd "$out"
  if command -v sha256sum >/dev/null; then
    sha256sum koll-* >SHA256SUMS
  else
    shasum -a 256 koll-* >SHA256SUMS
  fi
)
echo "wrote $out:"
ls -l "$out"

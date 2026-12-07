#!/usr/bin/env bash
# The checks CI runs (.github/workflows/ci.yml), runnable locally.
#
#   scripts/ci.sh              every step, in order
#   scripts/ci.sh <step>...    the named steps, in the order given
#   scripts/ci.sh embed        build what the Go binary embeds; a fresh clone
#                              needs this once before `go build ./...` works
#
# Steps:
#   embed     build the web app into web/dist and the docs into docs/dist,
#             without checks
#   web       lint, test and build the web app (leaves web/dist)
#   docs      sidebar and link checks, then the docs' embedded build (leaves
#             docs/dist)
#   go-lint   gofmt, go vet and go mod tidy (needs web/dist and docs/dist)
#   go-test   go test ./... (needs web/dist and docs/dist)
#   archtest  the architecture rules alone (internal/archtest): which package
#             may import which, no SQL and no wall clock in the domain
#
# Each step is one CI job, and so one check on a pull request. Under GitHub
# Actions (GITHUB_ACTIONS=true) installs and builds fold into groups and
# failures become annotations; locally the output is plain. CI uses the Go
# version in go.mod and Node 22.
#
# Written for the bash 3.2 macOS ships: no associative arrays, no mapfile.
set -euo pipefail

cd "$(dirname "$0")/.."

in_ci() { [[ "${GITHUB_ACTIONS:-}" == true ]]; }

# Workflow commands take their message and their property values escaped.
escape_data() {
  local s=${1//%/%25}
  s=${s//$'\r'/%0D}
  printf '%s' "${s//$'\n'/%0A}"
}
escape_property() {
  local s
  s=$(escape_data "$1")
  s=${s//:/%3A}
  printf '%s' "${s//,/%2C}"
}

# error <message> [file] [title] reports a failure: an annotation in CI, on
# the file when one is given.
error() {
  if in_ci; then
    local props=""
    [[ -n "${2:-}" ]] && props="file=$(escape_property "$2")"
    [[ -n "${3:-}" ]] && props="${props:+$props,}title=$(escape_property "$3")"
    echo "::error${props:+ $props}::$(escape_data "$1")"
  else
    printf '\033[31merror:\033[0m %s\n' "$1" >&2
  fi
}

header() {
  if in_ci; then echo "── $1"; else printf '\n\033[1m== %s\033[0m\n' "$1"; fi
}

# check <title> <command...> runs a check and stops the run if it fails.
check() {
  local title=$1 rc=0
  shift
  header "$title"
  "$@" || rc=$?
  if [[ $rc -ne 0 ]]; then
    error "$title failed (exit $rc)" "" "$title"
    exit "$rc"
  fi
}

# quiet <title> <command...> runs a command whose output is noise when it
# works (an install, a build): folded into a group in CI. On failure the group
# is closed first, so the error is not folded away with it.
quiet() {
  local title=$1 rc=0
  shift
  if in_ci; then echo "::group::$title"; else header "$title"; fi
  "$@" || rc=$?
  if in_ci; then echo "::endgroup::"; fi
  if [[ $rc -ne 0 ]]; then
    error "$title failed (exit $rc)" "" "$title"
    exit "$rc"
  fi
}

in_dir() {
  local dir=$1
  shift
  (cd "$dir" && "$@")
}

# npm_install <dir> installs a package's dependencies from its lockfile.
# Locally it skips the install while node_modules is newer than the
# lockfile, so a second run does not reinstall everything; CI always
# installs.
npm_install() {
  local dir=$1
  if ! in_ci && [[ -f "$dir/node_modules/.package-lock.json" &&
    ! "$dir/package-lock.json" -nt "$dir/node_modules/.package-lock.json" ]]; then
    echo "$dir/node_modules is newer than its lockfile; not reinstalling"
    return 0
  fi
  in_dir "$dir" npm ci --no-audit --no-fund --legacy-peer-deps
}

require_embeds() {
  if [[ ! -f web/dist/index.html ]]; then
    error "web/dist is missing: the Go binary embeds it. Run scripts/ci.sh embed (or the web step) first."
    exit 1
  fi
  if [[ ! -f docs/dist/index.html.gz ]]; then
    error "docs/dist is missing: the Go binary embeds it. Run scripts/ci.sh embed (or the docs step) first."
    exit 1
  fi
}

step_embed() {
  quiet "web install" npm_install web
  quiet "web build" in_dir web npm run build
  quiet "docs install" npm_install docs
  quiet "docs embedded build" in_dir docs npm run build:embed
}

step_web() {
  quiet "web install" npm_install web
  check "web lint" in_dir web npm run lint
  check "web test" in_dir web npm test
  check "web build" in_dir web npm run build
}

# The link check reads the plain build (at /, uncompressed); the embedded
# build then replaces it with what the binary embeds (at /docs, gzipped).
step_docs() {
  quiet "docs install" npm_install docs
  check "docs sidebar check" in_dir docs node scripts/check-sidebar.mjs
  quiet "docs build" in_dir docs npm run build
  check "docs link check" in_dir docs node scripts/check-links.mjs
  quiet "docs embedded build" in_dir docs npm run build:embed
}

# gofmt over the module's own files; a local data directory or jj/git
# internals are not ours.
check_gofmt() {
  local unformatted f
  unformatted=$(find . -name '*.go' -not -path './.git/*' -not -path './.jj/*' \
    -not -path './data/*' -not -path '*/node_modules/*' -print0 | xargs -0 gofmt -l)
  [[ -z "$unformatted" ]] && return 0
  while IFS= read -r f; do
    error "not gofmt-formatted; run gofmt -w ${f#./}" "${f#./}" gofmt
  done <<<"$unformatted"
  return 1
}

check_tidy() {
  if ! go mod tidy -diff; then
    error "go.mod or go.sum is not tidy; run go mod tidy" go.mod "go mod tidy"
    return 1
  fi
}

step_go_lint() {
  require_embeds
  check "gofmt" check_gofmt
  check "go vet" go vet ./...
  check "go mod tidy" check_tidy
}

step_go_test() {
  require_embeds
  check "go test" go test ./...
}

step_archtest() {
  check "archtest" go test -count=1 ./internal/archtest
}

usage() {
  sed -n '2,/^set -euo/p' "$0" | sed -e '$d' -e 's/^# \{0,1\}//' >&2
  exit 2
}

steps=("$@")
if [[ ${#steps[@]} -eq 0 ]]; then
  steps=(web docs go-lint go-test archtest)
fi
for step in "${steps[@]}"; do
  case "$step" in
  embed) step_embed ;;
  web) step_web ;;
  docs) step_docs ;;
  go-lint) step_go_lint ;;
  go-test) step_go_test ;;
  archtest) step_archtest ;;
  -h | --help | help) usage ;;
  *)
    error "unknown step: $step"
    usage
    ;;
  esac
done

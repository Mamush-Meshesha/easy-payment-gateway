#!/bin/sh
# Tests one Go module and fails when fewer statements are covered than before.
#
#   scripts/ci/go-coverage.sh services/payment-service
#
# The floors are in go-coverage.txt. When a module is above its floor for good,
# raise the floor; never lower it to make a change pass.
set -eu
module=$1
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
profile=$(mktemp)
trap 'rm -f "$profile"' EXIT
cd "$here/../../$module"
# Only packages with tests: a toolchain that Go downloaded itself cannot report on
# the others (go vet compiles those).
tested=$(go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./...)
if [ -z "$tested" ]; then
  echo "$module has no tests"
  exit 0
fi
go test ${GO_TEST_FLAGS:--race} -count=1 -coverpkg=./... -coverprofile="$profile" $tested
# Generated gRPC code and main functions say nothing about the tests.
grep -vE '\.pb\.go:|/cmd/' "$profile" >"$profile.own" || true
got=$(go tool cover -func="$profile.own" | awk '/^total:/ {sub("%", "", $3); print $3}')
rm -f "$profile.own"
floor=$(awk -v m="$module" '$1 == m {print $2}' "$here/go-coverage.txt")
echo "coverage of $module: ${got:-0}% (floor: ${floor:-none})"
awk -v got="${got:-0}" -v floor="${floor:-0}" 'BEGIN {exit got + 0 < floor + 0}' || {
  echo "::error::$module covers ${got:-0}% of its statements; it was $floor%"
  exit 1
}

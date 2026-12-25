#!/usr/bin/env bash
# Moves the example's Go port to one Laravel for Go version, to see whether
# it still behaves like the PHP app on it: the nightly compatibility job runs
# it before scripts/php-blog-e2e.sh, and so can you (it edits go.mod and
# go.sum; git checkout to undo).
#
#   scripts/compat.sh            # the newest published version, betas included
#   scripts/compat.sh v0.5.0     # a given one
set -euo pipefail
cd "$(dirname "$0")/../examples/php-blog/go"

version="${1:-}"
if [ -z "$version" ]; then
	# Outside the workspace, so the answer is the proxy's, not a module's.
	version="$(cd "$(mktemp -d)" && GOWORK=off go list -m -versions go.laravel.com | tr ' ' '\n' | tail -n 1)"
fi
pinned="$(go list -m -f '{{.Version}}' go.laravel.com)"
echo "Laravel for Go: pinned ${pinned}, testing ${version}"
if [ -n "${GITHUB_OUTPUT:-}" ]; then
	{ echo "version=${version}"; echo "pinned=${pinned}"; } >> "$GITHUB_OUTPUT"
fi

go mod edit -require="go.laravel.com@${version}"
GOWORK=off go mod tidy

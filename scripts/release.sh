#!/usr/bin/env bash
# Builds the parity release archives for six platforms into dist/,
# with a SHA-256 checksums file. The release workflow runs it on a
# v* tag; it also runs locally:
#
#   scripts/release.sh v0.1.0
#
# parity is pure Go (its SQLite driver is modernc.org/sqlite), so a plain
# cross-compile with CGO off is enough.
set -euo pipefail

version="${1:?usage: release.sh vX.Y.Z}"
case "$version" in
v[0-9]*.[0-9]*.[0-9]*) ;;
*) echo "version must look like v1.2.3, got $version" >&2; exit 2 ;;
esac

root="$(cd "$(dirname "$0")/.." && pwd)"
# An open-source release ships its licence; ALLOW_NO_LICENSE=1 is for trying
# the script before LICENSE exists.
if [ ! -f "$root/LICENSE" ] && [ -z "${ALLOW_NO_LICENSE:-}" ]; then
	echo "LICENSE is missing at the repository root" >&2
	exit 2
fi
out="$root/dist"
rm -rf "$out"
mkdir -p "$out"

for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
	os="${target%/*}" arch="${target#*/}"
	name="parity_${version#v}_${os}_${arch}"
	exe=parity
	[ "$os" = windows ] && exe=parity.exe

	stage="$out/$name"
	mkdir -p "$stage"
	(cd "$root" && GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 \
		go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$stage/$exe" ./cmd/parity)
	[ -f "$root/LICENSE" ] && cp "$root/LICENSE" "$stage/"
	cp "$root/README.md" "$stage/"

	if [ "$os" = windows ]; then
		if command -v zip >/dev/null; then
			(cd "$stage" && zip -q -r "../$name.zip" .)
		else
			(cd "$stage" && python -m zipfile -c "../$name.zip" ./*)
		fi
	else
		(cd "$stage" && tar -czf "$out/$name.tar.gz" -- *)
	fi
	rm -rf "$stage"
	echo "built $name"
done

(cd "$out" && sha256sum parity_* >checksums.txt)
echo "== $out"
ls -1 "$out"

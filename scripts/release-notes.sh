#!/bin/sh
# Write dist/RELEASE_NOTES.md from commits since the previous v* tag.
set -eu
cd "$(git rev-parse --show-toplevel)"

tag=${1:-}
outfile=${2:-dist/RELEASE_NOTES.md}

if [ -z "$tag" ]; then
	if [ "${GITHUB_REF_TYPE:-}" = tag ]; then
		tag=$GITHUB_REF_NAME
	elif git describe --tags --exact-match HEAD >/dev/null 2>&1; then
		tag=$(git describe --tags --exact-match HEAD)
	else
		tag=HEAD
	fi
fi

version=${VERSION:-}
if [ -z "$version" ]; then
	if [ "$tag" = HEAD ]; then
		version=0.1.0
	else
		version=${tag#v}
	fi
fi

prev=
if [ "$tag" != HEAD ]; then
	prev=$(git describe --tags --abbrev=0 --match 'v*' "$tag^" 2>/dev/null || true)
else
	prev=$(git describe --tags --abbrev=0 --match 'v*' HEAD 2>/dev/null || true)
fi

mkdir -p "$(dirname "$outfile")"
{
	echo "## Bula v${version}"
	echo
	if [ -n "$prev" ]; then
		echo "Changes since ${prev}:"
		echo
		git log --no-merges --pretty=format:'- %s (%h)' "${prev}..${tag}"
		echo
	else
		echo "Initial release."
		echo
		git log --no-merges --pretty=format:'- %s (%h)' "$tag"
		echo
	fi
	echo
	echo "### Artifacts"
	echo
	echo "- \`Bula.dmg\` — macOS 13+ Apple silicon app (ad hoc signed, not notarized)"
	echo "- \`bula-darwin-arm64\` — same binary as inside the app"
	echo "- \`SHA256SUMS\` — SHA-256 checksums"
	if [ -f dist/SHA256SUMS ]; then
		echo
		echo "### Checksums"
		echo
		echo '```'
		cat dist/SHA256SUMS
		echo '```'
	fi
	echo
} >"$outfile"

echo "Wrote $outfile"

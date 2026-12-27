#!/bin/sh
# Write dist/RELEASE_NOTES.md for a GitHub Release from commits since the previous v* tag.
set -eu
cd "$(git rev-parse --show-toplevel)"

tag=${1:-}
outfile=${2:-dist/RELEASE_NOTES.md}
repo=${GITHUB_REPOSITORY:-agSant01/bula}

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
	prev=$(git describe --tags --abbrev=0 --match 'v*' "${tag}^" 2>/dev/null || true)
else
	prev=$(git describe --tags --abbrev=0 --match 'v*' HEAD 2>/dev/null || true)
fi

range=
if [ -n "$prev" ] && [ "$tag" != HEAD ]; then
	range="${prev}..${tag}"
elif [ "$tag" != HEAD ]; then
	range="$tag"
fi

tmpdir=$(mktemp -d)
trap 'rm -rf "$tmpdir"' EXIT

bucket() {
	subject=$1
	case $subject in
	Fix*|fix*) printf '%s\n' fix ;;
	Improve*|Refine*|Show*|Auto-enable*) printf '%s\n' improve ;;
	Add*|Implement*) printf '%s\n' feat ;;
	Rewrite*|Drop*|Rename*|Prepare*|Merge*|Note*) printf '%s\n' maint ;;
	*) printf '%s\n' other ;;
	esac
}

# Squash-merge bodies often carry Co-authored-by trailers. Keep them out of notes.
strip_coauthor() {
	grep -v '^Co-authored-by:' || true
}

if [ -n "$range" ]; then
	git log --no-merges --format='%h' "$range" |
		while read -r hash; do
			[ -n "$hash" ] || continue
			subject=$(git log -1 --format='%B' "$hash" | strip_coauthor | awk 'NF { print; exit }')
			[ -n "$subject" ] || continue
			case $subject in
			Merge*) continue ;;
			esac
			b=$(bucket "$subject")
			echo "- $subject ($hash)" >>"$tmpdir/$b"
		done
fi

mkdir -p "$(dirname "$outfile")"
{
	echo "## Bula v${version}"
	echo
	echo "Desktop app and CLI for **macOS**, **Linux**, and **Windows**. Recipients can use the Web UI in a browser without installing Bula."
	echo
	if [ -n "$prev" ] && [ "$tag" != HEAD ]; then
		echo "### Changes since ${prev}"
	else
		echo "### Changes"
	fi
	echo
	if [ -f "$tmpdir/feat" ]; then
		echo "#### New"
		cat "$tmpdir/feat"
		echo
	fi
	if [ -f "$tmpdir/improve" ]; then
		echo "#### Improvements"
		cat "$tmpdir/improve"
		echo
	fi
	if [ -f "$tmpdir/fix" ]; then
		echo "#### Fixes"
		cat "$tmpdir/fix"
		echo
	fi
	if [ -f "$tmpdir/maint" ]; then
		echo "#### Maintenance"
		cat "$tmpdir/maint"
		echo
	fi
	if [ -f "$tmpdir/other" ]; then
		echo "#### Other"
		cat "$tmpdir/other"
		echo
	fi
	if [ ! -f "$tmpdir/feat" ] && [ ! -f "$tmpdir/improve" ] && [ ! -f "$tmpdir/fix" ] &&
		[ ! -f "$tmpdir/maint" ] && [ ! -f "$tmpdir/other" ]; then
		echo "No commits in range."
		echo
	fi
	if [ -n "$prev" ] && [ "$tag" != HEAD ]; then
		echo "[Full commit compare on GitHub](https://github.com/${repo}/compare/${prev}...${tag})"
		echo
	fi
	echo "### Artifacts"
	echo
	echo "| File | Platform | Notes |"
	echo "| --- | --- | --- |"
	if [ -f dist/Bula.dmg ]; then
		echo "| \`Bula.dmg\` | macOS 13+ Apple silicon | Desktop app (ad hoc signed, not notarized) |"
	fi
	if [ -f dist/bula-darwin-arm64 ]; then
		echo "| \`bula-darwin-arm64\` | macOS 13+ Apple silicon | CLI / same binary as in the app |"
	fi
	if [ -f dist/bula-linux-amd64 ]; then
		echo "| \`bula-linux-amd64\` | Linux x86_64 | CLI and \`bula ui\` (WebKitGTK + GTK 4) |"
	fi
	if [ -f dist/bula-windows-amd64.exe ]; then
		echo "| \`bula-windows-amd64.exe\` | Windows x86_64 | CLI and \`bula ui\` (WebView2 at run time) |"
	fi
	if [ -f dist/SHA256SUMS ]; then
		echo "| \`SHA256SUMS\` | all | SHA-256 checksums for the files above |"
	fi
	if [ ! -f dist/Bula.dmg ] && [ ! -f dist/bula-darwin-arm64 ] &&
		[ ! -f dist/bula-linux-amd64 ] && [ ! -f dist/bula-windows-amd64.exe ]; then
		echo "| (built on tag push) | macOS / Linux / Windows | See workflow artifacts if this is a draft run |"
	fi
	echo
	echo "Sharing through the default **cloudflared** path needs the \`cloudflared\` binary on the host. It is not bundled."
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

strip_coauthor <"$outfile" >"$tmpdir/notes"
mv "$tmpdir/notes" "$outfile"

echo "Wrote $outfile"

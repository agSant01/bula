#!/usr/bin/env bash
# Build bula-windows-amd64.exe from two separate checkouts of HEAD, in different
# folders, and fail unless the two binaries are byte for byte identical. The
# Windows binary is pure Go (no CGO), so it builds on any runner. A difference
# means the build picked up something from the machine: a folder path, a time
# or an environment value.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
work="$(mktemp -d)"
cleanup() {
  git -C "$root" worktree remove --force "$work/a" >/dev/null 2>&1 || true
  git -C "$root" worktree remove --force "$work/b/nested" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

git -C "$root" worktree add --quiet --detach "$work/a" HEAD
git -C "$root" worktree add --quiet --detach "$work/b/nested" HEAD

hashes=()
for dir in "$work/a" "$work/b/nested"; do
  make -C "$dir" --no-print-directory windows-dist >/dev/null
  hashes+=("$(shasum -a 256 "$dir/dist/bula-windows-amd64.exe" | cut -d' ' -f1)")
done

echo "first build:  ${hashes[0]}"
echo "second build: ${hashes[1]}"
if [ "${hashes[0]}" != "${hashes[1]}" ]; then
  echo "reproducible-check: the two builds differ" >&2
  exit 1
fi
echo "reproducible-check: identical"

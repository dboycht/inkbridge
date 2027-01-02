#!/opt/homebrew/bin/bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
version="$(<"$root/version.txt")"
if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  printf 'Invalid version in %s\n' "$root/version.txt" >&2
  exit 1
fi

name="inkbridge-$version-ipad-source"
mkdir -p "$root/.tmp" "$root/out"
stage="$(mktemp -d "$root/.tmp/ipad-source.XXXXXXXX")"
trap 'rm -rf "$stage"' EXIT

bundle="$stage/$name"
mkdir -p "$bundle/ipad"
cp "$root/LICENSE" "$root/version.txt" "$bundle/"
cp "$root/ipad/README.md" "$bundle/README.md"
cp "$root/ipad/project.yml" "$bundle/ipad/"
cp "$root/ipad/install.sh" "$bundle/ipad/"
rsync -r --prune-empty-dirs \
  --include='*/' --include='*.swift' --include='*.strings' --include='*.stringsdict' \
  --include='*.xcstrings' --include='*.plist' --include='Contents.json' \
  --include='*.png' --include='*.jpg' --include='*.pdf' --include='*.svg' --exclude='*' \
  "$root/ipad/InkBridge" "$root/ipad/Tests" "$bundle/ipad/"

(
  cd "$stage"
  zip -q -r -X "$name.zip" "$name"
)
unzip -tq "$stage/$name.zip"
mv "$stage/$name.zip" "$root/out/$name.zip"
printf '%s\n' "$root/out/$name.zip"

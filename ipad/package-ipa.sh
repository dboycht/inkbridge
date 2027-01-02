#!/opt/homebrew/bin/bash
# Builds an unsigned Release .ipa for sideloading with AltStore or Sideloadly.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
version="$(<"$root/version.txt")"
if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  printf 'Invalid version in %s\n' "$root/version.txt" >&2
  exit 1
fi

bundle="${INKBRIDGE_BUNDLE_ID:-dev.inkbridge.USBDisplay}"
work="$root/.tmp/ipad-ipa"
rm -rf "$work"
mkdir -p "$work" "$root/out"
INKBRIDGE_VERSION="$version" INKBRIDGE_BUNDLE_ID="$bundle" \
  xcodegen generate --spec "$root/ipad/project.yml" --project "$work"
xcodebuild -quiet -project "$work/InkBridge.xcodeproj" -scheme InkBridge -configuration Release \
  -destination 'generic/platform=iOS' -derivedDataPath "$work/DerivedData" \
  CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO build
mkdir "$work/Payload"
cp -R "$work/DerivedData/Build/Products/Release-iphoneos/InkBridge.app" "$work/Payload/"

name="inkbridge-$version-ipad-unsigned"
rm -f "$root/out/$name.ipa"
(
  cd "$work"
  zip -q -r -X "$root/out/$name.ipa" Payload
)
unzip -tq "$root/out/$name.ipa"
printf '%s\n' "$root/out/$name.ipa"

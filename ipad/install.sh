#!/bin/bash
# Build InkBridge for a connected iPad and install it with your own Apple ID.
#   INKBRIDGE_TEAM       your Team ID (Xcode > Settings > Accounts). Required.
#   INKBRIDGE_BUNDLE_ID  bundle identifier to sign. Default dev.inkbridge.USBDisplay;
#                        change it if your team cannot register that identifier.
#   INKBRIDGE_DEVICE     device UDID. Default: the first paired, available device.
set -eu

root="$(cd "$(dirname "$0")/.." && pwd)"
version="$(<"$root/version.txt")"
bundle="${INKBRIDGE_BUNDLE_ID:-dev.inkbridge.USBDisplay}"

if [ -z "${INKBRIDGE_TEAM:-}" ]; then
  echo "Set INKBRIDGE_TEAM to your Team ID (Xcode > Settings > Accounts), for example:" >&2
  echo "  INKBRIDGE_TEAM=ABCD1234EF bash ipad/install.sh" >&2
  exit 1
fi
if ! command -v xcodegen >/dev/null; then
  echo "Install XcodeGen first: brew install xcodegen" >&2
  exit 1
fi
device="${INKBRIDGE_DEVICE:-$(xcrun devicectl list devices \
  | grep -o -E '[0-9A-F]{8}-[0-9A-F]{16} \(UDID\)[[:space:]]+available \(paired\)' \
  | head -n 1 | cut -d' ' -f1)}"
if [ -z "$device" ]; then
  echo "No paired device is available. Connect and unlock the iPad, or set INKBRIDGE_DEVICE." >&2
  exit 1
fi

work="$root/.tmp/ipad-build"
mkdir -p "$work"
echo "InkBridge $version as $bundle for $device"
INKBRIDGE_VERSION="$version" INKBRIDGE_BUNDLE_ID="$bundle" \
  xcodegen generate --spec "$root/ipad/project.yml" --project "$work"
xcodebuild -quiet -project "$work/InkBridge.xcodeproj" -scheme InkBridge -configuration Debug \
  -destination "id=$device" -derivedDataPath "$work/DerivedData" -allowProvisioningUpdates \
  "DEVELOPMENT_TEAM=$INKBRIDGE_TEAM" build
xcrun devicectl device install app --device "$device" \
  "$work/DerivedData/Build/Products/Debug-iphoneos/InkBridge.app"
xcrun devicectl device info apps --device "$device" | grep -i inkbridge

#!/usr/bin/env bash
# Builds the phone app for iOS without signing it (ADR 0050), into
# mobile/ios/App/build/Davish-ios-unsigned.ipa. Apple lets an app onto an
# iPhone only when signed: sign this one with your own Apple ID in a
# sideloading tool, or open mobile/ios/App/App.xcodeproj in Xcode and run it
# on your phone (mobile/README.md). Needs Xcode, the core
# (scripts/mobile-core.sh ios) and the web build synced (npm run ios).
#
#   scripts/build-ios.sh [out.ipa]
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
proj=$root/mobile/ios/App
out=${1:-$proj/build/Davish-ios-unsigned.ipa}
case $out in /*) ;; *) out=$PWD/$out ;; esac
derived=$proj/build/derived

xcodebuild -project "$proj/App.xcodeproj" -scheme App -configuration Release \
  -destination 'generic/platform=iOS' -derivedDataPath "$derived" \
  CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO CODE_SIGN_IDENTITY="" \
  build

app=$(find "$derived/Build/Products/Release-iphoneos" -maxdepth 1 -name '*.app' | head -1)
[ -d "$app" ] || { echo "no .app under $derived" >&2; exit 1; }
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/Payload" "$(dirname "$out")"
cp -R "$app" "$stage/Payload/"
rm -f "$out"
(cd "$stage" && zip -qr "$out" Payload)
echo "built $out"

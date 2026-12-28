#!/usr/bin/env bash
# Fails unless this commit is the release of the given version: wails.json
# (with its Android version code) and the iOS project carry the number and
# CHANGELOG.md has its section.
# Usage: scripts/check-release.sh 1.5.2
set -euo pipefail

want="$1"
have=$(sed -n 's/.*"productVersion": *"\([^"]*\)".*/\1/p' wails.json)

if [ "$have" != "$want" ]; then
  echo "wails.json says $have but the tag says $want: tag the release commit" >&2
  exit 1
fi
# F-Droid finds the new version by this number (1.20.0 is 12000).
IFS=. read -r major minor patch <<<"${want%%-*}"
code=$((major * 10000 + minor * 100 + patch))
if ! grep -qE "\"androidVersionCode\": *$code," wails.json; then
  echo "wails.json has an androidVersionCode other than $code: set it to $code" >&2
  exit 1
fi
# The iOS project's version shows in the phone's Settings; the core takes
# its own from wails.json at build time (scripts/mobile-core.sh).
ios=mobile/ios/App/App.xcodeproj/project.pbxproj
if [ -f "$ios" ] && grep -q 'MARKETING_VERSION = ' "$ios" && grep 'MARKETING_VERSION = ' "$ios" | grep -vqF "MARKETING_VERSION = $want;"; then
  echo "$ios has a MARKETING_VERSION other than $want: set it to $want" >&2
  exit 1
fi
if ! grep -qF "## [$want]" CHANGELOG.md; then
  echo "CHANGELOG.md has no section for $want" >&2
  exit 1
fi

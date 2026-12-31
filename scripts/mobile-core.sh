#!/usr/bin/env bash
# Builds the phone app's Go core (cmd/mobilecore, ADR 0050): an Android
# library (mobile/android/app/libs/mobilecore.aar), or with "ios" an iOS
# framework for devices and the simulator
# (mobile/plugin/ios/Frameworks/Mobilecore.xcframework).
#
# gomobile needs golang.org/x/mobile in the module, and that would raise
# golang.org/x/sys and x/crypto for the desktop app too. So the build runs
# in a copy of the Go sources whose go.mod gets x/mobile; the repository's
# go.mod and the desktop's dependencies do not change. (gomobile does not
# accept GOFLAGS=-modfile.)
#
# Needs: Go, and for Android a JDK (17) and ANDROID_HOME with an NDK
# (ANDROID_NDK_HOME or the newest one under $ANDROID_HOME/ndk); for iOS,
# Xcode on a Mac.
#
#   scripts/mobile-core.sh [android|ios] [out]
#
# DAVISH_STORE=fdroid builds the core for F-Droid, which updates the app
# itself: Davish's own updates are off (cmd/mobilecore, buildStore).
set -euo pipefail

# The x/mobile commit gomobile and gobind come from. Raise it on purpose.
MOBILE_VERSION=v0.0.0-20261210021432-8278c22f72ca
# The oldest Android the core supports (Android 8.0, as the Capacitor shell).
ANDROID_API=26
# The oldest iOS, as the Capacitor shell (iOS 16).
IOS_VERSION=16

root=$(cd "$(dirname "$0")/.." && pwd)
target=android
case ${1:-} in android | ios) target=$1; shift ;; esac
if [ "$target" = ios ]; then
	out=${1:-$root/mobile/plugin/ios/Frameworks/Mobilecore.xcframework}
else
	out=${1:-$root/mobile/android/app/libs/mobilecore.aar}
fi
case $out in /*) ;; *) out=$PWD/$out ;; esac
# The app's version, for the update check: the iOS shell has no build step
# that could read wails.json, so the core carries it.
version=$(sed -n 's/.*"productVersion": *"\([^"]*\)".*/\1/p' "$root/wails.json" | head -1)

if [ "$target" = android ]; then
	: "${ANDROID_HOME:?set ANDROID_HOME to the Android SDK}"
	if [ -z "${ANDROID_NDK_HOME:-}" ]; then
		ANDROID_NDK_HOME=$(ls -d "$ANDROID_HOME"/ndk/* 2>/dev/null | sort -V | tail -1)
		export ANDROID_NDK_HOME
	fi
	[ -d "${ANDROID_NDK_HOME:-}" ] || { echo "no NDK under $ANDROID_HOME/ndk" >&2; exit 1; }
fi

if [ -n "${DAVISH_STORE:-}" ]; then
	# Go writes the folder of the source into the library (its module info),
	# so a build F-Droid must repeat byte for byte always uses this one.
	work=/tmp/davish-mobilecore
	mkdir "$work" || { echo "another build is using $work; remove it if none is" >&2; exit 1; }
else
	work=$(mktemp -d)
fi
trap 'rm -rf "$work"' EXIT
src=$work/src
mkdir -p "$src"
# The core needs only the Go module: go.mod, go.sum, cmd/ and internal/.
(cd "$root" && tar cf - go.mod go.sum cmd internal) | (cd "$src" && tar xf -)

cd "$src"
go get -tool \
	"golang.org/x/mobile/cmd/gomobile@$MOBILE_VERSION" \
	"golang.org/x/mobile/cmd/gobind@$MOBILE_VERSION"
# gomobile finds gobind on PATH; put the pinned ones there.
mkdir -p "$work/bin"
go build -o "$work/bin/" golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
export PATH="$work/bin:$PATH"
gomobile init

mkdir -p "$(dirname "$out")"
# No build ID: with it, the same source does not always give the same file,
# and F-Droid compares its build with the release's byte for byte.
ldflags="-s -w -buildid= -X davish/cmd/mobilecore.buildVersion=$version"
if [ -n "${DAVISH_STORE:-}" ]; then
	ldflags="$ldflags -X davish/cmd/mobilecore.buildStore=$DAVISH_STORE"
fi
if [ "$target" = ios ]; then
	rm -rf "$out"
	gomobile bind -v \
		-target=ios,iossimulator \
		-iosversion "$IOS_VERSION" \
		-trimpath -ldflags="$ldflags" \
		-o "$out" \
		./cmd/mobilecore
else
	gomobile bind -v \
		-target=android/arm64,android/amd64 \
		-androidapi "$ANDROID_API" \
		-javapkg app.davish \
		-trimpath -ldflags="$ldflags" \
		-o "$out" \
		./cmd/mobilecore
fi
echo "built $out"

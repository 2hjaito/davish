#!/usr/bin/env bash
# Builds the phone app's Go core (cmd/mobilecore, ADR 0050) into an Android
# library: mobile/android/app/libs/mobilecore.aar.
#
# gomobile needs golang.org/x/mobile in the module, and that would raise
# golang.org/x/sys and x/crypto for the desktop app too. So the build runs
# in a copy of the Go sources whose go.mod gets x/mobile; the repository's
# go.mod and the desktop's dependencies do not change. (gomobile does not
# accept GOFLAGS=-modfile.)
#
# Needs: Go, a JDK (17), ANDROID_HOME with an NDK (ANDROID_NDK_HOME or the
# newest one under $ANDROID_HOME/ndk).
#
#   scripts/mobile-core.sh [out.aar]
set -euo pipefail

# The x/mobile commit gomobile and gobind come from. Raise it on purpose.
MOBILE_VERSION=v0.0.0-20261210021432-8278c22f72ca
# The oldest Android the core supports (Android 8.0, as the Capacitor shell).
ANDROID_API=26

root=$(cd "$(dirname "$0")/.." && pwd)
out=${1:-$root/mobile/android/app/libs/mobilecore.aar}
case $out in /*) ;; *) out=$PWD/$out ;; esac

: "${ANDROID_HOME:?set ANDROID_HOME to the Android SDK}"
if [ -z "${ANDROID_NDK_HOME:-}" ]; then
	ANDROID_NDK_HOME=$(ls -d "$ANDROID_HOME"/ndk/* 2>/dev/null | sort -V | tail -1)
	export ANDROID_NDK_HOME
fi
[ -d "${ANDROID_NDK_HOME:-}" ] || { echo "no NDK under $ANDROID_HOME/ndk" >&2; exit 1; }

work=$(mktemp -d)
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
gomobile bind -v \
	-target=android/arm64,android/amd64 \
	-androidapi "$ANDROID_API" \
	-javapkg app.davish \
	-trimpath -ldflags="-s -w" \
	-o "$out" \
	./cmd/mobilecore
echo "built $out"

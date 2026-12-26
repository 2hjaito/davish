#!/usr/bin/env bash
# Signs the phone app's release APK with the project's Android key (ADR
# 0050). The key never reaches the command line or the log:
#   ANDROID_KEYSTORE           path to the keystore (scripts/android-keystore.sh)
#   ANDROID_KEYSTORE_PASSWORD  its password; the key "davish" uses the same one
# Usage: scripts/sign-apk.sh unsigned.apk signed.apk
set -euo pipefail

in=${1:?unsigned apk}
out=${2:?signed apk}
: "${ANDROID_KEYSTORE:?ANDROID_KEYSTORE is not set}"
: "${ANDROID_KEYSTORE_PASSWORD:?ANDROID_KEYSTORE_PASSWORD is not set}"
: "${ANDROID_HOME:?ANDROID_HOME is not set}"

tools=$(find "$ANDROID_HOME/build-tools" -mindepth 1 -maxdepth 1 -type d | sort -V | tail -1)
test -x "$tools/apksigner" || { echo "no apksigner under $ANDROID_HOME/build-tools" >&2; exit 1; }

aligned=$(mktemp "${TMPDIR:-/tmp}/davish-apk.XXXXXX")
trap 'rm -f "$aligned"' EXIT
"$tools/zipalign" -p -f 4 "$in" "$aligned"
"$tools/apksigner" sign \
  --ks "$ANDROID_KEYSTORE" --ks-key-alias davish \
  --ks-pass env:ANDROID_KEYSTORE_PASSWORD --key-pass env:ANDROID_KEYSTORE_PASSWORD \
  --out "$out" "$aligned"
# Prints the certificate's digest, the one README tells users to compare.
"$tools/apksigner" verify --print-certs "$out" | grep -i 'SHA-256'

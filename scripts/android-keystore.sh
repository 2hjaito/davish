#!/usr/bin/env bash
# Makes the project's Android signing key, once (ADR 0050). Every later
# APK must be signed with it, or Android refuses to install it over the
# last one: keep the file and its password the way the update signing key
# is kept, and never commit them.
#
# keytool asks for the password; nothing here writes it anywhere. Then put
# the key into the release environment (only v* tags, after approval):
#   base64 < ~/.config/davish-release/android.jks | gh secret set ANDROID_KEYSTORE_B64 --env release
#   gh secret set ANDROID_KEYSTORE_PASSWORD --env release
set -euo pipefail

dir="$HOME/.config/davish-release"
ks="$dir/android.jks"
if [ -e "$ks" ]; then
  echo "$ks exists; it is the key users' installs trust, so it is never replaced." >&2
  exit 1
fi
mkdir -p "$dir"
chmod 700 "$dir"
keytool -genkeypair -v -keystore "$ks" -storetype PKCS12 -alias davish \
  -keyalg RSA -keysize 4096 -validity 10000 -dname "CN=Davish"
chmod 600 "$ks"
keytool -list -v -keystore "$ks" -alias davish | grep -i 'SHA256:'

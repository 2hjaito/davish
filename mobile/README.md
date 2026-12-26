# Davish for phones

The phone app (ADR 0050): a Capacitor shell around the same frontend and Go
code as the desktop app. Android first; iOS later.

| Part | Where |
|---|---|
| Go core (SSH, services, everything in `internal/*`) | `../cmd/mobilecore`, built with gomobile into `android/app/libs/mobilecore.aar` |
| Web UI | `../frontend`, built with `npm run build:mobile` into `../frontend/dist-mobile` |
| Bridge, web side | `../frontend/src/lib/api/mobile/` |
| Bridge, Android side | `android/app/src/main/java/app/davish/mobile/` (plugin `DavishCore`, Keystore keyring, fingerprint unlock) |

## Build the debug APK

Needs Go, Node, JDK 17 for gomobile and JDK 21 for Gradle, and the Android SDK
with an NDK (`ANDROID_HOME`). Android Studio is not needed.

```bash
cd mobile
npm ci
JAVA_HOME=<jdk 17> npm run core   # the Go core: android/app/libs/mobilecore.aar
JAVA_HOME=<jdk 21> npm run apk    # web build, cap sync, gradlew assembleDebug
adb install -r android/app/build/outputs/apk/debug/app-debug.apk
```

Run `npm run core` again after a change in Go, `npm run apk` after a change in
the frontend.

## Release APK

A tag's release job builds `npm run apk:release` (unsigned) and signs it with
the project's key in the `release` environment (`.github/workflows/release.yml`).
The key is made once with `scripts/android-keystore.sh` and kept like the
update signing key: every later APK must carry the same signature or Android
refuses to install it over the last one. To sign by hand:

```bash
JAVA_HOME=<jdk 21> npm run apk:release
read -rs ANDROID_KEYSTORE_PASSWORD && export ANDROID_KEYSTORE_PASSWORD  # typed, not in the history
ANDROID_KEYSTORE=~/.config/davish-release/android.jks \
  ../scripts/sign-apk.sh android/app/build/outputs/apk/release/app-release-unsigned.apk Davish-android.apk
```

## Try it against the test server

Never point a development build at a real server. Start the throwaway sshd
(`make sshd-up` at the repository root); the emulator reaches the host's
`127.0.0.1:2222` as `10.0.2.2:2222`. The test server takes keys only: copy
`test/sshd/keys/client_ed25519` into the app's own folder with
`adb shell run-as app.davish.mobile` (to `files/davish/.ssh/id_ed25519`), then
add the server with user `tester` and Automatic login.

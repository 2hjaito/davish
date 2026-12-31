# Davish for phones

The phone app (ADR 0050): a Capacitor shell around the same frontend and Go
code as the desktop app, on Android and iOS.

| Part | Where |
|---|---|
| Go core (SSH, services, everything in `internal/*`) | `../cmd/mobilecore`, built with gomobile into `android/app/libs/mobilecore.aar` |
| Web UI | `../frontend`, built with `npm run build:mobile` into `../frontend/dist-mobile` |
| Bridge, web side | `../frontend/src/lib/api/mobile/` |
| Bridge, iOS side | `plugin/` (a local Capacitor plugin, `DavishCore`: Keychain keyring, Face ID unlock), which `cap sync` adds to `ios/App` |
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

## The build for F-Droid

`npm run apk:fdroid` builds the APK F-Droid publishes: the same app without
Davish's own updates (no check, no download, no install permission), since
F-Droid updates it. The core must be built for it too:

```bash
DAVISH_STORE=fdroid JAVA_HOME=<jdk 17> npm run core
JAVA_HOME=<jdk 21> npm run apk:fdroid
```

A release attaches it, signed, as `Davish-…-fdroid.apk`. F-Droid builds the tag
itself and publishes our APK, with our signature, only when both are the same
byte for byte. So a build must not depend on where or when it runs: keep the
Go toolchain (`go.mod`), the NDK and Node (`release.yml`) and `x/mobile`
(`scripts/mobile-core.sh`) pinned, and raise them in F-Droid's recipe
(`metadata/app.davish.mobile.yml` in fdroiddata) at the same time. The
store's texts and pictures are in `fastlane/metadata/android/`.

`androidVersionCode` in `wails.json` goes up with `productVersion` (1.20.0 is
12000): F-Droid finds a new version by it. The build fails when they disagree.

## iOS: build it yourself

Davish is not on the App Store yet. Apple lets an app onto an iPhone only when
it is signed, so either:

- **Sideload the release's IPA.** Each release has
  `Davish-…-ios-unsigned.ipa`. A sideloading tool (Sideloadly, AltStore and
  the like) signs it with your own Apple ID and installs it. With a free
  Apple ID the signature lasts 7 days; the tool can renew it.
- **Build from source in Xcode** (on a Mac, Xcode 16 or later). With a free
  Apple ID the app runs for 7 days before you build it again; a paid
  developer account makes it a year.

  ```bash
  cd mobile
  npm ci
  npm run core:ios   # the Go core: plugin/ios/Frameworks/Mobilecore.xcframework
  npm run ios        # web build and cap sync ios
  open ios/App/App.xcodeproj
  ```

  In Xcode, select the **App** target → **Signing & Capabilities**, choose
  your team (your Apple ID), and change the bundle identifier to one of your
  own if Xcode says it is taken. Do the same for the **DavishWidget**
  target (the home-screen widget) and the **DavishShare** target (Davish in
  the share sheet). The three share data through the App Group
  `group.app.davish.mobile`: if Xcode refuses it, add an App Group of your
  own to all three targets and use its name in `DavishWidget.swift`,
  `DavishShare/ShareViewController.swift`, `App/StatusIntent.swift` and
  `plugin/ios/Sources/DavishCorePlugin/DavishCorePlugin.swift`; without one
  the widget only shows "Davish", and files shared to Davish do not reach
  it. Plug in the iPhone, pick it as the run
  destination and press Run. The first time, the iPhone asks you to trust
  the developer in **Settings → General → VPN & Device Management**, and to
  turn on **Developer Mode** in **Settings → Privacy & Security**.

`scripts/build-ios.sh` builds the unsigned IPA the release attaches.

iOS lets no app install another, so Davish's update check on an iPhone only
says a new version is out and opens the release page.

## Try it against the test server

Never point a development build at a real server. Start the throwaway sshd
(`make sshd-up` at the repository root); the emulator reaches the host's
`127.0.0.1:2222` as `10.0.2.2:2222`. The test server takes keys only: copy
`test/sshd/keys/client_ed25519` into the app's own folder with
`adb shell run-as app.davish.mobile` (to `files/davish/.ssh/id_ed25519`), then
add the server with user `tester` and Automatic login.

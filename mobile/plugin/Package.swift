// swift-tools-version: 5.9
import PackageDescription

// The iOS side of the bridge to the Go core (ADR 0050). Mobilecore.xcframework
// is built by `scripts/mobile-core.sh ios`; cap sync points the Capacitor
// dependency at the app's own copy of @capacitor/ios.
let package = Package(
    name: "DavishCore",
    platforms: [.iOS(.v16)],
    products: [
        .library(name: "DavishCore", targets: ["DavishCorePlugin"])
    ],
    dependencies: [
        .package(name: "capacitor-ios", path: "../ios/App/CapApp-SPM/symlinks/capacitor-ios")
    ],
    targets: [
        .binaryTarget(name: "Mobilecore", path: "ios/Frameworks/Mobilecore.xcframework"),
        .target(
            name: "DavishCorePlugin",
            dependencies: [
                .product(name: "Capacitor", package: "capacitor-ios"),
                "Mobilecore"
            ],
            path: "ios/Sources/DavishCorePlugin",
            linkerSettings: [
                .linkedFramework("LocalAuthentication"),
                .linkedFramework("Security"),
                .linkedFramework("WidgetKit"),
                // Go's DNS resolver on iOS.
                .linkedLibrary("resolv"),
            ]
        )
    ]
)

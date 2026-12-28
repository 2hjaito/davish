import SwiftUI
import Capacitor

@main
struct CapacitorApp: App {
    @UIApplicationDelegateAdaptor(AppDelegate.self) var appDelegate

    var body: some Scene {
        WindowGroup {
            CapacitorView()
                .ignoresSafeArea()
                .onOpenURL { url in
                    // A davish:// link goes to the webview through the
                    // DavishCore plugin; anything else to Capacitor as before.
                    if url.scheme?.lowercased() == "davish" {
                        DeepLink.handle(url)
                    } else {
                        SceneDelegateProxy.shared.handle(openURL: url)
                    }
                }
                .onContinueUserActivity(NSUserActivityTypeBrowsingWeb) { activity in
                    SceneDelegateProxy.shared.handle(userActivity: activity)
                }
        }
    }
}

/// Hands a davish:// link (a group invitation from davish.app/join) to the
/// DavishCore plugin, which opens the Access app with it filled in. Kept in
/// UserDefaults too, for a link that launched the app before the plugin
/// loaded. Nothing is accepted by arriving.
enum DeepLink {
    static let pendingKey = "davish.link"
    static let notification = Notification.Name("davish.link")
    /// The longest link passed on (frontend/src/lib/deeplink.ts reads it).
    static let maxLength = 12 * 1024

    static func handle(_ url: URL) {
        let text = url.absoluteString
        guard text.count <= maxLength else { return }
        UserDefaults.standard.set(text, forKey: pendingKey)
        NotificationCenter.default.post(name: notification, object: nil)
    }
}

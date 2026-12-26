import UIKit

// Deliberately empty. SwiftUI owns the window, and a scene delegate that implements
// scene(_:openURLContexts:) would take URL delivery away from App.swift's .onOpenURL.
// This exists so per-scene UIKit APIs that SwiftUI does not surface have somewhere to go:
// here, the Home Screen quick action (long-press the icon → Terminal).
class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options connectionOptions: UIScene.ConnectionOptions) {
        if let item = connectionOptions.shortcutItem {
            QuickAction.handle(item)
        }
    }

    func windowScene(_ windowScene: UIWindowScene, performActionFor shortcutItem: UIApplicationShortcutItem, completionHandler: @escaping (Bool) -> Void) {
        completionHandler(QuickAction.handle(shortcutItem))
    }
}

/// Hands a quick action to the DavishCore plugin, which opens the app it
/// names in the webview. Kept in UserDefaults too, for a launch before the
/// plugin has loaded; the plugin takes it from there.
enum QuickAction {
    static let pendingKey = "davish.quickAction"
    static let notification = Notification.Name("davish.quickAction")

    @discardableResult
    static func handle(_ item: UIApplicationShortcutItem) -> Bool {
        guard item.type == "app.davish.mobile.terminal" else { return false }
        UserDefaults.standard.set("terminal", forKey: pendingKey)
        NotificationCenter.default.post(name: notification, object: nil)
        return true
    }
}

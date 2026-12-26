import UIKit
import Capacitor
import UserNotifications

class AppDelegate: NSObject, UIApplicationDelegate, UNUserNotificationCenterDelegate {
    func application(_ application: UIApplication, didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]?) -> Bool {
        // Set before launch ends, so a tap that starts the app is not lost.
        UNUserNotificationCenter.current().delegate = self
        return true
    }

    /// A tapped alert notification (DavishCorePlugin.alert): kept in
    /// UserDefaults for a tap that started the app, and posted for one
    /// that came while it ran, as the Home Screen quick action is; the
    /// plugin passes it to the webview, which opens what the alert is about.
    func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        didReceive response: UNNotificationResponse,
        withCompletionHandler completionHandler: @escaping () -> Void
    ) {
        let info = response.notification.request.content.userInfo
        if let id = info["alertID"] as? String {
            UserDefaults.standard.set(["id": id, "serverID": info["serverID"] as? String ?? ""], forKey: Self.alertKey)
            NotificationCenter.default.post(name: Self.alertNotification, object: nil)
        }
        completionHandler()
    }

    static let alertKey = "davish.openAlert"
    static let alertNotification = Notification.Name("davish.openAlert")

    func application(
        _ application: UIApplication,
        configurationForConnecting connectingSceneSession: UISceneSession,
        options: UIScene.ConnectionOptions
    ) -> UISceneConfiguration {
        let configuration = UISceneConfiguration(name: nil, sessionRole: connectingSceneSession.role)
        configuration.delegateClass = SceneDelegate.self
        return configuration
    }

    func application(
        _ application: UIApplication,
        supportedInterfaceOrientationsFor window: UIWindow?
    ) -> UIInterfaceOrientationMask {
        ApplicationDelegateProxy.shared.application(application, supportedInterfaceOrientationsFor: window)
    }
}

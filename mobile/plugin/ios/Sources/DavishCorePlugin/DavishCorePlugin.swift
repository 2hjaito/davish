import Capacitor
import Foundation
import UniformTypeIdentifiers
import LocalAuthentication
import Network
import Mobilecore
import UIKit
import UserNotifications
import WidgetKit

/// The Go core (cmd/mobilecore, ADR 0050) for the webview, as on Android:
/// "call" runs one of the desktop bindings by name, and the core's events
/// arrive as "event" listeners with the payload as JSON.
/// frontend/src/lib/api/mobile/bridge.ts is the other side.
@objc(DavishCorePlugin)
public class DavishCorePlugin: CAPPlugin, CAPBridgedPlugin {
    public let identifier = "DavishCorePlugin"
    public let jsName = "DavishCore"
    public let pluginMethods: [CAPPluginMethod] = [
        CAPPluginMethod(name: "call", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "openUrl", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "background", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "haptic", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "shareFile", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "widget", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "biometry", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "shareText", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "shareImage", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "askNotify", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "alertConfig", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "pickFiles", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "clipboardRead", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "confirmBiometric", returnType: CAPPluginReturnPromise),
    ]

    // A binding can wait seconds on a server (connect, a sudo command), so
    // calls run side by side, off the main thread.
    private let calls = DispatchQueue(label: "app.davish.core.calls", qos: .userInitiated, attributes: .concurrent)
    private var sink: EventSink?
    private let pathMonitor = NWPathMonitor()

    override public func load() {
        // The Home Screen quick action (mobile/ios/App/App/SceneDelegate.swift):
        // one that launched the app waits in UserDefaults, a later one is posted.
        NotificationCenter.default.addObserver(forName: Notification.Name("davish.quickAction"), object: nil, queue: .main) { [weak self] _ in
            self?.takeQuickAction()
        }
        takeQuickAction()
        // A davish:// link (mobile/ios/App/App/App.swift), the same way.
        NotificationCenter.default.addObserver(forName: Notification.Name("davish.link"), object: nil, queue: .main) { [weak self] _ in
            self?.takeLink()
        }
        takeLink()
        // A tapped alert notification (mobile/ios/App/App/AppDelegate.swift).
        NotificationCenter.default.addObserver(forName: Notification.Name("davish.openAlert"), object: nil, queue: .main) { [weak self] _ in
            self?.takeOpenAlert()
        }
        takeOpenAlert()
        // Files from the share extension (mobile/ios/App/DavishShare), now
        // and each time Davish comes back to the front.
        NotificationCenter.default.addObserver(forName: UIApplication.willEnterForegroundNotification, object: nil, queue: .main) { [weak self] _ in
            self?.takeSharedFiles()
        }
        takeSharedFiles()
        // A new path (Wi-Fi to mobile data, say): connections made over the
        // old one are likely dead, so the webview has them checked at once.
        pathMonitor.pathUpdateHandler = { [weak self] path in
            if path.status == .satisfied { self?.notifyListeners("network", data: [:]) }
        }
        pathMonitor.start(queue: DispatchQueue(label: "app.davish.network"))
        let sink = EventSink(plugin: self)
        self.sink = sink
        var err: NSError?
        // The version is the one built into the core (scripts/mobile-core.sh).
        MobilecoreStart(Self.dataDir().path, "", Self.deviceName(), KeychainKeyring(), FaceID(), sink, &err)
        if let err {
            // Calls then answer "core not started"; the reason is not a secret.
            NSLog("DavishCore: core did not start: %@", err.localizedDescription)
        }
    }

    /// Passes a tapped alert to the webview, as Android's notification does
    /// ("openAlert" with its id and server; kept until the webview listens).
    private func takeOpenAlert() {
        guard let a = UserDefaults.standard.dictionary(forKey: "davish.openAlert") else { return }
        UserDefaults.standard.removeObject(forKey: "davish.openAlert")
        notifyListeners("openAlert", data: ["id": a["id"] as? String ?? "", "serverID": a["serverID"] as? String ?? ""], retainUntilConsumed: true)
    }

    /// Passes a pending davish:// link to the webview, as Android's VIEW
    /// intent does ("link" with the url; kept until the webview listens).
    private func takeLink() {
        guard let url = UserDefaults.standard.string(forKey: "davish.link") else { return }
        UserDefaults.standard.removeObject(forKey: "davish.link")
        notifyListeners("link", data: ["url": url], retainUntilConsumed: true)
    }

    /// Passes a pending quick action to the webview, as Android's shortcut
    /// does ("open" with the app; kept until the webview listens).
    private func takeQuickAction() {
        guard let app = UserDefaults.standard.string(forKey: "davish.quickAction") else { return }
        UserDefaults.standard.removeObject(forKey: "davish.quickAction")
        notifyListeners("open", data: ["app": app], retainUntilConsumed: true)
    }

    /// Moves what the share extension left in the App Group (Inbox/<batch>/
    /// <n>/<name>) into one folder of Davish's cache, emptied first, and
    /// posts the paths as Android's share intent does ("shareFiles", kept
    /// until the webview listens). The App Group keeps nothing afterwards.
    private func takeSharedFiles() {
        let fm = FileManager.default
        guard let group = fm.containerURL(forSecurityApplicationGroupIdentifier: "group.app.davish.mobile") else { return }
        let inbox = group.appendingPathComponent("Inbox", isDirectory: true)
        guard let batches = try? fm.contentsOfDirectory(at: inbox, includingPropertiesForKeys: nil), !batches.isEmpty else { return }
        let dir = Self.dataDir().appendingPathComponent("cache/share", isDirectory: true)
        try? fm.removeItem(at: dir)
        var paths: [String] = []
        for batch in batches.sorted(by: { $0.lastPathComponent < $1.lastPathComponent }) {
            let slots = (try? fm.contentsOfDirectory(at: batch, includingPropertiesForKeys: nil)) ?? []
            for slot in slots.sorted(by: { (Int($0.lastPathComponent) ?? 0) < (Int($1.lastPathComponent) ?? 0) }) {
                for file in (try? fm.contentsOfDirectory(at: slot, includingPropertiesForKeys: nil)) ?? [] {
                    let into = dir.appendingPathComponent(String(paths.count), isDirectory: true)
                    let out = into.appendingPathComponent(file.lastPathComponent)
                    do {
                        try fm.createDirectory(at: into, withIntermediateDirectories: true)
                        try fm.moveItem(at: file, to: out)
                        paths.append(out.path)
                    } catch {
                        continue
                    }
                }
            }
            try? fm.removeItem(at: batch)
        }
        if !paths.isEmpty {
            notifyListeners("shareFiles", data: ["paths": paths], retainUntilConsumed: true)
        }
    }

    /// Application Support/davish, kept out of iCloud and device backups as
    /// Android keeps its data out of its backups.
    private static func dataDir() -> URL {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        var dir = base.appendingPathComponent("davish", isDirectory: true)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        try? dir.setResourceValues(values)
        return dir
    }

    /// The model, such as "iPhone"; iOS gives apps no personal device name.
    private static func deviceName() -> String {
        UIDevice.current.model
    }

    @objc func call(_ call: CAPPluginCall) {
        guard let method = call.getString("method") else {
            call.reject("{\"code\":\"INVALID_INPUT\",\"message\":\"no method\"}")
            return
        }
        let args = call.getString("args") ?? "[]"
        calls.async {
            var err: NSError?
            let result = MobilecoreCall(method, args, &err)
            if let err {
                // The message is the {code,message} JSON lib/api reads.
                call.reject(err.localizedDescription)
            } else {
                call.resolve(["result": result])
            }
        }
    }

    /// Opens an https link in Safari; anything else is refused, so a page
    /// in the webview cannot start another app through a crafted scheme.
    @objc func openUrl(_ call: CAPPluginCall) {
        guard let url = URL(string: call.getString("url") ?? ""), url.scheme == "https", url.host?.isEmpty == false else {
            call.reject("not an https link")
            return
        }
        DispatchQueue.main.async {
            UIApplication.shared.open(url) { ok in
                ok ? call.resolve() : call.reject("no browser")
            }
        }
    }

    /// Offers a file Files downloaded to the share sheet, to save it to the
    /// Files app or open it elsewhere. Only files in Davish's download folder.
    @objc func shareFile(_ call: CAPPluginCall) {
        let dir = Self.dataDir().appendingPathComponent("Downloads", isDirectory: true).resolvingSymlinksInPath().path + "/"
        let file = URL(fileURLWithPath: call.getString("path") ?? "").resolvingSymlinksInPath()
        guard file.path.hasPrefix(dir), FileManager.default.fileExists(atPath: file.path) else {
            call.reject("not a downloaded file")
            return
        }
        DispatchQueue.main.async {
            guard let vc = self.bridge?.viewController else {
                call.reject("no window")
                return
            }
            let sheet = UIActivityViewController(activityItems: [file], applicationActivities: nil)
            // An iPad shows the sheet as a popover, which needs an anchor.
            sheet.popoverPresentationController?.sourceView = vc.view
            sheet.popoverPresentationController?.sourceRect = CGRect(x: vc.view.bounds.midX, y: vc.view.bounds.maxY, width: 0, height: 0)
            vc.present(sheet, animated: true)
            call.resolve()
        }
    }

    /// The home-screen widget's rows, as JSON: kept in the App Group the
    /// widget reads (mobile/ios/App/DavishWidget), then the widget redraws.
    @objc func widget(_ call: CAPPluginCall) {
        let rows = call.getString("rows") ?? "[]"
        guard rows.utf8.count <= 8192, let shared = UserDefaults(suiteName: "group.app.davish.mobile") else {
            call.reject("cannot keep the widget's rows")
            return
        }
        shared.set(rows, forKey: "rows")
        shared.set(Date().timeIntervalSince1970, forKey: "at")
        WidgetCenter.shared.reloadAllTimelines()
        call.resolve()
    }

    /// Which biometric this iPhone has, for the lock screen's words:
    /// "face", "touch" or "none".
    @objc func biometry(_ call: CAPPluginCall) {
        let ctx = LAContext()
        _ = ctx.canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: nil)
        switch ctx.biometryType {
        case .faceID: call.resolve(["kind": "face"])
        case .touchID: call.resolve(["kind": "touch"])
        default: call.resolve(["kind": "none"])
        }
    }

    /// Offers text to the share sheet (the sync Emergency Kit, a server's
    /// status): nothing is written to the phone's storage on the way.
    @objc func shareText(_ call: CAPPluginCall) {
        let text = call.getString("text") ?? ""
        guard !text.isEmpty, text.count <= 16384 else {
            call.reject("no text")
            return
        }
        present(call, items: [text])
    }

    /// Offers a server's status picture to the share sheet, from memory.
    @objc func shareImage(_ call: CAPPluginCall) {
        guard let data = Data(base64Encoded: call.getString("png") ?? ""), data.count <= 8 * 1024 * 1024,
              let image = UIImage(data: data) else {
            call.reject("not a picture")
            return
        }
        present(call, items: [image])
    }

    /// Face ID or Touch ID before a destructive action, when Settings →
    /// Security says so. An iPhone without one set up passes.
    @objc func confirmBiometric(_ call: CAPPluginCall) {
        let ctx = LAContext()
        guard ctx.canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: nil) else {
            call.resolve(["ok": true])
            return
        }
        ctx.evaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, localizedReason: call.getString("reason") ?? "Davish") { ok, _ in
            call.resolve(["ok": ok])
        }
    }

    /// The clipboard's text, for Paste: iOS shows its own "Allow Paste".
    @objc func clipboardRead(_ call: CAPPluginCall) {
        DispatchQueue.main.async {
            call.resolve(["text": UIPasteboard.general.string ?? ""])
        }
    }

    /// Asks for permission to notify; iOS asks once and remembers.
    @objc func askNotify(_ call: CAPPluginCall) {
        UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound]) { _, _ in
            call.resolve()
        }
    }

    /// The words for alert notifications and whether the app lock is on,
    /// set by the webview while it runs: it sleeps in the background.
    fileprivate var alertBody = ""
    fileprivate var accessBody = ""
    fileprivate var alertLocked = false
    fileprivate var alerted = Set<String>()
    fileprivate var servers: [String: String] = [:]

    @objc func alertConfig(_ call: CAPPluginCall) {
        alertBody = call.getString("body") ?? ""
        accessBody = call.getString("access") ?? ""
        alertLocked = call.getBool("locked") ?? false
        call.resolve()
    }

    /// A warning or an error the core raised while Davish is not active,
    /// once per alert: the server's name (none with the app lock on).
    fileprivate func alert(_ payload: String) {
        guard let data = payload.data(using: .utf8),
              let a = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let id = a["id"] as? String, let level = a["level"] as? String else { return }
        DispatchQueue.main.async {
            if UIApplication.shared.applicationState == .active || self.alertBody.isEmpty {
                self.alerted.insert(id)
                return
            }
            guard level == "warn" || level == "error", !self.alerted.contains(id) else { return }
            self.alerted.insert(id)
            let content = UNMutableNotificationContent()
            content.title = self.alertLocked ? "Davish" : (self.serverName(a["serverID"] as? String) ?? "Davish")
            content.body = self.alertBody
            content.sound = .default
            // Only ids: what a tap opens (AppDelegate), nothing to read.
            content.userInfo = ["alertID": id, "serverID": a["serverID"] as? String ?? ""]
            UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: "davish-\(id)", content: content, trigger: nil))
        }
    }

    /// Davish Access mail arrived while Davish is not active (ADR 0051): one
    /// generic notification, with no name or server in it.
    fileprivate func accessArrived() {
        DispatchQueue.main.async {
            guard UIApplication.shared.applicationState != .active, !self.accessBody.isEmpty else { return }
            let content = UNMutableNotificationContent()
            content.title = "Davish"
            content.body = self.accessBody
            content.sound = .default
            // A tap opens Davish Access (AppDelegate passes the id on).
            content.userInfo = ["alertID": "access-inbox", "serverID": ""]
            UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: "davish-access-inbox", content: content, trigger: nil))
        }
    }

    /// A server's name from the rows the widgets get.
    private func serverName(_ id: String?) -> String? {
        guard let id, let json = UserDefaults(suiteName: "group.app.davish.mobile")?.string(forKey: "rows"),
              let rows = try? JSONSerialization.jsonObject(with: Data(json.utf8)) as? [[String: Any]] else { return nil }
        return rows.first { ($0["id"] as? String) == id }?["name"] as? String
    }

    private var picker: FilePicker?

    /// Picks files to upload with the Files app's picker, and copies them
    /// into one folder of Davish's cache, emptied first; resolves their paths.
    @objc func pickFiles(_ call: CAPPluginCall) {
        DispatchQueue.main.async {
            guard let vc = self.bridge?.viewController else {
                call.reject("no window")
                return
            }
            let dir = Self.dataDir().appendingPathComponent("cache/upload", isDirectory: true)
            let p = FilePicker(into: dir) { paths in
                call.resolve(["paths": paths])
                self.picker = nil
            }
            self.picker = p
            let doc = UIDocumentPickerViewController(forOpeningContentTypes: [.item], asCopy: true)
            doc.allowsMultipleSelection = true
            doc.delegate = p
            vc.present(doc, animated: true)
        }
    }

    /// Shows the share sheet with items, anchored for an iPad's popover.
    private func present(_ call: CAPPluginCall, items: [Any]) {
        DispatchQueue.main.async {
            guard let vc = self.bridge?.viewController else {
                call.reject("no window")
                return
            }
            let sheet = UIActivityViewController(activityItems: items, applicationActivities: nil)
            sheet.popoverPresentationController?.sourceView = vc.view
            sheet.popoverPresentationController?.sourceRect = CGRect(x: vc.view.bounds.midX, y: vc.view.bounds.maxY, width: 0, height: 0)
            vc.present(sheet, animated: true)
            call.resolve()
        }
    }

    /// A short buzz for a confirmed destructive action.
    @objc func haptic(_ call: CAPPluginCall) {
        DispatchQueue.main.async {
            UINotificationFeedbackGenerator().notificationOccurred(.warning)
            call.resolve()
        }
    }

    /// Android's "go behind the launcher"; iOS has no such thing for an app.
    @objc func background(_ call: CAPPluginCall) {
        call.resolve()
    }

    fileprivate func emit(name: String, payload: String) {
        if name == "notify:new" { alert(payload) }
        if name == "access:inbox" { accessArrived() }
        notifyListeners("event", data: ["name": name, "payload": payload])
    }
}

/// Receives the core's events on its own threads.
final class EventSink: NSObject, MobilecoreEventsProtocol {
    private weak var plugin: DavishCorePlugin?

    init(plugin: DavishCorePlugin) {
        self.plugin = plugin
    }

    func emit(_ name: String?, payloadJSON: String?) {
        plugin?.emit(name: name ?? "", payload: payloadJSON ?? "null")
    }
}

/// Copies what the document picker gives into dir, one folder per file so
/// two files of the same name both go.
final class FilePicker: NSObject, UIDocumentPickerDelegate {
    private let dir: URL
    private let done: ([String]) -> Void

    init(into dir: URL, done: @escaping ([String]) -> Void) {
        self.dir = dir
        self.done = done
    }

    func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
        let fm = FileManager.default
        try? fm.removeItem(at: dir)
        var paths: [String] = []
        for (i, url) in urls.enumerated() {
            let into = dir.appendingPathComponent(String(i), isDirectory: true)
            let out = into.appendingPathComponent(url.lastPathComponent)
            do {
                try fm.createDirectory(at: into, withIntermediateDirectories: true)
                try fm.copyItem(at: url, to: out)
                paths.append(out.path)
            } catch {
                continue
            }
        }
        done(paths)
    }

    func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) {
        done([])
    }
}

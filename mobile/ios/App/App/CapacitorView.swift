import SwiftUI
import Capacitor

public struct CapacitorView: UIViewControllerRepresentable {
    public func makeUIViewController(context: Context) -> CAPBridgeViewController {
        BridgeViewController()
    }

    public func updateUIViewController(_ vc: CAPBridgeViewController, context: Context) {}
}

/// Serves the web build with AppRouter in place of Capacitor's own.
final class BridgeViewController: CAPBridgeViewController {
    override func router() -> Router { AppRouter() }
}

/// Maps a request path to a file of the web build. Capacitor's router reads
/// the extension from URL(fileURLWithPath:), which resolves an empty path
/// (the first load, capacitor://localhost) against the working directory: on
/// a device that has an extension, so it served the public folder itself and
/// the webview stayed black. This one reads the extension from the path.
struct AppRouter: Router {
    var basePath: String = ""

    func route(for path: String) -> String {
        if (path as NSString).pathExtension.isEmpty {
            return basePath + "/index.html"
        }
        return basePath + path
    }
}

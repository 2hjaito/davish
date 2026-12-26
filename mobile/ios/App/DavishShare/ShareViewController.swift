import UIKit
import UniformTypeIdentifiers

// "Davish" in the iPhone's share sheet: the twin of Android's SEND intent.
// An extension cannot open its app, so it copies what was shared into the
// App Group (Inbox/<batch>/<n>/<name>) and says so; the next time Davish
// comes to the front it moves the files into its cache and asks which
// folder of the server they go to (DavishCorePlugin.takeSharedFiles).
// Nothing is sent anywhere from here.

let davishAppGroup = "group.app.davish.mobile"

final class ShareViewController: UIViewController {
    private let label = UILabel()

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        label.numberOfLines = 0
        label.textAlignment = .center
        label.font = .preferredFont(forTextStyle: .body)
        label.text = NSLocalizedString("share.saving", comment: "")
        label.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(label)
        let margins = view.layoutMarginsGuide
        NSLayoutConstraint.activate([
            label.centerYAnchor.constraint(equalTo: view.centerYAnchor),
            label.leadingAnchor.constraint(equalTo: margins.leadingAnchor, constant: 16),
            label.trailingAnchor.constraint(equalTo: margins.trailingAnchor, constant: -16),
        ])
        Task { await save() }
    }

    private func save() async {
        let fm = FileManager.default
        guard let group = fm.containerURL(forSecurityApplicationGroupIdentifier: davishAppGroup) else {
            finish(saved: 0)
            return
        }
        let stamp = Int(Date().timeIntervalSince1970 * 1000)
        let batch = group.appendingPathComponent("Inbox/\(stamp)-\(UUID().uuidString)", isDirectory: true)
        let providers = (extensionContext?.inputItems as? [NSExtensionItem] ?? []).flatMap { $0.attachments ?? [] }
        var saved = 0
        for provider in providers {
            let into = batch.appendingPathComponent(String(saved), isDirectory: true)
            if await Self.copy(provider, into: into) { saved += 1 }
        }
        if saved == 0 { try? fm.removeItem(at: batch) }
        finish(saved: saved)
    }

    /// Copies the provider's file into dir under its own name; false when it
    /// has no file (a bare link or text) or the copy fails.
    private static func copy(_ provider: NSItemProvider, into dir: URL) async -> Bool {
        guard let type = provider.registeredTypeIdentifiers.first(where: {
            UTType($0)?.conforms(to: .data) == true
        }) else { return false }
        return await withCheckedContinuation { done in
            provider.loadFileRepresentation(forTypeIdentifier: type) { url, _ in
                // The file is removed when this handler returns: copy it now.
                guard let url else {
                    done.resume(returning: false)
                    return
                }
                let fm = FileManager.default
                do {
                    try fm.createDirectory(at: dir, withIntermediateDirectories: true)
                    try fm.copyItem(at: url, to: dir.appendingPathComponent(url.lastPathComponent))
                    done.resume(returning: true)
                } catch {
                    try? fm.removeItem(at: dir)
                    done.resume(returning: false)
                }
            }
        }
    }

    private func finish(saved: Int) {
        label.text = saved > 0
            ? String(format: NSLocalizedString("share.saved", comment: ""), saved)
            : NSLocalizedString("share.nothing", comment: "")
        DispatchQueue.main.asyncAfter(deadline: .now() + (saved > 0 ? 2.5 : 2)) { [weak self] in
            self?.extensionContext?.completeRequest(returningItems: nil)
        }
    }
}

import AppIntents
import Foundation

// "Hey Siri, server status in Davish" (and the Shortcuts app): reads out
// the state the app last saw, the rows it writes for the home-screen
// widget (frontend/src/mobile/widgetFeed.ts). It is read-only by design:
// nothing runs on a server, nothing connects, and no intent can stop,
// remove or change anything. With the app lock on the app writes no rows,
// so Siri only says to open Davish.

private let appGroup = "group.app.davish.mobile"

private struct Row: Decodable {
    let name: String
    let detail: String
}

@available(iOS 16.0, *)
struct ServerStatusIntent: AppIntent {
    static var title: LocalizedStringResource = "intent.status.title"
    static var description = IntentDescription("intent.status.description")
    // Server names are not for anyone holding a locked phone.
    static var authenticationPolicy: IntentAuthenticationPolicy = .requiresAuthentication

    func perform() async throws -> some IntentResult & ProvidesDialog {
        let defaults = UserDefaults(suiteName: appGroup)
        let json = defaults?.string(forKey: "rows") ?? "[]"
        let rows = (try? JSONDecoder().decode([Row].self, from: Data(json.utf8))) ?? []
        guard !rows.isEmpty else {
            return .result(dialog: IntentDialog(stringLiteral: String(localized: "intent.status.none")))
        }
        let at = defaults?.double(forKey: "at") ?? 0
        var lines = rows.prefix(4).map { $0.detail.isEmpty ? $0.name : "\($0.name): \($0.detail)" }
        if rows.count > 4 {
            lines.append(String(format: String(localized: "intent.status.more"), rows.count - 4))
        }
        if at > 0 {
            let when = Date(timeIntervalSince1970: at).formatted(date: .omitted, time: .shortened)
            lines.append(String(format: String(localized: "intent.status.seen"), when))
        }
        return .result(dialog: IntentDialog(stringLiteral: lines.joined(separator: "\n")))
    }
}

@available(iOS 16.0, *)
struct DavishShortcuts: AppShortcutsProvider {
    static var appShortcuts: [AppShortcut] {
        AppShortcut(
            intent: ServerStatusIntent(),
            phrases: [
                "Server status in \(.applicationName)",
                "How are my servers in \(.applicationName)",
            ],
            shortTitle: "intent.status.title",
            systemImageName: "server.rack"
        )
    }
}

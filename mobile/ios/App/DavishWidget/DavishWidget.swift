import AppIntents
import SwiftUI
import WidgetKit

// The home-screen widget on iOS (ADR 0050), the twin of Android's
// DavishWidget. Davish runs nothing on the servers, so it shows the state
// the app last saw, with the time: the app writes the rows
// (frontend/src/mobile/widgetFeed.ts) into the shared App Group while it
// runs, then asks WidgetKit to reload. A tap opens Davish.

/// The App Group the app and the widget share; mobile/README.md says how to
/// change it with your own team.
let davishAppGroup = "group.app.davish.mobile"

struct Reading: Decodable, Hashable {
    let label: String
    let value: String
}

struct ServerRow: Decodable, Hashable {
    /// Older versions of the app sent no id or readings.
    let id: String?
    let name: String
    let tone: String
    let detail: String
    let readings: [Reading]?
}

/// The rows the app last wrote, and when.
func readShared() -> (rows: [ServerRow], seen: Date?) {
    let defaults = UserDefaults(suiteName: davishAppGroup)
    let json = defaults?.string(forKey: "rows") ?? "[]"
    let rows = (try? JSONDecoder().decode([ServerRow].self, from: Data(json.utf8))) ?? []
    let at = defaults?.double(forKey: "at") ?? 0
    return (rows, at > 0 ? Date(timeIntervalSince1970: at) : nil)
}

func toneColor(_ tone: String) -> Color {
    switch tone {
    case "ok": return .green
    case "bad": return .red
    case "busy": return .orange
    default: return .gray
    }
}

struct DavishEntry: TimelineEntry {
    let date: Date
    let rows: [ServerRow]
    /// When the app wrote the rows; nil before it ever did.
    let seen: Date?
}

struct DavishProvider: TimelineProvider {
    func placeholder(in context: Context) -> DavishEntry {
        DavishEntry(date: Date(), rows: [ServerRow(id: nil, name: "web-1", tone: "ok", detail: "CPU 3% · RAM 1.2 GB", readings: nil)], seen: Date())
    }

    func getSnapshot(in context: Context, completion: @escaping (DavishEntry) -> Void) {
        completion(context.isPreview ? placeholder(in: context) : read())
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<DavishEntry>) -> Void) {
        // Nothing changes until the app writes again and reloads the widget.
        completion(Timeline(entries: [read()], policy: .never))
    }

    private func read() -> DavishEntry {
        let shared = readShared()
        return DavishEntry(date: Date(), rows: Array(shared.rows.prefix(4)), seen: shared.seen)
    }
}

struct DavishWidgetView: View {
    let entry: DavishEntry
    @Environment(\.widgetFamily) private var family

    var body: some View {
        switch family {
        case .accessoryInline:
            // One line on the lock screen: the first server and its readings.
            if let row = entry.rows.first {
                Text("\(row.name) · \(row.detail)")
            } else {
                Text("Davish")
            }
        case .accessoryRectangular:
            // The lock screen's box: two servers, tinted by the system.
            VStack(alignment: .leading, spacing: 2) {
                ForEach(entry.rows.prefix(2), id: \.self) { row in
                    Text("\(row.tone == "ok" ? "●" : "○") \(row.name)").font(.headline).lineLimit(1)
                    Text(row.detail).font(.caption).lineLimit(1)
                }
                if entry.rows.isEmpty { Text("Davish").font(.headline) }
            }
            .widgetAccessoryBackground()
        default:
            home
        }
    }

    private var home: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text("Davish").font(.caption).bold()
                Spacer()
                if let seen = entry.seen {
                    Text(seen, style: .time).font(.caption2).foregroundStyle(.secondary)
                }
            }
            ForEach(entry.rows, id: \.self) { row in
                HStack(spacing: 6) {
                    Circle().fill(toneColor(row.tone)).frame(width: 7, height: 7)
                    Text(row.name).font(.caption).lineLimit(1)
                    Text(row.detail).font(.caption2).foregroundStyle(.secondary).lineLimit(1)
                }
            }
            Spacer(minLength: 0)
        }
        .foregroundStyle(.white)
        .widgetBackground(Color(red: 0.118, green: 0.133, blue: 0.188))
    }

}

extension View {
    /// A lock screen widget on iOS 17 still names its (clear) background.
    @ViewBuilder func widgetAccessoryBackground() -> some View {
        if #available(iOS 17.0, *) {
            containerBackground(.clear, for: .widget)
        } else {
            self
        }
    }

    /// iOS 17 wants the background through containerBackground; iOS 16 has
    /// no such modifier.
    @ViewBuilder func widgetBackground(_ color: Color) -> some View {
        if #available(iOS 17.0, *) {
            containerBackground(color, for: .widget)
        } else {
            padding().background(color)
        }
    }
}

/// Every server, the first four: the widget iOS 16 has too.
struct DavishWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: "DavishWidget", provider: DavishProvider()) { entry in
            DavishWidgetView(entry: entry)
        }
        .configurationDisplayName("Davish")
        .supportedFamilies([.systemMedium, .systemSmall, .accessoryRectangular, .accessoryInline])
    }
}

// MARK: - One server (iOS 17 and later)

/// A server the app knows, for the widget's settings.
@available(iOS 17.0, *)
struct ServerEntity: AppEntity {
    let id: String
    let name: String

    static var typeDisplayRepresentation = TypeDisplayRepresentation(name: LocalizedStringResource("widget.server"))
    static var defaultQuery = ServerQuery()

    var displayRepresentation: DisplayRepresentation {
        DisplayRepresentation(title: "\(name)")
    }
}

/// The servers the app last wrote into the App Group.
@available(iOS 17.0, *)
struct ServerQuery: EntityQuery {
    private func all() -> [ServerEntity] {
        readShared().rows.compactMap { row in row.id.map { ServerEntity(id: $0, name: row.name) } }
    }

    func entities(for identifiers: [String]) async throws -> [ServerEntity] {
        all().filter { identifiers.contains($0.id) }
    }

    func suggestedEntities() async throws -> [ServerEntity] {
        all()
    }

    func defaultResult() async -> ServerEntity? {
        all().first
    }
}

@available(iOS 17.0, *)
struct PickServer: WidgetConfigurationIntent {
    static var title = LocalizedStringResource("widget.server")

    @Parameter(title: LocalizedStringResource("widget.server"))
    var server: ServerEntity?
}

struct ServerEntry: TimelineEntry {
    let date: Date
    /// nil until the app has written this server.
    let row: ServerRow?
    let seen: Date?
}

@available(iOS 17.0, *)
struct ServerProvider: AppIntentTimelineProvider {
    func placeholder(in context: Context) -> ServerEntry {
        ServerEntry(
            date: Date(),
            row: ServerRow(
                id: "web-1", name: "web-1", tone: "ok", detail: "",
                readings: [Reading(label: "CPU", value: "3%"), Reading(label: "RAM", value: "1.2 GB"), Reading(label: "Disk", value: "41%")]
            ),
            seen: Date()
        )
    }

    func snapshot(for configuration: PickServer, in context: Context) async -> ServerEntry {
        context.isPreview ? placeholder(in: context) : read(configuration)
    }

    func timeline(for configuration: PickServer, in context: Context) async -> Timeline<ServerEntry> {
        Timeline(entries: [read(configuration)], policy: .never)
    }

    private func read(_ configuration: PickServer) -> ServerEntry {
        let shared = readShared()
        let id = configuration.server?.id
        let row = shared.rows.first { id != nil && $0.id == id } ?? (id == nil ? shared.rows.first : nil)
        return ServerEntry(date: Date(), row: row, seen: shared.seen)
    }
}

struct ServerWidgetView: View {
    let entry: ServerEntry

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                Circle().fill(toneColor(entry.row?.tone ?? "idle")).frame(width: 8, height: 8)
                Text(entry.row?.name ?? "Davish").font(.subheadline).bold().lineLimit(1)
                Spacer(minLength: 0)
                if let seen = entry.seen {
                    Text(seen, style: .time).font(.caption2).foregroundStyle(.secondary)
                }
            }
            Spacer(minLength: 0)
            HStack(alignment: .bottom) {
                ForEach(Array((entry.row?.readings ?? []).prefix(3).enumerated()), id: \.offset) { _, r in
                    VStack(alignment: .leading, spacing: 2) {
                        Text(r.value).font(.headline).lineLimit(1).minimumScaleFactor(0.6)
                        Text(r.label).font(.caption2).foregroundStyle(.secondary).lineLimit(1)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
            }
        }
        .foregroundStyle(.white)
        .widgetBackground(Color(red: 0.118, green: 0.133, blue: 0.188))
    }
}

/// One server, chosen in the widget's settings, its readings large.
@available(iOS 17.0, *)
struct DavishServerWidget: Widget {
    var body: some WidgetConfiguration {
        AppIntentConfiguration(kind: "DavishServer", intent: PickServer.self, provider: ServerProvider()) { entry in
            ServerWidgetView(entry: entry)
        }
        .configurationDisplayName("Davish")
        .description(Text("widget.oneServer"))
        .supportedFamilies([.systemSmall, .systemMedium])
    }
}

@main
struct DavishWidgets: WidgetBundle {
    var body: some Widget {
        DavishWidget()
        if #available(iOS 17.0, *) {
            DavishServerWidget()
        }
    }
}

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

struct ServerRow: Decodable, Hashable {
    let name: String
    let tone: String
    let detail: String
}

struct DavishEntry: TimelineEntry {
    let date: Date
    let rows: [ServerRow]
    /// When the app wrote the rows; nil before it ever did.
    let seen: Date?
}

struct DavishProvider: TimelineProvider {
    func placeholder(in context: Context) -> DavishEntry {
        DavishEntry(date: Date(), rows: [ServerRow(name: "web-1", tone: "ok", detail: "CPU 3% · RAM 1.2 GB")], seen: Date())
    }

    func getSnapshot(in context: Context, completion: @escaping (DavishEntry) -> Void) {
        completion(context.isPreview ? placeholder(in: context) : read())
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<DavishEntry>) -> Void) {
        // Nothing changes until the app writes again and reloads the widget.
        completion(Timeline(entries: [read()], policy: .never))
    }

    private func read() -> DavishEntry {
        let defaults = UserDefaults(suiteName: davishAppGroup)
        let json = defaults?.string(forKey: "rows") ?? "[]"
        let rows = (try? JSONDecoder().decode([ServerRow].self, from: Data(json.utf8))) ?? []
        let at = defaults?.double(forKey: "at") ?? 0
        return DavishEntry(date: Date(), rows: Array(rows.prefix(4)), seen: at > 0 ? Date(timeIntervalSince1970: at) : nil)
    }
}

struct DavishWidgetView: View {
    let entry: DavishEntry

    var body: some View {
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
                    Circle().fill(color(row.tone)).frame(width: 7, height: 7)
                    Text(row.name).font(.caption).lineLimit(1)
                    Text(row.detail).font(.caption2).foregroundStyle(.secondary).lineLimit(1)
                }
            }
            Spacer(minLength: 0)
        }
        .foregroundStyle(.white)
        .widgetBackground(Color(red: 0.118, green: 0.133, blue: 0.188))
    }

    private func color(_ tone: String) -> Color {
        switch tone {
        case "ok": return .green
        case "bad": return .red
        case "busy": return .orange
        default: return .gray
        }
    }
}

extension View {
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

@main
struct DavishWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: "DavishWidget", provider: DavishProvider()) { entry in
            DavishWidgetView(entry: entry)
        }
        .configurationDisplayName("Davish")
        .supportedFamilies([.systemMedium, .systemSmall])
    }
}

// What the Android home-screen widget shows (ADR 0050): Davish runs nothing
// on the servers, so the widget shows the last state the app saw, with the
// time it saw it. The shell sends these rows to the native side.
import type { DotTone } from '../lib/servers/rail'

export interface WidgetRow {
  name: string
  tone: DotTone
  /** The readings, already in the UI's language: "CPU 3% · RAM 1.9 GB". */
  detail: string
}

/** The widget has room for this many servers. */
export const WIDGET_ROWS = 4

/** The rows for the servers in order, the first WIDGET_ROWS of them. */
export function widgetRows(
  servers: readonly { id: string; name: string }[],
  toneOf: (id: string) => DotTone,
  readings: (id: string) => readonly { short: string; text: string }[],
): WidgetRow[] {
  return servers.slice(0, WIDGET_ROWS).map((s) => ({
    name: s.name,
    tone: toneOf(s.id),
    detail: readings(s.id)
      .map((r) => (r.short ? `${r.short} ${r.text}` : r.text))
      .join(' · '),
  }))
}

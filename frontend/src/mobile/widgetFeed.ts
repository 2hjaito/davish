// What the Android home-screen widget shows (ADR 0050): Davish runs nothing
// on the servers, so the widget shows the last state the app saw, with the
// time it saw it. The shell sends these rows to the native side.
import type { DotTone } from '../lib/servers/rail'

export interface WidgetRow {
  /** The server's id: a widget set to one server finds it by this. */
  id: string
  name: string
  tone: DotTone
  /** The readings, already in the UI's language: "CPU 3% · RAM 1.9 GB". */
  detail: string
  /** The same readings one by one, for a widget showing one server. */
  readings: { label: string; value: string }[]
}

/**
 * How many servers the widgets get: a list shows the first four, and a
 * widget set to one server can pick any of these.
 */
export const WIDGET_ROWS = 12

/** The rows for the servers in order, the first WIDGET_ROWS of them. */
export function widgetRows(
  servers: readonly { id: string; name: string }[],
  toneOf: (id: string) => DotTone,
  readings: (id: string) => readonly { short: string; text: string }[],
): WidgetRow[] {
  return servers.slice(0, WIDGET_ROWS).map((s) => {
    const list = readings(s.id)
    return {
      id: s.id,
      name: s.name,
      tone: toneOf(s.id),
      detail: list.map((r) => (r.short ? `${r.short} ${r.text}` : r.text)).join(' · '),
      readings: list.map((r) => ({ label: r.short, value: r.text })),
    }
  })
}

// The last readings the phone saw from each server, kept on the phone so
// the home screen still has something to say with no network or after a
// dropped connection. Davish runs nothing on the servers (ADR 0050): these
// are the readings the app itself took, with the time it took them.
import type { WidgetRow } from './widgetFeed'

export interface Seen {
  /** When the readings were taken, ms since epoch. */
  at: number
  readings: { label: string; value: string }[]
}

export type SeenMap = Record<string, Seen>

/** Where the phone keeps them (lib/stores/persist). */
export const SEEN_KEY = 'mobile.lastSeen'

/**
 * prev with the servers in rows that have readings now taken at `now`.
 * A server with no readings keeps what it had; a server no longer in rows
 * is dropped, so a removed server leaves nothing behind.
 */
export function remember(prev: SeenMap, rows: readonly WidgetRow[], now: number): SeenMap {
  const next: SeenMap = {}
  for (const row of rows) {
    const had = prev[row.id]
    if (row.readings.length > 0) next[row.id] = { at: now, readings: row.readings }
    else if (had) next[row.id] = had
  }
  return next
}

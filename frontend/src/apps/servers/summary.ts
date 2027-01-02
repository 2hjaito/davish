// Pure helpers of the All servers window.
import type { Level, Notification } from '../../lib/stores/notifications.svelte'

export interface Alerts {
  count: number
  /** The most serious level among them. */
  level: Level | null
  /** The newest one, which the card shows; null when the server is quiet. */
  latest: Notification | null
}

const rank: Record<Level, number> = { info: 0, warn: 1, error: 2 }

/** What the notifications say about one server. */
export function alertsFor(list: readonly Notification[], serverID: string): Alerts {
  const mine = list.filter((n) => n.serverID === serverID)
  let level: Level | null = null
  let latest: Notification | undefined
  for (const n of mine) {
    if (!level || rank[n.level] > rank[level]) level = n.level
    if (!latest || n.at > latest.at) latest = n
  }
  return { count: mine.length, level, latest: latest ?? null }
}

/**
 * What a card's alert line does when it is clicked: the notification's own
 * action — Packages at its Updates section for pending security fixes, the
 * logs of a failing unit, the Disk app at a full mount — or nothing, when the
 * alert only has something to say.
 */
export function alertRun(a: Alerts): (() => void) | null {
  return a.latest?.action?.run ?? null
}

/** RAM in use as a percentage, 0 without a total. */
export function memPct(used: number, total: number): number {
  return total > 0 ? (used / total) * 100 : 0
}

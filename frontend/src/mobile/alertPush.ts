// Alerts as the phone's own notifications (ADR 0050). Davish keeps reading
// the servers every 30 seconds while it sits in the background; a warning
// or an error that arrives then is shown by the phone. It works only while
// the phone keeps Davish running: nothing runs on the servers to push.

import type { Notification } from '../lib/stores/notifications.svelte'

export interface Push {
  /** A number per notification id, so a newer one replaces the old. */
  tag: number
  title: string
  body: string
}

/** A small, stable number for id. */
function tagOf(id: string): number {
  let h = 0
  for (const ch of id) h = (h * 31 + ch.charCodeAt(0)) | 0
  return Math.abs(h)
}

/**
 * The phone notification for n, or null: only warnings and errors, only
 * while Davish is in the background, once per id. With the app lock on
 * the lock screen shows no server: a plain line instead (lockedText).
 */
export function toPush(
  n: Notification,
  hidden: boolean,
  locked: boolean,
  seen: ReadonlySet<string>,
  lockedText: string,
): Push | null {
  if (!hidden || n.level === 'info' || seen.has(n.id)) return null
  if (locked) return { tag: 1, title: 'Davish', body: lockedText }
  return { tag: tagOf(n.id), title: n.title, body: n.body }
}

// What the server switcher (⌘⇧O) needs: matching what the user typed against
// a server's name, host, tag and folder, and remembering which app a server
// had in front.

import { score } from '../spotlight/search'

/** The parts of a server the switcher reads. */
export interface Switchable {
  id: string
  name: string
  host: string
  tag?: string
  group?: string
}

/**
 * Servers matching query, best first: the name weighs most, then the host, a
 * tag and a folder. With no query every server is returned in the order the
 * server menu shows them, so ↑↓ walks the same list the menu does.
 */
export function rankServers<T extends Switchable>(list: readonly T[], query: string): T[] {
  const q = query.trim()
  if (!q) return [...list]
  const hits: { server: T; at: number; best: number }[] = []
  list.forEach((server, at) => {
    const best = Math.max(
      score(q, server.name) * 2,
      score(q, server.host),
      server.tag ? score(q, server.tag) * 0.8 : 0,
      server.group ? score(q, server.group) * 0.6 : 0,
    )
    // A tie keeps the menu's order, so the list never jumps about.
    if (best > 0) hits.push({ server, at, best })
  })
  hits.sort((a, b) => b.best - a.best || a.at - b.at)
  return hits.map((hit) => hit.server)
}

/**
 * The app at the front of a server's saved layout, or null when it had none
 * open. The layout is back to front, and a minimized window was not what the
 * user was looking at.
 */
export function lastAppOf(layout: readonly { appId: string; minimized: boolean }[]): string | null {
  for (let i = layout.length - 1; i >= 0; i -= 1) {
    const w = layout[i]
    if (w && !w.minimized) return w.appId
  }
  return null
}

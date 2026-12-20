// The Files sidebar's Recent folders. Its own module: memory.ts is read by
// Spotlight on the first screen, this only by Files.
import { load, save } from '../../lib/stores/persist'

// Folders opened lately, per server, newest first. Like LAST_DIR, read
// fresh each time so windows of other servers keep their own lists.
const RECENT = 'files.recent'

/** How many recent folders the sidebar lists. */
export const RECENT_MAX = 15

/** list with path first, without repeats, at most RECENT_MAX long. */
export function withRecent(list: readonly string[], path: string): string[] {
  return [path, ...list.filter((p) => p !== path)].slice(0, RECENT_MAX)
}

export function recentDirs(serverID: string): string[] {
  return load<Record<string, string[]>>(RECENT, {})[serverID] ?? []
}

/** Puts path first in serverID's recent folders and returns the list. */
export function rememberRecent(serverID: string, path: string): string[] {
  const all = load<Record<string, string[]>>(RECENT, {})
  const list = withRecent(all[serverID] ?? [], path)
  if (list.join('\n') !== (all[serverID] ?? []).join('\n'))
    save(RECENT, { ...all, [serverID]: list })
  return list
}

/** Empties serverID's recent folders; other servers keep theirs. */
export function forgetRecent(serverID: string) {
  const all = load<Record<string, string[]>>(RECENT, {})
  if (!(serverID in all)) return
  const rest = { ...all }
  delete rest[serverID]
  save(RECENT, rest)
}

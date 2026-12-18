// Tabs of a Files window: each keeps its folder and its Back/Forward. The
// window shows one at a time; switching lists the other tab's folder again.
import { load, save } from '../../lib/stores/persist'

export interface FilesTab {
  id: string
  /** null until its folder has been listed. */
  cwd: string | null
  back: string[]
  forward: string[]
}

let next = 0
export function makeTab(cwd: string | null = null): FilesTab {
  return { id: `t${++next}`, cwd, back: [], forward: [] }
}

/** The tab one step away from active, wrapping round; dir is 1 or -1. */
export function stepTab(count: number, active: number, dir: 1 | -1): number {
  return count === 0 ? 0 : (active + dir + count) % count
}

/**
 * The tabs without the one at index, and which to show then: the same tab
 * when another was closed, else its right-hand neighbour, else the left.
 * The last tab is never closed.
 */
export function withoutTab(
  tabs: readonly FilesTab[],
  index: number,
  active: number,
): { tabs: FilesTab[]; active: number } {
  if (tabs.length <= 1 || index < 0 || index >= tabs.length) return { tabs: [...tabs], active }
  const rest = tabs.filter((_, i) => i !== index)
  if (index < active) return { tabs: rest, active: active - 1 }
  if (index > active) return { tabs: rest, active }
  return { tabs: rest, active: Math.min(index, rest.length - 1) }
}

// The folders of each server's tabs, to open them again next time. Read
// fresh each time, like files.lastDir, so other servers' windows keep theirs.
const KEY = 'files.tabs'

export interface SavedTabs {
  paths: string[]
  active: number
}

export function savedTabs(serverID: string): SavedTabs | null {
  const s = load<Record<string, SavedTabs>>(KEY, {})[serverID]
  if (!s || !Array.isArray(s.paths) || s.paths.length === 0) return null
  const paths = s.paths.filter((p) => typeof p === 'string' && p.startsWith('/'))
  if (paths.length === 0) return null
  return { paths, active: Math.min(Math.max(0, s.active | 0), paths.length - 1) }
}

/** Keeps the tabs' folders; one tab is no tabs, and is not kept. */
export function saveTabs(serverID: string, tabs: readonly FilesTab[], active: number) {
  const all = load<Record<string, SavedTabs>>(KEY, {})
  const paths = tabs.map((t) => t.cwd).filter((p): p is string => p !== null)
  if (paths.length <= 1) {
    if (!(serverID in all)) return
    const rest = { ...all }
    delete rest[serverID]
    save(KEY, rest)
    return
  }
  save(KEY, { ...all, [serverID]: { paths, active: Math.min(active, paths.length - 1) } })
}

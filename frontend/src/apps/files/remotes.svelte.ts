// Where the other servers are, for the "other servers" part of the Files
// sidebar: their home folders, asked once per server and session.
import { filesHome } from '../../lib/api/files'
import { hasRuntime } from '../../lib/api/runtime'
import { mockHome } from './mockFs'

/**
 * Where a dragged file can go: a folder of another server in the sidebar,
 * or the folder another Files window shows (win is that window).
 */
export interface DropTarget {
  serverID: string
  path: string
  win?: string
}

/** The other Files window a drag is over, and its folder, to highlight. */
export const dropping = $state({ win: '', path: '' })

class Homes {
  byServer = $state<Record<string, string>>({})
  #asked = new Set<string>()

  /** Learns serverID's home folder, once; serverID must be connected. */
  ensure(serverID: string) {
    if (this.#asked.has(serverID)) return
    this.#asked.add(serverID)
    const ask = hasRuntime ? filesHome(serverID) : Promise.resolve(mockHome)
    ask.then(
      (home) => (this.byServer[serverID] = home),
      () => this.#asked.delete(serverID),
    )
  }
}

export const homes = new Homes()

/**
 * The drop target under (x, y): a sidebar entry of another server, or
 * another Files window (a folder row in it, or the folder it shows). The
 * topmost window under the point decides: self, the window the drag started
 * in, offers only its sidebar, and a window over another hides it.
 */
export function dropTargetAt(x: number, y: number, self?: string): DropTarget | null {
  if (!Number.isFinite(x) || !Number.isFinite(y)) return null
  for (const el of document.elementsFromPoint(x, y)) {
    const t = el.closest<HTMLElement>('[data-drop-server]')
    if (t && !(t as HTMLButtonElement).disabled) {
      const serverID = t.dataset.dropServer
      const win = t.dataset.dropWin
      if (win !== undefined && win === self) return null
      let path = t.dataset.dropPath
      if (win !== undefined) {
        const row = el.closest<HTMLElement>('[data-path][data-dir]')
        if (row && t.contains(row)) path = row.dataset.path
      }
      if (serverID && path) return win === undefined ? { serverID, path } : { serverID, path, win }
    }
    if (el.closest('[data-window]')) return null
  }
  return null
}

// The Terminal tabs open in every Terminal window, so that a window refused a
// new session (the server's MaxSessions) can offer to close tabs of any
// window on that server. Each window registers itself while it is open.
import { SvelteMap } from 'svelte/reactivity'

/** One tab with a session on the server, as the list of tabs to close shows it. */
export interface OpenTab {
  windowId: string
  tabId: number
  /** What the tab strip shows: the shell's title, else its folder. */
  label: string
}

interface Window {
  serverID: string
  /** The window's tabs that hold a session; read reactively. */
  tabs: () => OpenTab[]
  /** Closes a tab, resolving once its session is closed. */
  close: (tabId: number) => Promise<void>
}

class TerminalTabs {
  #windows = new SvelteMap<string, Window>()

  /** Registers a window; returns what unregisters it. */
  add(windowId: string, w: Window): () => void {
    this.#windows.set(windowId, w)
    return () => {
      if (this.#windows.get(windowId) === w) this.#windows.delete(windowId)
    }
  }

  /** Every tab with a session on serverID, window by window. */
  of(serverID: string): OpenTab[] {
    const out: OpenTab[] = []
    for (const w of this.#windows.values()) if (w.serverID === serverID) out.push(...w.tabs())
    return out
  }

  close(tab: OpenTab): Promise<void> {
    return this.#windows.get(tab.windowId)?.close(tab.tabId) ?? Promise.resolve()
  }
}

export const terminalTabs = new TerminalTabs()

// The menu bar's model: entries, the commands whose keys run them, and the
// items each open app adds for its focused window.
import { onDestroy } from 'svelte'

import { getWindowContext } from '../wm/context'

export interface MenuItem {
  label: string
  run: () => void
  /** The command (lib/keys/commands.ts) whose keys run this item and label it. */
  command?: string
  disabled?: boolean
  checked?: boolean
}

/** null is a separator. */
export type MenuEntry = MenuItem | null

export interface Menu {
  id: string
  label: string
  bold?: boolean
  items: MenuEntry[]
}

/** What an app adds for one window: its own menu and, optionally, refresh. */
interface Contribution {
  items: () => MenuEntry[]
  refresh?: () => void
}

/** What the components of each window added, in the order they added it. */
export class PerWindow<T> {
  // Raw, replaced on each change: a deep $state would hand back proxies of
  // what was added, which removal could then never find by identity.
  #byWindow = $state.raw<Record<string, T[]>>({})

  /** Adds x to winId's and returns what removes it again. */
  add(winId: string, x: T): () => void {
    this.#byWindow = { ...this.#byWindow, [winId]: [...(this.#byWindow[winId] ?? []), x] }
    return () => {
      const { [winId]: mine = [], ...others } = this.#byWindow
      const rest = mine.filter((y) => y !== x)
      this.#byWindow = rest.length ? { ...others, [winId]: rest } : others
    }
  }

  of(winId: string): readonly T[] {
    return this.#byWindow[winId] ?? []
  }
}

class AppMenus extends PerWindow<Contribution> {
  items(winId: string): MenuEntry[] {
    const out: MenuEntry[] = []
    for (const c of this.of(winId)) {
      const items = c.items()
      if (items.length && out.length) out.push(null)
      out.push(...items)
    }
    return out
  }

  refresh(winId: string): (() => void) | undefined {
    return this.of(winId).find((c) => c.refresh)?.refresh
  }
}

export const appMenus = new AppMenus()

/**
 * Adds items to winId's menu and returns what removes them. Call it while a
 * component or an effect is being set up.
 */
export function trackAppMenu(
  winId: string,
  items: () => MenuEntry[],
  refresh?: () => void,
): () => void {
  // The menu bar reads what this effect last worked out, never items itself.
  // A parent can drop the props items read (Docker leaving a container's
  // page) and the menu bar update before the parent removes this component;
  // items would then throw on the missing props and stop the whole update,
  // the parent's included. Svelte runs this effect only while its component
  // stays, as it does the component's markup.
  let entries = $state.raw<MenuEntry[]>([])
  $effect.pre(() => {
    entries = items()
  })
  return appMenus.add(winId, { items: () => entries, refresh })
}

/**
 * Adds commands to the menu bar while this component's window is focused.
 * Call it during component setup, inside a window.
 */
export function useAppMenu(items: () => MenuEntry[], refresh?: () => void) {
  const { win } = getWindowContext()
  onDestroy(trackAppMenu(win.id, items, refresh))
}

// The window switcher: Ctrl+Tab steps through the windows of the server on
// screen while the modifier is held, and letting go focuses the one chosen.
import type { Component, mount, unmount } from 'svelte'

// It loads on first use. The window manager, the Dock's icons and Svelte's
// mount come in through switcher(): imported here, they would split the
// first screen's chunks. The words are imported, as every lazy chunk does.
import type { AppId } from '../../apps/types'
import { stepIndex, switchOrder } from './switchOrder'
import type { WindowManager, WindowState } from './windowManager.svelte'
import Panel from './WindowSwitcher.svelte'

/** A quick press switches without the panel flashing up. */
const SHOW_AFTER_MS = 150

export class WindowSwitcher {
  /** The windows listed, most recently used first; empty when closed. */
  ids = $state<string[]>([])
  index = $state(0)
  /** The panel is on screen: the keys have been held a moment. */
  shown = $state(false)

  #timer: ReturnType<typeof setTimeout> | undefined
  #wm: WindowManager
  #server: () => string | null
  #held: () => boolean

  constructor(
    manager: WindowManager,
    server: () => string | null,
    held: () => boolean,
    target?: EventTarget,
  ) {
    this.#wm = manager
    this.#server = server
    this.#held = held
    target?.addEventListener('keydown', this.#onKeyDown as EventListener, true)
    target?.addEventListener('keyup', this.#onKeyUp as EventListener, true)
    target?.addEventListener('blur', this.#onBlur)
  }

  get active(): boolean {
    return this.ids.length > 0
  }

  /** The windows listed, as the window manager has them now. */
  get windows(): WindowState[] {
    return this.ids.flatMap((id) => this.#wm.windows.find((w) => w.id === id) ?? [])
  }

  /** Moves the choice by step (1 next, -1 previous), starting a switch if none is on. */
  step(step: 1 | -1) {
    if (this.active) {
      this.index = stepIndex(this.index, step, this.ids.length)
      return
    }
    const serverID = this.#server()
    if (!serverID) return
    const order = switchOrder(this.#wm.windows, serverID)
    if (order.length === 0) return
    // One window: nothing to choose, but a minimized one comes back.
    if (order.length === 1) {
      this.#wm.focus(order[0]!.id)
      return
    }
    const index = stepIndex(0, step, order.length)
    // From the Window menu, or a key without a modifier: nothing to hold.
    if (!this.#held()) {
      this.#wm.focus(order[index]!.id)
      return
    }
    this.ids = order.map((w) => w.id)
    this.index = index
    this.#timer = setTimeout(() => (this.shown = true), SHOW_AFTER_MS)
  }

  /** Focuses the chosen window and closes the switcher. */
  commit() {
    const id = this.ids[this.index]
    this.#end()
    if (id) this.#wm.focus(id)
  }

  /** Chooses the window at index i and focuses it. */
  pick(i: number) {
    this.index = i
    this.commit()
  }

  /** Closes the switcher, leaving the windows as they were. */
  cancel() {
    this.#end()
  }

  #end() {
    clearTimeout(this.#timer)
    this.ids = []
    this.index = 0
    this.shown = false
  }

  // Letting go of every modifier ends the switch, as with the system's.
  #onKeyUp = (e: KeyboardEvent) => {
    if (this.active && !e.ctrlKey && !e.metaKey && !e.altKey) this.commit()
  }

  #onKeyDown = (e: KeyboardEvent) => {
    if (!this.active) return
    if (e.key === 'Escape') this.cancel()
    else if (e.key === 'Enter') this.commit()
    else return
    e.preventDefault()
    e.stopPropagation()
  }

  #onBlur = () => this.cancel()
}

/** What the switcher takes from the first screen. */
export interface SwitcherDeps {
  wm: WindowManager
  /** The server on screen. */
  server: () => string | null
  /** Ctrl, ⌘ or Alt is down right now. */
  held: () => boolean
  /** The Dock's app icon. */
  icon: Component<{ id: AppId; size?: number }>
  /** Svelte's own, from the first screen's chunk. */
  mount: typeof mount
  unmount: typeof unmount
}

let one: WindowSwitcher | undefined

/** The switcher of the screen, made with its panel on first use. */
export function switcher(d: SwitcherDeps): WindowSwitcher {
  if (one) return one
  const sw = new WindowSwitcher(d.wm, d.server, d.held, window)
  one = sw
  let panel: ReturnType<typeof mount> | undefined
  $effect.root(() => {
    $effect(() => {
      if (sw.shown)
        panel = d.mount(Panel, {
          target: document.body,
          props: { sw, icon: d.icon },
        })
      else if (panel) {
        void d.unmount(panel)
        panel = undefined
      }
    })
  })
  return sw
}

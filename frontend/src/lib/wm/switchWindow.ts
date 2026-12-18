// What the first screen keeps of the window switcher: whether a modifier is
// held, and the call that loads the switcher on first use.
import { mount, unmount } from 'svelte'

import { servers } from '../stores/servers.svelte'
import AppIcon from '../ui/AppIcon.svelte'
import { wm } from './windowManager.svelte'

let held = false

/** Ctrl, ⌘ or Alt is down right now: a switch waits for it to be let go. */
const modifierHeld = () => held

if (typeof window !== 'undefined') {
  const track = (e: KeyboardEvent) => (held = e.ctrlKey || e.metaKey || e.altKey)
  window.addEventListener('keydown', track, true)
  window.addEventListener('keyup', track, true)
  window.addEventListener('blur', () => (held = false))
}

/**
 * Steps the window switcher (1 next, -1 previous). It loads on first use,
 * and gets from here what it shares with the first screen.
 */
export function switchWindow(step: 1 | -1) {
  void import('./switcher.svelte').then((m) =>
    m
      .switcher({
        wm,
        server: () => servers.activeId,
        held: modifierHeld,
        icon: AppIcon,
        mount,
        unmount,
      })
      .step(step),
  )
}

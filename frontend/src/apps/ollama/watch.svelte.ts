// Effects the Ollama panes share, apart so they can be tested.
import { untrack } from 'svelte'

import { instanceKey, type ShownInstance } from './ollama'

/**
 * Runs run now and whenever get() names another instance. Find again, or a
 * hand-added instance answering, hands out a new object for the same one;
 * that must not reset a pane, so this follows the instance's key, not the
 * object.
 */
export function onInstanceChange(get: () => ShownInstance, run: () => void) {
  const key = $derived(instanceKey(get()))
  $effect(() => {
    void key
    untrack(run)
  })
}

/** Runs run each time get() turns true, as a hidden pane is shown again. */
export function onShown(get: () => boolean, run: () => void) {
  $effect(() => {
    if (get()) untrack(run)
  })
}

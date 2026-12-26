// Which four apps sit in the phone's Dock (Settings → Appearance). Pure,
// so it is tested without the UI; mobile/dock.svelte.ts keeps the choice.
import type { AppId } from '../apps/types'
import { DOCK_APPS, GRID_APPS } from './home'

/** Every app the phone shows, the Dock's first. */
export const PHONE_APPS: readonly AppId[] = [...DOCK_APPS, ...GRID_APPS]

/**
 * The Dock a stored choice gives: known phone apps, each once, four of
 * them; what is missing is filled from the default Dock.
 */
export function dockFrom(stored: unknown): AppId[] {
  const picked = Array.isArray(stored)
    ? stored.filter((id): id is AppId => PHONE_APPS.includes(id as AppId))
    : []
  const out: AppId[] = []
  for (const id of [...picked, ...DOCK_APPS, ...GRID_APPS]) {
    if (out.length === DOCK_APPS.length) break
    if (!out.includes(id)) out.push(id)
  }
  return out
}

/** The Dock with slot set to id; an app already in another slot swaps with it. */
export function setSlot(dock: readonly AppId[], slot: number, id: AppId): AppId[] {
  const next = [...dock]
  const from = next.indexOf(id)
  const was = next[slot]
  if (was === undefined) return next
  next[slot] = id
  if (from >= 0 && from !== slot) next[from] = was
  return next
}

/** The grid above a Dock: the phone's other apps, the grid's order first. */
export function gridAround(dock: readonly AppId[]): AppId[] {
  return [...GRID_APPS, ...DOCK_APPS].filter((id) => !dock.includes(id))
}

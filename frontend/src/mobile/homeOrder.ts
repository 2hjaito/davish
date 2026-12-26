// The apps on the phone's home screen, in the person's order (mobile/
// homeChoice.svelte.ts keeps it). Pure, so it is tested without the UI.
import type { AppId } from '../apps/types'
import { GRID_APPS, PHONE_APP_IDS } from './home'

/** A page: four rows of four. */
export const HOME_MAX = 16

/** The home screen a stored list gives: known phone apps, each once, a page at most. */
export function homeFrom(stored: unknown): AppId[] {
  if (!Array.isArray(stored)) return [...GRID_APPS]
  const out: AppId[] = []
  for (const id of stored) {
    if (PHONE_APP_IDS.includes(id as AppId) && !out.includes(id as AppId)) out.push(id as AppId)
  }
  return out.slice(0, HOME_MAX)
}

/** The list with id at the end; unchanged when it is there or the page is full. */
export function addApp(list: readonly AppId[], id: AppId): AppId[] {
  if (list.includes(id) || list.length >= HOME_MAX) return [...list]
  return [...list, id]
}

/** The list without id; the app stays in the library. */
export function removeApp(list: readonly AppId[], id: AppId): AppId[] {
  return list.filter((x) => x !== id)
}

/** The list with id moved to where target is, the others shifting along. */
export function moveApp(list: readonly AppId[], id: AppId, target: AppId): AppId[] {
  const from = list.indexOf(id)
  const to = list.indexOf(target)
  if (from < 0 || to < 0 || from === to) return [...list]
  const next = [...list]
  next.splice(from, 1)
  next.splice(to, 0, id)
  return next
}

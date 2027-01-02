// What another app asks Packages to show, as a section and a program to pick:
// Spotlight names a program, the security alert on a server card asks for the
// Updates section, and the window then opens where it was asked to (see
// lib/wm/intents.svelte).
import type { SelectRequest } from '../../lib/wm/intents.svelte'

export type Section = 'apps' | 'updates' | 'installed'

export interface Wanted {
  /** The section to show. */
  filter: Section
  /** The program to select there; null when the request names a section. */
  key: string | null
}

/** Reads a request into what the window should do with it. */
export function wanted(req: SelectRequest): Wanted {
  if (req.filter) return { filter: req.filter, key: null }
  // A program id is in Apps, whatever the window showed before.
  return { filter: 'apps', key: req.key }
}

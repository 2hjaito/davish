// Pure helpers behind the Viewer: which files ← and → go through.
import type { Entry } from '../../lib/api/files'
import { isMedia } from '../../lib/api/media'
import { sortEntries } from '../files/listing'

/** The pictures, video and audio among a folder's entries, in the name order Files shows by default. */
export function mediaSiblings(entries: readonly Entry[]): string[] {
  const media = entries.filter((e) => !e.dir && isMedia(e.path))
  return sortEntries(media, { key: 'name', desc: false }).map((e) => e.path)
}

/** The file `by` steps from current, wrapping around; null when there is nowhere to go. */
export function stepIn(list: readonly string[], current: string, by: 1 | -1): string | null {
  const i = list.indexOf(current)
  if (i < 0 || list.length < 2) return null
  return list[(i + by + list.length) % list.length] ?? null
}

// What the link card shows, apart from the component so it can be tested.
import type { LinkEntry, LinkPreview } from '../../lib/api/sync'

/** A backup stamp (20261210T040506Z, UTC) as a date in the person's language;
 * anything else as it is. */
export function stampDate(stamp: string, locale: string): string {
  const m = /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})Z$/.exec(stamp)
  if (!m) return stamp
  const [y, mo, da, h, mi, se] = m.slice(1).map(Number) as [
    number,
    number,
    number,
    number,
    number,
    number,
  ]
  return new Date(Date.UTC(y, mo - 1, da, h, mi, se)).toLocaleString(locale)
}

/** Every pair of the preview has a Join or Keep both answer. */
export function allDecided(preview: LinkPreview, joins: Record<string, boolean>): boolean {
  return preview.pairs.every((p) => typeof joins[p.here.localId] === 'boolean')
}

export interface EntryWords {
  types: Record<LinkEntry['type'], string>
  newerHere: string
  newerAccount: string
  keptDeleted: string
  keptInvalid: string
}

/** One line of the preview: "Server: web · web.example (newer here)". */
export function entryLabel(e: LinkEntry, w: EntryWords): string {
  const type = w.types[e.type] ?? e.type
  const host = e.host ? ` · ${e.host}` : ''
  const newer = e.newer === 'here' ? w.newerHere : e.newer === 'account' ? w.newerAccount : ''
  const why =
    e.note === 'deleted-in-account' ? w.keptDeleted : e.note === 'invalid' ? w.keptInvalid : ''
  const extra = [newer, why].filter(Boolean).join(', ')
  return `${type}: ${e.name}${host}${extra ? ` (${extra})` : ''}`
}

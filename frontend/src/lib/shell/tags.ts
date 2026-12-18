// Server tags: a short label per server (local, staging, prod…) so the
// wrong environment is harder to open by mistake. Pure helpers; the tint of
// a tag is the server's own `color`.

import { luminance } from '../wallpaperTone'

export interface Tagged {
  tag?: string
  color?: string
}

/** The server dialog's swatches; '' is no color. Any other #rrggbb comes from its color wheel. */
export const SERVER_COLORS: readonly string[] = [
  '',
  '#2f7de1',
  '#16a067',
  '#e08a12',
  '#d6455a',
  '#7a52d6',
  '#6b7180',
]

/** Whether a server color is one of the swatches, ignoring case. */
export function isSwatchColor(color: string): boolean {
  return SERVER_COLORS.includes(color.toLowerCase())
}

/**
 * Whether a mark drawn on this #rrggbb color should be dark. White, as on
 * macOS, suits the swatches; only a color light enough to wash it out (pale
 * yellow, pastels) takes a dark one.
 */
export function wantsDarkInk(color: string): boolean {
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(color)
  if (!m) return false
  const [r, g, b] = m.slice(1).map((h) => parseInt(h, 16)) as [number, number, number]
  return luminance(r, g, b) > 0.4
}

/** One-click tags in the server dialog, colored from the dialog's palette. */
export const TAG_PRESETS: readonly { tag: string; color: string }[] = [
  { tag: 'local', color: '#16a067' },
  { tag: 'staging', color: '#e08a12' },
  { tag: 'prod', color: '#d6455a' },
]

/** Longest tag the backend accepts (internal/store maxTagLen). */
export const MAX_TAG_LENGTH = 24

/** Longest group name the backend accepts (internal/store maxGroupLen). */
export const MAX_GROUP_LENGTH = 40

/** Longest notes the backend accepts (internal/store maxNotesLen). */
export const MAX_NOTES_LENGTH = 20000

const key = (tag: string) => tag.trim().toLowerCase()

export interface TagGroup {
  /** The spelling shown: the first one seen. */
  tag: string
  color?: string
  count: number
}

/**
 * The distinct tags in use, with how many servers carry each. "Prod" and
 * "prod" are one tag. The presets come first, in their usual order, then the
 * rest alphabetically.
 */
export function tagGroups(list: readonly Tagged[]): TagGroup[] {
  const groups = new Map<string, TagGroup>()
  for (const s of list) {
    const tag = s.tag?.trim()
    if (!tag) continue
    const g = groups.get(key(tag))
    if (g) {
      g.count++
      g.color ??= s.color || undefined
    } else groups.set(key(tag), { tag, color: s.color || undefined, count: 1 })
  }
  const rank = (g: TagGroup) => {
    const i = TAG_PRESETS.findIndex((p) => p.tag === key(g.tag))
    return i < 0 ? TAG_PRESETS.length : i
  }
  return [...groups.values()].sort(
    (a, b) => rank(a) - rank(b) || a.tag.localeCompare(b.tag, undefined, { sensitivity: 'base' }),
  )
}

/**
 * The filter to apply: the chosen tag only while it is still in use, and only
 * once there is more than one tag to choose from. Otherwise no filtering, so a
 * tag that disappears never leaves an empty list behind.
 */
export function activeFilter(groups: readonly TagGroup[], chosen: string): string {
  if (groups.length < 2) return ''
  return groups.some((g) => key(g.tag) === key(chosen)) ? chosen : ''
}

/** Whether a server passes the tag filter; an empty filter keeps everything. */
export function matchesTag(s: Tagged, filter: string): boolean {
  return !filter || key(s.tag ?? '') === key(filter)
}

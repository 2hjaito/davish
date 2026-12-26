// The phone app's words (ADR 0050). The catalogs speak of "this computer";
// on a phone that is "this phone". Rather than a second copy of every such
// string, each language has a list of phrases to swap, longest first so a
// phrase is not cut by a shorter one, and the phone build applies it to
// the catalog once it is loaded (loadLang). The desktop build never loads
// this folder.
import type { Lang, Messages } from '..'
import ar from './ar'
import de from './de'
import en from './en'
import es from './es'
import fr from './fr'
import ko from './ko'
import pt from './pt'
import vi from './vi'
import zh from './zh'

export type Swaps = readonly (readonly [from: string, to: string])[]

const SWAPS: Record<Lang, Swaps> = { ar, de, en, es, fr, ko, pt, vi, zh }

/** Strings that must keep saying computer: they speak of the desktop app. */
const KEEP = new Set(['errors.DESKTOP_ONLY'])

export function swap(text: string, swaps: Swaps): string {
  let out = text
  for (const [from, to] of swaps) out = out.split(from).join(to)
  return out
}

function walk(value: unknown, swaps: Swaps, path: string): unknown {
  if (KEEP.has(path)) return value
  if (typeof value === 'string') return swap(value, swaps)
  if (typeof value === 'function') {
    const f = value as (...args: unknown[]) => unknown
    return (...args: unknown[]) => walk(f(...args), swaps, path)
  }
  if (Array.isArray(value)) return value.map((v, i) => walk(v, swaps, `${path}.${i}`))
  if (value && typeof value === 'object') {
    return Object.fromEntries(
      Object.entries(value).map(([k, v]) => [k, walk(v, swaps, path ? `${path}.${k}` : k)]),
    )
  }
  return value
}

/** The catalog of lang with its words for a phone. */
export function forPhone(messages: Messages, lang: Lang): Messages {
  return walk(messages, SWAPS[lang], '') as Messages
}

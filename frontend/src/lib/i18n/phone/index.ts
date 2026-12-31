// The phone app's words (ADR 0050). Its own strings (t.mobile) live here,
// out of the desktop's catalogs, so the desktop build carries none of them. The catalogs speak of "this computer";
// on a phone that is "this phone". Rather than a second copy of every such
// string, each language has a list of phrases to swap, longest first so a
// phrase is not cut by a shorter one, and the phone build applies it to
// the catalog once it is loaded (loadLang). The desktop build never loads
// this folder.
import type { Lang, Messages, PhoneMessages, Widen } from '..'
import ar, { mobile as arMobile } from './ar'
import de, { mobile as deMobile } from './de'
import en, { mobile as enMobile } from './en'
import es, { mobile as esMobile } from './es'
import fr, { mobile as frMobile } from './fr'
import ko, { mobile as koMobile } from './ko'
import pt, { mobile as ptMobile } from './pt'
import ru, { mobile as ruMobile } from './ru'
import vi, { mobile as viMobile } from './vi'
import zh, { mobile as zhMobile } from './zh'

export type Swaps = readonly (readonly [from: string, to: string])[]

/** The phone app's own strings, t.mobile: only the phone build has them. */
export type MobileMessages = Widen<typeof viMobile>

const SWAPS: Record<Lang, Swaps> = { ar, de, en, es, fr, ko, pt, ru, vi, zh }

const MOBILE: Record<Lang, MobileMessages> = {
  ar: arMobile,
  de: deMobile,
  en: enMobile,
  es: esMobile,
  fr: frMobile,
  ko: koMobile,
  pt: ptMobile,
  ru: ruMobile,
  vi: viMobile,
  zh: zhMobile,
}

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

/** The catalog of lang with its words for a phone, and its own strings. */
export function forPhone(messages: Messages, lang: Lang): PhoneMessages {
  return { ...(walk(messages, SWAPS[lang], '') as Messages), mobile: MOBILE[lang] }
}

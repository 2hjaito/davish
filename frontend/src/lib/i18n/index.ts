// The UI language, picked once before the app mounts (ADR 0010). Only the
// chosen strings are loaded; switching saves the choice and restarts Davish.
import { hasRuntime } from '../api/runtime'
import { relaunch } from '../api/update'
import type { IconName } from '../ui/icons'
import { flushPersist, load, save } from '../stores/persist'
import type vi from './vi'
import type { MobileMessages } from './phone'

export type { AgoUnit } from './vi'

export const LANGS = ['vi', 'en', 'ru', 'zh', 'es', 'de', 'ko', 'fr', 'ar', 'pt'] as const

export type Lang = (typeof LANGS)[number]

// vi.ts is `as const`; another language must match its shape, not its text.
// Icon names stay literal since they are not translated.
export type Widen<T> = T extends IconName
  ? T
  : T extends string
    ? string
    : T extends (...args: infer A) => infer R
      ? (...args: A) => Widen<R>
      : T extends readonly (infer U)[]
        ? T extends readonly [unknown, ...unknown[]]
          ? { readonly [K in keyof T]: Widen<T[K]> }
          : readonly Widen<U>[]
        : T extends object
          ? { readonly [K in keyof T]: Widen<T[K]> }
          : T

export type Messages = Widen<typeof vi>

/** The catalog as the phone app has it, with its own strings. */
export type PhoneMessages = Messages & { readonly mobile: MobileMessages }

const LOCALES: Record<Lang, string> = {
  vi: 'vi-VN',
  en: 'en-US',
  ru: 'ru-RU',
  zh: 'zh-CN',
  es: 'es-ES',
  de: 'de-DE',
  ko: 'ko-KR',
  fr: 'fr-FR',
  ar: 'ar',
  pt: 'pt-BR',
}

const LOADERS = {
  vi: () => import('./vi'),
  en: () => import('./en'),
  ru: () => import('./ru'),
  zh: () => import('./zh'),
  es: () => import('./es'),
  de: () => import('./de'),
  ko: () => import('./ko'),
  fr: () => import('./fr'),
  ar: () => import('./ar'),
  pt: () => import('./pt'),
} satisfies Record<Lang, () => Promise<{ default: Messages }>>

/**
 * Every user-facing string, in the current language. t.mobile exists only
 * in the phone build (phone/index.ts); only phone code reads it.
 */
export let t: PhoneMessages
/** The current language. */
export let lang: Lang
/** For Intl and toLocale*: numbers and dates follow the UI language. */
export let locale: string

function isLang(v: unknown): v is Lang {
  return LANGS.some((lang) => lang === v)
}

/** The saved choice; before one is made, the system's language. */
export function savedLang(): Lang {
  // Demo mode keeps its state apart from settings.json, so it is handed the
  // language in the URL (startDemo); previews and screenshots use it too.
  const param = typeof location === 'undefined' ? null : urlLang()
  if (isLang(param)) return param
  const saved = load<unknown>('lang', null)
  if (isLang(saved)) return saved
  const sys = (typeof navigator === 'undefined' ? 'vi' : navigator.language)
    .toLowerCase()
    .split('-')[0]
  return isLang(sys) ? sys : 'en'
}

/** Loads the strings of pick (the saved language by default); call before mounting. */
export async function loadLang(pick: Lang = savedLang()): Promise<void> {
  // The desktop's t has no mobile: only phone code, never loaded there, reads it.
  t = (await LOADERS[pick]()).default as unknown as PhoneMessages
  // The phone app says "this phone" where the desktop says "this computer"
  // (phone/index.ts). Written out so the desktop build drops it.
  if (import.meta.env.MODE === 'mobile') t = (await import('./phone')).forPhone(t, pick)
  lang = pick
  locale = LOCALES[pick]
}

/**
 * Saves next and starts Davish again in it. A restart rather than a page
 * reload, so no terminal or log stream of the old page lives on in Go.
 */
export async function switchLang(next: Lang): Promise<void> {
  if (next === lang) return
  save('lang', next)
  await flushPersist()
  if (hasRuntime) {
    try {
      await relaunch()
      return
    } catch {
      // wails dev runs outside an app bundle: reloading the page will do.
    }
  }
  if (urlLang() === null) {
    location.reload()
    return
  }
  const url = new URL(location.href)
  url.searchParams.set('lang', next)
  location.replace(url)
}

function urlLang(): string | null {
  return new URLSearchParams(location.search).get('lang')
}

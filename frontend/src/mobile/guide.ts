import type { Lang } from '../lib/i18n'

/** Languages the phone guide on davish.app is written in; the rest read English. */
const GUIDE_LANGS: readonly Lang[] = ['vi']

/** The davish.app page that walks through connecting from the phone. */
export function guideURL(lang: Lang): string {
  const prefix = GUIDE_LANGS.includes(lang) ? `/${lang}` : ''
  return `https://davish.app${prefix}/docs/start/phone/`
}

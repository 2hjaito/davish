import { describe, expect, it } from 'vitest'

import type { Lang, Messages } from '..'
import ar from '../ar'
import de from '../de'
import en from '../en'
import es from '../es'
import fr from '../fr'
import ko from '../ko'
import pt from '../pt'
import ru from '../ru'
import vi from '../vi'
import zh from '../zh'
import { forPhone } from '.'

const catalogs: Record<Lang, Messages> = { ar, de, en, es, fr, ko, pt, ru, vi, zh }

/** Every string of a catalog, functions called with a sample argument. */
function strings(v: unknown, path = ''): [string, string][] {
  if (typeof v === 'string') return [[path, v]]
  if (typeof v === 'function') {
    // Arguments of the kinds catalog functions take; the first that works.
    for (const args of [
      ['x', 'y', 'z'],
      [['x'], ['y']],
      [2, 3, 4],
    ]) {
      try {
        return strings((v as (...a: unknown[]) => unknown)(...args), path)
      } catch {
        // the next kind
      }
    }
    return []
  }
  if (v && typeof v === 'object')
    return Object.entries(v).flatMap(([k, x]) => strings(x, path ? `${path}.${k}` : k))
  return []
}

// The words for a computer each catalog uses for the machine running Davish.
const COMPUTER: Record<Lang, RegExp> = {
  en: /computer/i,
  vi: /máy tính/,
  zh: /电脑/,
  es: /ordenador|este equipo|tu equipo/i,
  de: /Computer|Rechner/,
  ko: /컴퓨터/,
  fr: /ordinateur/i,
  ar: /حاسوب/,
  pt: /computador/i,
  ru: /компьютер/i,
}

describe('forPhone', () => {
  it.each(Object.keys(catalogs) as Lang[])('leaves no computer in the %s catalog', (lang) => {
    const left = strings(forPhone(catalogs[lang], lang))
      .filter(
        // The phone's own strings name the computer on purpose (Scan from
        // computer): it is the other device there. So does the computer's
        // side of the key handoff both ways, which the phone never shows.
        ([path, s]) =>
          path !== 'errors.DESKTOP_ONLY' &&
          !path.startsWith('mobile.') &&
          !path.startsWith('keys.handoff.') &&
          !path.startsWith('keys.receive.') &&
          COMPUTER[lang].test(s),
      )
      .map(([path, s]) => `${path}: ${s}`)
    expect(left).toEqual([])
  })

  it('keeps the desktop-only message and calls functions through', () => {
    const t = forPhone(en, 'en')
    expect(t.errors.DESKTOP_ONLY).toBe(en.errors.DESKTOP_ONLY)
    expect(t.keys.generated('id_x')).toBe('Created id_x in ~/.ssh on this phone.')
    expect(t.keys.filters.local).toBe('On this phone')
  })
})

describe('the English phone catalog', () => {
  it('speaks of tapping, not clicking', () => {
    const phone = forPhone(en, 'en')
    const left = strings(phone).filter(([, s]) => /click/i.test(s))
    expect(left).toEqual([])
    expect(phone.cron.noJobs).toBe('No jobs yet. Tap + to add one.')
  })
})

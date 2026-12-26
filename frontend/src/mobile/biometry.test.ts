import { describe, expect, it } from 'vitest'

import ar from '../lib/i18n/ar'
import de from '../lib/i18n/de'
import en from '../lib/i18n/en'
import es from '../lib/i18n/es'
import fr from '../lib/i18n/fr'
import ko from '../lib/i18n/ko'
import pt from '../lib/i18n/pt'
import vi from '../lib/i18n/vi'
import zh from '../lib/i18n/zh'
import { forPhone } from '../lib/i18n/phone'
import { biometryWords, faceID } from './biometry'

const catalogs = { ar, de, en, es, fr, ko, pt, vi, zh }

describe('faceID', () => {
  // A catalog whose Touch ID string lost the name would show "Touch ID" on
  // an iPhone with Face ID: translate both strings with the name kept.
  it.each(Object.entries(catalogs))('turns %s Touch ID strings into Face ID', (_, t) => {
    for (const text of [t.lock.touchID, t.settings.lockOnTouchID]) {
      expect(faceID(text)).not.toBe(text)
      expect(faceID(text)).toMatch(/Face ID|面容 ID/)
    }
  })

  it('keeps the fingerprint words on Android and Touch ID on an older iPhone', () => {
    const t = forPhone(en, 'en')
    expect(biometryWords('fingerprint', t).button).toBe(t.mobile.fingerprint)
    expect(biometryWords('touch', t).button).toBe(en.lock.touchID)
    expect(biometryWords('face', t)).toEqual({
      button: 'Use Face ID',
      hint: 'Unlock with Face ID or the lock password.',
    })
  })
})

// The words for the phone's biometric unlock (ADR 0050). Android says
// fingerprint; an iPhone says Face ID or Touch ID, as its own Settings do.
// "Face ID" is a name, not a phrase: it takes the place of "Touch ID" in
// the catalogs' Touch ID strings (面容 ID for 触控 ID in Chinese, Apple's
// names), so no new string is needed (biometry.test.ts checks every catalog).
import type { PhoneMessages } from '../lib/i18n'

export type BiometryKind = 'fingerprint' | 'face' | 'touch'

/** The Touch ID wording turned into Face ID. */
export function faceID(text: string): string {
  return text.replace('Touch ID', 'Face ID').replace('触控 ID', '面容 ID')
}

/** The lock screen's button and Settings' hint for kind. */
export function biometryWords(
  kind: BiometryKind,
  t: Pick<PhoneMessages, 'lock' | 'settings' | 'mobile'>,
): { button: string; hint: string } {
  if (kind === 'touch') return { button: t.lock.touchID, hint: t.settings.lockOnTouchID }
  if (kind === 'face')
    return { button: faceID(t.lock.touchID), hint: faceID(t.settings.lockOnTouchID) }
  return { button: t.mobile.fingerprint, hint: t.mobile.lockOnFingerprint }
}

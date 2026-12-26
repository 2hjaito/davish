// The fingerprint, Face ID or Touch ID before a destructive action on a
// phone (ADR 0050), when turned on in Settings → Security: a phone left
// unlocked in someone else's hand cannot stop or remove things with one
// tap. Only the phone build loads this.
import { PLUGIN } from '../lib/api/mobile/bridge'
import { native } from '../lib/api/mobile/system'
import { load, save } from '../lib/stores/persist'

const KEY = 'mobile:guard'

export function guardOn(): boolean {
  return load<boolean>(KEY, false)
}

export function setGuardOn(on: boolean): void {
  save(KEY, on)
}

/**
 * True when the action may run: the setting is off, the phone has no
 * biometric set up, or the person passed it. False when they cancelled.
 */
export async function guardAction(reason: string): Promise<boolean> {
  if (!guardOn()) return true
  const bridge = native()
  if (!bridge) return true
  try {
    const r = (await bridge.nativePromise(PLUGIN, 'confirmBiometric', { reason })) as {
      ok?: boolean
    }
    return r?.ok !== false
  } catch {
    return false
  }
}

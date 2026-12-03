// Recording new keys for a command in Settings → Keyboard. While it records,
// every key press is the recorder's: none reaches the shortcut dispatcher,
// so ⌘W shows ⌘W instead of closing Settings.
import { keyFromEvent, type OS } from '../../lib/keys/keys'
import { whyNot, type Refusal } from '../../lib/keys/rules'

/** What a key press asks of the recorder. */
export type RecordStep =
  | { kind: 'keep' }
  | { kind: 'cancel' }
  | { kind: 'pending'; key: string; refusal: Refusal | null }
  | { kind: 'ignore' }

const plain = (e: Pick<KeyboardEvent, 'metaKey' | 'ctrlKey' | 'altKey' | 'shiftKey'>) =>
  !e.metaKey && !e.ctrlKey && !e.altKey && !e.shiftKey

/**
 * Takes a key press while recording: Enter keeps the keys shown, Escape
 * cancels, a lone modifier waits for the rest, anything else is the keys
 * to show, with why they cannot be used.
 */
export function recordKey(
  e: Pick<
    KeyboardEvent,
    | 'key'
    | 'code'
    | 'metaKey'
    | 'ctrlKey'
    | 'altKey'
    | 'shiftKey'
    | 'preventDefault'
    | 'stopPropagation'
  >,
  os: OS,
): RecordStep {
  e.preventDefault()
  e.stopPropagation()
  if (e.key === 'Enter' && plain(e)) return { kind: 'keep' }
  if (e.key === 'Escape' && plain(e)) return { kind: 'cancel' }
  // A lone modifier, or a key no key string names.
  const key = keyFromEvent(e, os)
  if (key === null) return { kind: 'ignore' }
  return { kind: 'pending', key, refusal: whyNot(key, os) }
}

/**
 * A plain Tab or Shift+Tab while recording moves the focus between the
 * recorder's own controls instead of being recorded, so the buttons can be
 * reached from the keyboard. Any other key, ⌘Tab and ⌃Tab included, is
 * for recordKey.
 */
export function tabMove(
  e: Pick<KeyboardEvent, 'key' | 'metaKey' | 'ctrlKey' | 'altKey' | 'shiftKey'>,
): 'forward' | 'back' | null {
  if (e.key !== 'Tab' || e.metaKey || e.ctrlKey || e.altKey) return null
  return e.shiftKey ? 'back' : 'forward'
}

// Key strings such as 'cmd+shift+w': parsing, key events, labels.
import { isLinux, isMac } from '../shell/platform'

export type OS = 'mac' | 'windows' | 'linux'

export function currentOS(): OS {
  return isMac ? 'mac' : isLinux ? 'linux' : 'windows'
}

export interface Chord {
  cmd: boolean
  ctrl: boolean
  alt: boolean
  shift: boolean
  key: string
}

/** Keys written as themselves. Shift never counts for these: layouts differ. */
export const PUNCTUATION: readonly string[] = [
  '[',
  ']',
  ',',
  '.',
  '/',
  ';',
  "'",
  '\\',
  '`',
  '-',
  '=',
]

const NAMED = [
  'up',
  'down',
  'left',
  'right',
  'backspace',
  'delete',
  'enter',
  'space',
  'tab',
  'escape',
  'home',
  'end',
  'pageup',
  'pagedown',
]

// KeyboardEvent.key to key name.
const EVENT_NAMES: Record<string, string> = {
  ArrowUp: 'up',
  ArrowDown: 'down',
  ArrowLeft: 'left',
  ArrowRight: 'right',
  Backspace: 'backspace',
  Delete: 'delete',
  Enter: 'enter',
  ' ': 'space',
  Tab: 'tab',
  Escape: 'escape',
  Home: 'home',
  End: 'end',
  PageUp: 'pageup',
  PageDown: 'pagedown',
}

// KeyboardEvent.code to punctuation, for when key is a dead or ⌥ character.
const CODE_PUNCTUATION: Record<string, string> = {
  BracketLeft: '[',
  BracketRight: ']',
  Comma: ',',
  Period: '.',
  Slash: '/',
  Semicolon: ';',
  Quote: "'",
  Backslash: '\\',
  Backquote: '`',
  Minus: '-',
  Equal: '=',
}

function validKey(k: string): boolean {
  return (
    /^[a-z0-9]$/.test(k) ||
    /^f([1-9]|1[0-2])$/.test(k) ||
    k === 'plus' ||
    PUNCTUATION.includes(k) ||
    NAMED.includes(k)
  )
}

const isPunctuation = (k: string) => k === 'plus' || PUNCTUATION.includes(k)

/** null when s is not a key string. */
export function parseKey(s: string): Chord | null {
  const parts = s.toLowerCase().split('+')
  const key = parts.pop() ?? ''
  if (!validKey(key)) return null
  const c: Chord = { cmd: false, ctrl: false, alt: false, shift: false, key }
  for (const m of parts) {
    if (m !== 'cmd' && m !== 'ctrl' && m !== 'alt' && m !== 'shift') return null
    c[m] = true
  }
  if (isPunctuation(key)) c.shift = false
  return c
}

export function formatKey(c: Chord): string {
  const shift = c.shift && !isPunctuation(c.key)
  return [c.cmd && 'cmd', c.ctrl && 'ctrl', c.alt && 'alt', shift && 'shift', c.key]
    .filter(Boolean)
    .join('+')
}

/** The key string for a key event, or null for a lone modifier or an unknown key. */
export function keyFromEvent(
  e: Pick<KeyboardEvent, 'key' | 'code' | 'metaKey' | 'ctrlKey' | 'altKey' | 'shiftKey'>,
  os: OS,
): string | null {
  if (e.metaKey && os !== 'mac') return null
  const key = resolveKey(e)
  if (key === null) return null
  return formatKey({ cmd: e.metaKey, ctrl: e.ctrlKey, alt: e.altKey, shift: e.shiftKey, key })
}

function resolveKey(e: Pick<KeyboardEvent, 'key' | 'code'>): string | null {
  const punctuation = PUNCTUATION.includes(e.key) || e.key === '+'
  // Letters by physical key: ⌥ on macOS turns them into other characters.
  // Unless the letter key types punctuation, as , on M in French AZERTY.
  const letter = /^Key([A-Z])$/.exec(e.code)
  if (letter?.[1] && !punctuation) return letter[1].toLowerCase()
  if (punctuation) return e.key === '+' ? 'plus' : e.key
  // A letter on a key that is not a letter key, as M on ; in French AZERTY.
  if (/^[a-z]$/i.test(e.key)) return e.key.toLowerCase()
  // Keypad digits too, while Num Lock has them type digits and not End, ↓…
  let m = /^(?:Digit|Numpad)([0-9])$/.exec(e.code)
  if (m?.[1] && (e.code.startsWith('Digit') || e.key === m[1])) return m[1]
  m = /^F(\d{1,2})$/.exec(e.code)
  if (m?.[1] && validKey(`f${m[1]}`)) return `f${m[1]}`
  return EVENT_NAMES[e.key] ?? CODE_PUNCTUATION[e.code] ?? null
}

/** What code's key types alone on a US layout: a letter, digit or punctuation, or null. */
export function codeChar(code: string): string | null {
  const m = /^(?:Key([A-Z])|(?:Digit|Numpad)([0-9]))$/.exec(code)
  if (m) return (m[1] ?? m[2] ?? '').toLowerCase()
  return CODE_PUNCTUATION[code] ?? null
}

const MAC_KEYS: Record<string, string> = {
  backspace: '⌫',
  delete: '⌦',
  enter: '↩',
  tab: '⇥',
  escape: 'Esc',
  space: 'Space',
  up: '↑',
  down: '↓',
  left: '←',
  right: '→',
}

const WORDS: Record<string, string> = {
  plus: '+',
  pageup: 'PageUp',
  pagedown: 'PageDown',
}

function keyName(key: string, os: OS): string {
  if (os === 'mac' && MAC_KEYS[key]) return MAC_KEYS[key]
  if (WORDS[key]) return WORDS[key]
  return key.length === 1 || /^f\d+$/.test(key)
    ? key.toUpperCase()
    : key.charAt(0).toUpperCase() + key.slice(1)
}

/** A key string's keys one by one, as drawn on keycaps: ⌘ ⇧ W or Ctrl Shift W. */
export function keyParts(s: string, os: OS): string[] {
  const c = parseKey(s)
  if (!c) return [s]
  const mods =
    os === 'mac'
      ? [c.cmd && '⌘', c.ctrl && '⌃', c.alt && '⌥', c.shift && '⇧']
      : [
          c.cmd && (os === 'windows' ? 'Win' : 'Super'),
          c.ctrl && 'Ctrl',
          c.alt && 'Alt',
          c.shift && 'Shift',
        ]
  return [...mods.filter((m): m is string => !!m), keyName(c.key, os)]
}

/** The label for a key string, such as ⌘⇧W or Ctrl+Shift+W. */
export function keyLabel(s: string, os: OS): string {
  return keyParts(s, os).join(os === 'mac' ? '' : '+')
}

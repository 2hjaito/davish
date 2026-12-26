// The Terminal's row of extra keys on a phone (ADR 0050, M74 step 5): what
// a phone's keyboard lacks. Keys reach xterm.js the way a keyboard's do, as
// events on its hidden input, so the desktop Terminal is not changed.
import { load, save } from '../lib/stores/persist'

export type Modifier = 'ctrl' | 'alt'

export type ExtraKey =
  | { kind: 'key'; label: string; key: string; keyCode: number }
  | { kind: 'text'; label: string; text: string }
  | { kind: 'mod'; label: string; mod: Modifier }
  | { kind: 'action'; label: string; action: KeyAction }

/** Keys that do something besides typing: paste, the font a size up or down. */
export type KeyAction = 'paste' | 'bigger' | 'smaller'

/** The named keys a row can hold; any other word is typed as written. */
const NAMED: Record<string, ExtraKey> = {
  esc: { kind: 'key', label: 'esc', key: 'Escape', keyCode: 27 },
  tab: { kind: 'key', label: 'tab', key: 'Tab', keyCode: 9 },
  ctrl: { kind: 'mod', label: 'ctrl', mod: 'ctrl' },
  alt: { kind: 'mod', label: 'alt', mod: 'alt' },
  '←': { kind: 'key', label: '←', key: 'ArrowLeft', keyCode: 37 },
  '↑': { kind: 'key', label: '↑', key: 'ArrowUp', keyCode: 38 },
  '↓': { kind: 'key', label: '↓', key: 'ArrowDown', keyCode: 40 },
  '→': { kind: 'key', label: '→', key: 'ArrowRight', keyCode: 39 },
  home: { kind: 'key', label: 'home', key: 'Home', keyCode: 36 },
  end: { kind: 'key', label: 'end', key: 'End', keyCode: 35 },
  pgup: { kind: 'key', label: 'pgup', key: 'PageUp', keyCode: 33 },
  pgdn: { kind: 'key', label: 'pgdn', key: 'PageDown', keyCode: 34 },
  paste: { kind: 'action', label: 'paste', action: 'paste' },
  'a+': { kind: 'action', label: 'A+', action: 'bigger' },
  'a-': { kind: 'action', label: 'A−', action: 'smaller' },
}
const ALIASES: Record<string, string> = { left: '←', up: '↑', down: '↓', right: '→' }

/** The row as it comes, until changed in Settings → Terminal. */
export const DEFAULT_KEYS = 'esc ctrl alt tab | ~ / - ← ↑ ↓ → paste'

const KEY = 'mobile:keys'

/** The row as written in Settings → Terminal. */
export function keysSpec(): string {
  return load<string>(KEY, DEFAULT_KEYS)
}

/** Tells a Terminal on screen that the row changed. */
export const KEYS_CHANGED = 'davish:mobile-keys'

export function setKeysSpec(spec: string): void {
  save(KEY, spec.trim() || DEFAULT_KEYS)
  window.dispatchEvent(new Event(KEYS_CHANGED))
}

/**
 * The row a setting describes: words separated by spaces, each a named key
 * (esc, tab, ctrl, alt, arrows, home, end, pgup, pgdn, paste, a+, a-) or
 * text to type.
 * Repeats are dropped; an empty row is the default.
 */
export function parseKeys(spec: string): ExtraKey[] {
  const seen = new Set<string>()
  const keys: ExtraKey[] = []
  for (const raw of spec.split(/\s+/)) {
    const word = raw.slice(0, 12)
    if (!word || seen.has(word.toLowerCase())) continue
    seen.add(word.toLowerCase())
    const name = ALIASES[word.toLowerCase()] ?? word.toLowerCase()
    keys.push(NAMED[name] ?? { kind: 'text', label: word, text: word })
  }
  return keys.length > 0 ? keys : parseKeys(DEFAULT_KEYS)
}

export const EXTRA_KEYS: readonly ExtraKey[] = parseKeys(DEFAULT_KEYS)

/** The font size a step bigger or smaller, kept in range by the setting. */
export function nextFontSize(size: number, action: 'bigger' | 'smaller'): number {
  return size + (action === 'bigger' ? 1 : -1)
}

/**
 * Pastes text into the terminal as a keyboard's paste would: xterm.js reads
 * the paste event, and a shell with bracketed paste does not run it.
 */
export function pasteText(target: HTMLTextAreaElement, text: string): void {
  if (!text) return
  const data = new DataTransfer()
  data.setData('text/plain', text)
  target.dispatchEvent(
    new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }),
  )
}

/**
 * A modifier's state: off, on for the next key, or locked on. A tap turns
 * it on or off; a second tap soon after the first locks it.
 */
export type ModState = 'off' | 'once' | 'locked'

export function tapModifier(state: ModState, doubleTap: boolean): ModState {
  if (state === 'off') return 'once'
  if (state === 'once' && doubleTap) return 'locked'
  return 'off'
}

/**
 * The key and keyCode of Ctrl with a typed character, as xterm.js reads
 * them; null for a character Ctrl does nothing with.
 */
export function ctrlKeyOf(ch: string): { key: string; keyCode: number } | null {
  if (ch.length !== 1) return null
  const c = ch.toLowerCase()
  if (c >= 'a' && c <= 'z') return { key: c, keyCode: c.toUpperCase().charCodeAt(0) }
  const others: Record<string, number> = { '[': 219, '\\': 220, ']': 221, ' ': 32 }
  return c in others ? { key: c, keyCode: others[c]! } : null
}

/** A keydown xterm.js understands: its keyCode cannot be set by the constructor. */
export function keydown(
  key: string,
  keyCode: number,
  ctrlKey = false,
  altKey = false,
): KeyboardEvent {
  const ev = new KeyboardEvent('keydown', {
    key,
    ctrlKey,
    altKey,
    bubbles: true,
    cancelable: true,
  })
  Object.defineProperty(ev, 'keyCode', { get: () => keyCode })
  Object.defineProperty(ev, 'which', { get: () => keyCode })
  return ev
}

/** The hidden input of the terminal on screen: the one inside root that shows. */
export function activeInput(root: ParentNode): HTMLTextAreaElement | null {
  for (const el of root.querySelectorAll<HTMLTextAreaElement>('.xterm-helper-textarea')) {
    const term = el.closest('.xterm')
    if (term && term.getClientRects().length > 0) return el
  }
  return null
}

/** Types text into the terminal as a phone keyboard would. */
export function typeText(input: HTMLTextAreaElement, text: string) {
  input.value = text
  input.dispatchEvent(
    new InputEvent('input', { data: text, inputType: 'insertText', bubbles: true }),
  )
  input.value = ''
}

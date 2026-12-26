// The Terminal's row of extra keys on a phone (ADR 0050, M74 step 5): what
// a phone's keyboard lacks. Keys reach xterm.js the way a keyboard's do, as
// events on its hidden input, so the desktop Terminal is not changed.

export type ExtraKey =
  | { kind: 'key'; label: string; key: string; keyCode: number }
  | { kind: 'text'; label: string; text: string }
  | { kind: 'ctrl'; label: string }

export const EXTRA_KEYS: readonly ExtraKey[] = [
  { kind: 'key', label: 'esc', key: 'Escape', keyCode: 27 },
  { kind: 'ctrl', label: 'ctrl' },
  { kind: 'key', label: 'tab', key: 'Tab', keyCode: 9 },
  { kind: 'text', label: '|', text: '|' },
  { kind: 'text', label: '~', text: '~' },
  { kind: 'text', label: '/', text: '/' },
  { kind: 'text', label: '-', text: '-' },
  { kind: 'key', label: '←', key: 'ArrowLeft', keyCode: 37 },
  { kind: 'key', label: '↑', key: 'ArrowUp', keyCode: 38 },
  { kind: 'key', label: '↓', key: 'ArrowDown', keyCode: 40 },
  { kind: 'key', label: '→', key: 'ArrowRight', keyCode: 39 },
]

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
export function keydown(key: string, keyCode: number, ctrlKey = false): KeyboardEvent {
  const ev = new KeyboardEvent('keydown', { key, ctrlKey, bubbles: true, cancelable: true })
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

// Which keys may be bound to a command.
import type { CommandDef } from './commands'
import { PUNCTUATION, formatKey, parseKey, type OS } from './keys'

/** Why a key cannot be bound. 'shell' is a command's own (whyNotFor); the rest are any key's. */
export type Refusal = 'platform' | 'typing' | 'navigation' | 'reserved' | 'shell'

const ZOOM = ['ctrl+0', 'ctrl+shift+0', 'ctrl+=', 'ctrl+-']
const ZOOM_PLUS = ['ctrl+plus']
const CLIPBOARD = ['ctrl+a', 'ctrl+c', 'ctrl+v', 'ctrl+x', 'ctrl+z', 'ctrl+y']

/** Keys the system or the text fields own, all in canonical form. */
export const RESERVED: Record<OS, readonly string[]> = {
  mac: [
    'cmd+q',
    'cmd+h',
    'cmd+alt+h',
    'cmd+tab',
    'cmd+space',
    'cmd+`',
    'cmd+z',
    'cmd+shift+z',
    'cmd+x',
    'cmd+c',
    'cmd+v',
    'cmd+alt+shift+v',
    'cmd+a',
  ],
  windows: ['ctrl+p', ...CLIPBOARD, 'alt+f4', ...ZOOM, ...ZOOM_PLUS],
  linux: [...CLIPBOARD, 'alt+f4', ...ZOOM, ...ZOOM_PLUS],
}

export const EDITS_TEXT: Record<OS, readonly string[]> = {
  mac: ['cmd+backspace', 'alt+backspace', 'cmd+delete', 'alt+delete'],
  windows: ['ctrl+backspace', 'ctrl+delete'],
  linux: ['ctrl+backspace', 'ctrl+delete'],
}

const NAVIGATION = [
  'up',
  'down',
  'left',
  'right',
  'tab',
  'enter',
  'escape',
  'home',
  'end',
  'pageup',
  'pagedown',
]

const isTypeable = (k: string) =>
  /^[a-z0-9]$/.test(k) || k === 'plus' || k === 'space' || PUNCTUATION.includes(k)

/** Why key cannot be bound on os, or null when it may be. */
export function whyNot(key: string, os: OS): Refusal | null {
  const c = parseKey(key)
  if (!c) return null
  if (c.cmd && os !== 'mac') return 'platform'
  const k = formatKey(c)
  if (RESERVED[os].includes(k)) return 'reserved'
  const bare = !c.cmd && !c.ctrl && !c.alt
  if (bare && NAVIGATION.includes(c.key)) return 'navigation'
  if (isTypeable(c.key) && !c.cmd && !c.ctrl && (os === 'mac' || !c.alt)) return 'typing'
  return null
}

/**
 * Why key cannot be bound to c on os, or null when it may be. Inside a
 * terminal, a key without ⌘, Ctrl or Alt always goes to the shell, so a
 * Terminal command never gets one: its label would show keys that do
 * nothing there.
 */
export function whyNotFor(c: Pick<CommandDef, 'group'>, key: string, os: OS): Refusal | null {
  const refusal = whyNot(key, os)
  if (refusal) return refusal
  const k = parseKey(key)
  if (k && c.group === 'terminal' && !k.cmd && !k.ctrl && !k.alt) return 'shell'
  return null
}

/** True when key is a text-deleting shortcut of os that a text field handles. */
export function editsText(key: string, os: OS): boolean {
  const c = parseKey(key)
  return c !== null && EDITS_TEXT[os].includes(formatKey(c))
}

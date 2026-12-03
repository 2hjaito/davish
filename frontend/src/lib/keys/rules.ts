// Which keys may be bound to a command.
import { PUNCTUATION, formatKey, parseKey, type OS } from './keys'

export type Refusal = 'platform' | 'typing' | 'navigation' | 'reserved'

const ZOOM = ['ctrl+0', 'ctrl+shift+0', 'ctrl+=', 'ctrl+shift+=', 'ctrl+-', 'ctrl+shift+-']
const ZOOM_PLUS = ['ctrl+plus', 'ctrl+shift+plus']
const CLIPBOARD = ['ctrl+a', 'ctrl+c', 'ctrl+v', 'ctrl+x', 'ctrl+z', 'ctrl+y']

/** Keys the system or the text fields own. */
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
  linux: [...CLIPBOARD, ...ZOOM, ...ZOOM_PLUS],
}

const EDITS_TEXT: Record<OS, readonly string[]> = {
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

const canonical = (s: string) => {
  const c = parseKey(s)
  return c ? formatKey(c) : s
}

const isTypeable = (k: string) =>
  /^[a-z0-9]$/.test(k) || k === 'plus' || k === 'space' || PUNCTUATION.includes(k)

/** Why key cannot be bound on os, or null when it may be. */
export function whyNot(key: string, os: OS): Refusal | null {
  const c = parseKey(key)
  if (!c) return null
  if (c.cmd && os !== 'mac') return 'platform'
  const k = formatKey(c)
  if (RESERVED[os].some((r) => canonical(r) === k)) return 'reserved'
  const bare = !c.cmd && !c.ctrl && !c.alt
  if (bare && NAVIGATION.includes(c.key)) return 'navigation'
  if (isTypeable(c.key) && !c.cmd && !c.ctrl && (os === 'mac' || !c.alt)) return 'typing'
  return null
}

/** True when key is a text-deleting shortcut of os that a text field handles. */
export function editsText(key: string, os: OS): boolean {
  return EDITS_TEXT[os].includes(canonical(key))
}

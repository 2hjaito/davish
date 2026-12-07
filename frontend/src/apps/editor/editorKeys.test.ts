import type { KeyBinding } from '@codemirror/view'
import { describe, expect, it } from 'vitest'

import { editorOwns } from '../../lib/keys/editorKeys'
import { formatKey, parseKey, PUNCTUATION, type OS } from '../../lib/keys/keys'
import { editorKeymap } from './keymap'

// CodeMirror's names for a platform's variant of a binding.
const PLATFORM = { mac: 'mac', windows: 'win', linux: 'linux' } as const

// CodeMirror's key names that are not ours.
const NAMES: Record<string, string> = {
  ArrowUp: 'up',
  ArrowDown: 'down',
  ArrowLeft: 'left',
  ArrowRight: 'right',
  ' ': 'space',
  Space: 'space',
}

/** A CodeMirror key name such as Shift-Mod-k as our key string, or null. */
function toKey(name: string, os: OS): string | null {
  const parts = name.split(/-(?!$)/)
  let key = parts.pop() ?? ''
  const mods = new Set<string>()
  for (const m of parts.map((p) => p.toLowerCase())) {
    if (m === 'mod') mods.add(os === 'mac' ? 'cmd' : 'ctrl')
    else if (m === 'cmd' || m === 'meta') mods.add('cmd')
    else if (m === 'ctrl' || m === 'alt' || m === 'shift') mods.add(m)
    else throw new Error(`unknown modifier in ${name}`)
  }
  // Alt-A is the character A: typed with Shift.
  if (/^[A-Z]$/.test(key)) mods.add('shift')
  key = NAMES[key] ?? key.toLowerCase()
  const c = parseKey([...mods, key].join('+'))
  return c && formatKey(c)
}

/** Every key the Editor's CodeMirror keymap binds on os, ours spelled. */
function keymapKeys(bindings: readonly KeyBinding[], os: OS): string[] {
  const keys: string[] = []
  for (const b of bindings) {
    const name = b[PLATFORM[os]] ?? b.key
    if (!name) continue
    for (const n of b.shift ? [name, `Shift-${name}`] : [name]) {
      const k = toKey(n, os)
      if (k) keys.push(k)
    }
  }
  return keys
}

/** The rule in editorKeys.ts: only keys with ⌘, Ctrl or Alt. */
const modified = (key: string) => {
  const c = parseKey(key)
  return !!c && (c.cmd || c.ctrl || c.alt)
}

// Every key string there is, in its one spelling.
const KEYS = [
  ...'abcdefghijklmnopqrstuvwxyz0123456789',
  ...Array.from({ length: 12 }, (_, i) => `f${i + 1}`),
  'plus',
  ...PUNCTUATION,
  ...['up', 'down', 'left', 'right', 'backspace', 'delete', 'enter', 'space', 'tab'],
  ...['escape', 'home', 'end', 'pageup', 'pagedown'],
]
const MODS = ['cmd', 'ctrl', 'alt', 'shift'] as const
const ALL_KEYS = [
  ...new Set(
    KEYS.flatMap((key) =>
      Array.from({ length: 16 }, (_, bits) => {
        const c = { cmd: false, ctrl: false, alt: false, shift: false, key }
        MODS.forEach((m, i) => (c[m] = (bits & (1 << i)) !== 0))
        return formatKey(c)
      }),
    ),
  ),
]

describe('editorOwns', () => {
  it.each(['mac', 'windows', 'linux'] as const)(
    'is true for exactly the keys CodeMirror binds with ⌘, Ctrl or Alt on %s',
    (os) => {
      const want = new Set(keymapKeys(editorKeymap, os).filter(modified))
      const owned = new Set(ALL_KEYS.filter((k) => editorOwns(k, os)))
      expect([...owned].sort()).toEqual([...want].sort())
    },
  )

  it('knows comment and tab-focus keys', () => {
    expect(editorOwns('cmd+/', 'mac')).toBe(true)
    expect(editorOwns('ctrl+m', 'windows')).toBe(true)
    expect(editorOwns('shift+cmd+L', 'mac')).toBe(true)
  })

  it('leaves Save and Find to their commands, and bare keys out', () => {
    expect(editorOwns('cmd+s', 'mac')).toBe(false)
    expect(editorOwns('cmd+f', 'mac')).toBe(false)
    expect(editorOwns('ctrl+f', 'windows')).toBe(false)
    expect(editorOwns('escape', 'mac')).toBe(false)
    expect(editorOwns('nonsense', 'mac')).toBe(false)
  })
})

describe('editorKeymap', () => {
  it('has no binding of its own for Find', () => {
    const names = editorKeymap.flatMap((b) => [b.key, b.mac, b.win, b.linux])
    expect(names).not.toContain('Mod-f')
  })

  it('has no binding with ⌘, Ctrl or Alt that our key strings cannot spell', () => {
    for (const os of ['mac', 'windows', 'linux'] as const) {
      for (const b of editorKeymap) {
        const name = b[PLATFORM[os]] ?? b.key
        if (!name || !/(Mod|Ctrl|Alt|Cmd|Meta)-/.test(name)) continue
        expect(toKey(name, os), name).not.toBeNull()
      }
    }
  })
})

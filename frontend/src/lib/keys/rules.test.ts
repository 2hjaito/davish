import { describe, expect, it } from 'vitest'
import { formatKey, parseKey, type OS } from './keys'
import { commandById } from './commands'
import { RESERVED, EDITS_TEXT, editsText, whyNot, whyNotFor } from './rules'

describe('whyNot', () => {
  it('refuses cmd off macOS as platform', () => {
    expect(whyNot('cmd+t', 'windows')).toBe('platform')
    expect(whyNot('cmd+t', 'linux')).toBe('platform')
  })

  it('refuses keys that type a character as typing', () => {
    expect(whyNot('a', 'mac')).toBe('typing')
    expect(whyNot('shift+a', 'linux')).toBe('typing')
    expect(whyNot('space', 'mac')).toBe('typing')
    expect(whyNot('alt+e', 'mac')).toBe('typing')
    expect(whyNot('alt+shift+e', 'mac')).toBe('typing')
    expect(whyNot('alt+e', 'windows')).toBeNull()
  })

  it('refuses plain navigation keys', () => {
    expect(whyNot('up', 'mac')).toBe('navigation')
    expect(whyNot('shift+tab', 'linux')).toBe('navigation')
    expect(whyNot('enter', 'windows')).toBe('navigation')
    expect(whyNot('cmd+up', 'mac')).toBeNull()
  })

  it('allows function and delete keys', () => {
    expect(whyNot('f2', 'mac')).toBeNull()
    expect(whyNot('delete', 'linux')).toBeNull()
    expect(whyNot('ctrl+shift+c', 'windows')).toBeNull()
  })

  it('refuses every reserved key', () => {
    for (const os of ['mac', 'windows', 'linux'] as OS[])
      for (const key of RESERVED[os]) expect(whyNot(key, os), `${os} ${key}`).toBe('reserved')
  })

  it('keeps every reserved and text-editing key canonical', () => {
    for (const os of ['mac', 'windows', 'linux'] as OS[])
      for (const key of [...RESERVED[os], ...EDITS_TEXT[os]]) {
        const parsed = parseKey(key)
        expect(parsed, `${os} ${key}`).not.toBeNull()
        expect(formatKey(parsed!), `${os} ${key}`).toBe(key)
      }
  })

  it('normalizes the key it is asked about', () => {
    expect(whyNot('ctrl+shift+=', 'windows')).toBe('reserved')
    expect(whyNot('Shift+CMD+z', 'mac')).toBe('reserved')
  })

  it('reserves Alt+F4 on Linux too', () => {
    expect(whyNot('alt+f4', 'linux')).toBe('reserved')
  })
})

describe('whyNotFor', () => {
  const newTab = commandById('terminal.newTab')!
  const rename = commandById('files.rename')!

  it('refuses keys without ⌘, Ctrl or Alt for Terminal commands: they go to the shell', () => {
    expect(whyNotFor(newTab, 'f5', 'mac')).toBe('shell')
    expect(whyNotFor(newTab, 'shift+f5', 'windows')).toBe('shell')
    expect(whyNotFor(newTab, 'delete', 'linux')).toBe('shell')
  })

  it('lets Terminal commands have keys with ⌘, Ctrl or Alt', () => {
    expect(whyNotFor(newTab, 'cmd+n', 'mac')).toBeNull()
    expect(whyNotFor(newTab, 'ctrl+n', 'mac')).toBeNull()
    expect(whyNotFor(newTab, 'ctrl+alt+n', 'windows')).toBeNull()
    expect(whyNotFor(newTab, 'alt+f5', 'linux')).toBeNull()
  })

  it("says first what whyNot says, and lets other apps' commands have bare keys", () => {
    expect(whyNotFor(newTab, 'a', 'mac')).toBe('typing')
    expect(whyNotFor(newTab, 'cmd+q', 'mac')).toBe('reserved')
    expect(whyNotFor(rename, 'f5', 'mac')).toBeNull()
    expect(whyNotFor(rename, 'a', 'mac')).toBe('typing')
  })
})

describe('editsText', () => {
  it('knows the delete shortcuts of each OS', () => {
    expect(editsText('cmd+backspace', 'mac')).toBe(true)
    expect(editsText('ctrl+backspace', 'mac')).toBe(false)
    expect(editsText('ctrl+delete', 'windows')).toBe(true)
    expect(editsText('alt+backspace', 'linux')).toBe(false)
    expect(editsText('Cmd+Backspace', 'mac')).toBe(true)
  })
})

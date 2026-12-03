import { describe, expect, it } from 'vitest'
import type { OS } from './keys'
import { RESERVED, editsText, whyNot } from './rules'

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
})

describe('editsText', () => {
  it('knows the delete shortcuts of each OS', () => {
    expect(editsText('cmd+backspace', 'mac')).toBe(true)
    expect(editsText('ctrl+backspace', 'mac')).toBe(false)
    expect(editsText('ctrl+delete', 'windows')).toBe(true)
    expect(editsText('alt+backspace', 'linux')).toBe(false)
  })
})

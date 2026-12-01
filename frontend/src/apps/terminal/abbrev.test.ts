import { describe, expect, it } from 'vitest'

import { aliasIn, TypedTail } from './abbrev'

const typed = (...keys: string[]) => {
  const t = new TypedTail()
  for (const k of keys) t.feed(k)
  return t
}

describe('TypedTail', () => {
  it('follows keys typed one by one', () => {
    expect(typed(...';dv-log').word()).toBe(';dv-log')
    expect(typed(...'ls ;dv').word()).toBe(';dv')
  })
  it('follows Backspace', () => {
    expect(typed(...';dv-lox', '\x7f', 'g').word()).toBe(';dv-log')
  })
  it('gives up on keys it cannot follow', () => {
    // arrow left, Ctrl+R, Enter, Tab completion, a paste, Ctrl+A
    for (const k of ['\x1b[D', '\x12', '\r', '\t', 'docker ps', '\x01']) {
      expect(typed(...';dv', k).word()).toBe('')
    }
  })
  it('starts again after giving up', () => {
    expect(typed(...'abc', '\x1b[A', ...';dv').word()).toBe(';dv')
  })
  it('has nothing after a space', () => {
    expect(typed(...';dv ').word()).toBe('')
  })
  it('counts a character outside ASCII as one key', () => {
    expect(typed('é', '\x7f', ...';x').word()).toBe(';x')
  })
})

describe('aliasIn', () => {
  it('takes the word after the prefix', () => {
    expect(aliasIn(';dv-log', ';')).toBe('dv-log')
  })
  it('leaves Tab to the shell otherwise', () => {
    expect(aliasIn('dv-log', ';')).toBeNull()
    expect(aliasIn(';', ';')).toBeNull()
    expect(aliasIn('@dv', ';')).toBeNull()
    expect(aliasIn('', ';')).toBeNull()
  })
})

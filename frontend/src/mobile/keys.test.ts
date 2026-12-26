import { describe, expect, it } from 'vitest'

import { ctrlKeyOf, EXTRA_KEYS } from './keys'

describe('the Terminal extra keys', () => {
  it('has the keys a phone keyboard lacks, Ctrl among them', () => {
    expect(EXTRA_KEYS.map((k) => k.label)).toEqual([
      'esc',
      'ctrl',
      'tab',
      '|',
      '~',
      '/',
      '-',
      '←',
      '↑',
      '↓',
      '→',
    ])
  })

  it('makes Ctrl with a letter the keyCode xterm.js reads', () => {
    expect(ctrlKeyOf('c')).toEqual({ key: 'c', keyCode: 67 })
    expect(ctrlKeyOf('C')).toEqual({ key: 'c', keyCode: 67 })
    expect(ctrlKeyOf('d')).toEqual({ key: 'd', keyCode: 68 })
    expect(ctrlKeyOf('[')).toEqual({ key: '[', keyCode: 219 })
  })

  it('leaves Ctrl alone with what it does nothing to', () => {
    expect(ctrlKeyOf('1')).toBeNull()
    expect(ctrlKeyOf('')).toBeNull()
    expect(ctrlKeyOf('ab')).toBeNull()
  })
})

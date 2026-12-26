import { describe, expect, it } from 'vitest'

import { ctrlKeyOf, EXTRA_KEYS, nextFontSize, parseKeys, tapModifier } from './keys'

describe('the Terminal extra keys', () => {
  it('has the keys a phone keyboard lacks, Ctrl and Alt among them', () => {
    expect(EXTRA_KEYS.map((k) => k.label)).toEqual([
      'esc',
      'ctrl',
      'alt',
      'tab',
      '|',
      '~',
      '/',
      '-',
      '←',
      '↑',
      '↓',
      '→',
      'paste',
    ])
  })

  it('names paste and the font size keys', () => {
    expect(parseKeys('paste a+ A-').map((k) => (k.kind === 'action' ? k.action : k.kind))).toEqual([
      'paste',
      'bigger',
      'smaller',
    ])
    expect(nextFontSize(12.5, 'bigger')).toBe(13.5)
    expect(nextFontSize(12.5, 'smaller')).toBe(11.5)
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

describe('parseKeys', () => {
  it('reads named keys, aliases and text, in the order written', () => {
    const keys = parseKeys('ctrl  left pgup git $ CTRL')
    expect(keys.map((k) => k.kind + ':' + k.label)).toEqual([
      'mod:ctrl',
      'key:←',
      'key:pgup',
      'text:git',
      'text:$',
    ])
  })

  it('falls back to the default row when nothing is written', () => {
    expect(parseKeys('   ').map((k) => k.label)).toEqual(EXTRA_KEYS.map((k) => k.label))
  })
})

describe('tapModifier', () => {
  it('turns on for one key, locks on a double tap, and turns off', () => {
    expect(tapModifier('off', false)).toBe('once')
    expect(tapModifier('once', true)).toBe('locked')
    expect(tapModifier('once', false)).toBe('off')
    expect(tapModifier('locked', false)).toBe('off')
    expect(tapModifier('locked', true)).toBe('off')
  })
})

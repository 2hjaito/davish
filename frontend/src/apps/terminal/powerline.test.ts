import { describe, expect, it } from 'vitest'

import { separatorMask, splitSeparators } from './powerline'

describe('splitSeparators', () => {
  it('leaves text without a separator alone', () => {
    expect(splitSeparators(' rst@ai2 ')).toBeNull()
    expect(splitSeparators('')).toBeNull()
  })

  it('cuts each separator out of the text around it', () => {
    expect(splitSeparators('')).toEqual([''])
    expect(splitSeparators(' a  b')).toEqual([' a ', '', ' b'])
    expect(splitSeparators('')).toEqual(['', ''])
  })

  it('keeps thin separators and icons in the text, drawn by the font', () => {
    expect(splitSeparators('  main ')).toBeNull()
  })
})

describe('separatorMask', () => {
  it('has a shape for every filled separator', () => {
    for (const c of [0xe0b0, 0xe0b2, 0xe0b4, 0xe0b6, 0xe0b8, 0xe0ba, 0xe0bc, 0xe0be]) {
      expect(separatorMask(String.fromCodePoint(c))).toMatch(/^url\("data:image\/svg\+xml,.+"\)$/)
    }
  })

  it('has none for other characters', () => {
    expect(separatorMask('')).toBeUndefined()
    expect(separatorMask('a')).toBeUndefined()
  })
})

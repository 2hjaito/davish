import { describe, expect, it } from 'vitest'

import { MONOGRAM_COLORS, monogram, monogramColor } from './monogram'

describe('monogram', () => {
  it.each([
    ['shop-web', 'SW'],
    ['tsc', 'TS'],
    ['dangth vps', 'DV'],
    ['web-01', 'W0'],
    ['db.prod.example', 'DP'],
    ['x', 'X'],
    ['máy chủ', 'MC'],
    ['东京 服务器', '东服'],
    ['  --  ', ''],
    ['', ''],
    ['(lab)', 'LA'],
  ])('%s → %s', (name, want) => {
    expect(monogram(name)).toBe(want)
  })
})

describe('monogramColor', () => {
  it('is stable for a key and one of the palette', () => {
    const c = monogramColor('server-1')
    expect(monogramColor('server-1')).toBe(c)
    expect(MONOGRAM_COLORS).toContain(c)
  })

  it('spreads keys over the palette', () => {
    const seen = new Set(Array.from({ length: 64 }, (_, i) => monogramColor(`s${i}`)))
    expect(seen.size).toBeGreaterThan(4)
  })
})

import { describe, expect, it } from 'vitest'

import { brailleMask, dots, evenWidth, patternOf, quadHeight, type Dot } from './braille'

// Full braille cell ⣿: all eight dots.
const FULL = 0xff

describe('evenWidth', () => {
  it('rounds 12.5px JetBrains Mono (7.5px) up to a whole even cell at 100%', () => {
    expect(evenWidth(7.5, 1)).toBe(8)
    expect(evenWidth(7.5, 2)).toBe(8)
    expect(evenWidth(9, 1)).toBe(10)
  })

  it('leaves an even width alone', () => {
    expect(evenWidth(6, 1)).toBe(6)
    expect(evenWidth(8, 1)).toBe(8)
  })

  it('ignores junk', () => {
    expect(evenWidth(0, 1)).toBe(0)
    expect(evenWidth(7.5, 0)).toBe(7.5)
  })
})

describe('quadHeight', () => {
  it('brings the cell to a multiple of four dot rows', () => {
    // 1.17em at 13px is 15.21px: xterm ceils it to 16, floor(16 * 1.35) = 21.
    expect(quadHeight(15.21, 1, 1.35)).toBe(15)
    expect(Math.floor(15 * 1.35)).toBe(20)
    expect(quadHeight(15.21, 2, 1.35)).toBe(15)
  })

  it('gives a cell of at least three pixels a row for every font size', () => {
    const lineHeight = 1.35
    for (let size = 10; size <= 20; size += 0.5) {
      const width = evenWidth(0.6 * size, 1)
      const height = quadHeight(1.17 * size, 1, lineHeight)
      const cellHeight = Math.floor(Math.ceil(height) * lineHeight)
      expect(cellHeight % 4, `${size}px: cell ${cellHeight}`).toBe(0)
      expect(
        Math.abs(cellHeight - Math.floor(Math.ceil(1.17 * size) * lineHeight)),
      ).toBeLessThanOrEqual(3)
      const all = dots(FULL, width, cellHeight)
      const sizes = new Set(all.map((d) => `${d.w}x${d.h}`))
      expect(sizes.size, `${size}px: dots ${[...sizes]}`).toBe(1)
      const [dot] = all as [Dot, ...Dot[]]
      expect(dot.w).toBeGreaterThanOrEqual(2)
      expect(dot.h).toBeGreaterThanOrEqual(2)
      const xs = [...new Set(all.map((d) => d.x))].sort((a, b) => a - b)
      const ys = [...new Set(all.map((d) => d.y))].sort((a, b) => a - b)
      for (let i = 1; i < xs.length; i++)
        expect(xs[i]! - (xs[i - 1]! + dot.w)).toBeGreaterThanOrEqual(1)
      for (let i = 1; i < ys.length; i++)
        expect(ys[i]! - (ys[i - 1]! + dot.h)).toBeGreaterThanOrEqual(1)
    }
  })

  it('rounds any measured character height onto the dot grid', () => {
    const lineHeight = 1.35
    for (let height = 10; height <= 30; height += 0.25) {
      const adjusted = quadHeight(height, 1, lineHeight)
      const cell = Math.floor(Math.ceil(adjusted) * lineHeight)
      expect(cell % 4, `${height}px: cell ${cell}`).toBe(0)
      const measured = Math.floor(Math.ceil(height) * lineHeight)
      expect(Math.abs(cell - measured), `${height}px: ${measured} -> ${cell}`).toBeLessThanOrEqual(
        2,
      )
    }
  })

  it('ignores junk', () => {
    expect(quadHeight(0, 1, 1.35)).toBe(0)
    expect(quadHeight(15, 0, 1.35)).toBe(15)
    expect(quadHeight(15, 1, 0)).toBe(15)
  })
})

describe('patternOf', () => {
  it('reads the dot bits of a braille character', () => {
    expect(patternOf('⠀')).toBe(0)
    expect(patternOf('⣿')).toBe(0xff)
    expect(patternOf('⡇')).toBe(0x47)
  })

  it('is null for anything but one braille character', () => {
    expect(patternOf('a')).toBeNull()
    expect(patternOf('⣿⣿')).toBeNull()
    expect(patternOf('')).toBeNull()
  })
})

describe('dots', () => {
  it('fills an 8x20 cell with eight 2x3 dots, two pixels apart', () => {
    const all = dots(FULL, 8, 20)
    expect(all).toHaveLength(8)
    for (const dot of all) {
      expect([dot.w, dot.h]).toEqual([2, 3])
    }
    expect([...new Set(all.map((d) => d.x))]).toEqual([1, 5])
    expect([...new Set(all.map((d) => d.y))]).toEqual([1, 6, 11, 16])
  })

  it('puts each bit in its own dot of the braille grid', () => {
    expect(dots(1, 8, 20)).toEqual([{ x: 1, y: 1, w: 2, h: 3 }])
    expect(dots(0x80, 8, 20)).toEqual([{ x: 5, y: 16, w: 2, h: 3 }])
    expect(dots(0x47, 8, 20).map((d) => [d.x, d.y])).toEqual([
      [1, 1],
      [1, 6],
      [1, 11],
      [1, 16],
    ])
  })

  it('draws nothing for a blank braille cell', () => {
    expect(dots(0, 8, 20)).toEqual([])
  })

  it('falls back to a one pixel gap where a two pixel gap leaves a dot under two pixels', () => {
    // 6x16: columns of 3 (dot 2, gap 1), rows of 4 (dot 2, gap 2).
    const all = dots(FULL, 6, 16)
    for (const dot of all) {
      expect([dot.w, dot.h]).toEqual([2, 2])
    }
    expect([...new Set(all.map((d) => d.x))]).toEqual([0, 3])
    expect([...new Set(all.map((d) => d.y))]).toEqual([1, 5, 9, 13])
  })

  it('keeps every dot the same size where the cell does not divide evenly', () => {
    const sizes = new Set(dots(FULL, 7, 21).map((d) => `${d.w}x${d.h}`))
    expect([...sizes]).toEqual(['2x3'])
  })

  it('never draws a dot smaller than two pixels on either side', () => {
    for (let width = 4; width <= 24; width++) {
      for (let height = 8; height <= 64; height++) {
        const all = dots(FULL, width, height)
        expect(new Set(all.map((d) => `${d.w}x${d.h}`)).size).toBe(1)
        for (const dot of all) {
          expect(dot.w).toBeGreaterThanOrEqual(2)
          expect(dot.h).toBeGreaterThanOrEqual(2)
          expect(dot.x).toBeGreaterThanOrEqual(0)
          expect(dot.y).toBeGreaterThanOrEqual(0)
          expect(dot.x + dot.w).toBeLessThanOrEqual(width)
          expect(dot.y + dot.h).toBeLessThanOrEqual(height)
        }
      }
    }
  })
})

describe('brailleMask', () => {
  it('returns a cached SVG mask with one rectangle per dot', () => {
    const mask = brailleMask(0xff, 8, 20)
    expect(mask).toMatch(/^url\("data:image\/svg\+xml,.+"\)$/)
    expect(brailleMask(0xff, 8, 20)).toBe(mask)
    expect(decodeURIComponent(mask).match(/<rect /g)).toHaveLength(8)
  })
})

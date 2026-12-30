// Half-row heights (#677): a widget nudged to two and a half rows is drawn two
// and a half rows tall, keeps three whole rows clear, and a file written by a
// Davish that never heard of heights still shows every widget.
import { describe, expect, it } from 'vitest'
import { CELL_H } from '../shell/iconGrid'
import {
  footprint,
  footprintAt,
  reservedCells,
  footprintBox,
  halfRowsOf,
  HALF_ROWS,
  layoutWidgets,
  MAX_HALF_ROWS,
  MIN_HALF_ROWS,
  sanitizeWidgets,
  type WidgetItem,
} from './layout'

const grid = { cols: 10, rows: 8 }
const area = { x: 0, y: 0, w: 1000, h: 800 }
const item = (over: Partial<WidgetItem> = {}): WidgetItem => ({
  id: 'w1',
  kind: 'disk',
  size: 'M',
  col: 0,
  row: 0,
  ...over,
})

describe('half rows', () => {
  it('keeps the presets at their old heights', () => {
    expect(HALF_ROWS).toEqual({ S: 2, M: 4, L: 6 })
    for (const [size, half] of Object.entries(HALF_ROWS) as ['S' | 'M' | 'L', number][]) {
      expect(halfRowsOf(size)).toBe(half)
      expect(footprintAt(0, 0, size, grid).rows).toBe(half)
    }
  })

  it('clamps a height to what a widget may be', () => {
    expect(halfRowsOf('M', 0)).toBe(MIN_HALF_ROWS)
    expect(halfRowsOf('M', 99)).toBe(MAX_HALF_ROWS)
    expect(halfRowsOf('M', 5.4)).toBe(5)
  })

  it('draws the height chosen and keeps whole rows clear for it', () => {
    const f = footprint(item({ halfRows: 5 }), grid)
    expect(f.rows).toBe(5) // five half rows, drawn as exactly that
    const box = footprintBox(f, area)
    expect(box.h).toBeCloseTo((5 * CELL_H) / 2 - 8)
    // For the icons, two and a half rows still keep their third row clear.
    expect(reservedCells([item({ halfRows: 5 })], grid)).toContainEqual({ col: 8, row: 2 })
  })

  it('lays out a nudged widget against the half rows it really covers', () => {
    // Five half rows from the top: the next widget starts at the fifth, not a
    // whole row down, which used to leave a dead band between them.
    const placed = layoutWidgets([item({ halfRows: 5 }), item({ id: 'w2', row: 2 })], grid)
    expect(placed[0]?.at?.rows).toBe(5)
    expect(placed[1]?.at?.row).toBe(5)
  })
})

describe('saving heights', () => {
  it('keeps a nudged height beside the size, so an older Davish still shows it', () => {
    const kept = sanitizeWidgets({
      srv: [{ id: 'a', kind: 'disk', size: 'M', col: 0, row: 0, halfRows: 5 }],
    })
    expect(kept.srv?.[0]).toEqual({ id: 'a', kind: 'disk', size: 'M', col: 0, row: 0, halfRows: 5 })
  })

  it('drops a height it cannot use and keeps the size', () => {
    for (const bad of [1, 13, 'x', null]) {
      const kept = sanitizeWidgets({
        srv: [{ id: 'a', kind: 'disk', size: 'L', col: 0, row: 0, halfRows: bad }],
      })
      expect(kept.srv?.[0]).toEqual({ id: 'a', kind: 'disk', size: 'L', col: 0, row: 0 })
    }
  })

  it('leaves a height equal to the size’s own out of the file', () => {
    const kept = sanitizeWidgets({
      srv: [{ id: 'a', kind: 'disk', size: 'M', col: 0, row: 0, halfRows: 4 }],
    })
    expect(kept.srv?.[0]?.halfRows).toBeUndefined()
  })

  it('accepts a file with no heights at all', () => {
    const kept = sanitizeWidgets({ srv: [{ id: 'a', kind: 'disk', size: 'L', col: 0, row: 0 }] })
    expect(footprint(kept.srv![0]!, grid).rows).toBe(6)
  })
})

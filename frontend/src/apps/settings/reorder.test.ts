import { describe, expect, it } from 'vitest'

import { readingSlots, readingTarget } from './reorder'

describe('menu bar drag with wrapped mascot pickers', () => {
  // The list starts above the visible pane after scrolling.
  let top = -300
  const rows = [82, 83, 83, 83, 83, 83, 83, 83, 48].map((height) => {
    const row = { top, bottom: top + height }
    top += height
    return row
  })

  it.each([
    [8, 6, -166], // Uptime to GPU
    [6, 8, 131], // GPU to Uptime
    [0, 8, 629],
    [8, 0, -663],
    [3, 7, 332],
    [1, 0, -82],
    [7, 8, 48],
    [4, 4, 0],
  ])('moves row %i to row %i and settles by %i pixels', (from, to, offset) => {
    const slots = readingSlots(rows, from)
    const center = (i: number) => (rows[i]!.top + rows[i]!.bottom) / 2
    expect(readingTarget(slots, center(to) - center(from))).toBe(to)
    expect(slots[to]?.offset).toBe(offset)
  })

  it('keeps the target in the list beyond either edge', () => {
    const slots = readingSlots(rows, 4)
    expect(readingTarget(slots, -1000)).toBe(0)
    expect(readingTarget(slots, 1000)).toBe(rows.length - 1)
  })
})

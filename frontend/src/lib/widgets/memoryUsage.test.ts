import { describe, expect, it } from 'vitest'

import { DANGER_PCT, memLevel, type MemSplit, splitMemory } from './memoryUsage'

const GB = 1024 ** 3

const tick = (used: number, total: number, cache: number, swapUsed = 0, swapTotal = 2) => ({
  memUsed: used * GB,
  memTotal: total * GB,
  memCache: cache * GB,
  swapUsed: swapUsed * GB,
  swapTotal: swapTotal * GB,
})

/** The split of a reading that has a total. */
function split(...args: Parameters<typeof tick>): MemSplit {
  const s = splitMemory(tick(...args))
  if (!s) throw new Error('no split')
  return s
}

describe('memLevel', () => {
  it('is amber from the alert threshold and red from 95', () => {
    expect(memLevel(89.9, 90)).toBe('')
    expect(memLevel(90, 90)).toBe('warn')
    expect(memLevel(94.9, 90)).toBe('warn')
    expect(memLevel(DANGER_PCT, 90)).toBe('danger')
  })

  it('follows a lower threshold for amber, red still from 95', () => {
    expect(memLevel(70, 70)).toBe('warn')
    expect(memLevel(95, 70)).toBe('danger')
  })

  it('turns red at a threshold above 95, with no amber band', () => {
    expect(memLevel(96, 97)).toBe('')
    expect(memLevel(97, 97)).toBe('danger')
  })

  it('has no level for a reading that is not a number', () => {
    expect(memLevel(Number.NaN, 90)).toBe('')
  })
})

describe('splitMemory', () => {
  it('splits like Monitor: cache is what is left after used, free the rest', () => {
    const s = split(6, 16, 7)
    expect(s.used).toBe(6 * GB)
    expect(s.cache).toBe(7 * GB)
    expect(s.free).toBe(3 * GB)
    expect(s.pct).toBeCloseTo(37.5)
    expect(s.used + s.cache + s.free).toBe(s.total)
  })

  it('cuts cache to what used leaves, so free is never negative', () => {
    const s = split(14, 16, 6)
    expect(s.cache).toBe(2 * GB)
    expect(s.free).toBe(0)
  })

  it('holds a used reading above total at 100 %', () => {
    const s = split(17, 16, 1)
    expect(s.pct).toBe(100)
    expect(s.cache).toBe(0)
    expect(s.free).toBe(0)
  })

  it('is null when total is not known yet', () => {
    expect(splitMemory(tick(0, 0, 0))).toBeNull()
  })

  it('says whether the server has swap', () => {
    expect(split(6, 16, 7, 0.3, 2).hasSwap).toBe(true)
    expect(split(6, 16, 7, 0, 0).hasSwap).toBe(false)
  })
})

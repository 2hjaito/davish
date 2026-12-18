import { describe, expect, it } from 'vitest'

import { stepIndex, switchOrder } from './switchOrder'

const w = (id: string, z: number, minimized = false, serverID = 's1') => ({
  id,
  serverID,
  z,
  minimized,
})

describe('switchOrder', () => {
  it('lists the focused window first, then the rest front to back', () => {
    const order = switchOrder([w('a', 1), w('b', 3), w('c', 2)], 's1')
    expect(order.map((x) => x.id)).toEqual(['b', 'c', 'a'])
  })

  it('puts the focused window before a minimized one stacked above it', () => {
    const order = switchOrder([w('a', 1), w('b', 3, true), w('c', 2)], 's1')
    expect(order.map((x) => x.id)).toEqual(['c', 'b', 'a'])
  })

  it('keeps only the windows of the server', () => {
    const order = switchOrder([w('a', 1), w('b', 5, false, 's2'), w('c', 2)], 's1')
    expect(order.map((x) => x.id)).toEqual(['c', 'a'])
  })

  it('lists minimized windows when nothing is focused', () => {
    const order = switchOrder([w('a', 1, true), w('b', 2, true)], 's1')
    expect(order.map((x) => x.id)).toEqual(['b', 'a'])
  })
})

describe('stepIndex', () => {
  it('goes round at both ends', () => {
    expect(stepIndex(2, 1, 3)).toBe(0)
    expect(stepIndex(0, -1, 3)).toBe(2)
    expect(stepIndex(1, 1, 3)).toBe(2)
  })

  it('stays at 0 with nothing to step through', () => {
    expect(stepIndex(0, 1, 0)).toBe(0)
  })
})

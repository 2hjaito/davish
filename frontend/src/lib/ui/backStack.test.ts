import { describe, expect, it, vi } from 'vitest'

import { claimBack, takeBack } from './backStack'

// Only the two things takeBack asks of an element.
const el = (connected = true, visible = true) =>
  ({ isConnected: connected, checkVisibility: () => visible }) as unknown as Element

describe('backStack', () => {
  it('serves the newest claim first, then the older one', () => {
    const order: string[] = []
    const a = claimBack(el(), () => order.push('a'))
    const b = claimBack(el(), () => order.push('b'))
    expect(takeBack()).toBe(true)
    b()
    expect(takeBack()).toBe(true)
    a()
    expect(takeBack()).toBe(false)
    expect(order).toEqual(['b', 'a'])
  })

  it('skips a claim whose element is hidden or gone', () => {
    const close = vi.fn()
    const behind = vi.fn()
    const offs = [
      claimBack(el(), close),
      claimBack(el(true, false), behind),
      claimBack(el(false), behind),
    ]
    expect(takeBack()).toBe(true)
    expect(behind).not.toHaveBeenCalled()
    expect(close).toHaveBeenCalledOnce()
    for (const off of offs) off()
    expect(takeBack()).toBe(false)
  })
})

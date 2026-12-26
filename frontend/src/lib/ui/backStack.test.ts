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

  it('serves only a modal dialog when asked for one', () => {
    const detail = vi.fn()
    const dialog = vi.fn()
    const offDetail = claimBack(el(), detail)
    expect(takeBack(true)).toBe(false)
    const offDialog = claimBack(el(), dialog, true)
    expect(takeBack(true)).toBe(true)
    expect(dialog).toHaveBeenCalledOnce()
    expect(detail).not.toHaveBeenCalled()
    offDialog()
    offDetail()
  })

  it('works where checkVisibility is missing (Safari before iOS 17.4)', () => {
    const styles = new Map<object, { display: string; visibility: string }>()
    vi.stubGlobal(
      'getComputedStyle',
      (e: object) => styles.get(e) ?? { display: 'block', visibility: 'visible' },
    )
    const parent = { parentElement: null }
    const hidden = { isConnected: true, parentElement: parent } as unknown as Element
    styles.set(parent, { display: 'none', visibility: 'visible' })
    const visible = { isConnected: true, parentElement: null } as unknown as Element
    const a = vi.fn()
    const b = vi.fn()
    const offA = claimBack(visible, a)
    const offB = claimBack(hidden, b)
    expect(takeBack()).toBe(true)
    expect(a).toHaveBeenCalledOnce()
    expect(b).not.toHaveBeenCalled()
    offA()
    offB()
    vi.unstubAllGlobals()
  })
})

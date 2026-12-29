import { describe, expect, it } from 'vitest'
import { axisLock } from './axisLock'

// The tests run without a DOM: an event target with the two scroll offsets.
function box() {
  return Object.assign(new EventTarget(), { scrollLeft: 0, scrollTop: 0 }) as unknown as HTMLElement
}

function touch(node: HTMLElement, type: string, x: number, y: number) {
  const e = new Event(type)
  Object.defineProperty(e, 'touches', { value: [{ clientX: x, clientY: y }] })
  node.dispatchEvent(e)
}

describe('axisLock', () => {
  it('keeps a vertical swipe from moving the box sideways', () => {
    const node = box()
    const lock = axisLock(node)
    touch(node, 'touchstart', 100, 100)
    touch(node, 'touchmove', 103, 140)
    node.scrollLeft = 30
    node.scrollTop = 40
    node.dispatchEvent(new Event('scroll'))
    expect(node.scrollLeft).toBe(0)
    expect(node.scrollTop).toBe(40)
    lock.destroy()
  })

  it('keeps a sideways swipe from moving the box down', () => {
    const node = box()
    const lock = axisLock(node)
    touch(node, 'touchstart', 100, 100)
    touch(node, 'touchmove', 160, 104)
    node.scrollTop = 50
    node.scrollLeft = 60
    node.dispatchEvent(new Event('scroll'))
    expect(node.scrollTop).toBe(0)
    expect(node.scrollLeft).toBe(60)
    lock.destroy()
  })

  it('leaves the box alone before the swipe has a direction', () => {
    const node = box()
    const lock = axisLock(node)
    touch(node, 'touchstart', 100, 100)
    touch(node, 'touchmove', 102, 101)
    node.scrollTop = 5
    node.scrollLeft = 5
    node.dispatchEvent(new Event('scroll'))
    expect(node.scrollTop).toBe(5)
    expect(node.scrollLeft).toBe(5)
    lock.destroy()
  })
})

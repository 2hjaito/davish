import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { WindowSwitcher } from './switcher.svelte'
import { WindowManager } from './windowManager.svelte'

const opts = { title: 'x', size: { w: 400, h: 300 } }

function setup() {
  const manager = new WindowManager()
  const a = manager.open('terminal', 's1', opts)
  const b = manager.open('files', 's1', opts)
  const c = manager.open('docker', 's1', opts)
  return {
    manager,
    a,
    b,
    c,
    sw: new WindowSwitcher(
      manager,
      () => 's1',
      () => held,
      target,
    ),
  }
}

// Tests run without a DOM: a plain target and events carrying the key fields.
let target = new EventTarget()
const key = (type: string, init: { key: string; ctrlKey?: boolean }) =>
  target.dispatchEvent(
    Object.assign(new Event(type), { ctrlKey: false, metaKey: false, altKey: false, ...init }),
  )

/** Ctrl+Tab (Shift for back) as the dispatcher runs it: keydown, then the step. */
let held = false
const press = (sw: { step(s: 1 | -1): void }, step: 1 | -1 = 1) => {
  held = true
  sw.step(step)
}

describe('WindowSwitcher', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    target = new EventTarget()
    held = false
  })
  afterEach(() => vi.useRealTimers())

  it('switches to the previous window on a quick press', () => {
    const { manager, b, sw } = setup()
    press(sw)
    key('keyup', { key: 'Control' })
    expect(manager.focused('s1')?.id).toBe(b.id)
    expect(sw.active).toBe(false)
  })

  it('shows the panel only while the key is held', () => {
    const { sw } = setup()
    press(sw)
    expect(sw.shown).toBe(false)
    vi.advanceTimersByTime(200)
    expect(sw.shown).toBe(true)
    sw.cancel()
    expect(sw.shown).toBe(false)
  })

  it('steps on while the modifier is held, and back with Shift', () => {
    const { manager, a, sw } = setup()
    press(sw)
    key('keyup', { key: 'Tab', ctrlKey: true })
    press(sw)
    expect(sw.active).toBe(true)
    key('keyup', { key: 'Control' })
    expect(manager.focused('s1')?.id).toBe(a.id)
  })

  it('goes to the oldest window first when stepping back', () => {
    const { manager, a, sw } = setup()
    press(sw, -1)
    key('keyup', { key: 'Control' })
    expect(manager.focused('s1')?.id).toBe(a.id)
  })

  it('leaves the windows alone on Escape', () => {
    const { manager, c, sw } = setup()
    press(sw)
    key('keydown', { key: 'Escape', ctrlKey: true })
    key('keyup', { key: 'Control' })
    expect(manager.focused('s1')?.id).toBe(c.id)
    expect(sw.active).toBe(false)
  })

  it('brings back a minimized window', () => {
    const { manager, b, sw } = setup()
    manager.minimize(b.id)
    press(sw)
    sw.commit()
    expect(manager.focused('s1')?.id).toBe(b.id)
  })

  it('switches at once from the Window menu, with no key held', () => {
    const { manager, b, sw } = setup()
    sw.step(1)
    expect(sw.active).toBe(false)
    expect(manager.focused('s1')?.id).toBe(b.id)
  })

  it('restores the only window when it is minimized', () => {
    const manager = new WindowManager()
    const a = manager.open('terminal', 's1', opts)
    manager.minimize(a.id)
    const sw = new WindowSwitcher(
      manager,
      () => 's1',
      () => false,
    )
    press(sw)
    expect(sw.active).toBe(false)
    expect(manager.focused('s1')?.id).toBe(a.id)
  })
})

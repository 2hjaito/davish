import { beforeEach, describe, expect, it, vi } from 'vitest'

import { DEFAULT_PINS } from '../shell/dockItems'

const memory = new Map<string, string>()
vi.stubGlobal('localStorage', {
  getItem: (key: string) => memory.get(key) ?? null,
  setItem: (key: string, value: string) => memory.set(key, value),
})

const defaults = () => DEFAULT_PINS.map((id) => ({ id }))
const saved = () => JSON.parse(memory.get('davish:dock:pins') ?? 'null') as unknown

let dockPins: typeof import('./dock.svelte').dockPins

// Each test loads the store afresh, from what localStorage holds then.
async function fresh() {
  vi.resetModules()
  dockPins = (await import('./dock.svelte')).dockPins
}

beforeEach(async () => {
  memory.clear()
  await fresh()
})

describe('dockPins', () => {
  it('starts with the default pins on a first run', () => {
    expect(dockPins.pins).toEqual(defaults())
  })

  it('carries the old list over as pins on all servers and leaves the old key alone', async () => {
    memory.set('davish:dock:pinned', JSON.stringify(['files', 'terminal']))
    await fresh()
    expect(dockPins.pins).toEqual([{ id: 'files' }, { id: 'terminal' }])
    expect(memory.get('davish:dock:pinned')).toBe(JSON.stringify(['files', 'terminal']))
  })

  it('keeps an emptied Dock empty after a restart', async () => {
    memory.set('davish:dock:pinned', JSON.stringify(['files']))
    await fresh()
    dockPins.apply('unpinAll', 'files', 'srv-1')
    await fresh()
    expect(dockPins.pins).toEqual([])
  })

  it('saves every choice under dock:pins', () => {
    dockPins.apply('pinOnlyHere', 'git', 'srv-1')
    expect(saved()).toEqual({ pins: [...defaults(), { id: 'git', only: ['srv-1'] }] })
  })

  it('forgets a deleted server', () => {
    dockPins.apply('pinOnlyHere', 'git', 'srv-1')
    dockPins.apply('unpinHere', 'terminal', 'srv-1')
    dockPins.forgetServer('srv-1')
    expect(dockPins.hasOwn('srv-1')).toBe(false)
    expect(saved()).toEqual({ pins: defaults() })
  })

  it('resets one server or all of them', () => {
    dockPins.apply('pinOnlyHere', 'git', 'srv-1')
    dockPins.apply('pinAll', 'cron', 'srv-1')
    dockPins.resetOn('srv-1')
    expect(dockPins.idsOn('srv-1')).not.toContain('git')
    expect(dockPins.idsOn('srv-2')).toContain('cron')
    dockPins.resetAll()
    expect(dockPins.isDefault).toBe(true)
  })

  it('moves a pin and keeps the order for every server', () => {
    dockPins.move(DEFAULT_PINS[2]!, DEFAULT_PINS[0]!)
    expect(dockPins.idsOn('srv-1').slice(0, 2)).toEqual([DEFAULT_PINS[2], DEFAULT_PINS[0]])
    expect((saved() as { pins: { id: string }[] }).pins[0]).toEqual({ id: DEFAULT_PINS[2] })
  })
})

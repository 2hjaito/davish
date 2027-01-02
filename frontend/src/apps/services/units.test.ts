import { describe, expect, it } from 'vitest'

import type { Unit } from '../../lib/api/services'
import { canDo, counts, health, shortName, stateText, visible } from './units'

const unit = (name: string, active: string, description = ''): Unit => ({
  name,
  load: 'loaded',
  active,
  sub: '',
  description,
})

const units = [
  unit('nginx.service', 'active', 'A high performance web server'),
  unit('cron.service', 'active', 'Regular background program processing daemon'),
  unit('app.service', 'failed', 'My app'),
  unit('apt-daily.service', 'inactive', 'Daily apt download activities'),
  unit('slow.service', 'activating'),
]

describe('health', () => {
  it.each([
    ['active', 'ok'],
    ['reloading', 'ok'],
    ['activating', 'busy'],
    ['deactivating', 'busy'],
    ['failed', 'failed'],
    ['inactive', 'off'],
    ['maintenance', 'off'],
  ])('%s is %s', (active, want) => expect(health(active)).toBe(want))

  it('separates a live process from a oneshot that has finished', () => {
    expect(health('active', 'running')).toBe('ok')
    expect(health('active', 'exited')).toBe('done')
  })

  it('keeps a finished oneshot in the active filter, not in stopped', () => {
    const exited = { ...unit('apt-daily.service', 'active'), sub: 'exited' }
    expect(counts([exited])).toEqual({ all: 1, running: 1, failed: 0, stopped: 0 })
    expect(canDo('active', 'stop')).toBe(true)
  })
})

describe('stateText', () => {
  const states = {
    active: 'Работает',
    inactive: 'Остановлено',
    failed: 'Сбой',
    exited: 'Завершено',
  }

  it('names a finished oneshot by its sub-state', () => {
    const u = { ...unit('apt-daily.service', 'active'), sub: 'exited' }
    expect(stateText(u, states)).toBe('Завершено')
  })

  it('names a live unit by its state', () => {
    const u = { ...unit('nginx.service', 'active'), sub: 'running' }
    expect(stateText(u, states)).toBe('Работает')
  })

  it('names a unit in any other sub-state by its state, and keeps its dot', () => {
    const u = { ...unit('odd.service', 'active'), sub: 'waiting' }
    expect(health(u.active, u.sub)).toBe('ok')
    expect(stateText(u, states)).toBe('Работает')
  })
})

describe('filters', () => {
  it('counts each filter', () => {
    expect(counts(units)).toEqual({ all: 5, running: 3, failed: 1, stopped: 1 })
  })

  it('searches name and description in a filter', () => {
    expect(visible(units, 'all', 'WEB').map((u) => u.name)).toEqual(['nginx.service'])
    expect(visible(units, 'running', 'apt')).toEqual([])
    expect(visible(units, 'stopped', ' apt ').map((u) => u.name)).toEqual(['apt-daily.service'])
    expect(visible(units, 'failed', '')).toHaveLength(1)
  })
})

describe('canDo', () => {
  it('starts only what is not running', () => {
    expect(canDo('inactive', 'start')).toBe(true)
    expect(canDo('failed', 'start')).toBe(true)
    expect(canDo('active', 'start')).toBe(false)
  })

  it('stops only what runs, restarts anything', () => {
    expect(canDo('active', 'stop')).toBe(true)
    expect(canDo('inactive', 'stop')).toBe(false)
    expect(canDo('failed', 'restart')).toBe(true)
  })
})

it('drops the .service suffix', () => {
  expect(shortName('nginx.service')).toBe('nginx')
  expect(shortName('getty@tty1.service')).toBe('getty@tty1')
  expect(shortName('odd')).toBe('odd')
})

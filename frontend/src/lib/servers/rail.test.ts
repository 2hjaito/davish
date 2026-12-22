import { describe, expect, test } from 'vitest'

import { activeRow, railDot, railItems, type RailServer } from './rail'

const server = (id: string, name: string, more: Partial<RailServer> = {}): RailServer => ({
  id,
  name,
  host: `${id}.example.com`,
  user: 'root',
  state: 'disconnected',
  ...more,
})

describe('railItems', () => {
  test('the menu order: folders first, then the rest', () => {
    const list = [
      server('a', 'gateway'),
      server('b', 'build', { group: 'work' }),
      server('c', 'lab', { group: 'work' }),
      server('d', 'spare'),
    ]
    expect(railItems(list).map((r) => r.name)).toEqual(['build', 'lab', 'gateway', 'spare'])
  })

  test('numbers follow the order, and stop promising keys at nine', () => {
    const list = Array.from({ length: 12 }, (_, i) => server(`s${i}`, `server-${i}`))
    const rows = railItems(list)
    expect(rows.map((r) => r.index)).toEqual([1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12])
    expect(rows.filter((r) => r.numbered)).toHaveLength(9)
    expect(rows[8]?.numbered).toBe(true)
    expect(rows[9]?.numbered).toBe(false)
  })

  test('a state comes through, so the dot can be drawn', () => {
    const rows = railItems([server('a', 'gateway', { state: 'connected' })])
    expect(rows[0]?.state).toBe('connected')
  })

  test('no servers, no rows', () => {
    expect(railItems([])).toEqual([])
  })
})

describe('railDot', () => {
  const none = new Set<string>()

  test('a connected server is filled green', () => {
    expect(railDot({ id: 'a', state: 'connected' }, 'b', none)).toEqual({
      tone: 'ok',
      active: false,
      alert: false,
    })
  })

  test('a failure is red, a server never connected keeps a ring', () => {
    expect(railDot({ id: 'a', state: 'failed' }, 'b', none).tone).toBe('bad')
    expect(railDot({ id: 'a', state: 'disconnected' }, 'b', none).tone).toBe('idle')
    expect(railDot({ id: 'a', state: 'connecting' }, 'b', none).tone).toBe('busy')
    expect(railDot({ id: 'a', state: 'reconnecting' }, 'b', none).tone).toBe('busy')
  })

  test('the server in front gets the ring', () => {
    expect(railDot({ id: 'a', state: 'connected' }, 'a', none).active).toBe(true)
    expect(railDot({ id: 'b', state: 'connected' }, 'a', none).active).toBe(false)
  })

  test('an unread warning is a halo on that server only', () => {
    const alerts = new Set(['b'])
    expect(railDot({ id: 'b', state: 'connected' }, 'a', alerts).alert).toBe(true)
    expect(railDot({ id: 'a', state: 'connected' }, 'a', alerts).alert).toBe(false)
  })
})

describe('activeRow', () => {
  test('finds the server in front', () => {
    const rows = railItems([server('a', 'gateway'), server('b', 'build')])
    expect(activeRow(rows, 'b')?.name).toBe('build')
  })

  test('undefined when that server is gone', () => {
    const rows = railItems([server('a', 'gateway')])
    expect(activeRow(rows, 'zzz')).toBeUndefined()
  })
})

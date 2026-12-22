import { describe, expect, test } from 'vitest'

import { lastAppOf, rankServers } from './quickSwitch'

const servers = [
  { id: 'a', name: 'gateway', host: '192.168.188.2', tag: 'prod' },
  { id: 'b', name: 'build', host: 'gw.example.com', tag: 'staging' },
  { id: 'c', name: 'lab', host: '10.0.0.9', tag: 'lab' },
]

describe('rankServers', () => {
  test('no query keeps the menu order', () => {
    expect(rankServers(servers, '').map((s) => s.id)).toEqual(['a', 'b', 'c'])
    expect(rankServers(servers, '   ').map((s) => s.id)).toEqual(['a', 'b', 'c'])
  })

  test('a name match sorts first', () => {
    expect(rankServers(servers, 'gate').map((s) => s.id)).toEqual(['a'])
  })

  test('a host match is found too', () => {
    expect(rankServers(servers, '10.0.0').map((s) => s.id)).toEqual(['c'])
  })

  test('a tag match is found too', () => {
    expect(rankServers(servers, 'staging').map((s) => s.id)).toEqual(['b'])
  })

  test('the name weighs more than the tag', () => {
    const list = [
      { id: 'tagged', name: 'zzz', host: 'h1', tag: 'build' },
      { id: 'named', name: 'build-01', host: 'h2' },
    ]
    expect(rankServers(list, 'build').map((s) => s.id)).toEqual(['named', 'tagged'])
  })

  test('nothing matching gives an empty list', () => {
    expect(rankServers(servers, 'qqqq')).toEqual([])
  })

  test('equal matches keep the order they came in', () => {
    const list = [
      { id: 'one', name: 'web', host: 'h1' },
      { id: 'two', name: 'web', host: 'h2' },
    ]
    expect(rankServers(list, 'web').map((s) => s.id)).toEqual(['one', 'two'])
  })
})

describe('lastAppOf', () => {
  const w = (appId: string, minimized = false) => ({ appId, minimized })

  test('the front window of the layout, which is stored back to front', () => {
    expect(lastAppOf([w('terminal'), w('files'), w('monitor')])).toBe('monitor')
  })

  test('a minimized window was not what the user was looking at', () => {
    expect(lastAppOf([w('terminal'), w('files', true)])).toBe('terminal')
  })

  test('no window gives null', () => {
    expect(lastAppOf([])).toBeNull()
    expect(lastAppOf([w('terminal', true)])).toBeNull()
  })
})

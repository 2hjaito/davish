import { describe, expect, it } from 'vitest'

import { apps } from '../apps/registry'
import { appsFor, DOCK_APPS, gridIds, isSwipe, swipeTarget, widgetsFor } from './home'

const ids = (list: { id: string }[]) => list.map((a) => a.id)

describe('the phone home screen', () => {
  it('docks the four on-call apps of a Linux server, in order', () => {
    expect(ids(appsFor(apps, DOCK_APPS, 'linux', 'ssh'))).toEqual([
      'terminal',
      'services',
      'docker',
      'logs',
    ])
  })

  it('has every app that works on a phone, not the desktop-only ones', () => {
    const grid = ids(appsFor(apps, gridIds('ssh'), 'linux', 'ssh'))
    expect(grid).toEqual([
      'servers',
      'files',
      'snippets',
      'browser',
      'monitor',
      'disk',
      'cron',
      'ports',
      'security',
      'nginx',
      'database',
      'packages',
      'audit',
      'keys',
      'git',
      'deploy',
      'editor',
      'transfers',
      'ollama',
      'settings',
    ])
    for (const id of ['assistant', 'widgets', 'viewer']) expect(grid).not.toContain(id)
  })

  it('gives an SFTP-only server Files and nothing that needs a shell', () => {
    expect(ids(appsFor(apps, DOCK_APPS, 'linux', 'sftp'))).toEqual([])
    expect(ids(appsFor(apps, gridIds('sftp'), 'linux', 'sftp'))).toEqual(['files'])
    expect(widgetsFor('linux', 'sftp')).toEqual([])
  })

  it('shows the four widgets on a Linux server', () => {
    expect(widgetsFor('linux', 'ssh')).toEqual(['monitor', 'services', 'disk', 'docker'])
  })
})

describe('swipeTarget', () => {
  const order = ['a', 'b', 'c']
  it('goes to the next or previous server and stops at the ends', () => {
    expect(swipeTarget(order, 'b', 1)).toBe('c')
    expect(swipeTarget(order, 'b', -1)).toBe('a')
    expect(swipeTarget(order, 'c', 1)).toBeNull()
    expect(swipeTarget(order, 'a', -1)).toBeNull()
    expect(swipeTarget(order, 'x', 1)).toBeNull()
  })

  it('takes only a clear sideways move as a swipe', () => {
    expect(isSwipe(80, 10)).toBe(true)
    expect(isSwipe(-80, 30)).toBe(true)
    expect(isSwipe(40, 0)).toBe(false)
    expect(isSwipe(80, 50)).toBe(false)
  })
})

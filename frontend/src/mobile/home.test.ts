import { describe, expect, it } from 'vitest'

import { apps } from '../apps/registry'
import {
  appsFor,
  DOCK_APPS,
  gridIds,
  isSwipe,
  isSwipeUp,
  PHONE_APP_IDS,
  swipeTarget,
  widgetsFor,
} from './home'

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

  it('keeps the home screen to one page of apps', () => {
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
      'settings',
    ])
  })

  it('has every other phone app in the library, none of the desktop-only ones', () => {
    for (const id of ['git', 'deploy', 'editor', 'transfers', 'ollama'])
      expect(PHONE_APP_IDS).toContain(id)
    for (const id of ['assistant', 'widgets', 'viewer']) expect(PHONE_APP_IDS).not.toContain(id)
    expect(new Set(PHONE_APP_IDS).size).toBe(PHONE_APP_IDS.length)
  })

  it('opens the library on an upward swipe only', () => {
    expect(isSwipeUp(5, -120)).toBe(true)
    expect(isSwipeUp(0, 120)).toBe(false)
    expect(isSwipeUp(100, -80)).toBe(false)
    expect(isSwipeUp(0, -30)).toBe(false)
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

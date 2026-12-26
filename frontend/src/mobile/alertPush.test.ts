import { describe, expect, it } from 'vitest'

import type { Notification } from '../lib/stores/notifications.svelte'
import { toPush } from './alertPush'

const n = (level: Notification['level'], id = 'a'): Notification => ({
  id,
  level,
  title: 'Disk / on web-1 is 95% full',
  body: 'Free some space.',
  serverID: 's1',
  at: 0,
})

describe('toPush', () => {
  it('pushes warnings and errors in the background, once', () => {
    expect(toPush(n('warn'), true, false, new Set(), 'x')?.title).toBe(
      'Disk / on web-1 is 95% full',
    )
    expect(toPush(n('error'), true, false, new Set(['a']), 'x')).toBeNull()
    expect(toPush(n('info'), true, false, new Set(), 'x')).toBeNull()
    expect(toPush(n('error'), false, false, new Set(), 'x')).toBeNull()
  })

  it('names no server while the app lock is on', () => {
    const p = toPush(n('error'), true, true, new Set(), 'A server needs a look.')
    expect(p).toEqual({ tag: 1, title: 'Davish', body: 'A server needs a look.' })
  })

  it('gives the same id the same tag, so it replaces itself', () => {
    const a = toPush(n('warn', 'disk-s1'), true, false, new Set(), 'x')
    const b = toPush(n('error', 'disk-s1'), true, false, new Set(), 'x')
    expect(a?.tag).toBe(b?.tag)
  })
})

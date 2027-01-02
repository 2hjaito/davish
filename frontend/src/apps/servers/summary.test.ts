import { describe, expect, it, vi } from 'vitest'
import { describe as describeAlert } from '../../lib/stores/notifications.svelte'
import type { Notification } from '../../lib/stores/notifications.svelte'
import { alertRun, alertsFor, memPct } from './summary'

const n = (serverID: string, level: Notification['level'], at: number, title: string) =>
  ({ id: title, serverID, level, at, title, body: '' }) as Notification

describe('alertsFor', () => {
  const list = [
    n('a', 'warn', 2, 'disk full'),
    n('b', 'error', 3, 'nginx failed'),
    n('a', 'error', 1, 'api failed'),
    n('a', 'info', 5, 'updates'),
  ]
  it('counts one server, keeps the worst level and the newest alert', () => {
    const a = alertsFor(list, 'a')
    expect(a.count).toBe(3)
    expect(a.level).toBe('error')
    expect(a.latest?.title).toBe('updates')
  })
  it('is empty for a quiet server', () => {
    expect(alertsFor(list, 'c')).toEqual({ count: 0, level: null, latest: null })
  })
})

describe('alertRun', () => {
  // The card's alert line is the one place a person sees "3 security updates
  // pending"; clicking it must open Packages on its Updates section rather
  // than leave them reading a sentence they cannot act on.
  it('opens Packages at its updates for a security alert', () => {
    const opened = vi.fn()
    const alert = describeAlert(
      {
        id: 's1:security-updates',
        level: 'warn',
        serverID: 's1',
        kind: 'security-updates',
        value: 3,
        threshold: 0,
      },
      'web-1',
      Date.now(),
      undefined,
      undefined,
      opened,
    )
    const run = alertRun(alertsFor([alert], 's1'))
    expect(run).not.toBeNull()
    run?.()
    expect(opened).toHaveBeenCalledWith('s1')
  })

  it('does nothing for an alert that only has something to say', () => {
    expect(alertRun(alertsFor([n('a', 'warn', 1, 'cert expiring')], 'a'))).toBeNull()
  })
})

describe('memPct', () => {
  it('divides and guards against no total', () => {
    expect(memPct(2, 8)).toBe(25)
    expect(memPct(2, 0)).toBe(0)
  })
})

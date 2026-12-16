import { describe, expect, it } from 'vitest'

import type { Server } from '../stores/servers.svelte'
import { takeUnchecked } from './serverChecks'

const srv = (id: string, state: Server['state']) => ({ id, state }) as Server

describe('takeUnchecked', () => {
  it('takes connected servers once', () => {
    const checked = new Set<string>()
    const list = [srv('a', 'connected'), srv('b', 'disconnected'), srv('c', 'connected')]
    expect(takeUnchecked(list, checked, false)).toEqual(['a', 'c'])
    expect(takeUnchecked(list, checked, false)).toEqual([])
  })

  // Go refuses the checks while the app is locked: a server that connects
  // then is checked after the unlock, not marked done without a check.
  it('leaves servers unchecked while the app is locked', () => {
    const checked = new Set<string>()
    const list = [srv('a', 'connected')]
    expect(takeUnchecked(list, checked, true)).toEqual([])
    expect(checked.size).toBe(0)
    expect(takeUnchecked(list, checked, false)).toEqual(['a'])
  })

  it('does not check an SFTP-only server, which runs no commands', () => {
    const checked = new Set<string>()
    const list = [
      srv('a', 'connected'),
      { id: 'b', state: 'connected' as const, protocol: 'sftp' as const },
    ]
    expect(takeUnchecked(list, checked, false)).toEqual(['a'])
    expect(checked.has('b')).toBe(false)
  })
})

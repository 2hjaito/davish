import { describe, expect, it } from 'vitest'

import type { Server } from '../../lib/stores/servers.svelte'
import { needsYou, runLimited, skipReason, toConnect } from './connectAll'

const srv = (over: Partial<Server>): Server =>
  ({
    id: 'a',
    name: 'a',
    host: 'a.dangth.dev',
    port: 22,
    user: 'deploy',
    auth: 'agent',
    hasPassword: false,
    hasPassphrase: false,
    state: 'disconnected',
    ...over,
  }) as Server

describe('runLimited', () => {
  it('never runs more than the limit at once, and runs them all', async () => {
    let running = 0
    let most = 0
    const seen: number[] = []
    await runLimited([1, 2, 3, 4, 5, 6, 7, 8, 9], 4, async (n) => {
      running++
      most = Math.max(most, running)
      await new Promise((r) => setTimeout(r, 5))
      seen.push(n)
      running--
    })
    expect(most).toBe(4)
    expect([...seen].sort((a, b) => a - b)).toEqual([1, 2, 3, 4, 5, 6, 7, 8, 9])
  })

  it('keeps going when one fails or never answers quickly', async () => {
    const seen: number[] = []
    await runLimited([1, 2, 3], 2, async (n) => {
      if (n === 1) throw new Error('unreachable')
      if (n === 2) await new Promise((r) => setTimeout(r, 30))
      seen.push(n)
    })
    expect(seen.sort()).toEqual([2, 3])
  })

  it('starts no new one once stopped, and lets the running ones finish', async () => {
    let stop = false
    const seen: number[] = []
    await runLimited(
      [1, 2, 3, 4, 5, 6],
      2,
      async (n) => {
        await new Promise((r) => setTimeout(r, 5))
        seen.push(n)
        if (n === 1) stop = true
      },
      () => stop,
    )
    expect(seen.sort()).toEqual([1, 2])
  })

  it('does nothing for no servers', async () => {
    await expect(runLimited([], 4, () => Promise.resolve())).resolves.toBeUndefined()
  })
})

describe('what a run connects, and why it leaves some to the user', () => {
  it('connects only the servers that are down or failed', () => {
    const list = [
      srv({ id: 'up', state: 'connected' }),
      srv({ id: 'busy', state: 'connecting' }),
      srv({ id: 'down', state: 'disconnected' }),
      srv({ id: 'bad', state: 'failed' }),
    ]
    expect(toConnect(list).map((s) => s.id)).toEqual(['down', 'bad'])
  })

  it('leaves out Remote Desktop servers', () => {
    const list = [
      srv({ id: 'rdp', protocol: 'rdp', state: 'disconnected' }),
      srv({ id: 'rdp-bad', protocol: 'rdp', state: 'failed' }),
      srv({ id: 'down', state: 'disconnected' }),
    ]
    expect(toConnect(list).map((s) => s.id)).toEqual(['down'])
  })

  it('leaves out a password login with no saved password', () => {
    expect(skipReason(srv({ auth: 'password', hasPassword: false }))).toBe('secret')
    expect(skipReason(srv({ auth: 'password', hasPassword: true }))).toBeNull()
    expect(skipReason(srv({ auth: 'key' }))).toBeNull()
  })

  it('says what the user has to do for a failure, and nothing for a plain one', () => {
    expect(needsYou('CONN_HOSTKEY_UNKNOWN')).toBe('hostKey')
    expect(needsYou('CONN_PROXY_UNCONFIRMED')).toBe('proxy')
    expect(needsYou('CONN_SECRET_MISSING')).toBe('secret')
    expect(needsYou('CONN_PASSPHRASE_WRONG')).toBe('passphrase')
    expect(needsYou('CONN_UNREACHABLE')).toBeNull()
    expect(needsYou(undefined)).toBeNull()
  })
})

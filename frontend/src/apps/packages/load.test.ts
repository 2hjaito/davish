import { describe, expect, it } from 'vitest'

import { toUserError } from '../../lib/api/errors'
import type { Inventory, ServerApp } from '../../lib/api/packages'
import { loadPackages } from './load'

// A binding's error, as Wails' runtime rejects with it (#344).
const err = (code: string) => new Error(JSON.stringify({ code, message: code }))

const codeOf = (p: Promise<unknown>) =>
  p.then(
    () => 'resolved',
    (e: unknown) => toUserError(e).code,
  )

const inv: Inventory = { manager: 'apt', installed: [], updates: [], listsAge: 0 }
const apps = [{ id: 'docker', label: 'Docker' }] as ServerApp[]

const source = (
  inventory: () => Promise<Inventory>,
  programs: () => Promise<ServerApp[]> = () => Promise.resolve(apps),
) => ({ inventory, apps: programs })

describe('loadPackages', () => {
  it('returns both reads', async () => {
    const got = await loadPackages(
      source(() => Promise.resolve(inv)),
      's',
    )
    expect(got).toEqual({ inv, apps })
  })

  // A NAS (QNAP, Synology) has none of apt, dnf, yum or apk (#344): its
  // programs still show, with no inventory.
  it('keeps the programs when the server has no known package manager', async () => {
    const got = await loadPackages(
      source(() => Promise.reject(err('CMD_MISSING'))),
      's',
    )
    expect(got).toEqual({ inv: null, apps })
  })

  it('fails on any other inventory error', async () => {
    expect(
      await codeOf(
        loadPackages(
          source(() => Promise.reject(err('CMD_TIMEOUT'))),
          's',
        ),
      ),
    ).toBe('CMD_TIMEOUT')
  })

  it('fails when the programs cannot be read', async () => {
    const run = loadPackages(
      source(
        () => Promise.resolve(inv),
        () => Promise.reject(err('CONN_NOT_CONNECTED')),
      ),
      's',
    )
    expect(await codeOf(run)).toBe('CONN_NOT_CONNECTED')
  })
})

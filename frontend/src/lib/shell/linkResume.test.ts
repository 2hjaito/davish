import { beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({ news: [] as unknown[], fail: false, calls: [] as string[] }))
vi.mock('../api/sync', () => {
  const call = <T>(name: string, v: T) => {
    api.calls.push(name)
    return Promise.resolve(v)
  }
  return {
    syncNewDevices: () => {
      api.calls.push('syncNewDevices')
      return api.fail ? Promise.reject(new Error('offline')) : Promise.resolve(api.news)
    },
    onSyncDeleted: () => () => {},
    onSyncEngine: () => () => {},
    syncEngineStatus: () => call('syncEngineStatus', {}),
    syncLinkState: () => call('syncLinkState', {}),
    syncStart: () => call('syncStart', undefined),
    syncUndoDeletes: () => call('syncUndoDeletes', undefined),
    syncWake: () => call('syncWake', undefined),
  }
})

import { notifications } from '../stores/notifications.svelte'
import { settings } from '../stores/settings.svelte'
import { checkNewDevices, startSync } from './linkResume'

const device = {
  id: 'd-1',
  name: 'old-laptop',
  os: 'linux',
  appVersion: '1.17.0',
  createdAt: '',
  lastSeenAt: '',
  revoked: false,
  current: false,
}

describe('checkNewDevices', () => {
  beforeEach(() => {
    notifications.list = []
    api.news = []
    api.fail = false
    settings.set('syncBeta', true)
  })

  it('says when a computer signed in, with a way to Settings', async () => {
    api.news = [device]
    await checkNewDevices()
    expect(notifications.list).toHaveLength(1)
    expect(notifications.list[0]?.title).toContain('old-laptop')
    expect(notifications.list[0]?.action).toBeDefined()
  })

  it('says nothing when there is no news, offline, or with the account off', async () => {
    await checkNewDevices()
    api.fail = true
    await checkNewDevices()
    api.fail = false
    api.news = [device]
    settings.set('syncBeta', false)
    await checkNewDevices()
    expect(notifications.list).toHaveLength(0)
  })
})

describe('startSync', () => {
  // No DOM in these tests: the focus event goes through a plain target.
  vi.stubGlobal('window', new EventTarget())
  beforeEach(() => {
    api.calls = []
  })

  it('asks nothing of sync while the switch is off, even on focus', async () => {
    settings.set('syncBeta', false)
    await startSync()
    window.dispatchEvent(new Event('focus'))
    expect(api.calls).toEqual([])
  })

  it('starts the engine once the switch is on', async () => {
    settings.set('syncBeta', true)
    await startSync()
    expect(api.calls).toContain('syncStart')
    api.calls = []
    window.dispatchEvent(new Event('focus'))
    expect(api.calls).toEqual(['syncWake'])
  })
})

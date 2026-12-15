import { beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({ news: [] as unknown[], fail: false }))
vi.mock('../api/sync', () => ({
  syncNewDevices: () =>
    api.fail ? Promise.reject(new Error('offline')) : Promise.resolve(api.news),
  onSyncDeleted: () => () => {},
  onSyncEngine: () => () => {},
  syncEngineStatus: () => Promise.resolve({}),
  syncLinkState: () => Promise.resolve({}),
  syncStart: () => Promise.resolve(),
  syncUndoDeletes: () => Promise.resolve(),
  syncWake: () => Promise.resolve(),
}))

import { notifications } from '../stores/notifications.svelte'
import { settings } from '../stores/settings.svelte'
import { checkNewDevices } from './linkResume'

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
    settings.set('accountOff', false)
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
    settings.set('accountOff', true)
    await checkNewDevices()
    expect(notifications.list).toHaveLength(0)
  })
})

import { beforeEach, describe, expect, it, vi } from 'vitest'

import type { SyncProfileResult, SyncStatus } from '../api/sync'

const api = vi.hoisted(() => ({
  status: { state: 'signed-in' } as SyncStatus,
  emit: undefined as ((s: SyncStatus) => void) | undefined,
  image: vi.fn(async () => 'data:image/png;base64,ACCOUNT'),
  setName: vi.fn(async (_: string): Promise<SyncProfileResult> => ({
    status: { state: 'signed-in' },
  })),
  setAvatar: vi.fn(async (_: string): Promise<SyncProfileResult> => ({
    status: { state: 'signed-in' },
  })),
  removeAvatar: vi.fn(async (): Promise<SyncProfileResult> => ({ status: { state: 'signed-in' } })),
  store: new Map<string, unknown>(),
}))

vi.mock('../api/sync', () => ({
  syncStatus: async () => api.status,
  syncRefresh: async () => api.status,
  onSyncStatus: (h: (s: SyncStatus) => void) => {
    api.emit = h
    return () => {}
  },
  syncAvatarImage: api.image,
  syncSetName: api.setName,
  syncSetAvatar: api.setAvatar,
  syncRemoveAvatar: api.removeAvatar,
}))

vi.mock('./persist', () => ({
  load: <T>(key: string, fallback: T): T =>
    api.store.has(key) ? (api.store.get(key) as T) : fallback,
  loadRaw: (key: string) => api.store.get(key),
  save: (key: string, v: unknown) => api.store.set(key, structuredClone(v)),
}))

// The tests run without a DOM: followAccount listens for the app coming back.
Object.assign(globalThis, {
  document: { visibilityState: 'visible', addEventListener() {}, removeEventListener() {} },
})

const PNG = 'data:image/png;base64,LOCAL'
const flush = () => new Promise((r) => setTimeout(r, 0))

async function start(status: SyncStatus) {
  api.status = status
  vi.resetModules()
  const store = await import('./accountProfile.svelte')
  const { profile } = await import('./profile.svelte')
  store.followAccount()
  await flush()
  await flush()
  return { ...store, profile }
}

beforeEach(() => {
  api.store.clear()
  vi.clearAllMocks()
})

describe('accountProfile', () => {
  it('takes a picture changed elsewhere', async () => {
    api.store.set('profile', { name: 'Davi', avatar: PNG })
    api.store.set('profileAccount', { name: 'Davi', avatar: 'https://res.cloudinary.com/v1/a' })
    const { profile } = await start({
      state: 'signed-in',
      name: 'Davi',
      avatar: 'https://res.cloudinary.com/v2/a',
    })
    expect(api.image).toHaveBeenCalledOnce()
    expect(profile.avatar).toBe('data:image/png;base64,ACCOUNT')
    expect(api.store.get('profileAccount')).toEqual({
      name: 'Davi',
      avatar: 'https://res.cloudinary.com/v2/a',
    })
  })

  it('takes a name changed elsewhere and leaves an unchanged picture alone', async () => {
    api.store.set('profile', { name: 'Old', avatar: PNG })
    api.store.set('profileAccount', { name: 'Old', avatar: 'https://res.cloudinary.com/v1/a' })
    const { profile } = await start({
      state: 'signed-in',
      name: 'New',
      avatar: 'https://res.cloudinary.com/v1/a',
    })
    expect(profile.name).toBe('New')
    expect(profile.avatar).toBe(PNG)
    expect(api.image).not.toHaveBeenCalled()
  })

  it('follows a picture removed elsewhere', async () => {
    api.store.set('profile', { name: '', avatar: PNG })
    api.store.set('profileAccount', { name: '', avatar: 'https://res.cloudinary.com/v1/a' })
    const { profile } = await start({ state: 'signed-in' })
    expect(profile.avatar).toBe('')
  })

  it('meeting the account the first time, takes what it has and gives what it lacks', async () => {
    api.store.set('profile', { name: 'Here', avatar: PNG })
    api.setAvatar.mockResolvedValueOnce({
      status: { state: 'signed-in', name: 'Davi', avatar: 'https://res.cloudinary.com/v3/a' },
    })
    const { profile } = await start({ state: 'signed-in', name: 'Davi' })
    expect(profile.name).toBe('Davi')
    expect(api.setName).not.toHaveBeenCalled()
    expect(api.setAvatar).toHaveBeenCalledWith(PNG)
    expect(api.store.get('profileAccount')).toEqual({
      name: 'Davi',
      avatar: 'https://res.cloudinary.com/v3/a',
    })
  })

  it('sends a change made here up, and does not take its own echo back', async () => {
    api.store.set('profileAccount', { name: 'Davi', avatar: '' })
    api.setAvatar.mockImplementationOnce(async () => {
      // The backend reads the account again and tells everyone mid-push.
      api.emit?.({ state: 'signed-in', name: 'Davi', avatar: 'https://res.cloudinary.com/v4/a' })
      return {
        status: { state: 'signed-in', name: 'Davi', avatar: 'https://res.cloudinary.com/v4/a' },
      }
    })
    const { editProfile, profile } = await start({ state: 'signed-in', name: 'Davi' })
    expect(await editProfile({ avatar: PNG })).toBe('')
    await flush()
    expect(profile.avatar).toBe(PNG)
    expect(api.image).not.toHaveBeenCalled()
    expect(api.store.get('profileAccount')).toEqual({
      name: 'Davi',
      avatar: 'https://res.cloudinary.com/v4/a',
    })
  })

  it('keeps a change here when the account refuses it, and says why', async () => {
    api.store.set('profileAccount', { name: '', avatar: '' })
    api.setAvatar.mockResolvedValueOnce({
      status: { state: 'signed-in' },
      error: 'email_not_verified',
    })
    const { editProfile, profile } = await start({ state: 'signed-in' })
    expect(await editProfile({ avatar: PNG })).toBe('email_not_verified')
    expect(profile.avatar).toBe(PNG)
  })

  it('signed out, changes stay on this device', async () => {
    const { editProfile, profile } = await start({ state: 'signed-out' })
    expect(await editProfile({ name: 'Here' })).toBe('')
    expect(profile.name).toBe('Here')
    expect(api.setName).not.toHaveBeenCalled()
  })
})

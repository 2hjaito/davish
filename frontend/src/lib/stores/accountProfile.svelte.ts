// Signed in to davish.app, the profile (name and picture) is the account's:
// the same on the website and on every computer and phone, and the newest
// change wins wherever it was made. This device remembers the account's name
// and picture address as it last took or gave them; when the account shows
// something else, it changed elsewhere and replaces the copy here. A change
// made here goes up to the account.
import * as sync from '../api/sync'
import { loadRaw, save } from './persist'
import { profile, type ProfileData } from './profile.svelte'

interface Seen {
  name: string
  avatar: string
}

const SEEN_KEY = 'profileAccount'
// The account is read again at most this often when the app comes back.
const REFRESH_EVERY = 5 * 60_000

function readSeen(): Seen | null {
  const r = loadRaw(SEEN_KEY)
  if (!r || typeof r !== 'object') return null
  const o = r as Record<string, unknown>
  return typeof o.name === 'string' && typeof o.avatar === 'string'
    ? { name: o.name, avatar: o.avatar }
    : null
}

let seen: Seen | null = readSeen()
let signedIn = false

/** Whether the profile is the davish.app account's now, for Settings' words. */
export const account = $state({ follows: false })
// While a change from here is on its way up, the statuses it causes are its
// own echo, not a change made elsewhere.
let pushing = 0

function remember(s: sync.SyncStatus) {
  seen = { name: s.name ?? '', avatar: s.avatar ?? '' }
  save(SEEN_KEY, seen)
}

async function take(s: sync.SyncStatus) {
  signedIn = s.state === 'signed-in'
  account.follows = signedIn
  if (!signedIn || pushing > 0) return
  const name = s.name ?? ''
  const avatar = s.avatar ?? ''
  if (seen === null) {
    // The first time this device meets the account: the account's name and
    // picture win where it has them; where it has none, this device's go up.
    const up: Partial<ProfileData> = {}
    if (name) profile.set({ name })
    else if (profile.name) up.name = profile.name
    if (avatar) profile.set({ avatar: await sync.syncAvatarImage() })
    else if (profile.avatar) up.avatar = profile.avatar
    if (Object.keys(up).length > 0 && (await push(up)) === '') return
    remember(s)
    return
  }
  if (name !== seen.name) profile.set({ name })
  if (avatar !== seen.avatar) profile.set({ avatar: avatar ? await sync.syncAvatarImage() : '' })
  remember(s)
}

async function push(patch: Partial<ProfileData>): Promise<sync.ProfileError | ''> {
  pushing++
  try {
    let r: sync.SyncProfileResult | null = null
    if (patch.name !== undefined) r = await sync.syncSetName(patch.name)
    if (!r?.error && patch.avatar !== undefined)
      r = patch.avatar ? await sync.syncSetAvatar(patch.avatar) : await sync.syncRemoveAvatar()
    if (!r) return ''
    if (!r.error) remember(r.status)
    return r.error ?? ''
  } catch {
    return 'network'
  } finally {
    pushing--
  }
}

/**
 * Changes the profile here and, signed in, the account's: the answer is the
 * code of what went wrong up there, or "" (the change here stays either way).
 */
export function editProfile(patch: Partial<ProfileData>): Promise<sync.ProfileError | ''> {
  profile.set(patch)
  return signedIn ? push(patch) : Promise.resolve('')
}

/**
 * Follows the account from now on: reads it once, takes every status the
 * backend sends, and reads it again when the app comes back after a while.
 * Returns the function that stops.
 */
export function followAccount(): () => void {
  let last = 0
  const refresh = () => {
    last = Date.now()
    void sync
      .syncStatus()
      .then((s) => (s.state === 'signed-in' ? sync.syncRefresh() : s))
      .then(take)
      .catch(() => {})
  }
  const back = () => {
    if (document.visibilityState === 'visible' && Date.now() - last > REFRESH_EVERY) refresh()
  }
  refresh()
  const off = sync.onSyncStatus((s) => void take(s).catch(() => {}))
  document.addEventListener('visibilitychange', back)
  return () => {
    off()
    document.removeEventListener('visibilitychange', back)
  }
}

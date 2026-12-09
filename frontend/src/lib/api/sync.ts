// Typed wrappers for the davish.app sign-in (internal/app/sync.go,
// docs/sync-spec.md 4.3). Only Settings → Account imports this, so nothing of
// sync is in the first screen.
import * as App from '../../../wailsjs/go/app/App'
import { EventsOn } from '../../../wailsjs/runtime/runtime'
import { hasRuntime } from './runtime'

export type SyncState = 'off' | 'signed-out' | 'signing-in' | 'signed-in'

/** A failure the card words; see internal/sync/auth.go. */
export type SyncError =
  | ''
  | 'denied'
  | 'expired'
  | 'signed_out'
  | 'network'
  | 'bad_server'
  | 'rate_limited'
  | 'no_keychain'

export interface SyncStatus {
  state: SyncState
  /** While signing in: the code to compare with the browser's. */
  userCode?: string
  /** While signing in: the page on davish.app to confirm it on. */
  verifyUrl?: string
  email?: string
  name?: string
  devices?: number
  error?: SyncError
  /** Signed in only until the app quits: no keychain to keep it. */
  noKeychain?: boolean
}

const off: SyncStatus = { state: 'off' }

/** Never waits for the network. Off outside the app (the browser preview). */
export const syncStatus = (): Promise<SyncStatus> =>
  hasRuntime ? (App.SyncStatus() as Promise<SyncStatus>) : Promise.resolve(off)

/** Reads the account and its devices again. */
export const syncRefresh = (): Promise<SyncStatus> => App.SyncRefresh() as Promise<SyncStatus>

/** Starts signing in; the answer carries the code and the page to open. */
export const syncSignIn = (): Promise<SyncStatus> => App.SyncSignIn() as Promise<SyncStatus>

export const syncCancelSignIn = (): Promise<void> => App.SyncCancelSignIn()

/** Signs this computer out; local servers and settings stay. */
export const syncSignOut = (): Promise<void> => App.SyncSignOut()

/** Every change of the sign-in state, from the backend. */
export function onSyncStatus(handler: (s: SyncStatus) => void): () => void {
  return hasRuntime ? EventsOn('sync:status', handler) : () => {}
}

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

export type KeysState = 'none' | 'locked' | 'unlocked'

/** A key flow's failure; see KeyErrorCode in internal/sync/keys.go. */
export type KeysError =
  | ''
  | 'passphrase_short'
  | 'passphrase_common'
  | 'keys_exist'
  | 'wrong_unlock'
  | 'key_typo'
  | 'key_changed'
  | 'new_epoch'
  | SyncError

export interface EmergencyKit {
  secretKey: string
  recoveryKey: string
}

export interface KeysResult {
  state?: KeysState
  /** Only right after turning sync on; shown once. */
  kit?: EmergencyKit
  error?: KeysError
}

/** Whether the account has keys and this computer holds them. */
export const syncKeysStatus = (): Promise<KeysResult> => App.SyncKeysStatus() as Promise<KeysResult>

/** Turns sync on; the answer carries the Emergency Kit. */
export const syncSetUp = (passphrase: string): Promise<KeysResult> =>
  App.SyncSetUp(passphrase) as Promise<KeysResult>

/** Opens the keys here with the passphrase and the Secret Key. */
export const syncUnlock = (passphrase: string, secretKey: string): Promise<KeysResult> =>
  App.SyncUnlock(passphrase, secretKey) as Promise<KeysResult>

/** Opens the keys here with the recovery key. */
export const syncUnlockRecovery = (recoveryKey: string): Promise<KeysResult> =>
  App.SyncUnlockRecovery(recoveryKey) as Promise<KeysResult>

/** Asks where to save the Emergency Kit text; '' when canceled. */
export const syncSaveKit = (title: string, text: string): Promise<string> =>
  App.SyncSaveKit(title, text)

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
  /** The account's picture address, for syncAvatarImage; none without one. */
  avatar?: string
  /** Whether the account takes an uploaded picture. */
  avatarUpload?: boolean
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

/** A change of the account's name or picture; see ProfileErrorCode in internal/sync/profile.go. */
export type ProfileError =
  'bad_picture' | 'bad_name' | 'email_not_verified' | 'uploads_off' | SyncError

export interface SyncProfileResult {
  /** The account as read again. */
  status: SyncStatus
  error?: ProfileError
}

/** Changes the account's display name; "" removes it. */
export const syncSetName = (name: string): Promise<SyncProfileResult> =>
  App.SyncSetName(name) as Promise<SyncProfileResult>

/** Makes a picture (a data URL) the account's. */
export const syncSetAvatar = (dataURL: string): Promise<SyncProfileResult> =>
  App.SyncSetAvatar(dataURL) as Promise<SyncProfileResult>

/** Takes the account's picture away. */
export const syncRemoveAvatar = (): Promise<SyncProfileResult> =>
  App.SyncRemoveAvatar() as Promise<SyncProfileResult>

/** The account's picture as a data URL, "" when it has none. */
export const syncAvatarImage = (): Promise<string> => App.SyncAvatarImage()

/** Every change of the sign-in state, from the backend. */
export function onSyncStatus(handler: (s: SyncStatus) => void): () => void {
  return hasRuntime ? EventsOn('sync:status', handler) : () => {}
}

/** rekeyed: another computer changed the account's keys; the passphrase opens them here. */
export type KeysState = 'none' | 'locked' | 'unlocked' | 'rekeyed'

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
  | 'secret_key_needed'
  | 'not_unlocked'
  | 'record_unreadable'
  | 'rekeyed_elsewhere'
  | 'revoke_self'
  | 'keys_busy'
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

/** A new passphrase for the account; the keys and every record stay. */
export const syncChangePassphrase = (
  current: string,
  next: string,
  secretKey: string,
): Promise<KeysResult> => App.SyncChangePassphrase(current, next, secretKey) as Promise<KeysResult>

/** Opens the keys with the recovery key and sets a new passphrase; the answer
 * carries a new Emergency Kit with a new Secret Key. */
export const syncResetPassphrase = (recoveryKey: string, next: string): Promise<KeysResult> =>
  App.SyncResetPassphrase(recoveryKey, next) as Promise<KeysResult>

/** One computer signed in to the account (internal/sync/devices.go). */
export interface Device {
  id: string
  name: string
  os: string
  appVersion: string
  createdAt: string
  lastSeenAt: string
  revoked: boolean
  current: boolean
  /** The servers it connected to last, the latest first; those this computer has. */
  servers?: DeviceServer[]
}

export interface DeviceServer {
  id: string
  name: string
  distro?: string
  at: string
}

export interface DevicesResult {
  devices: Device[]
  /** This device shows on davish.app which types of system it connected to. */
  showsSystems?: boolean
  error?: KeysError
}

/** This computer first, then the others; revoked ones last. */
export const syncDevices = (): Promise<DevicesResult> => App.SyncDevices() as Promise<DevicesResult>

/** Computers that signed in since this one last looked; none offline. */
export const syncNewDevices = (): Promise<Device[]> =>
  hasRuntime ? (App.SyncNewDevices() as Promise<Device[]>) : Promise.resolve([])

/** Shows or takes back the types of system on davish.app; answers an error code
 * or ''. The choice is kept either way. */
export const syncShowSystems = (show: boolean): Promise<KeysError> =>
  App.SyncShowSystems(show) as Promise<KeysError>

/** Signs another computer out of the account; answers an error code or ''. */
export const syncRevokeDevice = (id: string): Promise<KeysError> =>
  App.SyncRevokeDevice(id) as Promise<KeysError>

/**
 * New keys for the account; the answer carries the new Emergency Kit. An
 * empty secretKey uses the one this computer keeps.
 */
export const syncRekey = (passphrase: string, secretKey: string): Promise<KeysResult> =>
  App.SyncRekey(passphrase, secretKey) as Promise<KeysResult>

/** Asks where to save the Emergency Kit text; '' when canceled. */
export const syncSaveKit = (title: string, text: string): Promise<string> =>
  App.SyncSaveKit(title, text)

/** A link failure; see LinkErrorCode in internal/sync/linking.go. */
export type LinkError =
  | ''
  | 'changed'
  | 'other_account'
  | 'undecided'
  | 'other_link'
  | 'busy'
  | 'nothing_to_resume'
  | 'no_backup'
  | 'keys_not_held'
  | 'failed'
  | SyncError

/** Where linking stands on this computer; read from local files only. */
export interface LinkState {
  linked: boolean
  inProgress: boolean
  /** The account of a link in progress. */
  email?: string
  /** The account this computer last linked with. */
  lastEmail?: string
  /** Stamps of the backups taken before a link wrote, newest first. */
  backups: string[]
}

export type LinkEntryType = 'server' | 'setting' | 'snippet'

export interface LinkEntry {
  type: LinkEntryType
  localId: string
  name: string
  host?: string
  /** On a difference: the side whose later edit wins. */
  newer?: 'here' | 'account'
  /** Why an entry stays here and is not uploaded. */
  note?: 'deleted-in-account' | 'invalid'
}

export interface LinkPair {
  here: LinkEntry
  account: LinkEntry
}

export interface LinkPreview {
  account: string
  email?: string
  previousAccount?: string
  previousEmail?: string
  upload: LinkEntry[]
  add: LinkEntry[]
  same: LinkEntry[]
  differ: LinkEntry[]
  pairs: LinkPair[]
  kept: LinkEntry[]
  unreadable: number
  fingerprint: string
}

export interface LinkResult {
  uploaded: number
  added: number
  updated: number
  joined: number
  notJoined: LinkPair[]
  backup: string
}

export interface RestoreItem {
  id: string
  name: string
  host: string
  hasSecrets?: boolean
}

export interface RestorePlan {
  stamp: string
  remove: RestoreItem[]
  add: RestoreItem[]
  change: RestoreItem[]
  settings: string[]
  fingerprint: string
}

export interface LinkAnswer {
  state?: LinkState
  preview?: LinkPreview
  result?: LinkResult
  restore?: RestorePlan
  error?: LinkError
}

const noLink: LinkAnswer = { state: { linked: false, inProgress: false, backups: [] } }

/** Local files only: no network, no keychain. Nothing outside the app. */
export const syncLinkState = (): Promise<LinkAnswer> =>
  hasRuntime ? (App.SyncLinkState() as Promise<LinkAnswer>) : Promise.resolve(noLink)

/** What linking this computer would do; nothing is written. */
export const syncLinkPreview = (): Promise<LinkAnswer> =>
  App.SyncLinkPreview() as Promise<LinkAnswer>

/** Links as the preview with fingerprint showed; joins by this computer's server id. */
export const syncLinkMerge = (
  fingerprint: string,
  joins: Record<string, boolean>,
  otherAccount: boolean,
): Promise<LinkAnswer> => App.SyncLinkMerge(fingerprint, joins, otherAccount) as Promise<LinkAnswer>

/** Goes on with a link that did not finish. */
export const syncLinkResume = (): Promise<LinkAnswer> => App.SyncLinkResume() as Promise<LinkAnswer>

/** Drops a link that did not finish; what it wrote stays, its backup is kept. */
export const syncLinkCancel = (): Promise<LinkAnswer> => App.SyncLinkCancel() as Promise<LinkAnswer>

/** What restoring a backup would change on this computer; it only reads. */
export const syncRestorePlan = (stamp: string): Promise<LinkAnswer> =>
  App.SyncRestorePlan(stamp) as Promise<LinkAnswer>

/** Puts the backup back on this computer only, if the plan still holds. */
export const syncRestore = (stamp: string, fingerprint: string): Promise<LinkAnswer> =>
  App.SyncRestore(stamp, fingerprint) as Promise<LinkAnswer>

/** The background engine's state (internal/sync/engine). */
export type EngineState =
  | 'idle'
  | 'syncing'
  | 'offline'
  | 'failing'
  | 'locked'
  | 'signed-out'
  | 'not-linked'
  | 'needs-decision'
  | 'stopped'

export interface EngineStatus {
  state: EngineState
  /** When a cycle last finished, RFC 3339. */
  lastSync?: string
  failures?: number
}

/** Starts the engine if this computer can sync; after the unlock, never at start. */
export const syncStart = (): Promise<void> => (hasRuntime ? App.SyncStart() : Promise.resolve())

/** Asks a running engine for a pull now, as on window focus. */
export const syncWake = (): Promise<void> => (hasRuntime ? App.SyncWake() : Promise.resolve())

/** The engine's state; memory only. */
export const syncEngineStatus = (): Promise<EngineStatus> =>
  hasRuntime
    ? (App.SyncEngineStatus() as Promise<EngineStatus>)
    : Promise.resolve({ state: 'stopped' })

/** Every change of the engine's state, from the backend. */
export function onSyncEngine(handler: (s: EngineStatus) => void): () => void {
  return hasRuntime ? EventsOn('sync:engine', handler) : () => {}
}

/** Whether this build and run offer account features at all (not taken out
 * by DAVISH_NO_ACCOUNT or the build); environment only. */
export const syncAvailable = (): Promise<boolean> =>
  hasRuntime ? App.SyncAvailable() : Promise.resolve(false)

/** Stops the engine, as when the account features are turned off. */
export const syncStop = (): Promise<void> => (hasRuntime ? App.SyncStop() : Promise.resolve())

/** A copy that lost a sync conflict on this computer; names and times only. */
export interface HistoryItem {
  id: string
  type: LinkEntryType
  localId: string
  name: string
  /** Where the losing copy came from. */
  side: 'here' | 'account'
  updatedAt: string
  lostAt: string
}

/** The copies sync replaced on this computer, newest first. */
export const syncHistory = (): Promise<HistoryItem[]> =>
  hasRuntime ? (App.SyncHistory() as Promise<HistoryItem[]>) : Promise.resolve([])

/** Puts a kept copy back on this computer; sync sends it on as a new edit. */
export const syncHistoryRestore = (id: string, lostAt: string): Promise<void> =>
  App.SyncHistoryRestore(id, lostAt)

/** One item a deletion names. */
export interface SyncDeletion {
  id: string
  type: LinkEntryType
  localId: string
  name: string
  version?: number
}

/** Deletions waiting for the person (too many at once). */
export interface HeldDeletions {
  /** The account deleted these; they are still on this computer. */
  incoming?: SyncDeletion[]
  /** Gone from this computer; the account still has them. */
  outgoing?: SyncDeletion[]
  /** Names exactly these lists; deciding needs it back. */
  fingerprint?: string
}

export const syncHeld = (): Promise<HeldDeletions> =>
  hasRuntime ? (App.SyncHeld() as Promise<HeldDeletions>) : Promise.resolve({})

/**
 * Settles the held deletions the person saw (named by their fingerprint):
 * delete them, or keep them. Answers 'held_changed', having done nothing,
 * when the lists changed since.
 */
export const syncDecide = (deleteThem: boolean, fingerprint: string): Promise<string> =>
  App.SyncDecide(deleteThem, fingerprint)

/** Puts back what a deletion from the account removed here. */
export const syncUndoDeletes = (ids: string[]): Promise<void> => App.SyncUndoDeletes(ids)

/** What a deletion from the account removed here, for the notice with Undo. */
export function onSyncDeleted(handler: (d: SyncDeletion[]) => void): () => void {
  return hasRuntime ? EventsOn('sync:deleted', handler) : () => {}
}

/** One record as the server receives it: no plaintext. */
export interface SentItem {
  id: string
  baseVersion: number
  version?: number
  size: number
  deleted?: boolean
  /** The start of its base64. */
  ciphertext: string
  nonce: string
}

export interface OutboxItem extends SentItem {
  /** This computer's plain item, to compare; never sent. */
  plain: { type: LinkEntryType; name: string; data?: string }
}

export interface Outbox {
  pending: OutboxItem[]
  /** The next push body as JSON, whole, to copy. */
  batch: string
  last?: { opId: string; at: string; epoch: number; records: SentItem[] }
}

/** What sync sends next and sent last; it sends and writes nothing. */
export const syncOutbox = (): Promise<Outbox> => App.SyncOutbox() as Promise<Outbox>

// Sync after the unlock (spec 8.6): Desktop imports this after start-up,
// once the app is unlocked, so nothing of sync is on the start-up path (R4).
//
// A link of this computer with a davish.app account that did not finish (a
// crash, a lost connection) says so, with a button to Settings → Account,
// which offers to go on or cancel (sync S5, spec 3.2); that check reads
// link_state.json only. Then the background engine starts if this computer
// can sync, and the window's focus asks it for a pull (S6).
import {
  onSyncDeleted,
  onSyncEngine,
  syncEngineStatus,
  syncNewDevices,
  syncLinkState,
  syncStart,
  syncUndoDeletes,
  syncWake,
  type Device,
  type SyncDeletion,
} from '../api/sync'
import { toUserError } from '../api/errors'
import { t } from '../i18n'
import { notifications } from '../stores/notifications.svelte'
import { settings } from '../stores/settings.svelte'
import { syncDot } from '../stores/syncDot.svelte'
import { ui } from '../stores/ui.svelte'
import { openApp } from './menuModel.svelte'

let focusHooked = false

/** How often the device list is read for computers that signed in (spec 6.2). */
const DEVICE_CHECK_MS = 30 * 60 * 1000

/** Starts sync after the unlock: the unfinished-link notice, then the engine. */
export async function startSync(): Promise<void> {
  // The hooks go in either way, each asking the switch when it fires, so
  // turning the account on in Settings later needs no restart. They read
  // memory only: no keychain, no network while the switch is off.
  if (!focusHooked) {
    focusHooked = true
    window.addEventListener('focus', () => {
      if (settings.syncBeta) void syncWake().catch(() => {})
    })
    onSyncEngine((s) => syncDot.set(s))
    onSyncDeleted(noticeDeleted)
    setInterval(() => void checkNewDevices(), DEVICE_CHECK_MS)
  }
  // Not turned on in Settings → Account: nothing of the account runs.
  if (!settings.syncBeta) return
  await checkUnfinishedLink()
  void syncStart().catch(() => {
    // Locked again before it ran: the next unlock starts it.
  })
  void checkNewDevices()
  void syncEngineStatus()
    .then((s) => syncDot.set(s))
    .catch(() => {})
}

export async function checkUnfinishedLink(): Promise<void> {
  let email: string
  try {
    const a = await syncLinkState()
    if (!a.state?.inProgress) return
    email = a.state.email ?? ''
  } catch {
    // Locked again or no runtime: Settings → Account still shows it.
    return
  }
  notifications.add({
    id: 'sync-link-unfinished',
    level: 'warn',
    title: t.sync.link.unfinished(email),
    body: t.sync.link.unfinishedHint,
    serverID: '',
    at: Date.now(),
    action: {
      label: t.widgets.openSettings,
      run: () => {
        ui.settingsPane = 'account'
        openApp('settings')
      },
    },
  })
}

/** A deletion from the account removed these here: say which, with Undo
 * (spec 8.7). The notice names them; it promises nothing more. */
function noticeDeleted(dels: SyncDeletion[]) {
  if (dels.length === 0) return
  const l = t.sync.link
  const names = dels.map((d) => d.name || d.localId)
  notifications.add({
    id: 'sync-deleted-' + dels.map((d) => d.id).join(','),
    level: 'info',
    title: l.deletedTitle(dels.length),
    body: names.slice(0, 5).join(', ') + (names.length > 5 ? ` +${names.length - 5}` : ''),
    serverID: '',
    at: Date.now(),
    action: {
      label: l.undo,
      run: () =>
        void syncUndoDeletes(dels.map((d) => d.id)).catch((e: unknown) =>
          notifications.add({
            id: 'sync-undo-failed',
            level: 'error',
            title: l.undoFailed,
            body: toUserError(e).message,
            serverID: '',
            at: Date.now(),
          }),
        ),
    },
  })
}

/** A computer signed in to the account: say so, so an unexpected one is
 * noticed (spec 6.2). Offline or signed out, nothing happens. */
export async function checkNewDevices(): Promise<void> {
  if (!settings.syncBeta) return
  let news: Device[]
  try {
    news = await syncNewDevices()
  } catch {
    return
  }
  const d = t.sync.deviceList
  for (const dev of news) {
    notifications.add({
      id: 'sync-new-device-' + dev.id,
      level: 'warn',
      title: d.newTitle(dev.name),
      body: d.newBody,
      serverID: '',
      at: Date.now(),
      action: {
        label: t.widgets.openSettings,
        run: () => {
          ui.settingsPane = 'account'
          openApp('settings')
        },
      },
    })
  }
}

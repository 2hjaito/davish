// Sync after the unlock (spec 8.6): Desktop imports this after start-up,
// once the app is unlocked, so nothing of sync is on the start-up path (R4).
//
// A link of this computer with a davish.app account that did not finish (a
// crash, a lost connection) says so, with a button to Settings → Account,
// which offers to go on or cancel (sync S5, spec 3.2); that check reads
// link_state.json only. Then the background engine starts if this computer
// can sync, and the window's focus asks it for a pull (S6).
import { onSyncEngine, syncEngineStatus, syncLinkState, syncStart, syncWake } from '../api/sync'
import { t } from '../i18n'
import { notifications } from '../stores/notifications.svelte'
import { settings } from '../stores/settings.svelte'
import { syncDot } from '../stores/syncDot.svelte'
import { ui } from '../stores/ui.svelte'
import { openApp } from './menuModel.svelte'

let focusHooked = false

/** Starts sync after the unlock: the unfinished-link notice, then the engine. */
export async function startSync(): Promise<void> {
  // Turned off in Settings → Security: nothing of the account runs (#460).
  if (settings.accountOff) return
  await checkUnfinishedLink()
  void syncStart().catch(() => {
    // Locked again before it ran: the next unlock starts it.
  })
  if (!focusHooked) {
    focusHooked = true
    window.addEventListener('focus', () => void syncWake().catch(() => {}))
    onSyncEngine((s) => syncDot.set(s))
    void syncEngineStatus()
      .then((s) => syncDot.set(s))
      .catch(() => {})
  }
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

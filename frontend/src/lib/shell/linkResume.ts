// A link of this computer with a davish.app account that did not finish (a
// crash, a lost connection) says so once the app is unlocked, with a button
// to Settings → Account, which offers to go on or cancel (sync S5, spec
// 3.2). The check reads link_state.json only: no network, no keychain, so it
// costs nothing at start (R4). Desktop imports this after start-up.
import { syncLinkState } from '../api/sync'
import { t } from '../i18n'
import { notifications } from '../stores/notifications.svelte'
import { ui } from '../stores/ui.svelte'
import { openApp } from './menuModel.svelte'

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

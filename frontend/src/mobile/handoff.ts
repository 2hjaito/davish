// A server list scanned from the desktop's QR code (internal/handoff),
// saved and told about. All servers and the empty home screen use it.
import { toUserError } from '../lib/api/errors'
import { handoffImport } from '../lib/api/servers'
import { t } from '../lib/i18n'
import { notifications } from '../lib/stores/notifications.svelte'
import { servers } from '../lib/stores/servers.svelte'

export async function importScanned(data: string): Promise<void> {
  try {
    const added = await handoffImport(data)
    await servers.reload()
    notifications.add({
      id: 'handoff',
      level: 'info',
      title: t.mobile.scanTitle,
      body: added.length ? t.mobile.scanAdded(added.length) : t.mobile.scanNothing,
      serverID: '',
      at: Date.now(),
    })
  } catch (e) {
    notifications.add({
      id: 'handoff',
      level: 'error',
      title: t.mobile.scanTitle,
      body: toUserError(e).message,
      serverID: '',
      at: Date.now(),
    })
  }
}

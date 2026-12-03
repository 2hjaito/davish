// How Files opens a picture in the Viewer. It lives with the Viewer, not in
// lib/wm/intents, so that only Files and the Viewer load it, never the shell's
// first screen.
import { t } from '../../lib/i18n'
import { VIEWER_SIZE } from '../../lib/wm/intents.svelte'
import { wm } from '../../lib/wm/windowManager.svelte'

export interface ViewerRequest {
  serverID: string
  path: string
}

/** Pictures waiting to open in the Viewer; the Viewer app takes them. */
class ViewerRequests {
  list = $state<ViewerRequest[]>([])

  /** Removes and returns the requests for serverID. */
  take(serverID: string): ViewerRequest[] {
    const mine = this.list.filter((r) => r.serverID === serverID)
    if (mine.length > 0) this.list = this.list.filter((r) => r.serverID !== serverID)
    return mine
  }
}

export const viewerRequests = new ViewerRequests()

/** Shows the picture at path in serverID's Viewer window. */
export function openFileInViewer(serverID: string, path: string) {
  viewerRequests.list.push({ serverID, path })
  wm.openOrFocus('viewer', serverID, { title: t.apps.viewer, size: VIEWER_SIZE })
}

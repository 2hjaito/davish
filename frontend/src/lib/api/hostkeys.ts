// Replacing a host key that changed (internal/conn, issue #447). Only the
// dialog that does it imports this, so it stays out of the first screen.
import * as App from '../../../wailsjs/go/app/App'
import type { conn } from '../../../wailsjs/go/models'

export type HostKeyChange = conn.HostKeyChange

/** The key the server presented and the pinned keys a replacement removes. */
export const hostKeyChange = (id: string): Promise<HostKeyChange> => App.HostKeyChange(id)

/**
 * Removes exactly the pinned keys in `old` (as shown) and trusts the new key,
 * then connects. Refused (FS_STALE) if either list changed since it was shown.
 */
export const replaceHostKey = (id: string, fingerprint: string, old: string[]): Promise<void> =>
  App.ReplaceHostKey(id, fingerprint, old)

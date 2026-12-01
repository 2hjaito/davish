// What the Packages app reads. The package manager's inventory and the
// well-known programs are separate reads, so a server with no package
// manager Davish knows (a NAS, #344) still lists its programs.
import { toUserError } from '../../lib/api/errors'
import type { Inventory, ServerApp } from '../../lib/api/packages'

export interface Loaded {
  /** null when the server has none of apt, dnf, yum or apk. */
  inv: Inventory | null
  apps: ServerApp[]
}

export async function loadPackages(
  b: {
    inventory: (serverID: string) => Promise<Inventory>
    apps: (serverID: string) => Promise<ServerApp[]>
  },
  serverID: string,
): Promise<Loaded> {
  const [inv, apps] = await Promise.allSettled([b.inventory(serverID), b.apps(serverID)])
  if (apps.status === 'rejected') throw apps.reason
  if (inv.status === 'fulfilled') return { inv: inv.value, apps: apps.value }
  if (toUserError(inv.reason).code === 'CMD_MISSING') return { inv: null, apps: apps.value }
  throw inv.reason
}

// What the account Davish logs in with may do on each server (ADR 0057,
// step 5b), read once per connection as that account. Linux decides; this
// only lets windows dim what would fail.
import { hasRuntime } from '../api/runtime'
import { usersCaps } from '../api/caps'
import type { Caps } from '../api/users'

class CapsStore {
  /** By server id; absent until read, null when it could not be read. */
  byServer = $state<Record<string, Caps | null>>({})
  #asked = new Set<string>()

  /** The caps of serverID, read the first time a connected server asks. */
  of(serverID: string, connected: boolean): Caps | null | undefined {
    if (!connected) {
      this.forget(serverID)
      return undefined
    }
    if (hasRuntime && !this.#asked.has(serverID)) {
      this.#asked.add(serverID)
      usersCaps(serverID)
        .then((c) => (this.byServer[serverID] = c))
        .catch(() => (this.byServer[serverID] = null))
    }
    return this.byServer[serverID]
  }

  /** Read again on the next ask: a reconnect, or rights changed. */
  forget(serverID: string) {
    if (!this.#asked.has(serverID)) return
    this.#asked.delete(serverID)
    delete this.byServer[serverID]
  }
}

export const caps = new CapsStore()

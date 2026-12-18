// Connecting every server shown in All servers at once (#282, M68): at most
// a few at a time, with a stop, and the ones that need the user said apart.
// The connection itself is the usual one; nothing here decides to trust a
// host key or run a proxy command.

import type { Server } from '../../lib/stores/servers.svelte'

/** How many servers connect at the same time. */
export const CONNECT_LIMIT = 4

/**
 * Runs fn on every item, at most limit at a time, in order. Stops starting
 * new ones once stopped() says so; the ones running finish.
 */
export async function runLimited<T>(
  items: readonly T[],
  limit: number,
  fn: (item: T) => Promise<unknown>,
  stopped: () => boolean = () => false,
): Promise<void> {
  let next = 0
  async function worker() {
    while (next < items.length && !stopped()) {
      const item = items[next++] as T
      try {
        await fn(item)
      } catch {
        // One server failing never holds the others back.
      }
    }
  }
  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, worker))
}

/** Why a server was not tried, or needs the user after it was. */
export type Reason = 'secret' | 'hostKey' | 'proxy' | 'passphrase'

/** Servers left out before trying: a password login with no saved password, which would only fail. */
export function skipReason(s: Server): Reason | null {
  return s.auth === 'password' && !s.hasPassword ? 'secret' : null
}

/** What the user has to do for a server that failed, or null for a plain failure. */
export function needsYou(error: string | undefined): Reason | null {
  switch (error) {
    case 'CONN_HOSTKEY_UNKNOWN':
      return 'hostKey'
    case 'CONN_PROXY_UNCONFIRMED':
      return 'proxy'
    // A password, or a key's passphrase, that is not saved.
    case 'CONN_SECRET_MISSING':
      return 'secret'
    case 'CONN_PASSPHRASE_WRONG':
      return 'passphrase'
  }
  return null
}

/** Where a run stands, for the bar above the servers. */
export interface Progress {
  total: number
  done: number
  connected: number
  failed: number
  /** Servers to see to by hand: id and why. */
  yours: { id: string; reason: Reason }[]
  running: boolean
  stopped: boolean
}

/** The servers a run would connect: shown, and neither up nor on their way.
 * Remote Desktop is left out: it is not an SSH session, and connecting it
 * would start the system client once per server. */
export function toConnect(shown: readonly Server[]): Server[] {
  return shown.filter(
    (s) => s.protocol !== 'rdp' && (s.state === 'disconnected' || s.state === 'failed'),
  )
}

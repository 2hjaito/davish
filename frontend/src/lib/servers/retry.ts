// Which failed connections a phone tries again when its network changes
// (#668): those that failed for the network, not those that need the
// person (an unknown or changed host key, a wrong or missing key, password
// or passphrase), which would only fail again.
import type { ConnState } from '../api/servers'

const NETWORK = new Set([
  'CONN_UNREACHABLE',
  'CONN_NOT_CONNECTED',
  'CONN_LOGIN_CHECK_TIMEOUT',
  'CONN_CONTROL_SOCKET',
])

/** The ids of failed servers worth connecting again on a new network. */
export function retryOnNetwork(
  list: { id: string; state?: ConnState; error?: string }[],
): string[] {
  return list
    .filter((s) => s.state === 'failed' && (!s.error || NETWORK.has(s.error)))
    .map((s) => s.id)
}

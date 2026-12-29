import type { Server } from '../stores/servers.svelte'

/** What the connection error dialog shows for a CONN_HOSTKEY_OPENSSH refusal. */
export interface OpenSSHHelp {
  /** Ready-to-copy ssh-keygen -R line; empty when none applies. */
  command: string
  /** OpenSSH marked the key @revoked: do not offer a removal command. */
  revoked: boolean
}

/**
 * The OpenSSH help for a failed server, or null when the failure is something
 * else. A mismatch carries the removal command; a revocation does not.
 */
export function opensshHelp(
  srv: Pick<Server, 'error' | 'removeCommand'> & { hostKeyRevoked?: boolean },
): OpenSSHHelp | null {
  if (srv.error !== 'CONN_HOSTKEY_OPENSSH') return null
  const revoked = !!srv.hostKeyRevoked
  return { command: revoked ? '' : (srv.removeCommand ?? ''), revoked }
}

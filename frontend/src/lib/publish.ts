// What a running service can be put behind nginx with: the upstream a new
// site proxies to, from the Ports and Docker apps.

/** Addresses a socket listens on everywhere, or on this host only. */
const ANY = new Set(['0.0.0.0', '::', '*', '[::]', ''])

/**
 * The upstream for a socket on addr:port: 127.0.0.1 when it listens on all
 * addresses or on loopback, its own address otherwise.
 */
export function upstreamFor(addr: string, port: number): string {
  const a = addr.replace(/^\[|\]$/g, '')
  if (ANY.has(addr) || ANY.has(a) || a.startsWith('127.') || a === '::1') return `127.0.0.1:${port}`
  return a.includes(':') ? `[${a}]:${port}` : `${a}:${port}`
}

/** Ports a web site already uses, or that are never proxied. */
const WEB = new Set([80, 443])

/** Whether a listening port is worth offering as a new site's upstream. */
export function canPublish(p: { port: number; process?: string }, sshPort: number): boolean {
  if (WEB.has(p.port) || p.port === sshPort) return false
  // nginx itself, or another web server, is the front, not what it serves.
  return !/^(nginx|apache2?|httpd|caddy|traefik|haproxy)$/.test(p.process ?? '')
}

/**
 * The TCP host ports a container publishes, from inspect lines such as
 * "0.0.0.0:8080→80/tcp" or ":::8080→80/tcp", in order, without repeats.
 */
export function hostPorts(lines: readonly string[]): number[] {
  const out: number[] = []
  for (const line of lines) {
    const [host, inner] = line.split('→')
    if (!host || !inner?.endsWith('/tcp')) continue
    const n = Number(host.slice(host.lastIndexOf(':') + 1))
    if (Number.isInteger(n) && n > 0 && n < 65536 && !out.includes(n)) out.push(n)
  }
  return out
}

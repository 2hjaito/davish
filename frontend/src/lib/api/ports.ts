// Typed wrappers for the port and tunnel bindings (internal/app/ports.go).
import * as App from '../../../wailsjs/go/app/App'

/** One listening TCP socket on the server. */
export interface Port {
  addr: string
  port: number
  /** Empty when the socket is another user's and Davish is not root. */
  process?: string
  pid?: number
  /** The container docker-proxy publishes the port for. */
  container?: string
  loopback: boolean
  /** Reachable from the Internet, given ufw and docker. */
  exposed: 'yes' | 'no' | 'unknown'
}

/** What ufw lets in. */
export interface Firewall {
  state: 'none' | 'inactive' | 'active' | 'unknown'
  defaultAllow: boolean
}

export interface PortList {
  ports: Port[]
  root: boolean
  firewall: Firewall
  /** The read as the user left something out: another user's process, ufw. */
  needsRoot?: boolean
  /** This user may read again as root, now or with a password. */
  canSudo?: boolean
  /** The whole read as root, for the prompt to show. */
  sudoRead?: string
}

/** A server port forwarded to 127.0.0.1:localPort on this machine. */
export interface Tunnel {
  id: string
  serverID: string
  remoteHost: string
  remotePort: number
  localPort: number
  /** The port was taken here, so another was used. */
  moved: boolean
  hostHeader?: string
  conns: number
}

export const portsList = (serverID: string): Promise<PortList> =>
  App.PortsList(serverID) as Promise<PortList>

export const portsListAsRoot = (serverID: string): Promise<PortList> =>
  App.PortsListAsRoot(serverID) as Promise<PortList>

export const portsProbe = (
  serverID: string,
  host: string,
  port: number,
  hostHeader: string,
): Promise<string> => App.PortsProbe(serverID, host, port, hostHeader)

export const tunnelStart = (
  serverID: string,
  host: string,
  port: number,
  hostHeader: string,
): Promise<Tunnel> => App.TunnelStart(serverID, host, port, hostHeader)

export const tunnelStop = (id: string): Promise<void> => App.TunnelStop(id)
export const tunnelList = (): Promise<Tunnel[]> => App.TunnelList()

/** A server port opened in the Browser app (.claude/docs/adr/0008-in-app-browser.md). */
export interface Site {
  serverID: string
  remotePort: number
  localPort: number
  /** The proxy's address: 127.0.0.1:<port>, or s<id>.localhost:<port> when external. */
  host: string
  /** Must be in the first URL the frame loads; when external, it works once. */
  token: string
  /** Pages open in the user's browser, never in a frame (Linux; ADR 0008). */
  external: boolean
}

export const browserOpen = (serverID: string, port: number): Promise<Site> =>
  App.BrowserOpen(serverID, port)
export const browserSites = (): Promise<Site[]> => App.BrowserSites()

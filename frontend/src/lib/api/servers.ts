// Typed wrappers for the server and connection bindings (internal/app/servers.go).
import * as App from '../../../wailsjs/go/app/App'
import type { app } from '../../../wailsjs/go/models'

export type AuthMethod = 'agent' | 'key' | 'password'
export type ConnState = 'disconnected' | 'connecting' | 'connected' | 'reconnecting' | 'failed'

/** The operating system of a server; 'unknown' until it has answered. */
export type Platform = 'linux' | 'windows' | 'darwin' | 'unknown'

/** A saved server as Go reports it: never a secret, only whether one is stored. */
export interface ServerInfo {
  id: string
  name: string
  host: string
  port: number
  user: string
  auth: AuthMethod
  keyPath?: string
  color?: string
  /** Short environment label (local, staging, prod…), tinted by `color`. */
  tag?: string
  /** The folder it is listed under in All servers (one level). */
  group?: string
  jumpID?: string
  /** ssh ProxyCommand: its stdin/stdout carry the connection, '' when none. */
  proxyCommand?: string
  controlPath?: string
  /** Logo key of the system it runs, found when it connects (internal/platform/distro.go). */
  distro?: string
  hasPassword: boolean
  hasPassphrase: boolean
  state: ConnState
}

/** What the add/edit dialog sends; empty password/passphrase keeps the stored one. */
export interface ServerDraft {
  id: string
  name: string
  host: string
  port: number
  user: string
  auth: AuthMethod
  keyPath: string
  color: string
  tag: string
  group: string
  jumpID: string
  proxyCommand: string
  /** The user typed or changed the proxy command here, which makes it theirs to run (ADR 0031). */
  proxyTyped?: boolean
  controlPath: string
  password: string
  passphrase: string
}

function info(v: app.ServerView): ServerInfo {
  return { ...v, auth: v.auth as AuthMethod, state: v.state as ConnState }
}

export async function listServers(): Promise<ServerInfo[]> {
  return (await App.ListServers()).map(info)
}

export async function saveServer(draft: ServerDraft): Promise<ServerInfo> {
  return info(await App.SaveServer(draft as app.ServerInput))
}

/** A concrete Host from ~/.ssh/config, as the import dialog lists it. */
export interface ConfigHost {
  alias: string
  hostName: string
  user: string
  port: number
  identityFile?: string
  proxyJump?: string
  proxyCommand?: string
  exists: boolean
}

export const listConfigHosts = (): Promise<ConfigHost[]> => App.SSHConfigHosts()

export async function importConfigHosts(aliases: string[]): Promise<ServerInfo[]> {
  return (await App.ImportSSHHosts(aliases)).map(info)
}

/** Why an inventory host is skipped, or what of it is left out (internal/ansibleinv). */
export interface InventoryIssue {
  code: 'connection' | 'jinja' | 'vault' | 'port' | 'range' | 'password' | 'sshArgs'
  /** The variable or value concerned; never a secret. */
  detail?: string
}

/** A host of an Ansible inventory, as the import dialog lists it. */
export interface InventoryHost {
  name: string
  groups: string[]
  address: string
  user: string
  port: number
  keyFile?: string
  proxyJump?: string
  notes?: InventoryIssue[]
  exists: boolean
}

export interface InventorySkipped {
  name: string
  groups: string[]
  issue: InventoryIssue
}

export interface InventoryListing {
  path: string
  hosts: InventoryHost[]
  skipped: InventorySkipped[]
  groups: string[]
}

/** The inventory Ansible would use on this machine, '' when none. */
export const defaultInventory = (): Promise<string> => App.AnsibleDefaultInventory()

/** Asks for an inventory file; '' when canceled. */
export const pickInventory = (title: string): Promise<string> => App.AnsiblePickInventory(title)

export const listInventory = async (path: string): Promise<InventoryListing> =>
  (await App.AnsibleInventoryHosts(path)) as InventoryListing

export async function importInventoryHosts(path: string, names: string[]): Promise<ServerInfo[]> {
  return (await App.ImportAnsibleHosts(path, names)).map(info)
}

/** A PuTTY session, as the import dialog lists it (internal/puttyimport). */
export interface PuttySession {
  name: string
  address: string
  user: string
  port: number
  keyFile?: string
  /** What was left out: its proxy, its port forwardings, a key file that is not there. */
  notes?: ('proxy' | 'tunnel' | 'keyMissing')[]
  exists: boolean
}

export interface PuttyListing {
  sessions: PuttySession[]
  skipped: { name: string; reason: 'protocol' | 'noHost' }[]
}

/** PuTTY's saved sessions on this computer; only read (#271). */
export const listPutty = async (): Promise<PuttyListing> =>
  (await App.PuttySessions()) as PuttyListing

export async function importPutty(names: string[]): Promise<ServerInfo[]> {
  return (await App.ImportPuttySessions(names)).map(info)
}

/** A FinalShell connection, as the import dialog lists it (internal/hostimport). */
export interface FinalShellSession {
  /** FinalShell's own id: names repeat across folders. */
  id: string
  name: string
  /** Its folder, nested ones joined with " / "; saved as the server's group. */
  group?: string
  address: string
  user: string
  port: number
  /** Logs in with a password, asked for when it connects. */
  password?: boolean
  /** What was left out: the saved password, a key kept inside FinalShell. */
  notes?: ('password' | 'keyInApp')[]
  exists: boolean
}

export interface FinalShellListing {
  /** The folder read, "" when FinalShell was not found. */
  dir: string
  sessions: FinalShellSession[]
  skipped: { name: string; reason: 'protocol' | 'noHost' }[]
}

/** FinalShell's connections in dir ("" for its usual place); only read. */
export const listFinalShell = async (dir: string): Promise<FinalShellListing> =>
  (await App.FinalShellSessions(dir)) as FinalShellListing

export const pickFinalShellFolder = (title: string): Promise<string> =>
  App.FinalShellPickFolder(title)

export async function importFinalShell(dir: string, ids: string[]): Promise<ServerInfo[]> {
  return (await App.ImportFinalShellSessions(dir, ids)).map(info)
}

export const deleteServer = (id: string): Promise<void> => App.DeleteServer(id)
export const reorderServers = (ids: string[]): Promise<void> => App.ReorderServers(ids)
export const connect = (id: string): Promise<void> => App.Connect(id)

/** What a server's proxy command will run, for the user to confirm (ADR 0031). */
export interface ProxyPlan {
  /** The line the shell gets, tokens expanded. */
  command: string
  /** What a confirmation covers: a command that changed is asked about again. */
  hash: string
}

export const serverProxyPlan = (id: string): Promise<ProxyPlan> => App.ServerProxyPlan(id)
export const confirmServerProxy = (id: string, hash: string): Promise<void> =>
  App.ConfirmServerProxy(id, hash)
export const disconnect = (id: string): Promise<void> => App.Disconnect(id)
export const acceptHostKey = (id: string, fingerprint: string): Promise<void> =>
  App.AcceptHostKey(id, fingerprint)

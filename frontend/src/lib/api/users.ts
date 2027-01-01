// Typed wrappers for the Users bindings (internal/app/users*.go, ADR 0057):
// a server's Linux accounts with a fixed SSH key, and what each may do.
import * as App from '../../../wailsjs/go/app/App'

export interface Plan {
  command: string
  terminal: string
}

/** A person's account (internal/users.User). */
export interface User {
  name: string
  uid: number
  home: string
  shell: string
  groups: string[]
  /** Keys in authorized_keys; -1 when unreadable or a link. */
  keys: number
  locked: boolean
  /** YYYY-MM-DD, '' for never. */
  expires: string
  davish: boolean
  /** Whether sshd lets it in. */
  login: 'yes' | 'no' | 'unknown'
}

export interface Listing {
  users: User[]
  allowUsers: string[]
  allowGroups: string[]
}

export interface Spec {
  name: string
  key: string
  expires: string
}

export interface FolderGrant {
  path: string
  write: boolean
}

export type ServiceAction = 'start' | 'stop' | 'restart' | 'reload'

export interface ServiceGrant {
  unit: string
  actions: ServiceAction[]
}

/** What an account may do to one Docker container, by sudo (ADR 0060). */
export type ContainerAction = 'logs' | 'start' | 'stop' | 'restart'

export interface ContainerGrant {
  name: string
  actions: ContainerAction[]
}

export interface Grants {
  folders: FolderGrant[]
  services: ServiceGrant[]
  containers: ContainerGrant[]
  nginx: boolean
  docker: boolean
  journal: boolean
  sudo: boolean
  cron: boolean
}

export interface Current {
  grants: Grants
  opened: string[]
  has: string[]
  foreign: boolean
}

export interface GrantPlan {
  change: { add: string[] | null; remove: string[] | null }
  plan: Plan
}

export interface Removal {
  name: string
  home: string
  homeFiles: number
  homeBytes: number
  processes: string[]
  crontab: boolean
  grants: Grants
  elsewhere: string[]
  more: boolean
  davish: boolean
}

const as = <T>(p: Promise<unknown>) => p as Promise<T>

export const usersList = (serverID: string) => as<Listing>(App.UsersList(serverID))
export const usersPlanCreate = (serverID: string, spec: Spec) =>
  as<Plan>(App.UsersPlanCreate(serverID, spec as never))
export const usersCreate = (serverID: string, spec: Spec, command: string): Promise<void> =>
  App.UsersCreate(serverID, spec as never, command)
export const usersReadGrants = (serverID: string, name: string) =>
  as<Current>(App.UsersReadGrants(serverID, name))
export const usersPlanGrants = (serverID: string, name: string, want: Grants) =>
  as<GrantPlan>(App.UsersPlanGrants(serverID, name, want as never))
export const usersApplyGrants = (
  serverID: string,
  name: string,
  want: Grants,
  command: string,
): Promise<void> => App.UsersApplyGrants(serverID, name, want as never, command)
export const usersReadRemoval = (serverID: string, name: string) =>
  as<Removal>(App.UsersReadRemoval(serverID, name))
export const usersPlanRemove = (serverID: string, name: string, dropHome: boolean) =>
  as<Plan>(App.UsersPlanRemove(serverID, name, dropHome))
export const usersRemove = (
  serverID: string,
  name: string,
  dropHome: boolean,
  command: string,
): Promise<string> => App.UsersRemove(serverID, name, dropHome, command)

// ---------- invitations (ADR 0057 §3) ----------

export interface AccountInvited {
  text: string
  /** davish://account/#…, what the QR code and the email carry. */
  link: string
}

export interface AccountAsk {
  id: string
  invite: string
  server: string
  user: string
  key: string
  member: string
  name: string
  expires: number
}

export interface AccountAskView {
  ask: AccountAsk
  /** The 12 digits both sides compare. */
  safety: string
  serverName: string
  fingerprint: string
}

export interface AccountInvite {
  id: string
  server: string
  name: string
  host: string
  port: number
  user: string
  owner: string
  ownerName: string
  expires: number
}

export interface AccountInviteView {
  invite: AccountInvite
  safety: string
}

export interface Approved {
  reply: string
  sent: boolean
}

export interface Joined {
  server: { id: string; name: string }
  asked: { request: string; sent: boolean }
  key: { name: string; path: string; fingerprint: string }
}

export const usersInvite = (serverID: string, user: string, ownerName: string) =>
  as<AccountInvited>(App.UsersInvite(serverID, user, ownerName))
export const usersQR = (link: string): Promise<string> => App.UsersQR(link)
export const usersPendingRequests = (): Promise<string[]> => App.UsersPendingRequests()
export const usersOpenRequest = (text: string) => as<AccountAskView>(App.UsersOpenRequest(text))
export const usersPlanApprove = (text: string) => as<Plan>(App.UsersPlanApprove(text))
export const usersApprove = (text: string, command: string) =>
  as<Approved>(App.UsersApprove(text, command))
export const usersPreviewInvite = (text: string) =>
  as<AccountInviteView>(App.UsersPreviewInvite(text))
export const usersAcceptInvite = (text: string, name: string) =>
  as<Joined>(App.UsersAcceptInvite(text, name))
export const usersAnswer = (localID: string, text: string): Promise<void> =>
  App.UsersAnswer(localID, text)
export const usersJoins = () => as<Record<string, boolean>>(App.UsersJoins())

// ---------- what the login account may do (step 5b) ----------

export type Sudo = 'all' | 'some' | 'unknown' | 'none'

export interface Caps {
  root: boolean
  groups: string[]
  sudo: Sudo
  /** What sudo allows when sudo is 'some', as sudo -l prints it. */
  commands: string[]
  podman: boolean
}

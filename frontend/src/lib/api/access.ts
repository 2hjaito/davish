// Typed wrappers for the Davish Access bindings (internal/app/access.go,
// ADR 0051): time-limited, view-only logins by SSH certificate.
import * as App from '../../../wailsjs/go/app/App'

export interface Plan {
  command: string
  terminal: string
}

/** What the server does now (internal/access.Status). */
export interface AccessStatus {
  ours: boolean
  allowUsers: boolean
  version: string
  users: string[]
  badModes: string[]
  skew: number
  cas: string[]
  /** noInclude, oldSSH, caExists, allowGroups, denied, users, symlink, noKeygen */
  blocked: string[]
  /** The access groups Davish set up on the server (ADR 0054). */
  groups: GroupState[]
}

/** An access group as the server has it. */
export interface GroupState {
  name: string
  members: string[]
  folders: string[]
}

/** An access group as this device keeps it: folders by server id. */
export interface GroupTemplate {
  name: string
  journal: boolean
  servers: Record<string, string[]>
}

export interface GroupSpec {
  name: string
  folders: string[]
}

export interface GroupPlan {
  setUp: Plan
  remove: Plan
  list: Plan
}

export interface GroupChange {
  plan: Plan
  old: string[]
  added: string[]
  dropped: string[]
  members: string[]
}

export interface GroupRemoval {
  group: boolean
  members: string[]
  folders: string[]
}

export interface ServerView {
  status: AccessStatus
  plan: { setup: Plan; remove: Plan; dropIn: string }
  mine: boolean
  root: boolean
}

export interface Scan {
  secrets: string[]
  homes: string[]
  hidepid: boolean
  acl: boolean
}

export interface UserSpec {
  name: string
  server?: string
  folders: string[]
  journal: boolean
  /** RFC 3339, or the zero time for none. */
  expires: string
  /** The access group to join, '' for none. */
  group?: string
}

export interface UserPlan {
  create: Plan
  remove: Plan
  list: Plan
}

export interface Removal {
  account: boolean
  principal: boolean
  folders: string[]
  processes: string[]
  deny: string[]
  limits: boolean
  home: '' | 'plain' | 'used'
}

export interface Ask {
  id: string
  server: string
  user: string
  key: string
  seconds: number
  reason: string
  member: string
  name: string
  expires: number
  account?: string
  box?: string
}

export interface Member {
  identity: string
  fingerprint: string
  name: string
  pinned: string
  account?: string
  box?: string
  /** The access group it joined by invitation, and its access user per server id. */
  group?: string
  users?: Record<string, string>
}

export interface AskView {
  ask: Ask
  safety: string
  known: boolean
  member: Member
  serverName: string
  policy: { Principal: string; KeyID: string; ValidAfter: string; ValidBefore: string }
}

export interface Issued {
  time: string
  member: string
  memberName: string
  server: string
  user: string
  expires: string
  reason: string
  /** A 64-bit number, as a decimal string. */
  serial: string
  request: string
  revoked?: boolean
}

export interface Login {
  time: string
  user: string
  from: string
  keyId: string
  /** A 64-bit number, as a decimal string. */
  serial: string
}

export interface Invite {
  server: string
  name: string
  host: string
  port: number
  user: string
  hostKey: string
  cas: string[]
  owner: string
  ownerName: string
  expires: number
}

export interface InviteView {
  invite: Invite
  safety: string
}

export interface Grant {
  user: string
  principal: string
  expires: string
  /** A 64-bit number, as a decimal string. */
  serial: string
}

/** The zero time Go sends for "none". */
export const NO_TIME = '0001-01-01T00:00:00Z'

const call = <T>(p: Promise<unknown>) => p as Promise<T>

export const accessView = (serverID: string) => call<ServerView>(App.AccessView(serverID))
export const accessSetup = (serverID: string, command: string) => App.AccessSetup(serverID, command)
export const accessRemoveSetup = (serverID: string, command: string) =>
  App.AccessRemoveSetup(serverID, command)
export const accessScan = (serverID: string) => call<Scan>(App.AccessScan(serverID))
export const accessPlanUser = (serverID: string, spec: UserSpec) =>
  call<UserPlan>(App.AccessPlanUser(serverID, spec as never))
export const accessCreateUser = (serverID: string, spec: UserSpec, command: string) =>
  App.AccessCreateUser(serverID, spec as never, command)
export const accessListRemoval = (serverID: string, name: string) =>
  call<Removal>(App.AccessListRemoval(serverID, name))
export const accessRemoveUser = (serverID: string, name: string, command: string) =>
  App.AccessRemoveUser(serverID, name, command)
export const accessInvite = (serverID: string, user: string, ownerName: string) =>
  App.AccessInvite(serverID, user, ownerName)
export const accessOpenRequest = (text: string) => call<AskView>(App.AccessOpenRequest(text))
export const accessPin = (identity: string, name: string, account: string, box: string) =>
  call<Member>(App.AccessPin(identity, name, account, box))
export const accessUnpin = (fingerprint: string) => App.AccessUnpin(fingerprint)
export const accessMembers = () => call<Member[]>(App.AccessMembers())
export const accessApprove = (text: string) =>
  call<{ reply: string; sent: boolean }>(App.AccessApprove(text))
export const accessLog = () => call<Issued[]>(App.AccessLog())
export const accessPlanRevoke = (serverID: string, user: string, serials: string[]) =>
  call<Plan>(App.AccessPlanRevoke(serverID, user, serials))
export const accessRevoke = (serverID: string, user: string, serials: string[], command: string) =>
  App.AccessRevoke(serverID, user, serials, command)
export const accessLogins = (serverID: string) => call<Login[]>(App.AccessLogins(serverID))
export const accessPreviewInvite = (text: string) => call<InviteView>(App.AccessPreviewInvite(text))
export const accessAcceptInvite = (text: string) => App.AccessAcceptInvite(text)
export const accessAsk = (serverID: string, minutes: number, reason: string, name: string) =>
  call<{ request: string; sent: boolean }>(App.AccessAsk(serverID, minutes, reason, name))
export const accessAnswer = (serverID: string, text: string) =>
  call<Grant>(App.AccessAnswer(serverID, text))
export const accessGrant = (serverID: string) => call<Grant>(App.AccessGrant(serverID))
export const accessQR = (text: string) => App.AccessQR(text)
export const accessPending = () => call<string[]>(App.AccessPending())
/** What one look at the account mailbox found ("access:inbox" too). */
export interface Inbox {
  requests: number
  granted: string[]
  lists: number
  joins: number
  offers: number
}
export const accessCheckInbox = () => call<Inbox>(App.AccessCheckInbox())

export interface SharedServer {
  name: string
  host: string
  port: number
  user: string
  hostKey?: string
  group?: string
}
export interface SharedCommand {
  name: string
  command: string
  tags?: string[]
}
export interface Shared {
  owner: string
  list: { ownerName: string; servers: SharedServer[]; commands: SharedCommand[] }
}
export const accessShare = (
  members: string[],
  serverIDs: string[],
  commands: SharedCommand[],
  ownerName: string,
) => call<string[]>(App.AccessShare(members, serverIDs, commands as never, ownerName))
export const accessShared = () => call<Shared[]>(App.AccessShared())
export const accessAddShared = (owner: string, index: number) => App.AccessAddShared(owner, index)
export const accessGroups = () => call<GroupTemplate[]>(App.AccessGroups())
export const accessSaveGroup = (name: string, journal: boolean) =>
  call<GroupTemplate>(App.AccessSaveGroup(name, journal))
export const accessDeleteGroup = (name: string) => App.AccessDeleteGroup(name)
export const accessPlanGroup = (serverID: string, spec: GroupSpec) =>
  call<GroupPlan>(App.AccessPlanGroup(serverID, spec as never))
export const accessSetUpGroup = (serverID: string, spec: GroupSpec, command: string) =>
  App.AccessSetUpGroup(serverID, spec as never, command)
export const accessPlanGroupChange = (serverID: string, spec: GroupSpec) =>
  call<GroupChange>(App.AccessPlanGroupChange(serverID, spec as never))
export const accessChangeGroup = (
  serverID: string,
  spec: GroupSpec,
  old: string[],
  command: string,
) => App.AccessChangeGroup(serverID, spec as never, old, command)
export const accessListGroupRemoval = (serverID: string, name: string) =>
  call<GroupRemoval>(App.AccessListGroupRemoval(serverID, name))
export const accessRemoveGroup = (serverID: string, name: string, command: string) =>
  App.AccessRemoveGroup(serverID, name, command)

/** A group invitation (ADR 0054): as text for a QR code and as a link. */
export interface GroupInvited {
  text: string
  link: string
  expires: number
}

export interface GroupInvite {
  id: string
  group: string
  person: string
  owner: string
  ownerName: string
  expires: number
}

export interface Join {
  id: string
  invite: string
  group: string
  member: string
  name: string
}

export interface JoinView {
  join: Join
  person: string
  safety: string
  known: boolean
}

export const accessInviteToGroup = (
  group: string,
  person: string,
  ownerName: string,
  days: number,
) => call<GroupInvited>(App.AccessInviteToGroup(group, person, ownerName, days))
export const accessPendingJoins = () => call<string[]>(App.AccessPendingJoins())
export const accessOpenJoin = (text: string) => call<JoinView>(App.AccessOpenJoin(text))
export const accessMatchJoin = (text: string) => call<Member>(App.AccessMatchJoin(text))
export const accessApproveJoin = (text: string) => call<Member>(App.AccessApproveJoin(text))
export const accessSendInvite = (
  serverID: string,
  user: string,
  fingerprint: string,
  ownerName: string,
) =>
  call<{ request: string; sent: boolean }>(
    App.AccessSendInvite(serverID, user, fingerprint, ownerName),
  )
export const accessPreviewGroupInvite = (text: string) =>
  call<{ invite: GroupInvite; safety: string }>(App.AccessPreviewGroupInvite(text))
export const accessJoinGroup = (text: string, name: string) =>
  call<{ request: string; sent: boolean }>(App.AccessJoinGroup(text, name))
export const accessOffers = () => call<string[]>(App.AccessOffers())
export const accessDropOffer = (text: string) => App.AccessDropOffer(text)

/** A waiting request as the owner's list shows it (ADR 0054, step 4). */
export interface PendingView {
  text: string
  view: AskView
  group?: string
  /** Why it cannot be approved as it is. */
  error?: string
}

/** One request of a batch approval. */
export interface ApproveResult {
  text: string
  reply?: string
  sent?: boolean
  error?: string
}

export const accessPendingViews = () => call<PendingView[]>(App.AccessPendingViews())
export const accessApproveMany = (texts: string[]) =>
  call<ApproveResult[]>(App.AccessApproveMany(texts))

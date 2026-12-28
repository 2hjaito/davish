// Sample data for the browser preview and demo mode: nothing connects.
import type {
  AskView,
  Grant,
  GroupChange,
  GroupInvite,
  JoinView,
  PendingView,
  GroupRemoval,
  InviteView,
  Issued,
  Login,
  Member,
  Removal,
  Scan,
  ServerView,
  Shared,
  UserPlan,
} from '../../lib/api/access'

const ca = 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGnK0demoCAkeyForPreviewOnly0000000000000'
const hours = (h: number) => new Date(Date.now() + h * 3600_000).toISOString()

const users = ['davish-intern']

export const view = async (): Promise<ServerView> => ({
  status: {
    ours: true,
    allowUsers: false,
    version: '9.6',
    users: [...users],
    badModes: [],
    skew: 1,
    cas: [ca],
    blocked: [],
    groups: [{ name: 'davish-g-intern', members: [...users], folders: ['/var/www/shop/logs'] }],
  },
  plan: {
    setup: { command: "sudo -n sh -c '…'", terminal: "sudo sh -c '…'" },
    remove: { command: "sudo -n sh -c '…'", terminal: "sudo sh -c '…'" },
    dropIn:
      '# Davish Access (docs/access-spec.md).\nTrustedUserCAKeys /etc/ssh/davish/ca.pub\nAuthorizedPrincipalsFile /etc/ssh/davish/principals/%u\nRevokedKeys /etc/ssh/davish/revoked.krl\n\nMatch User davish-*\n    AuthorizedKeysFile none\n    PasswordAuthentication no\n    AllowTcpForwarding no\n',
  },
  mine: true,
  root: false,
})

export const logins = async (): Promise<Login[]> => [
  {
    time: '2026-12-27T09:12:03+0700',
    user: 'davish-intern',
    from: '198.51.100.24',
    keyId: 'davish:SHA256:demo:1',
    serial: '1',
  },
  {
    time: '2026-12-26T15:40:51+0700',
    user: 'davish-intern',
    from: '198.51.100.24',
    keyId: 'davish:SHA256:demo:2',
    serial: '2',
  },
]

export const scan = async (): Promise<Scan> => ({
  secrets: ['/var/www/shop/.env', '/srv/backup/db.sqlite'],
  homes: ['/home/deploy'],
  hidepid: false,
  acl: true,
})

const plan: UserPlan = {
  create: { command: "sudo -n sh -c 'useradd … davish-intern …'", terminal: "sudo sh -c '…'" },
  remove: {
    command: "sudo -n sh -c 'pkill -KILL -u davish-intern; … userdel davish-intern'",
    terminal: "sudo sh -c '…'",
  },
  list: { command: "sudo -n sh -c '…'", terminal: "sudo sh -c '…'" },
}
export const planUser = async (): Promise<UserPlan> => plan

export const removal = async (): Promise<Removal> => ({
  account: true,
  principal: true,
  folders: ['/var/www/shop/logs'],
  processes: ['2211 bash'],
  deny: ['/etc/cron.deny'],
  limits: true,
  home: 'plain',
})

export const askView = async (): Promise<AskView> => ({
  ask: {
    id: '00112233445566778899aabbccddeeff',
    server: 'dangth-vps',
    user: 'davish-intern',
    key: 'ssh-ed25519 AAAA…',
    seconds: 7200,
    reason: 'Read the nginx logs for the checkout bug',
    member: 'ssh-ed25519 AAAA…',
    name: 'An (intern)',
    expires: Math.floor(Date.now() / 1000) + 600,
  },
  safety: '4821 0937 5512',
  known: false,
  member: { identity: '', fingerprint: '', name: '', pinned: '' },
  serverName: 'dangth-vps',
  policy: {
    Principal: 'davish-intern@dangth-vps',
    KeyID: '',
    ValidAfter: hours(0),
    ValidBefore: hours(2),
  },
})

export const log = async (): Promise<Issued[]> => [
  {
    time: hours(-0.2),
    member: 'SHA256:demo',
    memberName: 'An (intern)',
    server: 'dangth-vps',
    user: 'davish-intern',
    expires: hours(1.8),
    reason: 'Read the nginx logs',
    serial: '9007199254740993',
    request: 'a',
  },
  {
    time: hours(-26),
    member: 'SHA256:demo',
    memberName: 'An (intern)',
    server: 'dangth-vps',
    user: 'davish-intern',
    expires: hours(-25),
    reason: 'Monitor during the deploy',
    serial: '42',
    request: 'b',
  },
]

export const members = async (): Promise<Member[]> => [
  { identity: '', fingerprint: 'SHA256:q3Lb0Demo7xYz', name: 'An (intern)', pinned: hours(-48) },
  {
    identity: '',
    fingerprint: 'SHA256:b7Kp2Demo',
    name: 'Binh',
    pinned: hours(-2),
    group: 'davish-g-intern',
  },
]

export const invitePreview = async (): Promise<InviteView> => ({
  invite: {
    server: 'dangth-vps',
    name: 'shop-web',
    host: '203.0.113.7',
    port: 22,
    user: 'davish-intern',
    hostKey: '',
    cas: [ca],
    owner: '',
    ownerName: 'Dang',
    expires: 0,
  },
  safety: '4821 0937 5512',
})

export const grant = async (): Promise<Grant> => ({
  user: 'davish-intern',
  principal: '',
  expires: hours(1.5),
  serial: '9',
})

export const text = async (kind: string) => `DAVISH-ACCESS1:${kind}.eyJkZW1vIjp0cnVlfQ.c2lnbmF0dXJl`
export const nothing = async () => {}

export const shared = async (): Promise<Shared[]> => [
  {
    owner: 'SHA256:ownerDemo',
    list: {
      ownerName: 'Dang',
      servers: [
        { name: 'shop-db', host: '198.51.100.9', port: 22, user: 'deploy' },
        { name: 'shop-web', host: '203.0.113.7', port: 22, user: 'deploy' },
      ],
      commands: [{ name: 'Nginx errors', command: 'sudo tail -n 100 /var/log/nginx/error.log' }],
    },
  },
]

export const groupChange = async (): Promise<GroupChange> => ({
  plan: plan.create,
  old: ['/var/www/shop/logs'],
  added: ['/var/www/shop/public'],
  dropped: ['/var/www/shop/logs'],
  members: [...users],
})

export const groupRemoval = async (): Promise<GroupRemoval> => ({
  group: true,
  members: [...users],
  folders: ['/var/www/shop/logs'],
})

export const joinView = async (): Promise<JoinView> => ({
  join: { id: 'j1', invite: 'i1', group: 'davish-g-intern', member: ca, name: 'An Nguyen' },
  person: 'An',
  safety: '4821 0937 5512',
  known: false,
})

export const groupInvitePreview = async (): Promise<{ invite: GroupInvite; safety: string }> => ({
  invite: {
    id: 'i1',
    group: 'davish-g-intern',
    person: 'An',
    owner: ca,
    ownerName: 'Dang',
    expires: 0,
  },
  safety: '4821 0937 5512',
})

export const pendingViews = async (): Promise<PendingView[]> => {
  const one = await askView()
  return [
    { text: 'DAVISH-ACCESS1:request.a.1', view: { ...one, known: true }, group: 'davish-g-intern' },
    {
      text: 'DAVISH-ACCESS1:request.a.2',
      view: { ...one, ask: { ...one.ask, name: 'Binh', reason: 'Check the deploy' }, known: true },
      group: 'davish-g-intern',
    },
    {
      text: 'DAVISH-ACCESS1:request.a.3',
      view: { ...one, ask: { ...one.ask, name: 'Chi' }, known: false },
    },
  ]
}

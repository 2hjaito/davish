// Sample accounts for the plain browser preview and the demo.
import type {
  AccountAskView,
  AccountInviteView,
  AccountInvited,
  Approved,
  Current,
  GrantPlan,
  Grants,
  Joined,
  Listing,
  Plan,
  Removal,
} from '../../lib/api/users'
import { noGrants } from './model'

const wait = () => new Promise((r) => setTimeout(r, 200))

const grants: Record<string, Grants> = {
  hood: {
    ...noGrants(),
    folders: [
      { path: '/srv/shop/uploads', write: true },
      { path: '/var/www/shop', write: false },
    ],
    services: [{ unit: 'shop-api.service', actions: ['restart'] }],
    containers: [
      { name: 'shop-web', actions: ['logs', 'restart'] },
      { name: 'shop-worker', actions: ['logs'] },
    ],
    nginx: true,
  },
  mai: { ...noGrants(), journal: true, cron: true },
  deploy: { ...noGrants(), docker: true },
}

export async function list(): Promise<Listing> {
  await wait()
  return {
    users: [
      {
        name: 'dangth',
        uid: 1000,
        home: '/home/dangth',
        shell: '/bin/zsh',
        groups: ['dangth', 'sudo', 'docker'],
        keys: 2,
        locked: false,
        expires: '',
        davish: false,
        login: 'yes',
      },
      {
        name: 'hood',
        uid: 1003,
        home: '/home/hood',
        shell: '/bin/bash',
        groups: ['hood', 'davish-users'],
        keys: 1,
        locked: true,
        expires: '2027-03-31',
        davish: true,
        login: 'yes',
      },
      {
        name: 'mai',
        uid: 1004,
        home: '/home/mai',
        shell: '/bin/bash',
        groups: ['mai', 'davish-users', 'systemd-journal'],
        keys: 1,
        locked: true,
        expires: '',
        davish: true,
        login: 'yes',
      },
      {
        name: 'deploy',
        uid: 1005,
        home: '/home/deploy',
        shell: '/bin/bash',
        groups: ['deploy', 'docker'],
        keys: 1,
        locked: true,
        expires: '',
        davish: false,
        login: 'no',
      },
    ],
    allowUsers: ['dangth', 'hood', 'mai'],
    allowGroups: [],
  }
}

export async function readGrants(_: string, name: string): Promise<Current> {
  await wait()
  return {
    grants: structuredClone(grants[name] ?? noGrants()),
    opened: [],
    has: ['docker', 'sudo', 'systemd-journal'],
    foreign: false,
  }
}

const plan = (line: string): Plan => ({
  command: `sudo -n sh -c '${line}'`,
  terminal: `sudo sh -c '${line}'`,
})

export async function planCreate(_: string, spec: { name: string }): Promise<Plan> {
  return plan(
    `set -u\nn=${spec.name}\nuseradd --create-home --shell /bin/bash --user-group -G davish-users "$n" …`,
  )
}

export async function planGrants(_: string, name: string, want: Grants): Promise<GrantPlan> {
  const now = grants[name] ?? noGrants()
  const keys = (g: Grants) => [
    ...g.folders.map((f) => `${f.write ? 'folder-w' : 'folder-r'} ${f.path}`),
    ...g.services.flatMap((s) => s.actions.map((a) => `service ${a} ${s.unit}`)),
    ...(g.nginx ? ['nginx'] : []),
    ...(g.docker ? ['group docker'] : []),
    ...(g.journal ? ['group systemd-journal'] : []),
    ...(g.sudo ? ['group sudo'] : []),
    ...(g.cron ? ['cron'] : []),
  ]
  const a = keys(now)
  const b = keys(want)
  return {
    change: { add: b.filter((k) => !a.includes(k)), remove: a.filter((k) => !b.includes(k)) },
    plan: plan(`set -u\nn=${name}\nsetfacl -R -P -m "u:$n:rX" … \nvisudo -cf "$t" …`),
  }
}

export async function readRemoval(_: string, name: string): Promise<Removal> {
  await wait()
  return {
    name,
    home: `/home/${name}`,
    homeFiles: 214,
    homeBytes: 18_350_080,
    processes: ['2211 node'],
    crontab: name === 'mai',
    grants: structuredClone(grants[name] ?? noGrants()),
    elsewhere: name === 'hood' ? ['/srv/shop/uploads/report.csv'] : [],
    more: false,
    davish: true,
  }
}

export async function planRemove(_: string, name: string): Promise<Plan> {
  return plan(`set -u\nn=${name}\ncrontab -r -u "$n" …\nuserdel "$n"`)
}

export const nothing = async () => {
  await wait()
}

// ---------- invitations ----------
const sampleRequest = 'DAVISH-ACCESS1:account-request.sample.sig'

export async function invite(_: string, user: string): Promise<AccountInvited> {
  await wait()
  const text = `DAVISH-ACCESS1:account-invite.${user}-sample.sig`
  return { text, link: `davish://account/#${text}` }
}

export async function openRequest(): Promise<AccountAskView> {
  await wait()
  return {
    ask: {
      id: 'r1',
      invite: 'i1',
      server: 'dangth-vps',
      user: 'hood',
      key: 'ssh-ed25519 AAAA…',
      member: '',
      name: 'Hood Nguyen',
      expires: 0,
    },
    safety: '4821 0937 5512',
    serverName: 'dangth-vps',
    fingerprint: 'SHA256:9Zk2s1QpRj0yVxkq3J9w7Hn2d1F4aLmP0cXrT8eUoYs',
  }
}

export async function previewInvite(): Promise<AccountInviteView> {
  await wait()
  return {
    invite: {
      id: 'i1',
      server: 'dangth-vps',
      name: 'dangth-vps',
      host: 'vps.dangth.dev',
      port: 22,
      user: 'hood',
      owner: '',
      ownerName: 'Dang',
      expires: 0,
    },
    safety: '4821 0937 5512',
  }
}

export async function acceptInvite(): Promise<Joined> {
  await wait()
  return {
    server: { id: 'joined', name: 'dangth-vps' },
    asked: { request: sampleRequest, sent: false },
    key: { name: 'davish-hood-1a2b3c', path: '~/.ssh/davish-hood-1a2b3c', fingerprint: 'SHA256:…' },
  }
}

export const pending = async () => [sampleRequest]
export const approve = async (): Promise<Approved> => ({
  reply: 'DAVISH-ACCESS1:account-reply.sample.sig',
  sent: true,
})

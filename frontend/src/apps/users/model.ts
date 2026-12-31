// The Users app's pure parts: comparing rights, the words for a change,
// and the checks the form makes before asking the server (internal/users
// makes the same ones again).
import type { Grants, ServiceAction } from '../../lib/api/users'
import { t } from '../../lib/i18n'
import { folderProblem } from '../access/formCheck'

export const ACTIONS: ServiceAction[] = ['start', 'stop', 'restart', 'reload']

export const noGrants = (): Grants => ({
  folders: [],
  services: [],
  nginx: false,
  docker: false,
  journal: false,
  sudo: false,
  cron: false,
})

/** g with its lists filled in, whatever the server sent. */
export const filled = (g: Partial<Grants> | null | undefined): Grants => ({
  ...noGrants(),
  ...g,
  folders: g?.folders ?? [],
  services: (g?.services ?? []).map((s) => ({ unit: s.unit, actions: s.actions ?? [] })),
})

/** g as the server would store it: sorted, services with no action dropped. */
export function normal(g: Grants): Grants {
  return {
    ...g,
    folders: [...g.folders].sort((a, b) => a.path.localeCompare(b.path)),
    services: g.services
      .map((s) => ({ unit: s.unit, actions: ACTIONS.filter((a) => s.actions.includes(a)) }))
      .filter((s) => s.actions.length > 0)
      .sort((a, b) => a.unit.localeCompare(b.unit)),
  }
}

export const sameGrants = (a: Grants, b: Grants) =>
  JSON.stringify(normal(a)) === JSON.stringify(normal(b))

/** The server's words for one change (internal/users diff), in the user's language. */
export function changeWords(key: string): string {
  const u = t.users.change
  const [kind, ...rest] = key.split(' ')
  switch (kind) {
    case 'folder-r':
      return u.read(rest.join(' '))
    case 'folder-w':
      return u.write(rest.join(' '))
    case 'service':
      return u.service(
        t.users.actions[rest[0] as ServiceAction] ?? rest[0],
        rest.slice(1).join(' '),
      )
    case 'nginx':
      return t.users.nginx
    case 'cron':
      return t.users.cron
    case 'group':
      if (rest[0] === 'docker') return t.users.docker
      if (rest[0] === 'systemd-journal') return t.users.journal
      if (rest[0] === 'sudo') return t.users.sudo
  }
  return key
}

const accountName = /^[a-z_][a-z0-9_-]{0,31}$/
const unitName = /^[A-Za-z0-9][A-Za-z0-9@._-]{0,99}\.service$/

/** Why a new account's name cannot be used, or ''. */
export function nameProblem(name: string): string {
  return accountName.test(name) && !name.startsWith('davish-') ? '' : t.users.nameRule
}

/** Why g cannot be sent, or ''. */
export function grantsProblem(g: Grants): string {
  const seen = new Set<string>()
  for (const f of g.folders) {
    const p = folderProblem(f.path)
    if (p) return p
    if (seen.has(f.path)) return t.access.check.twice(f.path)
    seen.add(f.path)
  }
  const units = new Set<string>()
  for (const s of g.services) {
    if (!unitName.test(s.unit)) return t.users.unitRule(s.unit)
    if (s.unit === 'nginx.service') return t.users.nginxUnit
    if (units.has(s.unit)) return t.access.check.twice(s.unit)
    units.add(s.unit)
  }
  return ''
}

/** A unit name as typed, with .service added when it has no suffix. */
export const unitOf = (typed: string) => {
  const u = typed.trim()
  return u && !u.includes('.') ? u + '.service' : u
}

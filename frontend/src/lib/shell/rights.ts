// Which apps the login account cannot use at all (ADR 0057, step 5b). Only
// what is certain blocks: an unknown sudo, or caps not read, never does.
import type { Caps } from '../api/users'
import { t } from '../i18n'

const ADMIN = new Set(['users', 'access'])

/** Why appId cannot be used with c, or '' when it can (or it is not known). */
export function rightsReason(appId: string, c: Caps | null | undefined): string {
  if (!c || c.root || c.sudo === 'all' || c.sudo === 'unknown') return ''
  if (appId === 'docker' && !c.groups.includes('docker') && !c.podman && !dockerGranted(c))
    return t.launchpad.noDocker
  if (ADMIN.has(appId)) return t.launchpad.noAdmin
  return ''
}

// The list the Users app grants with single containers (ADR 0060): the
// arguments of docker.ListArgs in Go.
const DOCKER_LIST = /\/docker ps -a --no-trunc --format \{\{json \.\}\}$/

/** Whether a limited sudo lets the account list containers (ADR 0060). */
function dockerGranted(c: Caps): boolean {
  return c.sudo === 'some' && c.commands.some((x) => DOCKER_LIST.test(x))
}

/** Whether sudo lets the account run exactly cmd (sudo 'some'). */
export function sudoAllows(c: Caps | null | undefined, cmd: RegExp): boolean {
  if (!c) return true
  if (c.root || c.sudo === 'all' || c.sudo === 'unknown') return true
  if (c.sudo === 'none') return false
  return c.commands.some((x) => cmd.test(x))
}

/**
 * Whether a limited sudo (the Users app's rules) leaves out systemctl
 * action for unit. Only a known, limited list disables a button: with no
 * sudo at all, polkit may still allow it, and the server answers.
 */
export function serviceRefused(c: Caps | null | undefined, action: string, unit: string): boolean {
  if (!c || c.root || c.sudo !== 'some') return false
  const want = new RegExp(`/systemctl ${action} ${unit.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`)
  return !c.commands.some((x) => want.test(x))
}

const escapeRe = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/**
 * Whether a limited sudo leaves out a docker action on one container: the
 * account has single containers from the Users app (ADR 0060), not the
 * docker group. Logs match any --tail, as the rule's number may change.
 */
export function containerRefused(
  c: Caps | null | undefined,
  action: string,
  name: string,
): boolean {
  if (!c || c.root || c.sudo !== 'some' || c.groups.includes('docker') || c.podman) return false
  const n = escapeRe(name)
  const want =
    action === 'logs'
      ? new RegExp(`/docker logs --tail \\d+ --timestamps ${n}$`)
      : new RegExp(`/docker ${escapeRe(action)} ${n}$`)
  return !c.commands.some((x) => want.test(x))
}

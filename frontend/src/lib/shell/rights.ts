// Which apps the login account cannot use at all (ADR 0057, step 5b). Only
// what is certain blocks: an unknown sudo, or caps not read, never does.
import type { Caps } from '../api/users'
import { t } from '../i18n'

const ADMIN = new Set(['users', 'access'])

/** Why appId cannot be used with c, or '' when it can (or it is not known). */
export function rightsReason(appId: string, c: Caps | null | undefined): string {
  if (!c || c.root || c.sudo === 'all' || c.sudo === 'unknown') return ''
  if (appId === 'docker' && !c.groups.includes('docker') && !c.podman) return t.launchpad.noDocker
  if (ADMIN.has(appId)) return t.launchpad.noAdmin
  return ''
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

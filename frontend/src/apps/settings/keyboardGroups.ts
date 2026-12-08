// The commands Settings → Keyboard lists, by group, and its search.
import { t } from '../../lib/i18n'
import { availableOn, COMMANDS, type CommandDef, type Group } from '../../lib/keys/commands'
import type { OS } from '../../lib/keys/keys'
import { apps } from '../registry'
import { fold } from './panes'

export interface CommandGroup {
  group: Group
  commands: CommandDef[]
}

/** A group's header: Global, or the app's name. */
export function groupName(group: Group): string {
  return group === 'global' ? t.keyboard.global : t.apps[group]
}

/**
 * The commands os has that pass show, by group: Global first, then the
 * apps in the order Launchpad shows them. Groups left empty are left out.
 */
export function commandGroups(
  os: OS,
  show: (c: CommandDef) => boolean = () => true,
): CommandGroup[] {
  const order: Group[] = ['global', ...apps.map((a) => a.id)]
  const byGroup = new Map<Group, CommandDef[]>()
  for (const c of COMMANDS) {
    if (!availableOn(c, os) || !show(c)) continue
    byGroup.set(c.group, [...(byGroup.get(c.group) ?? []), c])
  }
  return order.flatMap((group) => {
    const commands = byGroup.get(group)
    return commands ? [{ group, commands }] : []
  })
}

/** True when query is in c's name or id, ignoring case and accents; any c for no query. */
export function matchesQuery(c: CommandDef, query: string): boolean {
  const q = fold(query.trim())
  return !q || fold(c.label()).includes(q) || fold(c.id).includes(q)
}

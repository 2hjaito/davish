// What the phone's home screen of one server shows (ADR 0050, M74 step 4).
// The phone is for being on call: the Dock holds the four apps used when
// something is wrong, the grid a few more that read well on a small screen.
// Everything else stays on the desktop. Pure, so it is tested without the UI.
import { availableOn } from '../apps/registry'
import type { AppDef, AppId } from '../apps/types'
import type { Platform, ServerProtocol } from '../lib/api/servers'
import type { WidgetKind } from '../lib/widgets/kinds'
import { widgetAvailable } from '../lib/widgets/registry'

/** The Dock as it comes, like an iPhone's: four apps (mobile/dock.ts changes it). */
export const DOCK_APPS: readonly AppId[] = ['terminal', 'services', 'docker', 'logs']

/**
 * The grid above the Dock: every app that works on a phone. Not here:
 * Assistant (it runs the computer's Claude Code), Widgets (the desktop's
 * own) and Viewer (opened from Files).
 */
export const GRID_APPS: readonly AppId[] = [
  'servers',
  'files',
  'snippets',
  'browser',
  'monitor',
  'disk',
  'cron',
  'ports',
  'security',
  'nginx',
  'database',
  'packages',
  'audit',
  'keys',
  'git',
  'deploy',
  'editor',
  'transfers',
  'ollama',
  'settings',
]

/**
 * The grid of a server: an SFTP-only one has none of the apps above, only
 * Files, which is all it can open.
 */
export function gridIds(
  protocol: ServerProtocol | undefined,
  grid: readonly AppId[] = GRID_APPS,
): readonly AppId[] {
  return protocol === 'sftp' ? ['files'] : grid
}

/** The widgets at the top, two to a row, at the desktop's small size. */
export const HOME_WIDGETS: readonly WidgetKind[] = ['monitor', 'services', 'disk', 'docker']

/** The apps of ids that work on this server, in the order of ids. */
export function appsFor<T extends AppDef>(
  all: readonly T[],
  ids: readonly AppId[],
  platform: Platform | undefined,
  protocol: ServerProtocol | undefined,
): T[] {
  const ok = availableOn(all, platform, protocol)
  return ids.flatMap((id) => ok.find((a) => a.id === id) ?? [])
}

/** The widgets that work on this server. */
export function widgetsFor(
  platform: Platform | undefined,
  protocol: ServerProtocol | undefined,
): WidgetKind[] {
  return HOME_WIDGETS.filter((k) => widgetAvailable(k, platform, protocol))
}

/**
 * The server a horizontal swipe on the home screen goes to: the next one in
 * order for a swipe to the left (dir 1), the one before for a swipe to the
 * right (dir -1), stopping at either end as a phone's home pages do.
 */
export function swipeTarget(order: readonly string[], current: string, dir: 1 | -1): string | null {
  const i = order.indexOf(current)
  if (i < 0) return null
  return order[i + dir] ?? null
}

/** Whether a finger's travel is a horizontal swipe, not a scroll or a tap. */
export function isSwipe(dx: number, dy: number): boolean {
  return Math.abs(dx) > 60 && Math.abs(dx) > 2 * Math.abs(dy)
}

// What the phone's home screen of one server shows (ADR 0050, M74 step 4).
// The phone is for being on call: the Dock holds the four apps used when
// something is wrong, the grid a few more that read well on a small screen.
// Everything else stays on the desktop. Pure, so it is tested without the UI.
import { availableOn } from '../apps/registry'
import type { AppDef, AppId } from '../apps/types'
import type { Platform, ServerKind, ServerProtocol } from '../lib/api/servers'
import type { WidgetKind } from '../lib/widgets/kinds'
import { widgetAvailable } from '../lib/widgets/registry'

/** The Dock as it comes, like an iPhone's: four apps (mobile/dock.ts changes it). */
export const DOCK_APPS: readonly AppId[] = ['terminal', 'services', 'docker', 'logs']

/**
 * The grid above the Dock, one page. The rest are in the app library
 * (LIBRARY_ONLY). Never on a phone: Assistant (it runs the computer's
 * Claude Code) and Viewer (opened from Files).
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
  'settings',
]

/**
 * The phone's other apps, in the app library only (a swipe up):
 * the home screen holds one page and does not scroll.
 */
export const LIBRARY_ONLY: readonly AppId[] = [
  'git',
  'deploy',
  'editor',
  'transfers',
  'ollama',
  'widgets',
  // Davish Access lives in Users now (its sections there); the Access
  // app itself is hidden, so the library lists Users.
  'users',
  'notify',
]

/** Every app the phone shows, for the app library. */
export const PHONE_APP_IDS: readonly AppId[] = [...DOCK_APPS, ...GRID_APPS, ...LIBRARY_ONLY]

/** Whether a move is an upward swipe: the app library opens. */
export function isSwipeUp(dx: number, dy: number): boolean {
  return dy < -60 && Math.abs(dy) > 2 * Math.abs(dx)
}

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
  kind: ServerKind = 'ssh',
): T[] {
  const ok = availableOn(
    all.filter((a) => !a.hidden),
    platform,
    protocol,
    kind,
  )
  return ids.flatMap((id) => ok.find((a) => a.id === id) ?? [])
}

/** The widgets that work on this server. */
export function widgetsFor(
  platform: Platform | undefined,
  protocol: ServerProtocol | undefined,
  chosen: readonly WidgetKind[] = HOME_WIDGETS,
  kind: ServerKind = 'ssh',
): WidgetKind[] {
  return chosen.filter((k) => widgetAvailable(k, platform, protocol, kind))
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

/** A page as drawn: the apps it shows and the stored page they belong to. */
export interface ShownPage<T> {
  /** The stored page (homeChoice) these apps are on; a drop lands there. */
  page: number
  apps: T[]
}

/**
 * Splits the stored pages into the pages a screen can show: a page holds a
 * fixed number of apps (homeOrder), but a short screen fits fewer rows, and
 * the last row was cut off under the Dock. What does not fit goes on a page
 * of its own right after, still belonging to its stored page, so the order
 * and the arrangement stay as saved. first and rest are how many apps the
 * first page (under the widgets) and the others hold; Infinity before the
 * screen is measured.
 */
export function shownPages<T>(
  pages: readonly T[][],
  first: number | ((page: number) => number),
  rest: number,
): ShownPage<T>[] {
  const out: ShownPage<T>[] = []
  const per = Math.max(1, rest)
  // What the start of each page holds: under its widgets, when it has some.
  const head = typeof first === 'function' ? first : (page: number) => (page === 0 ? first : rest)
  pages.forEach((apps, page) => {
    const cap = Math.max(1, head(page))
    out.push({ page, apps: apps.slice(0, cap) })
    for (let i = cap; i < apps.length; i += per) out.push({ page, apps: apps.slice(i, i + per) })
  })
  return out
}

/** How many rows of height row (gap included) fit in height, at least one. */
export function rowsThatFit(height: number, row: number, gap: number): number {
  if (!(row > 0)) return Infinity
  return Math.max(1, Math.floor((height + gap) / (row + gap)))
}

/**
 * The gap between rows that spreads them over the page: the rows that fit
 * left a strip of empty page under the last one (#719 on a short screen),
 * so the gap grows to share it out, from gap up to max, never less. rows is
 * how many rows the page holds; height is what they may spread over, which
 * can be less than what decided rows (the page dots' strip stays empty).
 */
export function spreadGap(
  height: number,
  row: number,
  gap: number,
  max: number,
  rows: number,
): number {
  if (!Number.isFinite(rows) || rows < 2) return gap
  const spread = (height - rows * row) / (rows - 1)
  return Math.min(max, Math.max(gap, Math.floor(spread)))
}

// What the dock shows: the pinned apps in the user's order, then apps
// with a window open that are not pinned, so a minimized window of an
// app opened from Launchpad can always be brought back.

/**
 * The apps pinned on a first run: the everyday ones. The rest are in
 * Launchpad and Spotlight, and can be pinned from there.
 */
export const DEFAULT_PINS: readonly string[] = [
  'terminal',
  'files',
  'monitor',
  'services',
  'docker',
  'logs',
  'editor',
  'settings',
]

/** The apps to show, pinned first; ids no longer in all are skipped. */
export function dockItems<T extends { id: string }>(
  all: readonly T[],
  pinned: readonly string[],
  isOpen: (id: string) => boolean,
): T[] {
  const shown = pinned
    .map((id) => all.find((a) => a.id === id))
    .filter((a): a is T => a !== undefined)
  const running = all.filter((a) => !pinned.includes(a.id) && isOpen(a.id))
  return [...shown, ...running]
}

/**
 * Where the Dock's separator goes, as on macOS: before the first open app
 * that is not kept in the Dock. -1 when every tile is kept, or when that
 * app would be the first tile, so the line never starts the Dock.
 */
export function separatorAt(
  tiles: readonly { id: string }[],
  kept: (id: string) => boolean,
): number {
  const at = tiles.findIndex((t) => !kept(t.id))
  return at > 0 ? at : -1
}

/** list with the item at `from` moved to index `to`. */
export function moveItem<T>(list: readonly T[], from: number, to: number): T[] {
  const out = [...list]
  out.splice(to, 0, ...out.splice(from, 1))
  return out
}

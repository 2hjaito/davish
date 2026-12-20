// The order the window switcher lists a server's windows in. Pure.

interface Switchable {
  id: string
  serverID: string
  z: number
  minimized: boolean
}

/**
 * serverID's windows, most recently used first: the focused window (the
 * top one that is not minimized), then the rest from front to back. Focusing
 * a window raises it, so the stacking order is the order of use.
 */
export function switchOrder<W extends Switchable>(windows: readonly W[], serverID: string): W[] {
  const mine = windows.filter((w) => w.serverID === serverID).sort((a, b) => b.z - a.z)
  const focused = mine.find((w) => !w.minimized)
  return focused ? [focused, ...mine.filter((w) => w !== focused)] : mine
}

/** index moved by step through n items, going round at either end. */
export function stepIndex(index: number, step: number, n: number): number {
  return n === 0 ? 0 : (((index + step) % n) + n) % n
}

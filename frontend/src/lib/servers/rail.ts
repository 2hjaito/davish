// What the server rail on the left shows: the server menu, copied sideways.
// The order is the menu's own (displayOrder: folders, then what is left), so a
// number in the rail means the same as ⌘1…⌘9, and the list scrolls when it is
// longer than the screen for the same reason the menu does.

import { displayOrder, type Listed } from '../shell/groups'

/** A row of the rail. */
export interface RailRow {
  id: string
  name: string
  host: string
  user: string
  state: string
  /** 1-based place in the menu's order; only the first nine are worth a numeral. */
  index: number
  /** True for the nine the number row can reach. */
  numbered: boolean
}

export interface RailServer extends Listed {
  id: string
  name: string
  host: string
  user: string
}

/** The servers as the rail draws them, in the menu's order. */
export function railItems(list: readonly RailServer[]): RailRow[] {
  return displayOrder(list).map((server, i) => ({
    id: server.id,
    name: server.name,
    host: server.host,
    user: server.user,
    state: server.state,
    index: i + 1,
    // ⌘1…⌘9 stop at nine; a tenth numeral would promise a key that is not there.
    numbered: i < 9,
  }))
}

/** The row the rail marks as current, or undefined when that server is gone. */
export function activeRow(rows: readonly RailRow[], activeID: string): RailRow | undefined {
  return rows.find((row) => row.id === activeID)
}

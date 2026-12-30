// Where widgets sit on a server's desktop (ADR 0026). They snap to the same
// cells as the desktop icons but count from the right edge, so the icons fill
// from the top left and the widgets from the top right, and neither moves the
// other until the window is too narrow for both. All pure.
//
// Vertically they are placed on half rows: a widget's height is nudged in half
// rows (#677), and a whole-row lattice left a dead band under every widget of
// odd height, which also ate the bottom of the desktop (#731).
import { type Area, type Cell, CELL_H, CELL_W, type Grid, PAD, slackX } from '../shell/iconGrid'
import { isWidgetKind, WIDGET_KINDS, type WidgetKind } from './kinds'

export type WidgetSize = 'S' | 'M' | 'L'

export const WIDGET_SIZES: Record<WidgetSize, { cols: number; rows: number }> = {
  S: { cols: 2, rows: 1 },
  M: { cols: 2, rows: 2 },
  // For a list that does not fit in two rows: a server with four or more
  // mounts had its Disk widget cut in half. Same width, one row more.
  L: { cols: 2, rows: 3 },
}

/**
 * Heights in half rows: the unit a widget's height is nudged in (#677). Half a
 * row keeps every widget in step with the icon grid, which a quarter would not.
 */
export const HALF_ROWS: Record<WidgetSize, number> = { S: 2, M: 4, L: 6 }

/** The shortest and tallest a widget may be, in half rows. */
export const MIN_HALF_ROWS = 2
export const MAX_HALF_ROWS = 12

/** A widget's height in half rows: what it was nudged to, or its size's own. */
export function halfRowsOf(size: WidgetSize, halfRows?: number): number {
  const n = halfRows ?? HALF_ROWS[size]
  return Math.min(MAX_HALF_ROWS, Math.max(MIN_HALF_ROWS, Math.round(n)))
}

/**
 * Rows kept clear at the top. None: notifications float over the desktop and
 * go again, as on macOS, so widgets start right under the menu bar.
 */
export const TOP_ROWS = 0

/** More than this on one desktop is a clutter, and a file with more is cut. */
export const MAX_WIDGETS = 12

/** A widget on a server's desktop. col counts from the right edge, row from the top. */
export interface WidgetItem extends Cell {
  id: string
  kind: WidgetKind
  /** The size a widget was dropped as; its height may have been nudged since. */
  size: WidgetSize
  /**
   * The height in half rows, when it is not the size's own. Kept apart from
   * `size` so an older Davish, which knows only the sizes, still shows the
   * widget instead of dropping it from the desktop (#677).
   */
  halfRows?: number
  /**
   * Half a row down from `row`, when the widget starts mid-row. Kept beside
   * `row` so a file written by an older Davish still reads as it did.
   */
  rowOffset?: number
}

/** The half row a widget starts on: twice `row` plus the offset. */
export const startHalf = (w: { row: number; rowOffset?: number }) => w.row * 2 + (w.rowOffset ?? 0)

/** The same widget starting on this half row, `row` and the offset set to match. */
function atHalf(w: WidgetItem, half: number): WidgetItem {
  const off = ((half % 2) + 2) % 2
  const next: WidgetItem = { ...w, row: (half - off) / 2 }
  if (off) next.rowOffset = off
  else delete next.rowOffset
  return next
}

/** The widget put at a place given in half rows (what placeWidget answers). */
export function withPlace<T extends WidgetItem>(w: T, spot: Cell): T {
  return atHalf({ ...w, col: spot.col }, spot.row) as T
}

/** Where a widget covers, in the grid's own columns (from the left) and half rows. */
export interface Footprint {
  col: number
  /** Half rows from the top of the desktop. */
  row: number
  cols: number
  /** Height in half rows. */
  rows: number
}

/** The cells of a widget of this size at col from the right and a half row down. */
export function footprintAt(
  col: number,
  half: number,
  size: WidgetSize,
  grid: Grid,
  halfRows?: number,
): Footprint {
  const { cols } = WIDGET_SIZES[size]
  return { col: grid.cols - col - cols, row: half, cols, rows: halfRowsOf(size, halfRows) }
}

export function footprint(item: WidgetItem, grid: Grid): Footprint {
  return footprintAt(item.col, startHalf(item), item.size, grid, item.halfRows)
}

const lastHalf = (grid: Grid) => (grid.rowsHalf ?? grid.rows * 2) - TOP_ROWS * 2

function fits(f: Footprint, grid: Grid): boolean {
  return f.col >= 0 && f.row >= 0 && f.col + f.cols <= grid.cols && f.row + f.rows <= lastHalf(grid)
}

const key = (c: Cell) => `${c.col}:${c.row}`

/** The cells a footprint covers, one per half row. */
export function cellsOf(f: Footprint): Cell[] {
  const out: Cell[] = []
  for (let col = f.col; col < f.col + f.cols; col++)
    for (let row = f.row; row < f.row + f.rows; row++) out.push({ col, row })
  return out
}

/**
 * The place (col from the right, half row from the top) nearest want where a
 * widget of this height fits among the taken cells; null when nowhere.
 */
export function placeWidget(
  want: Cell,
  size: WidgetSize,
  taken: ReadonlySet<string>,
  grid: Grid,
  halfRows?: number,
): Cell | null {
  const { cols } = WIDGET_SIZES[size]
  const rows = halfRowsOf(size, halfRows)
  const maxCol = grid.cols - cols
  const maxRow = lastHalf(grid) - rows
  let best: Cell | null = null
  let bestDistance = Infinity
  // Columns step by a widget's width: two widgets a column apart would share
  // an icon column and overlap (#731).
  for (let col = 0; col <= maxCol; col += WIDGET_SIZES[size].cols) {
    for (let row = 0; row <= maxRow; row++) {
      const f = footprintAt(col, row, size, grid, halfRows)
      if (cellsOf(f).some((c) => taken.has(key(c)))) continue
      const d = Math.hypot(col - want.col, row - want.row)
      if (d < bestDistance) {
        best = { col, row }
        bestDistance = d
      }
    }
  }
  return best
}

/**
 * The widgets with one of them moved to where the hand left it: it goes into
 * the column under the pointer at the place the pointer marks, and the ones
 * below move down to make room (#731). Packing the dragged widget into the
 * first free place instead put it under whatever was already there, which is
 * not where it was dropped — with a column of two widgets there is no free
 * place left for a third, so the outline went looking for another column.
 *
 * The column under the pointer is tried first, then the nearest others; null
 * when the stack would run off the bottom of the desktop.
 */
export function planDrop(
  items: readonly WidgetItem[],
  id: string,
  want: Cell,
  grid: Grid,
): WidgetItem[] | null {
  const dragged = items.find((w) => w.id === id)
  if (!dragged) return null
  const maxCol = grid.cols - WIDGET_SIZES[dragged.size].cols

  const step = WIDGET_SIZES[dragged.size].cols
  const order: number[] = []
  for (let d = 0; d <= maxCol; d += step) {
    for (const c of d === 0 ? [want.col] : [want.col - d, want.col + d])
      if (c >= 0 && c <= maxCol && !order.includes(c)) order.push(c)
  }

  for (const col of order) {
    const inColumn = items
      .filter((w) => w.id !== id && w.col === col)
      .sort((a, b) => startHalf(a) - startHalf(b))
    const moved = stack(dragged, inColumn, want.row, col, grid)
    if (moved) return items.map((w) => moved.get(w.id) ?? w)
  }
  return null
}

/**
 * One column with the dragged widget put where the pointer marks: it lands on
 * that half row, and what is in the way below it moves down just enough. The
 * column used to be packed from the top, which put a widget dropped low in a
 * short column right back up near the top (#731).
 *
 * Null when the column cannot take it without running off the bottom.
 */
function stack(
  dragged: WidgetItem,
  inColumn: readonly WidgetItem[],
  at: number,
  col: number,
  grid: Grid,
): Map<string, WidgetItem> | null {
  const h = halfRowsOf(dragged.size, dragged.halfRows)
  // Where the hand is, kept on the desktop.
  const start = Math.min(Math.max(0, at), lastHalf(grid) - h)
  const list = [...inColumn.map((w) => ({ w, at: startHalf(w) })), { w: dragged, at: start }]
  // Ties put the dragged one first, so a widget dropped exactly onto another
  // takes its place and pushes it down.
  list.sort((a, b) => a.at - b.at || (a.w.id === dragged.id ? -1 : b.w.id === dragged.id ? 1 : 0))
  const out = new Map<string, WidgetItem>()
  let cursor = 0
  for (const { w, at: want } of list) {
    const height = halfRowsOf(w.size, w.halfRows)
    const row = Math.max(want, cursor)
    if (row + height > lastHalf(grid)) return null
    out.set(w.id, atHalf({ ...w, col }, row))
    cursor = row + height
  }
  return out
}

/** The free place nearest want where a box of exactly cols × half rows fits. */
function firstFree(
  want: Cell,
  cols: number,
  rows: number,
  taken: ReadonlySet<string>,
  grid: Grid,
): Cell | null {
  let best: Cell | null = null
  let bestDistance = Infinity
  for (let col = 0; col + cols <= grid.cols; col++) {
    for (let row = 0; row + rows <= lastHalf(grid); row++) {
      const f: Footprint = { col, row, cols, rows }
      if (cellsOf(f).some((c) => taken.has(key(c)))) continue
      const d = Math.hypot(col - want.col, row - want.row)
      if (d < bestDistance) {
        best = { col, row }
        bestDistance = d
      }
    }
  }
  return best
}

/** The first place at or below want in the same column where the box fits. */
function firstFreeBelow(
  want: Cell,
  cols: number,
  rows: number,
  taken: ReadonlySet<string>,
  grid: Grid,
): Cell | null {
  for (let row = Math.max(0, want.row); row + rows <= lastHalf(grid); row++) {
    const f: Footprint = { col: want.col, row, cols, rows }
    if (!cellsOf(f).some((c) => taken.has(key(c)))) return { col: want.col, row }
  }
  return null
}

export interface Placed {
  item: WidgetItem
  /** Where it shows; null when the window has no room for it (it is kept, hidden). */
  at: Footprint | null
}

/**
 * Where each widget shows in a grid that may be smaller than when they were
 * placed: one that still fits and does not overlap an earlier one stays; the
 * rest move to the nearest free place, or are hidden when there is none. The
 * stored cells never change here, so a wider window brings them back.
 */
export function layoutWidgets(items: readonly WidgetItem[], grid: Grid): Placed[] {
  const taken = new Set<string>()
  const claim = (f: Footprint) => cellsOf(f).forEach((c) => taken.add(key(c)))
  const free = (f: Footprint) => fits(f, grid) && !cellsOf(f).some((c) => taken.has(key(c)))
  // The ones that fit as stored are settled first, in order, so a moved one
  // never takes the place of one that did not have to move.
  const at = new Map<string, Footprint>()
  for (const item of items) {
    const f = footprint(item, grid)
    if (!free(f)) continue
    claim(f)
    at.set(item.id, f)
  }
  return items.map((item) => {
    let f = at.get(item.id) ?? null
    if (!f) {
      const spot = placeWidget(
        { col: item.col, row: startHalf(item) },
        item.size,
        taken,
        grid,
        item.halfRows,
      )
      if (spot) {
        f = footprintAt(spot.col, spot.row, item.size, grid, item.halfRows)
        claim(f)
      }
    }
    return { item, at: f }
  })
}

/**
 * The widgets with one of them made taller, where it stands: what sits under it
 * moves down instead (#731). Growing a widget used to send the widget itself
 * to the nearest free slot, which left a hole where it had been. Null when the
 * desktop cannot make room, and the caller decides what to do.
 */
export function growWidget(
  items: readonly WidgetItem[],
  id: string,
  halfRows: number,
  grid: Grid,
): WidgetItem[] | null {
  const item = items.find((w) => w.id === id)
  if (!item) return null
  const h = halfRowsOf(item.size, halfRows)
  const grown = footprintAt(item.col, startHalf(item), item.size, grid, h)
  if (!fits(grown, grid)) return null

  const taken = new Set<string>()
  cellsOf(grown).forEach((c) => taken.add(key(c)))
  // Top first, so a push cascades: what is moved down must itself push what is
  // under it, and never the other way round.
  const rest = layoutWidgets(
    items.filter((w) => w.id !== id),
    grid,
  )
    .flatMap((p) => (p.at ? [{ id: p.item.id, at: p.at }] : []))
    .sort((a, b) => a.at.row - b.at.row)

  const moved = new Map<string, Footprint>()
  for (const { id: other, at } of rest) {
    let spot = at
    if (cellsOf(at).some((c) => taken.has(key(c)))) {
      // Down its own column first, so a column keeps its order; anywhere free
      // only when this column cannot take it at all.
      const below = firstFreeBelow({ col: at.col, row: at.row }, at.cols, at.rows, taken, grid)
      const found = below ?? firstFree({ col: at.col, row: at.row }, at.cols, at.rows, taken, grid)
      if (!found) return null
      spot = { ...at, ...found }
    }
    cellsOf(spot).forEach((c) => taken.add(key(c)))
    moved.set(other, spot)
  }

  return items.map((w) => {
    if (w.id === id) return { ...w, halfRows: h === HALF_ROWS[w.size] ? undefined : h }
    const f = moved.get(w.id)
    return f ? atHalf({ ...w, col: grid.cols - f.col - f.cols }, f.row) : w
  })
}

/**
 * The grid cells the visible widgets cover, in the icons' whole rows: what the
 * desktop icons must keep clear of. A widget starting mid-row keeps the row it
 * starts in, and one ending mid-row keeps the row it ends in.
 */
export function reservedCells(items: readonly WidgetItem[], grid: Grid): Cell[] {
  return layoutWidgets(items, grid).flatMap((p) => {
    if (!p.at) return []
    const out: Cell[] = []
    const first = Math.floor(p.at.row / 2)
    const last = Math.ceil((p.at.row + p.at.rows) / 2) - 1
    for (let col = p.at.col; col < p.at.col + p.at.cols; col++)
      for (let row = first; row <= last; row++) out.push({ col, row })
    return out
  })
}

/**
 * The place (col from the right, half row) of a widget of this size whose top
 * left corner sits on a grid cell: what a drop means.
 */
export function wantFor(cell: Cell, size: WidgetSize, grid: Grid): Cell {
  const { cols } = WIDGET_SIZES[size]
  const raw = Math.max(0, grid.cols - cell.col - cols)
  return {
    // Snapped to the column lattice, so a drop answers with a place a widget
    // can really take.
    col: raw - (raw % cols),
    row: Math.max(0, (cell.row - TOP_ROWS) * 2),
  }
}

/**
 * Pixel box of a footprint, with a small gap so neighbours do not touch.
 * Widgets count from the right edge, so the box moves over by the slack the
 * column grid leaves there: the margin to the right edge and to the menu bar
 * is the same, whatever the window width.
 */
export function footprintBox(
  f: Footprint,
  area: Area,
  gap = 8,
): { x: number; y: number; w: number; h: number } {
  return {
    x: area.x + PAD + CELL_W * f.col + gap / 2 + slackX(area),
    y: area.y + PAD + (CELL_H * f.row) / 2 + gap / 2,
    w: f.cols * CELL_W - gap,
    // The height drawn is the height chosen: half a row is half a row.
    h: (f.rows * CELL_H) / 2 - gap,
  }
}

/** How many widgets of each kind are on a desktop. */
export function countKinds(items: readonly WidgetItem[]): Record<WidgetKind, number> {
  const counts = Object.fromEntries(WIDGET_KINDS.map((k) => [k, 0])) as Record<WidgetKind, number>
  for (const item of items) counts[item.kind]++
  return counts
}

const INT = /^\d{1,2}$/

/**
 * What a settings.json may hold under "widgets", cut down to what is valid: a
 * map of server id to widgets. Unknown kinds, sizes and malformed items are
 * dropped (a newer or damaged file must not break the desktop), ids repeated
 * on one desktop keep the first, and at most MAX_WIDGETS stay per server.
 */
export function sanitizeWidgets(raw: unknown): Record<string, WidgetItem[]> {
  const out: Record<string, WidgetItem[]> = {}
  if (typeof raw !== 'object' || raw === null || Array.isArray(raw)) return out
  for (const [serverID, list] of Object.entries(raw)) {
    if (!Array.isArray(list)) continue
    const ids = new Set<string>()
    const kept: WidgetItem[] = []
    for (const v of list as unknown[]) {
      if (typeof v !== 'object' || v === null) continue
      const { id, kind, size, col, row, rowOffset, halfRows } = v as Record<string, unknown>
      if (typeof id !== 'string' || id === '' || id.length > 40 || ids.has(id)) continue
      if (!isWidgetKind(kind) || (size !== 'S' && size !== 'M' && size !== 'L')) continue
      if (!INT.test(String(col)) || !INT.test(String(row))) continue
      ids.add(id)
      // Columns are a widget wide apart: an older file may hold one a column
      // over, which would share an icon column with its neighbour.
      // Rounded left, so a column written one over keeps its side of the desktop.
      const c = Number(col) + (Number(col) % WIDGET_SIZES[size].cols)
      const item: WidgetItem = { id, kind, size, col: c, row: Number(row) }
      // An older file has no offset and no height; one that does keeps them,
      // and the size stays beside them so a Davish that never heard of heights
      // still shows the widget.
      if (rowOffset === 1) item.rowOffset = 1
      if (typeof halfRows === 'number' && Number.isFinite(halfRows)) {
        const h = Math.round(halfRows)
        if (h !== HALF_ROWS[size] && h >= MIN_HALF_ROWS && h <= MAX_HALF_ROWS) item.halfRows = h
      }
      kept.push(item)
      if (kept.length === MAX_WIDGETS) break
    }
    if (kept.length > 0) out[serverID] = kept
  }
  return out
}

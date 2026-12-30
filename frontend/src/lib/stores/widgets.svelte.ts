import { newId } from '../../apps/snippets/snippets'
import type { Cell, Grid } from '../shell/iconGrid'
import type { WidgetKind } from '../widgets/kinds'
import {
  cellsOf,
  planDrop,
  growWidget,
  halfRowsOf,
  layoutWidgets,
  MAX_WIDGETS,
  placeWidget,
  reservedCells,
  sanitizeWidgets,
  withPlace,
  type WidgetItem,
  type WidgetSize,
} from '../widgets/layout'
import { load, save } from './persist'

const KEY = 'widgets'

const cellKey = (c: Cell) => `${c.col}:${c.row}`

/**
 * The widgets on each server's desktop (ADR 0026): a layout and nothing the
 * server said. Per server, as the desktop icons are, so staging's widgets
 * never show on production.
 */
class Widgets {
  byServer = $state<Record<string, WidgetItem[]>>(sanitizeWidgets(load(KEY, {})))

  of(serverID: string): WidgetItem[] {
    return this.byServer[serverID] ?? []
  }

  /** The cells the visible widgets cover, for the icons to keep clear of. */
  reserved(serverID: string, grid: Grid): Cell[] {
    return reservedCells(this.of(serverID), grid)
  }

  /** Adds a widget at the free place nearest the top right; null when full or no room. */
  add(serverID: string, kind: WidgetKind, size: WidgetSize, grid: Grid): WidgetItem | null {
    const items = this.of(serverID)
    if (items.length >= MAX_WIDGETS) return null
    const taken = new Set(this.#taken(serverID, grid))
    const spot = placeWidget({ col: 0, row: 0 }, size, taken, grid)
    if (!spot) return null
    const made: WidgetItem = withPlace({ id: newId(), kind, size, col: 0, row: 0 }, spot)
    this.#set(serverID, [...items, made])
    return made
  }

  /**
   * Moves a widget to where it was dropped (col from the right), making room
   * under it: the widgets below move down rather than the dropped one going to
   * the first free place (which, in a column of two, is another column).
   */
  move(serverID: string, id: string, want: Cell, grid: Grid) {
    const plan = planDrop(this.of(serverID), id, want, grid)
    if (plan) this.#set(serverID, plan)
  }

  /** Changes a widget's size in place, or to the nearest place it fits. */
  resize(serverID: string, id: string, size: WidgetSize, grid: Grid) {
    const item = this.of(serverID).find((w) => w.id === id)
    if (!item || item.size === size) return
    const spot = placeWidget(item, size, new Set(this.#taken(serverID, grid, id)), grid)
    if (!spot) return
    this.#set(
      serverID,
      this.of(serverID).map((w) => (w.id === id ? withPlace({ ...w, size }, spot) : w)),
    )
  }

  /**
   * Sets a widget's height in half rows (#677). The size stays as it was, so
   * an older Davish still knows the widget; the height sits beside it. A
   * taller widget may need another place, and is moved to the nearest free one
   * — the store never leaves a widget overlapping another.
   */
  setHeight(serverID: string, id: string, halfRows: number, grid: Grid) {
    const item = this.of(serverID).find((w) => w.id === id)
    if (!item) return
    const h = halfRowsOf(item.size, halfRows)
    // It grows where it stands and what is under it moves down. When the
    // desktop cannot make room the height does not change: a widget that
    // jumps to another column while one presses + is worse than one that
    // stays as it is.
    const grew = growWidget(this.of(serverID), id, h, grid)
    if (grew) this.#set(serverID, grew)
  }

  remove(serverID: string, id: string) {
    this.#set(
      serverID,
      this.of(serverID).filter((w) => w.id !== id),
    )
  }

  /** Cells the other widgets of serverID take on screen, without the one named. */
  #taken(serverID: string, grid: Grid, except?: string): string[] {
    const others = this.of(serverID).filter((w) => w.id !== except)
    return layoutWidgets(others, grid).flatMap((p) => (p.at ? cellsOf(p.at).map(cellKey) : []))
  }

  #set(serverID: string, items: WidgetItem[]) {
    const next = { ...this.byServer }
    if (items.length > 0) next[serverID] = items
    else delete next[serverID]
    this.byServer = next
    save(KEY, this.byServer)
  }
}

export const widgets = new Widgets()

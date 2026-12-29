// The widgets on the phone's home screen, chosen in the Widgets app: four at
// most, each on a page (the first, as they come), dragged from page to page
// while arranging. Kept with the settings.
import { WIDGET_KINDS, type WidgetKind } from '../lib/widgets/kinds'
import { loadRaw, save } from '../lib/stores/persist'
import { HOME_WIDGETS } from './home'

const KEY = 'mobile:widgets'
const PAGES_KEY = 'mobile:widgetPages'
export const HOME_WIDGETS_MAX = 4
/** A page holds two rows of two widgets at most. */
export const PAGE_WIDGETS_MAX = 4
/** Further than any home screen goes: a stored page past it is the first. */
const MAX_PAGE = 32

export type WidgetPages = Partial<Record<WidgetKind, number>>

/** The kinds a stored list gives: known ones, each once, four at most. */
export function widgetsFrom(stored: unknown): WidgetKind[] {
  if (!Array.isArray(stored)) return [...HOME_WIDGETS]
  const out: WidgetKind[] = []
  for (const k of stored) {
    if (WIDGET_KINDS.includes(k as WidgetKind) && !out.includes(k as WidgetKind))
      out.push(k as WidgetKind)
  }
  return out.slice(0, HOME_WIDGETS_MAX)
}

/**
 * The page of each widget a stored value gives: a whole number of a known
 * kind; anything else, and a widget stored before pages, is on the first.
 */
export function widgetPagesFrom(stored: unknown): WidgetPages {
  const out: WidgetPages = {}
  if (!stored || typeof stored !== 'object' || Array.isArray(stored)) return out
  for (const [k, v] of Object.entries(stored as Record<string, unknown>)) {
    if (WIDGET_KINDS.includes(k as WidgetKind) && Number.isInteger(v) && (v as number) > 0)
      out[k as WidgetKind] = Math.min(v as number, MAX_PAGE)
  }
  return out
}

/** The pages after a page goes: those after it move up by one. */
export function withoutPage(pages: WidgetPages, gone: number): WidgetPages {
  const out: WidgetPages = {}
  for (const [k, v] of Object.entries(pages) as [WidgetKind, number][])
    out[k] = v > gone ? v - 1 : v === gone ? 0 : v
  return out
}

class HomeWidgets {
  kinds = $state<WidgetKind[]>(widgetsFrom(loadRaw(KEY)))
  pages = $state<WidgetPages>(widgetPagesFrom(loadRaw(PAGES_KEY)))

  get full() {
    return this.kinds.length >= HOME_WIDGETS_MAX
  }

  pageOf(kind: WidgetKind): number {
    return this.pages[kind] ?? 0
  }

  /** The widgets on a page, in the order they were added. */
  on(page: number): WidgetKind[] {
    return this.kinds.filter((k) => this.pageOf(k) === page)
  }

  /** The pages that hold a widget, which stay when their apps leave. */
  pagesInUse(): ReadonlySet<number> {
    return new Set(this.kinds.map((k) => this.pageOf(k)))
  }

  /** Puts a widget on another page; false when that page is full. */
  toPage(kind: WidgetKind, page: number): boolean {
    if (!this.kinds.includes(kind) || page < 0 || page > MAX_PAGE) return false
    if (this.on(page).filter((k) => k !== kind).length >= PAGE_WIDGETS_MAX) return false
    this.#setPages({ ...this.pages, [kind]: page })
    return true
  }

  /** A home screen page went: the widgets after it follow their pages. */
  dropPage(page: number) {
    this.#setPages(withoutPage(this.pages, page))
  }

  toggle(kind: WidgetKind) {
    if (this.kinds.includes(kind)) {
      this.kinds = this.kinds.filter((k) => k !== kind)
      const rest = { ...this.pages }
      delete rest[kind]
      this.#setPages(rest)
    } else if (!this.full) {
      this.kinds = [...this.kinds, kind]
      // A new widget goes on the first page, or the first after it with room.
      let page = 0
      while (this.on(page).filter((k) => k !== kind).length >= PAGE_WIDGETS_MAX) page++
      if (page > 0) this.#setPages({ ...this.pages, [kind]: page })
    }
    save(KEY, this.kinds)
  }

  #setPages(pages: WidgetPages) {
    this.pages = pages
    save(PAGES_KEY, pages)
  }
}

export const homeWidgets = new HomeWidgets()

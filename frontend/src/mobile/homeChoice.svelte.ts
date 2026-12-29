// The phone's home screen pages in the person's order (mobile/homeOrder.ts),
// shared by the home screen and the app library; kept with the settings.
// A page that holds widgets stays when its last app leaves it; a page that
// goes takes the widgets' page numbers after it along (mobile/homeWidgets).
import type { AppId } from '../apps/types'
import { loadRaw, save } from '../lib/stores/persist'
import { homeWidgets } from './homeWidgets.svelte'
import {
  addApp,
  find,
  moveApp,
  moveToPage,
  type Pages,
  pagesFrom,
  removeApp,
  swapWithDock,
} from './homeOrder'

const KEY = 'mobile:home'

class HomeChoice {
  pages = $state<Pages>(pagesFrom(loadRaw(KEY), homeWidgets.pagesInUse()))

  #set(pages: Pages) {
    this.pages = pages
    save(KEY, pages)
  }

  // An app leaving a page it was alone on, after the first, with no widget
  // there: tidying drops that page, and the widgets' pages after it move up.
  #leaving(id: AppId, apply: (keep: ReadonlySet<number>) => Pages) {
    const keep = homeWidgets.pagesInUse()
    const from = find(this.pages, id)
    const before = this.pages.length
    const next = apply(keep)
    if (from && from.page > 0 && next.length < before && !keep.has(from.page))
      homeWidgets.dropPage(from.page)
    this.#set(next)
  }

  has(id: AppId) {
    return find(this.pages, id) !== null
  }

  add(id: AppId, page: number) {
    this.#set(addApp(this.pages, id, page))
  }

  remove(id: AppId) {
    this.#leaving(id, (keep) => removeApp(this.pages, id, keep))
  }

  move(id: AppId, target: AppId) {
    this.#leaving(id, (keep) => moveApp(this.pages, id, target, keep))
  }

  toPage(id: AppId, page: number) {
    this.#leaving(id, (keep) => moveToPage(this.pages, id, page, keep))
  }

  swapWithDock(out: AppId, into: AppId) {
    this.#set(swapWithDock(this.pages, out, into))
  }

  /**
   * A page for a widget dragged onto the page that waits at the end while
   * arranging: an empty one, kept because the widget is on it.
   */
  ensurePage(page: number) {
    if (page === this.pages.length) this.#set([...this.pages.map((p) => [...p]), []])
  }

  /** Drops an empty page a widget just left, with no apps and no widgets. */
  prune(page: number) {
    if (page <= 0 || page >= this.pages.length) return
    if ((this.pages[page]?.length ?? 0) > 0 || homeWidgets.pagesInUse().has(page)) return
    homeWidgets.dropPage(page)
    this.#set(this.pages.filter((_, i) => i !== page))
  }
}

export const homeChoice = new HomeChoice()

// The apps on the phone's home screen, page by page, in the person's order
// (mobile/homeChoice.svelte.ts keeps it). Swiping sideways goes from page to
// page; a page may hold widgets above its apps (mobile/homeWidgets). Pure, so it is tested
// without the UI.
import type { AppId } from '../apps/types'
import { GRID_APPS, PHONE_APP_IDS } from './home'

/** Apps a page holds: the first shares the screen with the widgets as they come. */
export const FIRST_PAGE_MAX = 16
export const PAGE_MAX = 24

export type Pages = AppId[][]

const capacity = (page: number) => (page === 0 ? FIRST_PAGE_MAX : PAGE_MAX)

const known = (id: unknown): id is AppId => PHONE_APP_IDS.includes(id as AppId)

/**
 * The pages a stored value gives: known phone apps, each once, each page
 * within its size, empty pages after the first dropped. A flat list (the
 * single page of earlier versions) becomes the first page.
 */
export function pagesFrom(stored: unknown, keep: ReadonlySet<number> = none): Pages {
  if (!Array.isArray(stored)) return [[...GRID_APPS]]
  const lists = stored.every((p) => Array.isArray(p)) ? (stored as unknown[][]) : [stored]
  const seen = new Set<AppId>()
  const pages: Pages = lists.map((list, i) => {
    const page: AppId[] = []
    for (const id of list) {
      if (!known(id) || seen.has(id) || page.length >= capacity(i)) continue
      seen.add(id)
      page.push(id)
    }
    return page
  })
  return tidy(pages, keep)
}

const none: ReadonlySet<number> = new Set()

/**
 * Drops empty pages after the first, which always exists, but not those in
 * keep: a page with widgets and no apps is still a page.
 */
function tidy(pages: Pages, keep: ReadonlySet<number>): Pages {
  const out = pages.filter((p, i) => i === 0 || p.length > 0 || keep.has(i))
  return out.length > 0 ? out : [[]]
}

const without = (pages: Pages, id: AppId): Pages => pages.map((p) => p.filter((x) => x !== id))

/** Where id is: its page and its place, or null. */
export function find(pages: Pages, id: AppId): { page: number; index: number } | null {
  for (let page = 0; page < pages.length; page++) {
    const index = pages[page]?.indexOf(id) ?? -1
    if (index >= 0) return { page, index }
  }
  return null
}

/**
 * The pages with id at the end of page (a new page when page is past the
 * last); unchanged when it is on a page already or that page is full.
 */
export function addApp(pages: Pages, id: AppId, page: number): Pages {
  if (find(pages, id)) return pages.map((p) => [...p])
  const next = pages.map((p) => [...p])
  if (page >= next.length) next.push([])
  const target = next[Math.min(page, next.length - 1)]
  if (!target || target.length >= capacity(Math.min(page, next.length - 1)))
    return pages.map((p) => [...p])
  target.push(id)
  return next
}

/** The pages without id; the app stays in the library. */
export function removeApp(pages: Pages, id: AppId, keep: ReadonlySet<number> = none): Pages {
  return tidy(without(pages, id), keep)
}

/**
 * The pages with id where target is, as an iPhone does: dragged forward on
 * its page it lands after target (the apps between step back), otherwise
 * before it. A full page takes no app from another page.
 */
export function moveApp(
  pages: Pages,
  id: AppId,
  target: AppId,
  keep: ReadonlySet<number> = none,
): Pages {
  const from = find(pages, id)
  const to = find(pages, target)
  const same = () => pages.map((p) => [...p])
  if (!from || !to || id === target) return same()
  const samePage = from.page === to.page
  if (!samePage && (pages[to.page]?.length ?? 0) >= capacity(to.page)) return same()
  const next = without(pages, id)
  const page = next[to.page]
  if (!page) return same()
  const at = page.indexOf(target)
  page.splice(samePage && from.index < to.index ? at + 1 : at, 0, id)
  return tidy(next, keep)
}

/** The pages with id moved to the end of page (a new page past the last). */
export function moveToPage(
  pages: Pages,
  id: AppId,
  page: number,
  keep: ReadonlySet<number> = none,
): Pages {
  if (!find(pages, id)) return pages.map((p) => [...p])
  const next = without(pages, id)
  if (page >= next.length) next.push([])
  const at = Math.min(page, next.length - 1)
  const target = next[at]
  if (!target || target.length >= capacity(at)) return pages.map((p) => [...p])
  target.push(id)
  return tidy(next, keep)
}

/** The pages with `out` (on the page) and `into` (in the Dock) changing places. */
export function swapWithDock(pages: Pages, out: AppId, into: AppId): Pages {
  return pages.map((p) => p.map((x) => (x === out ? into : x)))
}

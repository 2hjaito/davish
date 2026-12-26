// The phone's home screen pages in the person's order (mobile/homeOrder.ts),
// shared by the home screen and the app library; kept with the settings.
import type { AppId } from '../apps/types'
import { loadRaw, save } from '../lib/stores/persist'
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
  pages = $state<Pages>(pagesFrom(loadRaw(KEY)))

  #set(pages: Pages) {
    this.pages = pages
    save(KEY, pages)
  }

  has(id: AppId) {
    return find(this.pages, id) !== null
  }

  add(id: AppId, page: number) {
    this.#set(addApp(this.pages, id, page))
  }

  remove(id: AppId) {
    this.#set(removeApp(this.pages, id))
  }

  move(id: AppId, target: AppId) {
    this.#set(moveApp(this.pages, id, target))
  }

  toPage(id: AppId, page: number) {
    this.#set(moveToPage(this.pages, id, page))
  }

  swapWithDock(out: AppId, into: AppId) {
    this.#set(swapWithDock(this.pages, out, into))
  }
}

export const homeChoice = new HomeChoice()

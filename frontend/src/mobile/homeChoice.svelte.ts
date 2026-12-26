// The phone's home screen apps in the person's order (mobile/homeOrder.ts),
// shared by the home screen and the app library; kept with the settings.
import type { AppId } from '../apps/types'
import { load, save } from '../lib/stores/persist'
import { addApp, homeFrom, moveApp, removeApp } from './homeOrder'

const KEY = 'mobile:home'

class HomeChoice {
  ids = $state<AppId[]>(homeFrom(load<unknown>(KEY, null)))

  #set(ids: AppId[]) {
    this.ids = ids
    save(KEY, ids)
  }

  add(id: AppId) {
    this.#set(addApp(this.ids, id))
  }

  remove(id: AppId) {
    this.#set(removeApp(this.ids, id))
  }

  move(id: AppId, target: AppId) {
    this.#set(moveApp(this.ids, id, target))
  }
}

export const homeChoice = new HomeChoice()

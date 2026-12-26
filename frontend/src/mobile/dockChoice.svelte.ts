// The phone Dock the person chose (mobile/dock.ts), shared by the Dock,
// the home screen's grid and Settings; kept with the other settings.
import type { AppId } from '../apps/types'
import { load, save } from '../lib/stores/persist'
import { dockFrom, setSlot } from './dock'

const KEY = 'mobile:dock'

class DockChoice {
  ids = $state<AppId[]>(dockFrom(load<unknown>(KEY, null)))

  set(slot: number, id: AppId) {
    this.ids = setSlot(this.ids, slot, id)
    save(KEY, this.ids)
  }
}

export const dockChoice = new DockChoice()

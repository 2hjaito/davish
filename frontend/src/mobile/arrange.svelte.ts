// Arranging the phone's home screen, shared by its pages (HomeScreen) and
// the Dock (MobileDock): a touch and hold starts it, the icons jiggle, one
// is dragged by a floating copy that follows the finger, Done or Back ends
// it.
import type { AppId } from '../apps/types'

export interface Drag {
  id: AppId
  /** Where it was picked up: a home page, or a place in the Dock. */
  from: 'page' | 'dock'
  /** The finger, in the viewport. */
  x: number
  y: number
}

class Arrange {
  editing = $state(false)
  drag = $state<Drag | null>(null)

  start() {
    this.editing = true
  }

  stop() {
    this.editing = false
    this.drag = null
  }
}

export const arrange = new Arrange()

/** The app or Dock place under the finger, the dragged one excepted. */
export function dropTarget(
  x: number,
  y: number,
  dragged: AppId,
):
  | { kind: 'app'; id: AppId }
  | { kind: 'dock'; slot: number }
  | { kind: 'page'; page: number }
  | null {
  for (const el of document.elementsFromPoint(x, y)) {
    const dock = el.closest<HTMLElement>('[data-dock-slot]')
    if (dock?.dataset.dockSlot !== undefined && dock.dataset.app !== dragged)
      return { kind: 'dock', slot: Number(dock.dataset.dockSlot) }
    const app = el.closest<HTMLElement>('[data-home-app]')
    if (app?.dataset.homeApp && app.dataset.homeApp !== dragged)
      return { kind: 'app', id: app.dataset.homeApp as AppId }
    const page = el.closest<HTMLElement>('[data-page]')
    if (page?.dataset.page !== undefined) return { kind: 'page', page: Number(page.dataset.page) }
  }
  return null
}

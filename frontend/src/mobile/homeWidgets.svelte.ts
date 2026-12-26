// The widgets on the phone's home screen, chosen in the Widgets app: two
// rows of two at most, the home screen being one page. Kept with the
// settings.
import { WIDGET_KINDS, type WidgetKind } from '../lib/widgets/kinds'
import { load, save } from '../lib/stores/persist'
import { HOME_WIDGETS } from './home'

const KEY = 'mobile:widgets'
export const HOME_WIDGETS_MAX = 4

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

class HomeWidgets {
  kinds = $state<WidgetKind[]>(widgetsFrom(load<unknown>(KEY, null)))

  get full() {
    return this.kinds.length >= HOME_WIDGETS_MAX
  }

  toggle(kind: WidgetKind) {
    if (this.kinds.includes(kind)) this.kinds = this.kinds.filter((k) => k !== kind)
    else if (!this.full) this.kinds = [...this.kinds, kind]
    save(KEY, this.kinds)
  }
}

export const homeWidgets = new HomeWidgets()

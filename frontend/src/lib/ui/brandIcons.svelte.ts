// The marks too large for the first screen (brandIcons) load the first time
// an app tile draws one, in a chunk of their own.
import type { brandIcons } from './brandIcons'

class BrandMarks {
  defs = $state.raw<typeof brandIcons | null>(null)
  #started = false

  load() {
    if (this.#started) return
    this.#started = true
    void import('./brandIcons').then((m) => {
      this.defs = m.brandIcons
    })
  }
}

export const brandMarks = new BrandMarks()

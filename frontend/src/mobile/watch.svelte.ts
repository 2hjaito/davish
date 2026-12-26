// Settings → Alerts → Watch in the background, on a phone (ADR 0050):
// Android freezes an app soon after it leaves the screen, so to keep
// reading the servers and raising alerts Davish runs a foreground service
// there, with its own notification. On by default; it costs battery and
// data, since the connections stay open.
import { load, save } from '../lib/stores/persist'

const KEY = 'mobile:watch'

class Watch {
  on = $state(load<boolean>(KEY, true))

  set(on: boolean) {
    this.on = on
    save(KEY, on)
  }
}

export const watch = new Watch()

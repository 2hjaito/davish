// Terminal tabs in tmux on a phone (ADR 0050): a phone drops its connection
// often, and a tab in a tmux session keeps running on the server; opening
// the tab again joins it. Only the phone build reads this.
import { load, save } from '../lib/stores/persist'

const KEY = 'mobile:tmux'

/** Whether tabs open in tmux; on unless turned off in Settings → Terminal. */
export function tmuxOn(): boolean {
  return load<boolean>(KEY, true)
}

export function setTmuxOn(on: boolean): void {
  save(KEY, on)
}

/** davish-N for a new tab, the lowest N no other tab uses. */
export function tmuxSession(taken: readonly (string | undefined)[]): string {
  let n = 1
  while (taken.includes(`davish-${n}`)) n++
  return `davish-${n}`
}

/** A Terminal tab as the phone's drawer lists it. */
export interface TabItem {
  id: number
  /** Where its shell is (the folder), or the local tab's name. */
  path: string
  /** user@host: folder, or what the shell set as its title. */
  detail: string
  /** One dot: open, opening, dropped or failed, not yet opened. */
  tone: 'ok' | 'busy' | 'bad' | 'off'
}

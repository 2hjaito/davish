// Short names typed in Terminal (M62): ";dv-log" then Tab becomes the saved
// command. The shell owns the command line and
// Davish only sees keys on their way to it, so this keeps the text typed
// since the last key it cannot follow, and gives up whenever it is unsure:
// a moved cursor, history, a paste, a completion or any control key.

/** Printable text typed key by key at the cursor, since the last key Davish cannot follow. */
export class TypedTail {
  #text = ''

  /** Follows what the terminal sends for the user (xterm's onData). */
  feed(data: string) {
    if (data === '\x7f' || data === '\b') {
      this.#text = [...this.#text].slice(0, -1).join('')
    } else if ([...data].length === 1 && data >= ' ' && data !== '\x7f') {
      this.#text = (this.#text + data).slice(-64)
    } else {
      // Enter, Tab, arrows, Ctrl+…, a paste or a composed word: the line
      // may now hold text Davish has not seen.
      this.#text = ''
    }
  }

  reset() {
    this.#text = ''
  }

  /** The word just before the cursor, typed in full since the last reset. */
  word(): string {
    const m = /(\S+)$/.exec(this.#text)
    return m?.[1] ?? ''
  }
}

/** The short name in word (";dv-log"), or null when Tab should go to the shell as usual. */
export function aliasIn(word: string, prefix: string): string | null {
  return word.length > prefix.length && word.startsWith(prefix) ? word.slice(prefix.length) : null
}

// The suggestions listed under a text field (SuggestInput). Not a
// <datalist>: WebKit and Chromium list only the options that match what the
// field holds, and a field that keeps its last value (the Logs source, a
// server's group, an upstream) then showed that one option or none. This
// list shows every suggestion until the user types, then filters by what
// was typed.

/** One suggestion: the value the field takes, and what it is, if told. */
export interface Suggestion {
  value: string
  label?: string
}

export type Suggestions = readonly (string | Suggestion)[]

const toSuggestion = (s: string | Suggestion): Suggestion =>
  typeof s === 'string' ? { value: s } : s

/**
 * list without repeated values (the first stays), filtered by query: values
 * that start with it, then values or labels that contain it, any case. All
 * of them for an empty query.
 */
export function matchSuggestions(list: Suggestions, query: string): Suggestion[] {
  const all = list.map(toSuggestion)
  const unique = all.filter((s, i) => all.findIndex((o) => o.value === s.value) === i)
  const q = query.trim().toLowerCase()
  if (!q) return unique
  const starts: Suggestion[] = []
  const contains: Suggestion[] = []
  for (const s of unique) {
    const v = s.value.toLowerCase()
    if (v.startsWith(q)) starts.push(s)
    else if (v.includes(q) || s.label?.toLowerCase().includes(q)) contains.push(s)
  }
  return starts.concat(contains)
}

type Load = () => Promise<Suggestions>

interface Options {
  /** The field's text. */
  value: () => string
  /**
   * The suggestions, when they are known up front; changes show at once.
   * undefined (or no getter) lists what show() and edit() load instead.
   */
  options?: () => Suggestions | undefined
  /** What loaded suggestions are for; an answer for another key is not shown. */
  key?: () => string
}

/** The state of the list under one field. */
export class SuggestList {
  /** The list is open under the field. */
  open = $state(false)
  /** Suggestions are being loaded. */
  loading = $state(false)
  /** The suggestion moved to with the arrow keys; -1 for none. */
  active = $state(-1)

  /** The last loaded answer, and the key it was asked for. */
  #got = $state.raw<{ key: string; list: Suggestions } | null>(null)
  /** The user typed since the list opened; only then does the field filter it. */
  #typed = $state(false)
  #asked = 0
  #opts: Options

  constructor(opts: Options) {
    this.#opts = opts
  }

  #key = () => this.#opts.key?.() ?? ''

  /** What the list shows. */
  items = $derived.by(() => {
    const query = this.#typed ? this.#opts.value() : ''
    const given = this.#opts.options?.()
    if (given) return matchSuggestions(given, query)
    const got = this.#got
    return got && got.key === this.#key() ? matchSuggestions(got.list, query) : []
  })

  /** The value moved to with the arrow keys, if any. */
  get chosen(): string | undefined {
    return this.open && this.active >= 0 ? this.items[this.active]?.value : undefined
  }

  /** Opens the list, or keeps it open, and loads the suggestions again if load is given. */
  async show(load?: Load): Promise<void> {
    if (!this.open) {
      this.open = true
      this.#typed = false
      this.active = -1
    }
    if (!load) return
    const id = ++this.#asked
    const key = this.#key()
    this.loading = true
    let list: Suggestions = []
    try {
      list = await load()
    } catch {
      // Nothing to suggest; the field still takes what is typed.
    }
    if (id !== this.#asked) return
    this.#got = { key, list }
    this.loading = false
  }

  /** The user changed the field: it filters the list from now on. */
  edit(load?: Load) {
    if (!this.open) void this.show(load)
    this.#typed = true
    this.active = -1
  }

  /** Moves the arrow-key choice; above the first suggestion is none. */
  move(step: 1 | -1) {
    this.active = Math.max(-1, Math.min(this.items.length - 1, this.active + step))
  }

  close() {
    this.open = false
    this.active = -1
    this.loading = false
    // An answer still on its way is not needed.
    this.#asked++
  }
}

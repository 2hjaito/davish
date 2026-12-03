// The keys every command has now: its defaults, changed by keybindings.json.
// In the app the file is Go's (internal/keybindings); in a plain browser
// (vite dev, previews) the same text lives in localStorage.
import { toUserError } from '../api/errors'
import { keybindingsLoad, keybindingsReveal, keybindingsSave } from '../api/keybindings'
import { hasRuntime } from '../api/runtime'
import { COMMANDS, commandById, defaultsFor, type CommandDef } from './commands'
import {
  canonical,
  effective,
  type Entry,
  type Problem,
  sameKeys,
  serialize,
  validate,
  withKeys,
} from './keyfile'
import { currentOS, keyLabel, type OS } from './keys'

const STORAGE_KEY = 'davish:keybindings'

/** The file's text ('' when there is none; null when unreadable) and its syntax error. */
type Read = { text: string | null; syntax: Problem | null }

const syntaxAt1 = (message: string): Problem => ({ kind: 'syntax', line: 1, column: 1, message })

async function read(): Promise<Read> {
  if (!hasRuntime) {
    let text: string | null = null
    try {
      text = localStorage.getItem(STORAGE_KEY)
    } catch {
      // Storage can be unavailable; the defaults apply.
    }
    return { text: text ?? '', syntax: null }
  }
  try {
    const f = await keybindingsLoad()
    if (!f.exists) return { text: '', syntax: null }
    return { text: f.text, syntax: f.error && { kind: 'syntax', ...f.error } }
  } catch (err) {
    // Unreadable (too large, no permission): as unusable as a syntax error,
    // and nothing may be written over it.
    return { text: null, syntax: syntaxAt1(toUserError(err).detail) }
  }
}

/** The file's entries, or where it stops being a JSON list. */
function parse(r: Read, os: OS): { syntax: Problem } | ReturnType<typeof validate> {
  if (r.syntax) return { syntax: r.syntax }
  let json: unknown = []
  if (r.text)
    try {
      json = JSON.parse(r.text)
    } catch (err) {
      // Only the browser preview gets here: Go checks the app's file.
      return { syntax: syntaxAt1(err instanceof Error ? err.message : String(err)) }
    }
  const v = validate(json, os)
  const syntax = v.problems.find((p) => p.kind === 'syntax')
  return syntax ? { syntax } : v
}

async function write(text: string): Promise<void> {
  if (hasRuntime) return keybindingsSave(text)
  try {
    localStorage.setItem(STORAGE_KEY, text)
  } catch {
    // The change lasts until the page reloads.
  }
}

class Bindings {
  #os = currentOS()
  // Replaced whole on each change, never changed in place.
  #map = $state.raw(effective([], this.#os))
  #syntax = $state.raw<Problem | null>(null)
  #problems = $state.raw<Problem[]>([])
  #usable: Entry[] = []
  #kept: unknown[] = []
  /** The text last applied; null before the first read and after a failed one. */
  #text: string | null = null
  // Reads and writes go one at a time, so a write never works from a stale read.
  #queue: Promise<unknown> = Promise.resolve()

  /** Where the file stops being a JSON list; while set, the keys that last worked apply. */
  get syntax(): Problem | null {
    return this.#syntax
  }

  /** The file's entries that are skipped, and why. */
  get problems(): Problem[] {
    return this.#problems
  }

  keys(id: string): string[] {
    return this.#map.get(id) ?? []
  }

  /** The first key's label, such as ⌘⇧W, or '' when there is none. */
  label(id: string): string {
    const key = this.keys(id)[0]
    return key ? keyLabel(key, this.#os) : ''
  }

  /** Every key's label, joined by ' / '. */
  labels(id: string): string {
    return this.keys(id)
      .map((k) => keyLabel(k, this.#os))
      .join(' / ')
  }

  /** True when id's keys are not its defaults. */
  changed(id: string): boolean {
    const c = commandById(id)
    return !!c && !sameKeys(this.keys(id), defaultsFor(c, this.#os))
  }

  /** The commands key is bound to, in any group. */
  commandsWith(key: string): CommandDef[] {
    const k = canonical(key)
    return k ? COMMANDS.filter((c) => this.keys(c.id).includes(k)) : []
  }

  /** Reads the file again; the same text as last time changes nothing. */
  load(): Promise<void> {
    return this.#serial(() => this.#load())
  }

  /**
   * Gives id these keys and takes them from the commands in takeFrom,
   * written to the file as read just now. Refused while the file does
   * not parse, so a hand edit is never written over.
   */
  set(id: string, keys: string[], takeFrom: string[] = []): Promise<void> {
    return this.#serial(async () => {
      if (!commandById(id)) throw new Error(`unknown command ${id}`)
      await this.#load()
      if (this.#syntax) throw new Error('keybindings.json does not parse')
      const want = keys.map(canonical).filter((k) => k !== null)
      let next = withKeys(this.#usable, id, want, this.#os)
      for (const other of takeFrom)
        if (other !== id)
          next = withKeys(
            next,
            other,
            this.keys(other).filter((k) => !want.includes(k)),
            this.#os,
          )
      await this.#write(serialize(next, this.#kept))
    })
  }

  /** Back to id's defaults: its entries leave the file. */
  reset(id: string): Promise<void> {
    const c = commandById(id)
    return this.set(id, c ? defaultsFor(c, this.#os) : [])
  }

  /** Empties the file, even one that does not parse. */
  resetAll(): Promise<void> {
    return this.#serial(() => this.#write(serialize([])))
  }

  /** Shows keybindings.json in the file manager; the app only. */
  async reveal(): Promise<void> {
    if (hasRuntime) await keybindingsReveal()
  }

  #serial(run: () => Promise<void>): Promise<void> {
    const done = this.#queue.then(run)
    this.#queue = done.catch(() => {})
    return done
  }

  async #load() {
    const r = await read()
    if (r.text !== null && r.text === this.#text) return
    this.#apply(r)
  }

  async #write(text: string) {
    await write(text)
    this.#apply({ text, syntax: null })
  }

  #apply(r: Read) {
    this.#text = r.text
    const p = parse(r, this.#os)
    if ('syntax' in p) {
      this.#syntax = p.syntax
      this.#problems = []
      return
    }
    this.#usable = p.usable
    this.#kept = p.kept
    this.#syntax = null
    this.#problems = p.problems
    this.#map = effective(p.usable, this.#os)
  }
}

export const bindings = new Bindings()

/** "label (⌘T)" with id's first key, or label alone when id has none. */
export function titled(label: string, id: string): string {
  const key = bindings.label(id)
  return key ? `${label} (${key})` : label
}

/** "⌘1…⌘9" when all nine server keys are bound as one run (same modifiers, digits 1..9), else ''. */
export function serverKeys(): string {
  const labels = Array.from({ length: 9 }, (_, i) => bindings.label(`servers.select${i + 1}`))
  const first = labels[0] ?? ''
  const prefix = first.slice(0, -1)
  const run = labels.every((l, i) => l === `${prefix}${i + 1}`)
  return run ? `${first}…${prefix}9` : ''
}

// keybindings.json's entries: which ones can be used, the keys they give each
// command, and the text written back. A command the file names has the
// file's keys instead of its defaults; the file holds only such changes.
import { availableOn, COMMANDS, commandById, defaultsFor, type CommandDef } from './commands'
import { formatKey, parseKey, type OS } from './keys'
import { whyNotFor, type Refusal } from './rules'

/** One entry of the file, VS Code's shape. key '' means no keys. */
export interface Entry {
  key: string
  command: string
}

export type Problem =
  | { kind: 'syntax'; line: number; column: number; message: string }
  | {
      kind: 'entry'
      index: number
      command: string
      key: string
      reason: 'unknownCommand' | 'badKey' | Refusal
    }

/** Go's words for valid JSON that is not a list (internal/keybindings). */
export const NOT_A_LIST = 'keybindings.json must hold a list of shortcuts, written between [ and ]'

/** key in its one spelling, or null when it is not a key string. */
export function canonical(key: string): string | null {
  const c = parseKey(key)
  return c && formatKey(c)
}

const unique = (keys: string[]) => [...new Set(keys)]

/** The same keys, in any order; both in their one spelling, each once. */
export const sameKeys = (a: string[], b: string[]) =>
  a.length === b.length && a.every((k) => b.includes(k))

/** A string field of a list item, or null. */
function field(item: unknown, name: keyof Entry): string | null {
  const v =
    typeof item === 'object' && item !== null ? (item as Record<string, unknown>)[name] : null
  return typeof v === 'string' ? v : null
}

/**
 * Splits the file's list into entries to use and entries to keep as they
 * are, with what is wrong with each of those. Used keys come back in their
 * one spelling.
 */
export function validate(
  json: unknown,
  os: OS,
): { usable: Entry[]; kept: unknown[]; problems: Problem[] } {
  if (!Array.isArray(json))
    return {
      usable: [],
      kept: [],
      problems: [{ kind: 'syntax', line: 1, column: 1, message: NOT_A_LIST }],
    }
  const usable: Entry[] = []
  const kept: unknown[] = []
  const problems: Problem[] = []
  json.forEach((item: unknown, index) => {
    const key = field(item, 'key')
    const command = field(item, 'command')
    if (key === null || command === null) {
      // Not usable, but the user's: written back as it is.
      const reason = key === null ? 'badKey' : 'unknownCommand'
      kept.push(item)
      problems.push({ kind: 'entry', index, command: command ?? '', key: key ?? '', reason })
      return
    }
    const keep = (reason: 'unknownCommand' | 'badKey' | Refusal) => {
      kept.push(item)
      problems.push({ kind: 'entry', index, command, key, reason })
    }
    // A command another OS has is as unknown here as a misspelt one.
    const c = commandById(command)
    if (!c || !availableOn(c, os)) return keep('unknownCommand')
    const spelled = key === '' ? '' : canonical(key)
    if (spelled === null) return keep('badKey')
    const refusal = spelled === '' ? null : whyNotFor(c, spelled, os)
    if (refusal) return keep(refusal)
    usable.push({ key: spelled, command })
  })
  return { usable, kept, problems }
}

/** Every command's keys on os: its defaults, or the keys usable gives it. */
export function effective(usable: Entry[], os: OS): Map<string, string[]> {
  const fromFile = new Map<string, string[]>()
  for (const e of usable) {
    const keys = fromFile.get(e.command) ?? []
    const key = canonical(e.key)
    if (key && !keys.includes(key)) keys.push(key)
    fromFile.set(e.command, keys)
  }
  return new Map(COMMANDS.map((c) => [c.id, fromFile.get(c.id) ?? [...defaultsFor(c, os)]]))
}

/**
 * usable with id's entries replaced so that it has keys: none when those
 * are its defaults, one empty key when it has none.
 */
export function withKeys(usable: Entry[], id: string, keys: string[], os: OS): Entry[] {
  const c = commandById(id)
  if (!c) return usable
  const rest = usable.filter((e) => e.command !== id)
  const want = unique(keys.map(canonical).filter((k) => k !== null))
  if (sameKeys(want, defaultsFor(c, os))) return rest
  if (want.length === 0) return [...rest, { key: '', command: id }]
  return [...rest, ...want.map((key) => ({ key, command: id }))]
}

const order = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0)

/**
 * The file's text: the usable entries one a line, sorted by command, then
 * key, then the kept items as they were read, in their order.
 */
export function serialize(usable: Entry[], kept: unknown[] = []): string {
  const lines = [...usable]
    .sort((a, b) => order(a.command, b.command) || order(a.key, b.key))
    .map((e) => `  { "key": ${JSON.stringify(e.key)}, "command": ${JSON.stringify(e.command)} }`)
  for (const k of kept) lines.push(JSON.stringify(k, null, 2).replace(/^/gm, '  '))
  return lines.length === 0 ? '[]\n' : `[\n${lines.join(',\n')}\n]\n`
}

function holders(
  map: Map<string, string[]>,
  id: string,
  key: string,
  fits: (self: CommandDef, other: CommandDef) => boolean,
): CommandDef[] {
  const self = commandById(id)
  const k = canonical(key)
  if (!self || !k) return []
  return COMMANDS.filter((c) => c.id !== id && fits(self, c) && map.get(c.id)?.includes(k))
}

/** The other commands of id's group that have key: giving id the key takes it from them. */
export function sameGroupHolders(
  map: Map<string, string[]>,
  id: string,
  key: string,
): CommandDef[] {
  return holders(map, id, key, (self, c) => c.group === self.group)
}

/**
 * The commands that keep key beside id but give way in an app: for an app
 * command, the Global ones; for a Global command, every app's.
 */
export function shadowed(map: Map<string, string[]>, id: string, key: string): CommandDef[] {
  return holders(map, id, key, (self, c) => (self.group === 'global') !== (c.group === 'global'))
}

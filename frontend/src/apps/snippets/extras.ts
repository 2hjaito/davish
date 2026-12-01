// Tags and {{placeholders}} of saved commands, used by the Saved commands
// window and the Terminal's picker only, so kept out of the first bundle.
import { type Snippet, visibleOn } from './snippets'

/** The tags used by the snippets visible on serverID, without duplicates, sorted. */
export function tagsOn(list: readonly Snippet[], serverID: string): string[] {
  const seen = new Map<string, string>()
  for (const s of visibleOn(list, serverID))
    for (const x of s.tags ?? []) if (!seen.has(x.toLowerCase())) seen.set(x.toLowerCase(), x)
  return [...seen.values()].sort((a, b) => a.localeCompare(b))
}

/** Tags typed as "docker, deploy": trimmed, no empty ones, no case duplicates. */
export function parseTags(text: string): string[] {
  const out: string[] = []
  for (const raw of text.split(',')) {
    const x = raw.trim().replace(/\s+/g, ' ').slice(0, 24)
    if (x && !out.some((y) => y.toLowerCase() === x.toLowerCase())) out.push(x)
  }
  return out.slice(0, 8)
}

// {{name}}: a letter or _ first, then letters, digits, _ . -; spaces inside
// the braces are allowed. Anything else between braces stays as typed.
const VAR = /\{\{\s*([A-Za-z_][\w.-]*)\s*\}\}/g

/** The placeholder names in command, each once, in order of appearance. */
export function varsIn(command: string): string[] {
  const out: string[] = []
  for (const m of command.matchAll(VAR)) if (m[1] && !out.includes(m[1])) out.push(m[1])
  return out
}

/**
 * command with each {{name}} replaced by values[name], as typed. Nothing is
 * quoted: the line is only typed at the prompt, where it can be read before
 * Enter, and a value may well be several arguments. A name without a value
 * stays as it was.
 */
export function fillVars(command: string, values: Readonly<Record<string, string>>): string {
  return command.replace(VAR, (all, name: string) => values[name] ?? all)
}

/** True for a placeholder whose value must not be remembered, even for the session. */
export function secretVar(name: string): boolean {
  return /pass|pwd|secret|token|key|auth/i.test(name)
}

/** What starts a short name typed in Terminal: ";dv-log" then Tab. */
export const ALIAS_PREFIX = ';'

/** A short name as typed: lower case, a letter or digit first, then letters, digits, - and _. */
export function cleanAlias(text: string): string {
  return text
    .trim()
    .toLowerCase()
    .replace(/^;+/, '')
    .replace(/[^a-z0-9_-]/g, '')
    .slice(0, 32)
}

/** True for a short name Terminal can expand (cleanAlias output that is not empty). */
export function validAlias(alias: string): boolean {
  return /^[a-z0-9][a-z0-9_-]*$/.test(alias)
}

/**
 * The saved command that already uses alias where a command for serverID
 * ('' for every server) would show, other than the one being edited.
 */
export function aliasTakenBy(
  list: readonly Snippet[],
  alias: string,
  serverID: string,
  exceptId = '',
): Snippet | undefined {
  if (!alias) return undefined
  return list.find(
    (s) =>
      s.id !== exceptId &&
      s.alias === alias &&
      (s.serverID === '' || serverID === '' || s.serverID === serverID),
  )
}

/** The command that alias expands to on serverID; the server's own wins over a shared one. */
export function byAlias(
  list: readonly Snippet[],
  serverID: string,
  alias: string,
): Snippet | undefined {
  const mine = list.filter((s) => s.alias === alias)
  return mine.find((s) => s.serverID === serverID) ?? mine.find((s) => s.serverID === '')
}

/**
 * What the list under ";" in Terminal shows for q, the text typed after it:
 * short names starting with q, then names and short names holding it.
 * Commands without a short name show too; picking one types it all the same.
 */
export function suggestFor(
  list: readonly Snippet[],
  serverID: string,
  q: string,
  max = 8,
): Snippet[] {
  const want = q.toLowerCase()
  const rank = (s: Snippet) =>
    s.alias?.startsWith(want)
      ? 0
      : `${s.alias ?? ''} ${s.name}`.toLowerCase().includes(want)
        ? 1
        : 2
  return visibleOn(list, serverID)
    .map((s) => ({ s, r: rank(s) }))
    .filter((x) => x.r < 2)
    .sort((a, b) => a.r - b.r || (a.s.alias ?? '~').localeCompare(b.s.alias ?? '~'))
    .slice(0, max)
    .map((x) => x.s)
}

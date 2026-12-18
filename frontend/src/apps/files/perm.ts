// The permission grid of the permissions dialog and its octal form.

/** Owner, group, others: the rows of the grid. */
export const WHO = ['owner', 'group', 'others'] as const
/** Read, write, run: the columns. */
export const WHAT = ['read', 'write', 'run'] as const

export type Who = (typeof WHO)[number]
export type What = (typeof WHAT)[number]

/** The bit of who/what in a mode such as 0o754. */
export function bit(who: Who, what: What): number {
  return (4 >> WHAT.indexOf(what)) << (3 * (2 - WHO.indexOf(who)))
}

/** mode with who/what turned on or off. */
export function toggle(mode: number, who: Who, what: What, on: boolean): number {
  const b = bit(who, what)
  return on ? mode | b : mode & ~b
}

/** "644" for 0o644; always three digits. */
export function formatOctal(mode: number): string {
  return (mode & 0o777).toString(8).padStart(3, '0')
}

/** The mode typed, three octal digits; null for anything else. */
export function parseOctal(text: string): number | null {
  return /^[0-7]{3}$/.test(text.trim()) ? parseInt(text.trim(), 8) : null
}

/** The one value all share, or null when they differ or there are none. */
export function common<T>(values: readonly T[]): T | null {
  const [first] = values
  return first !== undefined && values.every((v) => v === first) ? first : null
}

/** "rwxr-x---" for 0o750, as ls shows it without the type. */
export function symbolic(mode: number): string {
  return WHO.flatMap((w) => WHAT.map((x, i) => (mode & bit(w, x) ? 'rwx'[i] : '-'))).join('')
}

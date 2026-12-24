// What the details pane says about the selected row: built only from what
// the listing already holds, so opening the pane asks nothing of the server
// (the owner's name is read from /etc/passwd over SFTP, as Permissions does).
import type { Entry } from '../../lib/api/files'

/** The mode as ls writes it and in octal, with setuid, setgid and sticky when set. */
export function permText(e: Pick<Entry, 'mode' | 'perm'>): { symbolic: string; octal: string } {
  const bits = e.perm & 0o7777
  const octal = bits > 0o777 ? bits.toString(8).padStart(4, '0') : bits.toString(8).padStart(3, '0')
  return { symbolic: e.mode, octal }
}

/** A user or group by name when it is known, else by number. */
export function accountName(list: readonly { name: string; id: number }[] | undefined, id: number) {
  return list?.find((a) => a.id === id)?.name ?? String(id)
}

/** The date and time a file was last changed, written for the reader's language. */
export function fullDate(unix: number, locale: string): string {
  return new Date(unix * 1000).toLocaleString(locale, { dateStyle: 'medium', timeStyle: 'short' })
}

/** Which kind of row it is, for the pane's Kind line. */
export function kindOf(e: Pick<Entry, 'dir' | 'kind'>): 'folder' | 'link' | 'file' {
  if (e.kind === 'link') return 'link'
  return e.dir ? 'folder' : 'file'
}

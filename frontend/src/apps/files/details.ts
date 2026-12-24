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

/** Pictures larger than this are not drawn in the pane; the Viewer still opens them. */
export const PREVIEW_PICTURE_MAX = 20 << 20
/** Only files up to this size are read for a text preview. */
export const PREVIEW_TEXT_MAX = 256 << 10
/** Lines of text the pane shows. */
export const PREVIEW_LINES = 40
/** How long a row stays selected before it is read: arrowing down the list reads nothing. */
export const PREVIEW_DELAY_MS = 150

export type Preview = 'picture' | 'text' | 'tooLarge' | 'none'

/**
 * What the pane may show of a selected row: a picture the Viewer opens, the
 * first lines of a small file, or nothing. Folders and empty files have no
 * preview; a video neither.
 */
export function previewOf(
  e: Pick<Entry, 'dir' | 'size'>,
  media: 'picture' | 'video' | null,
): Preview {
  if (e.dir || e.size === 0 || media === 'video') return 'none'
  if (media === 'picture') return e.size <= PREVIEW_PICTURE_MAX ? 'picture' : 'tooLarge'
  return e.size <= PREVIEW_TEXT_MAX ? 'text' : 'tooLarge'
}

/**
 * The first lines of data as text, or null when it is not text: a NUL byte
 * in its first 8 KB, as git and grep decide.
 */
export function textHead(data: Uint8Array, lines = PREVIEW_LINES): string | null {
  if (data.subarray(0, 8192).includes(0)) return null
  const text = new TextDecoder().decode(data)
  return text.split('\n', lines).join('\n')
}

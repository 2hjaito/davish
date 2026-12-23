// What the Size column shows for each row, given what is known about the
// folder on screen. A folder never shows a number that is not its size: du
// calls a locked 50 MB folder 4 KB, and SFTP every folder.
import type { Entry, FolderSizes } from '../../lib/api/files'

/** What is known about the subfolders of the folder on screen. */
export type Measured =
  | { state: 'off' | 'sftpOnly' | 'pending' }
  | { state: 'failed'; message: string }
  | { state: 'done'; dir: string; sizes: FolderSizes }

export type NoSize = 'link' | 'locked' | 'otherDisk' | 'timeout' | 'failed' | 'sftpOnly'

export type SizeCell =
  | { kind: 'bytes'; bytes: number; atLeast: boolean }
  | { kind: 'pending' }
  /** why is null when nothing was asked: the setting is off. */
  | { kind: 'none'; why: NoSize | null }

const none = (why: NoSize | null): SizeCell => ({ kind: 'none', why })

function folderCells(m: Measured): (e: Entry) => SizeCell {
  switch (m.state) {
    case 'off':
      return () => none(null)
    case 'sftpOnly':
      return () => none('sftpOnly')
    case 'pending':
      return () => ({ kind: 'pending' })
    case 'failed':
      return () => none('failed')
    case 'done': {
      const { folders, partial } = m.sizes
      const known = new Map(folders.map((f) => [f.path, f]))
      const locked = new Set(m.sizes.locked)
      const allLocked = locked.has(m.dir)
      return (e) => {
        const f = known.get(e.path)
        if (f) return { kind: 'bytes', bytes: f.size, atLeast: f.atLeast }
        if (allLocked || locked.has(e.path)) return none('locked')
        return none(partial ? 'timeout' : 'otherDisk')
      }
    }
  }
}

/** The Size cell of any row. Folders are looked up in a map built once per measurement. */
export function sizeCells(m: Measured): (e: Entry) => SizeCell {
  const folder = folderCells(m)
  const measures = m.state !== 'off' && m.state !== 'sftpOnly'
  return (e) => {
    if (!e.dir) return { kind: 'bytes', bytes: e.size, atLeast: false }
    if (e.kind === 'link' && measures) return none('link')
    return folder(e)
  }
}

/**
 * What the selected rows weigh together. atLeast when a folder among them is
 * not fully known; with the setting off folders just do not count.
 */
export function selectionSize(
  entries: readonly Entry[],
  cell: (e: Entry) => SizeCell,
): { bytes: number; atLeast: boolean } {
  let bytes = 0
  let atLeast = false
  for (const e of entries) {
    const c = cell(e)
    if (c.kind === 'bytes') {
      bytes += c.bytes
      atLeast ||= c.atLeast
    } else if (c.kind === 'pending' || (c.why !== null && c.why !== 'link')) atLeast = true
  }
  return { bytes, atLeast }
}

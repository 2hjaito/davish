// One sudo confirmation per folder tree: once the user has confirmed
// "List as root" for a folder in a Files window, a folder at or below it
// that the SSH user may not list is listed as root without asking again.
// Everything else lists the usual way, as before.

import { toUserError } from '../../lib/api/errors'
import type { Entry } from '../../lib/api/files'
import { within } from './listing'

export interface TreeIO {
  /** The usual listing, as the SSH user. */
  list: (dir: string) => Promise<Entry[]>
  /** The listing through sudo; null when the user cancelled the password prompt. */
  listAsRoot: (dir: string) => Promise<Entry[] | null>
}

/** Whether path is one of the confirmed folders or below one. */
export function insideAny(path: string, trees: readonly string[]): boolean {
  return trees.some((tree) => within(path, tree))
}

/**
 * Lists dir the usual way; when that is refused (FS_PERMISSION_DENIED)
 * and dir is inside a confirmed folder, lists it as root instead. The
 * usual way goes first so readable and symlinked folders list as they
 * always did. Cancelling the password re-throws the refusal, so the
 * window can offer "Open with sudo" again; anything else is thrown as is.
 */
export async function listUnder(
  dir: string,
  trees: readonly string[],
  io: TreeIO,
): Promise<Entry[]> {
  try {
    return await io.list(dir)
  } catch (e) {
    if (toUserError(e).code !== 'FS_PERMISSION_DENIED' || !insideAny(dir, trees)) throw e
    const entries = await io.listAsRoot(dir)
    if (entries === null) throw e
    return entries
  }
}

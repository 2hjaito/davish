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

export interface SudoIO {
  /** The command as it runs with sudo, for the password prompt. */
  command: (dir: string) => Promise<string>
  /** The root listing itself; SUDO_PASSWORD_REQUIRED once the password is gone. */
  list: (dir: string) => Promise<Entry[]>
  /** withSudo for this server: false when the user cancelled the prompt. */
  withSudo: (command: string, act: () => Promise<unknown>) => Promise<boolean>
}

/**
 * The root half of a TreeIO. ask is false for reloads nobody asked for
 * (the server came back, an upload landed): they never open the password
 * prompt, so a password that is gone shows the banner instead.
 */
export function rootListing(io: SudoIO, ask: boolean): TreeIO['listAsRoot'] {
  return async (dir) => {
    if (!ask) return io.list(dir)
    let entries: Entry[] = []
    const run = async () => void (entries = await io.list(dir))
    return (await io.withSudo(await io.command(dir), run)) ? entries : null
  }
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

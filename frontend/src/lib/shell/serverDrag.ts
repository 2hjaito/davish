// Dragging a server: inside its folder and between folders. Both lists that
// show servers (the picker in the menu and the rail on the desktop's edge) let
// a row be dragged, and both mean the same thing by it — a new place in the
// list, and, when the row lands in another folder, a new folder for it.
import { draftOf } from '../api/servers'
import { type Server, servers } from '../stores/servers.svelte'

/** Folders are compared folded: "Prod" and "prod" are one folder. */
export function folderKey(name?: string): string {
  return (name ?? '').trim().toLowerCase()
}

/** The list with the dragged server moved to where overId sits. */
export function reordered(list: readonly Server[], dragging: string, overId: string): Server[] {
  const ids = list.map((s) => s.id)
  const from = ids.indexOf(dragging)
  const to = ids.indexOf(overId)
  if (from < 0 || to < 0) return [...list]
  ids.splice(to, 0, ...ids.splice(from, 1))
  return byIds(list, ids)
}

/** The list with the dragged server moved to the end of the folder's rows. */
export function intoFolder(list: readonly Server[], dragging: string, folder: string): Server[] {
  const key = folderKey(folder)
  const ids = list.filter((s) => s.id !== dragging).map((s) => s.id)
  let at = -1
  list.forEach((s) => {
    if (s.id !== dragging && folderKey(s.group) === key) at = ids.indexOf(s.id)
  })
  if (at < 0) return [...list]
  ids.splice(at + 1, 0, dragging)
  return byIds(list, ids)
}

function byIds(list: readonly Server[], ids: readonly string[]): Server[] {
  const byId = new Map(list.map((s) => [s.id, s]))
  return ids.flatMap((id) => byId.get(id) ?? [])
}

/**
 * What a drop means, saved. The row keeps the place it was drawn in, and when
 * that place belongs to another folder the server moves into it: the folder is
 * saved first — a save reloads the list — and the order after it, so a failure
 * of either is reported rather than leaving a list that looks moved and is not.
 */
export async function dropServer(
  id: string,
  order: readonly string[],
  folder: string | null,
): Promise<void> {
  const srv = servers.list.find((s) => s.id === id)
  if (!srv) return
  if (folder !== null && folderKey(folder) !== folderKey(srv.group)) {
    await servers.save({ ...draftOf(srv), group: folder })
  }
  await servers.reorder([...order])
}

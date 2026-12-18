// Which server is the open workspace. A Remote Desktop server is never
// chosen here: selecting one starts the system client, and that must be a
// click on the server, not a side effect of deleting, restoring or starting.

export interface WorkspaceServer {
  id: string
  protocol?: string
}

/**
 * The workspace to show for a saved id. An RDP server, or an id that is
 * gone, yields the first server that is not RDP, or '' when there is none.
 */
export function workspaceToOpen(list: readonly WorkspaceServer[], savedId: string): string {
  const saved = list.find((s) => s.id === savedId)
  if (saved && saved.protocol !== 'rdp') return saved.id
  return list.find((s) => s.protocol !== 'rdp')?.id ?? ''
}

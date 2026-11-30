// "Open with sudo" in the Editor (issue #177): the user asked to work on the
// file as root, so the tab ends up ready to save as root, not read-only with
// a second "Edit with sudo" to press.
import type { Access } from '../../lib/api/files'

/**
 * Whether a file opened with sudo saves through sudo. A file the SSH user
 * may write saves as usual: a save as root asks to confirm its command
 * every time, which would buy nothing there.
 */
export function savesAsRoot(access: Access): boolean {
  return !access.writable
}

/**
 * What "Open with sudo" does to a file already open in a tab: read it
 * through sudo when its plain read failed, edit it as root when it is open
 * but may not be written, and nothing while it loads.
 */
export function sudoOpen(tab: {
  state: 'loading' | 'ready' | 'error'
  access?: Access
}): 'read' | 'edit' | 'none' {
  if (tab.state === 'error') return 'read'
  if (tab.state === 'ready' && tab.access && savesAsRoot(tab.access)) return 'edit'
  return 'none'
}

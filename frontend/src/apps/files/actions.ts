// What can be done to a file or folder, from the drag menu or the keyboard.
import { looksLikeSQLite } from '../../lib/api/database'
import type { ArchiveFormat, Entry } from '../../lib/api/files'
import type { IconName } from '../../lib/ui/icons'

export type ActionId =
  'editor' | 'terminal' | 'rename' | 'delete' | 'copyPath' | 'compress' | 'desktop'

export interface ActionDef {
  id: ActionId
  icon: IconName
}

export const ACTIONS: Record<ActionId, ActionDef> = {
  editor: { id: 'editor', icon: 'editor' },
  terminal: { id: 'terminal', icon: 'terminal' },
  rename: { id: 'rename', icon: 'rename' },
  delete: { id: 'delete', icon: 'trash' },
  copyPath: { id: 'copyPath', icon: 'copy' },
  compress: { id: 'compress', icon: 'archive' },
  desktop: { id: 'desktop', icon: 'pin' },
}

/**
 * The petals of the drag menu, clockwise from the top. Files and
 * folders get the actions that fit them; the rest stay on the keyboard.
 */
export function petalsFor(e: Pick<Entry, 'dir'>): ActionId[] {
  return e.dir
    ? ['terminal', 'rename', 'delete', 'compress', 'desktop']
    : ['editor', 'rename', 'delete', 'copyPath', 'desktop']
}

/** What the right-click menu offers; null is a divider. */
export type MenuId =
  | ActionId
  | 'open'
  | 'openTab'
  | 'sudoOpen'
  | 'database'
  | 'run'
  | 'download'
  | 'permissions'
  | 'move'
  | 'newFile'
  | 'newFolder'
  | 'refresh'

/**
 * A file named like a SQLite database also opens in Database; one that
 * runs (see runnable) is offered Run in Terminal.
 */
export function menuFor(
  e?: Pick<Entry, 'dir' | 'name'> & Partial<Pick<Entry, 'kind' | 'perm'>>,
): (MenuId | null)[] {
  return [
    'open',
    'sudoOpen',
    ...(e?.dir ? (['openTab'] as const) : []),
    ...(e && !e.dir && looksLikeSQLite(e.name) ? (['database'] as const) : []),
    ...(e && runnable(e) ? (['run'] as const) : []),
    'terminal',
    null,
    'desktop',
    'download',
    'copyPath',
    null,
    'rename',
    'move',
    'compress',
    // A link's mode is that of what it points to; it is changed there.
    ...(e?.kind === 'link' ? [] : (['permissions'] as const)),
    null,
    'delete',
  ]
}

/**
 * The menu of a folder named in the sidebar or the path bar. A folder of
 * another server is not pinned: the desktop belongs to the server in use.
 */
export function folderMenu(sameServer: boolean): (MenuId | null)[] {
  return [
    'open',
    ...(sameServer ? (['openTab'] as const) : []),
    'terminal',
    null,
    ...(sameServer ? (['desktop'] as const) : []),
    'copyPath',
  ]
}

/** The menu of empty space, which acts on the folder on screen. */
export function blankMenu(): (MenuId | null)[] {
  return ['newFile', 'newFolder', null, 'terminal', 'desktop', 'copyPath', null, 'refresh']
}

/** Actions that run a command. An SFTP-only server shows them disabled. */
const NEEDS_SHELL = new Set<MenuId>([
  'terminal',
  'run',
  'compress',
  'sudoOpen',
  'database',
  'permissions',
])

/** Whether this menu entry needs a shell, so an SFTP-only server cannot run it. */
export function needsShell(id: MenuId): boolean {
  return NEEDS_SHELL.has(id)
}

/**
 * Whether a file can be run from Files: it has an execute bit, or is named
 * as a shell script. Only offered, never run: see runLine.
 */
export function runnable(e: Pick<Entry, 'dir' | 'name'> & Partial<Pick<Entry, 'perm'>>): boolean {
  return !e.dir && (((e.perm ?? 0) & 0o111) !== 0 || /\.sh$/i.test(e.name))
}

/**
 * The line Run in Terminal types in the file's folder, for the user to read
 * and run with Enter: ./name when it can be executed, else sh ./name. The
 * name is quoted unless it holds only characters a shell leaves alone.
 */
export function runLine(e: Pick<Entry, 'name'> & Partial<Pick<Entry, 'perm'>>): string {
  const self = /^[\w.+@%=:,-]+$/.test(e.name)
    ? './' + e.name
    : `./'${e.name.replaceAll("'", `'\\''`)}'`
  return ((e.perm ?? 0) & 0o111) !== 0 ? self : 'sh ' + self
}

export const FORMATS: { id: ArchiveFormat; label: string }[] = [
  { id: 'zip', label: 'ZIP' },
  { id: 'tar.gz', label: 'GZ' },
  { id: 'tar', label: 'TAR' },
]

/** Why newName cannot be used, or null when it can. */
export function renameProblem(oldName: string, newName: string): 'empty' | 'slash' | 'same' | null {
  const n = newName.trim()
  if (n === '' || n === '.' || n === '..') return 'empty'
  if (n.includes('/') || n.includes('\0')) return 'slash'
  if (n === oldName) return 'same'
  return null
}

/** The part of a name to preselect when renaming: all but the extension. */
export function stemLength(name: string): number {
  const dot = name.lastIndexOf('.')
  return dot > 0 ? dot : name.length
}

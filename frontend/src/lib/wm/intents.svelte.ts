// How one app opens another (.claude/docs/ARCHITECTURE.md §5.2), without apps
// importing the registry that imports them.
import type { LogSource } from '../api/logs'
import {
  parseLink,
  pendingAccessSection,
  pendingAccountLink,
  pendingLink,
  pendingRevoke,
} from '../deeplink.svelte'
import { t } from '../i18n'
import { servers } from '../stores/servers.svelte'
import { sqliteFiles } from '../stores/sqliteFiles.svelte'
import { type WindowState, wm } from './windowManager.svelte'

/** A window, as a request names it: which window may take the request. */
type Taker = Pick<WindowState, 'id' | 'serverID'>

/**
 * Requests waiting for an app's window, which takes them. One goes to the
 * window it was sent to, when the app has several on the server (#557), else
 * to the app's window there.
 */
class WindowRequests<R extends { serverID: string; windowId?: string }> {
  list = $state<R[]>([])

  #mine(r: R, win: Taker): boolean {
    return r.serverID === win.serverID && (r.windowId === undefined || r.windowId === win.id)
  }

  /** Whether a request waits for win. */
  waiting(win: Taker): boolean {
    return this.list.some((r) => this.#mine(r, win))
  }

  /** Removes and returns the requests for win. */
  take(win: Taker): R[] {
    const taken = this.list.filter((r) => this.#mine(r, win))
    if (taken.length > 0) this.list = this.list.filter((r) => !taken.includes(r))
    return taken
  }
}

/** Default window sizes the registry shares, for apps opened from here. */
export const TRANSFERS_SIZE = { w: 460, h: 360 }
export const TERMINAL_SIZE = { w: 720, h: 470 }
export const EDITOR_SIZE = { w: 720, h: 500 }
export const LOGS_SIZE = { w: 820, h: 500 }
export const AUDIT_SIZE = { w: 620, h: 440 }
export const FILES_SIZE = { w: 640, h: 440 }
export const BROWSER_SIZE = { w: 1100, h: 720 }
export const DISK_SIZE = { w: 900, h: 580 }
export const SERVICES_SIZE = { w: 900, h: 580 }
export const DOCKER_SIZE = { w: 900, h: 580 }
export const SERVERS_SIZE = { w: 980, h: 620 }
export const SNIPPETS_SIZE = { w: 640, h: 520 }
export const WIDGETS_SIZE = { w: 600, h: 500 }
export const DATABASE_SIZE = { w: 640, h: 560 }
export const PACKAGES_SIZE = { w: 960, h: 600 }
export const VIEWER_SIZE = { w: 860, h: 600 }
export const USERS_SIZE = { w: 960, h: 660 }

/** Shows the Transfers window in serverID's workspace. */
export function openTransfers(serverID: string) {
  wm.openOrFocus('transfers', serverID, { title: t.apps.transfers, size: TRANSFERS_SIZE })
}

/** Shows every server at a glance, in serverID's workspace. */
export function openServers(serverID: string) {
  wm.openOrFocus('servers', serverID, { title: t.apps.servers, size: SERVERS_SIZE })
}

/** Shows Users in serverID's workspace (ADR 0057). */
export function openUsers(serverID: string) {
  wm.openOrFocus('users', serverID, { title: t.apps.users, size: USERS_SIZE })
}

/**
 * Shows Davish Access (ADR 0051) in serverID's workspace: its sections in
 * the Users app since ADR 0057 step 6.
 */
export function openAccess(
  serverID: string,
  section: 'server' | 'approve' | 'log' | 'mine' = 'server',
) {
  pendingAccessSection.serverID = serverID
  pendingAccessSection.section = section
  openUsers(serverID)
}

/**
 * Opens a davish:// link: Davish Access in serverID's workspace, with the
 * text the link carries filled in on its tab. False when it is not one.
 */
export function openAccessLink(serverID: string, url: string): boolean {
  const link = parseLink(url)
  if (!link) return false
  if (link.tab === 'account' || link.tab === 'accountApprove') {
    pendingAccountLink.link = link
    openUsers(serverID)
    return true
  }
  pendingLink.link = link
  pendingLink.serverID = serverID
  openAccess(serverID, link.tab === 'approve' ? 'approve' : 'mine')
  return true
}

/**
 * Opens Davish Access in serverID's workspace on the confirmation that
 * revokes certificate serial (a login notice's button).
 */
export function openAccessRevoke(serverID: string, serial: string) {
  pendingRevoke.serverID = serverID
  pendingRevoke.serial = serial
  openAccess(serverID, 'log')
}

/** Shows the saved commands in serverID's workspace. */
export function openSnippets(serverID: string) {
  wm.openOrFocus('snippets', serverID, { title: t.apps.snippets, size: SNIPPETS_SIZE })
}

/** Adds a SQLite file to Database and shows it, in serverID's workspace. */
export function openSQLite(serverID: string, path: string) {
  sqliteFiles.add(serverID, path)
  wm.openOrFocus('database', serverID, { title: t.apps.database, size: DATABASE_SIZE })
}

/** Shows the command log, in the active workspace. */
export function openAudit(serverID: string) {
  wm.openOrFocus('audit', serverID, { title: t.apps.audit, size: AUDIT_SIZE })
}

export interface TerminalRequest {
  serverID: string
  /** Folder to start in; the home folder when not given. */
  dir?: string
  /** Typed at the prompt without Enter, for the user to check and run. */
  input?: string
  /** Nonce of the deploy run input starts, whose progress the tab shows. */
  deploy?: string
  /** Press Enter after input: the user already confirmed it in a dialog. */
  run?: boolean
  /**
   * input is the user's own text (a saved command, or a line typed in
   * Spotlight), typed as written, new lines included. Text Davish builds from what a server returns is never own:
   * it goes through typeInput's check (GHSA-rxw6-gjr8-wqrr).
   */
  own?: boolean
  /** The window to open the tab in, when the app has several. */
  windowId?: string
  /** Ctrl or Shift was held for the action: open a tab, do not reuse one. */
  forceNew?: boolean
}

// A Ctrl- or Shift-click asks for a tab of its own, the way a browser and an
// editor give one (issue #670). The modifier is read where the click lands, so
// that no call site has to carry it: pointerdown remembers it, and click
// forgets it once the button's own handler has run.
let plainClick = true
if (typeof window !== 'undefined') {
  window.addEventListener(
    'pointerdown',
    (e) => {
      plainClick = !(e.ctrlKey || e.shiftKey || e.metaKey)
    },
    true,
  )
  window.addEventListener('click', () => {
    plainClick = true
  })
}

/** Whether the click that caused this action held Ctrl, Shift or ⌘. */
function clickedWithModifier(): boolean {
  return !plainClick
}

/** Folders waiting for a terminal tab; the Terminal app takes them. */
export const terminalRequests = new WindowRequests<TerminalRequest>()

/**
 * Opens a terminal tab in dir, in serverID's Terminal window. input is
 * typed at the prompt but not run: commands needing root are prefilled
 * this way and the user presses Enter (.claude/docs/SECURITY.md).
 */
export function openTerminalAt(
  serverID: string,
  dir: string | undefined,
  input?: string,
  deploy?: string,
  run?: boolean,
) {
  const win = focusTerminal(serverID)
  if (win)
    terminalRequests.list.push({
      serverID,
      dir,
      input,
      deploy,
      run,
      forceNew: clickedWithModifier(),
      windowId: win.id,
    })
}

/**
 * Types the user's own command (a saved command, or a line typed in
 * Spotlight) at the prompt of a new tab, as written: a saved command may hold
 * several lines. Never for text built from a server's answer.
 */
export function typeOwnCommand(serverID: string, command: string) {
  const win = focusTerminal(serverID)
  if (win) terminalRequests.list.push({ serverID, input: command, own: true, windowId: win.id })
}

/** Brings serverID's front Terminal window forward, opening one if needed. */
export function focusTerminal(serverID: string): WindowState | undefined {
  return wm.reveal('terminal', serverID, { title: t.apps.terminal, size: TERMINAL_SIZE })
}

export interface EditorRequest {
  serverID: string
  path: string
  /** 1-based line to show, e.g. from a log line. */
  line?: number
  /** Read it through sudo, after the user saw the command (issue #177). */
  asRoot?: boolean
}

/** Files waiting to open in the Editor; the Editor app takes them. */
class EditorRequests {
  list = $state<EditorRequest[]>([])

  /** Removes and returns the requests for serverID. */
  take(serverID: string): EditorRequest[] {
    const mine = this.list.filter((r) => r.serverID === serverID)
    if (mine.length > 0) this.list = this.list.filter((r) => r.serverID !== serverID)
    return mine
  }
}

export const editorRequests = new EditorRequests()

/** Opens path in serverID's Editor window, at line when given. */
export function openFileInEditor(serverID: string, path: string, line?: number, asRoot?: boolean) {
  editorRequests.list.push({ serverID, path, line, asRoot })
  wm.openOrFocus('editor', serverID, { title: t.apps.editor, size: EDITOR_SIZE })
}

export interface LogsRequest {
  serverID: string
  source: LogSource
  /** The window to follow it in, when the app has several. */
  windowId?: string
}

/** Sources waiting to be followed; the Logs app takes them. */
export const logsRequests = new WindowRequests<LogsRequest>()

/** Follows source in serverID's Logs window, as from Services or Docker. */
export function openLogs(serverID: string, source: LogSource) {
  const win = wm.reveal('logs', serverID, { title: t.apps.logs, size: LOGS_SIZE })
  if (win) logsRequests.list.push({ serverID, source, windowId: win.id })
}

export interface FilesRequest {
  serverID: string
  /** The folder to show; empty keeps the one on screen. */
  path: string
  /** Files on this device to upload where the person chooses (a phone's share). */
  upload?: string[]
  /** The window to show it in, when the app has several. */
  windowId?: string
}

/** Folders waiting to be shown; the Files app takes them. */
export const filesRequests = new WindowRequests<FilesRequest>()

/**
 * Shows path in serverID's Files window, switching to that server's
 * workspace: from another server's Files sidebar, or a finished copy.
 */
/**
 * Opens Files on serverID with files on this device waiting to be uploaded:
 * the person goes to the folder, then uploads them there (a phone's share).
 */
export function uploadToFiles(serverID: string, paths: string[]) {
  const win = wm.reveal('files', serverID, { title: t.apps.files, size: FILES_SIZE })
  if (win) filesRequests.list.push({ serverID, path: '', upload: paths, windowId: win.id })
}

export function openFilesAt(serverID: string, path: string) {
  servers.select(serverID)
  const win = wm.reveal('files', serverID, { title: t.apps.files, size: FILES_SIZE })
  if (win) filesRequests.list.push({ serverID, path, windowId: win.id })
}

/**
 * The folder each Files window shows, by window id, for a new window to
 * start in. A plain record: it is read once, when the window opens.
 */
export const filesFolders: Record<string, string> = {}

/**
 * Starts a window opened beside from (#557) where from is: a new Files
 * window shows the same folder. Other apps start as they always do.
 */
export function seedNewWindow(from: WindowState | undefined, to: WindowState) {
  if (to.appId !== 'files' || from?.appId !== 'files' || from.serverID !== to.serverID) return
  const path = filesFolders[from.id]
  if (path) filesRequests.list.push({ serverID: to.serverID, path, windowId: to.id })
}

export interface SelectRequest {
  appId: 'services' | 'docker' | 'packages' | 'keys' | 'disk' | 'browser' | 'nginx'
  serverID: string
  /**
   * A unit name, a container name, a program id, a Keys filter, a mount, or
   * for nginx the upstream of a new site to offer. Empty when the request
   * names a section instead, as the security alert on a server card does.
   */
  key: string
  /** The section to show, for an app that has them: Packages' Updates. */
  filter?: 'apps' | 'updates' | 'installed'
}

/** Items waiting to be selected in their app; Services and Docker take them. */
class SelectRequests {
  list = $state<SelectRequest[]>([])

  /** Removes and returns the latest request for appId on serverID. */
  take(appId: SelectRequest['appId'], serverID: string): SelectRequest | undefined {
    const mine = this.list.filter((r) => r.appId === appId && r.serverID === serverID)
    if (mine.length > 0) this.list = this.list.filter((r) => !mine.includes(r))
    return mine[mine.length - 1]
  }
}

export const selectRequests = new SelectRequests()

/** Opens the Disk app on serverID at mount, switching to that workspace. */
export function openDisk(serverID: string, mount: string) {
  servers.select(serverID)
  openSelected('disk', serverID, mount, { title: t.apps.disk, size: DISK_SIZE })
}

/** Opens a port of serverID in the Browser app. */
export function openInBrowser(serverID: string, port: number) {
  openSelected('browser', serverID, `localhost:${port}`, {
    title: t.apps.browser,
    size: BROWSER_SIZE,
  })
}

export const NGINX_SIZE = { w: 920, h: 600 }

/** Opens Packages on serverID at its Updates section, where a security alert points. */
export function openPackagesUpdates(serverID: string) {
  servers.select(serverID)
  selectRequests.list.push({ appId: 'packages', serverID, key: '', filter: 'updates' })
  wm.openOrFocus('packages', serverID, { title: t.apps.packages, size: PACKAGES_SIZE })
}

/** Opens Nginx on serverID with a new site offered for upstream (host:port). */
export function publishSite(serverID: string, upstream: string) {
  openSelected('nginx', serverID, upstream, { title: t.apps.nginx, size: NGINX_SIZE })
}

/** Opens appId on serverID with key selected, as Spotlight does. */
export function openSelected(
  appId: SelectRequest['appId'],
  serverID: string,
  key: string,
  opts: { title: string; size: { w: number; h: number } },
) {
  selectRequests.list.push({ appId, serverID, key })
  wm.openOrFocus(appId, serverID, opts)
}

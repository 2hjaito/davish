<script lang="ts">
  import { claimBack } from '../../lib/ui/backStack'
  import { useAppMenu } from '../../lib/shell/menus.svelte'
  import { tick, untrack } from 'svelte'

  import { toUserError } from '../../lib/api/errors'
  import { copyText } from '../../lib/api/clipboard'
  import {
    type Entry,
    filesCancelSearch,
    filesFolderSizes,
    filesHome,
    filesList,
    filesListAsRoot,
    filesPlanListAsRoot,
    type RootReadPlan,
    filesSearch,
    filesStat,
    type SearchHit,
    type SearchMode,
    type SearchResult,
  } from '../../lib/api/files'
  import { hasRuntime } from '../../lib/api/runtime'
  import { withSudo } from '../../lib/stores/sudoPrompt.svelte'
  import ConfirmCommand from '../../lib/ui/ConfirmCommand.svelte'
  import {
    registerDropTarget,
    transferCopy,
    transferDownload,
    transferPickFiles,
    transferPickFolder,
    transferPlanUpload,
    transferUpload,
    type UploadItem,
    type UploadRequest,
  } from '../../lib/api/transfer'
  import { formatBytes, formatPct } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import { titled } from '../../lib/keys/bindings.svelte'
  import { useCommands } from '../../lib/keys/handlers.svelte'
  import { load, save } from '../../lib/stores/persist'
  import { notifications } from '../../lib/stores/notifications.svelte'
  import { servers } from '../../lib/stores/servers.svelte'
  import { settings } from '../../lib/stores/settings.svelte'
  import { landingKey, summarize, transfers } from '../../lib/stores/transfers.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import type { IconName } from '../../lib/ui/icons'
  import { getWindowContext } from '../../lib/wm/context'
  import {
    filesFolders,
    filesRequests,
    openFileInEditor,
    openFilesAt,
    openTransfers,
  } from '../../lib/wm/intents.svelte'
  import { isMedia } from '../../lib/api/media'
  import { openFileInViewer } from '../viewer/requests.svelte'
  import TitleBar from '../../lib/wm/TitleBar.svelte'
  import type { AppProps } from '../types'
  import type { ActionId } from './actions'
  import CopyToDialog from './CopyToDialog.svelte'
  import DetailsPane from './DetailsPane.svelte'
  import FileActions from './FileActions.svelte'
  import FileList from './FileList.svelte'
  import { FolderMeasure } from './folderMeasure.svelte'
  import { selectionSize, sizeCells } from './folderSizes'
  import {
    baseName,
    crumbs,
    filterEntries,
    nextOrder,
    parentPath,
    SORT_KEYS,
    type SortKey,
    type SortOrder,
    sortEntries,
    visibleEntries,
    within,
  } from './listing'
  import { cameFrom, type FolderView, lastDir, rememberDir } from './memory'
  import { forgetRecent, recentDirs, rememberRecent } from './recent'
  import { type FilesTab, makeTab, savedTabs, saveTabs, stepTab, withoutTab } from './tabs'
  import { mockFolderSizes, mockHome, mockIsDir, mockList } from './mockFs'
  import { folderOpensAt, insideAny, listUnder, rootListing, type SudoIO } from './rootTrees'
  import { contentAllowed, mockSearch, modeOf, type Scope, SCOPES, searchToken } from './search'
  import SearchResults from './SearchResults.svelte'
  import { keep, NONE, ordered, type Selection, single } from './selection'
  import { type DropTarget, dropping, dropTargetAt, homes } from './remotes.svelte'
  import UploadConflictDialog, { type Answer } from './UploadConflictDialog.svelte'

  let { win }: AppProps = $props()

  const ctx = getWindowContext()

  const saved = load('files', { order: { key: 'name', desc: false } as SortOrder })
  let order = $state<SortOrder>(
    SORT_KEYS.includes(saved.order.key) ? saved.order : { key: 'name', desc: false },
  )
  $effect(() => save('files', { order }))

  let home = $state<string | null>(null)
  /** The folder on screen; it only changes once its listing has arrived. */
  let cwd = $state<string | null>(null)
  /** A folder another window asked for before the first listing: start there. */
  let asked: string | null = null
  let listing = $state.raw<Entry[]>([])
  let fetchedAt = $state(new Date())
  let loading = $state(false)
  let error = $state('')
  /** The folder whose listing was refused: sudo may be able to list it. */
  let denied = $state<string | null>(null)
  /**
   * The folders confirmed through "List as root" in this window; inside
   * them a refused folder lists as root without asking again. Not reactive:
   * only read when listing.
   */
  const trees: string[] = []
  /** Whether the folder on screen was listed as root: its links open where they point. */
  let listedAsRoot = false
  /** Listing through sudo waits for the user to see the command. */
  let rootAsk = $state.raw<{ dir: string; plan: RootReadPlan } | null>(null)
  let query = $state('')
  /** Where the search box looks; tree and content search the server on Enter. */
  let scope = $state<Scope>('here')
  let matchCase = $state(false)
  /** The server search on screen, in place of the listing. */
  let found = $state<{
    from: string
    query: string
    mode: SearchMode
    matchCase: boolean
    result: SearchResult | null
    error: string
    token: string
  } | null>(null)
  const searching = $derived(found !== null && found.result === null && found.error === '')
  /** Folders opened lately on this server, newest first (the sidebar's Recent). */
  let recent = $state<string[]>(untrack(() => recentDirs(win.serverID)))
  let sel = $state.raw<Selection>(NONE)
  /** The row the keyboard is on; single-item actions use it. */
  const selected = $derived(sel.focus)
  /** More than one row selected: only Download and Delete act on them all. */
  const many = $derived(sel.paths.size > 1)
  let back = $state<string[]>([])
  let forward = $state<string[]>([])
  /**
   * The window's tabs. The one on screen is tabs[active]; while it shows,
   * its folder and history live in cwd, back and forward.
   */
  let tabs = $state<FilesTab[]>([makeTab()])
  let active = $state(0)
  /** A tab switch is listing the other folder: nothing to copy yet. */
  let switching = false
  let search = $state<HTMLInputElement>()
  let main = $state<HTMLDivElement>()
  let root = $state<HTMLDivElement>()
  let list = $state<ReturnType<typeof FileList>>()
  let actions = $state<ReturnType<typeof FileActions>>()
  /** A short confirmation in the path bar, like "path copied". */
  let flash = $state('')
  let flashTimer: ReturnType<typeof setTimeout> | undefined
  // Scroll and selection of folders already visited in this window, so
  // coming back lands where the user left off. Not reactive: only read
  // when arriving in a folder.
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- read on arrival only
  const views = new Map<string, FolderView>()
  /** The name clash being asked about, and how to answer it. */
  let conflict = $state<{
    item: UploadItem
    remaining: number
    answer: (a: Answer) => void
  } | null>(null)

  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  const sftpOnly = $derived(server?.protocol === 'sftp')
  const connected = $derived(!hasRuntime || server?.state === 'connected')
  /** What the folder holds, less the hidden names when Settings says so. */
  const visible = $derived(visibleEntries(listing, settings.filesShowHidden))
  /** The sizes of the folders on screen, when Settings asks for them. */
  const measure = new FolderMeasure(
    hasRuntime
      ? { measure: filesFolderSizes, cancel: (token) => void filesCancelSearch(token) }
      : { measure: (_id, dir) => mockFolderSizes(dir), cancel: () => {} },
  )
  const cell = $derived(sizeCells(measure.current))
  const folderBytes = (e: Entry) => {
    const c = cell(e)
    return c.kind === 'bytes' ? c.bytes : null
  }
  const entries = $derived(
    filterEntries(sortEntries(visible, order, folderBytes), scope === 'here' ? query : ''),
  )
  // Every listing is a new array, so a refresh measures again. Whatever ends
  // this run (another folder, the setting, the window closing) ends the du.
  $effect(() => {
    const dir = cwd
    const here = listing
    if (!settings.filesFolderSizes || !connected || dir === null) {
      untrack(() => measure.stop())
      return
    }
    if (sftpOnly) {
      untrack(() => measure.stop({ state: 'sftpOnly' }))
      return
    }
    untrack(() => measure.start(win.serverID, dir, here))
    return () => untrack(() => measure.stop({ state: 'pending' }))
  })
  // A row the filter hides, or a reload took away, leaves the selection:
  // nothing acts on a row that is not on screen.
  $effect(() => {
    const rows = entries.map((e) => e.path)
    untrack(() => (sel = keep(sel, rows)))
  })
  const title = $derived(cwd === null ? (server?.name ?? '') : baseName(cwd))
  const busy = $derived(summarize(transfers.list, win.serverID))
  const canTransfer = $derived(hasRuntime && connected && cwd !== null)

  interface Place {
    label: string
    path: string
    icon: IconName
  }

  const places = $derived<Place[]>([
    ...(home ? [{ label: t.files.home, path: home, icon: 'home' as const }] : []),
    { label: t.files.root, path: '/', icon: 'disk' },
    { label: '/etc', path: '/etc', icon: 'folderConfig' },
    { label: '/var/log', path: '/var/log', icon: 'folderLogs' },
    { label: '/opt', path: '/opt', icon: 'package' },
    { label: '/tmp', path: '/tmp', icon: 'folderTemp' },
  ])
  interface RemotePlace {
    label: string
    path: string
    icon: IconName
    title: string
  }

  /** Every other server, with its home and last folder: drop targets for copies. */
  const others = $derived(
    servers.list
      .filter((s) => s.id !== win.serverID)
      .map((s) => {
        const online = !hasRuntime || s.state === 'connected'
        const home = homes.byServer[s.id]
        const last = lastDir(s.id)
        const places: RemotePlace[] = []
        if (home) places.push({ label: t.files.home, path: home, icon: 'home', title: home })
        if (last && last !== home)
          places.push({ label: baseName(last) || '/', path: last, icon: 'folder', title: last })
        if (places.length === 0)
          places.push({ label: t.files.root, path: '/', icon: 'disk', title: '/' })
        return { server: s, online, places }
      }),
  )

  // Ask each connected server where its home is, once.
  $effect(() => {
    for (const o of others) if (o.online) homes.ensure(o.server.id)
  })

  /** The folder row of this list a drag of several is over, highlighted. */
  let moveHover = $state<string | null>(null)
  /** The folder row under the pointer, if any, for a drag of several. */
  function folderAt(x: number, y: number): Entry | null {
    const row = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-path]')
    const p = row?.dataset.path
    return entries.find((e) => e.path === p && e.dir && e.kind === 'dir') ?? null
  }
  /** The other server's folder a drag is over, highlighted. */
  let dropHover = $state<DropTarget | null>(null)
  /** The entry being sent to another server from the keyboard. */
  let copying = $state<Entry[] | null>(null)

  /** Highlights the drop target, here or in the other Files window. */
  function hoverDrop(target: DropTarget | null) {
    dropHover = target
    dropping.win = target?.win ?? ''
    dropping.path = target?.win ? target.path : ''
  }

  /**
   * Dropped on a target: another server copies; another window of this
   * server moves, asked first like a drag onto a folder here.
   */
  function dropOn(entries: Entry[], target: DropTarget) {
    hoverDrop(null)
    if (target.serverID !== win.serverID) void copyTo(entries, target)
    else {
      const parent = (p: string) => p.slice(0, p.lastIndexOf('/')) || '/'
      const moving = entries.filter(
        (e) => parent(e.path) !== target.path && !within(target.path, e.path),
      )
      if (moving.length) actions?.moveTo(moving, target.path)
    }
  }

  async function copyTo(entries: Entry[], target: DropTarget) {
    const name = servers.list.find((s) => s.id === target.serverID)?.name ?? target.serverID
    try {
      if (!hasRuntime) {
        // The browser preview has no Go side: show what would start.
        transfers.add(
          entries.map((entry, i) => ({
            id: `demo-${Date.now()}-${i}`,
            kind: 'copy' as const,
            serverID: target.serverID,
            fromServerID: win.serverID,
            name: entry.name,
            src: entry.path,
            dst: `${target.path === '/' ? '' : target.path}/${entry.name}`,
            dir: entry.dir,
          })),
        )
        return
      }
      transfers.add(
        await transferCopy(
          win.serverID,
          entries.map((e) => e.path),
          target.serverID,
          target.path,
        ),
      )
    } catch (e) {
      const what = entries.length === 1 ? (entries[0]?.name ?? '') : t.files.count(entries.length)
      notifications.add({
        id: `copy-${win.serverID}-${entries[0]?.path ?? ''}`,
        level: 'error',
        title: t.transfers.copyFailed(what),
        body: `${toUserError(e).message} (${name})`,
        serverID: win.serverID,
        at: Date.now(),
      })
    }
  }

  // The most specific place holding cwd, so /etc/nginx lights up /etc, not /.
  const activePlace = $derived(
    cwd === null
      ? null
      : places
          .filter((p) => within(cwd ?? '', p.path))
          .reduce<Place | null>((a, p) => (a && a.path.length >= p.path.length ? a : p), null),
  )

  // Requests can overlap (double clicks, slow links); only the latest counts.
  let seq = 0

  /**
   * Lists path and shows it; false when it could not be listed. quiet keeps
   * a failure off screen, for guesses like the last folder of a past run.
   * ask is false for a reload nobody asked for: it never opens the sudo
   * password prompt.
   */
  async function show(
    path: string,
    quiet = false,
    preloaded?: Entry[],
    ask = true,
  ): Promise<boolean> {
    const id = win.serverID
    const mine = ++seq
    loading = true
    let asRoot = preloaded !== undefined
    try {
      const entries =
        preloaded ??
        (!hasRuntime
          ? mockList(path)
          : await listUnder(path, trees, {
              list: (dir) => filesList(id, dir),
              listAsRoot: (dir) => {
                asRoot = true
                return rootListing(sudoIO(id), ask)(dir)
              },
            }))
      if (mine !== seq) return false
      const from = cwd
      const arriving = path !== from
      if (arriving && from !== null) {
        views.set(from, { scrollTop: list?.getScroll() ?? 0, selected })
      }
      const view = arriving ? views.get(path) : undefined
      if (arriving) {
        query = ''
        endSearch()
        sel = single((from && cameFrom(from, path)) ?? view?.selected ?? null)
      }
      cwd = path
      listing = entries
      listedAsRoot = asRoot
      fetchedAt = new Date()
      error = ''
      denied = null
      rememberDir(id, path)
      recent = rememberRecent(id, path)
      if (arriving) {
        await tick()
        list?.restore(view?.scrollTop ?? 0, selected)
      }
      return true
    } catch (e) {
      if (mine === seq && !quiet) {
        const ue = toUserError(e)
        error = ue.message
        // Refused, or a sudo listing whose password is gone: offer it again.
        const refused = [
          'FS_PERMISSION_DENIED',
          'SUDO_PASSWORD_REQUIRED',
          'SUDO_PASSWORD_WRONG',
        ].includes(ue.code)
        denied = refused && !sftpOnly ? path : null
      }
      return false
    } finally {
      if (mine === seq) loading = false
    }
  }

  async function start() {
    try {
      home = hasRuntime ? await filesHome(win.serverID) : mockHome
    } catch (e) {
      error = toUserError(e).message
      return
    }
    // A folder asked for while opening wins, else back where the last run
    // left this server, if that folder still opens.
    const want = asked
    asked = null
    // The tabs of the last run come back, each with its folder; the one on
    // screen is listed now, the others when they are opened.
    // Only the first Files window of the server keeps its tabs for next time;
    // a second one beside it (#557) starts with one tab.
    const saved = win.seq === 1 ? savedTabs(win.serverID) : null
    if (saved && tabs.length === 1 && tabs[0]?.cwd === null) {
      tabs = saved.paths.map((p) => makeTab(p))
      active = saved.active
      if (!want && (await show(saved.paths[saved.active] ?? '/', true))) return
    }
    if (want && (await show(want))) return
    const last = lastDir(win.serverID)
    if (last && last !== home && (await show(last, true))) return
    await show(home)
  }

  /** ask is false when nobody asked (the server came back, an upload landed). */
  function reload(ask = true) {
    if (cwd === null) void start()
    else if (asked) {
      void go(asked)
      asked = null
    } else void show(cwd, false, undefined, ask)
  }

  /** After a change on the server: list again, then select path if given. */
  async function changed(path: string | null) {
    if (cwd === null || !(await show(cwd))) return
    if (path === null || !listing.some((e) => e.path === path)) return
    sel = single(path)
    await tick()
    list?.restore(null, path)
  }

  function showFlash(text: string) {
    flash = text
    clearTimeout(flashTimer)
    flashTimer = setTimeout(() => (flash = ''), 2500)
  }

  /** Files from another app on this phone, waiting for Upload here. */
  let pendingUpload = $state.raw<string[] | null>(null)

  // Another window asked to show a folder here (a sidebar entry of another
  // server's Files, a finished copy).
  $effect(() => {
    if (!filesRequests.waiting(win)) return
    untrack(() => {
      const [req] = filesRequests.take(win).slice(-1)
      if (!req) return
      // Files shared from another app wait for the folder to go to.
      if (req.upload?.length) pendingUpload = req.upload
      if (!req.path) return
      // Before the first listing, start() would land on the last folder
      // after this one: hand it the folder instead.
      if (cwd === null || !connected) asked = req.path
      else void go(req.path)
    })
  })

  // The folder on screen, for a new Files window opened from this one (#557).
  $effect(() => {
    const id = win.id
    if (cwd !== null) filesFolders[id] = cwd
    return () => delete filesFolders[id]
  })

  // Load on open and again whenever the server comes back.
  $effect(() => {
    if (connected) untrack(() => reload(false))
  })

  // Uploads that finish in the folder on screen show up without a refresh.
  let seen: number | undefined
  $effect(() => {
    // No upload yet counts as 0, so the first one to land refreshes too.
    const n = cwd === null ? undefined : (transfers.landed[landingKey(win.serverID, cwd)] ?? 0)
    if (n !== undefined && seen !== undefined && n !== seen) untrack(() => reload(false))
    seen = n
  })

  // Files dropped from the OS upload into the folder on screen.
  $effect(() => {
    if (main) return registerDropTarget(main, (paths) => void upload(paths))
  })

  function ask(item: UploadItem, remaining: number): Promise<Answer> {
    return new Promise((resolve) => {
      conflict = {
        item,
        remaining,
        answer: (a) => {
          conflict = null
          resolve(a)
        },
      }
    })
  }

  /** Uploads local paths into the folder on screen, asking about name clashes one by one. */
  async function upload(locals: string[]) {
    const dir = cwd
    if (!canTransfer || dir === null || locals.length === 0) return
    const id = win.serverID
    try {
      const items = await transferPlanUpload(id, dir, locals)
      const reqs: UploadRequest[] = []
      let clashes = items.filter((it) => it.exists).length
      for (const it of items) {
        if (!it.exists) {
          reqs.push({ local: it.local, replace: false })
          continue
        }
        const a = await ask(it, --clashes)
        if (a !== 'skip') reqs.push({ local: it.local, replace: a === 'replace' })
      }
      if (reqs.length > 0) transfers.add(await transferUpload(id, dir, reqs))
      error = ''
    } catch (e) {
      error = toUserError(e).message
    }
  }

  async function pickAndUpload(folder: boolean) {
    if (!canTransfer) return
    try {
      const picked = folder
        ? [await transferPickFolder(t.files.pickFolder)].filter(Boolean)
        : await transferPickFiles(t.files.pickFiles)
      await upload(picked)
    } catch (e) {
      error = toUserError(e).message
    }
  }

  async function download() {
    const paths = pickedPaths()
    if (!canTransfer || paths.length === 0) return
    try {
      transfers.add(await transferDownload(win.serverID, paths))
      error = ''
    } catch (e) {
      error = toUserError(e).message
    }
  }

  /** Copies what is on screen into its tab, and keeps the tabs for next time. */
  function keepTab() {
    const tab = tabs[active]
    if (!tab || switching) return
    tab.cwd = cwd
    tab.back = [...back]
    tab.forward = [...forward]
    if (win.seq === 1) saveTabs(win.serverID, tabs, active)
  }

  // Every move in the tab on screen is its tab's.
  $effect(() => {
    void cwd
    void back.length
    void forward.length
    untrack(keepTab)
  })

  /** Shows tab i: its history, then its folder, listed again. */
  async function showTab(i: number) {
    const to = tabs[i]
    if (!to) return
    switching = true
    active = i
    back = [...to.back]
    forward = [...to.forward]
    try {
      const path = to.cwd ?? home ?? '/'
      if (path !== cwd && !(await show(path)) && path !== (home ?? '/')) await show(home ?? '/')
    } finally {
      switching = false
      keepTab()
    }
  }

  function switchTab(i: number) {
    if (i === active || !tabs[i]) return
    keepTab()
    void showTab(i)
  }

  /** Opens a tab after the one on screen, at path (the folder on screen by default). */
  function newTab(path: string | null = cwd) {
    keepTab()
    tabs.splice(active + 1, 0, makeTab(path))
    void showTab(active + 1)
  }

  function closeTab(i = active) {
    if (tabs.length <= 1) return
    keepTab()
    const shown = i === active
    const left = withoutTab(tabs, i, active)
    tabs = left.tabs
    if (shown) void showTab(left.active)
    else {
      active = left.active
      if (win.seq === 1) saveTabs(win.serverID, tabs, active)
    }
  }

  /** A folder from the sidebar: a new tab with Ctrl or Cmd held, else here. */
  function goFrom(e: MouseEvent, path: string) {
    if (e.metaKey || e.ctrlKey) newTab(path)
    else void go(path)
  }

  const tabLabel = (tab: FilesTab) => (tab.cwd === null ? '…' : baseName(tab.cwd) || '/')

  async function go(path: string) {
    if (path === cwd) return
    const from = cwd
    if ((await show(path)) && from !== null) {
      back.push(from)
      forward = []
    }
  }

  async function goBack() {
    const path = back.at(-1)
    if (path === undefined || cwd === null) return
    const from = cwd
    if (await show(path)) {
      back.pop()
      forward.push(from)
    }
  }

  // Android's Back goes to the folder before, as a phone's file manager
  // does, then leaves the app (lib/ui/backStack.ts).
  $effect(() => {
    if (import.meta.env.MODE === 'mobile' && root && back.length > 0)
      return claimBack(root, () => void goBack())
  })

  async function goForward() {
    const path = forward.at(-1)
    if (path === undefined || cwd === null) return
    const from = cwd
    if (await show(path)) {
      forward.pop()
      back.push(from)
    }
  }

  async function runSearch() {
    const mode = modeOf(scope)
    const q = query.trim()
    if (!mode || !q || cwd === null || !connected) return
    endSearch()
    const from = cwd
    const token = searchToken()
    const here = { from, query: q, mode, matchCase, result: null, error: '', token }
    found = here
    if (mode === 'content' && !contentAllowed(from)) {
      found = { ...here, error: t.files.searchContentRefused }
      return
    }
    try {
      const result = hasRuntime
        ? await filesSearch(win.serverID, { dir: from, query: q, mode, matchCase }, token)
        : mockSearch(from, q, mode, matchCase)
      if (found?.token === token) found = { ...found, result }
    } catch (e) {
      if (found?.token === token) found = { ...found, error: toUserError(e).message }
    }
  }

  /** Stops a running server search and drops its results. */
  function endSearch() {
    if (found && found.result === null && hasRuntime) void filesCancelSearch(found.token)
    found = null
  }

  function stopSearch() {
    if (!found || found.result !== null) return
    if (hasRuntime) void filesCancelSearch(found.token)
    found = { ...found, error: t.files.searchStopped }
  }

  function setScope(s: Scope) {
    scope = s
    if (s === 'here') endSearch()
    else if (found) void runSearch()
    search?.focus()
  }

  async function openHit(hit: SearchHit) {
    if (found?.mode === 'content') {
      openFileInEditor(win.serverID, hit.path, hit.line)
      return
    }
    try {
      const dir = hasRuntime ? (await filesStat(win.serverID, hit.path)).dir : mockIsDir(hit.path)
      if (dir) await go(hit.path)
      else openFile(hit.path)
    } catch (e) {
      notifications.add({
        id: `search-open-${win.serverID}-${hit.path}`,
        level: 'error',
        title: t.files.searchOpenFailed,
        body: toUserError(e).message,
        serverID: win.serverID,
        at: Date.now(),
      })
    }
  }

  /** Leaves the results for the hit's folder, with the hit selected. */
  async function revealHit(hit: SearchHit) {
    const dir = parentPath(hit.path)
    if (dir === cwd) {
      query = ''
      endSearch()
    } else await go(dir)
    if (!listing.some((e) => e.path === hit.path)) return
    sel = single(hit.path)
    await tick()
    list?.restore(null, hit.path)
  }

  function onSearchKey(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      query = ''
      endSearch()
    } else if (e.key === 'Enter' && scope !== 'here') {
      e.preventDefault()
      void runSearch()
    }
  }

  /** Pictures, video and audio open in the Viewer, everything else in the Editor. */
  function openFile(path: string) {
    if (isMedia(path)) openFileInViewer(win.serverID, path)
    else openFileInEditor(win.serverID, path)
  }

  function openEntry(e: Entry) {
    if (e.dir) void go(folderOpensAt(e, listedAsRoot))
    else openFile(e.path)
  }

  /**
   * "Open with sudo": shows the command first; nothing runs before. A
   * folder inside one already confirmed in this window opens at once. A
   * link opens where it points, as root lists no link.
   */
  async function askRootOpen(e: Pick<Entry, 'dir' | 'path' | 'kind' | 'target'>) {
    if (!e.dir) {
      openFileInEditor(win.serverID, e.path, undefined, true)
      return
    }
    const dir = folderOpensAt(e, true)
    if (insideAny(dir, trees)) {
      await openAsRoot(dir)
      return
    }
    try {
      rootAsk = { dir, plan: await filesPlanListAsRoot(dir) }
    } catch (err) {
      error = toUserError(err).message
    }
  }

  function confirmRootList() {
    const ask = rootAsk
    rootAsk = null
    if (ask) void openAsRoot(ask.dir)
  }

  /** Listing as root on serverID, through the one sudo password prompt. */
  function sudoIO(serverID: string): SudoIO {
    return {
      command: async (dir) => (await filesPlanListAsRoot(dir)).sudo,
      list: (dir) => filesListAsRoot(serverID, dir),
      withSudo: (command, act) => withSudo(serverID, command, act),
    }
  }

  /** Lists dir as root and shows it; folders below it then list as root without asking. */
  async function openAsRoot(dir: string) {
    const from = cwd
    try {
      const entries = await rootListing(sudoIO(win.serverID), true)(dir)
      if (!entries) return
      if (!insideAny(dir, trees)) trees.push(dir)
      if ((await show(dir, false, entries)) && from !== null && from !== dir) {
        back.push(from)
        forward = []
      }
    } catch (err) {
      error = toUserError(err).message
    }
  }

  function sortBy(key: SortKey) {
    order = nextOrder(order, key)
  }

  /**
   * A folder named in the sidebar or the path bar: open it, open a terminal
   * there, copy its path. other is the server of a sidebar folder of
   * another server.
   */
  function onFolderMenu(e: MouseEvent, path: string, other?: string) {
    e.preventDefault()
    // The path bar sits in the area whose empty space has a menu of its own.
    e.stopPropagation()
    if (!other && !connected) return
    const id = other ?? win.serverID
    actions?.showFolderMenu(
      {
        path,
        serverID: id,
        open: other ? () => openFilesAt(other, path) : () => void go(path),
        openTab: other ? undefined : () => newTab(path),
      },
      e.clientX,
      e.clientY,
    )
  }

  /** Empty space, whether around the rows or a whole empty folder. */
  function onBlankMenu(e: MouseEvent) {
    const bar = (e.target as Element).closest('.toolbar, .pathbar, input')
    if (bar || !connected || cwd === null) return
    e.preventDefault()
    sel = NONE
    actions?.showMenu(null, e.clientX, e.clientY)
  }

  useAppMenu(
    () => [
      {
        label: t.files.tabs.new,
        command: 'files.newTab',
        run: () => newTab(),
        disabled: !connected || cwd === null,
      },
      {
        label: t.files.tabs.close,
        command: 'files.closeTab',
        run: () => closeTab(),
        disabled: tabs.length <= 1,
      },
      null,
      {
        label: t.files.newFile,
        command: 'files.newFile',
        run: () => actions?.create('file'),
        disabled: !connected || cwd === null,
      },
      {
        label: t.files.newFolder,
        command: 'files.newFolder',
        run: () => actions?.create('folder'),
        disabled: !connected || cwd === null,
      },
    ],
    () => void reload(),
  )

  /** The selection in the order shown. */
  const pickedPaths = () =>
    ordered(
      sel,
      entries.map((e) => e.path),
    )
  const pickedEntries = () => {
    const picked = new Set(pickedPaths())
    return entries.filter((e) => picked.has(e.path))
  }
  /** What the selected rows weigh; folders count once they are measured. */
  const pickedSize = () => {
    const { bytes, atLeast } = selectionSize(pickedEntries(), cell)
    return atLeast ? t.files.folderSize.atLeast(formatBytes(bytes)) : formatBytes(bytes)
  }
  /** The one selected entry; null with none, or with several. */
  const selectedEntry = () => (many ? null : (listing.find((x) => x.path === selected) ?? null))
  /** An item action on the selected entry, as the drag menu runs it. */
  const onEntry = (id: ActionId) => ({
    run: () => actions?.act(id, selectedEntry()),
    when: () => connected && selectedEntry() !== null,
  })

  useCommands({
    'files.newTab': { run: () => newTab(), when: () => connected && cwd !== null },
    'files.closeTab': { run: () => closeTab(), when: () => tabs.length > 1 },
    'files.nextTab': {
      run: () => switchTab(stepTab(tabs.length, active, 1)),
      when: () => tabs.length > 1,
    },
    'files.prevTab': {
      run: () => switchTab(stepTab(tabs.length, active, -1)),
      when: () => tabs.length > 1,
    },
    'files.back': () => void goBack(),
    'files.forward': () => void goForward(),
    'files.up': { run: () => cwd !== null && void go(parentPath(cwd)), when: () => cwd !== null },
    'files.search': () => search?.focus(),
    'files.upload': () => void pickAndUpload(false),
    'files.uploadFolder': () => void pickAndUpload(true),
    'files.download': () => void download(),
    'files.transfers': () => openTransfers(win.serverID),
    'files.details': () => settings.set('filesDetails', !settings.filesDetails),
    'files.copyToServer': {
      run: () => {
        const es = pickedEntries()
        copying = es.length > 0 ? es : null
      },
      when: () => connected && sel.paths.size > 0,
    },
    'files.rename': onEntry('rename'),
    'files.delete': {
      run: () =>
        many ? actions?.removeMany(pickedEntries()) : actions?.act('delete', selectedEntry()),
      when: () => connected && sel.paths.size > 0,
    },
    'files.copyPath': onEntry('copyPath'),
    'files.compress': {
      run: () =>
        many ? actions?.compressMany(pickedEntries()) : actions?.act('compress', selectedEntry()),
      when: () => connected && !sftpOnly && sel.paths.size > 0,
    },
    'files.addToDesktop': onEntry('desktop'),
    // Works with nothing selected: it opens in the folder on screen.
    'files.openTerminal': {
      run: () => actions?.act('terminal', selectedEntry()),
      when: () => connected && !sftpOnly,
    },
  })
</script>

<div class="files" bind:this={root}>
  <nav class="sidebar" aria-label={t.files.places}>
    <TitleBar bare />
    <div class="places">
      <span class="group">{server?.name ?? ''}</span>
      {#each places as p (p.path)}
        <button
          class="place top"
          class:active={activePlace?.path === p.path}
          disabled={!connected}
          aria-label={p.label}
          title={p.label}
          onclick={(e) => goFrom(e, p.path)}
          oncontextmenu={(e) => onFolderMenu(e, p.path)}
        >
          <Icon name={p.icon} size={16} />
          <span class="label">{p.label}</span>
        </button>
      {/each}

      <!-- Folders opened lately on this server, newest first. -->
      {#if recent.length > 0}
        <span class="group recent-head">
          {t.files.recent}
          <button
            type="button"
            class="clear"
            title={t.files.recentClear}
            onclick={() => {
              forgetRecent(win.serverID)
              recent = []
            }}>{t.files.recentClearShort}</button
          >
        </span>
        {#each recent as p (p)}
          <button
            class="place"
            class:active={cwd === p}
            disabled={!connected}
            aria-label={p}
            title={p}
            onclick={(e) => goFrom(e, p)}
            oncontextmenu={(e) => onFolderMenu(e, p)}
          >
            <Icon name="folder" size={16} />
            <span class="label">{baseName(p) || '/'}</span>
          </button>
        {/each}
      {/if}

      {#each others as o (o.server.id)}
        <span class="group other" title={o.online ? '' : t.files.otherOffline}>
          <span class="dot" class:online={o.online} aria-hidden="true"></span>
          {o.server.name}
        </span>
        {#each o.places as p (p.path)}
          <button
            class="place"
            class:drop={!dropHover?.win &&
              dropHover?.serverID === o.server.id &&
              dropHover.path === p.path}
            disabled={!o.online}
            aria-label={t.files.otherPlace(p.title, o.server.name)}
            title={t.files.otherPlace(p.title, o.server.name)}
            data-drop-server={o.server.id}
            data-drop-path={p.path}
            onclick={() => openFilesAt(o.server.id, p.path)}
            oncontextmenu={(e) => onFolderMenu(e, p.path, o.server.id)}
          >
            <Icon name={p.icon} size={16} />
            <span class="label">{p.label}</span>
          </button>
        {/each}
      {/each}
    </div>
  </nav>

  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="main"
    class:dropin={dropping.win === win.id && dropping.path === cwd}
    bind:this={main}
    oncontextmenu={onBlankMenu}
    data-drop-server={win.serverID}
    data-drop-path={cwd ?? undefined}
    data-drop-win={win.id}
  >
    {#if pendingUpload}
      <!-- Files shared from another app on the phone (uploadToFiles). -->
      <div class="upbar" role="status">
        <span>{t.mobile.sharedFiles(pendingUpload.length)}</span>
        <button class="btn" onclick={() => (pendingUpload = null)}>{t.keys.cancel}</button>
        <button
          class="btn btn-primary"
          disabled={!canTransfer}
          onclick={() => {
            const paths = pendingUpload ?? []
            pendingUpload = null
            void upload(paths)
          }}>{t.mobile.uploadHere}</button
        >
      </div>
    {/if}
    <!-- Pointer handlers here only add window dragging, as on the title bar. -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="toolbar" onpointerdown={ctx.startDrag} ondblclick={ctx.toggleMaximize}>
      <div class="nav">
        <button
          aria-label={t.files.back}
          title={titled(t.files.back, 'files.back')}
          disabled={back.length === 0}
          onclick={() => void goBack()}
        >
          <Icon name="chevronLeft" size={18} strokeWidth={2.2} />
        </button>
        <button
          aria-label={t.files.forward}
          title={titled(t.files.forward, 'files.forward')}
          disabled={forward.length === 0}
          onclick={() => void goForward()}
        >
          <Icon name="chevronRight" size={18} strokeWidth={2.2} />
        </button>
        <button
          aria-label={t.files.up}
          title={titled(t.files.up, 'files.up')}
          disabled={cwd === null || cwd === '/'}
          onclick={() => cwd !== null && void go(parentPath(cwd))}
        >
          <Icon name="arrowUp" size={16} strokeWidth={2.2} />
        </button>
      </div>
      <h2 class="title" title={cwd ?? ''}>{title}</h2>
      <button
        class="tool"
        aria-label={t.files.upload}
        title="{titled(t.files.upload, 'files.upload')} · {titled(
          t.files.uploadFolder,
          'files.uploadFolder',
        )}"
        disabled={!canTransfer}
        onclick={(e) => void pickAndUpload(e.altKey)}
      >
        <Icon name="upload" size={15} strokeWidth={2.2} />
      </button>
      <button
        class="tool"
        aria-label={t.files.download}
        title={titled(t.files.download, 'files.download')}
        disabled={!canTransfer || sel.paths.size === 0}
        onclick={() => void download()}
      >
        <Icon name="download" size={15} strokeWidth={2.2} />
      </button>
      <button
        class="tool"
        class:on={settings.filesDetails}
        aria-label={t.files.details.toggle}
        aria-pressed={settings.filesDetails}
        title={titled(t.files.details.toggle, 'files.details')}
        onclick={() => settings.set('filesDetails', !settings.filesDetails)}
      >
        <Icon name="info" size={15} strokeWidth={2.2} />
      </button>
      <button
        class="tool"
        aria-label={t.files.refresh}
        title={t.files.refresh}
        disabled={!connected || loading}
        onclick={() => reload()}
      >
        <Icon name="refresh" size={14} strokeWidth={2.2} />
      </button>
      <label class="search">
        <Icon name="search" size={13} strokeWidth={2.2} />
        <input
          type="text"
          placeholder={t.files.search}
          aria-label={t.files.searchLabel}
          bind:value={query}
          bind:this={search}
          oninput={() => query.trim() === '' && endSearch()}
          onkeydown={onSearchKey}
        />
      </label>
    </div>

    <!-- Tabs show from the second one on, as in Finder. -->
    {#if tabs.length > 1}
      <div class="tabs" role="tablist" aria-label={t.files.tabs.label}>
        {#each tabs as tab, i (tab.id)}
          <div class="tab" class:active={i === active}>
            <button
              type="button"
              role="tab"
              class="tab-open"
              aria-selected={i === active}
              title={tab.cwd ?? ''}
              onclick={() => switchTab(i)}
              onauxclick={(e) => e.button === 1 && closeTab(i)}
            >
              <Icon name="folder" size={13} />
              <span class="tab-label">{tabLabel(tab)}</span>
            </button>
            <button
              type="button"
              class="tab-close"
              aria-label={t.files.tabs.close}
              title={titled(t.files.tabs.close, 'files.closeTab')}
              onclick={() => closeTab(i)}
            >
              <Icon name="close" size={11} strokeWidth={2.4} />
            </button>
          </div>
        {/each}
        <button
          type="button"
          class="tab-new"
          aria-label={t.files.tabs.new}
          title={titled(t.files.tabs.new, 'files.newTab')}
          onclick={() => newTab()}
        >
          <Icon name="plus" size={13} strokeWidth={2.4} />
        </button>
      </div>
    {/if}

    {#if connected && cwd !== null && (query.trim() !== '' || found)}
      <div class="scopes" role="group" aria-label={t.files.searchScope}>
        {#each SCOPES as s (s)}
          <span title={sftpOnly && s !== 'here' ? t.files.sftpOnlyNeedsShell : undefined}>
            <button
              class="scope"
              class:active={scope === s}
              disabled={sftpOnly && s !== 'here'}
              onclick={() => setScope(s)}>{t.files.scopes[s]}</button
            >
          </span>
        {/each}
        <button
          class="scope case"
          class:active={matchCase}
          aria-pressed={matchCase}
          title={t.files.searchMatchCase}
          aria-label={t.files.searchMatchCase}
          onclick={() => {
            matchCase = !matchCase
            if (found) void runSearch()
          }}>Aa</button
        >
        {#if scope !== 'here' && !found}
          <span class="hint">{t.files.searchEnter}</span>
        {/if}
      </div>
    {/if}

    {#if error}
      <div class="error" role="alert">
        <Icon name="warning" size={14} strokeWidth={2.2} />
        <span>{error}</span>
        {#if denied !== null}
          <button onclick={() => void askRootOpen({ dir: true, path: denied ?? '', kind: 'dir' })}
            >{t.files.openWithSudo}</button
          >
        {/if}
        <button onclick={() => reload()}>{t.files.retry}</button>
      </div>
    {/if}

    <div class="content">
      <div class="listing">
        {#if !connected}
          <Empty icon="server" title={t.files.offline} hint={t.files.offlineHint} />
        {:else if cwd === null}
          {#if !error}<Empty icon="folder" title={t.files.loading} />{/if}
        {:else if found}
          <SearchResults
            from={found.from}
            query={found.query}
            mode={found.mode}
            matchCase={found.matchCase}
            result={found.result}
            running={searching}
            error={found.error}
            onopen={(hit) => void openHit(hit)}
            onreveal={(hit) => void revealHit(hit)}
            onstop={stopSearch}
          />
        {:else if entries.length === 0}
          <Empty icon="folder" title={query ? t.files.noMatch : t.files.empty} />
        {:else}
          <FileList
            {entries}
            {order}
            selection={sel}
            dropPath={moveHover ?? (dropping.win === win.id ? dropping.path : null)}
            now={fetchedAt}
            {cell}
            failure={measure.current.state === 'failed' ? measure.current.message : ''}
            onsort={sortBy}
            onselect={(s) => (sel = s)}
            onopen={openEntry}
            ondrag={(entry, phase, x, y) =>
              actions?.drag(
                entry,
                phase,
                x,
                y,
                many && sel.paths.has(entry.path) ? pickedEntries() : undefined,
              )}
            onmenu={(entry, x, y) => {
              // A right click inside a selection of several acts on all of them.
              if (many && sel.paths.has(entry.path)) {
                actions?.showManyMenu(pickedEntries(), x, y)
                return
              }
              sel = single(entry.path)
              actions?.showMenu(entry, x, y)
            }}
            bind:this={list}
          />
        {/if}
      </div>
      {#if settings.filesDetails && connected && cwd !== null && !found}
        <DetailsPane
          serverID={win.serverID}
          folder={cwd}
          count={visible.length}
          picked={pickedEntries()}
          pickedSize={many ? pickedSize() : ''}
          {cell}
          onopen={openEntry}
          onmenu={(entry, x, y) => actions?.showMenu(entry, x, y)}
          oncopy={(path) =>
            void copyText(path).then((ok) => showFlash(ok ? t.files.copied : t.files.copyFailed))}
        />
      {/if}
    </div>

    <nav class="pathbar" aria-label={t.files.path}>
      <div class="crumbs">
        <button
          class="crumb"
          disabled={!connected}
          onclick={() => void go('/')}
          oncontextmenu={(e) => onFolderMenu(e, '/')}
        >
          <Icon name="server" size={12} />
          {server?.name ?? '/'}
        </button>
        {#each crumbs(cwd ?? '/') as c (c.path)}
          <Icon name="chevronRight" size={10} strokeWidth={2.4} />
          <button
            class="crumb"
            onclick={() => void go(c.path)}
            oncontextmenu={(e) => onFolderMenu(e, c.path)}
          >
            <Icon name="folder" size={12} />
            {c.name}
          </button>
        {/each}
      </div>
      {#if flash}
        <span class="count flash" role="status">{flash}</span>
      {:else if busy.count > 0}
        <button
          class="count busy"
          title={titled(t.transfers.open, 'files.transfers')}
          onclick={() => openTransfers(win.serverID)}
          >{t.files.transferring(busy.count, formatPct(busy.fraction * 100))}</button
        >
      {:else if many}
        <span class="count">{t.files.selectedCount(sel.paths.size, pickedSize())}</span>
      {:else if cwd !== null && connected}
        <span class="count">{t.files.count(visible.length)}</span>
      {/if}
    </nav>
  </div>
</div>

<ConfirmCommand
  command={rootAsk?.plan.sudo ?? null}
  title={rootAsk ? t.files.rootListTitle(baseName(rootAsk.dir) || '/') : ''}
  body={t.files.rootReadBody}
  action={t.files.rootListAction}
  tone="primary"
  onclose={() => (rootAsk = null)}
  onconfirm={confirmRootList}
/>

<FileActions
  onopen={openEntry}
  onopensudo={(e) => void askRootOpen(e)}
  ondownload={() => void download()}
  bind:this={actions}
  serverID={win.serverID}
  shell={!sftpOnly}
  {cwd}
  bounds={() => root?.getBoundingClientRect()}
  onchanged={(path) => void changed(path)}
  onflash={showFlash}
  dropAt={(x, y) => dropTargetAt(x, y, win.id)}
  onhover={hoverDrop}
  ondropcopy={dropOn}
  oncopyto={(entries) => (copying = entries)}
  onopentab={(entry) => newTab(entry.path)}
  {folderAt}
  onhoverfolder={(p) => (moveHover = p)}
/>

<CopyToDialog
  entries={copying}
  {others}
  onclose={() => (copying = null)}
  oncopy={(entries, target) => {
    copying = null
    void copyTo(entries, target)
  }}
/>

<UploadConflictDialog
  item={conflict?.item ?? null}
  remaining={conflict?.remaining ?? 0}
  onanswer={(a) => conflict?.answer(a)}
/>

<style>
  /* Finder layout: a translucent sidebar running the full height, beside an
     almost opaque content pane so file names read cleanly over any wallpaper. */
  .files {
    flex: 1;
    min-height: 0;
    display: flex;
  }

  .sidebar {
    width: var(--sidebar-w);
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
  }

  .places {
    flex: 1;
    min-height: 0;
    padding: 4px 10px 10px;
    display: flex;
    flex-direction: column;
    gap: 1px;
    overflow-y: auto;
  }

  .group {
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-subtle);
    padding: 6px 8px 4px;
  }

  .recent-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    margin-top: 8px;
  }

  .recent-head .clear {
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    font-weight: 500;
    color: var(--fg-subtle);
  }

  .recent-head .clear:hover {
    color: var(--accent);
  }

  .place {
    display: flex;
    align-items: center;
    gap: 8px;
    text-align: left;
    border: 0;
    background: none;
    padding: 5px 8px;
    border-radius: var(--control-radius);
    transition: background var(--dur-fast) var(--ease-out);
  }

  .place .label {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .place :global(svg) {
    color: var(--accent);
    flex-shrink: 0;
  }

  .place:hover:not(:disabled, .active) {
    background: var(--row-hover);
  }

  .place.active {
    background: var(--sidebar-active);
  }

  /* Another server's folder under a dragged file: dropping copies there. */
  .place.drop {
    background: var(--accent-soft);
    box-shadow: inset 0 0 0 1.5px var(--accent);
  }

  .group.other {
    display: flex;
    align-items: center;
    gap: 6px;
    padding-top: 14px;
  }

  .dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--offline);
  }

  .dot.online {
    background: var(--ok);
  }

  .place:disabled {
    color: var(--fg-muted);
  }

  .place:disabled :global(svg) {
    color: var(--fg-subtle);
  }

  /* Wails delivers OS file drops only over elements with this property. */
  .main {
    --wails-drop-target: drop;
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    background: var(--content-bg);
    border-left: 1px solid var(--divider-soft);
  }

  /* The list, and the details pane beside it when it is on. */
  .content {
    flex: 1;
    min-height: 0;
    display: flex;
    container-type: inline-size;
  }

  .listing {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  /* Too narrow for both: the list keeps the room. */
  @container (max-width: 520px) {
    .content > :global(.details) {
      display: none;
    }
  }

  /* Wails adds this class while files are dragged over the window. */
  .main.dropin,
  .main:global(.wails-drop-target-active) {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
    background: var(--accent-soft);
  }

  /* A row of tabs under the toolbar, from the second tab on. */
  .tabs {
    flex-shrink: 0;
    display: flex;
    align-items: stretch;
    gap: 1px;
    height: 28px;
    padding: 0 6px;
    border-bottom: 1px solid var(--divider-soft);
    background: var(--fill-soft);
    overflow-x: auto;
    scrollbar-width: none;
  }

  .tab {
    position: relative;
    flex: 1 1 0;
    min-width: 90px;
    max-width: 220px;
    display: flex;
    align-items: center;
    border-radius: var(--control-radius) var(--control-radius) 0 0;
  }

  .tab.active {
    background: var(--content-bg);
    box-shadow: inset 0 -2px 0 var(--accent);
  }

  .tab:not(.active):hover {
    background: var(--row-hover);
  }

  .tab-open {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    height: 100%;
    padding: 0 22px 0 8px;
    border: 0;
    background: none;
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }

  .tab.active .tab-open {
    color: var(--fg);
    font-weight: 600;
  }

  .tab-label {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* The close button shows on hover and on the tab on screen. */
  .tab-close {
    position: absolute;
    right: 4px;
    display: grid;
    place-items: center;
    width: 16px;
    height: 16px;
    padding: 0;
    border: 0;
    border-radius: 4px;
    background: none;
    color: var(--fg-muted);
    opacity: 0;
  }

  .tab:hover .tab-close,
  .tab.active .tab-close,
  .tab-close:focus-visible {
    opacity: 1;
  }

  .tab-close:hover {
    background: var(--row-hover);
    color: var(--fg);
  }

  .tab-new {
    flex-shrink: 0;
    display: grid;
    place-items: center;
    width: 26px;
    border: 0;
    background: none;
    color: var(--fg-muted);
  }

  .tab-new:hover {
    color: var(--fg);
  }

  .toolbar {
    height: var(--window-titlebar-h);
    flex-shrink: 0;
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 0 10px 0 8px;
    border-bottom: 1px solid var(--divider-soft);
  }

  .nav {
    flex-shrink: 0;
    display: flex;
  }

  .nav button,
  .tool {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    width: 26px;
    height: 26px;
    padding: 0;
    border: 0;
    border-radius: var(--control-radius);
    background: none;
    color: var(--fg-muted);
    transition: background var(--dur-fast) var(--ease-out);
  }

  .nav button:hover:not(:disabled),
  .tool:hover:not(:disabled) {
    background: var(--fill-soft);
  }

  .tool.on {
    background: var(--accent-soft);
    color: var(--accent);
  }

  .nav button:disabled,
  .tool:disabled {
    color: var(--fg-subtle);
    opacity: 0.5;
  }

  .title {
    flex: 1;
    min-width: 0;
    margin: 0;
    font-size: var(--text-lg);
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .search {
    flex: 0 1 140px;
    min-width: 72px;
    display: flex;
    align-items: center;
    gap: 6px;
    background: var(--fill-soft);
    border-radius: 8px;
    padding: 5px 9px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .scopes {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 4px 14px 6px;
    border-bottom: 1px solid var(--divider-soft);
    font-size: var(--text-xs);
  }

  .scope {
    border: 0;
    border-radius: var(--control-radius);
    padding: 3px 10px;
    background: transparent;
    color: var(--fg-muted);
    font-size: var(--text-xs);
    font-weight: 500;
  }

  .scope:hover {
    background: var(--fill-soft);
  }

  /* The span keeps the tooltip; a disabled button would swallow the hover. */
  .scopes span {
    display: inline-flex;
  }

  .scope:disabled {
    pointer-events: none;
    opacity: 0.45;
  }

  .scope.active {
    background: var(--accent-soft);
    color: var(--accent);
  }

  .scope.case {
    margin-left: 4px;
    font-family: var(--font-mono);
  }

  .scopes .hint {
    margin-left: auto;
    color: var(--fg-subtle);
  }

  .search input {
    border: 0;
    background: transparent;
    flex: 1;
    width: 0;
    outline: none;
    color: var(--fg);
  }

  .error {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 8px 8px 0;
    padding: 6px 10px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-size: var(--text-sm);
    color: var(--fg);
  }

  .error :global(svg) {
    color: var(--warn);
    flex-shrink: 0;
  }

  .error span {
    flex: 1;
    min-width: 0;
  }

  .error button {
    border: 0;
    background: none;
    padding: 2px 6px;
    border-radius: var(--control-radius);
    color: var(--accent);
    font-weight: 600;
  }

  .error button:hover {
    background: var(--accent-soft);
  }

  .pathbar {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    gap: 2px;
    padding: 4px 10px;
    border-top: 1px solid var(--divider-soft);
    font-size: var(--text-xs);
    color: var(--fg-subtle);
    white-space: nowrap;
    overflow: hidden;
  }

  /* A deep path gives way to the count and the transfer progress. */
  .crumbs {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 2px;
    overflow: hidden;
  }

  .crumb {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 1px 4px;
    border: 0;
    border-radius: 4px;
    background: none;
    color: var(--fg-muted);
  }

  .crumb :global(svg) {
    color: var(--accent);
  }

  .crumb:hover:not(:disabled) {
    background: var(--fill-soft);
  }

  .count {
    flex-shrink: 0;
    padding-left: 12px;
    font-variant-numeric: tabular-nums;
  }

  .count.flash {
    color: var(--ok);
  }

  .count.busy {
    border: 0;
    border-radius: 4px;
    padding: 1px 6px;
    background: none;
    color: var(--accent);
    font-size: inherit;
  }

  .count.busy:hover {
    background: var(--accent-soft);
  }

  /* Narrow window: the sidebar becomes a rail of icons; the toolbar drops the folder name. */
  @container window (max-width: 560px) {
    .sidebar {
      width: var(--sidebar-rail-w);
    }

    .group,
    .place .label {
      display: none;
    }

    /* Another server's places still need setting apart from this one's. */
    .group.other {
      display: block;
      height: 1px;
      margin: 6px 8px;
      padding: 0;
      overflow: hidden;
      background: var(--divider);
      color: transparent;
    }

    .place {
      justify-content: center;
    }

    .title {
      flex: 0 0 0;
      visibility: hidden;
    }

    /* The folder name is gone, so the path shows its end, not its start. */
    .crumbs {
      justify-content: flex-end;
    }

    .search {
      margin-left: auto;
    }
  }

  /* A phone (ADR 0050): the places as a row of chips over a full-width
     list; recent folders and other servers' places stay on the desktop. */
  :global([data-phone]:not([data-wide])) .files {
    flex-direction: column;
  }

  :global([data-phone]:not([data-wide])) .sidebar {
    width: auto;
  }

  :global([data-phone]:not([data-wide])) .sidebar :global(.titlebar),
  :global([data-phone]:not([data-wide])) .group,
  :global([data-phone]:not([data-wide])) .recent-head,
  :global([data-phone]:not([data-wide])) .place:not(.top) {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .places {
    flex-direction: row;
    gap: 6px;
    padding: 6px 12px 8px;
    overflow-x: auto;
    overflow-y: hidden;
    scrollbar-width: none;
  }

  :global([data-phone]:not([data-wide])) .places::-webkit-scrollbar {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .place.top {
    flex: none;
    padding: 7px 12px;
    border-radius: 999px;
    background: var(--fill-soft);
  }

  :global([data-phone]:not([data-wide])) .main {
    border-left: 0;
  }

  .upbar {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 12px;
    background: var(--accent-soft);
    border-bottom: 1px solid var(--divider-soft);
  }

  .upbar span {
    flex: 1;
    min-width: 0;
  }

  /* The toolbar's buttons left the folder's name a few letters on a narrow
     phone: the search takes its own line under them. */
  :global([data-phone]:not([data-wide])) .toolbar {
    height: auto;
    flex-wrap: wrap;
    row-gap: 6px;
    padding: 6px 10px 8px 8px;
  }

  :global([data-phone]:not([data-wide])) .search {
    order: 1;
    flex: 1 0 100%;
    margin-left: 0;
  }
</style>

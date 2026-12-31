<script lang="ts">
  import { untrack } from 'svelte'

  import { copyText } from '../../lib/api/clipboard'
  import type {
    DBEngine,
    DBKind,
    DBLogin,
    DBTable,
    ExportFormat,
    ExportPreview,
    ExportResult,
    Found,
    RestorePlan,
    SQLiteInfo,
    SQLiteQuery,
  } from '../../lib/api/database'
  import { onDatabaseExport } from '../../lib/api/events'
  import { hasRuntime } from '../../lib/api/runtime'
  import { toUserError } from '../../lib/api/errors'
  import { sudoPrompt, withSudo } from '../../lib/stores/sudoPrompt.svelte'
  import { formatBytes } from '../../lib/format'
  import { lang, t } from '../../lib/i18n'
  import { load, save } from '../../lib/stores/persist'
  import { servers } from '../../lib/stores/servers.svelte'
  import { sqliteFiles } from '../../lib/stores/sqliteFiles.svelte'
  import type { Action } from '../../lib/ui/ActionMenu.svelte'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import { sidebarWidth, storedSidebar } from '../../lib/ui/split'
  import { techIcons } from '../../lib/ui/techIcons'
  import ActionMenu from '../../lib/ui/ActionMenu.svelte'
  import NotInstalled from '../../lib/ui/NotInstalled.svelte'
  import { getWindowContext } from '../../lib/wm/context'
  import { openFileInEditor, openFilesAt, openTerminalAt } from '../../lib/wm/intents.svelte'
  import TitleBar from '../../lib/wm/TitleBar.svelte'
  import { claimBack } from '../../lib/ui/backStack'
  import type { AppProps } from '../types'
  import { backend } from './backend'
  import SQLiteTable from './SQLiteTable.svelte'

  let { win }: AppProps = $props()
  const ctx = getWindowContext()
  const d = t.database

  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  const connected = $derived(server?.state === 'connected')

  let engines = $state.raw<DBEngine[] | null>(null)
  let loading = $state(false)
  let error = $state('')
  let flash = $state('')

  // New database form, then its login shown once.
  let creating = $state<DBKind | null>(null)
  let dbName = $state('')
  let userName = $state('')
  let createSQL = $state('')
  let login = $state.raw<DBLogin | null>(null)
  let copied = $state(false)

  // Drop: the user types the name to confirm.
  let dropping = $state.raw<{ kind: DBKind; name: string; sql: string; via?: string } | null>(null)
  let typed = $state('')

  const ports: Record<DBKind, number> = { mysql: 3306, postgres: 5432, mongo: 27017 }
  // MongoDB only shows where it is installed: most servers have none.
  const shown = $derived((engines ?? []).filter((e) => e.kind !== 'mongo' || e.installed))

  async function refresh() {
    loading = true
    for (const p of sqliteFiles.of(win.serverID)) void loadSQLite(p)
    try {
      engines = await backend.list(win.serverID)
      error = ''
    } catch (e) {
      error = toUserError(e).message
    } finally {
      loading = false
    }
  }

  $effect(() => {
    if (connected) untrack(() => void refresh())
  })
  // Coming back after installing an engine shows it.
  let wasFocused = untrack(() => ctx.focused)
  $effect(() => {
    const f = ctx.focused
    if (f && !wasFocused && connected && engines?.some((e) => !e.installed))
      untrack(() => void refresh())
    wasFocused = f
  })

  async function previewCreate() {
    if (!creating) return
    error = ''
    try {
      createSQL = await backend.createSQL(creating, dbName.trim(), userName.trim() || dbName.trim())
    } catch (e) {
      createSQL = ''
      error = toUserError(e).message
    }
  }

  /** The admin client as root, for the sudo prompt: "sudo mysql", "sudo -u postgres psql". */
  const clientOf = (kind: DBKind) => engines?.find((e) => e.kind === kind)?.client ?? 'sudo'

  // Through sudo with the session's password when only root may connect;
  // a cancelled prompt is no error.
  const asRoot = (kind: DBKind, act: () => Promise<unknown>) =>
    withSudo(win.serverID, clientOf(kind), act)

  async function unlock(kind: DBKind) {
    if (await sudoPrompt.ask(win.serverID, clientOf(kind))) void refresh()
  }

  async function create() {
    const kind = creating
    if (!kind) return
    try {
      const make = async () =>
        void (login = await backend.create(
          win.serverID,
          kind,
          dbName.trim(),
          userName.trim() || dbName.trim(),
        ))
      if (!(await asRoot(kind, make))) return
      creating = null
      void refresh()
    } catch (e) {
      error = toUserError(e).message
    }
  }

  async function askDrop(kind: DBKind, name: string) {
    typed = ''
    try {
      dropping = { kind, name, sql: await backend.dropSQL(kind, name) }
    } catch (e) {
      flash = toUserError(e).message
    }
  }

  async function drop() {
    const p = dropping
    if (!p || typed !== p.name) return
    dropping = null
    try {
      if (!(await asRoot(p.kind, () => backend.drop(win.serverID, p.kind, p.name, p.sql)))) return
      flash = d.dropped(p.name)
    } catch (e) {
      flash = toUserError(e).message
    }
    void refresh()
  }

  let busy = $state('')
  let lastDump = $state('')

  async function dump(kind: DBKind, name: string) {
    busy = name
    flash = ''
    try {
      const run = async () => void (lastDump = await backend.dump(win.serverID, kind, name))
      if (!(await asRoot(kind, run))) return
      flash = d.dumped(lastDump)
    } catch (e) {
      flash = toUserError(e).message
    } finally {
      busy = ''
    }
  }

  // Restore: pick a dump, see the exact command, type the name.
  let restoring = $state.raw<{ kind: DBKind; name: string; dumps: string[] } | null>(null)
  let restoreFile = $state('')
  let restoreCmd = $state('')
  let restoreTyped = $state('')

  async function askRestore(kind: DBKind, name: string) {
    restoreCmd = ''
    restoreTyped = ''
    try {
      const dumps = await backend.dumps(win.serverID, kind, name)
      restoring = { kind, name, dumps }
      restoreFile = dumps[0] ?? ''
      if (restoreFile) await planRestore()
    } catch (e) {
      flash = toUserError(e).message
    }
  }

  // The tables the restore would replace, add and keep, read before it runs
  // (INCIDENT-296); null while unknown.
  let restorePlan = $state.raw<RestorePlan | null>(null)
  let restorePlanError = $state('')

  async function planRestore() {
    const r = restoring
    if (!r) return
    restorePlan = null
    restorePlanError = ''
    try {
      const plan = async () =>
        void (restoreCmd = await backend.restoreCommand(
          win.serverID,
          r.kind,
          r.name,
          restoreFile.trim(),
        ))
      if (!(await asRoot(r.kind, plan))) return
      error = ''
    } catch (e) {
      restoreCmd = ''
      error = toUserError(e).message
      return
    }
    try {
      const read = async () =>
        void (restorePlan = await backend.restorePlan(
          win.serverID,
          r.kind,
          r.name,
          restoreFile.trim(),
        ))
      await asRoot(r.kind, read)
    } catch (e) {
      restorePlanError = toUserError(e).message
    }
  }

  async function restore() {
    const r = restoring
    if (!r || restoreTyped !== r.name || !restoreCmd) return
    restoring = null
    busy = r.name
    try {
      const file = restoreFile.trim()
      const cmd = restoreCmd
      const run = () => backend.restore(win.serverID, r.kind, r.name, file, cmd)
      if (!(await asRoot(r.kind, run))) return
      flash = d.restored(r.name)
    } catch (e) {
      flash = toUserError(e).message
    } finally {
      busy = ''
    }
    void refresh()
  }

  // MongoDB login: a connection string, or one built from its fields.
  let mongoOpen = $state(false)
  let mongoMode = $state<'fields' | 'uri'>('fields')
  let mUri = $state('')
  let mHost = $state('127.0.0.1')
  let mPort = $state('27017')
  let mUser = $state('')
  let mPass = $state('')
  let mAuth = $state('admin')
  let mongoBusy = $state(false)
  let mongoError = $state('')
  const mongoURI = $derived(
    mongoMode === 'uri'
      ? mUri.trim()
      : `mongodb://${encodeURIComponent(mUser.trim())}:${encodeURIComponent(mPass)}@${mHost.trim()}:${mPort.trim()}/?authSource=${encodeURIComponent(mAuth.trim() || 'admin')}`,
  )
  const mongoReady = $derived(
    mongoMode === 'uri'
      ? mUri.trim() !== ''
      : mUser.trim() !== '' && mPass !== '' && mHost.trim() !== '',
  )

  function askMongo(port?: number) {
    findOpen = false
    mongoOpen = true
    mongoError = ''
    mPass = ''
    mUri = ''
    if (port) mPort = String(port)
  }

  function closeMongo() {
    mongoOpen = false
    mPass = ''
    mUri = ''
  }

  async function connectMongo() {
    mongoBusy = true
    mongoError = ''
    try {
      await backend.mongoConnect(win.serverID, mongoURI)
      closeMongo()
      flash = d.mongo.connected
      await refresh()
    } catch (e) {
      mongoError = toUserError(e).message
    } finally {
      mongoBusy = false
    }
  }

  async function forgetMongo() {
    try {
      await backend.mongoForget(win.serverID)
      flash = d.mongo.forgotten
      await refresh()
    } catch (e) {
      flash = toUserError(e).message
    }
  }

  // Find: read-only, shown in a dialog to pick from.
  let findOpen = $state(false)
  let finding = $state(false)
  let found = $state.raw<Found | null>(null)
  let findError = $state('')

  async function find() {
    findOpen = true
    finding = true
    found = null
    findError = ''
    try {
      found = await backend.find(win.serverID)
    } catch (e) {
      findError = toUserError(e).message
    } finally {
      finding = false
    }
  }

  // SQLite files, kept per server on this computer.
  const files = $derived(sqliteFiles.of(win.serverID))
  /** Each file's tables, or why it could not be read. */
  let infos = $state.raw<Record<string, SQLiteInfo | string>>({})

  async function loadSQLite(path: string) {
    try {
      const info = await backend.sqlite(win.serverID, path)
      infos = { ...infos, [path]: info }
    } catch (e) {
      infos = { ...infos, [path]: toUserError(e).message }
    }
  }

  $effect(() => {
    if (!connected) return
    for (const p of files) if (!(p in untrack(() => infos))) untrack(() => void loadSQLite(p))
  })

  function addSQLite(path: string) {
    sqliteFiles.add(win.serverID, path)
    void loadSQLite(path)
  }

  let addOpen = $state(false)
  let addPath = $state('')

  async function backupSQLite(path: string) {
    busy = path
    flash = ''
    try {
      lastDump = await backend.sqliteBackup(win.serverID, path)
      flash = d.sqlite.backedUp(lastDump)
    } catch (e) {
      flash = toUserError(e).message
    } finally {
      busy = ''
    }
  }

  // Restoring SQLite only types its line into a terminal.
  let sqlRestore = $state.raw<{ path: string; backups: string[] } | null>(null)
  let sqlBackup = $state('')
  let sqlLine = $state('')

  async function askSQLiteRestore(info: SQLiteInfo) {
    sqlLine = ''
    try {
      const backups = await backend.dumps(win.serverID, 'sqlite', info.backup)
      sqlRestore = { path: info.path, backups }
      sqlBackup = backups[0] ?? ''
      if (sqlBackup) await planSQLiteRestore()
    } catch (e) {
      flash = toUserError(e).message
    }
  }

  async function planSQLiteRestore() {
    if (!sqlRestore) return
    try {
      sqlLine = await backend.sqliteRestoreLine(sqlRestore.path, sqlBackup)
    } catch (e) {
      sqlLine = ''
      flash = toUserError(e).message
    }
  }

  const baseName = (p: string) => p.replace(/^.*\//, '')
  const dir = (p: string) => p.replace(/\/[^/]*$/, '') || '/'

  // What the sidebar has selected (Finder layout): an engine, when it has
  // no database to pick or needs a step first; a database; or an SQLite file.
  // A table of the selected database opens in the content pane.
  type Sel =
    | { t: 'engine'; kind: DBKind }
    | { t: 'db'; kind: DBKind; db: string }
    | { t: 'sqlite'; path: string }
  let sel = $state.raw<Sel | null>(null)
  /** The open table: its name as the backend wants it, and rows for "of n". */
  type Picked = { name: string; schema?: string; rows: number; view?: boolean }
  let picked = $state.raw<Picked | null>(null)

  // Tables open as tabs, as in MongoDB Compass: a table picked in the
  // sidebar or a list opens a tab, or goes to its tab if it has one; a tab
  // brings back its database and table; closing the one shown shows its
  // neighbour, or the database when it was the last.
  type TableTab = { key: string; sel: Sel; table: Picked }
  let tableTabs = $state.raw<TableTab[]>([])
  let activeTab = $state('')
  const selKey = (x: Sel) =>
    x.t === 'sqlite' ? `sqlite:${x.path}` : `${x.kind}/${x.t === 'db' ? x.db : ''}`
  const tabLabel = (x: Sel) => (x.t === 'sqlite' ? baseName(x.path) : x.t === 'db' ? x.db : x.kind)

  function openTable(table: Picked) {
    if (!sel) return
    const key = `${selKey(sel)}|${table.schema ?? ''}.${table.name}`
    if (!tableTabs.some((x) => x.key === key)) tableTabs = [...tableTabs, { key, sel, table }]
    activeTab = key
    picked = table
  }

  function showTab(tab: TableTab) {
    if (!same(sel, tab.sel)) {
      sel = tab.sel
      filter = ''
    }
    activeTab = tab.key
    picked = tab.table
  }

  function closeTab(key: string) {
    const i = tableTabs.findIndex((x) => x.key === key)
    if (i < 0) return
    const rest = tableTabs.filter((x) => x.key !== key)
    tableTabs = rest
    if (activeTab !== key) return
    const next = rest[Math.min(i, rest.length - 1)]
    if (next) showTab(next)
    else {
      activeTab = ''
      picked = null
    }
  }
  let filter = $state('')

  // MySQL and PostgreSQL tables, read when a database is selected (M71).
  let dbTables = $state.raw<Record<string, DBTable[] | string>>({})
  const tablesKey = (kind: DBKind, db: string) => `${kind}/${db}`
  const browsable = (kind: DBKind) => kind === 'mysql' || kind === 'postgres'

  async function loadTables(kind: DBKind, db: string) {
    const key = tablesKey(kind, db)
    try {
      dbTables = { ...dbTables, [key]: await backend.tables(win.serverID, kind, db) }
    } catch (e) {
      dbTables = { ...dbTables, [key]: toUserError(e).message }
    }
  }

  // Whether the selected database shows its tables under it in the sidebar.
  let expanded = $state(true)

  const same = (a: Sel | null, b: Sel) =>
    !!a &&
    a.t === b.t &&
    (a.t === 'sqlite'
      ? b.t === 'sqlite' && a.path === b.path
      : b.t !== 'sqlite' && a.kind === b.kind && (a.t !== 'db' || (b.t === 'db' && a.db === b.db)))

  function choose(next: Sel) {
    // A second click on what is selected: from a table back to the
    // database, else fold or unfold its tables, as a Finder disclosure.
    if (same(sel, next)) {
      if (picked) picked = null
      else expanded = !expanded
      return
    }
    expanded = true
    sel = next
    picked = null
    filter = ''
    if (next.t === 'db' && browsable(next.kind)) {
      // Read again on each pick, so a table made since shows up.
      const rest = { ...dbTables }
      delete rest[tablesKey(next.kind, next.db)]
      dbTables = rest
      void loadTables(next.kind, next.db)
    }
  }

  // Each engine's logo, in its brand color, beside its databases and name.
  // MariaDB's seal reads at 14px, where MySQL's mark is mostly its wordmark.
  const logos = {
    mysql: techIcons.mariadb,
    postgres: techIcons.postgres,
    mongo: techIcons.mongodb,
  }
  // The pack draws MariaDB in the text color; its own seal is copper, which
  // reads on light and dark alike.
  const tint = (def: { color?: string | null }) =>
    def === techIcons.mariadb ? '#C0765A' : (def.color ?? 'var(--fg)')

  // Engines with a database to pick come first, then SQLite files, then the
  // engines that are missing or need a step first.
  const ready = $derived(shown.filter((e) => engineOK(e) && e.dbs.length > 0))
  const idle = $derived(shown.filter((e) => !(engineOK(e) && e.dbs.length > 0)))

  const engineOK = (e: DBEngine) => e.installed && !e.needsRoot && !e.needsAuth && !e.error
  /** The sidebar's one line for an engine with nothing to pick yet. */
  const status = (e: DBEngine) =>
    !e.installed
      ? d.layout.missing
      : e.needsRoot
        ? d.layout.root
        : e.needsAuth
          ? d.mongo.login
          : e.error
            ? d.layout.failed
            : d.none
  const selEngine = $derived.by(() => {
    const s = sel
    return s && s.t !== 'sqlite' ? engines?.find((e) => e.kind === s.kind) : undefined
  })
  const selDB = $derived.by(() => {
    const s = sel
    return s?.t === 'db' ? selEngine?.dbs.find((x) => x.name === s.db) : undefined
  })
  const selInfo = $derived(sel?.t === 'sqlite' ? infos[sel.path] : undefined)
  const selTables = $derived(sel?.t === 'db' ? dbTables[tablesKey(sel.kind, sel.db)] : undefined)

  function stillThere(s: Sel, list: DBEngine[]): boolean {
    if (s.t === 'sqlite') return files.includes(s.path)
    const e = list.find((x) => x.kind === s.kind)
    if (!e) return false
    return s.t === 'engine' || e.dbs.some((x) => x.name === s.db)
  }

  // The first database, or the first engine, once the list is read; and back
  // to that when the selection is gone after a refresh or a delete.
  $effect(() => {
    const list = shown
    const s = untrack(() => sel)
    if (s && stillThere(s, list)) return
    const withDB = list.find((x) => engineOK(x) && x.dbs.length > 0)
    const first = withDB?.dbs[0]
    const next: Sel | null =
      withDB && first
        ? { t: 'db', kind: withDB.kind, db: first.name }
        : files[0]
          ? { t: 'sqlite', path: files[0] }
          : list[0]
            ? { t: 'engine', kind: list[0].kind }
            : null
    if (next) untrack(() => choose(next))
  })

  const shownName = (x: { name: string; schema?: string }) =>
    x.schema && x.schema !== 'public' ? `${x.schema}.${x.name}` : x.name
  const matches = (name: string) =>
    !filter.trim() || name.toLowerCase().includes(filter.trim().toLowerCase())

  function startCreate(kind: DBKind) {
    creating = kind
    dbName = ''
    userName = ''
    createSQL = ''
    error = ''
  }

  // The ⋯ menu of the toolbar, for what is selected.
  const moreActions = $derived.by((): (Action | null)[] => {
    if (sel?.t === 'db') {
      const kind = sel.kind
      const db = sel.db
      // In a container (#676) Davish only reads: no new database, no drop.
      if (selEngine?.via) return [{ label: d.tunnel, run: () => void tunnel(kind) }]
      return [
        { label: d.tunnel, run: () => void tunnel(kind) },
        { label: d.create, run: () => startCreate(kind) },
        null,
        { label: d.drop, danger: true, run: () => void askDrop(kind, db) },
      ]
    }
    if (sel?.t === 'sqlite') {
      const path = sel.path
      return [
        { label: d.showInFiles, run: () => openFilesAt(win.serverID, dir(path)) },
        null,
        { label: d.sqlite.remove, run: () => sqliteFiles.remove(win.serverID, path) },
      ]
    }
    return []
  })

  const title = $derived(
    picked
      ? shownName(picked)
      : sel?.t === 'db'
        ? sel.db
        : sel?.t === 'sqlite'
          ? baseName(sel.path)
          : sel
            ? d.engines[sel.kind]
            : d.title,
  )
  const subtitle = $derived(
    sel?.t === 'db'
      ? picked
        ? `${d.engines[sel.kind]} · ${sel.db}`
        : d.engines[sel.kind]
      : sel?.t === 'sqlite'
        ? picked
          ? `${d.sqlite.title} · ${baseName(sel.path)}`
          : d.sqlite.title
        : '',
  )

  // The sidebar's edge drags (150–420px, one width for the app, ← → when
  // focused, double click resets), as in FilterShell.
  const sideKey = 'sidebar:database'
  let sideW = $state(storedSidebar(load<unknown>(sideKey, null)))
  let shell = $state<HTMLDivElement>()

  // A phone shows the list, then what was picked in it over the whole
  // screen; Back goes to the list again. A tablet keeps both side by side.
  const isPhone = import.meta.env.MODE === 'mobile'
  let phoneMain = $state(false)
  let mainEl = $state<HTMLDivElement>()
  function pickedOnPhone(e: MouseEvent) {
    if (isPhone && e.target instanceof Element && e.target.closest('button.item')) phoneMain = true
  }
  $effect(() => {
    if (isPhone && phoneMain && mainEl && !document.documentElement.hasAttribute('data-wide'))
      return claimBack(mainEl, () => (phoneMain = false))
  })
  let nav = $state<HTMLElement>()
  let resizing = $state(false)

  function sideTo(x: number) {
    const box = shell?.getBoundingClientRect()
    if (!box) return
    sideW = sidebarWidth(lang === 'ar' ? box.right - x : x - box.left) ?? sideW
  }

  function sideDown(e: PointerEvent) {
    if (e.button !== 0) return
    e.preventDefault()
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    resizing = true
  }

  function sideUp() {
    if (!resizing) return
    resizing = false
    save(sideKey, sideW)
  }

  function sideKeyDown(e: KeyboardEvent) {
    const step = e.key === 'ArrowLeft' ? -20 : e.key === 'ArrowRight' ? 20 : 0
    const box = nav?.getBoundingClientRect()
    if (!step || !box) return
    e.preventDefault()
    sideTo((lang === 'ar' ? box.left : box.right) + step)
    save(sideKey, sideW)
  }

  // Export of the open table (CSV, JSON, XML, SQL), written by Go to a
  // file on this computer; the table view tells the sort and filter.
  const formats: ExportFormat[] = ['csv', 'json', 'xml', 'sql']
  let tableQuery = $state.raw<SQLiteQuery>({})
  let exportOpen = $state(false)
  let exportFormat = $state<ExportFormat>('csv')
  /** Rows written so far; null when no export runs. */
  let exportRows = $state<number | null>(null)
  let exportError = $state('')
  /** Where the file goes: this computer (a save dialog) or the server. */
  let exportWhere = $state<'local' | 'server'>('local')
  /** The new file on the server, when saving there. */
  let exportPath = $state('')
  /** The finished export, shown with a way to view or find the file. */
  let exportDone = $state.raw<(ExportResult & { where: 'local' | 'server' }) | null>(null)
  /** The start of the exported file, once asked for. */
  let exportView = $state.raw<ExportPreview | null>(null)
  let exportViewer = $state.raw<typeof import('../editor/CodeEditor.svelte').default | null>(null)

  function askExport() {
    exportError = ''
    exportDone = null
    exportView = null
    exportOpen = true
  }

  // The name the save dialog would offer: the table's, with the format's
  // extension.
  const exportName = (table: string, f: ExportFormat) => {
    const safe = [...table].map((c) => (c < ' ' || '/\\:*?"<>|'.includes(c) ? '_' : c)).join('')
    return `${safe.replace(/^[. ]+|[. ]+$/g, '') || 'export'}.${f}`
  }

  async function exportToServer() {
    exportWhere = 'server'
    if (exportPath || !picked) return
    const name = exportName(picked.name, exportFormat)
    try {
      const home = await backend.home(win.serverID)
      if (!exportPath) exportPath = `${home.replace(/\/$/, '')}/${name}`
    } catch {
      if (!exportPath) exportPath = `/tmp/${name}`
    }
  }

  // Keep the server file's extension in step with the format.
  $effect(() => {
    const f = exportFormat
    untrack(() => {
      if (/\.(csv|json|xml|sql)$/.test(exportPath))
        exportPath = exportPath.replace(/\.(csv|json|xml|sql)$/, `.${f}`)
    })
  })

  function closeExport() {
    exportOpen = false
    exportDone = null
    exportView = null
  }

  async function viewExport() {
    const path = exportDone?.path
    if (!path) return
    exportError = ''
    try {
      const [view, mod] = await Promise.all([
        backend.exportPreview(path),
        exportViewer ? null : import('../editor/CodeEditor.svelte'),
      ])
      if (mod) exportViewer = mod.default
      exportView = view
    } catch (e) {
      exportError = toUserError(e).message
    }
  }

  async function revealExport() {
    const path = exportDone?.path
    if (!path) return
    try {
      await backend.exportReveal(path)
    } catch (e) {
      exportError = toUserError(e).message
    }
  }

  /** A file name on this computer, Windows paths included. */
  const localName = (p: string) => p.split(/[\\/]/).pop() ?? p

  async function runExport() {
    const s = sel
    const p = picked
    if (!s || !p || s.t === 'engine' || exportRows !== null) return
    const req =
      s.t === 'sqlite'
        ? {
            kind: 'sqlite' as const,
            db: s.path,
            table: p.name,
            format: exportFormat,
            query: tableQuery,
          }
        : {
            kind: s.kind,
            db: s.db,
            schema: p.schema ?? '',
            table: p.name,
            view: p.view,
            format: exportFormat,
            query: { sort: tableQuery.sort, desc: tableQuery.desc },
          }
    exportError = ''
    exportRows = 0
    const off = hasRuntime
      ? onDatabaseExport((e) => {
          if (e.serverID === win.serverID) exportRows = e.rows
        })
      : () => {}
    try {
      const where = exportWhere
      const r =
        where === 'server'
          ? await backend.exportServer(win.serverID, req, exportPath.trim())
          : await backend.export(win.serverID, req, d.export.saveTitle)
      if (r.canceled) {
        flash = d.export.canceled
        exportOpen = false
      } else if (r.path) {
        // Stay open on the result: where the file is, and a way to look at it.
        exportDone = { ...r, where }
        flash = d.export.done(r.rows, r.path)
      }
      // No path and not cancelled: the save dialog was closed; stay here.
    } catch (e) {
      exportError = toUserError(e).message
    } finally {
      off()
      exportRows = null
    }
  }

  async function tunnel(kind: DBKind) {
    try {
      const tn = await backend.tunnel(win.serverID, ports[kind])
      flash = d.tunnelOpen(ports[kind], tn.localPort)
    } catch (e) {
      flash = toUserError(e).message
    }
  }
</script>

{#snippet tableItems(list: { name: string; schema?: string; rows: number; view?: boolean }[])}
  {#each list.filter((x) => matches(shownName(x))) as x (shownName(x))}
    <button
      class="item table"
      class:active={picked !== null && shownName(picked) === shownName(x)}
      title={shownName(x)}
      onclick={() => openTable({ name: x.name, schema: x.schema, rows: x.rows, view: x.view })}
    >
      <Icon name={x.view ? 'grid' : 'viewTable'} size={14} />
      <span class="label mono">{shownName(x)}</span>
    </button>
  {/each}
{/snippet}

{#snippet chevron(on: boolean, can: boolean)}
  <span class="chev" class:open={on && expanded} aria-hidden="true">
    {#if can}<Icon name="chevronRight" size={10} strokeWidth={2.6} />{/if}
  </span>
{/snippet}

{#snippet engineGroup(e: DBEngine)}
  <span class="group">{d.engines[e.kind]}</span>
  {#if !engineOK(e) || e.dbs.length === 0}
    <button
      class="item"
      class:active={sel?.t === 'engine' && sel.kind === e.kind}
      title={d.engines[e.kind]}
      onclick={() => choose({ t: 'engine', kind: e.kind })}
    >
      {@render chevron(false, false)}
      <Icon name={engineOK(e) ? 'disk' : 'warning'} size={15} />
      <span class="label muted">{status(e)}</span>
    </button>
  {:else}
    {#each e.dbs as db (db.name)}
      {@const on = sel?.t === 'db' && sel.kind === e.kind && sel.db === db.name}
      <button
        class="item"
        class:active={on && !picked}
        title={db.name}
        aria-expanded={browsable(e.kind) ? on && expanded : undefined}
        onclick={() => choose({ t: 'db', kind: e.kind, db: db.name })}
      >
        {@render chevron(on, browsable(e.kind))}
        <span class="logo" style:color={tint(logos[e.kind])}
          ><Icon def={logos[e.kind]} size={14} /></span
        >
        <span class="label mono">{db.name}</span>
        <span class="value">{formatBytes(db.size)}</span>
      </button>
      {#if on && expanded && Array.isArray(selTables)}
        {@render tableItems(selTables)}
      {/if}
    {/each}
  {/if}
{/snippet}

{#snippet sqliteGroup()}
  <span class="group with-add">
    {d.sqlite.title}
    <button
      class="add"
      title={d.sqlite.add}
      aria-label={d.sqlite.add}
      onclick={() => {
        addOpen = true
        addPath = ''
      }}
    >
      <Icon name="plus" size={12} strokeWidth={2.4} />
    </button>
  </span>
  {#each files as path (path)}
    {@const on = sel?.t === 'sqlite' && sel.path === path}
    {@const info = infos[path]}
    {@const readable = !!info && typeof info !== 'string'}
    <button
      class="item"
      class:active={on && !picked}
      title={path}
      aria-expanded={readable ? on && expanded : undefined}
      onclick={() => choose({ t: 'sqlite', path })}
    >
      {@render chevron(on, readable)}
      {#if typeof info === 'string'}
        <Icon name="warning" size={15} />
      {:else}
        <span class="logo" style:color={tint(techIcons.sqlite)}
          ><Icon def={techIcons.sqlite} size={14} /></span
        >
      {/if}
      <span class="label mono">{baseName(path)}</span>
    </button>
    {#if on && expanded && info && typeof info !== 'string'}
      {@render tableItems(info.tables)}
    {/if}
  {/each}
{/snippet}

<div
  class="dbapp"
  class:blurred={!ctx.focused}
  class:resizing
  class:phone-main={phoneMain}
  bind:this={shell}
>
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
  <nav
    class="sidebar"
    aria-label={d.title}
    style:width={sideW === null || isPhone ? undefined : `${sideW}px`}
    bind:this={nav}
    onclick={pickedOnPhone}
  >
    <TitleBar bare />
    {#if connected && engines}
      <label class="filter">
        <Icon name="search" size={12} />
        <input
          bind:value={filter}
          placeholder={d.layout.filter}
          aria-label={d.layout.filter}
          spellcheck="false"
        />
      </label>
      <div class="items">
        {#each ready as e (e.kind)}{@render engineGroup(e)}{/each}
        {#if files.length > 0}{@render sqliteGroup()}{/if}
        {#each idle as e (e.kind)}{@render engineGroup(e)}{/each}
        {#if files.length === 0}{@render sqliteGroup()}{/if}
      </div>
    {/if}
  </nav>
  <!-- A focusable separator is a widget (ARIA); Svelte does not know it. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div
    class="resizer"
    role="separator"
    aria-orientation="vertical"
    aria-label={t.common.resizeSidebar}
    aria-valuenow={sideW ?? undefined}
    title={t.common.resizeSidebar}
    tabindex="0"
    onpointerdown={sideDown}
    onpointermove={(e) => resizing && sideTo(e.clientX)}
    onpointerup={sideUp}
    onpointercancel={sideUp}
    ondblclick={() => {
      sideW = null
      save(sideKey, null)
    }}
    onkeydown={sideKeyDown}
  ></div>

  <div class="main" bind:this={mainEl}>
    <!-- Pointer handlers here only add window dragging, as on the title bar. -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="toolbar" onpointerdown={ctx.startDrag} ondblclick={ctx.toggleMaximize}>
      <div class="heading">
        {#if sel?.t === 'sqlite'}
          <span class="logo big" style:color={tint(techIcons.sqlite)}
            ><Icon def={techIcons.sqlite} size={16} /></span
          >
        {:else if sel}
          <span class="logo big" style:color={tint(logos[sel.kind])}
            ><Icon def={logos[sel.kind]} size={16} /></span
          >
        {/if}
        <h2 class="name" class:mono={sel !== null && sel.t !== 'engine'} {title}>{title}</h2>
        {#if subtitle}<span class="sub">{subtitle}</span>{/if}
      </div>
      <span class="spacer"></span>
      {#if connected && sel?.t === 'db' && selDB}
        {@const s = sel}
        <div class="btn-group">
          {#if picked}
            <button class="btn-sm" onclick={askExport}>{d.export.button}</button>
          {/if}
          {#if !selEngine?.via}
            <button class="btn-sm" disabled={busy === s.db} onclick={() => void dump(s.kind, s.db)}
              >{busy === s.db ? d.working : d.dump}</button
            >
            <button
              class="btn-sm"
              disabled={busy === s.db}
              onclick={() => void askRestore(s.kind, s.db)}>{d.restore}</button
            >
          {/if}
          <ActionMenu small label={d.layout.more} actions={moreActions} />
        </div>
      {:else if connected && sel?.t === 'sqlite'}
        {@const path = sel.path}
        <div class="btn-group">
          {#if picked}
            <button class="btn-sm" onclick={askExport}>{d.export.button}</button>
          {/if}
          {#if selInfo && typeof selInfo !== 'string'}
            {@const info = selInfo}
            <button class="btn-sm" disabled={busy === path} onclick={() => void backupSQLite(path)}
              >{busy === path ? d.working : d.sqlite.backup}</button
            >
            <button class="btn-sm" onclick={() => void askSQLiteRestore(info)}>{d.restore}</button>
          {/if}
          <ActionMenu small label={d.layout.more} actions={moreActions} />
        </div>
      {:else if connected && selEngine && engineOK(selEngine)}
        {@const kind = selEngine.kind}
        <div class="btn-group">
          <button class="btn-sm" onclick={() => void tunnel(kind)}>{d.tunnel}</button>
          {#if !selEngine.via}
            <button class="btn-sm" onclick={() => startCreate(kind)}>{d.create}</button>
          {/if}
        </div>
      {/if}
      <button
        class="tool find"
        aria-label={d.find}
        disabled={!connected || finding}
        title={d.found.title}
        onclick={() => void find()}
      >
        <Icon name="search" size={13} strokeWidth={2.2} />
        <span class="find-label">{d.find}</span>
      </button>
      <button
        class="tool"
        aria-label={d.refresh}
        title={d.refresh}
        class:spin={loading}
        disabled={!connected || loading}
        onclick={() => void refresh()}
      >
        <Icon name="refresh" size={14} strokeWidth={2.2} />
      </button>
    </div>

    {#if flash || error}
      <div class="strip">
        {#if flash}
          <p class="flash" role="status">
            {flash}
            {#if lastDump && flash.includes(lastDump)}
              <button class="link" onclick={() => openFilesAt(win.serverID, dir(lastDump))}
                >{d.showInFiles}</button
              >
            {/if}
          </p>
        {/if}
        {#if error}<p class="error" role="alert">{error}</p>{/if}
      </div>
    {/if}

    {#if connected && tableTabs.length > 0}
      <div class="tabstrip" role="tablist" aria-label={d.tabs.label}>
        {#each tableTabs as tab (tab.key)}
          {@const on = !!picked && tab.key === activeTab}
          <div class="ttab" class:on>
            <button
              role="tab"
              class="tlabel"
              aria-selected={on}
              title={`${tabLabel(tab.sel)} · ${tab.table.name}`}
              onclick={() => showTab(tab)}
            >
              <span class="tname">{tab.table.name}</span>
              <small>{tabLabel(tab.sel)}</small>
            </button>
            <button
              class="tclose"
              aria-label={d.tabs.close(tab.table.name)}
              title={d.tabs.close(tab.table.name)}
              onclick={() => closeTab(tab.key)}
            >
              <Icon name="close" size={10} strokeWidth={2.5} />
            </button>
          </div>
        {/each}
        <button
          class="tadd"
          aria-label={d.tabs.add}
          title={d.tabs.add}
          onclick={() => (picked = null)}
        >
          <Icon name="plus" size={12} strokeWidth={2.2} />
        </button>
      </div>
    {/if}

    {#if !connected}
      <Empty icon="server" title={d.offline} />
    {:else if engines === null}
      <Empty icon="disk" title={error || d.loading} />
    {:else if picked && sel?.t === 'db'}
      {@const s = sel}
      {@const tb = picked}
      {#key activeTab}
        <SQLiteTable
          serverID={win.serverID}
          file={s.db}
          table={shownName(tb)}
          total={Math.max(tb.rows, 0)}
          onquery={(q) => (tableQuery = q)}
          read={(at, q) =>
            backend.rows(win.serverID, s.kind, s.db, tb.schema ?? '', tb.name, at, q)}
        />
      {/key}
    {:else if picked && sel?.t === 'sqlite'}
      {#key activeTab}
        <SQLiteTable
          serverID={win.serverID}
          file={sel.path}
          table={picked.name}
          total={picked.rows}
          onquery={(q) => (tableQuery = q)}
        />
      {/key}
    {:else if sel?.t === 'db' && selEngine}
      {@const s = sel}
      <div class="content">
        {#if browsable(s.kind)}
          <p class="muted note">
            {selEngine?.via
              ? d.viaContainer(selEngine.via)
              : d.tables.adminNote(s.kind === 'postgres' ? 'sudo -u postgres psql' : 'sudo mysql')}
          </p>
          {#if typeof selTables === 'string'}
            <p class="error" role="alert">{selTables}</p>
          {:else if !selTables}
            <p class="muted">{d.loading}</p>
          {:else if selTables.length === 0}
            <p class="muted">{d.tables.none}</p>
          {:else}
            <table class="list">
              <tbody>
                {#each selTables as x (shownName(x))}
                  <tr
                    onclick={() =>
                      openTable({ name: x.name, schema: x.schema, rows: x.rows, view: x.view })}
                  >
                    <td>
                      <button
                        class="link mono"
                        onclick={(ev) => {
                          ev.stopPropagation()
                          openTable({ name: x.name, schema: x.schema, rows: x.rows, view: x.view })
                        }}>{shownName(x)}</button
                      >
                      {#if x.view}<span class="muted small">{d.tables.view}</span>{/if}
                    </td>
                    <td class="num muted">{x.rows < 0 ? '' : d.tables.rows(x.rows)}</td>
                    <td class="num muted">{x.view ? '' : formatBytes(x.size)}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          {/if}
        {:else}
          {@const db = selDB}
          {#if db}
            <p class="muted">
              {d.collections(db.collections ?? 0)} · {formatBytes(db.size)}
            </p>
          {/if}
        {/if}
        {#if selEngine.login}
          <p class="muted small">
            {d.mongo.loggedIn(selEngine.login)}
            <button class="link" onclick={() => void forgetMongo()}>{d.mongo.forget}</button>
          </p>
        {/if}
      </div>
    {:else if sel?.t === 'sqlite'}
      {@const info = selInfo}
      <div class="content">
        <p class="muted mono path">{sel.path}</p>
        {#if typeof info === 'string'}
          <p class="error">{info}</p>
        {:else if !info}
          <p class="muted">{d.loading}</p>
        {:else}
          <p class="muted">
            {d.sqlite.tables(info.tables.length)} · {formatBytes(info.size)} · {info.journal}
            {#if info.root}· {d.sqlite.rootOnly}{/if}
          </p>
          <table class="list">
            <tbody>
              {#each info.tables as tb (tb.name)}
                <tr onclick={() => openTable({ name: tb.name, rows: tb.rows })}>
                  <td>
                    <button
                      class="link mono"
                      onclick={(ev) => {
                        ev.stopPropagation()
                        openTable({ name: tb.name, rows: tb.rows })
                      }}>{tb.name}</button
                    >
                  </td>
                  <td class="num muted">{d.sqlite.rows(tb.rows)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
      </div>
    {:else if selEngine}
      {@const e = selEngine}
      <div class="content">
        {#if !e.installed}
          <p class="muted">{d.notInstalled}</p>
          <NotInstalled
            compact
            serverID={win.serverID}
            tool={e.kind === 'mysql' ? 'mariadb' : 'postgres'}
            name={d.engines[e.kind]}
            onretry={() => void refresh()}
          />
        {:else if e.container}
          <p class="muted">{d.container}</p>
        {:else if e.needsRoot}
          <p class="muted">{d.needsRoot}</p>
          <div class="actions">
            {#if e.askSudo}
              <button type="button" class="btn btn-primary" onclick={() => void unlock(e.kind)}>
                <Icon name="key" size={13} />
                {t.sudo.journal}
              </button>
            {/if}
            <button
              type="button"
              class="btn"
              onclick={() => openTerminalAt(win.serverID, undefined, e.client)}
            >
              <Icon name="terminal" size={13} />
              {d.openClient(e.client)}
            </button>
          </div>
        {:else if e.needsAuth}
          <p class="muted">{d.mongo.needsAuth}</p>
          {#if e.error}<p class="error">{e.error}</p>{/if}
          <div class="actions">
            <button type="button" class="btn btn-primary" onclick={() => askMongo()}>
              <Icon name="key" size={13} />
              {d.mongo.login}
            </button>
          </div>
        {:else if e.error}
          <p class="error">{e.error}</p>
        {:else}
          {#if e.via}<p class="muted">{d.viaContainer(e.via)}</p>{/if}
          <p class="muted">{d.none}</p>
        {/if}
      </div>
    {:else}
      <div class="content">
        <Empty icon="disk" title={d.layout.pick} />
        {#if files.length === 0}<p class="muted small center">{d.sqlite.none}</p>{/if}
      </div>
    {/if}

    {#if connected && engines && !picked}
      <details class="how">
        <summary><Icon name="info" size={13} /> {d.how.title}</summary>
        <ul>
          {#each d.how.items as item (item)}<li>{item}</li>{/each}
        </ul>
      </details>
    {/if}
  </div>
</div>

<Dialog
  open={exportOpen}
  title={exportView && exportDone?.path
    ? localName(exportDone.path)
    : exportDone
      ? d.export.finished
      : picked
        ? d.export.title(shownName(picked))
        : ''}
  width={exportView ? 760 : 480}
  onclose={() => {
    if (exportRows === null) closeExport()
  }}
>
  {#if exportDone?.path && exportView}
    {@const Viewer = exportViewer}
    {#if exportView.truncated}
      <p class="muted small">{d.export.truncated(formatBytes(exportView.bytes))}</p>
    {/if}
    <div class="export-view">
      {#if Viewer}
        <Viewer
          doc={exportView.text}
          language={exportFormat === 'json' ? 'json' : 'plain'}
          readOnly
        />
      {/if}
    </div>
    {#if exportError}<p class="error" role="alert">{exportError}</p>{/if}
  {:else if exportDone?.path}
    <p class="export-ok">
      <Icon name="check" size={15} strokeWidth={2.4} />
      {exportDone.where === 'server'
        ? d.export.savedServer(exportDone.rows, formatBytes(exportDone.bytes))
        : d.export.saved(exportDone.rows, formatBytes(exportDone.bytes))}
    </p>
    <p class="mono export-path" title={exportDone.path}>{exportDone.path}</p>
    {#if exportDone.capped}<p class="muted small">{d.export.capped}</p>{/if}
    <p class="note-lock">
      <Icon name="lock" size={13} />
      {exportDone.where === 'server' ? d.export.serverPrivate : d.export.private}
    </p>
    {#if exportError}<p class="error" role="alert">{exportError}</p>{/if}
  {:else}
    <div class="where" role="radiogroup" aria-label={d.export.where}>
      <span class="muted small">{d.export.where}</span>
      <label class:on={exportWhere === 'local'}>
        <input
          type="radio"
          name="export-where"
          checked={exportWhere === 'local'}
          disabled={exportRows !== null}
          onchange={() => (exportWhere = 'local')}
        />
        {d.export.here}
      </label>
      <label class:on={exportWhere === 'server'}>
        <input
          type="radio"
          name="export-where"
          checked={exportWhere === 'server'}
          disabled={exportRows !== null}
          onchange={() => void exportToServer()}
        />
        {d.export.server}
      </label>
    </div>
    <div class="formats" role="radiogroup" aria-label={d.export.format}>
      {#each formats as f (f)}
        <label class="fmt" class:on={exportFormat === f}>
          <input
            type="radio"
            name="export-format"
            value={f}
            bind:group={exportFormat}
            disabled={exportRows !== null}
          />
          <span>
            <strong>{d.export.formats[f].label}</strong>
            <small>{d.export.formats[f].hint}</small>
          </span>
        </label>
      {/each}
    </div>
    {#if exportWhere === 'server'}
      <label class="export-dest">
        <span class="muted small">{d.export.serverPath}</span>
        <input
          class="input mono"
          spellcheck="false"
          autocomplete="off"
          bind:value={exportPath}
          disabled={exportRows !== null}
        />
      </label>
    {/if}
    <p class="muted small">
      {exportWhere === 'server' ? d.export.noteServer : d.export.note}
    </p>
    <p class="note-lock">
      <Icon name="lock" size={13} />
      {exportWhere === 'server' ? d.export.serverPrivate : d.export.private}
    </p>
    {#if exportRows !== null}
      <p class="small" role="status">{d.export.running(exportRows)}</p>
    {/if}
    {#if exportError}<p class="error" role="alert">{exportError}</p>{/if}
  {/if}
  {#snippet footer()}
    <span class="spacer"></span>
    {#if exportDone?.path}
      {#if exportView}
        <button type="button" class="btn" onclick={() => (exportView = null)}
          >{d.export.back}</button
        >
      {/if}
      {#if exportDone.where === 'server'}
        <button
          type="button"
          class="btn"
          onclick={() => exportDone?.path && openFilesAt(win.serverID, dir(exportDone.path))}
          >{d.export.showFiles}</button
        >
        <button type="button" class="btn" onclick={closeExport}>{d.export.close}</button>
        <button
          type="button"
          class="btn btn-primary"
          onclick={() => {
            if (exportDone?.path) openFileInEditor(win.serverID, exportDone.path)
            closeExport()
          }}>{d.export.openEditor}</button
        >
      {:else}
        <button type="button" class="btn" onclick={() => void revealExport()}
          >{t.transfers.reveal}</button
        >
        {#if exportView}
          <button type="button" class="btn btn-primary" onclick={closeExport}
            >{d.export.close}</button
          >
        {:else}
          <button type="button" class="btn" onclick={closeExport}>{d.export.close}</button>
          <button type="button" class="btn btn-primary" onclick={() => void viewExport()}
            >{d.export.view}</button
          >
        {/if}
      {/if}
    {:else if exportRows !== null}
      <button type="button" class="btn" onclick={() => void backend.exportCancel()}
        >{d.export.stop}</button
      >
    {:else}
      <button type="button" class="btn" onclick={() => (exportOpen = false)}
        >{t.common.cancel}</button
      >
      <button type="button" class="btn btn-primary" onclick={() => void runExport()}
        >{exportWhere === 'server' ? d.export.saveServer : d.export.save}</button
      >
    {/if}
  {/snippet}
</Dialog>

<Dialog open={mongoOpen} title={d.mongo.title} width={500} onclose={closeMongo}>
  <div class="tabs" role="tablist">
    <button
      type="button"
      role="tab"
      aria-selected={mongoMode === 'fields'}
      class:on={mongoMode === 'fields'}
      onclick={() => (mongoMode = 'fields')}>{d.mongo.byFields}</button
    >
    <button
      type="button"
      role="tab"
      aria-selected={mongoMode === 'uri'}
      class:on={mongoMode === 'uri'}
      onclick={() => (mongoMode = 'uri')}>{d.mongo.byUri}</button
    >
  </div>
  {#if mongoMode === 'uri'}
    <label class="field">
      <span>{d.mongo.uri}</span>
      <input
        class="input mono"
        type="password"
        bind:value={mUri}
        placeholder="mongodb://user:password@127.0.0.1:27017/?authSource=admin"
        spellcheck="false"
        autocomplete="off"
      />
    </label>
  {:else}
    <div class="row">
      <label class="field grow">
        <span>{d.mongo.host}</span>
        <input class="input" bind:value={mHost} spellcheck="false" />
      </label>
      <label class="field port">
        <span>{d.mongo.port}</span>
        <input class="input" bind:value={mPort} inputmode="numeric" />
      </label>
    </div>
    <div class="row">
      <label class="field">
        <span>{d.mongo.user}</span>
        <input class="input" bind:value={mUser} spellcheck="false" autocomplete="off" />
      </label>
      <label class="field">
        <span>{d.mongo.password}</span>
        <input class="input" type="password" bind:value={mPass} autocomplete="off" />
      </label>
    </div>
    <label class="field">
      <span>{d.mongo.authSource}</span>
      <input class="input" bind:value={mAuth} spellcheck="false" />
    </label>
  {/if}
  <p class="note-lock"><Icon name="lock" size={13} /> {d.mongo.keep}</p>
  <details class="how">
    <summary>{d.how.title}</summary>
    <ul>
      {#each d.how.items.slice(0, 3) as item (item)}<li>{item}</li>{/each}
    </ul>
  </details>
  {#if mongoError}<p class="error" role="alert">{mongoError}</p>{/if}
  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={closeMongo}>{t.common.cancel}</button>
    <button
      type="button"
      class="btn btn-primary"
      disabled={!mongoReady || mongoBusy}
      onclick={() => void connectMongo()}>{mongoBusy ? d.mongo.connecting : d.mongo.connect}</button
    >
  {/snippet}
</Dialog>

<Dialog open={findOpen} title={d.found.title} width={560} onclose={() => (findOpen = false)}>
  <p class="muted small">{d.found.hint}</p>
  {#if finding}
    <p class="muted">{d.found.scanning}</p>
  {:else if findError}
    <p class="error">{findError}</p>
  {:else if found}
    <h5>{d.found.running}</h5>
    {#if found.running.length === 0}
      <p class="muted">{d.found.noRunning}</p>
    {:else}
      <ul class="found">
        {#each found.running as r (r.kind)}
          {@const e = engines?.find((x) => x.kind === r.kind)}
          <li>
            <span>
              <strong>{d.engines[r.kind]}</strong>
              <small>
                {#if r.port}{d.found.port(r.port)}{/if}
                {#if r.bind}· {r.bind}{/if}
                {#if r.auth}· {r.auth === 'on' ? d.found.authOn : d.found.authOff}{/if}
              </small>
            </span>
            {#if r.kind === 'mongo' && e?.needsAuth}
              <button class="btn" onclick={() => askMongo(r.port)}>{d.mongo.login}</button>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
    <h5>{d.found.files}</h5>
    {#if !found.sqlite3}
      <p class="warn"><Icon name="warning" size={14} /> {d.found.noSqlite3}</p>
      <div class="install">
        <NotInstalled
          compact
          serverID={win.serverID}
          tool="sqlite3"
          name="sqlite3"
          onretry={() => void find()}
          onopen={() => (findOpen = false)}
        />
      </div>
    {/if}
    {#if found.sqlite.length === 0}
      <p class="muted">{d.found.noFiles}</p>
    {:else}
      <ul class="found">
        {#each found.sqlite as f (f.path)}
          <li>
            <span>
              <span class="mono">{f.path}</span>
              <small
                >{f.root
                  ? `${formatBytes(f.size)} · ${d.found.rootOnly}`
                  : formatBytes(f.size)}</small
              >
            </span>
            {#if files.includes(f.path)}
              <small class="muted">{d.found.added}</small>
            {:else}
              <button class="btn" disabled={!found.sqlite3} onclick={() => addSQLite(f.path)}
                >{d.found.add}</button
              >
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={() => (findOpen = false)}>{d.done}</button>
  {/snippet}
</Dialog>

<Dialog open={addOpen} title={d.sqlite.addTitle} width={480} onclose={() => (addOpen = false)}>
  <label class="field">
    <span>{d.sqlite.path}</span>
    <!-- svelte-ignore a11y_autofocus -->
    <input
      class="input mono"
      bind:value={addPath}
      placeholder="/var/lib/app/data.db"
      spellcheck="false"
      autofocus
    />
  </label>
  <small>{d.sqlite.pathHint}</small>
  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={() => (addOpen = false)}>{t.common.cancel}</button>
    <button
      type="button"
      class="btn btn-primary"
      disabled={!addPath.trim().startsWith('/')}
      onclick={() => {
        addSQLite(addPath.trim())
        addOpen = false
      }}>{d.found.add}</button
    >
  {/snippet}
</Dialog>

<Dialog
  open={sqlRestore !== null}
  title={sqlRestore ? d.sqlite.restoreTitle(baseName(sqlRestore.path)) : ''}
  width={540}
  onclose={() => (sqlRestore = null)}
>
  {#if sqlRestore}
    {#if sqlRestore.backups.length === 0}
      <p class="muted">{d.sqlite.noBackups}</p>
    {:else}
      <label class="field">
        <span>{d.restoreFile}</span>
        <select class="input" bind:value={sqlBackup} onchange={() => void planSQLiteRestore()}>
          {#each sqlRestore.backups as f (f)}<option value={f}>{f}</option>{/each}
        </select>
      </label>
      <p class="warn"><Icon name="warning" size={14} /> {d.sqlite.restoreBody}</p>
      {#if sqlLine}<pre class="code">{sqlLine}</pre>{/if}
    {/if}
  {/if}
  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={() => (sqlRestore = null)}>{t.common.cancel}</button>
    <button
      type="button"
      class="btn btn-primary"
      disabled={!sqlLine}
      onclick={() => {
        openTerminalAt(win.serverID, undefined, sqlLine)
        sqlRestore = null
      }}
    >
      <Icon name="terminal" size={13} />
      {d.sqlite.toTerminal}
    </button>
  {/snippet}
</Dialog>

<Dialog
  open={creating !== null}
  title={creating ? d.createTitle(d.engines[creating]) : ''}
  width={500}
  onclose={() => (creating = null)}
>
  <div class="row">
    <label class="field">
      <span>{d.dbName}</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input
        class="input"
        bind:value={dbName}
        oninput={() => (createSQL = '')}
        autofocus
        spellcheck="false"
      />
    </label>
    <label class="field">
      <span>{d.userName}</span>
      <input
        class="input"
        bind:value={userName}
        oninput={() => (createSQL = '')}
        placeholder={dbName}
        spellcheck="false"
      />
    </label>
  </div>
  <small>{d.namesHint}</small>
  {#if createSQL}
    <p>{d.createBody}</p>
    <pre class="code">{createSQL}</pre>
  {/if}
  {#if error}<p class="error">{error}</p>{/if}
  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={() => (creating = null)}>{t.common.cancel}</button>
    {#if createSQL}
      <button type="button" class="btn btn-primary" onclick={() => void create()}>{d.create}</button
      >
    {:else}
      <button
        type="button"
        class="btn btn-primary"
        disabled={!dbName.trim()}
        onclick={() => void previewCreate()}>{d.preview}</button
      >
    {/if}
  {/snippet}
</Dialog>

<Dialog
  open={login !== null}
  title={d.loginTitle}
  width={480}
  onclose={() => ((login = null), (copied = false))}
>
  {#if login}
    <p class="warn"><Icon name="warning" size={14} /> {d.loginOnce}</p>
    <dl>
      <dt>{d.dbName}</dt>
      <dd class="mono">{login.database}</dd>
      <dt>{d.userName}</dt>
      <dd class="mono">{login.user}</dd>
      <dt>{d.password}</dt>
      <dd class="mono">{login.password}</dd>
    </dl>
  {/if}
  {#snippet footer()}
    <span class="spacer"></span>
    <button
      type="button"
      class="btn"
      onclick={async () => {
        if (login) copied = await copyText(login.password)
      }}>{copied ? d.copied : d.copyPassword}</button
    >
    <button type="button" class="btn btn-primary" onclick={() => ((login = null), (copied = false))}
      >{d.done}</button
    >
  {/snippet}
</Dialog>

<Dialog
  open={restoring !== null}
  title={restoring ? d.restoreTitle(restoring.name) : ''}
  width={540}
  onclose={() => (restoring = null)}
>
  {#if restoring}
    <label class="field">
      <span>{d.restoreFile}</span>
      {#if restoring.dumps.length > 0}
        <select class="input" bind:value={restoreFile} onchange={() => void planRestore()}>
          {#each restoring.dumps as f (f)}<option value={f}>{f}</option>{/each}
        </select>
      {:else}
        <input
          class="input"
          bind:value={restoreFile}
          onchange={() => void planRestore()}
          placeholder="/root/db-backups/{restoring.name}{restoring.kind === 'mongo'
            ? '.archive.gz'
            : '.sql.gz'}"
          spellcheck="false"
        />
        <small>{restoring.kind === 'mongo' ? d.noDumpsMongo : d.noDumps}</small>
      {/if}
    </label>
    {#if restoreCmd}
      <p class="warn">
        <Icon name="warning" size={14} />
        {restoring.kind === 'mongo' ? d.restoreBodyMongo : d.restoreBody}
      </p>
      <pre class="code">{restoreCmd}</pre>
      {#if restorePlan}
        {@const p = restorePlan}
        <div class="plan">
          {#if p.replaced.length}<p>
              <strong>{d.plan.replaced}</strong>
              {p.replaced.join(', ')}
            </p>{/if}
          {#if p.clash.length}<p class="warn-text">
              <strong>{d.plan.clash}</strong>
              {p.clash.join(', ')}
            </p>{/if}
          {#if p.added.length}<p><strong>{d.plan.added}</strong> {p.added.join(', ')}</p>{/if}
          {#if p.kept.length}<p class="muted">
              <strong>{d.plan.kept}</strong>
              {p.kept.join(', ')}
            </p>{/if}
          {#if !p.replaced.length && !p.clash.length && !p.added.length}<p class="muted">
              {d.plan.none}
            </p>{/if}
        </div>
      {:else if restorePlanError}
        <p class="warn-text">{d.plan.unknown(restorePlanError)}</p>
      {/if}
      <label class="field">
        <span>{d.typeName(restoring.name)}</span>
        <input class="input" bind:value={restoreTyped} spellcheck="false" />
      </label>
    {/if}
    {#if error}<p class="error">{error}</p>{/if}
  {/if}
  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={() => (restoring = null)}>{t.common.cancel}</button>
    <button
      type="button"
      class="btn btn-danger"
      disabled={!restoreCmd || restoreTyped !== restoring?.name}
      onclick={() => void restore()}>{d.restore}</button
    >
  {/snippet}
</Dialog>

<Dialog
  open={dropping !== null}
  title={dropping ? d.dropTitle(dropping.name) : ''}
  width={480}
  onclose={() => (dropping = null)}
>
  {#if dropping}
    <p>{d.dropBody}</p>
    <pre class="code">{dropping.sql}</pre>
    <label class="field">
      <span>{d.typeName(dropping.name)}</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="input" bind:value={typed} autofocus spellcheck="false" />
    </label>
  {/if}
  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={() => (dropping = null)}>{t.common.cancel}</button>
    <button
      type="button"
      class="btn btn-danger"
      disabled={typed !== dropping?.name}
      onclick={() => void drop()}>{d.drop}</button
    >
  {/snippet}
</Dialog>

<style>
  /* Finder layout, as Monitor and Files: a translucent sidebar of engines,
     databases and the selected database's tables beside an almost opaque
     pane, with the traffic lights in the sidebar. */
  .dbapp {
    flex: 1;
    min-height: 0;
    display: flex;
  }

  .sidebar {
    width: var(--sidebar-w);
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
    min-height: 0;
  }

  .filter {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 2px 10px 6px;
    padding: 4px 8px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    color: var(--fg-muted);
  }

  .filter input {
    flex: 1;
    min-width: 0;
    border: 0;
    padding: 0;
    background: none;
    outline: none;
    font-size: var(--text-sm);
    color: var(--fg);
  }

  .items {
    flex: 1;
    min-height: 0;
    padding: 0 10px 10px;
    display: flex;
    flex-direction: column;
    gap: 1px;
    overflow-y: auto;
  }

  .group {
    display: flex;
    align-items: center;
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-subtle);
    padding: 6px 8px 4px;
    white-space: nowrap;
  }

  .group:not(:first-child) {
    padding-top: 14px;
  }

  .group .add {
    margin-left: auto;
    display: flex;
    padding: 2px;
    border: 0;
    border-radius: 4px;
    background: none;
    color: var(--fg-subtle);
  }

  .group .add:hover {
    background: var(--row-hover);
    color: var(--accent);
  }

  .item {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    text-align: left;
    border: 0;
    background: none;
    padding: 5px 8px;
    border-radius: var(--control-radius);
    transition: background var(--dur-fast) var(--ease-out);
  }

  .item :global(svg) {
    color: var(--accent);
    flex-shrink: 0;
  }

  .chev {
    display: flex;
    flex-shrink: 0;
    width: 10px;
    margin-inline-end: -4px;
    color: var(--fg-subtle);
    transition: rotate var(--dur-fast) var(--ease-out);
  }

  .item .chev :global(svg) {
    color: inherit;
  }

  .chev.open {
    rotate: 90deg;
  }

  :global([dir='rtl']) .chev:not(.open) {
    rotate: 180deg;
  }

  .item.table {
    padding-inline-start: 34px;
    font-size: var(--text-sm);
  }

  .item.table :global(svg) {
    color: var(--fg-muted);
  }

  .item:hover:not(.active) {
    background: var(--row-hover);
  }

  .item.active {
    background: var(--sidebar-active);
  }

  .label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .value {
    font-size: var(--text-xs);
    color: var(--fg-muted);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  /* A wide grab area over the sidebar's border, lit while hovered or held. */
  .resizer {
    position: relative;
    z-index: 1;
    flex: none;
    width: 0;
    outline: none;
  }

  .resizer::before {
    content: '';
    position: absolute;
    inset: 0 -4px;
    cursor: col-resize;
  }

  .resizer::after {
    content: '';
    position: absolute;
    inset: 0 -1px;
    background: var(--accent);
    opacity: 0;
    transition: opacity var(--dur-fast) var(--ease-out);
  }

  .resizer:hover::after,
  .resizer:focus-visible::after {
    opacity: 0.4;
  }

  .dbapp.resizing > .resizer::after {
    opacity: 0.65;
  }

  .dbapp.resizing {
    cursor: col-resize;
  }

  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    background: var(--content-bg);
    border-left: 1px solid var(--divider-soft);
  }

  .toolbar {
    height: var(--window-titlebar-h);
    flex-shrink: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 10px 0 16px;
    border-bottom: 1px solid var(--divider-soft);
  }

  /* When room runs out the subtitle gives way first, then the name; the
     buttons never wrap. */
  .heading {
    flex: 0 1 auto;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 8px;
  }

  /* Brand logos keep their own color, unlike the sidebar's accent icons. */
  .logo {
    display: flex;
    flex-shrink: 0;
    width: 15px;
    justify-content: center;
  }

  .logo.big {
    width: auto;
  }

  .item .logo :global(svg) {
    color: inherit;
  }

  .name {
    flex: 0 1 auto;
    min-width: 6ch;
    margin: 0;
    font-size: var(--text-lg);
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .sub {
    flex: 0 100 auto;
    min-width: 0;
    font-size: var(--text-xs);
    color: var(--fg-muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .toolbar .btn-group {
    flex-shrink: 0;
  }

  .toolbar :global(.btn-sm) {
    white-space: nowrap;
  }

  .tool {
    flex-shrink: 0;
    border: 0;
    background: none;
    padding: 3px;
    display: flex;
    color: var(--fg-muted);
  }

  .tool.find {
    gap: 4px;
    align-items: center;
    font-size: var(--text-sm);
    padding: 3px 6px;
  }

  .tool.spin :global(svg) {
    animation: spin 1s linear infinite;
  }

  @keyframes spin {
    to {
      rotate: 360deg;
    }
  }

  .strip {
    padding: 8px 16px 0;
  }

  .export-ok {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0 0 8px;
    font-weight: 600;
  }

  .export-ok :global(svg) {
    color: var(--ok);
    flex: none;
  }

  .where {
    display: flex;
    align-items: center;
    gap: 14px;
    margin-bottom: 10px;
  }

  .where label {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-sm);
  }

  .export-dest {
    display: grid;
    gap: 4px;
    margin: 10px 0 4px;
  }

  .export-path {
    margin: 0 0 12px;
    padding: 8px 10px;
    border-radius: var(--control-radius);
    background: var(--field-bg);
    font-size: 12px;
    overflow-wrap: anywhere;
    user-select: text;
  }

  .export-view {
    height: min(60vh, 520px);
    border-radius: var(--control-radius);
    overflow: hidden;
    border: 1px solid var(--border);
    background: var(--field-bg);
  }

  .content {
    flex: 1;
    min-height: 0;
    padding: 10px 16px 16px;
    overflow: auto;
  }

  .note {
    margin-top: 0;
    font-size: var(--text-sm);
  }

  .path {
    margin-top: 0;
    overflow-wrap: anywhere;
  }

  .center {
    text-align: center;
  }

  /* "Danh sách và bảng" in DESIGN.md: rows about 30px, striped, hover tint. */
  .list {
    width: 100%;
    border-collapse: collapse;
  }

  .list td {
    height: 30px;
    padding: 0 10px;
  }

  .list tr {
    cursor: default;
  }

  .list tr:nth-child(even) td {
    background: var(--row-stripe);
  }

  .list tr:hover td {
    background: var(--row-hover);
  }

  .list td:first-child {
    border-radius: 7px 0 0 7px;
  }

  .list td:last-child {
    border-radius: 0 7px 7px 0;
  }

  .num {
    text-align: right;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }

  .link {
    border: 0;
    background: none;
    padding: 0 4px;
    color: var(--accent);
    font-size: var(--text-sm);
  }

  .list .link {
    padding: 0;
    font-size: inherit;
  }

  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 10px;
  }

  .install {
    margin: 4px 0 8px;
  }

  .spacer {
    flex: 1;
  }

  .mono {
    font-family: var(--font-mono);
  }

  .path,
  .list .mono,
  .code,
  dd.mono {
    -webkit-user-select: text;
    user-select: text;
  }

  .muted,
  small {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  p {
    margin: 8px 0;
    line-height: 1.45;
  }

  .flash {
    margin: 0;
    padding: 6px 10px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
  }

  .error {
    color: var(--danger);
  }

  .warn {
    display: flex;
    gap: 6px;
    color: var(--warn);
  }

  .row {
    display: flex;
    gap: 12px;
  }

  .field {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 4px;
    margin: 0 0 8px;
  }

  .code {
    margin: 0;
    padding: 8px 10px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    white-space: pre-wrap;
  }

  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 6px 12px;
    margin: 10px 0 0;
  }

  dt {
    color: var(--fg-muted);
  }

  dd {
    margin: 0;
  }

  .how {
    flex-shrink: 0;
    margin: 0;
    padding: 8px 16px 12px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
    border-top: 1px solid var(--divider-soft);
  }

  .how summary {
    display: inline-flex;
    gap: 6px;
    align-items: center;
    cursor: default;
    color: var(--accent);
  }

  .how ul {
    margin: 6px 0 0;
    padding-left: 18px;
    line-height: 1.5;
  }

  .how li + li {
    margin-top: 4px;
  }

  .small {
    font-size: var(--text-sm);
  }

  .tabs {
    display: flex;
    gap: 4px;
    margin-bottom: 10px;
  }

  .tabs button {
    border: 0;
    padding: 4px 10px;
    border-radius: var(--control-radius);
    background: none;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .tabs button.on {
    background: var(--fill-soft);
    color: var(--fg);
  }

  .grow {
    flex: 2;
  }

  .port {
    flex: 0 0 90px;
  }

  .note-lock {
    display: flex;
    gap: 6px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  h5 {
    margin: 12px 0 6px;
    font-size: var(--text-xs);
    font-weight: 600;
    text-transform: uppercase;
    color: var(--fg-label);
  }

  .found {
    list-style: none;
    margin: 0;
    padding: 0;
  }

  .found li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 0;
    border-bottom: 1px solid var(--border);
  }

  .found li > span {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
    overflow-wrap: anywhere;
  }

  .formats {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
    margin-bottom: 10px;
  }

  .fmt {
    display: flex;
    gap: 8px;
    align-items: flex-start;
    padding: 8px 10px;
    border: 1px solid var(--divider);
    border-radius: var(--control-radius);
    cursor: default;
  }

  .fmt.on {
    border-color: var(--accent);
    background: var(--accent-soft);
  }

  .fmt span {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .fmt input {
    margin-top: 2px;
  }

  .plan {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin: 8px 0;
    font-size: var(--text-sm);
  }

  .plan p {
    margin: 0;
    overflow-wrap: anywhere;
  }

  .warn-text {
    color: var(--warn);
    font-size: var(--text-sm);
  }

  @container window (max-width: 900px) {
    .sub,
    .find-label {
      display: none;
    }
  }

  /* Narrow window: the sidebar becomes a rail of icons; tables stay in the pane. */
  @container window (max-width: 560px) {
    .sidebar {
      width: var(--sidebar-rail-w) !important;
    }

    .resizer {
      display: none;
    }

    .filter,
    .group,
    .label,
    .value,
    .item.table {
      display: none;
    }

    .item {
      justify-content: center;
    }

    .toolbar {
      padding-left: 12px;
    }

    .tool.find {
      display: none;
    }
  }

  /* A narrow phone: the list, or what was picked in it, over the whole
     screen (Back goes to the list). */
  :global([data-phone]:not([data-wide])) .sidebar {
    flex: 1;
    width: auto;
  }

  :global([data-phone]:not([data-wide])) .resizer,
  :global([data-phone]:not([data-wide])) .main,
  :global([data-phone]:not([data-wide])) .phone-main .sidebar {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .phone-main .main {
    display: flex;
  }

  /* Its name on one line, the buttons on the next. */
  :global([data-phone]:not([data-wide])) .toolbar {
    height: auto;
    flex-wrap: wrap;
    row-gap: 6px;
    padding: 8px 10px 8px 16px;
  }

  /* The name with the search and refresh at its end, the buttons on a row
     of their own under it, sharing its width; the search is its icon
     alone, as in the other apps' toolbars. */
  :global([data-phone]:not([data-wide])) .heading {
    flex: 1 1 0;
  }

  :global([data-phone]:not([data-wide])) .toolbar .spacer {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .toolbar .btn-group {
    order: 1;
    flex: 1 1 100%;
    display: flex;
  }

  :global([data-phone]:not([data-wide])) .toolbar .btn-group > :global(.btn-sm) {
    flex: 1 1 auto;
  }

  :global([data-phone]:not([data-wide])) .find-label {
    display: none;
  }

  /* The list of tables never scrolls sideways: a long name wraps under
     itself, its rows and size on a line below it, as a phone list. */
  :global([data-phone]:not([data-wide])) .content {
    overflow-x: hidden;
  }

  :global([data-phone]:not([data-wide])) .list,
  :global([data-phone]:not([data-wide])) .list tbody {
    display: block;
  }

  :global([data-phone]:not([data-wide])) .list tr {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    column-gap: 4px;
    min-height: 44px;
    box-sizing: border-box;
    padding: 6px 10px;
    border-radius: 7px;
  }

  :global([data-phone]:not([data-wide])) .list tr:nth-child(even) {
    background: var(--row-stripe);
  }

  :global([data-phone]:not([data-wide])) .list td {
    display: block;
    height: auto;
    padding: 0;
    background: none;
  }

  :global([data-phone]:not([data-wide])) .list td:first-child {
    flex-basis: 100%;
    min-width: 0;
    overflow-wrap: anywhere;
  }

  :global([data-phone]:not([data-wide])) .list .link {
    text-align: start;
    overflow-wrap: anywhere;
  }

  :global([data-phone]:not([data-wide])) .list td.num {
    font-size: var(--text-xs);
    text-align: start;
  }

  :global([data-phone]:not([data-wide])) .list td.num:empty {
    display: none;
  }

  :global([data-phone]:not([data-wide])) .list td.num:not(:empty) + td.num:not(:empty)::before {
    content: '· ';
  }
  /* The open tables, as Compass's tabs: the one shown stands out, each
     closes from its ×, "+" goes back to the database to open another. */
  .tabstrip {
    flex: none;
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 6px 10px;
    border-bottom: 1px solid var(--divider-soft);
    overflow-x: auto;
    scrollbar-width: none;
  }

  .tabstrip::-webkit-scrollbar {
    display: none;
  }

  .ttab {
    flex: none;
    display: flex;
    align-items: center;
    max-width: 220px;
    border-radius: var(--control-radius);
    color: var(--fg-muted);
  }

  .ttab:hover {
    background: var(--fill-soft);
  }

  .ttab.on {
    background: var(--accent-soft);
    color: var(--fg);
  }

  .tlabel {
    display: flex;
    align-items: baseline;
    gap: 6px;
    min-width: 0;
    padding: 4px 4px 4px 10px;
    border: 0;
    background: none;
    color: inherit;
    font-size: var(--text-sm);
  }

  .tname {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 500;
  }

  .ttab.on .tname {
    font-weight: 600;
  }

  .tlabel small {
    flex: none;
    max-width: 90px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg-subtle);
    font-size: var(--text-xs);
  }

  .tclose,
  .tadd {
    flex: none;
    display: flex;
    padding: 4px;
    border: 0;
    border-radius: 4px;
    background: none;
    color: var(--fg-muted);
  }

  .tclose {
    margin-inline-end: 4px;
  }

  .tclose:hover,
  .tadd:hover {
    background: var(--fill-soft);
    color: var(--fg);
  }
</style>

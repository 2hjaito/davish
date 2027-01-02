<script lang="ts">
  import { untrack } from 'svelte'
  import { SvelteSet } from 'svelte/reactivity'

  import type { Cleanup, Mount, Overview, Preview, Smart, Usage } from '../../lib/api/disk'
  import { toUserError } from '../../lib/api/errors'
  import { sudoPrompt, withSudo } from '../../lib/stores/sudoPrompt.svelte'
  import { formatBytes } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import { useAppMenu } from '../../lib/shell/menus.svelte'
  import { servers } from '../../lib/stores/servers.svelte'
  import ConfirmCommand from '../../lib/ui/ConfirmCommand.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import LoadState from '../../lib/ui/LoadState.svelte'
  import { supersedes } from '../../lib/stores/latest'
  import FilterShell, { type FilterItem } from '../../lib/ui/FilterShell.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import { getWindowContext } from '../../lib/wm/context'
  import { openFilesAt, openTerminalAt, selectRequests } from '../../lib/wm/intents.svelte'
  import type { AppProps } from '../types'
  import { backend } from './backend'
  import MapPanel from './MapPanel.svelte'
  import OverviewPanel from './OverviewPanel.svelte'
  import SmartDetail from './SmartDetail.svelte'
  import SmartList from './SmartList.svelte'
  import RemoveDialog, { type RemoveTarget } from './RemoveDialog.svelte'
  import {
    buildTree,
    knownChildren,
    parentDir,
    matchingRows,
    nameOf,
    parentOf,
    type Row,
    skippedWhy,
    uniqueBy,
    visibleRows,
    withoutPath,
  } from './tree'

  let { win }: AppProps = $props()

  const ctx = getWindowContext()
  const d = t.disk
  const CLEAN = ':clean'
  const SMART = ':smart'

  let filter = $state('/')
  let query = $state('')
  let mounts = $state.raw<Mount[] | null>(null)
  let error = $state('')
  let loading = $state(false)

  // One overview per mount, then the folders measured one level at a time
  // below its depth.
  let overviews = $state.raw<Record<string, Overview>>({})
  let measured = $state.raw<Record<string, Usage>>({})
  const expanded = new SvelteSet<string>()
  let scanning = $state('')
  let measuring = $state('')
  let tab = $state<'dirs' | 'files' | 'map'>('dirs')
  /** The folder the map is showing; null means the mount itself. */
  let mapFocus = $state<string | null>(null)
  /** A folder or file path, or a cleanup id. */
  let selected = $state<string | null>(null)

  let cleanups = $state.raw<Cleanup[] | null>(null)
  let confirming = $state<Cleanup | null>(null)
  let removing = $state<RemoveTarget | null>(null)
  /** What the confirmed cleanup would remove: listed before the user decides. */
  let preview = $state<{
    for: string
    files: Preview['files']
    root: boolean
    failed: boolean
  } | null>(null)
  let previewing = $state(false)
  let note = $state('')

  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  const connected = $derived(server?.state === 'connected')
  const isClean = $derived(filter === CLEAN)
  const isSmart = $derived(filter === SMART)
  const overview = $derived(isClean || isSmart ? undefined : overviews[filter])

  // Drive health (#704): read when its section is first opened, and again on
  // refresh while it is open.
  let smart = $state.raw<Smart | null>(null)
  async function loadSmart() {
    try {
      smart = await backend.smart(win.serverID)
    } catch (e) {
      smart = { installed: true, disks: [] }
      note = toUserError(e).message
    }
  }
  async function smartAsRoot() {
    if (smart?.sudoCommand && (await sudoPrompt.ask(win.serverID, smart.sudoCommand))) {
      smart = null
      void loadSmart()
    }
  }
  $effect(() => {
    if (isSmart && smart === null && connected) void loadSmart()
  })
  const selDisk = $derived(isSmart ? smart?.disks.find((x) => x.device === selected) : undefined)

  const pct = (m: Mount) => Math.round((m.used / m.total) * 100)

  const filters = $derived<FilterItem[]>([
    ...(mounts ?? []).map((m) => ({
      id: m.path,
      label: m.path,
      icon: 'disk' as const,
      count: pct(m),
      alert: pct(m) >= 85,
    })),
    { id: CLEAN, label: d.clean, icon: 'trash', count: cleanups?.length },
    {
      id: SMART,
      label: d.smart.title,
      icon: 'thermometer',
      count: smart?.disks.length,
      alert: smart?.disks.some((x) => x.passed === false),
    },
  ])

  const tree = $derived(buildTree(overview?.dirs ?? [], measured))
  const rows = $derived.by<Row[]>(() => {
    if (!overview) return []
    const found = query.trim()
      ? matchingRows(filter, tree, query)
      : visibleRows(filter, overview.measured, tree, measured, expanded)
    return uniqueBy(found, (r) => r.path)
  })
  /** Where the map looks: the folder it was moved to, or the mount. */
  const mapRoot = $derived(mapFocus ?? filter)
  const mapKnown = $derived((path: string) => knownChildren(filter, path, measured))
  /**
   * Opens a folder in the map. A leaf cannot be opened: measuring it answers
   * with its own size and no children, and the map would sit on a blank page
   * with nothing but an arrow to leave by — the "stuck on a file" of #679.
   * So the click goes back where it came from and says what happened.
   */
  async function openInMap(path: string) {
    const from = mapRoot
    note = ''
    // A folder du could not enter has nothing to show, and measuring it again
    // only waits 30 s to say the same: say why instead (#679).
    const blocked =
      (measured[parentOf(path)]?.unreadable ?? []).includes(path) ||
      (overview?.unreadable ?? []).includes(path)
    if (blocked) {
      note = d.mapBlind
      return
    }
    // Already known to have children: just move.
    if ((tree.get(path)?.length ?? 0) > 0) {
      mapFocus = path
      return
    }
    // Known, and empty: this is a file or a folder with nothing in it. Say so
    // and stay where we are — leaving the map at a leaf left a blank page with
    // no way to tell whether anything had happened (#679).
    if (path in measured || (knownChildren(filter, path, measured) && path !== filter)) {
      note = d.mapEmpty
      return
    }
    // Never measured: ask the server, but do not move the map until there is
    // something to show.
    const u = await measureDir(path)
    if (u && (u.entries?.length ?? 0) > 0) mapFocus = path
    else {
      mapFocus = from
      note = d.mapEmpty
    }
  }

  /**
   * Shows a folder's children as the list the map had folded away: the Folders
   * tab, opened down to that folder. A map of two hundred slivers is not
   * readable, and "242 more" that does nothing when clicked is worse (#679).
   */
  function showAsList(path: string) {
    tab = 'dirs'
    selected = null
    // Open every folder on the way down, so the children are on screen.
    let at = path
    while (at.startsWith(filter) && at !== filter) {
      expanded.add(at)
      at = parentOf(at)
    }
    expanded.add(path)
    selected = path
  }

  /** Up in the map: one folder, never a measurement (#679). */
  function onMapUp() {
    const up = parentDir(mapRoot)
    if (up !== mapRoot) mapFocus = up
  }

  // Folders that needed sudo are one reason a part is missing; du simply not
  // reaching a mount point or deleted-but-open files is another, and only the
  // first goes away when root is given.
  const mapUnmeasuredWhy = $derived<'root' | 'other'>(
    (overview?.unreadable?.length ?? 0) > 0 && !overview?.root ? 'root' : 'other',
  )

  /**
   * What the mount holds that du could not read: shown as a hatched tile. A
   * mount that was not walked at all has nothing hatched: it says why (#705).
   */
  const mapUnmeasured = $derived.by(() => {
    if (mapRoot !== filter || !overview || overview.skipped) return 0
    const mount = (mounts ?? []).find((m) => m.path === filter)
    if (!mount) return 0
    return Math.max(0, mount.used - overview.measured)
  })

  /** Why a mount was not measured at all, or '' when it was. */
  const skipNote = $derived(overview?.skipped ? skippedWhy(overview.skipped, d.ov) : '')

  const mapSize = $derived(
    measured[mapRoot]?.size ??
      (mapRoot === filter
        ? (overview?.measured ?? 0)
        : (tree.get(parentOf(mapRoot)) ?? []).find((e) => e.path === mapRoot)?.size) ??
      0,
  )

  const files = $derived.by(() => {
    const q = query.trim().toLowerCase()
    const found = (overview?.files ?? []).filter((f) => !q || f.path.toLowerCase().includes(q))
    return uniqueBy(found, (f) => f.path)
  })
  const shownCleanups = $derived(
    uniqueBy(
      (cleanups ?? []).filter(
        (c) => !query.trim() || d.cleanups[c.id]?.title.toLowerCase().includes(query.trim()),
      ),
      (c) => c.id,
    ),
  )
  const cleanable = $derived((cleanups ?? []).reduce((s, c) => s + c.bytes, 0))

  const selCleanup = $derived(isClean ? shownCleanups.find((c) => c.id === selected) : undefined)
  const selFile = $derived(
    !isClean && tab === 'files' ? files.find((f) => f.path === selected) : undefined,
  )
  const selDir = $derived(
    !isClean && tab === 'dirs' ? rows.find((r) => r.path === selected) : undefined,
  )
  const footer = $derived(
    isSmart
      ? d.count(smart?.disks.length ?? 0)
      : isClean
        ? d.count(shownCleanups.length)
        : d.count(tab === 'files' ? files.length : rows.length),
  )

  const attempt = supersedes()

  async function refresh() {
    // A retry replaces a load still waiting on the server.
    const current = attempt()
    loading = true
    try {
      mounts = await backend.mounts(win.serverID)
      error = ''
      if (!isClean && !isSmart && !mounts.some((m) => m.path === filter))
        filter = mounts[0]?.path ?? '/'
      void loadCleanups()
      if (isSmart) void loadSmart()
    } catch (e) {
      if (current()) error = toUserError(e).message
    } finally {
      if (current()) loading = false
    }
  }

  async function loadCleanups() {
    try {
      cleanups = await backend.cleanups(win.serverID)
    } catch (e) {
      cleanups = []
      error = toUserError(e).message
    }
  }

  async function scan(mount: string) {
    // A rescan asked for while one is running replaces it: refusing made the
    // sudo path look frozen, because the password had been given and the scan
    // it was for was dropped (#679).
    const prev = scanning
    const token = `${win.id}-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`
    scanning = token
    error = ''
    if (prev) void backend.cancel(prev)
    try {
      const o = await backend.overview(win.serverID, mount, token)
      if (scanning !== token) return
      overviews = { ...overviews, [mount]: o }
      // Fresh numbers mean the old map's folders may be gone: start at the top.
      mapFocus = null
      measured = Object.fromEntries(
        Object.entries(measured).filter(([p]) => !p.startsWith(mount === '/' ? '/' : mount + '/')),
      )
    } catch (e) {
      // A cancel is not an error to show, and an older scan's failure is not
      // this one's.
      if (scanning !== token) return
      scanning = ''
      error = toUserError(e).message
    } finally {
      if (scanning === token) scanning = ''
    }
  }

  function cancel() {
    const token = scanning || measuring
    scanning = ''
    measuring = ''
    if (token) void backend.cancel(token)
  }

  // Below the overview's depth a folder is measured when opened.
  async function measureDir(path: string): Promise<Usage | null> {
    // A second folder can be opened while the first is still being measured:
    // the older run is cancelled rather than blocking, or opening a deep
    // folder would look like a frozen window (#679).
    const prev = measuring
    const token = `${win.id}-m-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`
    measuring = token
    if (prev) void backend.cancel(prev)
    try {
      const u = await backend.usage(win.serverID, path, token)
      if (measuring !== token) return null
      measured = { ...measured, [path]: u }
      expanded.add(path)
      return u
    } catch (e) {
      if (measuring !== token) return null
      measuring = ''
      error = toUserError(e).message
      return null
    } finally {
      if (measuring === token) measuring = ''
    }
  }

  function toggle(r: Row) {
    if (expanded.has(r.path)) expanded.delete(r.path)
    else if (!r.known) void measureDir(r.path)
    else if (r.hasChildren) expanded.add(r.path)
  }

  async function confirm(c: Cleanup) {
    confirming = c
    preview = null
    previewing = false
    if (!c.listable) return
    previewing = true
    try {
      const p = await backend.preview(win.serverID, c.id)
      if (confirming?.id === c.id)
        preview = {
          for: c.id,
          files: uniqueBy(p.files ?? [], (f) => f.path),
          root: p.root,
          failed: false,
        }
    } catch {
      if (confirming?.id === c.id) preview = { for: c.id, files: [], root: false, failed: true }
    } finally {
      if (confirming?.id === c.id) previewing = false
    }
  }

  async function clean(c: Cleanup) {
    confirming = null
    note = ''
    try {
      const run = () => backend.clean(win.serverID, c.id, c.command)
      if (c.root && c.sudoCommand) {
        // As root through sudo; the prompt shows the command with sudo.
        if (!(await withSudo(win.serverID, c.sudoCommand, run))) return
      } else await run()
      note = d.done
      void refresh()
    } catch (e) {
      note = toUserError(e).message
    }
  }

  function removed(tg: RemoveTarget) {
    removing = null
    selected = null
    note = tg.op === 'remove' ? d.removed(nameOf(tg.path)) : d.truncated(nameOf(tg.path))
    const o = overviews[filter]
    if (o) overviews = { ...overviews, [filter]: withoutPath(o, tg.path, tg.size) }
    measured = Object.fromEntries(
      Object.entries(measured)
        .filter(([p]) => p !== tg.path && !p.startsWith(tg.path + '/'))
        .map(([p, u]) => [
          p,
          { ...u, entries: (u.entries ?? []).filter((e) => e.path !== tg.path) },
        ]),
    )
    void refresh()
  }

  function showFile(path: string) {
    tab = 'files'
    query = ''
    selected = path
  }

  // A new mount starts with its overview; the cleanup list keeps its own.
  $effect(() => {
    const f = filter
    untrack(() => {
      selected = null
      note = ''
      if (f !== CLEAN && f !== SMART && connected && mounts && !overviews[f]) void scan(f)
    })
  })

  // The disk notification asked for a mount.
  $effect(() => {
    if (!selectRequests.list.some((r) => r.appId === 'disk' && r.serverID === win.serverID)) return
    untrack(() => {
      const req = selectRequests.take('disk', win.serverID)
      if (req) filter = req.key
    })
  })

  $effect(() => {
    if (connected)
      untrack(async () => {
        await refresh()
        if (!isClean && !isSmart && !overviews[filter]) void scan(filter)
      })
  })
  let wasFocused = untrack(() => ctx.focused)
  $effect(() => {
    const f = ctx.focused
    if (f && !wasFocused && connected) untrack(() => void refresh())
    wasFocused = f
  })

  function onListKey(e: KeyboardEvent) {
    const r = selDir
    if (!r) return
    if (e.key === 'Enter' || (e.key === 'ArrowRight' && !expanded.has(r.path))) toggle(r)
    else if (e.key === 'ArrowLeft' && expanded.has(r.path)) expanded.delete(r.path)
    else if (e.key === 'ArrowLeft' && parentOf(r.path) !== filter) selected = parentOf(r.path)
    else return
    e.preventDefault()
  }

  useAppMenu(
    () => [
      {
        label: d.scan,
        command: 'disk.scan',
        disabled: !!scanning || isClean || isSmart,
        run: () => void scan(filter),
      },
    ],
    () => void refresh(),
  )
</script>

<FilterShell
  group={server?.name ?? ''}
  {filters}
  bind:filter
  sidebarLabel={d.sections}
  searchLabel={d.search}
  bind:query
  refreshing={!connected || loading}
  ready={connected && mounts !== null}
  {footer}
  {error}
  listWidth={isSmart ? '35%' : '55%'}
  onrefresh={() => void refresh()}
>
  {#snippet placeholder()}
    {#if !connected}
      <Empty icon="server" title={d.offline} hint={d.offlineHint} />
    {:else}
      <LoadState
        serverID={win.serverID}
        {error}
        icon="disk"
        loading={d.loading}
        onretry={() => void refresh()}
      />
    {/if}
  {/snippet}
  {#snippet list()}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="rows" onkeydown={onListKey}>
      {#if isSmart}
        <SmartList
          serverID={win.serverID}
          onretry={() => void loadSmart()}
          {smart}
          {query}
          {selected}
          onselect={(dev) => (selected = dev)}
          onroot={() => void smartAsRoot()}
        />
      {:else if isClean}
        {#if cleanups === null}
          <p class="muted pad">{d.cleanLoading}</p>
        {:else if shownCleanups.length === 0}
          <p class="muted pad">{d.cleanEmpty}</p>
        {/if}
        {#each shownCleanups as c (c.id)}
          <button class="row" class:sel={selected === c.id} onclick={() => (selected = c.id)}>
            <span class="name">{d.cleanups[c.id]?.title ?? c.id}</span>
            <span class="size">{formatBytes(c.bytes)}</span>
          </button>
        {/each}
      {:else}
        <div class="crumb">
          <div class="seg" role="group">
            <button class:on={tab === 'dirs'} onclick={() => ((tab = 'dirs'), (selected = null))}
              >{d.tabs.dirs}</button
            >
            <button class:on={tab === 'files'} onclick={() => ((tab = 'files'), (selected = null))}
              >{d.tabs.files}</button
            >
            <button class:on={tab === 'map'} onclick={() => ((tab = 'map'), (selected = null))}
              >{d.tabs.map}</button
            >
          </div>
          <span class="spacer"></span>
          {#if scanning || measuring}
            <button class="btn small" onclick={cancel}>{d.cancel}</button>
          {:else}
            <button class="btn small" onclick={() => void scan(filter)}>{d.scan}</button>
          {/if}
        </div>
        {#if scanning}
          <p class="muted pad">{d.scanning}</p>
        {:else if !overview}
          <p class="muted pad">{d.loading}</p>
        {:else if overview.skipped}
          <!-- Not walked at all: one sentence where a hatched, empty map used
               to be, so the list and the map agree with the reason (#705). -->
          <p class="muted pad">{skipNote}</p>
        {:else if tab === 'map'}
          {#if mapRoot !== filter}
            <p class="crumb">
              <button class="btn small" onclick={() => onMapUp()}>↑ {d.mapUp}</button>
            </p>
          {/if}
          <MapPanel
            {tree}
            known={mapKnown}
            focus={mapRoot}
            root={filter}
            onup={onMapUp}
            onlist={showAsList}
            size={mapSize}
            unreadable={measured[mapRoot]?.unreadable ?? []}
            partial={measured[mapRoot]?.partial ?? false}
            unmeasured={mapUnmeasured}
            unmeasuredWhy={mapUnmeasuredWhy}
            measuring={measuring !== ''}
            scanning={scanning !== ''}
            oncancel={cancel}
            onfocus={(path) => {
              // Up must never start a measurement: the way back would hang for
              // as long as du takes, which is what made the arrow look dead.
              const up = path === mapRoot || mapRoot.startsWith(path + '/') || path === '/'
              // Going up never measures: the way back must not wait for du.
              if (up) mapFocus = path
              else void openInMap(path)
            }}
          />
        {:else if tab === 'files'}
          {#if files.length === 0}<p class="muted pad">{d.noFiles}</p>{/if}
          {#each files as f (f.path)}
            <button class="row" class:sel={selected === f.path} onclick={() => (selected = f.path)}>
              <span class="name" title={f.path}
                >{nameOf(f.path)} <span class="dim">{parentOf(f.path)}</span></span
              >
              <span class="size">{formatBytes(f.size)}</span>
            </button>
          {/each}
        {:else}
          {#each rows as r (r.path)}
            {@const open = expanded.has(r.path)}
            <div
              class="row"
              class:sel={selected === r.path}
              style:padding-left="{10 + r.depth * 16}px"
              role="treeitem"
              aria-selected={selected === r.path}
              aria-expanded={r.hasChildren || !r.known ? open : undefined}
              tabindex="0"
              onclick={() => (selected = r.path)}
              ondblclick={() => toggle(r)}
              onkeydown={(e) => e.key === ' ' && (e.preventDefault(), (selected = r.path))}
            >
              {#if !query.trim() && (r.hasChildren || !r.known)}
                <button
                  class="chev"
                  class:open
                  aria-label={open ? d.collapse : d.expand}
                  disabled={!!measuring && !r.known}
                  onclick={(e) => (e.stopPropagation(), toggle(r))}
                >
                  <Icon name="chevronRight" size={12} />
                </button>
              {:else}
                <span class="chev"></span>
              {/if}
              <span class="name" title={r.path}>{r.name}</span>
              {#if measuring && !r.known && !open}<span class="dim">{d.measuring}</span>{/if}
              <span class="bar"
                ><span style:width="{(r.size / Math.max(1, r.parentSize)) * 100}%"></span></span
              >
              <span class="size">{formatBytes(r.size)}</span>
            </div>
          {/each}
        {/if}
      {/if}
    </div>
  {/snippet}
  {#snippet detail()}
    <div class="detail">
      {#if isSmart}
        {#if selDisk}
          <SmartDetail disk={selDisk} />
        {:else}
          <p class="muted">{d.smart.pick}</p>
        {/if}
      {:else if selCleanup}
        {@const c = selCleanup}
        <h3>{d.cleanups[c.id]?.title ?? c.id}</h3>
        <p>
          {d.frees(formatBytes(c.bytes))}{#if c.count}{` · ${d.files(c.count)}`}{/if}
        </p>
        {#if c.danger}<p class="danger">{d.dangerous}</p>{/if}
        <pre class="command">{c.root ? c.sudoCommand : c.command}</pre>
        {#if c.root}<p class="hint">{d.rootRuns}</p>{/if}
        <div class="actions">
          <button class="btn btn-danger" onclick={() => void confirm(c)}>{d.run}</button>
          {#if c.root}
            <button
              class="btn"
              onclick={() => openTerminalAt(win.serverID, undefined, c.sudoCommand)}
              >{d.toTerminal}</button
            >
          {/if}
        </div>
      {:else if selDir && overview}
        {@const r = selDir}
        <h3 class="mono">{r.path}</h3>
        <p>
          {formatBytes(r.size)} · {d.ofDisk(Math.round((r.size / overview.mount.total) * 100))}
          · {d.share(Math.round((r.size / Math.max(1, r.parentSize)) * 100))}
        </p>
        <div class="actions">
          <button class="btn" onclick={() => openFilesAt(win.serverID, r.path)}
            >{d.openFiles}</button
          >
          {#if !r.known || r.path in measured}
            <button class="btn" disabled={!!measuring} onclick={() => void measureDir(r.path)}
              >{d.measureHere}</button
            >
          {/if}
          <button
            class="btn btn-danger"
            onclick={() => (removing = { path: r.path, size: r.size, op: 'remove' })}
            >{d.removeAction}</button
          >
        </div>
      {:else if selFile && overview}
        {@const f = selFile}
        <h3 class="mono">{f.path}</h3>
        <p>{formatBytes(f.size)} · {d.ofDisk(Math.round((f.size / overview.mount.total) * 100))}</p>
        <div class="actions">
          <button class="btn" onclick={() => openFilesAt(win.serverID, parentOf(f.path))}
            >{d.openFolder}</button
          >
          <button
            class="btn"
            onclick={() => (removing = { path: f.path, size: f.size, op: 'truncate' })}
            >{d.truncateAction}</button
          >
          <button
            class="btn btn-danger"
            onclick={() => (removing = { path: f.path, size: f.size, op: 'remove' })}
            >{d.removeAction}</button
          >
        </div>
      {:else if overview}
        <OverviewPanel
          serverID={win.serverID}
          {overview}
          {cleanable}
          onclean={() => (filter = CLEAN)}
          onfile={showFile}
          onrescan={() => {
            void scan(filter)
            void loadCleanups()
          }}
        />
      {:else}
        <p class="muted">{isClean ? d.noSelection : d.scanning}</p>
      {/if}
      {#if note}<p class="note">{note}</p>{/if}
    </div>
  {/snippet}
</FilterShell>

{#snippet willRemove()}
  {#if confirming?.keeps}<p class="hint mono">{confirming.keeps.join(', ')}</p>{/if}
  {#if confirming?.listable}
    <div class="willremove">
      {#if previewing}
        <p class="muted">{d.preview.loading}</p>
      {:else if preview?.failed}
        <p class="warn">{d.preview.failed}</p>
      {:else if preview}
        <p class="head">
          {preview.files.length === 0
            ? d.preview.none
            : d.preview.title(
                preview.files.length,
                confirming.count && confirming.count > preview.files.length ? confirming.count : 0,
              )}
        </p>
        {#if preview.files.length > 0}
          <ul>
            {#each preview.files as f (f.path)}
              <li>
                <span class="mono path" title={f.path}>{f.path}</span><span class="size"
                  >{f.size >= 0 ? formatBytes(f.size) : ''}</span
                >
              </li>
            {/each}
          </ul>
        {/if}
        {#if confirming.root && !preview.root}<p class="warn">{d.preview.noRoot}</p>{/if}
      {/if}
    </div>
  {/if}
{/snippet}

<ConfirmCommand
  extra={willRemove}
  command={(confirming?.root ? confirming.sudoCommand : confirming?.command) ?? null}
  title={confirming ? (d.cleanups[confirming.id]?.title ?? '') : ''}
  body={confirming ? (d.cleanups[confirming.id]?.body ?? '') : ''}
  action={d.run}
  onterminal={confirming?.root
    ? () => {
        const c = confirming
        confirming = null
        if (c?.sudoCommand) openTerminalAt(win.serverID, undefined, c.sudoCommand)
      }
    : undefined}
  onclose={() => (confirming = null)}
  onconfirm={() => confirming && void clean(confirming)}
/>

<RemoveDialog
  serverID={win.serverID}
  target={removing}
  onclose={() => (removing = null)}
  ondone={removed}
/>

<style>
  .rows {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    padding: 4px 6px;
  }

  .crumb {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 4px 4px 8px;
  }

  .spacer {
    flex: 1;
  }

  .seg {
    display: flex;
    padding: 2px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
  }

  .seg button {
    padding: 2px 10px;
    border: 0;
    border-radius: calc(var(--control-radius) - 2px);
    background: none;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .seg button.on {
    background: var(--card-bg);
    color: var(--fg);
    box-shadow: 0 1px 2px rgb(0 0 0 / 12%);
  }

  .chev {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 16px;
    height: 16px;
    flex-shrink: 0;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    transition: rotate var(--dur-fast) var(--ease-out);
  }

  .chev.open {
    rotate: 90deg;
  }

  .dim {
    color: var(--fg-subtle);
    font-size: var(--text-xs);
  }

  .row.sel .dim {
    color: inherit;
    opacity: 0.75;
  }

  .small {
    padding: 2px 10px;
    font-size: var(--text-sm);
  }

  .row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-shrink: 0;
    cursor: default;
    height: 30px;
    padding: 0 10px;
    border: 0;
    border-radius: var(--item-radius);
    background: none;
    text-align: left;
    font-size: var(--text-sm);
  }

  .row.sel {
    background: var(--accent);
    color: var(--fg-on-accent);
  }

  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .bar {
    width: 30%;
    height: 6px;
    border-radius: 3px;
    background: var(--fill-track);
    overflow: hidden;
  }

  .bar span {
    display: block;
    height: 100%;
    background: var(--accent);
  }

  .row.sel .bar span {
    background: var(--fg-on-accent);
  }

  .size {
    width: 72px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  .pad {
    padding: 4px 10px;
  }

  .muted {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .hint {
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }

  .willremove {
    margin-top: 10px;
  }
  .willremove p {
    margin: 0 0 6px;
    font-size: var(--text-sm);
  }
  .willremove .head {
    font-weight: 600;
  }
  .willremove .warn {
    color: var(--warn);
  }
  .willremove ul {
    list-style: none;
    margin: 0;
    padding: 0;
    max-height: 180px;
    overflow: auto;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
  }
  .willremove li {
    display: flex;
    gap: 10px;
    padding: 3px 8px;
    font-size: var(--text-sm);
  }
  .willremove .path {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .willremove .size {
    color: var(--fg-muted);
    font-variant-numeric: tabular-nums;
  }

  .danger {
    color: var(--danger);
    font-size: var(--text-sm);
  }

  .detail {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
    padding: 16px 18px;
  }

  h3 {
    margin: 0;
    font-size: var(--text-md);
    overflow-wrap: anywhere;
  }

  p {
    margin: 0;
    font-size: var(--text-sm);
  }

  .command {
    align-self: stretch;
    margin: 0;
    padding: 8px 10px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .actions {
    display: flex;
    gap: 8px;
  }

  .note {
    color: var(--fg-muted);
  }
</style>

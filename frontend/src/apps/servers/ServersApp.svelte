<script lang="ts">
  import { onDestroy } from 'svelte'
  import { SvelteSet } from 'svelte/reactivity'

  import { formatDuration, formatGB, formatPct, formatRateShort } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import { metrics } from '../../lib/stores/metrics.svelte'
  import { notifications } from '../../lib/stores/notifications.svelte'
  import { toUserError } from '../../lib/api/errors'
  import { hasRuntime } from '../../lib/api/runtime'
  import { handoffCode, serverWake, wakeAvailable } from '../../lib/api/servers'
  import { serverAddress } from '../../lib/api/wsl'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import { load, save } from '../../lib/stores/persist'
  import { type ConnState, type Server, servers } from '../../lib/stores/servers.svelte'
  import { ui } from '../../lib/stores/ui.svelte'
  import Meter from '../../lib/ui/charts/Meter.svelte'
  import Empty from '../../lib/ui/Empty.svelte'
  import FilterShell, { type FilterItem } from '../../lib/ui/FilterShell.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import OsIcon from '../../lib/ui/OsIcon.svelte'
  import TagChip from '../../lib/ui/TagChip.svelte'
  import {
    activeFilter,
    groupFilter,
    groupNames,
    matches,
    type Section,
    sections,
    stateOf,
    tagFilter,
    tagNames,
    ungroupedCount,
  } from '../../lib/shell/groups'
  import {
    CONNECT_LIMIT,
    needsYou,
    type Progress,
    type Reason,
    runLimited,
    skipReason,
    toConnect,
  } from './connectAll'
  import MultiRun from './MultiRun.svelte'
  import ServerMap from './ServerMap.svelte'
  import { alertsFor, alertRun, memPct } from './summary'
  import type { AppProps } from '../types'

  // Every app takes its window; this one has nothing to read from it.
  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  let { win }: AppProps = $props()

  const s = t.servers

  // Wake-on-LAN (internal/wol): offered for a server that is not connected
  // and whose MAC address was read when it last was. The list is read again
  // here, since the MAC is saved after a connect.
  let canWake = $state(false)
  if (hasRuntime) {
    void wakeAvailable()
      .then((ok) => (canWake = ok))
      .catch(() => {})
    void servers.reload().catch(() => {})
  }
  // The servers listed here, to the phone app as a QR code (internal/handoff):
  // no password or key goes in. The phone scans it from this same list.
  let handoff = $state<{ src: string; error: string } | null>(null)
  async function sendToPhone() {
    handoff = { src: '', error: '' }
    try {
      handoff = { src: await handoffCode(sendable.map((x) => x.id)), error: '' }
    } catch (e) {
      handoff = { src: '', error: toUserError(e).message }
    }
  }
  let scanning = $state(false)
  async function scanned(data: string) {
    scanning = false
    const m = await import('../../mobile/handoff')
    await m.importScanned(data)
  }

  async function wake(srv: Server) {
    try {
      const mac = await serverWake(srv.id)
      notifications.add({
        id: `wake-${srv.id}`,
        level: 'info',
        title: s.overview.wake + ' · ' + srv.name,
        body: s.overview.wakeSent(mac),
        // Not the server's own news: it would count as an alert on its card.
        serverID: '',
        at: Date.now(),
      })
    } catch (e) {
      notifications.add({
        id: `wake-${srv.id}`,
        level: 'error',
        title: s.overview.wake + ' · ' + srv.name,
        body: toUserError(e).message,
        serverID: srv.id,
        at: Date.now(),
      })
    }
  }

  const dotColor: Record<ConnState, string> = {
    connected: 'var(--ok)',
    connecting: 'var(--warn)',
    reconnecting: 'var(--warn)',
    disconnected: 'var(--offline)',
    failed: 'var(--danger)',
  }

  const up = $derived(servers.list.filter((x) => x.state === 'connected').length)

  /** Running a command on several servers, in place of the grid. */
  let multi = $state(false)

  /*
   * Moving servers between folders: drag onto a folder's heading, or tick
   * several with Ctrl/⌘ and drag one of them. Nothing connects — editing where
   * a server is listed is not a reason to log in to it (#711).
   */
  let dragging = $state<string[]>([])
  const picked = new SvelteSet<string>()
  let overGroup = $state<string | null>(null)
  let moved = $state('')
  /** A folder typed for the ticks, for when there is no heading to drop on. */
  let newFolder = $state('')

  /** Folders that already exist, as drop targets and buttons. */
  const foldersNow = $derived(
    [...new Set(servers.list.map((x) => (x.group ?? '').trim()).filter(Boolean))].sort(),
  )

  function startDrag(e: DragEvent, srv: Server) {
    const ids = picked.has(srv.id) ? [...picked] : [srv.id]
    dragging = ids
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = 'move'
      // Some browsers start no drag without payload.
      e.dataTransfer.setData('text/plain', ids.join(','))
    }
  }

  function endDrag() {
    dragging = []
    overGroup = null
  }

  function overGroupHead(e: DragEvent, group: string) {
    if (dragging.length === 0) return
    e.preventDefault()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
    overGroup = group
  }

  /** Moves the ticks, or the dragged cards when a drag is in flight. */
  async function moveTo(group: string) {
    const ids = dragging.length > 0 ? dragging : [...picked]
    if (ids.length === 0) return
    dragging = []
    overGroup = null
    newFolder = ''
    try {
      const n = await servers.setGroup(ids, group)
      picked.clear()
      moved =
        n === 0
          ? s.overview.nothingMoved
          : group === ''
            ? s.overview.movedOut(n)
            : s.overview.movedTo(n, group)
    } catch (err) {
      moved = toUserError(err).message
    }
  }

  /**
   * A drop on a sidebar entry: the folder named there, or "No group" to take
   * the servers out of one. Everything else in the sidebar ignores the drop.
   */
  function dropOnFilter(id: string, e: DragEvent) {
    const dragged = dragging.length > 0 ? dragging : [...picked]
    if (dragged.length === 0) return
    e.preventDefault()
    if (id === 'ungrouped') return void moveTo('')
    if (!id.startsWith('group:')) return
    void moveTo(id.slice('group:'.length))
  }

  /** A drop on a folder's heading: same move as the buttons below. */
  function dropOnGroupHandler(e: DragEvent, group: string) {
    e.preventDefault()
    void moveTo(group)
  }

  /** Ticks a server for a move; the tick is a real button, not a click on the card. */
  function tick(id: string) {
    if (picked.has(id)) picked.delete(id)
    else picked.add(id)
    moved = ''
  }

  /** The server whose map is open over the grid. */
  let mapOf = $state<string | null>(null)
  let mapView = $state<ServerMap>()
  const mapped = $derived(servers.list.find((x) => x.id === mapOf && x.state === 'connected'))

  // Cards show the readings; the list fits many servers on one screen (#178).
  let view = $state<'cards' | 'list'>(
    load<string>('serversView', 'cards') === 'list' ? 'list' : 'cards',
  )
  function setView(v: 'cards' | 'list') {
    view = v
    save('serversView', v)
  }

  /** Any state with a live or pending connection can be ended. */
  const linked = (st: ConnState) =>
    st === 'connected' || st === 'connecting' || st === 'reconnecting'

  // The sidebar filters by connection state, group or tag; the search also
  // matches names, hosts, tags and groups, and servers with alerts come first.
  let query = $state('')
  // The order the servers were put in is one order everywhere: the menu, the
  // rail, the number row. Sorting by alerts rearranges this window only, which
  // read as the server running away when a connection brought an alert with
  // it; the choice is the user's and it is remembered.
  let sort = $state<'order' | 'alerts' | 'name'>(
    load<'order' | 'alerts' | 'name'>('serversSort', 'order'),
  )
  function chooseSort(k: 'order' | 'alerts' | 'name') {
    sort = k
    save('serversSort', k)
  }
  const many = $derived(servers.list.length >= 4)
  let chosen = $state(load<string>('serversFilter', 'all'))
  const filter = $derived(activeFilter(servers.list, chosen))
  function chooseFilter(id: string) {
    chosen = id
    save('serversFilter', id)
  }

  const shown = $derived.by(() => {
    const q = query.trim().toLowerCase()
    const list = servers.list.filter(
      (x) =>
        matches(x, filter) &&
        (!q || `${x.name} ${x.host} ${x.tag ?? ''} ${x.group ?? ''}`.toLowerCase().includes(q)),
    )
    if (sort === 'name') return [...list].sort((a, b) => a.name.localeCompare(b.name))
    if (sort === 'order') return list
    const weight = (id: string) => alertsFor(notifications.list, id).count
    return [...list].sort((a, b) => weight(b.id) - weight(a.id))
  })

  // Not every server can travel: Remote Desktop opens a client the phone
  // does not have, and a WSL distribution is this computer's, not the
  // phone's (internal/handoff skips both).
  const sendable = $derived(shown.filter((x) => x.kind !== 'wsl' && x.protocol !== 'rdp'))

  // Connect all (#282): the servers shown that are down, CONNECT_LIMIT at a
  // time. Nothing connects on its own; a new host key, a proxy command or a
  // missing password waits in the summary for the user.
  const candidates = $derived(toConnect(shown))
  let run = $state<Progress | null>(null)
  let stopRun = false

  async function connectAll() {
    const list = candidates
    const yours = list.flatMap((x) => {
      const r = skipReason(x)
      return r ? [{ id: x.id, reason: r }] : []
    })
    const go = list.filter((x) => !skipReason(x))
    stopRun = false
    run = {
      total: go.length,
      done: 0,
      connected: 0,
      failed: 0,
      yours,
      running: true,
      stopped: false,
    }
    const unhush = servers.hush(go.map((x) => x.id))
    try {
      await runLimited(
        go,
        CONNECT_LIMIT,
        async (x) => {
          await servers.ensureConnected(x.id)
          const now = servers.list.find((y) => y.id === x.id)
          const r = run
          if (!r) return
          const ok = now?.state === 'connected'
          const why = ok ? null : needsYou(now?.error)
          run = {
            ...r,
            done: r.done + 1,
            connected: r.connected + (ok ? 1 : 0),
            failed: r.failed + (ok || why ? 0 : 1),
            yours: why ? [...r.yours, { id: x.id, reason: why }] : r.yours,
          }
        },
        () => stopRun,
      )
    } finally {
      unhush()
      if (run) {
        run = { ...run, running: false, stopped: stopRun }
        report(run)
      }
    }
  }

  // The end of a run is a notification banner, not a bar over the servers:
  // nothing moves, and it stays under the bell.
  function report(r: Progress) {
    const ca = s.connectAll
    const yours = r.yours.map((y) => `${nameOf(y.id)} (${reasonText(y.reason)})`).join(', ')
    const body = [
      r.failed > 0 ? ca.failed(r.failed) : '',
      r.stopped ? ca.stopped : '',
      yours ? ca.needYou(yours) : '',
    ]
      .filter(Boolean)
      .join(' · ')
    const trouble = r.failed > 0 || r.yours.length > 0
    notifications.add({
      id: 'servers:connect-all',
      level: trouble ? 'warn' : 'info',
      title: ca.done(r.connected, r.total),
      body,
      serverID: '',
      at: Date.now(),
      action: trouble ? { label: ca.showFailed, run: () => chooseFilter('failed') } : undefined,
    })
    run = null
  }

  const nameOf = (id: string) => servers.list.find((x) => x.id === id)?.name ?? id
  const reasonText = (r: Reason) => s.connectAll.reasons[r]

  // Folders keep the sidebar's order, whatever order the servers inside take.
  const folders = $derived(
    sections(
      shown,
      groupNames(servers.list).map((g) => g.name),
    ),
  )
  const grouped = $derived(folders.some((f) => f.name !== ''))

  // Folded folders are remembered; a folder is open until the user closes it.
  const foldedKey = (name: string) => name.toLowerCase()
  const folded = new SvelteSet<string>(load<string[]>('serversFolded', []))
  function toggleFolder(name: string) {
    const k = foldedKey(name)
    if (folded.has(k)) folded.delete(k)
    else folded.add(k)
    save('serversFolded', [...folded])
  }

  const filters = $derived.by<FilterItem[]>(() => {
    const list = servers.list
    const f = s.overview.filters
    const count = (st: 'connected' | 'failed' | 'disconnected') =>
      list.filter((x) => stateOf(x.state) === st).length
    const out: FilterItem[] = [
      { id: 'all', label: f.all, icon: 'grid', count: list.length },
      { id: 'connected', label: f.connected, icon: 'check', count: count('connected') },
      { id: 'failed', label: f.failed, icon: 'warning', count: count('failed'), alert: true },
      { id: 'disconnected', label: f.disconnected, icon: 'power', count: count('disconnected') },
    ]
    const gs = groupNames(list)
    gs.forEach((g, i) =>
      out.push({
        id: groupFilter(g.name),
        label: g.name,
        icon: 'folder',
        count: g.count,
        section: i === 0 ? f.groups : undefined,
      }),
    )
    if (gs.length > 0 && ungroupedCount(list) > 0)
      out.push({ id: 'ungrouped', label: f.noGroup, icon: 'server', count: ungroupedCount(list) })
    tagNames(list).forEach((n, i) =>
      out.push({
        id: tagFilter(n.name),
        label: n.name,
        icon: 'tag',
        count: n.count,
        section: i === 0 ? f.tags : undefined,
      }),
    )
    return out
  })

  /** What a folder's header shows: how many are up, and the alerts inside. */
  function folderStat(sec: Section<Server>) {
    const up = sec.servers.filter((x) => x.state === 'connected').length
    const als = sec.servers.map((x) => alertsFor(notifications.list, x.id))
    const count = als.reduce((n, a) => n + a.count, 0)
    const level = als.some((a) => a.level === 'error') ? 'error' : 'warn'
    return { up, count, level }
  }

  // Readings flow only while this window is open, one collector per
  // connected server; the menu bar's own watch on the active one stays.
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- bookkeeping, never rendered
  const watching = new Map<string, () => void>()
  $effect(() => {
    const ids = new Set(
      servers.list
        .filter((x) => x.state === 'connected' && x.protocol !== 'sftp' && x.protocol !== 'rdp')
        .map((x) => x.id),
    )
    for (const [id, off] of watching)
      if (!ids.has(id)) {
        off()
        watching.delete(id)
      }
    for (const id of ids) if (!watching.has(id)) watching.set(id, metrics.watch(id))
  })
  onDestroy(() => {
    for (const off of watching.values()) off()
  })
</script>

{#snippet row(srv: Server)}
  {@const m = metrics.latest(srv.id)}
  {@const al = alertsFor(notifications.list, srv.id)}
  {@const live = srv.state === 'connected' && m}
  <tr
    class:active={srv.id === servers.activeId}
    class:sel={picked.has(srv.id)}
    class:dragging={dragging.includes(srv.id)}
    draggable="true"
    ondragstart={(e) => startDrag(e, srv)}
    ondragend={endDrag}
  >
    <td
      ><div class="who">
        <input
          type="checkbox"
          class="tick"
          title={s.overview.select}
          aria-label={s.overview.select}
          checked={picked.has(srv.id)}
          onchange={() => tick(srv.id)}
        />
        <OsIcon distro={srv.distro} size={34} tile />
        <div class="whotext">
          <div class="nameline">
            <span class="dot" style:background={dotColor[srv.state]}></span>
            <button
              class="link sname"
              title={s.overview.switch}
              onclick={() => servers.select(srv.id)}>{srv.name}</button
            >
            {#if srv.protocol === 'sftp'}<span class="proto">{s.overview.sftpOnly}</span>{/if}
            {#if srv.protocol === 'rdp'}<span class="proto">{s.overview.rdp}</span>{/if}
            {#if srv.tag}<TagChip tag={srv.tag} color={srv.color} />{/if}
            {#if srv.gitOnly}
              <span class="proto" title={s.overview.gitOnlyHint}>{s.overview.gitOnly}</span>
            {/if}
            {#if srv.gitOnly}<span class="proto" title={s.overview.gitOnlyHint}
                >{s.overview.gitOnly}</span
              >{/if}
            {#if al.count}
              <span class="badge {al.level}" title={al.latest?.title ?? ''}>
                <Icon name="warning" size={11} strokeWidth={2.4} />{al.count}
              </span>
            {/if}
          </div>
          <span class="host">{serverAddress(srv)}</span>
        </div>
      </div></td
    >
    {#if live}
      <td class="num">{formatPct(m.cpu)}</td>
      <td class="num">{formatPct(memPct(m.memUsed, m.memTotal))}</td>
      <td class="num">{formatPct(m.diskPct)}</td>
      <td class="num">{m.load1.toFixed(2)}</td>
    {:else}
      <td class="muted" colspan="4">{s.status[srv.state]}</td>
    {/if}
    <td class="acts">
      {#if srv.protocol === 'rdp'}
        <button
          class="icon"
          title={s.overview.openRDP}
          aria-label={s.overview.openRDP}
          onclick={() => servers.select(srv.id)}><Icon name="server" size={13} /></button
        >
      {:else if srv.state === 'connected' && srv.protocol !== 'sftp' && srv.kind !== 'wsl'}
        <button
          class="icon"
          title={s.map.open}
          aria-label={s.map.open}
          onclick={() => (mapOf = srv.id)}><Icon name="globe" size={13} /></button
        >
      {/if}
      {#if srv.protocol !== 'rdp' && linked(srv.state)}
        <button
          class="icon"
          title={s.overview.disconnect}
          aria-label={s.overview.disconnect}
          onclick={() => void servers.disconnect(srv.id)}><Icon name="power" size={13} /></button
        >
      {:else if srv.protocol !== 'rdp'}
        <button
          class="icon"
          title={s.overview.connect}
          aria-label={s.overview.connect}
          onclick={() => void servers.reconnect(srv.id)}><Icon name="refresh" size={13} /></button
        >
      {/if}
      <button
        class="icon"
        title={s.duplicate}
        aria-label={s.duplicate}
        onclick={() => ui.duplicateServer(srv.id)}><Icon name="copy" size={13} /></button
      >
      <button class="icon" title={s.edit} aria-label={s.edit} onclick={() => ui.editServer(srv.id)}
        ><Icon name="editor" size={13} /></button
      >
    </td>
  </tr>
{/snippet}

{#snippet card(srv: Server)}
  {@const m = metrics.latest(srv.id)}
  {@const st = metrics.statusOf(srv.id)}
  {@const al = alertsFor(notifications.list, srv.id)}
  <article
    class="card"
    class:active={srv.id === servers.activeId}
    class:sel={picked.has(srv.id)}
    class:dragging={dragging.includes(srv.id)}
    draggable="true"
    ondragstart={(e) => startDrag(e, srv)}
    ondragend={endDrag}
  >
    <div class="ident">
      <!-- The logo is as tall as the two lines beside it: name, then login. -->
      <OsIcon distro={srv.distro} size={38} tile />
      <div class="idtext">
        <header>
          <input
            type="checkbox"
            class="tick"
            title={s.overview.select}
            aria-label={s.overview.select}
            checked={picked.has(srv.id)}
            onchange={() => tick(srv.id)}
          />
          <span class="dot" style:background={dotColor[srv.state]}></span>
          <span class="name">{srv.name}</span>
          {#if srv.protocol === 'sftp'}<span class="proto">{s.overview.sftpOnly}</span>{/if}
          {#if srv.protocol === 'rdp'}<span class="proto">{s.overview.rdp}</span>{/if}
          {#if srv.tag}<TagChip tag={srv.tag} color={srv.color} />{/if}
          {#if srv.gitOnly}<span class="proto" title={s.overview.gitOnlyHint}
              >{s.overview.gitOnly}</span
            >{/if}
          {#if al.count}
            <span class="badge {al.level}" title={al.latest?.title ?? ''}>
              <Icon name="warning" size={11} strokeWidth={2.4} />{al.count}
            </span>
          {/if}
        </header>
        <p class="host">{serverAddress(srv)}</p>
      </div>
    </div>

    {#if srv.state === 'connected' && m}
      <dl>
        <dt>{s.overview.cpu}</dt>
        <dd><Meter pct={m.cpu} label={s.overview.cpu} /></dd>
        <dd class="val">{formatPct(m.cpu)}</dd>
        <dt>{s.overview.ram}</dt>
        <dd>
          <Meter pct={memPct(m.memUsed, m.memTotal)} label={s.overview.ram} />
        </dd>
        <dd class="val">{formatGB(m.memUsed)} / {formatGB(m.memTotal)} GB</dd>
        <dt>{s.overview.disk}</dt>
        <dd><Meter pct={m.diskPct} label={s.overview.disk} /></dd>
        <dd class="val">{formatPct(m.diskPct)}</dd>
      </dl>
      <p class="facts">
        {#if m.cpuTemp}
          {@const ct = m.cpuTemp}
          <span
            class="hot"
            class:warn={ct.temp >= (ct.max || 200)}
            class:danger={ct.temp >= (ct.crit || 200)}
            title={t.monitor.temp}
          >
            <Icon name="thermometer" size={11} />{Math.round(ct.temp)} °C
          </span>
        {/if}
        <span>{s.overview.load} {m.load1.toFixed(2)}</span>
        <span>{s.overview.uptime} {formatDuration(m.uptime, t.units)}</span>
        <span>↓ {formatRateShort(m.rxBps)} ↑ {formatRateShort(m.txBps)}</span>
      </p>
    {:else if srv.state === 'connected'}
      <!-- No readings: say why, in the host’s own words, instead of waiting
           for a first reading that a WSL service distribution never sends. -->
      {#if st}
        <p class="state" title={st.message ?? ''}>{t.monitor.noReadings}</p>
        {#if st.message}<p class="reason" title={st.message}>{st.message}</p>{/if}
      {:else}
        <p class="state">{s.overview.waiting}</p>
      {/if}
    {:else if srv.state === 'failed'}
      <button
        class="state failed why"
        title={t.connError.details}
        onclick={() => servers.showFailure(srv.id)}
      >
        {s.status.failed}{#if srv.error}: {t.errors[srv.error]}{/if}
        <span class="more">{t.connError.details} ›</span>
      </button>
    {:else}
      <p class="state">{s.status[srv.state]}</p>
    {/if}

    <!-- An alert that leads somewhere is a button: a security alert opens
         Packages at its Updates section, a failing unit its logs, a full disk
         the Disk app. One that only has something to say stays a line. -->
    {#if al.latest && alertRun(al)}
      <button type="button" class="alert {al.level} act" onclick={() => alertRun(al)?.()}>
        <Icon name="warning" size={12} />
        <span class="text">{al.latest.title}</span>
        <span class="more">{al.latest.action?.label} ›</span>
      </button>
    {:else if al.latest}
      <p class="alert {al.level}"><Icon name="warning" size={12} />{al.latest.title}</p>
    {/if}

    <footer>
      {#if srv.protocol === 'rdp'}
        <button class="btn btn-primary" onclick={() => servers.select(srv.id)}
          >{s.overview.openRDP}</button
        >
      {:else}
        {#if import.meta.env.MODE === 'mobile' && srv.state === 'connected'}
          <!-- A phone shares the status as a picture (mobile/statusImage.ts). -->
          {#await import('../../mobile/ShareStatusButton.svelte') then m}
            <m.default server={srv} />
          {/await}
        {/if}
        {#if srv.state === 'connected' && srv.protocol !== 'sftp' && srv.kind !== 'wsl'}
          <button class="btn" onclick={() => (mapOf = srv.id)}>
            <Icon name="globe" size={13} />
            {s.map.open}
          </button>
        {/if}
        {#if canWake && srv.mac && (srv.state === 'disconnected' || srv.state === 'failed')}
          <button class="btn" title={srv.mac} onclick={() => void wake(srv)}
            >{s.overview.wake}</button
          >
        {/if}
        {#if srv.state === 'disconnected' && !srv.gitOnly}
          <button class="btn" onclick={() => void servers.ensureConnected(srv.id)}
            >{s.overview.connect}</button
          >
        {:else if srv.state === 'failed'}
          <button class="btn" onclick={() => void servers.reconnect(srv.id)}>{s.reconnect}</button>
        {:else if linked(srv.state)}
          <button class="btn" onclick={() => void servers.disconnect(srv.id)}
            >{s.overview.disconnect}</button
          >
        {/if}
      {/if}
      <button
        class="btn"
        title={s.duplicate}
        aria-label={s.duplicate}
        onclick={() => ui.duplicateServer(srv.id)}
      >
        <Icon name="copy" size={13} />
      </button>
      <button class="btn" onclick={() => ui.editServer(srv.id)}>{s.edit}</button>
      {#if srv.protocol !== 'rdp'}
        {#if srv.id !== servers.activeId}
          <button class="btn btn-primary" onclick={() => servers.select(srv.id)}
            >{s.overview.switch}</button
          >
        {:else}
          <span class="here">{s.overview.here}</span>
        {/if}
      {/if}
    </footer>
  </article>
{/snippet}

{#snippet folderHead(sec: Section<Server>)}
  {@const st = folderStat(sec)}
  {@const open = !folded.has(foldedKey(sec.name))}
  <button
    type="button"
    class="fold"
    aria-expanded={open}
    aria-label={open ? s.overview.fold : s.overview.unfold}
    class:over={overGroup === sec.name && dragging.length > 0}
    onclick={() => toggleFolder(sec.name)}
    ondragover={(e) => overGroupHead(e, sec.name)}
    ondragleave={() => (overGroup = null)}
    ondrop={(e) => void dropOnGroupHandler(e, sec.name)}
  >
    <span class="chev" class:open><Icon name="chevronRight" size={12} strokeWidth={2.6} /></span>
    <Icon name="folder" size={14} />
    <span class="fname">{sec.name || s.overview.filters.noGroup}</span>
    <span class="fcount">{st.up}/{sec.servers.length}</span>
    {#if st.count}
      <span class="badge {st.level}">
        <Icon name="warning" size={11} strokeWidth={2.4} />{st.count}
      </span>
    {/if}
  </button>
{/snippet}

{#snippet pageView()}
  {#if multi}
    <MultiRun onback={() => (multi = false)} />
  {:else if mapped}
    <ServerMap bind:this={mapView} serverID={mapped.id} onback={() => (mapOf = null)} />
  {/if}
{/snippet}

{#snippet listView()}
  <div class="content">
    {#if picked.size > 0 || dragging.length > 0 || moved}
      <div class="selbar">
        <span class="what"
          >{moved ||
            (foldersNow.length === 0
              ? s.overview.pickedNew(picked.size || dragging.length)
              : s.overview.picked(picked.size || dragging.length))}</span
        >
        {#if picked.size > 0 || dragging.length > 0}
          {#each foldersNow as g (g)}
            <button
              class="btn drop"
              class:over={overGroup === g}
              ondragover={(e) => overGroupHead(e, g)}
              ondragleave={() => (overGroup = null)}
              ondrop={(e) => void dropOnGroupHandler(e, g)}
              onclick={() => void moveTo(g)}>{g}</button
            >
          {/each}
          <input
            class="folder"
            placeholder={s.overview.newFolder}
            bind:value={newFolder}
            onkeydown={(e) => {
              if (e.key === 'Enter' && newFolder.trim()) void moveTo(newFolder.trim())
            }}
          />
          <button
            class="btn btn-primary"
            disabled={!newFolder.trim()}
            onclick={() => void moveTo(newFolder.trim())}>{s.overview.move}</button
          >
          <button class="btn" onclick={() => picked.clear()}>{s.overview.clear}</button>
        {/if}
      </div>
    {/if}
    {#if view === 'list'}
      <table class="list">
        <thead>
          <tr>
            <th>{s.overview.server}</th>
            <th>{s.overview.cpu}</th>
            <th>{s.overview.ram}</th>
            <th>{s.overview.disk}</th>
            <th>{s.overview.load}</th>
            <th></th>
          </tr>
        </thead>
        {#each folders as sec (sec.name)}
          <tbody>
            {#if grouped}
              <tr
                class="grp"
                class:over={overGroup === sec.name && dragging.length > 0}
                ondragover={(e) => overGroupHead(e, sec.name)}
                ondragleave={() => (overGroup = null)}
                ondrop={(e) => void dropOnGroupHandler(e, sec.name)}
              >
                <td colspan="6">{@render folderHead(sec)}</td>
              </tr>
            {/if}
            {#if !folded.has(foldedKey(sec.name))}
              {#each sec.servers as srv (srv.id)}
                {@render row(srv)}
              {/each}
            {/if}
          </tbody>
        {/each}
      </table>
    {:else}
      {#each folders as sec (sec.name)}
        {#if grouped}
          <div
            class="gh"
            role="group"
            aria-label={sec.name || s.overview.filters.noGroup}
            class:over={overGroup === sec.name && dragging.length > 0}
            ondragover={(e) => overGroupHead(e, sec.name)}
            ondragleave={() => (overGroup = null)}
            ondrop={(e) => void dropOnGroupHandler(e, sec.name)}
          >
            {@render folderHead(sec)}
          </div>
        {/if}
        {#if !folded.has(foldedKey(sec.name))}
          <div class="grid">
            {#each sec.servers as srv (srv.id)}
              {@render card(srv)}
            {/each}
          </div>
        {/if}
      {/each}
    {/if}
    <p class="hint">{s.overview.hint}</p>
  </div>
{/snippet}

<FilterShell
  ondropitem={dropOnFilter}
  group=""
  {filters}
  bind:filter={() => filter, chooseFilter}
  sidebarLabel={s.overview.filters.sidebar}
  searchLabel={s.map.filter}
  bind:query
  refreshing={false}
  ready={servers.list.length > 0}
  footer={s.overview.connected(up, servers.list.length)}
  page={multi || mapped ? pageView : undefined}
  onpageclose={() => (multi ? (multi = false) : (mapOf = null))}
  pageTitle={multi ? s.run.open : mapped ? s.map.title(mapped.name) : ''}
  onrefresh={() => (mapped && !multi ? mapView?.reload() : void servers.reload())}
  list={listView}
>
  {#snippet actions()}
    {#if !multi && !mapped}
      {#if many}
        <div class="segmented" role="group">
          {#each ['order', 'alerts', 'name'] as const as k (k)}
            <button type="button" aria-pressed={sort === k} onclick={() => chooseSort(k)}
              >{s.map.sort[k]}</button
            >
          {/each}
        </div>
      {/if}
      <div class="segmented" role="group" aria-label={s.overview.view}>
        {#each ['cards', 'list'] as const as v (v)}
          <button
            type="button"
            aria-pressed={view === v}
            aria-label={s.overview.views[v]}
            title={s.overview.views[v]}
            onclick={() => setView(v)}
          >
            <Icon name={v === 'cards' ? 'viewCards' : 'viewTable'} size={14} strokeWidth={2.2} />
          </button>
        {/each}
      </div>
      {#if run?.running}
        <button class="btn connect-all" onclick={() => (stopRun = true)}
          >{s.connectAll.stopAt(run.done, run.total)}</button
        >
      {:else if candidates.length > 0}
        <button class="btn connect-all" onclick={() => void connectAll()}
          >{s.connectAll.button(candidates.length)}</button
        >
      {/if}
      <button class="tool" title={s.add} aria-label={s.add} onclick={() => ui.addServer()}>
        <Icon name="plus" size={15} strokeWidth={2.2} />
      </button>
      <button
        class="tool"
        title={s.import}
        aria-label={s.import}
        onclick={() => (ui.importDialog = true)}
      >
        <Icon name="download" size={15} strokeWidth={2.2} />
      </button>
      <button
        class="tool"
        title={s.run.open}
        aria-label={s.run.open}
        disabled={up === 0}
        onclick={() => (multi = true)}
      >
        <Icon name="terminal" size={15} strokeWidth={2.2} />
      </button>
      {#if import.meta.env.MODE === 'mobile'}
        <button
          class="tool"
          title={t.mobile.scanTitle}
          aria-label={t.mobile.scanTitle}
          onclick={() => (scanning = true)}
        >
          <Icon name="camera" size={15} strokeWidth={2.2} />
        </button>
      {:else}
        <button
          class="tool"
          title={s.handoff.button}
          aria-label={s.handoff.button}
          disabled={sendable.length === 0}
          onclick={() => void sendToPhone()}
        >
          <Icon name="upload" size={15} strokeWidth={2.2} />
        </button>
      {/if}
    {/if}
  {/snippet}
  {#snippet placeholder()}
    <Empty icon="server" title={s.none} hint={s.overview.emptyHint} />
  {/snippet}
</FilterShell>

{#if import.meta.env.MODE === 'mobile' && scanning}
  {#await import('../../mobile/Scanner.svelte') then m}
    <m.default onresult={(d) => void scanned(d)} onclose={() => (scanning = false)} />
  {/await}
{/if}

<Dialog
  open={handoff !== null}
  title={s.handoff.title}
  width={420}
  onclose={() => (handoff = null)}
>
  {#if handoff?.error}
    <p class="handoff-text">{handoff.error}</p>
  {:else if handoff?.src}
    <img class="handoff-code" src={handoff.src} alt={s.handoff.title} />
    <p class="handoff-text">{s.handoff.hint(sendable.length)}</p>
    <p class="handoff-text warn">{s.handoff.warn}</p>
  {/if}
  {#snippet footer()}
    <span class="spacer"></span>
    <button class="btn btn-primary" onclick={() => (handoff = null)}>{t.window.close}</button>
  {/snippet}
</Dialog>

<style>
  .connect-all {
    white-space: nowrap;
  }

  /* FilterShell's list does not scroll by itself; this is what scrolls, above its footer. */
  .content {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 16px 18px;
  }

  /* A folder header: fold arrow, folder, name, how many are up, alerts. */
  .fold {
    display: flex;
    align-items: center;
    gap: 7px;
    width: 100%;
    padding: 4px 2px;
    border: 0;
    background: none;
    font: inherit;
    font-weight: 600;
    color: var(--fg);
    text-align: left;
  }

  .fold:hover .fname {
    color: var(--accent);
  }

  .chev {
    display: inline-flex;
    color: var(--fg-muted);
    transition: transform var(--dur-fast) var(--ease-out);
  }

  .chev.open {
    transform: rotate(90deg);
  }

  .fname {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .fcount {
    font-size: var(--text-xs);
    font-weight: 400;
    color: var(--fg-muted);
    font-variant-numeric: tabular-nums;
  }

  .gh {
    margin: 14px 0 8px;
  }

  .gh:first-child {
    margin-top: 0;
  }

  .list .grp td {
    padding: 10px 8px 4px;
    background: none;
  }

  .list {
    width: 100%;
    border-collapse: collapse;
    font-size: var(--text-sm);
  }

  .list th {
    padding: 6px 8px;
    white-space: nowrap;
    text-align: left;
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-muted);
    border-bottom: 1px solid var(--divider-soft);
  }

  .list td {
    padding: 9px 8px;
    border-bottom: 1px solid var(--divider-soft);
    white-space: nowrap;
  }

  .list tr.active td {
    background: var(--selection-inactive);
  }

  .list .who {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .list .whotext {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .list .nameline {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  /* The name takes the room, and the four readings share the rest evenly,
     so the gap between them is not one wide hole. */
  .list th:first-child,
  .list td:first-child {
    width: 44%;
  }

  .list th:nth-child(n + 2):nth-child(-n + 5),
  .list td.num {
    width: 11%;
  }

  .list .sname {
    text-align: left;
  }

  .list .host {
    color: var(--fg-muted);
    font-size: var(--text-xs);
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .list .num {
    font-variant-numeric: tabular-nums;
  }

  .list .muted {
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }

  .list .acts {
    text-align: right;
  }

  .link {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-weight: 600;
    color: var(--fg);
    cursor: pointer;
  }

  .link:hover {
    color: var(--accent);
  }

  .icon {
    display: inline-flex;
    padding: 3px 5px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--fg-muted);
  }

  .icon:hover {
    background: var(--fill-soft);
    color: var(--fg);
  }

  .segmented {
    flex-shrink: 0;
    display: flex;
    margin-right: 6px;
    padding: 2px;
    border-radius: 8px;
    background: var(--fill-soft);
  }

  .segmented button {
    display: flex;
    padding: 3px 9px;
    border: 0;
    border-radius: 6px;
    background: none;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .segmented button[aria-pressed='true'] {
    background: var(--chart-surface);
    color: var(--fg);
    font-weight: 600;
    box-shadow: var(--switch-knob-shadow);
  }

  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
    gap: 12px;
  }

  .card {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 12px 14px;
    border-radius: var(--card-radius);
    background: var(--card-bg);
    border: 1px solid var(--divider-soft);
    min-width: 0;
  }

  .card.active {
    border-color: var(--accent);
  }

  header {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    flex-shrink: 0;
  }

  .name {
    flex: 1;
    min-width: 0;
    font-size: var(--text-lg);
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .proto {
    flex-shrink: 0;
    padding: 1px 6px;
    border-radius: 9px;
    background: var(--fill-soft);
    color: var(--fg-muted);
    font-size: var(--text-xs);
    font-weight: 600;
    letter-spacing: 0.02em;
  }

  .badge {
    display: flex;
    align-items: center;
    gap: 3px;
    padding: 1px 6px;
    border-radius: 9px;
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
    background: var(--fill-soft);
    color: var(--fg-muted);
  }

  .badge.warn {
    background: color-mix(in srgb, var(--warn) 16%, transparent);
    color: var(--warn);
  }

  .badge.error {
    background: color-mix(in srgb, var(--danger) 14%, transparent);
    color: var(--danger);
  }

  .ident {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }

  .idtext {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .host {
    margin: 0 0 0 16px;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    color: var(--fg-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  dl {
    margin: 0;
    display: grid;
    grid-template-columns: 3.5em minmax(0, 1fr) auto;
    align-items: center;
    gap: 6px 10px;
    font-size: var(--text-sm);
  }

  dt {
    color: var(--fg-muted);
    font-size: var(--text-xs);
    /* A label wider than its column would run under the bar beside it. */
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  dd {
    margin: 0;
  }

  .val {
    text-align: right;
    font-variant-numeric: tabular-nums;
    font-size: var(--text-xs);
  }

  .facts {
    margin: 0;
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
    font-size: var(--text-xs);
    color: var(--fg-muted);
    font-variant-numeric: tabular-nums;
  }

  /* The CPU temperature, at the head of the facts: plain while normal, amber
     past the sensor's own high threshold, red past its critical one. */
  .facts .hot {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }

  .facts .hot.warn {
    color: var(--warn);
  }

  .facts .hot.danger {
    color: var(--danger);
  }

  .state {
    margin: 4px 0;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  /* Why there are no readings: the host's own words, clipped to the card and
     selectable, since they are what a bug report needs. */
  .reason {
    margin: 0 0 4px;
    max-height: 2.8em;
    font-family: var(--font-mono);
    font-size: var(--text-xxs);
    line-height: 1.4;
    color: var(--fg-subtle);
    overflow: hidden;
    text-overflow: ellipsis;
    overflow-wrap: anywhere;
    user-select: text;
  }

  .state.failed {
    color: var(--danger);
  }

  /* The failure line opens the error dialog, where the cause can be copied. */
  .why {
    display: block;
    width: 100%;
    padding: 0;
    border: 0;
    background: none;
    text-align: left;
    font: inherit;
    font-size: var(--text-sm);
    line-height: 1.4;
    cursor: pointer;
  }

  .why .more {
    margin-left: 4px;
    color: var(--accent);
    white-space: nowrap;
  }

  .why:hover .more {
    text-decoration: underline;
  }

  .alert {
    margin: 0;
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-xs);
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  /* An alert with somewhere to go: the whole line is the button, and it says
     where it goes. A button, so Enter and Space work on it as on any other. */
  .alert.act {
    width: 100%;
    padding: 0;
    border: 0;
    background: none;
    font-family: inherit;
    color: inherit;
    text-align: left;
    cursor: pointer;
  }

  .alert.act .text {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .alert.act .more {
    flex-shrink: 0;
    color: var(--accent);
  }

  .alert.act:hover .more,
  .alert.act:focus-visible .more {
    text-decoration: underline;
  }

  .alert.act:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
    border-radius: var(--control-radius);
  }

  .alert :global(svg) {
    flex-shrink: 0;
    color: var(--fg-muted);
  }

  .alert.warn :global(svg) {
    color: var(--warn);
  }

  .alert.error :global(svg) {
    color: var(--danger);
  }

  footer {
    margin-top: auto;
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    align-items: center;
    gap: 6px;
  }

  footer .btn {
    white-space: nowrap;
  }

  .here {
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .selbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin: 0 0 8px;
    padding: 6px 10px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--accent-soft, color-mix(in srgb, var(--accent) 12%, transparent));
    font-size: 12px;
  }

  /* A native checkbox: the one control every engine draws, and the one a
     person recognises. Drawn by hand it was a 2 px sliver, then an invisible
     box where the browser could not read its colours. */
  .tick {
    flex: 0 0 auto;
    align-self: center;
    inline-size: 13px;
    block-size: 13px;
    margin: 0 2px 0 0;
    accent-color: var(--accent);
    cursor: pointer;
  }

  .selbar .what {
    font-weight: 500;
  }

  .selbar .folder {
    min-inline-size: 140px;
    padding: 4px 8px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: transparent;
    color: inherit;
    font: inherit;
  }

  .card.sel,
  tr.sel td {
    outline: 1px solid var(--accent);
    outline-offset: -1px;
  }

  .card.dragging,
  tr.dragging td {
    opacity: 0.55;
  }

  .btn.drop.over {
    outline: 2px dashed var(--accent);
    outline-offset: 1px;
  }

  .gh.over,
  tr.grp.over td {
    background: color-mix(in srgb, var(--accent) 14%, transparent);
    border-radius: 8px;
  }

  .fold.over {
    outline: 2px dashed var(--accent);
    outline-offset: 2px;
    border-radius: 8px;
  }

  .hint {
    margin: 14px 0 0;
    font-size: var(--text-xs);
    color: var(--fg-subtle);
  }

  .handoff-code {
    display: block;
    width: 100%;
    max-width: 320px;
    margin: 0 auto 12px;
    image-rendering: pixelated;
    background: #fff;
    border-radius: 12px;
  }

  .handoff-text {
    margin: 0 0 8px;
    line-height: 1.45;
  }

  .handoff-text.warn {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .spacer {
    flex: 1;
  }
</style>
